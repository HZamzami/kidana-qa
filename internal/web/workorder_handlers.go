package web

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/HZamzami/kidana-quality/internal/appctx"

	"github.com/jackc/pgx/v5"

	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/views"
)

const woPageSize = 25

func (s *Server) workOrdersList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	filter := woFilter(r)
	total, err := s.q.CountWorkOrders(ctx, filter)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	rows, err := s.q.ListWorkOrders(ctx, gen.ListWorkOrdersParams{
		SiteID: filter.SiteID, SystemID: filter.SystemID, AssetGroupID: filter.AssetGroupID, ContractorID: filter.ContractorID,
		Type: filter.Type, Status: filter.Status, Priority: filter.Priority, Q: filter.Q, Sla: filter.Sla,
		Lim: woPageSize, Off: int32((page - 1) * woPageSize), //nolint:gosec // bounded by page count
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	lk, err := s.lookupOptions(ctx, false)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	q.Del("page")
	d := views.WOListData{
		Rows: rows, Total: total, Page: page, PageSize: woPageSize, Query: q,
		Sites: lk.Sites, Systems: lk.Systems, AssetGroups: lk.AssetGroups, Contractors: lk.Contractors, Statuses: woStatusOptions(true), Priorities: priorityOptions(),
		Views: s.savedViews(r, "work-orders", q),
	}
	s.render(w, r, http.StatusOK, views.WorkOrdersPage(d))
}

// woFilter reads the work order list filters from the query string. The list
// and the filtered print share it, so a print always matches the screen.
func woFilter(r *http.Request) gen.CountWorkOrdersParams {
	q := r.URL.Query()
	f := gen.CountWorkOrdersParams{
		SiteID: queryID(r, "site"), SystemID: queryID(r, "system"), AssetGroupID: queryID(r, "group"),
		ContractorID: queryID(r, "contractor"), Q: queryStr(r, "q"),
	}
	if t := gen.WoType(q.Get("type")); t.Valid() {
		f.Type = &t
	}
	if st := gen.WoStatus(q.Get("status")); st.Valid() {
		f.Status = &st
	}
	if p := gen.WoPriority(q.Get("priority")); p.Valid() {
		f.Priority = &p
	}
	if v := q.Get("sla"); v == domain.SLABreached || v == domain.SLAAtRisk {
		f.Sla = &v
	}
	if scope := appctx.ContractorScope(r.Context()); scope != nil {
		f.ContractorID = scope // contractor users see only their own work orders
	}
	return f
}

func (s *Server) woFormData(r *http.Request, id int64, v views.WOFormValues, errs map[string]string) (views.WOFormData, error) {
	ctx := r.Context()
	lk, err := s.lookupOptions(ctx, true)
	if err != nil {
		return views.WOFormData{}, err
	}
	d := views.WOFormData{
		ID: id, V: v, Errors: errs,
		Sites: lk.Sites, Systems: lk.Systems, AssetGroups: lk.AssetGroups, Contractors: lk.Contractors,
		Priorities: priorityOptions(), Statuses: woStatusOptions(false),
	}
	if d.SiteCenters, err = s.siteCenters(ctx); err != nil {
		return d, err
	}
	if id != 0 {
		wo, err := s.q.GetWorkOrder(ctx, id)
		if err != nil {
			return d, err
		}
		d.Fallback = domain.PinOf(wo.AssetLat, wo.AssetLng)
	}
	return d, nil
}

// siteCenters is the JSON of site pins for the map pickers.
func (s *Server) siteCenters(ctx context.Context) (string, error) {
	sites, err := s.q.ListActiveSites(ctx)
	if err != nil {
		return "", err
	}
	pins := map[int64]domain.Pin{}
	for _, st := range sites {
		if p := domain.PinOf(st.Lat, st.Lng); p != nil {
			pins[st.ID] = *p
		}
	}
	return views.SiteCentersJSON(pins), nil
}

// workOrderNew shows an empty form, or one prefilled from another work order:
//
//	?from=ID            copy: everything except the number and dates
//	?from=ID&keep=ctx   "save and add another": only the shared context
func (s *Server) workOrderNew(w http.ResponseWriter, r *http.Request) {
	v := views.WOFormValues{Type: "WO", Priority: string(gen.WoPriorityNormal)}
	if from := queryID(r, "from"); from != nil {
		wo, err := s.q.GetWorkOrder(r.Context(), *from)
		if err != nil {
			s.dbError(w, r, err)
			return
		}
		v = views.WOFormValues{Type: string(wo.Type), SiteID: idStr(wo.SiteID), SystemID: idStr(wo.SystemID), AssetGroupID: idStr(wo.AssetGroupID)}
		if wo.ContractorID != nil {
			v.ContractorID = idStr(*wo.ContractorID)
		}
		if r.URL.Query().Get("keep") != "ctx" {
			v.Location, v.Asset, v.Technician, v.Description = wo.Location, wo.Asset, wo.Technician, wo.Description
			v.Priority = string(wo.Priority)
			v.Lat, v.Lng = views.PinValues(wo.Lat, wo.Lng)
		}
	}
	d, err := s.woFormData(r, 0, v, nil)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.WorkOrderForm(d))
}

// woInput is the validated form input shared by create and update.
type woInput struct {
	Ref, Location, Asset, Technician, Description string
	Type                                          gen.WoType
	SiteID, SystemID, AssetGroupID                int64
	ContractorID                                  *int64
	Priority                                      gen.WoPriority
	PlannedDate, ActualDate, ReportedOn           *time.Time
	Status                                        gen.WoStatus
	Pin                                           *domain.Pin
}

func (s *Server) parseWO(r *http.Request, id int64) (woInput, views.WOFormValues, map[string]string, error) {
	_ = r.ParseForm()
	f := newForm(r)
	v := views.WOFormValues{
		Ref: f.Str("ref"), Type: f.Str("type"), SiteID: f.Str("site_id"), Location: f.Str("location"),
		SystemID: f.Str("system_id"), AssetGroupID: f.Str("asset_group_id"), Asset: f.Str("asset"), ContractorID: f.Str("contractor_id"),
		Technician: f.Str("technician"), Priority: f.Str("priority"), Description: f.Str("description"),
		PlannedDate: f.Str("planned_date"), ActualDate: f.Str("actual_date"), Status: f.Str("status"), ReportedOn: f.Str("reported_on"),
		Lat: f.Str("lat"), Lng: f.Str("lng"),
	}
	in := woInput{
		Ref:          f.Required("ref", appctx.T(r.Context(), "رقم أمر العمل")),
		Location:     v.Location,
		Asset:        v.Asset,
		Technician:   v.Technician,
		Description:  v.Description,
		SiteID:       f.ReqID("site_id", appctx.T(r.Context(), "الموقع")),
		SystemID:     f.ReqID("system_id", appctx.T(r.Context(), "المنظومة")),
		AssetGroupID: f.ReqID("asset_group_id", appctx.T(r.Context(), "مجموعة الأصل")),
		ContractorID: f.OptID("contractor_id"),
		PlannedDate:  f.OptDate("planned_date"),
		ReportedOn:   f.OptDate("reported_on"),
		ActualDate:   f.OptDate("actual_date"),
	}
	for name, n := range map[string]int{"ref": 60, "location": 120, "asset": 120, "technician": 80, "description": 2000} {
		f.MaxLen(name, n)
	}
	in.Pin = f.Pin("lat", "lng")
	in.Type = gen.WoType(v.Type)
	if !in.Type.Valid() {
		f.Errors["type"] = appctx.T(r.Context(), "اختر النوع")
	}
	if v.Priority == "" {
		v.Priority = string(gen.WoPriorityNormal) // the column default
	}
	in.Priority = gen.WoPriority(v.Priority)
	if !in.Priority.Valid() {
		f.Errors["priority"] = appctx.T(r.Context(), "اختر الأولوية")
	}
	in.Status = gen.WoStatus(v.Status)
	if id != 0 && (!in.Status.Valid()) {
		f.Errors["status"] = appctx.T(r.Context(), "اختر الحالة")
	}
	if in.Ref != "" {
		exists, err := s.q.GetWorkOrderRefExists(r.Context(), gen.GetWorkOrderRefExistsParams{Ref: in.Ref, ExcludeID: id})
		if err != nil {
			return in, v, nil, err
		}
		if exists {
			f.Errors["ref"] = appctx.T(r.Context(), "يوجد أمر عمل مسجل بهذا الرقم")
		}
	}
	return in, v, f.Errors, nil
}

func (s *Server) workOrderCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	in, v, errs, err := s.parseWO(r, 0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(errs) > 0 {
		d, err := s.woFormData(r, 0, v, errs)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, views.WorkOrderForm(d))
		return
	}
	lat, lng := in.Pin.Ptrs()
	wo, err := s.q.CreateWorkOrder(ctx, gen.CreateWorkOrderParams{
		Ref: in.Ref, Type: in.Type, SiteID: in.SiteID, Location: in.Location, SystemID: in.SystemID, AssetGroupID: in.AssetGroupID,
		Asset: in.Asset, ContractorID: in.ContractorID, Technician: in.Technician, Priority: in.Priority,
		Description: in.Description, PlannedDate: s.dueDate(ctx, in), ActualDate: in.ActualDate, CreatedBy: currentUserID(ctx), ReportedOn: in.ReportedOn,
		Lat: lat, Lng: lng,
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "work_order", wo.ID, "created", map[string]any{"ref": wo.Ref})
	if err := s.linkAsset(ctx, s.q, wo); err != nil {
		s.log.Warn("link asset", "work_order", wo.ID, "err", err)
	}
	if err := s.sampleNewWorkOrder(ctx, s.q, wo); err != nil {
		s.log.Warn("sampling", "work_order", wo.ID, "err", err)
	}
	s.flash(ctx, appctx.T(ctx, "تم إنشاء أمر العمل ")+wo.Ref, "ok")
	if r.PostFormValue("next") == "new" {
		// "save and add another": keep type, site, system, asset group and contractor
		http.Redirect(w, r, "/work-orders/new?keep=ctx&from="+idStr(wo.ID), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/work-orders/"+idStr(wo.ID), http.StatusSeeOther)
}

func (s *Server) workOrderShow(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	s.renderWorkOrderShow(w, r, id, http.StatusOK, views.SignForm{})
}

// renderWorkOrderShow renders the work order page; sign carries what was
// typed into the quality-approval form when it is shown again with errors.
func (s *Server) renderWorkOrderShow(w http.ResponseWriter, r *http.Request, id int64, status int, sign views.SignForm) {
	ctx := r.Context()
	wo, err := s.q.GetWorkOrder(ctx, id)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	if !canSeeContractor(ctx, wo.ContractorID) {
		s.notFound(w, r)
		return
	}
	ins, err := s.q.ListInspectionsByWorkOrder(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	fs, err := s.q.ListFindingsByWorkOrder(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	as, err := s.q.ListAssignmentsByWorkOrder(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	sigs, err := s.q.ListSignaturesByWorkOrder(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	incs, err := s.q.ListIncidentsByWorkOrder(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if sign.Values == nil {
		sign.Values = map[string]string{}
	}
	d := views.WOShowData{
		WO: wo, Inspections: ins, Findings: fs, Assignments: as, Today: time.Now().Format(time.DateOnly),
		Signatures: sigs, Sign: sign, Incidents: incs,
	}
	if appctx.IsAdmin(ctx) && wo.Status == gen.WoStatusAccepted {
		p, err := approvalPayload(ctx, s.q, id)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		d.CanApprove = canApprove(p)
		d.HasSavedSig = appctx.User(ctx).SignatureKey != nil
	}
	if !appctx.IsContractor(ctx) {
		hist, err := s.q.ListWorkOrderHistory(ctx, id)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		for _, h := range hist {
			d.History = append(d.History, views.HistoryEntry{Entity: h.Entity, EntityID: h.EntityID, Action: h.Action, User: h.UserName, Details: h.Details, At: h.CreatedAt})
		}
	}
	if appctx.CanEdit(ctx) {
		if d.Assignees, err = s.assignees(r); err != nil {
			s.serverError(w, r, err)
			return
		}
	}
	s.render(w, r, status, views.WorkOrderShow(d))
}

func (s *Server) workOrderEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	wo, err := s.q.GetWorkOrder(r.Context(), id)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	v := views.WOFormValues{
		Ref: wo.Ref, Type: string(wo.Type), SiteID: idStr(wo.SiteID), Location: wo.Location,
		SystemID: idStr(wo.SystemID), AssetGroupID: idStr(wo.AssetGroupID), Asset: wo.Asset, Technician: wo.Technician,
		Priority: string(wo.Priority), Description: wo.Description, Status: string(wo.Status),
		PlannedDate: fmtDate(wo.PlannedDate), ActualDate: fmtDate(wo.ActualDate), ReportedOn: fmtDate(&wo.ReportedOn),
	}
	v.Lat, v.Lng = views.PinValues(wo.Lat, wo.Lng)
	if wo.ContractorID != nil {
		v.ContractorID = idStr(*wo.ContractorID)
	}
	d, err := s.woFormData(r, id, v, nil)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if wo.Status == gen.WoStatusAccepted {
		// accepted is derived; show it but keep the select valid
		d.Statuses = woStatusOptions(true)
	}
	s.render(w, r, http.StatusOK, views.WorkOrderForm(d))
}

func (s *Server) workOrderUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	in, v, errs, err := s.parseWO(r, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(errs) > 0 {
		d, err := s.woFormData(r, id, v, errs)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, views.WorkOrderForm(d))
		return
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		before, err := q.GetWorkOrder(ctx, id)
		if err != nil {
			return err
		}
		lat, lng := in.Pin.Ptrs()
		wo, err := q.UpdateWorkOrder(ctx, gen.UpdateWorkOrderParams{
			ID: id, Ref: in.Ref, Type: in.Type, SiteID: in.SiteID, Location: in.Location, SystemID: in.SystemID, AssetGroupID: in.AssetGroupID,
			Asset: in.Asset, ContractorID: in.ContractorID, Technician: in.Technician, Priority: in.Priority,
			Description: in.Description, PlannedDate: s.dueDate(ctx, in), ActualDate: in.ActualDate, Status: in.Status, ReportedOn: in.ReportedOn,
			Lat: lat, Lng: lng,
		})
		if err != nil {
			return err
		}
		if err := s.linkAsset(ctx, q, wo); err != nil {
			return err
		}
		s.audit(ctx, q, "work_order", wo.ID, "updated", woDiff(before, wo))
		// A manual status change may not contradict the acceptance rule.
		return s.refreshWorkOrderStatus(ctx, q, wo.ID)
	})
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم حفظ أمر العمل"), "ok")
	http.Redirect(w, r, "/work-orders/"+idStr(id), http.StatusSeeOther)
}

func fmtDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

// workOrderDelete removes a work order entered by mistake (admin only). It is
// refused once any inspection was submitted: that is a quality record and the
// work order should be cancelled instead.
func (s *Server) workOrderDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	wo, err := s.q.GetWorkOrder(ctx, id)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	facts, err := s.q.AcceptanceFacts(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	sigs, err := s.q.ListSignaturesByWorkOrder(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// Submitted inspections and signatures are quality records: keep them.
	if facts.HasSubmitted || len(sigs) > 0 {
		s.badRequest(w, r, appctx.T(ctx, "لا يمكن حذف أمر عمل عليه فحص مرسل. غيّر حالته إلى «ملغى» بدلاً من ذلك."))
		return
	}
	photos, err := s.q.ListAttachmentsByWorkOrder(ctx, id)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteWorkOrder(ctx, id); err != nil {
			return err
		}
		s.audit(ctx, q, "work_order", id, "deleted", map[string]any{"ref": wo.Ref})
		return nil
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	for _, p := range photos {
		_ = s.store.Delete(ctx, p.StorageKey)
	}
	s.flash(ctx, appctx.T(ctx, "تم حذف أمر العمل ")+wo.Ref, "")
	http.Redirect(w, r, "/work-orders", http.StatusSeeOther)
}

// woDiff lists the fields an edit changed, for the change history.
func woDiff(b gen.GetWorkOrderRow, a gen.WorkOrder) map[string]any {
	idp := func(p *int64) string {
		if p == nil {
			return ""
		}
		return idStr(*p)
	}
	return domain.Diff(map[string]string{
		"ref": b.Ref, "type": string(b.Type), "site": idStr(b.SiteID), "location": b.Location, "system": idStr(b.SystemID),
		"asset_group": idStr(b.AssetGroupID), "asset": b.Asset, "contractor": idp(b.ContractorID), "technician": b.Technician,
		"priority": string(b.Priority), "description": b.Description, "planned_date": fmtDate(b.PlannedDate),
		"actual_date": fmtDate(b.ActualDate), "status": string(b.Status), "lat": fmtPin(b.Lat), "lng": fmtPin(b.Lng),
	}, map[string]string{
		"ref": a.Ref, "type": string(a.Type), "site": idStr(a.SiteID), "location": a.Location, "system": idStr(a.SystemID),
		"asset_group": idStr(a.AssetGroupID), "asset": a.Asset, "contractor": idp(a.ContractorID), "technician": a.Technician,
		"priority": string(a.Priority), "description": a.Description, "planned_date": fmtDate(a.PlannedDate),
		"actual_date": fmtDate(a.ActualDate), "status": string(a.Status), "lat": fmtPin(a.Lat), "lng": fmtPin(a.Lng),
	})
}

// fmtPin formats one nullable coordinate for the change history.
func fmtPin(v *float64) string {
	if v == nil {
		return ""
	}
	return domain.FmtCoord(*v)
}

// dueDate is the entered due date, or for a work order (WO) the report date
// plus the priority's resolution target.
func (s *Server) dueDate(ctx context.Context, in woInput) *time.Time {
	if in.PlannedDate != nil || in.Type != gen.WoTypeWO {
		return in.PlannedDate
	}
	reported := dates.Today()
	if in.ReportedOn != nil {
		reported = *in.ReportedOn
	}
	if due, ok := domain.DueFrom(reported, string(in.Priority), s.slaTargets(ctx)); ok {
		return &due
	}
	return nil
}

// slaTargets loads the resolution targets (days by priority / severity).
func (s *Server) slaTargets(ctx context.Context) domain.SLATargets {
	t := domain.SLATargets{}
	rows, err := s.q.ListSLATargets(ctx)
	if err != nil {
		s.log.Warn("sla targets", "err", err)
		return t
	}
	for _, r := range rows {
		t[r.Key] = int(r.Days)
	}
	return t
}
