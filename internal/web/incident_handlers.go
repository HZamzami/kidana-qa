package web

import (
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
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

// Safety incident reports (near miss / LTA). Staff file and investigate them;
// contractor users can read the ones on their own work orders. Reports never
// change scores or acceptance; their corrective actions are findings.

const notifyIncidentReported = "incident_reported"

// datetime-local value in Riyadh time.
const localDateTime = "2006-01-02T15:04"

// ---------------------------------------------------------------- new / create

// incidentNew shows the report form. A report may stand alone (/incidents/new)
// or start from a work order (?work_order=ID, or the older
// /work-orders/{id}/incidents/new) and an inspection (?inspection=ID); then
// the site, system and contractor come from the work order.
func (s *Server) incidentNew(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	woID := queryID(r, "work_order")
	if id, ok := pathID(r, "id"); ok {
		woID = &id
	}
	v := views.IncidentFormValues{
		OccurredAt: time.Now().In(dates.Riyadh).Format(localDateTime),
		Kind:       r.URL.Query().Get("kind"),
	}
	var insp *gen.GetInspectionRow
	if woID != nil {
		wo, err := s.q.GetWorkOrder(ctx, *woID)
		if err != nil {
			s.dbError(w, r, err)
			return
		}
		v.WoRef, v.Location, v.SiteID, v.SystemID = wo.Ref, wo.Location, idStr(wo.SiteID), idStr(wo.SystemID)
		if wo.ContractorID != nil {
			v.ContractorID = idStr(*wo.ContractorID)
		}
		if id := queryID(r, "inspection"); id != nil {
			in, err := s.q.GetInspection(ctx, *id)
			if err != nil || in.WorkOrderID != wo.ID {
				s.badRequest(w, r, appctx.T(ctx, "الفحص لا يتبع أمر العمل هذا"))
				return
			}
			insp = &in
		}
	}
	d, err := s.incidentFormData(ctx, 0, "", insp, v, nil)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.IncidentForm(d))
}

func (s *Server) incidentCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 6*s.cfg.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.badRequest(w, r, appctx.T(ctx, "الملف كبير جداً أو غير صالح"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f := newForm(r)
	v, in := readIncidentForm(f)
	wo, err := s.incidentWorkOrder(ctx, f, v.WoRef)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var insp *gen.GetInspectionRow
	if id := f.OptID("inspection_id"); id != nil && wo != nil {
		if got, err := s.q.GetInspection(ctx, *id); err == nil && got.WorkOrderID == wo.ID {
			insp = &got
		}
	}
	ext := readExternalReport(f, "ext_")
	if !f.Valid() {
		d, err := s.incidentFormData(ctx, 0, "", insp, v, f.Errors)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, views.IncidentForm(d))
		return
	}
	var stage *gen.InspectionStage
	var inspID, woID *int64
	if insp != nil {
		stage, inspID = &insp.Stage, &insp.ID
	}
	if wo != nil {
		woID = &wo.ID
	}
	var created gen.Incident
	var extID *int64
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		created, err = q.CreateIncident(ctx, gen.CreateIncidentParams{
			WorkOrderID: woID, InspectionID: inspID, Stage: stage,
			SiteID: in.SiteID, SystemID: in.SystemID, ContractorID: in.ContractorID, ContractorName: in.ContractorName,
			Kind: gen.IncidentKind(in.Kind), OccurredAt: *in.OccurredAt, Location: v.Location,
			EventType: in.EventType, EventTypeOther: v.EventTypeOther, Description: in.Description,
			PotentialSeverity: in.PotentialSeverity, Likelihood: in.Likelihood,
			Risk:      domain.IncidentRisk(in.PotentialSeverity, in.Likelihood),
			HasInjury: in.HasInjury == "yes", PersonName: in.PersonName, PersonPhone: v.PersonPhone,
			Employer: in.Employer, EmployerOther: v.EmployerOther, JobTitle: v.JobTitle,
			InjuryType: in.InjuryType, InjuryTypeOther: v.InjuryTypeOther, BodyPart: in.BodyPart, Treatment: in.Treatment,
			DaysLost: int32p(in.DaysLost), WorkStopped: in.WorkStopped == "yes", ImmediateAction: v.ImmediateAction,
			Factors: nonNil(in.Factors), FactorsOther: v.FactorsOther, ReportedBy: currentUserID(ctx),
		})
		if err != nil {
			return err
		}
		if err := saveWitnesses(ctx, q, created.ID, v.Witnesses); err != nil {
			return err
		}
		if ext.filled() {
			x, err := q.CreateExternalReport(ctx, ext.params(created.ID, currentUserID(ctx)))
			if err != nil {
				return err
			}
			extID = &x.ID
		}
		s.audit(ctx, q, "incident", created.ID, "created", map[string]any{"ref": created.Ref, "kind": in.Kind, "work_order": v.WoRef})
		admins, err := q.ListAdmins(ctx)
		if err != nil {
			return err
		}
		ids := make([]int64, len(admins))
		for i, a := range admins {
			ids[i] = a.ID
		}
		s.notify(ctx, q, ids, note{
			kind: notifyIncidentReported, link: "/incidents/" + idStr(created.ID), dedupe: "incident:" + idStr(created.ID),
			params: map[string]string{"ref": created.Ref, "wo": v.WoRef, "kind": in.Kind, "desc": clip(in.Description, 80)},
		})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Files are best effort after the report is safe in the database.
	photoErr := s.saveIncidentPhotos(ctx, r, created.ID)
	var fileErr error
	if extID != nil {
		fileErr = s.saveExternalFile(ctx, r, "ext_file", created.ID, *extID)
	}
	if photoErr != nil || fileErr != nil {
		s.flash(ctx, appctx.Tf(ctx, "تم حفظ البلاغ %s، لكن تعذّر رفع بعض الملفات. أضفها من صفحة البلاغ.", created.Ref), "warn")
		http.Redirect(w, r, "/incidents/"+idStr(created.ID), http.StatusSeeOther)
		return
	}
	s.flash(ctx, appctx.Tf(ctx, "تم حفظ البلاغ %s", created.Ref), "ok")
	if insp != nil && insp.Status == gen.InspectionStatusDraft {
		// Back to the inspection so the inspector can sign and submit.
		http.Redirect(w, r, "/inspections/"+idStr(insp.ID), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/incidents/"+idStr(created.ID), http.StatusSeeOther)
}

// incidentWorkOrder finds the optional work order typed on the form (its
// number or Maximo number). A number that matches nothing is an error.
func (s *Server) incidentWorkOrder(ctx context.Context, f *form, ref string) (*gen.WorkOrder, error) {
	if ref == "" {
		return nil, nil
	}
	wo, err := s.q.FindWorkOrderByAnyRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		f.Errors["wo_ref"] = appctx.T(ctx, "لا يوجد أمر عمل بهذا الرقم. اتركه فارغاً إن لم يكن البلاغ على أمر عمل.")
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &wo, nil
}

func saveWitnesses(ctx context.Context, q *gen.Queries, incidentID int64, people []domain.Person) error {
	if err := q.DeleteIncidentWitnesses(ctx, incidentID); err != nil {
		return err
	}
	for i, p := range people {
		if err := q.AddIncidentWitness(ctx, gen.AddIncidentWitnessParams{
			IncidentID: incidentID, Pos: int32(i + 1), Name: p.Name, Phone: p.Phone, //nolint:gosec // at most MaxPeople
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) incidentFormData(ctx context.Context, id int64, ref string, insp *gen.GetInspectionRow, v views.IncidentFormValues, errs map[string]string) (views.IncidentFormData, error) {
	lk, err := s.lookupOptions(ctx, true)
	if err != nil {
		return views.IncidentFormData{}, err
	}
	d := views.IncidentFormData{IncidentID: id, Ref: ref, V: v, Errors: errs,
		Sites: lk.Sites, Systems: lk.Systems, Contractors: lk.Contractors}
	if insp != nil {
		d.InspectionID, d.Stage, d.WorkOrderID = insp.ID, string(insp.Stage), insp.WorkOrderID
	}
	return d, nil
}

// readIncidentForm reads and validates the report form into f.Errors.
func readIncidentForm(f *form) (views.IncidentFormValues, domain.IncidentInput) {
	ctx := f.r.Context()
	v := views.IncidentFormValues{
		Kind: f.Str("kind"), OccurredAt: f.Str("occurred_at"), Location: f.Str("location"),
		WoRef: f.Str("wo_ref"), SiteID: f.Str("site_id"), SystemID: f.Str("system_id"), ContractorID: f.Str("contractor_id"),
		EventType: f.Str("event_type"), Description: f.Str("description"),
		PotentialSeverity: f.Str("potential_severity"), Likelihood: f.Str("likelihood"),
		HasInjury: f.Str("has_injury"), PersonName: f.Str("person_name"), PersonPhone: f.Str("person_phone"),
		Employer: f.Str("employer"), JobTitle: f.Str("job_title"),
		InjuryType: f.Str("injury_type"), BodyPart: f.Str("body_part"), Treatment: f.Str("treatment"),
		DaysLost:    domain.ASCIIDigits(f.Str("days_lost")),
		WorkStopped: f.Str("work_stopped"), ImmediateAction: f.Str("immediate_action"),
		Factors: f.r.PostForm["factors"], Witnesses: f.People("witness"),
	}
	in := domain.IncidentInput{
		Kind: v.Kind, EventType: v.EventType, Description: v.Description,
		PotentialSeverity: v.PotentialSeverity, Likelihood: v.Likelihood, HasInjury: v.HasInjury,
		PersonName: v.PersonName, Employer: v.Employer, InjuryType: v.InjuryType, BodyPart: v.BodyPart,
		Treatment: v.Treatment, WorkStopped: v.WorkStopped, Factors: v.Factors,
		SiteID: f.ReqID("site_id", appctx.T(ctx, "الموقع")), SystemID: f.OptID("system_id"),
	}
	if v.ContractorID == domain.OtherKey {
		v.ContractorOther = f.Other("contractor", v.ContractorID)
		in.ContractorName = v.ContractorOther
	} else {
		in.ContractorID = f.OptID("contractor_id")
	}
	if t, err := time.ParseInLocation(localDateTime, v.OccurredAt, dates.Riyadh); err == nil {
		in.OccurredAt = &t
	}
	if v.Kind != domain.IncidentLTA { // the LTA section is hidden; drop what it held
		v.HasInjury, in.HasInjury, v.DaysLost = "", "", ""
	}
	if in.HasInjury != "yes" { // nobody hurt: no injured person
		v.PersonName, v.PersonPhone, v.Employer, v.JobTitle, v.InjuryType, v.BodyPart, v.Treatment =
			"", "", "", "", "", "", ""
		in.PersonName, in.Employer, in.InjuryType, in.BodyPart, in.Treatment = "", "", "", "", ""
	}
	if v.Kind != domain.IncidentNearMiss {
		v.PotentialSeverity, v.Likelihood = "", ""
		in.PotentialSeverity, in.Likelihood = "", ""
	}
	if v.DaysLost != "" {
		if n, err := strconv.Atoi(v.DaysLost); err == nil {
			in.DaysLost = &n
		} else {
			f.Errors["days_lost"] = appctx.T(ctx, "أدخل رقماً صحيحاً")
		}
	}
	for field, msg := range domain.ValidateIncident(in, time.Now()) {
		f.Errors[field] = appctx.T(ctx, msg)
	}
	v.EventTypeOther = f.Other("event_type", v.EventType)
	v.EmployerOther = f.Other("employer", v.Employer)
	v.InjuryTypeOther = f.Other("injury_type", v.InjuryType)
	v.FactorsOther = f.OtherIn("factors", v.Factors)
	if v.PersonPhone != "" {
		v.PersonPhone = f.Phone("person_phone")
	}
	f.MaxLen("description", 2000)
	f.MaxLen("location", 200)
	f.MaxLen("immediate_action", 1000)
	f.MaxLen("person_name", 120)
	f.MaxLen("job_title", 80)
	f.MaxLen("wo_ref", 60)
	return v, in
}

func int32p(n *int) *int32 {
	if n == nil {
		return nil
	}
	v := int32(*n) //nolint:gosec // validated to 0..180
	return &v
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ---------------------------------------------------------------- show / edit

func (s *Server) loadIncident(w http.ResponseWriter, r *http.Request) (gen.GetIncidentRow, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return gen.GetIncidentRow{}, false
	}
	n, err := s.q.GetIncident(r.Context(), id)
	if err != nil {
		s.dbError(w, r, err)
		return n, false
	}
	return n, true
}

func (s *Server) incidentShow(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	s.renderIncident(w, r, http.StatusOK, n, closeValues(n), views.IncidentActionValues{}, nil)
}

func closeValues(n gen.GetIncidentRow) views.IncidentCloseValues {
	v := views.IncidentCloseValues{ClosureNote: n.ClosureNote}
	if n.DaysLost != nil {
		v.DaysLost = strconv.Itoa(int(*n.DaysLost))
	}
	return v
}

func (s *Server) renderIncident(w http.ResponseWriter, r *http.Request, status int, n gen.GetIncidentRow,
	cl views.IncidentCloseValues, act views.IncidentActionValues, errs map[string]string) {
	s.renderIncidentWith(w, r, status, n, cl, act, views.ExternalReportValues{}, errs)
}

func (s *Server) renderIncidentWith(w http.ResponseWriter, r *http.Request, status int, n gen.GetIncidentRow,
	cl views.IncidentCloseValues, act views.IncidentActionValues, ext views.ExternalReportValues, errs map[string]string) {
	ctx := r.Context()
	photos, err := s.q.ListAttachmentsByIncident(ctx, &n.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	actions, err := s.q.ListFindingsByIncident(ctx, &n.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	ws, err := s.q.ListIncidentWitnesses(ctx, n.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	reports, err := s.q.ListExternalReports(ctx, n.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var people []domain.Person
	for _, w := range ws {
		people = append(people, domain.Person{Name: w.Name, Phone: w.Phone})
	}
	s.render(w, r, status, views.IncidentShow(views.IncidentShowData{
		N: n, Photos: photos, Actions: actions, Close: cl, Act: act, Errors: errs,
		Witnesses: people, Reports: reports, Ext: ext,
		CanDelete: appctx.CanEdit(ctx) && domain.IncidentDeletable(string(n.Status), deref(n.ReportedBy), deref(currentUserID(ctx)), appctx.IsAdmin(ctx)),
	}))
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

func (s *Server) incidentEdit(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if n.Status == gen.IncidentStatusClosed {
		s.badRequest(w, r, appctx.T(r.Context(), "البلاغ مغلق. أعد فتحه أولاً."))
		return
	}
	v, err := s.incidentValues(r.Context(), n)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.renderIncidentEdit(w, r, http.StatusOK, n, v, nil)
}

func (s *Server) renderIncidentEdit(w http.ResponseWriter, r *http.Request, status int, n gen.GetIncidentRow, v views.IncidentFormValues, errs map[string]string) {
	d, err := s.incidentFormData(r.Context(), n.ID, n.Ref, nil, v, errs)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if n.Stage != nil {
		d.Stage = string(*n.Stage)
	}
	s.render(w, r, status, views.IncidentForm(d))
}

func (s *Server) incidentValues(ctx context.Context, n gen.GetIncidentRow) (views.IncidentFormValues, error) {
	v := views.IncidentFormValues{
		Kind: string(n.Kind), OccurredAt: n.OccurredAt.In(dates.Riyadh).Format(localDateTime), Location: n.Location,
		WoRef: n.WoRef, SiteID: idStr(n.SiteID),
		EventType: n.EventType, EventTypeOther: n.EventTypeOther, Description: n.Description,
		PotentialSeverity: n.PotentialSeverity, Likelihood: n.Likelihood,
		PersonName: n.PersonName, PersonPhone: n.PersonPhone, Employer: n.Employer, EmployerOther: n.EmployerOther,
		JobTitle: n.JobTitle, InjuryType: n.InjuryType, InjuryTypeOther: n.InjuryTypeOther, BodyPart: n.BodyPart,
		Treatment: n.Treatment, ImmediateAction: n.ImmediateAction, Factors: n.Factors, FactorsOther: n.FactorsOther,
		WorkStopped: "no",
	}
	if n.SystemID != nil {
		v.SystemID = idStr(*n.SystemID)
	}
	switch {
	case n.ContractorID != nil:
		v.ContractorID = idStr(*n.ContractorID)
	case n.ContractorName != "":
		v.ContractorID, v.ContractorOther = domain.OtherKey, n.ContractorName
	}
	if n.Kind == gen.IncidentKindLta {
		v.HasInjury = "no"
		if n.HasInjury {
			v.HasInjury = "yes"
		}
	}
	if n.WorkStopped {
		v.WorkStopped = "yes"
	}
	if n.DaysLost != nil {
		v.DaysLost = strconv.Itoa(int(*n.DaysLost))
	}
	ws, err := s.q.ListIncidentWitnesses(ctx, n.ID)
	if err != nil {
		return v, err
	}
	for _, w := range ws {
		v.Witnesses = append(v.Witnesses, domain.Person{Name: w.Name, Phone: w.Phone})
	}
	return v, nil
}

func (s *Server) incidentUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if n.Status == gen.IncidentStatusClosed {
		s.badRequest(w, r, appctx.T(ctx, "البلاغ مغلق. أعد فتحه أولاً."))
		return
	}
	_ = r.ParseForm()
	f := newForm(r)
	v, in := readIncidentForm(f)
	wo, err := s.incidentWorkOrder(ctx, f, v.WoRef)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !f.Valid() {
		s.renderIncidentEdit(w, r, http.StatusUnprocessableEntity, n, v, f.Errors)
		return
	}
	var woID *int64
	if wo != nil {
		woID = &wo.ID
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.UpdateIncident(ctx, gen.UpdateIncidentParams{
			ID: n.ID, Kind: gen.IncidentKind(in.Kind), OccurredAt: *in.OccurredAt, Location: v.Location,
			WorkOrderID: woID, SiteID: in.SiteID, SystemID: in.SystemID, ContractorID: in.ContractorID, ContractorName: in.ContractorName,
			EventType: in.EventType, EventTypeOther: v.EventTypeOther, Description: in.Description,
			PotentialSeverity: in.PotentialSeverity, Likelihood: in.Likelihood,
			Risk:      domain.IncidentRisk(in.PotentialSeverity, in.Likelihood),
			HasInjury: in.HasInjury == "yes", PersonName: in.PersonName, PersonPhone: v.PersonPhone,
			Employer: in.Employer, EmployerOther: v.EmployerOther, JobTitle: v.JobTitle,
			InjuryType: in.InjuryType, InjuryTypeOther: v.InjuryTypeOther, BodyPart: in.BodyPart, Treatment: in.Treatment,
			DaysLost: int32p(in.DaysLost), WorkStopped: in.WorkStopped == "yes", ImmediateAction: v.ImmediateAction,
			Factors: nonNil(in.Factors), FactorsOther: v.FactorsOther,
		}); err != nil {
			return err
		}
		if err := saveWitnesses(ctx, q, n.ID, v.Witnesses); err != nil {
			return err
		}
		s.audit(ctx, q, "incident", n.ID, "updated", map[string]any{"ref": n.Ref})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم حفظ التعديلات"), "ok")
	http.Redirect(w, r, "/incidents/"+idStr(n.ID), http.StatusSeeOther)
}

// ---------------------------------------------------------------- investigation

func (s *Server) incidentClose(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if n.Status == gen.IncidentStatusClosed {
		http.Redirect(w, r, "/incidents/"+idStr(n.ID), http.StatusSeeOther)
		return
	}
	_ = r.ParseForm()
	f := newForm(r)
	v := views.IncidentCloseValues{DaysLost: domain.ASCIIDigits(f.Str("days_lost")), ClosureNote: f.Str("closure_note")}
	var days *int // near misses have none
	if n.Kind == gen.IncidentKindLta && v.DaysLost != "" {
		if d, err := strconv.Atoi(v.DaysLost); err == nil {
			days = &d
		} else {
			f.Errors["days_lost"] = appctx.T(ctx, "أدخل رقماً صحيحاً")
		}
	}
	if _, bad := f.Errors["days_lost"]; !bad {
		for field, msg := range domain.ValidateIncidentClose(string(n.Kind), n.HasInjury, v.ClosureNote, days) {
			f.Errors[field] = appctx.T(ctx, msg)
		}
	}
	f.MaxLen("closure_note", 1500)
	if !f.Valid() {
		s.renderIncident(w, r, http.StatusUnprocessableEntity, n, v, views.IncidentActionValues{}, f.Errors)
		return
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.CloseIncident(ctx, gen.CloseIncidentParams{
			ID: n.ID, DaysLost: int32p(days), ClosureNote: v.ClosureNote, ClosedBy: currentUserID(ctx),
		}); err != nil {
			return err
		}
		s.audit(ctx, q, "incident", n.ID, "closed", nil)
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم إغلاق البلاغ"), "ok")
	http.Redirect(w, r, "/incidents/"+idStr(n.ID), http.StatusSeeOther)
}

// incidentReopen opens a closed report again, e.g. to correct the days lost.
func (s *Server) incidentReopen(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if n.Status == gen.IncidentStatusClosed {
		err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
			q := s.q.WithTx(tx)
			if err := q.ReopenIncident(ctx, n.ID); err != nil {
				return err
			}
			s.audit(ctx, q, "incident", n.ID, "reopened", nil)
			return nil
		})
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.flash(ctx, appctx.T(ctx, "أُعيد فتح البلاغ"), "ok")
	}
	http.Redirect(w, r, "/incidents/"+idStr(n.ID), http.StatusSeeOther)
}

// incidentAction raises a finding as a corrective action for the incident.
// It follows the normal finding workflow and blocks acceptance while open.
func (s *Server) incidentAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if n.WorkOrderID == nil {
		s.badRequest(w, r, appctx.T(ctx, "اربط البلاغ بأمر عمل أولاً (من «تعديل البلاغ») لإضافة إجراءات تصحيحية."))
		return
	}
	woID := *n.WorkOrderID
	_ = r.ParseForm()
	f := newForm(r)
	act := views.IncidentActionValues{
		Description: f.Required("action_description", appctx.T(ctx, "وصف الملاحظة")),
		Action:      f.Required("corrective_action", appctx.T(ctx, "الإجراء التصحيحي")),
		Owner:       f.Str("owner"), DueDate: f.Str("due_date"),
	}
	due := f.OptDate("due_date")
	f.MaxLen("action_description", 1500)
	f.MaxLen("corrective_action", 1000)
	f.MaxLen("owner", 80)
	if !f.Valid() {
		s.renderIncident(w, r, http.StatusUnprocessableEntity, n, closeValues(n), act, f.Errors)
		return
	}
	sev := gen.FindingSeverityNormal
	if n.Kind == gen.IncidentKindLta || n.Risk == "high" {
		sev = gen.FindingSeverityCritical
	}
	if due == nil {
		if d, ok := domain.DueFrom(dates.Today(), "finding_"+string(sev), s.slaTargets(ctx)); ok {
			due = &d
		}
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		fd, err := q.CreateFinding(ctx, gen.CreateFindingParams{
			WorkOrderID: woID, Severity: sev, Description: act.Description, CorrectiveAction: act.Action,
			Owner: act.Owner, DueDate: due, CreatedBy: currentUserID(ctx),
		})
		if err != nil {
			return err
		}
		if err := q.SetFindingIncident(ctx, gen.SetFindingIncidentParams{ID: fd.ID, IncidentID: &n.ID}); err != nil {
			return err
		}
		s.audit(ctx, q, "finding", fd.ID, "created", map[string]any{"incident": n.Ref})
		return s.refreshWorkOrderStatus(ctx, q, woID)
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تمت إضافة الإجراء التصحيحي كملاحظة"), "ok")
	http.Redirect(w, r, "/incidents/"+idStr(n.ID)+"#actions", http.StatusSeeOther)
}

func (s *Server) incidentDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if !domain.IncidentDeletable(string(n.Status), deref(n.ReportedBy), deref(currentUserID(ctx)), appctx.IsAdmin(ctx)) {
		s.badRequest(w, r, appctx.T(ctx, "يمكن حذف البلاغ الجديد فقط، ومن قِبل من سجّله أو مدير النظام."))
		return
	}
	keys, err := s.q.ListIncidentFileKeys(ctx, &n.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteIncident(ctx, n.ID); err != nil {
			return err
		}
		s.audit(ctx, q, "incident", n.ID, "deleted", map[string]any{"ref": n.Ref, "work_order": n.WoRef})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, k := range keys {
		_ = s.store.Delete(ctx, k)
	}
	s.flash(ctx, appctx.Tf(ctx, "تم حذف البلاغ %s", n.Ref), "")
	if n.WorkOrderID != nil {
		http.Redirect(w, r, "/work-orders/"+idStr(*n.WorkOrderID), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/incidents", http.StatusSeeOther)
}

// ---------------------------------------------------------------- photos

func (s *Server) incidentPhotoUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 4*s.cfg.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.badRequest(w, r, appctx.T(ctx, "الملف كبير جداً أو غير صالح"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if err := s.saveIncidentPhotos(ctx, r, n.ID); err != nil {
		msg := appctx.T(ctx, "تعذّر رفع الصورة. حاول مرة أخرى.")
		if errors.Is(err, storage.ErrUnsupportedType) {
			msg = appctx.T(ctx, "الملف ليس صورة مدعومة (JPG أو PNG أو WEBP)")
		}
		s.renderIncident(w, r, http.StatusUnprocessableEntity, n, closeValues(n), views.IncidentActionValues{}, map[string]string{"photos": msg})
		return
	}
	s.flash(ctx, appctx.T(ctx, "تمت إضافة الصور"), "ok")
	http.Redirect(w, r, "/incidents/"+idStr(n.ID), http.StatusSeeOther)
}

func (s *Server) saveIncidentPhotos(ctx context.Context, r *http.Request, incidentID int64) error {
	if r.MultipartForm == nil {
		return nil
	}
	files := r.MultipartForm.File["photos"]
	if len(files) > 8 {
		files = files[:8]
	}
	for _, fh := range files {
		if err := s.saveIncidentPhoto(ctx, fh, incidentID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) saveIncidentPhoto(ctx context.Context, fh *multipart.FileHeader, incidentID int64) error {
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
		IncidentID: &incidentID, StorageKey: key, Filename: name, ContentType: ctype, SizeBytes: size,
		UploadedBy: currentUserID(ctx), Purpose: "incident",
	})
	if err != nil {
		_ = s.store.Delete(ctx, key)
		return err
	}
	s.audit(ctx, s.q, "attachment", a.ID, "uploaded", map[string]any{"incident": incidentID})
	return nil
}

// ---------------------------------------------------------------- list

func incidentsFilter(r *http.Request) gen.ListIncidentsParams {
	q := r.URL.Query()
	p := gen.ListIncidentsParams{
		SiteID: queryID(r, "site"), ContractorID: queryID(r, "contractor"), Q: queryStr(r, "q"),
		FromDate: queryDate(r, "from"), ToDate: queryDate(r, "to"),
	}
	if k := gen.IncidentKind(q.Get("kind")); k.Valid() {
		p.Kind = &k
	}
	switch st := q.Get("status"); {
	case st == "open":
		p.OpenOnly = true
	case slices.Contains(domain.IncidentStatusOrder, st):
		v := gen.IncidentStatus(st)
		p.Status = &v
	}
	return p
}

func (s *Server) incidentsList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.q.ListIncidents(ctx, incidentsFilter(r))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	lk, err := s.lookupOptions(ctx, false)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	d := views.IncidentsListData{Rows: rows, Query: r.URL.Query(), Sites: lk.Sites}
	d.Contractors = lk.Contractors
	s.render(w, r, http.StatusOK, views.IncidentsPage(d))
}

// ---------------------------------------------------------------- external reports

// externalInput is one external report (police, civil defence…) as typed.
type externalInput struct {
	views.ExternalReportValues
	date *time.Time
}

func (e externalInput) filled() bool { return e.Issuer != "" }

func (e externalInput) params(incidentID int64, by *int64) gen.CreateExternalReportParams {
	return gen.CreateExternalReportParams{
		IncidentID: incidentID, Issuer: e.Issuer, IssuerOther: e.IssuerOther, ReportNo: e.ReportNo,
		ReportDate: e.date, Note: e.Note, CreatedBy: by,
	}
}

// readExternalReport reads the external report fields named prefix+… . The
// whole report is optional: with no issuer chosen, the rest is ignored.
func readExternalReport(f *form, prefix string) externalInput {
	ctx := f.r.Context()
	e := externalInput{ExternalReportValues: views.ExternalReportValues{
		Issuer: f.Str(prefix + "issuer"), ReportNo: f.Str(prefix + "report_no"),
		ReportDate: f.Str(prefix + "report_date"), Note: f.Str(prefix + "note"),
	}}
	if e.Issuer == "" {
		if e.ReportNo != "" || e.ReportDate != "" || e.Note != "" {
			f.Errors[prefix+"issuer"] = appctx.T(ctx, "اختر الجهة التي أصدرت التقرير")
		}
		return e
	}
	if !slices.Contains(domain.ExternalIssuerOrder, e.Issuer) {
		f.Errors[prefix+"issuer"] = appctx.T(ctx, "قيمة غير صالحة")
	}
	e.IssuerOther = f.Other(prefix+"issuer", e.Issuer)
	e.date = f.OptDate(prefix + "report_date")
	f.MaxLen(prefix+"report_no", 60)
	f.MaxLen(prefix+"note", 500)
	return e
}

// incidentExternalAdd adds an external report (with an optional file) to a
// report from its page.
func (s *Server) incidentExternalAdd(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 2*s.cfg.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.badRequest(w, r, appctx.T(ctx, "الملف كبير جداً أو غير صالح"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	if n.Status == gen.IncidentStatusClosed {
		s.badRequest(w, r, appctx.T(ctx, "البلاغ مغلق. أعد فتحه أولاً."))
		return
	}
	f := newForm(r)
	e := readExternalReport(f, "ext_")
	if !e.filled() {
		f.Errors["ext_issuer"] = appctx.T(ctx, "اختر الجهة التي أصدرت التقرير")
	}
	if !f.Valid() {
		s.renderIncidentWith(w, r, http.StatusUnprocessableEntity, n, closeValues(n), views.IncidentActionValues{}, e.ExternalReportValues, f.Errors)
		return
	}
	x, err := s.q.CreateExternalReport(ctx, e.params(n.ID, currentUserID(ctx)))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "incident", n.ID, "external_report_added", map[string]any{"issuer": e.Issuer, "report_no": e.ReportNo})
	if err := s.saveExternalFile(ctx, r, "ext_file", n.ID, x.ID); err != nil {
		msg := appctx.T(ctx, "حُفظ التقرير، لكن تعذّر رفع الملف.")
		if errors.Is(err, storage.ErrUnsupportedType) {
			msg = appctx.T(ctx, "حُفظ التقرير، لكن الملف ليس صورة أو PDF.")
		}
		s.flash(ctx, msg, "warn")
	} else {
		s.flash(ctx, appctx.T(ctx, "تمت إضافة التقرير الخارجي"), "ok")
	}
	http.Redirect(w, r, "/incidents/"+idStr(n.ID)+"#external", http.StatusSeeOther)
}

func (s *Server) incidentExternalDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	rid, ok := pathID(r, "rid")
	if !ok {
		s.notFound(w, r)
		return
	}
	x, err := s.q.GetExternalReport(ctx, rid)
	if err != nil || x.IncidentID != n.ID {
		s.notFound(w, r)
		return
	}
	if n.Status == gen.IncidentStatusClosed {
		s.badRequest(w, r, appctx.T(ctx, "البلاغ مغلق. أعد فتحه أولاً."))
		return
	}
	keys, err := s.q.ListExternalReportFiles(ctx, &rid)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.q.DeleteExternalReport(ctx, rid); err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, k := range keys {
		_ = s.store.Delete(ctx, k)
	}
	s.audit(ctx, s.q, "incident", n.ID, "external_report_deleted", map[string]any{"issuer": x.Issuer, "report_no": x.ReportNo})
	s.flash(ctx, appctx.T(ctx, "تم حذف التقرير الخارجي"), "")
	http.Redirect(w, r, "/incidents/"+idStr(n.ID)+"#external", http.StatusSeeOther)
}

// saveExternalFile stores the file chosen in field (a photo or a PDF) for an
// external report. No file chosen is fine.
func (s *Server) saveExternalFile(ctx context.Context, r *http.Request, field string, incidentID, reportID int64) error {
	if r.MultipartForm == nil || len(r.MultipartForm.File[field]) == 0 {
		return nil
	}
	fh := r.MultipartForm.File[field][0]
	file, err := fh.Open()
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	key, size, ctype, err := s.store.SaveDocument(ctx, file)
	if err != nil {
		return err
	}
	name := filepath.Base(fh.Filename)
	if len(name) > 200 {
		name = name[:200]
	}
	if _, err := s.q.CreateAttachment(ctx, gen.CreateAttachmentParams{Kind: "document",
		IncidentID: &incidentID, ExternalReportID: &reportID, StorageKey: key, Filename: name, ContentType: ctype,
		SizeBytes: size, UploadedBy: currentUserID(ctx), Purpose: "external_report",
	}); err != nil {
		_ = s.store.Delete(ctx, key)
		return err
	}
	return nil
}
