package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/HZamzami/kidana-quality/internal/i18n"
)

// Electronic signatures.
//
// A signature is valid evidence under the Saudi Electronic Transactions Law
// (and the usual ESIGN/UETA/eIDAS "simple electronic signature" baseline)
// when it shows intent and consent, is attributable to the signer, is bound
// to the content signed so later changes are detectable, and is kept with an
// audit trail. Each signature therefore stores an envelope: what was signed
// (a snapshot of the record), by whom, when, from where, with which consent
// statement, and the SHA-256 of the signature image. The SHA-256 of the
// envelope's canonical JSON is the content hash; an HMAC of that hash with a
// server-only key is the seal, so a database edit can't forge a signature.

// Signature purposes.
const (
	SignInspector       = "inspector"
	SignContractorRep   = "contractor_rep"
	SignQualityApproval = "quality_approval"
	SignRecordInspector = "record_inspector" // محضر إثبات حالة
	SignRecordRep       = "record_rep"
)

// Signature methods: how the signature image was made.
const (
	MethodDrawn    = "drawn"
	MethodTyped    = "typed"
	MethodUploaded = "uploaded" // only on old records; no longer offered
	MethodSaved    = "saved"
	MethodLegacy   = "legacy" // made before signatures were sealed
)

// ValidSignMethod reports whether m is a method a signer can choose: draw,
// type the name, or a saved signature. Uploading an image was dropped: it
// was rarely used and is the weakest proof that the signer meant it.
func ValidSignMethod(m string) bool {
	switch m {
	case MethodDrawn, MethodTyped, MethodSaved:
		return true
	}
	return false
}

// ConsentVersion identifies the consent statements below. Change it
// whenever their wording changes; each signature stores the text it showed.
const ConsentVersion = "2026-11"

// ConsentText is the statement the signer agrees to, in their language.
func ConsentText(lang i18n.Lang, purpose string) string {
	switch purpose {
	case SignContractorRep:
		return i18n.T(lang, "أقرّ بأنني اطلعت على نتيجة هذا الفحص وما سُجّل فيه من ملاحظات، وأن هذا توقيعي الإلكتروني ويعادل توقيعي الخطي وفق نظام التعاملات الإلكترونية.")
	case SignRecordInspector:
		return i18n.T(lang, "أقرّ بأن ما ورد في هذا المحضر شاهدته وصحيح، وأن هذا توقيعي الإلكتروني ويعادل توقيعي الخطي وفق نظام التعاملات الإلكترونية.")
	case SignRecordRep:
		return i18n.T(lang, "أقرّ بأنني اطلعت على هذا المحضر وما ورد فيه، وأن توقيعي لا يمنعني من إبداء تحفظاتي المكتوبة أعلاه، وأن هذا توقيعي الإلكتروني ويعادل توقيعي الخطي وفق نظام التعاملات الإلكترونية.")
	case SignQualityApproval:
		return i18n.T(lang, "أعتمد أمر العمل هذا بعد التحقق من نتيجة فحص ما بعد التنفيذ وإغلاق جميع ملاحظاته، وأقرّ بأن هذا توقيعي الإلكتروني ويعادل توقيعي الخطي وفق نظام التعاملات الإلكترونية.")
	default:
		return i18n.T(lang, "أقرّ بأنني أجريت هذا الفحص وأن نتيجته وما سُجّل فيه صحيح، وأن هذا توقيعي الإلكتروني ويعادل توقيعي الخطي وفق نظام التعاملات الإلكترونية.")
	}
}

// SealedItem is one rated criterion in a signed inspection.
type SealedItem struct {
	Code   string `json:"code"`
	Rating string `json:"rating"`
	Note   string `json:"note"`
}

// SealedFinding is a finding raised by a signed inspection. Only which
// findings were raised is sealed: their follow-up (severity, response,
// closure) carries on after the inspection and has its own history.
type SealedFinding struct {
	ID        int64  `json:"id"`
	Criterion string `json:"criterion"`
}

// InspectionPayload is the signed snapshot of a submitted inspection.
type InspectionPayload struct {
	ID             int64           `json:"id"`
	WorkOrder      string          `json:"work_order"`
	Stage          string          `json:"stage"`
	Attempt        int32           `json:"attempt"`
	InspectedOn    string          `json:"inspected_on"`
	Inspector      string          `json:"inspector"`
	InspectorID    int64           `json:"inspector_id"`
	Checklist      string          `json:"checklist"`
	Score          float64         `json:"score"`
	Passed         bool            `json:"passed"`
	CriticalFailed bool            `json:"critical_failed"`
	Notes          string          `json:"notes"`
	Items          []SealedItem    `json:"items"`
	Findings       []SealedFinding `json:"findings"`
}

// Normalize sorts the lists so the same content always hashes the same.
func (p *InspectionPayload) Normalize() {
	if p.Items == nil {
		p.Items = []SealedItem{}
	}
	if p.Findings == nil {
		p.Findings = []SealedFinding{}
	}
	sort.Slice(p.Items, func(i, j int) bool { return p.Items[i].Code < p.Items[j].Code })
	sort.Slice(p.Findings, func(i, j int) bool { return p.Findings[i].ID < p.Findings[j].ID })
}

// ApprovalPayload is the signed snapshot of a work order's quality approval.
type ApprovalPayload struct {
	WorkOrderID       int64   `json:"work_order_id"`
	WorkOrder         string  `json:"work_order"`
	Status            string  `json:"status"`
	AfterInspectionID int64   `json:"after_inspection_id"`
	AfterScore        float64 `json:"after_score"`
	AfterPassed       bool    `json:"after_passed"`
	AfterSeal         string  `json:"after_seal"` // content hash of the after-work inspector signature
	OpenFindings      int32   `json:"open_findings"`
	ClosedFindings    []int64 `json:"closed_findings"`
}

// Normalize sorts the lists so the same content always hashes the same.
func (p *ApprovalPayload) Normalize() {
	if p.ClosedFindings == nil {
		p.ClosedFindings = []int64{}
	}
	sort.Slice(p.ClosedFindings, func(i, j int) bool { return p.ClosedFindings[i] < p.ClosedFindings[j] })
}

// Envelope is everything a signature attests to.
type Envelope struct {
	Version        int                `json:"v"`
	Purpose        string             `json:"purpose"`
	WorkOrderID    int64              `json:"work_order_id"`
	Signer         string             `json:"signer"`
	SignerUserID   int64              `json:"signer_user_id,omitempty"`
	Method         string             `json:"method"`
	SignedAt       time.Time          `json:"signed_at"`
	ImageSHA256    string             `json:"image_sha256"`
	ConsentVersion string             `json:"consent_version"`
	ConsentText    string             `json:"consent_text"`
	IP             string             `json:"ip"`
	UserAgent      string             `json:"user_agent"`
	Lat            *float64           `json:"lat,omitempty"`
	Lng            *float64           `json:"lng,omitempty"`
	Accuracy       *float32           `json:"accuracy,omitempty"`
	Countersigns   string             `json:"countersigns,omitempty"` // contractor rep: the inspector's content hash
	Reservations   string             `json:"reservations,omitempty"` // contractor rep: تحفظات written when signing
	Inspection     *InspectionPayload `json:"inspection,omitempty"`
	Approval       *ApprovalPayload   `json:"approval,omitempty"`
	Record         *RecordPayload     `json:"record,omitempty"`
}

// SignedAtPrecision is how precisely the database stores time; the signing
// time is truncated to it so a stored envelope hashes exactly as signed.
const SignedAtPrecision = time.Microsecond

// Canonical returns the envelope's canonical JSON and its SHA-256 (hex).
// encoding/json writes struct fields in declaration order, so the same
// envelope always gives the same bytes.
func (e Envelope) Canonical() (body []byte, hash string) {
	e.SignedAt = e.SignedAt.UTC().Truncate(SignedAtPrecision)
	if e.Inspection != nil {
		p := *e.Inspection
		p.Items = append([]SealedItem(nil), p.Items...)
		p.Findings = append([]SealedFinding(nil), p.Findings...)
		p.Normalize()
		e.Inspection = &p
	}
	if e.Record != nil {
		p := *e.Record
		p.Witnesses = append([]string(nil), p.Witnesses...)
		p.Photos = append([]string(nil), p.Photos...)
		p.Normalize()
		e.Record = &p
	}
	if e.Approval != nil {
		p := *e.Approval
		p.ClosedFindings = append([]int64(nil), p.ClosedFindings...)
		p.Normalize()
		e.Approval = &p
	}
	body, err := json.Marshal(e)
	if err != nil { // only plain values: cannot fail
		panic(err)
	}
	sum := sha256.Sum256(body)
	return body, hex.EncodeToString(sum[:])
}

// Seal is the HMAC-SHA256 (hex) of a content hash with the signing key.
func Seal(key []byte, contentHash string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(contentHash))
	return hex.EncodeToString(m.Sum(nil))
}

// SealOK reports whether seal matches the content hash under any of the
// keys (the current one first, then retired ones still trusted).
func SealOK(keys [][]byte, contentHash, seal string) bool {
	want, err := hex.DecodeString(seal)
	if err != nil || len(want) != sha256.Size {
		return false
	}
	for _, k := range keys {
		m := hmac.New(sha256.New, k)
		m.Write([]byte(contentHash))
		if hmac.Equal(m.Sum(nil), want) {
			return true
		}
	}
	return false
}

// crockford is base32 without I, L, O and U, so codes read aloud or typed
// from paper are unambiguous.
var crockford = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// VerifyCode is the short code printed under a signature (XXXX-XXXX-XXXX),
// taken from the seal so it can't be guessed from the content.
func VerifyCode(seal string) string {
	b, err := hex.DecodeString(seal)
	if err != nil || len(b) < 8 {
		return ""
	}
	c := crockford.EncodeToString(b[:8])[:12]
	return c[0:4] + "-" + c[4:8] + "-" + c[8:12]
}

// NormalizeVerifyCode cleans a typed code: case, spaces and dashes, and the
// letters people confuse with digits.
func NormalizeVerifyCode(s string) string {
	s = strings.ToUpper(ASCIIDigits(s))
	s = strings.NewReplacer("O", "0", "I", "1", "L", "1", "-", "", " ", "", "‐", "", "–", "").Replace(s)
	if len(s) != 12 {
		return ""
	}
	for _, r := range s {
		if !strings.ContainsRune("0123456789ABCDEFGHJKMNPQRSTVWXYZ", r) {
			return ""
		}
	}
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12]
}

// Signature states shown when a signature is checked.
const (
	SigValid    = "valid"    // seal, hash and image check out and the record is unchanged
	SigModified = "modified" // genuine, but the record changed after signing
	SigInvalid  = "invalid"  // the stored evidence itself doesn't check out
	SigRevoked  = "revoked"  // withdrawn (e.g. the inspection was reopened)
	SigLegacy   = "legacy"   // made before sealing existed; can't be verified
)

// SigCheck is what was found when checking one signature.
type SigCheck struct {
	Legacy, Revoked                    bool
	SealOK, HashOK, ImageOK, Unchanged bool
}

// SignatureState decides how a checked signature is presented.
func SignatureState(c SigCheck) string {
	switch {
	case c.Legacy:
		return SigLegacy
	case !c.SealOK || !c.HashOK || !c.ImageOK:
		return SigInvalid
	case c.Revoked:
		return SigRevoked
	case !c.Unchanged:
		return SigModified
	}
	return SigValid
}

// InspectionChanges lists what differs between a signed inspection and the
// same inspection now, as Arabic labels (translated by the caller) or
// criterion codes.
func InspectionChanges(signed, now InspectionPayload) []string {
	signed.Normalize()
	now.Normalize()
	var out []string
	add := func(changed bool, label string) {
		if changed {
			out = append(out, label)
		}
	}
	add(signed.Stage != now.Stage || signed.Attempt != now.Attempt || signed.WorkOrder != now.WorkOrder, "مرحلة الفحص")
	add(signed.InspectedOn != now.InspectedOn, "تاريخ الفحص")
	add(signed.InspectorID != now.InspectorID || signed.Inspector != now.Inspector, "المدقق")
	add(signed.Checklist != now.Checklist, "قائمة الفحص")
	add(signed.Score != now.Score || signed.Passed != now.Passed || signed.CriticalFailed != now.CriticalFailed, "النتيجة")
	add(signed.Notes != now.Notes, "تعليقات عامة")
	was := map[string]SealedItem{}
	for _, it := range signed.Items {
		was[it.Code] = it
	}
	seen := map[string]bool{}
	for _, it := range now.Items {
		seen[it.Code] = true
		if old, ok := was[it.Code]; !ok || old != it {
			out = append(out, it.Code)
		}
	}
	for _, it := range signed.Items {
		if !seen[it.Code] {
			out = append(out, it.Code)
		}
	}
	add(!equalFindings(signed.Findings, now.Findings), "الملاحظات المسجلة")
	return out
}

func equalFindings(a, b []SealedFinding) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ApprovalChanges lists what differs between an approved work order and now.
func ApprovalChanges(signed, now ApprovalPayload) []string {
	signed.Normalize()
	now.Normalize()
	var out []string
	if signed.Status != now.Status {
		out = append(out, "حالة أمر العمل")
	}
	if signed.AfterInspectionID != now.AfterInspectionID || signed.AfterScore != now.AfterScore ||
		signed.AfterPassed != now.AfterPassed || signed.AfterSeal != now.AfterSeal {
		out = append(out, "فحص بعد التنفيذ")
	}
	if signed.OpenFindings != now.OpenFindings || !equalInts(signed.ClosedFindings, now.ClosedFindings) {
		out = append(out, "الملاحظات المسجلة")
	}
	if signed.WorkOrder != now.WorkOrder {
		out = append(out, "رقم أمر العمل")
	}
	return out
}

func equalInts(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SignInput is what a signer submitted for one signature.
type SignInput struct {
	Method     string
	HasImage   bool // a usable (non-blank) image was received
	Consent    bool
	SignerName string
	NeedName   bool // the signer isn't a signed-in user, so they type their name
	Lang       i18n.Lang
}

// ValidateSign returns errors keyed by "method", "image", "consent" or "name".
func ValidateSign(in SignInput) map[string]string {
	errs := map[string]string{}
	if !ValidSignMethod(in.Method) {
		errs["method"] = i18n.T(in.Lang, "اختر طريقة التوقيع")
	}
	if !in.HasImage {
		errs["image"] = i18n.T(in.Lang, "التوقيع فارغ أو غير صالح، وقّع مرة أخرى")
	}
	if in.NeedName {
		n := len([]rune(strings.TrimSpace(in.SignerName)))
		if n < 3 || n > 80 {
			errs["name"] = i18n.T(in.Lang, "اكتب الاسم الكامل للموقّع")
		}
	}
	if !in.Consent {
		errs["consent"] = i18n.T(in.Lang, "يلزم الإقرار قبل التوقيع")
	}
	return errs
}

// How the contractor's representative acknowledges an inspection: on site on
// the inspector's device, or recorded as absent with the reason. Contractors
// have no accounts of their own; they work in Maximo.
const (
	RepNow    = "now"
	RepAbsent = "absent"
)

// ValidateRepChoice checks the contractor-representative choice.
func ValidateRepChoice(choice, absentReason string, lang i18n.Lang) string {
	switch choice {
	case RepNow:
		return ""
	case RepAbsent:
		if n := len([]rune(strings.TrimSpace(absentReason))); n < 3 || n > 300 {
			return i18n.T(lang, "اكتب سبب عدم توقيع ممثل المقاول")
		}
		return ""
	}
	return i18n.T(lang, "اختر كيف سيوقّع ممثل المقاول")
}
