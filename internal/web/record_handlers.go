package web

import (
	"context"
	"encoding/base64"
	"errors"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/storage"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// محضر إثبات حالة: a formal, signed record of a serious violation on a work
// order. Rules are in domain/records.go.

var errRecordSigned = errors.New("record already signed")

// recordPayload is the snapshot a record's signatures seal.
func recordPayload(ctx context.Context, q *gen.Queries, id int64) (domain.RecordPayload, error) {
	r, err := q.GetRecord(ctx, id)
	if err != nil {
		return domain.RecordPayload{}, err
	}
	p := domain.RecordPayload{
		ID: r.ID, Ref: r.Ref, WorkOrder: r.WoRef, OccurredAt: r.OccurredAt.UTC().Format(time.RFC3339),
		Location: r.Location, Type: domain.WithOther(domain.Label(domain.ViolationTypeLabels, r.ViolationType), r.ViolationType, r.ViolationTypeOther),
		Description: r.Description, ActionRequired: r.ActionRequired,
	}
	if r.FindingID != nil {
		p.Finding = *r.FindingID
	}
	ws, err := q.ListRecordWitnesses(ctx, id)
	if err != nil {
		return p, err
	}
	for _, w := range ws {
		p.Witnesses = append(p.Witnesses, strings.TrimSpace(w.Name+" "+w.Phone))
	}
	photos, err := q.ListAttachmentsByRecord(ctx, &id)
	if err != nil {
		return p, err
	}
	for _, a := range photos {
		p.Photos = append(p.Photos, a.StorageKey)
	}
	p.Normalize()
	return p, nil
}

// ---------------------------------------------------------------- list

func (s *Server) recordsList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := gen.ListRecordsParams{SiteID: queryID(r, "site"), ContractorID: queryID(r, "contractor"), Q: queryStr(r, "q")}
	if st := r.URL.Query().Get("status"); st == domain.RecordDraft || st == domain.RecordSigned {
		p.Status = &st
	}
	rows, err := s.q.ListRecords(ctx, p)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	lk, err := s.lookupOptions(ctx, false)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.RecordsPage(views.RecordsListData{
		Rows: rows, Query: r.URL.Query(), Sites: lk.Sites, Contractors: lk.Contractors,
	}))
}

// ---------------------------------------------------------------- create

// recordSource is the work order (and finding) a new record is about.
type recordSource struct {
	WO      gen.GetWorkOrderRow
	Finding *gen.GetFindingRow
}

// recordSourceFrom reads ?finding= or ?work_order= (or the posted fields).
func (s *Server) recordSourceFrom(ctx context.Context, findingID, woID *int64) (recordSource, error) {
	var src recordSource
	if findingID != nil {
		f, err := s.q.GetFinding(ctx, *findingID)
		if err != nil {
			return src, err
		}
		src.Finding = &f
		woID = &f.WorkOrderID
	}
	if woID == nil {
		return src, pgx.ErrNoRows
	}
	wo, err := s.q.GetWorkOrder(ctx, *woID)
	if err != nil {
		return src, err
	}
	src.WO = wo
	return src, nil
}

func (s *Server) recordNew(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	src, err := s.recordSourceFrom(ctx, queryID(r, "finding"), queryID(r, "work_order"))
	if err != nil {
		if isNoRows(err) {
			s.badRequest(w, r, appctx.T(ctx, "يُحرَّر المحضر من صفحة أمر العمل أو من الملاحظة."))
			return
		}
		s.serverError(w, r, err)
		return
	}
	v := views.RecordFormValues{
		OccurredAt: time.Now().In(dates.Riyadh).Format(localDateTime), Location: src.WO.Location,
	}
	if src.Finding != nil {
		v.Description = src.Finding.Description
		v.ActionRequired = src.Finding.CorrectiveAction
	}
	s.render(w, r, http.StatusOK, views.RecordForm(views.RecordFormData{WO: src.WO, Finding: src.Finding, V: v}))
}

// readRecordForm reads and checks the record fields.
func readRecordForm(ctx context.Context, f *form) (views.RecordFormValues, domain.RecordInput) {
	v := views.RecordFormValues{
		OccurredAt: f.Str("occurred_at"), Location: f.Str("location"), ViolationType: f.Str("violation_type"),
		Description: f.Str("description"), ActionRequired: f.Str("action_required"),
	}
	v.ViolationOther = f.Other("violation_type", v.ViolationType)
	v.Witnesses = f.People("witness")
	f.MaxLen("location", 200)
	f.MaxLen("description", 4000)
	f.MaxLen("action_required", 2000)
	in := domain.RecordInput{ViolationType: v.ViolationType, Description: v.Description}
	if t, err := time.ParseInLocation(localDateTime, v.OccurredAt, dates.Riyadh); err == nil {
		in.OccurredAt = &t
	}
	for k, msg := range domain.ValidateRecord(in, time.Now()) {
		if _, set := f.Errors[k]; !set {
			f.Errors[k] = appctx.T(ctx, msg)
		}
	}
	return v, in
}

func (s *Server) recordCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 9*s.cfg.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.badRequest(w, r, appctx.T(ctx, "الملف كبير جداً أو غير صالح"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f := newForm(r)
	src, err := s.recordSourceFrom(ctx, f.OptID("finding_id"), f.OptID("work_order_id"))
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	v, in := readRecordForm(ctx, f)
	if !f.Valid() {
		s.render(w, r, http.StatusUnprocessableEntity, views.RecordForm(views.RecordFormData{WO: src.WO, Finding: src.Finding, V: v, Errors: f.Errors}))
		return
	}
	var findingID *int64
	if src.Finding != nil {
		findingID = &src.Finding.ID
	}
	var rec gen.ViolationRecord
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		rec, err = q.CreateRecord(ctx, gen.CreateRecordParams{
			WorkOrderID: src.WO.ID, FindingID: findingID, SiteID: src.WO.SiteID, Location: v.Location,
			ContractorID: src.WO.ContractorID, OccurredAt: *in.OccurredAt, ViolationType: v.ViolationType,
			ViolationTypeOther: v.ViolationOther, Description: v.Description, ActionRequired: v.ActionRequired,
			CreatedBy: currentUserID(ctx),
		})
		if err != nil {
			return err
		}
		if err := saveRecordWitnesses(ctx, q, rec.ID, v.Witnesses); err != nil {
			return err
		}
		s.audit(ctx, q, "violation_record", rec.ID, "created", map[string]any{"ref": rec.Ref, "work_order": src.WO.Ref})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.saveRecordPhotos(ctx, r, rec.ID); err != nil {
		s.flash(ctx, photoError(ctx, err), "warn")
	} else {
		s.flash(ctx, appctx.T(ctx, "تم حفظ المحضر. راجعه ثم وقّعه مع ممثل المقاول."), "ok")
	}
	http.Redirect(w, r, "/records/"+idStr(rec.ID), http.StatusSeeOther)
}

func saveRecordWitnesses(ctx context.Context, q *gen.Queries, id int64, people []domain.Person) error {
	if err := q.DeleteRecordWitnesses(ctx, id); err != nil {
		return err
	}
	for i, p := range people {
		if err := q.AddRecordWitness(ctx, gen.AddRecordWitnessParams{
			RecordID: id, Pos: int32(i + 1), Name: p.Name, Phone: p.Phone, //nolint:gosec // at most MaxPeople
		}); err != nil {
			return err
		}
	}
	return nil
}

func photoError(ctx context.Context, err error) string {
	if errors.Is(err, storage.ErrUnsupportedType) {
		return appctx.T(ctx, "الملف ليس صورة مدعومة (JPG أو PNG أو WEBP)")
	}
	return appctx.T(ctx, "تعذّر رفع الصورة. حاول مرة أخرى.")
}

// ---------------------------------------------------------------- show

func (s *Server) loadRecord(w http.ResponseWriter, r *http.Request) (gen.GetRecordRow, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return gen.GetRecordRow{}, false
	}
	rec, err := s.q.GetRecord(r.Context(), id)
	if err != nil {
		s.dbError(w, r, err)
		return rec, false
	}
	return rec, true
}

func (s *Server) recordShowData(ctx context.Context, rec gen.GetRecordRow) (views.RecordShowData, error) {
	d := views.RecordShowData{R: rec, Sign: views.SignForm{Values: map[string]string{}}}
	var err error
	if d.Witnesses, err = s.q.ListRecordWitnesses(ctx, rec.ID); err != nil {
		return d, err
	}
	if d.Photos, err = s.q.ListAttachmentsByRecord(ctx, &rec.ID); err != nil {
		return d, err
	}
	if d.Signatures, err = s.q.ListSignaturesByRecord(ctx, &rec.ID); err != nil {
		return d, err
	}
	if u := appctx.User(ctx); u != nil {
		d.HasSavedSig = u.SignatureKey != nil
	}
	return d, nil
}

func (s *Server) renderRecord(w http.ResponseWriter, r *http.Request, status int, rec gen.GetRecordRow, sign views.SignForm, errs map[string]string) {
	d, err := s.recordShowData(r.Context(), rec)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if sign.Values != nil {
		d.Sign = sign
	}
	d.Errors = errs
	s.render(w, r, status, views.RecordShow(d))
}

func (s *Server) recordShow(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	s.renderRecord(w, r, http.StatusOK, rec, views.SignForm{}, nil)
}

// ---------------------------------------------------------------- edit (draft only)

func (s *Server) recordEdit(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	if !domain.RecordEditable(rec.Status) {
		s.badRequest(w, r, appctx.T(ctx, "المحضر موقّع ولا يمكن تعديله."))
		return
	}
	src, err := s.recordSourceFrom(ctx, rec.FindingID, &rec.WorkOrderID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	ws, err := s.q.ListRecordWitnesses(ctx, rec.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	v := views.RecordFormValues{
		OccurredAt: rec.OccurredAt.In(dates.Riyadh).Format(localDateTime), Location: rec.Location,
		ViolationType: rec.ViolationType, ViolationOther: rec.ViolationTypeOther,
		Description: rec.Description, ActionRequired: rec.ActionRequired,
	}
	for _, x := range ws {
		v.Witnesses = append(v.Witnesses, domain.Person{Name: x.Name, Phone: x.Phone})
	}
	s.render(w, r, http.StatusOK, views.RecordForm(views.RecordFormData{ID: rec.ID, WO: src.WO, Finding: src.Finding, V: v}))
}

func (s *Server) recordUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	if !domain.RecordEditable(rec.Status) {
		s.badRequest(w, r, appctx.T(ctx, "المحضر موقّع ولا يمكن تعديله."))
		return
	}
	f := newForm(r)
	v, in := readRecordForm(ctx, f)
	if !f.Valid() {
		src, err := s.recordSourceFrom(ctx, rec.FindingID, &rec.WorkOrderID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, views.RecordForm(views.RecordFormData{ID: rec.ID, WO: src.WO, Finding: src.Finding, V: v, Errors: f.Errors}))
		return
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.UpdateRecord(ctx, gen.UpdateRecordParams{
			ID: rec.ID, Location: v.Location, OccurredAt: *in.OccurredAt, ViolationType: v.ViolationType,
			ViolationTypeOther: v.ViolationOther, Description: v.Description, ActionRequired: v.ActionRequired,
		}); err != nil {
			return err
		}
		if err := saveRecordWitnesses(ctx, q, rec.ID, v.Witnesses); err != nil {
			return err
		}
		s.audit(ctx, q, "violation_record", rec.ID, "updated", nil)
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم حفظ التعديلات"), "ok")
	http.Redirect(w, r, "/records/"+idStr(rec.ID), http.StatusSeeOther)
}

func (s *Server) recordDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	if !domain.RecordEditable(rec.Status) {
		s.badRequest(w, r, appctx.T(ctx, "المحضر موقّع ولا يمكن حذفه."))
		return
	}
	photos, err := s.q.ListAttachmentsByRecord(ctx, &rec.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.q.DeleteRecord(ctx, rec.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, p := range photos {
		_ = s.store.Delete(ctx, p.StorageKey)
	}
	s.audit(ctx, s.q, "violation_record", rec.ID, "deleted", map[string]any{"ref": rec.Ref})
	s.flash(ctx, appctx.T(ctx, "حُذفت مسودة المحضر"), "")
	http.Redirect(w, r, "/work-orders/"+idStr(rec.WorkOrderID), http.StatusSeeOther)
}

// ---------------------------------------------------------------- photos (draft only)

func (s *Server) recordPhotoUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 9*s.cfg.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.badRequest(w, r, appctx.T(ctx, "الملف كبير جداً أو غير صالح"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	if !domain.RecordEditable(rec.Status) {
		s.badRequest(w, r, appctx.T(ctx, "المحضر موقّع ولا يمكن تعديله."))
		return
	}
	if err := s.saveRecordPhotos(ctx, r, rec.ID); err != nil {
		s.renderRecord(w, r, http.StatusUnprocessableEntity, rec, views.SignForm{}, map[string]string{"photos": photoError(ctx, err)})
		return
	}
	s.flash(ctx, appctx.T(ctx, "تمت إضافة الصور"), "ok")
	http.Redirect(w, r, "/records/"+idStr(rec.ID), http.StatusSeeOther)
}

func (s *Server) recordPhotoDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	aid, ok := pathID(r, "aid")
	if !ok {
		s.notFound(w, r)
		return
	}
	a, err := s.q.GetAttachment(ctx, aid)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	if a.ViolationRecordID == nil || *a.ViolationRecordID != rec.ID {
		s.notFound(w, r)
		return
	}
	if !domain.RecordEditable(rec.Status) {
		s.badRequest(w, r, appctx.T(ctx, "المحضر موقّع ولا يمكن تعديله."))
		return
	}
	if err := s.q.DeleteAttachment(ctx, aid); err != nil {
		s.serverError(w, r, err)
		return
	}
	_ = s.store.Delete(ctx, a.StorageKey)
	s.audit(ctx, s.q, "attachment", aid, "deleted", map[string]any{"record": rec.ID})
	http.Redirect(w, r, "/records/"+idStr(rec.ID), http.StatusSeeOther)
}

func (s *Server) saveRecordPhotos(ctx context.Context, r *http.Request, id int64) error {
	if r.MultipartForm == nil {
		return nil
	}
	files := r.MultipartForm.File["photos"]
	if len(files) > 8 {
		files = files[:8]
	}
	for _, fh := range files {
		if err := s.saveRecordPhoto(ctx, fh, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) saveRecordPhoto(ctx context.Context, fh *multipart.FileHeader, id int64) error {
	file, err := fh.Open()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	key, size, ctype, err := s.store.Save(ctx, file)
	if err != nil {
		return err
	}
	name := filepath.Base(fh.Filename)
	if len(name) > 200 {
		name = name[:200]
	}
	a, err := s.q.CreateAttachment(ctx, gen.CreateAttachmentParams{Kind: "photo",
		ViolationRecordID: &id, StorageKey: key, Filename: name, ContentType: ctype, SizeBytes: size,
		UploadedBy: currentUserID(ctx), Purpose: "violation_record",
	})
	if err != nil {
		_ = s.store.Delete(ctx, key)
		return err
	}
	s.audit(ctx, s.q, "attachment", a.ID, "uploaded", map[string]any{"record": id})
	return nil
}

// ---------------------------------------------------------------- sign

// recordSignKeys are the sign-off fields kept when the form is shown again.
var recordSignKeys = []string{
	"sig_inspector_method", "sig_inspector_data", "rep_choice", "rep_absent_reason",
	"sig_rep_method", "sig_rep_data", "sig_rep_name", "sig_rep_reservations",
}

// recordSign seals the record: the inspector signs, and the contractor's
// representative signs (with optional reservations) or is recorded as
// refusing, with the reason. All in one transaction; after it the record
// can't change.
func (s *Server) recordSign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	if !domain.RecordEditable(rec.Status) {
		s.badRequest(w, r, appctx.T(ctx, "المحضر موقّع مسبقاً."))
		return
	}
	form := views.SignForm{Values: map[string]string{}}
	for _, k := range recordSignKeys {
		form.Values[k] = r.PostFormValue(k)
	}
	insp, errs := s.readSignature(ctx, r, "sig_inspector", domain.SignRecordInspector, appctx.User(ctx))
	choice := strings.TrimSpace(r.PostFormValue("rep_choice"))
	reason := strings.Join(strings.Fields(r.PostFormValue("rep_absent_reason")), " ")
	if e := domain.ValidateRecordRep(choice, reason); e != "" {
		errs["rep_choice"] = appctx.T(ctx, e)
	}
	var rep *signPart
	if choice == domain.RecordRepNow {
		sp, repErrs := s.readSignature(ctx, r, "sig_rep", domain.SignRecordRep, nil)
		rep = &sp
		for k, v := range repErrs {
			errs[k] = v
		}
	} else {
		reason = strings.TrimSpace(reason)
	}
	if len(errs) > 0 {
		form.Errors = errs
		s.renderRecord(w, r, http.StatusUnprocessableEntity, rec, form, nil)
		return
	}
	var files []string
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetRecord(ctx, rec.ID)
		if err != nil {
			return err
		}
		if !domain.RecordEditable(cur.Status) {
			return errRecordSigned
		}
		p, err := recordPayload(ctx, q, rec.ID)
		if err != nil {
			return err
		}
		target := sealTarget{WorkOrderID: rec.WorkOrderID, RecordID: &rec.ID, Record: &p}
		isig, err := s.createSignature(ctx, q, r, insp, target, &files)
		if err != nil {
			return err
		}
		refused := ""
		if rep != nil {
			target.Countersigns = isig.ContentHash
			if _, err := s.createSignature(ctx, q, r, *rep, target, &files); err != nil {
				return err
			}
		} else {
			refused = reason
		}
		if err := q.SignRecord(ctx, gen.SignRecordParams{ID: rec.ID, RepRefusedReason: refused}); err != nil {
			return err
		}
		s.audit(ctx, q, "violation_record", rec.ID, "signed", map[string]any{"ref": rec.Ref, "rep_signed": rep != nil})
		return nil
	})
	if err != nil {
		s.dropFiles(ctx, files)
		if errors.Is(err, errRecordSigned) || isUniqueViolation(err) {
			s.flash(ctx, appctx.T(ctx, "المحضر موقّع مسبقاً."), "warn")
			http.Redirect(w, r, "/records/"+idStr(rec.ID), http.StatusSeeOther)
			return
		}
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم توقيع المحضر وحفظه"), "ok")
	http.Redirect(w, r, "/records/"+idStr(rec.ID), http.StatusSeeOther)
}

// ---------------------------------------------------------------- print

func (s *Server) recordPrint(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rec, ok := s.loadRecord(w, r)
	if !ok {
		return
	}
	d, err := s.recordShowData(ctx, rec)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	pd := views.RecordPrintData{RecordShowData: d, Printed: time.Now().In(dates.Riyadh)}
	if u := appctx.User(ctx); u != nil {
		pd.PrintedBy = u.Name
	}
	for _, sg := range d.Signatures {
		if sg.Purpose == domain.SignRecordInspector && sg.VerifyCode != nil {
			pd.VerifyCode = *sg.VerifyCode
			if png, err := qrPNG(baseURL(r)+"/verify/"+*sg.VerifyCode, 240); err == nil {
				pd.VerifyQR = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
			}
		}
	}
	s.render(w, r, http.StatusOK, views.RecordPrint(pd))
}
