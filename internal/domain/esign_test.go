package domain

import (
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

func sampleEnvelope() Envelope {
	lat, lng := 21.4133, 39.8933
	acc := float32(12)
	return Envelope{
		Version: 1, Purpose: SignInspector, WorkOrderID: 7, Signer: "سالم", SignerUserID: 3, Method: MethodDrawn,
		SignedAt:    time.Date(2026, 11, 30, 9, 15, 30, 123456789, time.FixedZone("AST", 3*3600)),
		ImageSHA256: "ab", ConsentVersion: ConsentVersion, ConsentText: ConsentText(i18n.AR, SignInspector),
		IP: "10.0.0.5", UserAgent: "Mozilla/5.0", Lat: &lat, Lng: &lng, Accuracy: &acc,
		Inspection: &InspectionPayload{
			ID: 11, WorkOrder: "WO-1", Stage: "after", Attempt: 1, InspectedOn: "2026-11-30", Inspector: "سالم", InspectorID: 3,
			Checklist: "بعد التنفيذ", Score: 92.5, Passed: true,
			Items:    []SealedItem{{"A02", "C", ""}, {"A01", "P", "تسرب بسيط"}},
			Findings: []SealedFinding{{9, "A01"}, {4, ""}},
		},
	}
}

func TestEnvelopeCanonical(t *testing.T) {
	e := sampleEnvelope()
	body, hash := e.Canonical()
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(hash) {
		t.Fatalf("hash = %q", hash)
	}

	// Order of items/findings and the time zone don't matter.
	e2 := sampleEnvelope()
	e2.Inspection.Items[0], e2.Inspection.Items[1] = e2.Inspection.Items[1], e2.Inspection.Items[0]
	e2.Inspection.Findings[0], e2.Inspection.Findings[1] = e2.Inspection.Findings[1], e2.Inspection.Findings[0]
	e2.SignedAt = e2.SignedAt.UTC()
	if _, h2 := e2.Canonical(); h2 != hash {
		t.Fatal("same content must hash the same")
	}
	// Canonical must not reorder the caller's slices.
	if e2.Inspection.Items[0].Code != "A01" {
		t.Fatal("Canonical changed the caller's payload")
	}

	// Sub-microsecond time is below what the database keeps.
	e3 := sampleEnvelope()
	e3.SignedAt = e3.SignedAt.Add(100 * time.Nanosecond)
	if _, h3 := e3.Canonical(); h3 != hash {
		t.Fatal("time beyond database precision must not change the hash")
	}

	// A stored envelope (JSON, as kept in jsonb) re-hashes identically.
	var back Envelope
	if err := json.Unmarshal(body, &back); err != nil {
		t.Fatal(err)
	}
	if _, hb := back.Canonical(); hb != hash {
		t.Fatal("round-tripped envelope must hash the same")
	}

	// Any change to what was signed changes the hash.
	changes := map[string]func(*Envelope){
		"score":     func(e *Envelope) { e.Inspection.Score = 92.4 },
		"rating":    func(e *Envelope) { e.Inspection.Items[0].Rating = "N" },
		"note":      func(e *Envelope) { e.Inspection.Items[1].Note = "" },
		"finding":   func(e *Envelope) { e.Inspection.Findings = e.Inspection.Findings[:1] },
		"signer":    func(e *Envelope) { e.Signer = "خالد" },
		"time":      func(e *Envelope) { e.SignedAt = e.SignedAt.Add(time.Second) },
		"image":     func(e *Envelope) { e.ImageSHA256 = "cd" },
		"consent":   func(e *Envelope) { e.ConsentText = "x" },
		"ip":        func(e *Envelope) { e.IP = "10.0.0.6" },
		"location":  func(e *Envelope) { v := 21.5; e.Lat = &v },
		"purpose":   func(e *Envelope) { e.Purpose = SignContractorRep },
		"countersg": func(e *Envelope) { e.Countersigns = "ff" },
	}
	for name, change := range changes {
		c := sampleEnvelope()
		change(&c)
		if _, h := c.Canonical(); h == hash {
			t.Errorf("changing %s must change the hash", name)
		}
	}
}

func TestSealAndVerifyCode(t *testing.T) {
	key, old := []byte("current-key-0123456789abcdef0123"), []byte("retired-key-0123456789abcdef0123")
	_, hash := sampleEnvelope().Canonical()
	seal := Seal(key, hash)
	if !SealOK([][]byte{key}, hash, seal) {
		t.Fatal("seal must verify with its key")
	}
	if SealOK([][]byte{[]byte("other")}, hash, seal) {
		t.Fatal("seal must not verify with another key")
	}
	if !SealOK([][]byte{key, old}, hash, Seal(old, hash)) {
		t.Fatal("seal must verify with a retired key still trusted")
	}
	if SealOK([][]byte{key}, hash+"0", seal) || SealOK([][]byte{key}, hash, "zz") || SealOK([][]byte{key}, hash, "") {
		t.Fatal("tampered hash or seal must fail")
	}

	code := VerifyCode(seal)
	if !regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}-[0-9A-HJKMNP-TV-Z]{4}$`).MatchString(code) {
		t.Fatalf("code = %q", code)
	}
	if VerifyCode(Seal(key, hash+"x")) == code {
		t.Fatal("different seals should give different codes")
	}
	if VerifyCode("nothex") != "" {
		t.Fatal("bad seal gives no code")
	}
}

func TestNormalizeVerifyCode(t *testing.T) {
	tests := []struct{ in, want string }{
		{"ABCD-EF01-2345", "ABCD-EF01-2345"},
		{"abcd ef01 2345", "ABCD-EF01-2345"},
		{"abcdefo1i345", "ABCD-EF01-1345"},
		{"٠١٢٣-٤٥٦٧-٨٩AB", "0123-4567-89AB"},
		{"ABCD-EF01-234", ""},
		{"ABCD-EF01-234U", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := NormalizeVerifyCode(tt.in); got != tt.want {
			t.Errorf("NormalizeVerifyCode(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSignatureState(t *testing.T) {
	ok := SigCheck{SealOK: true, HashOK: true, ImageOK: true, Unchanged: true}
	tests := []struct {
		name string
		c    SigCheck
		want string
	}{
		{"all good", ok, SigValid},
		{"record changed", SigCheck{SealOK: true, HashOK: true, ImageOK: true}, SigModified},
		{"forged seal", SigCheck{HashOK: true, ImageOK: true, Unchanged: true}, SigInvalid},
		{"edited evidence", SigCheck{SealOK: true, ImageOK: true, Unchanged: true}, SigInvalid},
		{"swapped image", SigCheck{SealOK: true, HashOK: true, Unchanged: true}, SigInvalid},
		{"revoked", SigCheck{Revoked: true, SealOK: true, HashOK: true, ImageOK: true, Unchanged: true}, SigRevoked},
		{"revoked but forged", SigCheck{Revoked: true}, SigInvalid},
		{"legacy", SigCheck{Legacy: true}, SigLegacy},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SignatureState(tt.c); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestInspectionChanges(t *testing.T) {
	signed := *sampleEnvelope().Inspection
	same := *sampleEnvelope().Inspection
	same.Items = []SealedItem{same.Items[1], same.Items[0]}
	if got := InspectionChanges(signed, same); len(got) != 0 {
		t.Fatalf("no changes expected, got %v", got)
	}
	now := *sampleEnvelope().Inspection
	now.Items = []SealedItem{{"A01", "N", "تسرب بسيط"}, {"A02", "C", ""}, {"A03", "C", ""}}
	now.Score = 80
	now.Notes = "تعديل"
	got := InspectionChanges(signed, now)
	want := []string{"النتيجة", "ملاحظات عامة", "A01", "A03"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestApprovalChanges(t *testing.T) {
	a := ApprovalPayload{WorkOrderID: 1, WorkOrder: "WO-1", Status: "accepted", AfterInspectionID: 2, AfterScore: 95,
		AfterPassed: true, AfterSeal: "aa", ClosedFindings: []int64{3, 1}}
	b := a
	b.ClosedFindings = []int64{1, 3}
	if got := ApprovalChanges(a, b); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	b.Status = "completed"
	b.OpenFindings = 1
	if got := ApprovalChanges(a, b); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestValidateSign(t *testing.T) {
	good := SignInput{Method: MethodDrawn, HasImage: true, Consent: true}
	if errs := ValidateSign(good); len(errs) != 0 {
		t.Fatalf("unexpected %v", errs)
	}
	errs := ValidateSign(SignInput{Method: "stamp", NeedName: true, SignerName: " س "})
	for _, k := range []string{"method", "image", "consent", "name"} {
		if errs[k] == "" {
			t.Errorf("want error for %s", k)
		}
	}
	if errs := ValidateSign(SignInput{Method: MethodLegacy, HasImage: true, Consent: true}); errs["method"] == "" {
		t.Fatal("legacy is not a method a signer can pick")
	}
	named := SignInput{Method: MethodTyped, HasImage: true, Consent: true, NeedName: true, SignerName: "سالم العتيبي"}
	if errs := ValidateSign(named); len(errs) != 0 {
		t.Fatalf("unexpected %v", errs)
	}
}

func TestValidateRepChoice(t *testing.T) {
	tests := []struct {
		choice, reason string
		canRemote, ok  bool
	}{
		{RepNow, "", false, true},
		{RepRemote, "", true, true},
		{RepRemote, "", false, false},
		{RepAbsent, "غادر الموقع قبل نهاية الفحص", false, true},
		{RepAbsent, " ", false, false},
		{"", "", true, false},
		{"maybe", "", true, false},
	}
	for _, tt := range tests {
		if got := ValidateRepChoice(tt.choice, tt.reason, tt.canRemote, i18n.AR); (got == "") != tt.ok {
			t.Errorf("ValidateRepChoice(%q, %q, %v) = %q", tt.choice, tt.reason, tt.canRemote, got)
		}
	}
}

func TestConsentTextPerPurpose(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range []string{SignInspector, SignContractorRep, SignQualityApproval} {
		for _, l := range []i18n.Lang{i18n.AR, i18n.EN} {
			txt := ConsentText(l, p)
			if txt == "" || seen[txt] {
				t.Fatalf("consent for %s/%s empty or reused", p, l)
			}
			seen[txt] = true
		}
	}
}
