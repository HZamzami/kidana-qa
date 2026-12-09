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
	"sig_rep_method", "sig_rep_data", "sig_rep_name", "sig_rep_reservations",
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
	if e := domain.ValidateRepChoice(out.Choice, out.Reason, appctx.Lang(ctx)); e != "" {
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
func (s *Server) signSubmitted(ctx context.Context, q *gen.Queries, r *http.Request, in gen.GetInspectionRow, sign submitSign, files *[]string) error {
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
	case domain.RepAbsent:
		return q.SetRepAbsentReason(ctx, gen.SetRepAbsentReasonParams{ID: in.ID, RepAbsentReason: sign.Reason})
	}
	return nil
}

// loadSignOff fills the sign-off parts of the inspection page.
func (s *Server) loadSignOff(ctx context.Context, d *views.InspectionData) error {
	sigs, err := s.q.ListSignaturesByInspection(ctx, &d.I.ID)
	if err != nil {
		return err
	}
	d.Signatures = sigs
	if u := appctx.User(ctx); u != nil {
		d.HasSavedSig = u.SignatureKey != nil
	}
	if d.Sign.Values == nil {
		d.Sign = views.SignForm{Values: map[string]string{}, Errors: map[string]string{}}
	}
	return nil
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
