package web

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/db"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// ---------------------------------------------------------------- sign-off on submit

// submitSign is the sign-off read from the inspection's submit form.
type submitSign struct {
	Inspector signPart
	Rep       *signPart // when the representative signs now
	Choice    string
	Reason    string
	Form      views.SignForm // what was typed, to show again on errors
	Errors    map[string]string
}

// formKeys are the sign-off fields kept when the form is shown again.
var formKeys = []string{
	"sig_inspector_method", "sig_inspector_data", "rep_choice", "rep_absent_reason",
	"sig_rep_method", "sig_rep_data", "sig_rep_name",
}

// readSubmitSignatures reads and checks the sign-off fields.
func (s *Server) readSubmitSignatures(ctx context.Context, r *http.Request, d views.InspectionData) submitSign {
	out := submitSign{Form: views.SignForm{Values: map[string]string{}}}
	for _, k := range formKeys {
		out.Form.Values[k] = r.PostFormValue(k)
	}
	insp, errs := s.readSignature(ctx, r, "sig_inspector", domain.SignInspector, appctx.User(ctx))
	out.Inspector, out.Errors = insp, errs
	out.Choice = strings.TrimSpace(r.PostFormValue("rep_choice"))
	out.Reason = strings.Join(strings.Fields(r.PostFormValue("rep_absent_reason")), " ")
	if e := domain.ValidateRepChoice(out.Choice, out.Reason, d.CanRemote, appctx.Lang(ctx)); e != "" {
		out.Errors["rep_choice"] = e
	}
	if out.Choice == domain.RepNow {
		rep, repErrs := s.readSignature(ctx, r, "sig_rep", domain.SignContractorRep, nil)
		out.Rep = &rep
		for k, v := range repErrs {
			out.Errors[k] = v
		}
	}
	return out
}

// signSubmitted seals the sign-off of a just-submitted inspection, inside
// its transaction.
func (s *Server) signSubmitted(ctx context.Context, q *gen.Queries, r *http.Request, in gen.GetInspectionRow, wo gen.GetWorkOrderRow, sign submitSign, files *[]string) error {
	payload, err := inspectionPayload(ctx, q, in.ID)
	if err != nil {
		return err
	}
	target := sealTarget{WorkOrderID: in.WorkOrderID, InspectionID: &in.ID, Inspection: &payload}
	isig, err := s.createSignature(ctx, q, r, sign.Inspector, target, files)
	if err != nil {
		return err
	}
	switch sign.Choice {
	case domain.RepNow:
		target.Countersigns = isig.ContentHash
		_, err = s.createSignature(ctx, q, r, *sign.Rep, target, files)
		return err
	case domain.RepRemote:
		req, err := q.CreateSignatureRequest(ctx, gen.CreateSignatureRequestParams{
			InspectionID: in.ID, ContractorID: *wo.ContractorID, RequestedBy: currentUserID(ctx),
		})
		if err != nil {
			return err
		}
		s.audit(ctx, q, "signature_request", req.ID, "requested", nil)
		return s.notifySignatureRequested(ctx, q, in, *wo.ContractorID)
	case domain.RepAbsent:
		return q.SetRepAbsentReason(ctx, gen.SetRepAbsentReasonParams{ID: in.ID, RepAbsentReason: sign.Reason})
	}
	return nil
}

func (s *Server) notifySignatureRequested(ctx context.Context, q *gen.Queries, in gen.GetInspectionRow, contractorID int64) error {
	users, err := q.ListContractorUsers(ctx, &contractorID)
	if err != nil {
		return err
	}
	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	s.notify(ctx, q, ids, note{
		kind: notifySignatureRequested, link: "/inspections/" + idStr(in.ID),
		params: map[string]string{"ref": in.WoRef, "stage": string(in.Stage)},
	})
	return nil
}

// canRemoteSign reports whether the work order's contractor can sign from
// the portal (it has at least one active account).
func (s *Server) canRemoteSign(ctx context.Context, wo gen.GetWorkOrderRow) (bool, error) {
	if wo.ContractorID == nil {
		return false, nil
	}
	users, err := s.q.ListContractorUsers(ctx, wo.ContractorID)
	return len(users) > 0, err
}

// loadSignOff fills the sign-off parts of the inspection page.
func (s *Server) loadSignOff(ctx context.Context, d *views.InspectionData) error {
	sigs, err := s.q.ListSignaturesByInspection(ctx, &d.I.ID)
	if err != nil {
		return err
	}
	d.Signatures = sigs
	req, err := s.q.GetLatestSignatureRequest(ctx, d.I.ID)
	switch {
	case err == nil:
		d.Request = &req
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	if d.CanRemote, err = s.canRemoteSign(ctx, d.WO); err != nil {
		return err
	}
	if u := appctx.User(ctx); u != nil {
		d.HasSavedSig = u.SignatureKey != nil
	}
	if d.Sign.Values == nil {
		d.Sign = views.SignForm{Values: map[string]string{}, Errors: map[string]string{}}
	}
	return nil
}

// ---------------------------------------------------------------- remote signing (contractor)

// pendingRequestFor loads an inspection and its pending request for the
// signed-in contractor user; it answers 404 for anyone else's.
func (s *Server) pendingRequestFor(w http.ResponseWriter, r *http.Request) (gen.GetInspectionRow, gen.SignatureRequest, bool) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return gen.GetInspectionRow{}, gen.SignatureRequest{}, false
	}
	in, err := s.q.GetInspection(ctx, id)
	if err != nil {
		s.dbError(w, r, err)
		return in, gen.SignatureRequest{}, false
	}
	wo, err := s.q.GetWorkOrder(ctx, in.WorkOrderID)
	if err != nil || !canSeeContractor(ctx, wo.ContractorID) {
		s.notFound(w, r)
		return in, gen.SignatureRequest{}, false
	}
	req, err := s.q.GetPendingSignatureRequest(ctx, in.ID)
	scope := appctx.ContractorScope(ctx)
	if err != nil || scope == nil || req.ContractorID != *scope || in.Status != gen.InspectionStatusSubmitted {
		s.flash(ctx, appctx.T(ctx, "لا يوجد طلب توقيع قائم على هذا الفحص"), "warn")
		http.Redirect(w, r, "/inspections/"+idStr(id), http.StatusSeeOther)
		return in, req, false
	}
	return in, req, true
}

// inspectionSign is the contractor's representative signing from the portal.
func (s *Server) inspectionSign(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	in, req, ok := s.pendingRequestFor(w, r)
	if !ok {
		return
	}
	sp, errs := s.readSignature(ctx, r, "sig_rep", domain.SignContractorRep, appctx.User(ctx))
	if len(errs) > 0 {
		d, err := s.loadInspection(ctx, in.ID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		d.Sign.Errors = errs
		d.Sign.Values["sig_rep_method"] = r.PostFormValue("sig_rep_method")
		d.Sign.Values["sig_rep_data"] = r.PostFormValue("sig_rep_data")
		s.render(w, r, http.StatusUnprocessableEntity, views.InspectionPage(d))
		return
	}
	var files []string
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		payload, err := inspectionPayload(ctx, q, in.ID)
		if err != nil {
			return err
		}
		target := sealTarget{WorkOrderID: in.WorkOrderID, InspectionID: &in.ID, Inspection: &payload}
		if isig, err := q.GetActiveInspectionSignature(ctx, gen.GetActiveInspectionSignatureParams{InspectionID: &in.ID, Purpose: domain.SignInspector}); err == nil {
			target.Countersigns = isig.ContentHash
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		sig, err := s.createSignature(ctx, q, r, sp, target, &files)
		if err != nil {
			return err
		}
		n, err := q.CloseSignatureRequest(ctx, gen.CloseSignatureRequestParams{
			Status: "signed", SignatureID: &sig.ID, ClosedBy: currentUserID(ctx), ID: req.ID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errRequestClosed
		}
		s.audit(ctx, q, "signature_request", req.ID, "signed", nil)
		if req.RequestedBy != nil {
			s.notify(ctx, q, []int64{*req.RequestedBy}, note{
				kind: notifySignatureCompleted, link: "/inspections/" + idStr(in.ID),
				params: map[string]string{"ref": in.WoRef, "stage": string(in.Stage), "name": sp.Name},
			})
		}
		return nil
	})
	if err != nil {
		s.dropFiles(ctx, files)
		if errors.Is(err, errRequestClosed) || isUniqueViolation(err) {
			s.flash(ctx, appctx.T(ctx, "تم التوقيع على هذا الفحص مسبقاً"), "warn")
			http.Redirect(w, r, "/inspections/"+idStr(in.ID), http.StatusSeeOther)
			return
		}
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم توقيع الفحص. شكراً لك."), "ok")
	http.Redirect(w, r, "/inspections/"+idStr(in.ID), http.StatusSeeOther)
}

var errRequestClosed = errors.New("signature request already closed")

// inspectionSignDecline records that the contractor declines to sign, with a reason.
func (s *Server) inspectionSignDecline(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	in, req, ok := s.pendingRequestFor(w, r)
	if !ok {
		return
	}
	reason := strings.Join(strings.Fields(r.PostFormValue("decline_reason")), " ")
	if n := len([]rune(reason)); n < 3 || n > 500 {
		d, err := s.loadInspection(ctx, in.ID)
		if err != nil {
			s.serverError(w, r, err)
			return
		}
		d.Sign.Errors = map[string]string{"decline_reason": appctx.T(ctx, "اكتب سبب رفض التوقيع")}
		d.Sign.Values["decline_reason"] = reason
		s.render(w, r, http.StatusUnprocessableEntity, views.InspectionPage(d))
		return
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.CloseSignatureRequest(ctx, gen.CloseSignatureRequestParams{
			Status: "declined", DeclineReason: reason, ClosedBy: currentUserID(ctx), ID: req.ID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return errRequestClosed
		}
		s.audit(ctx, q, "signature_request", req.ID, "declined", map[string]any{"reason": reason})
		if req.RequestedBy != nil {
			s.notify(ctx, q, []int64{*req.RequestedBy}, note{
				kind: notifySignatureDeclined, link: "/inspections/" + idStr(in.ID),
				params: map[string]string{"ref": in.WoRef, "stage": string(in.Stage), "reason": reason},
			})
		}
		return nil
	})
	if err != nil && !errors.Is(err, errRequestClosed) {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم تسجيل رفض التوقيع وإبلاغ المفتش"), "")
	http.Redirect(w, r, "/inspections/"+idStr(in.ID), http.StatusSeeOther)
}

// inspectionSignRequest asks the contractor again (staff), e.g. after a decline.
func (s *Server) inspectionSignRequest(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	in, err := s.q.GetInspection(ctx, id)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	wo, err := s.q.GetWorkOrder(ctx, in.WorkOrderID)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	can, err := s.canRemoteSign(ctx, wo)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if in.Status != gen.InspectionStatusSubmitted || !can {
		s.badRequest(w, r, appctx.T(ctx, "لا يوجد حساب نشط لهذا المقاول في بوابة المقاولين"))
		return
	}
	if _, err := s.q.GetActiveInspectionSignature(ctx, gen.GetActiveInspectionSignatureParams{InspectionID: &in.ID, Purpose: domain.SignContractorRep}); err == nil {
		s.badRequest(w, r, appctx.T(ctx, "تم التوقيع على هذا الفحص مسبقاً"))
		return
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		req, err := q.CreateSignatureRequest(ctx, gen.CreateSignatureRequestParams{
			InspectionID: in.ID, ContractorID: *wo.ContractorID, RequestedBy: currentUserID(ctx),
		})
		if err != nil {
			return err
		}
		if err := q.SetRepAbsentReason(ctx, gen.SetRepAbsentReasonParams{ID: in.ID, RepAbsentReason: ""}); err != nil {
			return err
		}
		s.audit(ctx, q, "signature_request", req.ID, "requested", nil)
		return s.notifySignatureRequested(ctx, q, in, *wo.ContractorID)
	})
	if err != nil && !isUniqueViolation(err) {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "أُرسل طلب التوقيع إلى المقاول"), "ok")
	http.Redirect(w, r, "/inspections/"+idStr(id), http.StatusSeeOther)
}

// ---------------------------------------------------------------- quality approval (admin)

func (s *Server) workOrderApprove(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	sp, errs := s.readSignature(ctx, r, "sig_approval", domain.SignQualityApproval, appctx.User(ctx))
	if len(errs) > 0 {
		s.renderWorkOrderShow(w, r, id, http.StatusUnprocessableEntity, views.SignForm{
			Errors: errs, Values: map[string]string{"sig_approval_method": r.PostFormValue("sig_approval_method"), "sig_approval_data": r.PostFormValue("sig_approval_data")},
		})
		return
	}
	var files []string
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		p, err := approvalPayload(ctx, q, id)
		if err != nil {
			return err
		}
		if !canApprove(p) {
			return errNotApprovable
		}
		_, err = s.createSignature(ctx, q, r, sp, sealTarget{WorkOrderID: id, Approval: &p}, &files)
		return err
	})
	if err != nil {
		s.dropFiles(ctx, files)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			s.notFound(w, r)
		case errors.Is(err, errNotApprovable):
			s.badRequest(w, r, appctx.T(ctx, "يُعتمد أمر العمل بعد اجتياز فحص ما بعد التنفيذ وإغلاق جميع الملاحظات."))
		case isUniqueViolation(err):
			s.flash(ctx, appctx.T(ctx, "أمر العمل معتمد مسبقاً من إدارة الجودة"), "warn")
			http.Redirect(w, r, "/work-orders/"+idStr(id), http.StatusSeeOther)
		default:
			s.serverError(w, r, err)
		}
		return
	}
	s.flash(ctx, appctx.T(ctx, "تم اعتماد أمر العمل من إدارة الجودة"), "ok")
	http.Redirect(w, r, "/work-orders/"+idStr(id), http.StatusSeeOther)
}

// workOrderApprovalRevoke withdraws the quality approval, with a reason.
func (s *Server) workOrderApprovalRevoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	reason := strings.Join(strings.Fields(r.PostFormValue("reason")), " ")
	if n := len([]rune(reason)); n < 3 || n > 300 {
		s.renderWorkOrderShow(w, r, id, http.StatusUnprocessableEntity, views.SignForm{
			Errors: map[string]string{"revoke_reason": appctx.T(ctx, "اكتب سبب إلغاء الاعتماد")}, Values: map[string]string{"revoke_reason": reason},
		})
		return
	}
	if err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return s.revokeApproval(ctx, s.q.WithTx(tx), id, reason)
	}); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.flash(ctx, appctx.T(ctx, "أُلغي اعتماد إدارة الجودة"), "")
	http.Redirect(w, r, "/work-orders/"+idStr(id), http.StatusSeeOther)
}

// ---------------------------------------------------------------- verification

// verifyPage looks a signature up by the code printed under it.
func (s *Server) verifyPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if raw := r.URL.Query().Get("code"); raw != "" {
		if code := domain.NormalizeVerifyCode(raw); code != "" {
			http.Redirect(w, r, "/verify/"+code, http.StatusSeeOther) //nolint:gosec // code is normalised to XXXX-XXXX-XXXX (letters and digits only), a same-site path
			return
		}
		s.render(w, r, http.StatusUnprocessableEntity, views.VerifyPage(views.VerifyData{Code: raw, Error: appctx.T(ctx, "رمز التحقق غير صحيح. يتكون من 12 حرفاً ورقماً.")}))
		return
	}
	s.render(w, r, http.StatusOK, views.VerifyPage(views.VerifyData{}))
}

func (s *Server) verifyCode(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	code := domain.NormalizeVerifyCode(r.PathValue("code"))
	notFound := func() {
		s.render(w, r, http.StatusNotFound, views.VerifyPage(views.VerifyData{Code: r.PathValue("code"), Error: appctx.T(ctx, "لا يوجد توقيع بهذا الرمز.")}))
	}
	if code == "" {
		notFound()
		return
	}
	sig, err := s.q.GetSignatureByCode(ctx, &code)
	if err != nil {
		if isNoRows(err) {
			notFound()
			return
		}
		s.serverError(w, r, err)
		return
	}
	wo, err := s.q.GetWorkOrder(ctx, sig.WorkOrderID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !canSeeContractor(ctx, wo.ContractorID) {
		notFound()
		return
	}
	d := views.VerifyData{Code: code, WO: &wo}
	if sig.RevokedBy != nil {
		if u, err := s.q.GetUser(ctx, *sig.RevokedBy); err == nil {
			d.RevokedBy = u.Name
		}
	}
	check := s.checkSignature(ctx, sig)
	d.Check = &check
	s.render(w, r, http.StatusOK, views.VerifyPage(d))
}

// ---------------------------------------------------------------- saved signature (account)

// accountSignatureSave stores the user's own signature for one-tap signing.
func (s *Server) accountSignatureSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := appctx.User(ctx)
	method := r.PostFormValue("sig_saved_method")
	b, ok := decodeSignatureImage(r.PostFormValue("sig_saved_data"))
	if !ok || (method != domain.MethodDrawn && method != domain.MethodTyped && method != domain.MethodUploaded) {
		s.renderSecurity(w, r, http.StatusUnprocessableEntity, views.SecurityData{SigError: appctx.T(ctx, "التوقيع فارغ أو غير صالح، وقّع مرة أخرى")})
		return
	}
	key, _, ctype, err := s.store.Save(ctx, bytes.NewReader(b))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if ctype != "image/png" {
		_ = s.store.Delete(ctx, key)
		s.badRequest(w, r, appctx.T(ctx, "التوقيع فارغ أو غير صالح، وقّع مرة أخرى"))
		return
	}
	if err := s.q.SetUserSignature(ctx, gen.SetUserSignatureParams{SignatureKey: &key, ID: u.ID}); err != nil {
		_ = s.store.Delete(ctx, key)
		s.serverError(w, r, err)
		return
	}
	// Signed records keep their own copy, so the old file can go.
	if u.SignatureKey != nil {
		_ = s.store.Delete(ctx, *u.SignatureKey)
	}
	s.audit(ctx, s.q, "user", u.ID, "signature_saved", map[string]any{"method": domain.Label(domain.SignMethodLabels, method)})
	s.flash(ctx, appctx.T(ctx, "تم حفظ توقيعك"), "ok")
	http.Redirect(w, r, "/account/security", http.StatusSeeOther)
}

func (s *Server) accountSignatureDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := appctx.User(ctx)
	if err := s.q.SetUserSignature(ctx, gen.SetUserSignatureParams{ID: u.ID}); err != nil {
		s.serverError(w, r, err)
		return
	}
	if u.SignatureKey != nil {
		_ = s.store.Delete(ctx, *u.SignatureKey)
	}
	s.audit(ctx, s.q, "user", u.ID, "signature_removed", nil)
	s.flash(ctx, appctx.T(ctx, "تم حذف توقيعك المحفوظ"), "")
	http.Redirect(w, r, "/account/security", http.StatusSeeOther)
}

// accountSignatureImage shows the signed-in user's own saved signature.
func (s *Server) accountSignatureImage(w http.ResponseWriter, r *http.Request) {
	u := appctx.User(r.Context())
	if u.SignatureKey == nil {
		s.notFound(w, r)
		return
	}
	f, err := s.store.Open(r.Context(), *u.SignatureKey)
	if err != nil {
		s.notFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, no-cache")
	var mod = u.UpdatedAt
	if u.SignatureUpdatedAt != nil {
		mod = *u.SignatureUpdatedAt
	}
	http.ServeContent(w, r, "", mod, f)
}
