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

func (s *Server) incidentNew(w http.ResponseWriter, r *http.Request) {
	wo, insp, ok := s.incidentTarget(w, r, queryID(r, "inspection"))
	if !ok {
		return
	}
	v := views.IncidentFormValues{
		OccurredAt: time.Now().In(dates.Riyadh).Format(localDateTime),
		Location:   wo.Location,
		Kind:       r.URL.Query().Get("kind"),
	}
	s.render(w, r, http.StatusOK, views.IncidentForm(incidentFormData(wo, insp, v, nil)))
}

func (s *Server) incidentCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, 4*s.cfg.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		s.badRequest(w, r, appctx.T(ctx, "الملف كبير جداً أو غير صالح"))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	f := newForm(r)
	wo, insp, ok := s.incidentTarget(w, r, f.OptID("inspection_id"))
	if !ok {
		return
	}
	v, in := readIncidentForm(f)
	if !f.Valid() {
		s.render(w, r, http.StatusUnprocessableEntity, views.IncidentForm(incidentFormData(wo, insp, v, f.Errors)))
		return
	}
	var stage *gen.InspectionStage
	var inspID *int64
	if insp != nil {
		stage, inspID = &insp.Stage, &insp.ID
	}
	var created gen.Incident
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		created, err = q.CreateIncident(ctx, gen.CreateIncidentParams{
			WorkOrderID: wo.ID, InspectionID: inspID, Stage: stage, Kind: gen.IncidentKind(in.Kind),
			OccurredAt: *in.OccurredAt, Location: v.Location, EventType: in.EventType, Description: in.Description,
			PotentialSeverity: in.PotentialSeverity, Likelihood: in.Likelihood,
			Risk:       domain.IncidentRisk(in.PotentialSeverity, in.Likelihood),
			PersonName: in.PersonName, Employer: in.Employer, JobTitle: v.JobTitle, InjuryType: in.InjuryType,
			BodyPart: in.BodyPart, Treatment: in.Treatment, DaysLost: int32p(in.DaysLost), ReturnDate: f.OptDate("return_date"),
			WorkStopped: in.WorkStopped == "yes", ImmediateAction: v.ImmediateAction, Factors: nonNil(in.Factors),
			Witnesses: v.Witnesses, ReportedBy: currentUserID(ctx),
		})
		if err != nil {
			return err
		}
		s.audit(ctx, q, "incident", created.ID, "created", map[string]any{"ref": created.Ref, "kind": in.Kind, "work_order": wo.Ref})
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
			params: map[string]string{"ref": wo.Ref, "kind": in.Kind, "desc": clip(in.Description, 80)},
		})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Photos are best effort after the report is safe in the database.
	if err := s.saveIncidentPhotos(ctx, r, created.ID); err != nil {
		s.flash(ctx, appctx.Tf(ctx, "تم حفظ البلاغ %s، لكن تعذّر رفع بعض الصور. أضفها من صفحة البلاغ.", created.Ref), "warn")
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

// incidentTarget loads the work order in the path and the optional inspection
// it is reported from (which must belong to that work order).
func (s *Server) incidentTarget(w http.ResponseWriter, r *http.Request, inspID *int64) (gen.GetWorkOrderRow, *gen.GetInspectionRow, bool) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return gen.GetWorkOrderRow{}, nil, false
	}
	wo, err := s.q.GetWorkOrder(ctx, id)
	if err != nil {
		s.dbError(w, r, err)
		return wo, nil, false
	}
	if inspID == nil {
		return wo, nil, true
	}
	in, err := s.q.GetInspection(ctx, *inspID)
	if err != nil || in.WorkOrderID != wo.ID {
		s.badRequest(w, r, appctx.T(ctx, "الفحص لا يتبع أمر العمل هذا"))
		return wo, nil, false
	}
	return wo, &in, true
}

func incidentFormData(wo gen.GetWorkOrderRow, insp *gen.GetInspectionRow, v views.IncidentFormValues, errs map[string]string) views.IncidentFormData {
	d := views.IncidentFormData{WorkOrderID: wo.ID, WoRef: wo.Ref, SiteName: wo.SiteName, SiteNameEn: wo.SiteNameEn, V: v, Errors: errs}
	if insp != nil {
		d.InspectionID, d.Stage = insp.ID, string(insp.Stage)
	}
	return d
}

// readIncidentForm reads and validates the report form into f.Errors.
func readIncidentForm(f *form) (views.IncidentFormValues, domain.IncidentInput) {
	ctx := f.r.Context()
	v := views.IncidentFormValues{
		Kind: f.Str("kind"), OccurredAt: f.Str("occurred_at"), Location: f.Str("location"),
		EventType: f.Str("event_type"), Description: f.Str("description"),
		PotentialSeverity: f.Str("potential_severity"), Likelihood: f.Str("likelihood"),
		PersonName: f.Str("person_name"), Employer: f.Str("employer"), JobTitle: f.Str("job_title"),
		InjuryType: f.Str("injury_type"), BodyPart: f.Str("body_part"), Treatment: f.Str("treatment"),
		DaysLost: domain.ASCIIDigits(f.Str("days_lost")), ReturnDate: f.Str("return_date"),
		WorkStopped: f.Str("work_stopped"), ImmediateAction: f.Str("immediate_action"), Witnesses: f.Str("witnesses"),
		Factors: f.r.PostForm["factors"],
	}
	in := domain.IncidentInput{
		Kind: v.Kind, EventType: v.EventType, Description: v.Description,
		PotentialSeverity: v.PotentialSeverity, Likelihood: v.Likelihood,
		PersonName: v.PersonName, Employer: v.Employer, InjuryType: v.InjuryType, BodyPart: v.BodyPart,
		Treatment: v.Treatment, WorkStopped: v.WorkStopped, Factors: v.Factors,
	}
	if t, err := time.ParseInLocation(localDateTime, v.OccurredAt, dates.Riyadh); err == nil {
		in.OccurredAt = &t
	}
	if v.Kind != domain.IncidentLTA { // the LTA section is hidden; drop what it held
		v.PersonName, v.Employer, v.JobTitle, v.InjuryType, v.BodyPart, v.Treatment, v.DaysLost, v.ReturnDate =
			"", "", "", "", "", "", "", ""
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
	if v.ReturnDate != "" {
		f.OptDate("return_date")
	}
	f.MaxLen("description", 2000)
	f.MaxLen("location", 200)
	f.MaxLen("immediate_action", 1000)
	f.MaxLen("witnesses", 300)
	f.MaxLen("person_name", 120)
	f.MaxLen("job_title", 80)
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
	if !canSeeContractor(r.Context(), n.WoContractorID) {
		s.notFound(w, r)
		return n, false
	}
	return n, true
}

func (s *Server) incidentShow(w http.ResponseWriter, r *http.Request) {
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	s.renderIncident(w, r, http.StatusOK, n, investigationValues(n), views.IncidentActionValues{}, nil)
}

func investigationValues(n gen.GetIncidentRow) views.IncidentInvestigationValues {
	v := views.IncidentInvestigationValues{Status: string(n.Status), RootCause: n.RootCause, ClosureNote: n.ClosureNote}
	if n.RootCauseCategory != nil {
		v.RootCauseCategory = string(*n.RootCauseCategory)
	}
	if n.DaysLost != nil {
		v.DaysLost = strconv.Itoa(int(*n.DaysLost))
	}
	if n.ReturnDate != nil {
		v.ReturnDate = n.ReturnDate.Format(time.DateOnly)
	}
	if v.Status == "open" { // saving the investigation moves it on
		v.Status = "investigating"
	}
	return v
}

func (s *Server) renderIncident(w http.ResponseWriter, r *http.Request, status int, n gen.GetIncidentRow,
	inv views.IncidentInvestigationValues, act views.IncidentActionValues, errs map[string]string) {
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
	s.render(w, r, status, views.IncidentShow(views.IncidentShowData{
		N: n, Photos: photos, Actions: actions, Inv: inv, Act: act, Errors: errs,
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
	s.render(w, r, http.StatusOK, views.IncidentForm(incidentEditData(n, incidentValues(n), nil)))
}

func incidentEditData(n gen.GetIncidentRow, v views.IncidentFormValues, errs map[string]string) views.IncidentFormData {
	d := views.IncidentFormData{IncidentID: n.ID, Ref: n.Ref, WorkOrderID: n.WorkOrderID, WoRef: n.WoRef,
		SiteName: n.SiteName, SiteNameEn: n.SiteNameEn, V: v, Errors: errs}
	if n.Stage != nil {
		d.Stage = string(*n.Stage)
	}
	return d
}

func incidentValues(n gen.GetIncidentRow) views.IncidentFormValues {
	v := views.IncidentFormValues{
		Kind: string(n.Kind), OccurredAt: n.OccurredAt.In(dates.Riyadh).Format(localDateTime), Location: n.Location,
		EventType: n.EventType, Description: n.Description, PotentialSeverity: n.PotentialSeverity, Likelihood: n.Likelihood,
		PersonName: n.PersonName, Employer: n.Employer, JobTitle: n.JobTitle, InjuryType: n.InjuryType, BodyPart: n.BodyPart,
		Treatment: n.Treatment, ImmediateAction: n.ImmediateAction, Witnesses: n.Witnesses, Factors: n.Factors,
		WorkStopped: "no",
	}
	if n.WorkStopped {
		v.WorkStopped = "yes"
	}
	if n.DaysLost != nil {
		v.DaysLost = strconv.Itoa(int(*n.DaysLost))
	}
	if n.ReturnDate != nil {
		v.ReturnDate = n.ReturnDate.Format(time.DateOnly)
	}
	return v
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
	if !f.Valid() {
		s.render(w, r, http.StatusUnprocessableEntity, views.IncidentForm(incidentEditData(n, v, f.Errors)))
		return
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.UpdateIncident(ctx, gen.UpdateIncidentParams{
			ID: n.ID, Kind: gen.IncidentKind(in.Kind), OccurredAt: *in.OccurredAt, Location: v.Location,
			EventType: in.EventType, Description: in.Description, PotentialSeverity: in.PotentialSeverity,
			Likelihood: in.Likelihood, Risk: domain.IncidentRisk(in.PotentialSeverity, in.Likelihood),
			PersonName: in.PersonName, Employer: in.Employer, JobTitle: v.JobTitle, InjuryType: in.InjuryType,
			BodyPart: in.BodyPart, Treatment: in.Treatment, DaysLost: int32p(in.DaysLost), ReturnDate: f.OptDate("return_date"),
			WorkStopped: in.WorkStopped == "yes", ImmediateAction: v.ImmediateAction, Factors: nonNil(in.Factors),
			Witnesses: v.Witnesses,
		}); err != nil {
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

func (s *Server) incidentInvestigate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, ok := s.loadIncident(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	f := newForm(r)
	v := views.IncidentInvestigationValues{
		Status: f.Str("status"), RootCauseCategory: f.Str("root_cause_category"), RootCause: f.Str("root_cause"),
		DaysLost: domain.ASCIIDigits(f.Str("days_lost")), ReturnDate: f.Str("return_date"), ClosureNote: f.Str("closure_note"),
	}
	status := gen.IncidentStatus(v.Status)
	if !status.Valid() {
		f.Errors["status"] = appctx.T(ctx, "قيمة غير صالحة")
	}
	var days *int
	if v.DaysLost != "" {
		if d, err := strconv.Atoi(v.DaysLost); err == nil {
			days = &d
		} else {
			f.Errors["days_lost"] = appctx.T(ctx, "أدخل رقماً صحيحاً")
		}
	}
	if status == gen.IncidentStatusClosed {
		for field, msg := range domain.ValidateIncidentClose(string(n.Kind), v.RootCauseCategory, days) {
			f.Errors[field] = appctx.T(ctx, msg)
		}
	} else if days != nil && (*days < 0 || *days > domain.MaxDaysLost) {
		f.Errors["days_lost"] = appctx.T(ctx, "أيام الغياب بين 0 و180")
	}
	var rc *gen.RootCause
	if v.RootCauseCategory != "" {
		c := gen.RootCause(v.RootCauseCategory)
		if !c.Valid() {
			f.Errors["root_cause_category"] = appctx.T(ctx, "قيمة غير صالحة")
		}
		rc = &c
	}
	ret := f.OptDate("return_date")
	f.MaxLen("root_cause", 1500)
	f.MaxLen("closure_note", 1500)
	if !f.Valid() {
		s.renderIncident(w, r, http.StatusUnprocessableEntity, n, v, views.IncidentActionValues{}, f.Errors)
		return
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.SetIncidentInvestigation(ctx, gen.SetIncidentInvestigationParams{
			ID: n.ID, Status: status, RootCauseCategory: rc, RootCause: v.RootCause, DaysLost: int32p(days),
			ReturnDate: ret, ClosureNote: v.ClosureNote, ClosedBy: currentUserID(ctx),
		}); err != nil {
			return err
		}
		action := "updated"
		switch {
		case status == gen.IncidentStatusClosed && n.Status != gen.IncidentStatusClosed:
			action = "closed"
		case status != gen.IncidentStatusClosed && n.Status == gen.IncidentStatusClosed:
			action = "reopened"
		}
		s.audit(ctx, q, "incident", n.ID, action, map[string]any{"from": string(n.Status), "to": string(status)})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	msg := "تم حفظ التحقيق"
	if status == gen.IncidentStatusClosed && n.Status != gen.IncidentStatusClosed {
		msg = "تم إغلاق البلاغ"
	}
	s.flash(ctx, appctx.T(ctx, msg), "ok")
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
		s.renderIncident(w, r, http.StatusUnprocessableEntity, n, investigationValues(n), act, f.Errors)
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
			WorkOrderID: n.WorkOrderID, Severity: sev, Description: act.Description, CorrectiveAction: act.Action,
			Owner: act.Owner, DueDate: due, CreatedBy: currentUserID(ctx),
		})
		if err != nil {
			return err
		}
		if err := q.SetFindingIncident(ctx, gen.SetFindingIncidentParams{ID: fd.ID, IncidentID: &n.ID}); err != nil {
			return err
		}
		s.audit(ctx, q, "finding", fd.ID, "created", map[string]any{"incident": n.Ref})
		s.notify(ctx, q, s.contractorUserIDs(ctx, n.WoContractorID), note{
			kind: notifyFindingRaised, link: "/findings/" + idStr(fd.ID) + "/edit", dedupe: "raised:" + idStr(fd.ID),
			params: map[string]string{"ref": n.WoRef, "desc": clip(act.Description, 80)},
		})
		if n.Status == gen.IncidentStatusOpen {
			if err := q.SetIncidentInvestigation(ctx, gen.SetIncidentInvestigationParams{
				ID: n.ID, Status: gen.IncidentStatusInvestigating, RootCauseCategory: n.RootCauseCategory,
				RootCause: n.RootCause, DaysLost: n.DaysLost, ReturnDate: n.ReturnDate, ClosureNote: n.ClosureNote,
			}); err != nil {
				return err
			}
		}
		return s.refreshWorkOrderStatus(ctx, q, n.WorkOrderID)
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
	photos, err := s.q.ListAttachmentsByIncident(ctx, &n.ID)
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
	for _, p := range photos {
		_ = s.store.Delete(ctx, p.StorageKey)
	}
	s.flash(ctx, appctx.Tf(ctx, "تم حذف البلاغ %s", n.Ref), "")
	http.Redirect(w, r, "/work-orders/"+idStr(n.WorkOrderID), http.StatusSeeOther)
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
		s.renderIncident(w, r, http.StatusUnprocessableEntity, n, investigationValues(n), views.IncidentActionValues{}, map[string]string{"photos": msg})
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
	if scope := appctx.ContractorScope(r.Context()); scope != nil {
		p.ContractorID = scope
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
	if !appctx.IsContractor(ctx) {
		d.Contractors = lk.Contractors
	}
	s.render(w, r, http.StatusOK, views.IncidentsPage(d))
}
