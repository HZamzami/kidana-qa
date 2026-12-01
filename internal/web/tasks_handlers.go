package web

import (
	"net/http"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// ---------------------------------------------------------------- notifications

func (s *Server) notificationsPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rows, err := s.q.ListNotifications(ctx, gen.ListNotificationsParams{UserID: appctx.User(ctx).ID, Limit: 200})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.NotificationsPage(rows))
}

// notificationsBell is the header bell, refreshed by htmx every minute.
func (s *Server) notificationsBell(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, err := s.q.CountUnreadNotifications(ctx, appctx.User(ctx).ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.Bell(n))
}

// notificationOpen marks a notification read and follows its link.
func (s *Server) notificationOpen(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	link, err := s.q.MarkNotificationRead(ctx, gen.MarkNotificationReadParams{ID: id, UserID: appctx.User(ctx).ID})
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	if link == "" || link[0] != '/' {
		link = "/notifications"
	}
	http.Redirect(w, r, link, http.StatusSeeOther)
}

func (s *Server) notificationsReadAll(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := s.q.MarkAllNotificationsRead(ctx, appctx.User(ctx).ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/notifications", http.StatusSeeOther)
}

// ---------------------------------------------------------------- my tasks

func (s *Server) tasksPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	me := appctx.User(ctx).ID
	mine, err := s.q.ListOpenAssignments(ctx, &me)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, views.TasksPage(views.TasksData{Mine: mine}))
}

// ---------------------------------------------------------------- assignments

// assignmentCreate assigns an inspection of a work order to an inspector.
func (s *Server) assignmentCreate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	woID, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	wo, err := s.q.GetWorkOrder(ctx, woID)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	f := newForm(r)
	stage := gen.InspectionStage(f.Str("stage"))
	if !stage.Valid() {
		s.badRequest(w, r, appctx.T(ctx, "مرحلة غير صالحة"))
		return
	}
	assignee := f.OptID("assignee_id")
	if assignee == nil {
		s.flash(ctx, appctx.T(ctx, "اختر المدقق الذي سيقوم بالفحص"), "warn")
		http.Redirect(w, r, "/work-orders/"+idStr(woID), http.StatusSeeOther)
		return
	}
	a, err := s.q.CreateAssignment(ctx, gen.CreateAssignmentParams{
		WorkOrderID: woID, Stage: stage, AssigneeID: assignee, DueDate: f.OptDate("due_date"),
		Reason: gen.AssignmentReasonManual, Note: f.Str("note"), CreatedBy: currentUserID(ctx),
	})
	switch {
	case isNoRows(err):
		s.flash(ctx, appctx.T(ctx, "يوجد تكليف مفتوح لهذه المرحلة. عدّله بدلاً من إضافة آخر."), "warn")
	case err != nil:
		s.serverError(w, r, err)
		return
	default:
		s.audit(ctx, s.q, "assignment", a.ID, "created", map[string]any{"stage": stage, "assignee": a.AssigneeID})
		s.onAssigned(ctx, s.q, a, wo.Ref)
		s.flash(ctx, appctx.T(ctx, "تم إسناد الفحص"), "ok")
	}
	http.Redirect(w, r, "/work-orders/"+idStr(woID), http.StatusSeeOther)
}

// assignmentUpdate hands an assignment to someone else or changes its due date.
func (s *Server) assignmentUpdate(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a, ok := s.assignmentFromPath(w, r)
	if !ok {
		return
	}
	f := newForm(r)
	assignee := f.OptID("assignee_id")
	if assignee == nil {
		s.badRequest(w, r, appctx.T(ctx, "اختر المدقق الذي سيقوم بالفحص"))
		return
	}
	if err := s.q.ReassignAssignment(ctx, gen.ReassignAssignmentParams{ID: a.ID, AssigneeID: assignee, DueDate: f.OptDate("due_date")}); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "assignment", a.ID, "updated", map[string]any{"assignee": assignee})
	if a.AssigneeID == nil || *a.AssigneeID != *assignee {
		wo, err := s.q.GetWorkOrder(ctx, a.WorkOrderID)
		if err == nil {
			a.AssigneeID = assignee // the dedupe key includes the person, so a hand-over notifies again
			s.onAssigned(ctx, s.q, a, wo.Ref)
		}
	}
	s.flash(ctx, appctx.T(ctx, "تم الحفظ"), "ok")
	http.Redirect(w, r, backTo(r), http.StatusSeeOther)
}

func (s *Server) assignmentCancel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a, ok := s.assignmentFromPath(w, r)
	if !ok {
		return
	}
	if _, err := s.q.CancelAssignment(ctx, a.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.audit(ctx, s.q, "assignment", a.ID, "cancelled", nil)
	s.flash(ctx, appctx.T(ctx, "أُلغي التكليف"), "")
	http.Redirect(w, r, backTo(r), http.StatusSeeOther)
}

func (s *Server) assignmentFromPath(w http.ResponseWriter, r *http.Request) (gen.InspectionAssignment, bool) {
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return gen.InspectionAssignment{}, false
	}
	a, err := s.q.GetAssignment(r.Context(), id)
	if err != nil {
		s.dbError(w, r, err)
		return a, false
	}
	return a, true
}

// assignees are the people an inspection can be assigned to.
func (s *Server) assignees(r *http.Request) ([]views.Option, error) {
	rows, err := s.q.ListAssignableUsers(r.Context())
	if err != nil {
		return nil, err
	}
	out := make([]views.Option, len(rows))
	for i, u := range rows {
		out[i] = views.Option{Value: idStr(u.ID), Label: u.Name}
	}
	return out, nil
}
