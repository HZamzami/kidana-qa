package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/HZamzami/kidana-quality/internal/config"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
)

// signaturePNG is a drawn-looking signature: a thick wavy stroke.
func signaturePNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 240, 80))
	ink := color.NRGBA{R: 0x4C, G: 0x4F, B: 0x53, A: 0xFF}
	for x := 10; x < 230; x++ {
		y := 40 + int(18*math.Sin(float64(x)/14))
		for d := -2; d <= 2; d++ {
			img.SetNRGBA(x, y+d, ink)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func pngURL(b []byte) string { return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b) }

func sigDataURL() string { return pngURL(signaturePNG()) }

// signOff is a valid sign-off for the submit form: the inspector draws a
// signature and agrees; the contractor's representative was not present.
// extra overrides or adds fields.
func signOff(extra url.Values) url.Values {
	v := url.Values{
		"sig_inspector_method": {"drawn"}, "sig_inspector_data": {sigDataURL()}, "sig_inspector_consent": {"1"},
		"rep_choice": {"absent"}, "rep_absent_reason": {"غادر الموقع قبل نهاية الفحص"},
	}
	for k, vs := range extra {
		v[k] = vs
	}
	return v
}

func TestSignatureImageChecks(t *testing.T) {
	blank := image.NewNRGBA(image.Rect(0, 0, 240, 80))
	var b bytes.Buffer
	_ = png.Encode(&b, blank)
	dot := image.NewNRGBA(image.Rect(0, 0, 240, 80))
	dot.SetNRGBA(10, 10, color.NRGBA{A: 255})
	var d bytes.Buffer
	_ = png.Encode(&d, dot)
	full := image.NewNRGBA(image.Rect(0, 0, 240, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 240; x++ {
			full.SetNRGBA(x, y, color.NRGBA{A: 255})
		}
	}
	var f bytes.Buffer
	_ = png.Encode(&f, full)
	white := image.NewNRGBA(image.Rect(0, 0, 240, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 240; x++ {
			white.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var w bytes.Buffer
	_ = png.Encode(&w, white)
	huge := image.NewNRGBA(image.Rect(0, 0, 3000, 50))
	var h bytes.Buffer
	_ = png.Encode(&h, huge)

	tests := []struct {
		name string
		in   string
		ok   bool
	}{
		{"drawn signature", sigDataURL(), true},
		{"blank", pngURL(b.Bytes()), false},
		{"white paper only", pngURL(w.Bytes()), false},
		{"a single dot", pngURL(d.Bytes()), false},
		{"a filled box", pngURL(f.Bytes()), false},
		{"too wide", pngURL(h.Bytes()), false},
		{"not a png", "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 200))), false},
		{"jpeg prefix", strings.Replace(sigDataURL(), "image/png", "image/jpeg", 1), false},
		{"bad base64", "data:image/png;base64,***", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := decodeSignatureImage(tt.in); ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.2:5555"
	r.Header.Set("X-Forwarded-For", "203.0.113.9, 198.51.100.7")
	if got := (&Server{}).clientIP(r); got != "10.0.0.2" {
		t.Fatalf("without TRUST_PROXY the header is ignored, got %s", got)
	}
	s := &Server{cfg: config.Config{TrustProxy: true}}
	if got := s.clientIP(r); got != "198.51.100.7" {
		t.Fatalf("behind the proxy, the entry it appended counts, got %s", got)
	}
	r.Header.Set("X-Forwarded-For", "garbage")
	if got := s.clientIP(r); got != "10.0.0.2" {
		t.Fatalf("a malformed header falls back to the peer, got %s", got)
	}
}

// TestESignatures: sign-off on submit (the representative signs on the
// inspector's device), verification and tamper detection, revocation on reopen, the quality
// approval, saved signatures, and the print record.
func TestESignatures(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	conA := must(e.q.CreateContractor(ctx, gen.CreateContractorParams{Name: "مقاول أ"}))
	insp := e.login("inspector@test.local")
	admin := e.login("admin@test.local")
	inspector := must(e.q.GetUserByEmail(ctx, "inspector@test.local"))

	sites, _ := e.q.ListActiveSites(ctx)
	systems, _ := e.q.ListActiveSystems(ctx)
	groups, _ := e.q.ListActiveAssetGroups(ctx)
	mkWO := func(ref string) gen.WorkOrder {
		res := e.post(insp, "/work-orders", url.Values{
			"type": {"CM"}, "ref": {ref}, "site_id": {idStr(sites[0].ID)}, "system_id": {idStr(systems[0].ID)},
			"asset_group_id": {idStr(groups[0].ID)}, "contractor_id": {idStr(conA.ID)}, "priority": {"normal"},
		})
		if res.StatusCode != http.StatusSeeOther {
			t.Fatalf("create %s: %d", ref, res.StatusCode)
		}
		return must(e.q.GetWorkOrderByRef(ctx, ref))
	}
	inspectAllCompliant := func(wo gen.WorkOrder, stage string) int64 {
		e.post(insp, "/work-orders/"+idStr(wo.ID)+"/inspections", url.Values{"stage": {stage}})
		var id int64
		for _, in := range must(e.q.ListInspectionsByWorkOrder(ctx, wo.ID)) {
			if string(in.Stage) == stage && in.Status == gen.InspectionStatusDraft {
				id = in.ID
			}
		}
		if id == 0 {
			t.Fatalf("no %s draft", stage)
		}
		for _, it := range must(e.q.ListInspectionItems(ctx, id)) {
			e.post(insp, "/inspections/"+idStr(id)+"/items/"+idStr(it.CriterionID), url.Values{"rating": {"C"}})
		}
		return id
	}
	verify := func(c *http.Client, code string) (int, string) {
		res, body := e.get(c, "/verify/"+code)
		return res.StatusCode, body
	}

	wo := mkWO("WO-S1")
	in := inspectAllCompliant(wo, "after")
	path := "/inspections/" + idStr(in)

	// The inspector must sign, with a real signature, and agree.
	for name, form := range map[string]url.Values{
		"no signature": {"rep_choice": {"absent"}, "rep_absent_reason": {"غير موجود"}},
		"blank": signOff(url.Values{"sig_inspector_data": {pngURL(func() []byte {
			var b bytes.Buffer
			_ = png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 200, 60)))
			return b.Bytes()
		}())}}),
		"no consent":      signOff(url.Values{"sig_inspector_consent": nil}),
		"no rep choice":   signOff(url.Values{"rep_choice": nil}),
		"absent no why":   signOff(url.Values{"rep_absent_reason": {" "}}),
		"rep now no name": signOff(url.Values{"rep_choice": {"now"}, "sig_rep_method": {"drawn"}, "sig_rep_data": {sigDataURL()}, "sig_rep_consent": {"1"}}),
		"saved but none":  signOff(url.Values{"sig_inspector_method": {"saved"}, "sig_inspector_data": nil}),
	} {
		if res := e.post(insp, path+"/submit", form); res.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d", name, res.StatusCode)
		}
	}
	if n := len(must(e.q.ListSignaturesByInspection(ctx, &in))); n != 0 {
		t.Fatalf("refused submits must not leave signatures, got %d", n)
	}
	if got := must(e.q.GetInspection(ctx, in)); got.Status != gen.InspectionStatusDraft {
		t.Fatal("a refused submit must leave the draft")
	}

	// The portal is gone: "sign later" is refused.
	if res := e.post(insp, path+"/submit", signOff(url.Values{"rep_choice": {"remote"}})); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("remote rep choice: %d", res.StatusCode)
	}
	// Submit; the representative signs now on the inspector's device.
	repNow := url.Values{"rep_choice": {"now"}, "sig_rep_method": {"typed"}, "sig_rep_data": {sigDataURL()}, "sig_rep_name": {"خالد المقاول"},
		"sig_rep_reservations": {"القطعة البديلة لم تصل بعد"}, "sig_rep_consent": {"1"}, "lat": {"21.4133"}, "lng": {"39.8933"}, "accuracy": {"9"}}
	if res := e.post(insp, path+"/submit", signOff(repNow)); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("submit: %d", res.StatusCode)
	}
	isig := must(e.q.GetActiveInspectionSignature(ctx, gen.GetActiveInspectionSignatureParams{InspectionID: &in, Purpose: domain.SignInspector}))
	if isig.SignerUserID == nil || *isig.SignerUserID != inspector.ID || isig.SignerName != inspector.Name || isig.Method != "drawn" ||
		isig.VerifyCode == nil || isig.Lat == nil || isig.ConsentText == "" || isig.Ip == "" || len(isig.Seal) != 64 {
		t.Fatalf("inspector signature evidence incomplete: %+v", isig)
	}
	if !domain.SealOK([][]byte{[]byte(testSigningKey)}, isig.ContentHash, isig.Seal) {
		t.Fatal("seal must verify with the server key")
	}
	code := *isig.VerifyCode
	// Verification by code (typed loosely) and by the record's viewers only.
	if st, body := verify(insp, code); st != http.StatusOK || !strings.Contains(body, "توقيع سليم") {
		t.Fatalf("verify: %d", st)
	}
	res, _ := e.get(insp, "/verify?code="+url.QueryEscape(strings.ToLower(strings.ReplaceAll(code, "-", " "))))
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/verify/"+code {
		t.Fatalf("loose code: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if st, _ := verify(insp, "AAAA-BBBB-CCCC"); st != http.StatusNotFound {
		t.Fatalf("unknown code: %d", st)
	}
	if res, _ := e.get(insp, "/signatures/"+idStr(isig.ID)+"/image"); res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("signature image: %d", res.StatusCode)
	}
	rsig := must(e.q.GetActiveInspectionSignature(ctx, gen.GetActiveInspectionSignatureParams{InspectionID: &in, Purpose: domain.SignContractorRep}))
	var env domain.Envelope
	_ = json.Unmarshal(rsig.Payload, &env)
	if rsig.SignerName != "خالد المقاول" || rsig.SignerUserID != nil || env.Countersigns != isig.ContentHash || env.Inspection == nil {
		t.Fatal("the representative's on-site signature names them and countersigns the inspector's")
	}
	if rsig.Reservations != "القطعة البديلة لم تصل بعد" || env.Reservations != rsig.Reservations {
		t.Fatalf("the representative's reservations are stored and sealed: %q / %q", rsig.Reservations, env.Reservations)
	}

	// Tampering: a changed record shows as modified; edited evidence as invalid.
	if _, err := e.pool.Exec(ctx, "UPDATE inspection_items SET note = 'تعديل لاحق' WHERE inspection_id = $1", in); err != nil {
		t.Fatal(err)
	}
	if _, body := verify(insp, code); !strings.Contains(body, "عُدّل السجل بعد التوقيع") {
		t.Fatal("a change after signing must show")
	}
	if _, err := e.pool.Exec(ctx, "UPDATE inspection_items SET note = '' WHERE inspection_id = $1", in); err != nil {
		t.Fatal(err)
	}
	if _, body := verify(insp, code); !strings.Contains(body, "توقيع سليم") {
		t.Fatal("restored content verifies again")
	}
	if _, err := e.pool.Exec(ctx, "UPDATE signatures SET signer_name = 'شخص آخر' WHERE id = $1", isig.ID); err != nil {
		t.Fatal(err)
	}
	if _, body := verify(insp, code); !strings.Contains(body, "بيانات التوقيع غير سليمة") {
		t.Fatal("edited evidence must not verify")
	}
	if _, err := e.pool.Exec(ctx, "UPDATE signatures SET signer_name = $2 WHERE id = $1", isig.ID, isig.SignerName); err != nil {
		t.Fatal(err)
	}

	// The print carries the signatures, their codes and the QR.
	_, page := e.get(insp, "/work-orders/"+idStr(wo.ID)+"/print")
	if !strings.Contains(page, code) || !strings.Contains(page, *rsig.VerifyCode) || !strings.Contains(page, "data:image/png;base64,") ||
		strings.Count(page, "/signatures/") < 2 {
		t.Fatal("print must show the signatures, codes and QR")
	}

	// Quality approval: admin only, once, on an accepted work order.
	if st := must(e.q.GetWorkOrder(ctx, wo.ID)).Status; st != gen.WoStatusAccepted {
		t.Fatalf("status %s", st)
	}
	approve := url.Values{"sig_approval_method": {"drawn"}, "sig_approval_data": {sigDataURL()}, "sig_approval_consent": {"1"}}
	if res := e.post(insp, "/work-orders/"+idStr(wo.ID)+"/approve", approve); res.StatusCode != http.StatusForbidden {
		t.Fatalf("inspector approve: %d", res.StatusCode)
	}
	if res := e.post(admin, "/work-orders/"+idStr(wo.ID)+"/approve", url.Values{"sig_approval_method": {"drawn"}, "sig_approval_data": {sigDataURL()}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("approve without consent: %d", res.StatusCode)
	}
	if res := e.post(admin, "/work-orders/"+idStr(wo.ID)+"/approve", approve); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("approve: %d", res.StatusCode)
	}
	asig := must(e.q.GetActiveQualityApproval(ctx, wo.ID))
	_ = json.Unmarshal(asig.Payload, &env)
	if env.Approval == nil || env.Approval.AfterSeal != isig.ContentHash || env.Approval.Status != "accepted" {
		t.Fatal("the approval must seal the after-work inspection's signature")
	}
	if res := e.post(admin, "/work-orders/"+idStr(wo.ID)+"/approve", approve); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("approve twice: %d", res.StatusCode)
	}
	if _, body := e.get(admin, "/work-orders/"+idStr(wo.ID)); !strings.Contains(body, *asig.VerifyCode) {
		t.Fatal("the work order page must show the approval")
	}
	if _, page := e.get(admin, "/work-orders/"+idStr(wo.ID)+"/print"); !strings.Contains(page, *asig.VerifyCode) {
		t.Fatal("the print must carry the approval")
	}

	// Reopening withdraws the inspection's signatures, and with acceptance
	// gone the approval too.
	if res := e.post(admin, path+"/reopen", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("reopen: %d", res.StatusCode)
	}
	if n := len(activeOf(must(e.q.ListSignaturesByInspection(ctx, &in)))); n != 0 {
		t.Fatalf("reopen must revoke, %d still active", n)
	}
	if _, err := e.q.GetActiveQualityApproval(ctx, wo.ID); err == nil {
		t.Fatal("the approval must be withdrawn when the order is no longer accepted")
	}
	if _, body := verify(insp, code); !strings.Contains(body, "توقيع ملغى") || !strings.Contains(body, "إعادة فتح الفحص للتصحيح") {
		t.Fatal("a withdrawn signature shows as withdrawn with its reason")
	}
	if res := e.post(insp, path+"/submit", signOff(nil)); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("resubmit: %d", res.StatusCode)
	}
	if n := len(activeOf(must(e.q.ListSignaturesByInspection(ctx, &in)))); n != 1 {
		t.Fatalf("resubmitted: %d active signatures", n)
	}
	if got := must(e.q.GetInspection(ctx, in)); got.RepAbsentReason == "" {
		t.Fatal("the absent reason is recorded")
	}

	// Saved signature: one tap, and the signed record keeps its own copy.
	if res := e.post(insp, "/account/signature", url.Values{"sig_saved_method": {"drawn"}, "sig_saved_data": {"data:image/png;base64,bm9wZQ=="}}); res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("save broken signature: %d", res.StatusCode)
	}
	if res := e.post(insp, "/account/signature", url.Values{"sig_saved_method": {"drawn"}, "sig_saved_data": {sigDataURL()}}); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save signature: %d", res.StatusCode)
	}
	if res, _ := e.get(insp, "/account/signature.png"); res.StatusCode != http.StatusOK {
		t.Fatalf("own saved signature: %d", res.StatusCode)
	}
	saved := *must(e.q.GetUser(ctx, inspector.ID)).SignatureKey
	wo2 := mkWO("WO-S2")
	in2 := inspectAllCompliant(wo2, "during")
	if res := e.post(insp, "/inspections/"+idStr(in2)+"/submit", signOff(url.Values{"sig_inspector_method": {"saved"}, "sig_inspector_data": nil})); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("submit with saved signature: %d", res.StatusCode)
	}
	s2 := must(e.q.GetActiveInspectionSignature(ctx, gen.GetActiveInspectionSignatureParams{InspectionID: &in2, Purpose: domain.SignInspector}))
	if s2.Method != "saved" || s2.ImageKey == saved {
		t.Fatal("a saved signature is copied into the record")
	}
	if res := e.post(insp, "/account/signature/delete", nil); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete saved: %d", res.StatusCode)
	}
	if _, body := verify(insp, *s2.VerifyCode); !strings.Contains(body, "توقيع سليم") {
		t.Fatal("deleting the saved signature must not affect signed records")
	}

	// Signed work orders are kept.
	if res := e.post(admin, "/work-orders/"+idStr(wo.ID)+"/delete", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete a signed work order: %d", res.StatusCode)
	}

	// History shows the signatures.
	if _, body := e.get(admin, "/work-orders/"+idStr(wo.ID)); !strings.Contains(body, "أُلغي التوقيع") {
		t.Fatal("the history lists signatures and withdrawals")
	}
}

func activeOf(sigs []gen.Signature) []gen.Signature {
	var out []gen.Signature
	for _, s := range sigs {
		if s.RevokedAt == nil {
			out = append(out, s)
		}
	}
	return out
}
