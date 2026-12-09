package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/storage"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// maxSignatureBytes bounds a signature image (a small PNG).
const maxSignatureBytes = 300 << 10

// Signature images: at most this size in pixels, and enough ink to be a
// signature rather than a stray tap.
const (
	maxSigW, maxSigH = 2400, 1200
	minSigInk        = 150  // dark, opaque pixels
	maxSigInkShare   = 0.70 // more than this is a photo or a filled box, not a signature
)

// decodeSignatureImage accepts a PNG data URL (from the signing pad) and
// checks it is a real, non-blank signature image.
func decodeSignatureImage(v string) ([]byte, bool) {
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(v, prefix) || len(v) > maxSignatureBytes*4/3+len(prefix)+4 {
		return nil, false
	}
	b, err := base64.StdEncoding.DecodeString(v[len(prefix):])
	if err != nil {
		return nil, false
	}
	return b, signaturePNGOK(b)
}

// signaturePNGOK checks PNG bytes: size, dimensions and ink.
func signaturePNGOK(b []byte) bool {
	if len(b) < 100 || len(b) > maxSignatureBytes || !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 40 || cfg.Height < 20 || cfg.Width > maxSigW || cfg.Height > maxSigH {
		return false
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return false
	}
	ink := inkPixels(img)
	total := cfg.Width * cfg.Height
	return ink >= minSigInk && float64(ink) <= maxSigInkShare*float64(total)
}

// inkPixels counts pixels that are mostly opaque and darker than paper.
func inkPixels(img image.Image) int {
	n := 0
	bnd := img.Bounds()
	for y := bnd.Min.Y; y < bnd.Max.Y; y++ {
		for x := bnd.Min.X; x < bnd.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA() // premultiplied, 0..65535
			if a < 0x4000 {
				continue
			}
			// Un-premultiply, then perceived brightness.
			lum := (299*uint64(r) + 587*uint64(g) + 114*uint64(b)) / 1000 * 0xffff / uint64(a)
			if lum < 0xC000 {
				n++
			}
		}
	}
	return n
}

// signPart is one signature read from a form, ready to be sealed.
type signPart struct {
	Purpose string
	Method  string
	PNG     []byte
	Name    string
	UserID  *int64 // the signed-in signer; nil for a representative signing on the inspector's device
	// Reservations are تحفظات the contractor's representative writes when
	// signing (optional, sealed with the signature).
	Reservations string
}

// MaxReservations caps the reservations text.
const MaxReservations = 1000

// readSignature reads the fields "<p>_method", "<p>_data", "<p>_consent"
// and (for someone without an account here) "<p>_name". signer is the
// signed-in user who signs, or nil when a representative signs on this
// device. Errors are keyed "<p>_<field>".
func (s *Server) readSignature(ctx context.Context, r *http.Request, p, purpose string, signer *gen.User) (signPart, map[string]string) {
	sp := signPart{Purpose: purpose, Method: strings.TrimSpace(r.PostFormValue(p + "_method"))}
	if signer != nil {
		sp.Name, sp.UserID = signer.Name, &signer.ID
	} else {
		sp.Name = strings.Join(strings.Fields(r.PostFormValue(p+"_name")), " ")
		sp.Reservations = strings.TrimSpace(r.PostFormValue(p + "_reservations"))
	}
	if sp.Method == domain.MethodSaved {
		if signer != nil && signer.SignatureKey != nil {
			if b, err := s.readStored(ctx, *signer.SignatureKey); err == nil && signaturePNGOK(b) {
				sp.PNG = b
			}
		}
	} else if b, ok := decodeSignatureImage(r.PostFormValue(p + "_data")); ok {
		sp.PNG = b
	}
	c := r.PostFormValue(p + "_consent")
	raw := domain.ValidateSign(domain.SignInput{
		Method: sp.Method, HasImage: sp.PNG != nil, Consent: c == "on" || c == "1" || c == "true",
		SignerName: sp.Name, NeedName: signer == nil, Lang: appctx.Lang(ctx),
	})
	errs := map[string]string{}
	for k, v := range raw {
		errs[p+"_"+k] = v
	}
	if len([]rune(sp.Reservations)) > MaxReservations {
		errs[p+"_reservations"] = appctx.Tf(ctx, "النص أطول من المسموح (%d حرفاً)", MaxReservations)
	}
	return sp, errs
}

// readStored reads a small file from the store.
func (s *Server) readStored(ctx context.Context, key string) ([]byte, error) {
	f, err := s.store.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, maxSignatureBytes+1))
}

// sealTarget is what a signature is about: an inspection or a work order's
// quality approval.
type sealTarget struct {
	WorkOrderID  int64
	InspectionID *int64
	Inspection   *domain.InspectionPayload
	Approval     *domain.ApprovalPayload
	RecordID     *int64
	Record       *domain.RecordPayload
	Countersigns string
}

// createSignature stores the image and the sealed evidence record. Keys of
// stored files are appended to *saved so the caller can remove them if the
// surrounding transaction fails.
func (s *Server) createSignature(ctx context.Context, q *gen.Queries, r *http.Request, sp signPart, t sealTarget, saved *[]string) (gen.Signature, error) {
	lat, lng, acc, _ := geoFields(r)
	ua := r.UserAgent()
	if len([]rune(ua)) > 300 {
		ua = string([]rune(ua)[:300])
	}
	ev := evidence{
		At: time.Now(), IP: s.clientIP(r), UserAgent: ua, Lat: lat, Lng: lng, Accuracy: acc,
		Consent: domain.ConsentText(appctx.Lang(ctx), sp.Purpose),
	}
	sig, err := sealSignature(ctx, q, s.store, s.cfg.SigningKey, sp, t, ev, saved)
	if err != nil {
		return sig, err
	}
	s.audit(ctx, q, "signature", sig.ID, "signed", map[string]any{
		"purpose": domain.Label(domain.SignPurposeLabels, sp.Purpose), "method": domain.Label(domain.SignMethodLabels, sp.Method),
		"signer": sp.Name, "code": *sig.VerifyCode,
	})
	return sig, nil
}

// evidence is the circumstance of a signing: when, from where, with what.
type evidence struct {
	At            time.Time
	IP, UserAgent string
	Lat, Lng      *float64
	Accuracy      *float32
	Consent       string // the statement shown, in the signer's language
}

// sealSignature stores the image and the sealed evidence record.
func sealSignature(ctx context.Context, q *gen.Queries, store storage.Store, key []byte, sp signPart, t sealTarget, ev evidence, saved *[]string) (gen.Signature, error) {
	sum := sha256.Sum256(sp.PNG)
	var uid int64
	if sp.UserID != nil {
		uid = *sp.UserID
	}
	env := domain.Envelope{
		Version: 1, Purpose: sp.Purpose, WorkOrderID: t.WorkOrderID, Signer: sp.Name, SignerUserID: uid,
		Method: sp.Method, SignedAt: ev.At.UTC().Truncate(domain.SignedAtPrecision),
		ImageSHA256: hex.EncodeToString(sum[:]), ConsentVersion: domain.ConsentVersion, ConsentText: ev.Consent,
		IP: ev.IP, UserAgent: ev.UserAgent, Lat: ev.Lat, Lng: ev.Lng, Accuracy: ev.Accuracy,
		Countersigns: t.Countersigns, Inspection: t.Inspection, Approval: t.Approval, Reservations: sp.Reservations,
		Record: t.Record,
	}
	body, hash := env.Canonical()
	seal := domain.Seal(key, hash)
	code := domain.VerifyCode(seal)

	imgKey, _, ctype, err := store.Save(ctx, bytes.NewReader(sp.PNG))
	if err != nil {
		return gen.Signature{}, err
	}
	*saved = append(*saved, imgKey)
	if ctype != "image/png" {
		return gen.Signature{}, errors.New("signature image is not a PNG")
	}
	return q.CreateSignature(ctx, gen.CreateSignatureParams{
		WorkOrderID: t.WorkOrderID, InspectionID: t.InspectionID, Purpose: sp.Purpose, SignerUserID: sp.UserID,
		SignerName: sp.Name, Method: sp.Method, ImageKey: imgKey, ImageSha256: env.ImageSHA256,
		ConsentVersion: env.ConsentVersion, ConsentText: env.ConsentText, SignedAt: env.SignedAt,
		Ip: env.IP, UserAgent: env.UserAgent, Lat: ev.Lat, Lng: ev.Lng, Accuracy: ev.Accuracy,
		Payload: body, ContentHash: hash, Seal: seal, VerifyCode: &code, Reservations: sp.Reservations,
		ViolationRecordID: t.RecordID,
	})
}

// SeedSignature makes a sealed signature for demo data (cmd/seed), exactly
// as the app would: on an inspection when inspectionID is set, otherwise
// as the work order's quality approval.
func SeedSignature(ctx context.Context, q *gen.Queries, store storage.Store, key []byte, woID int64, inspectionID *int64,
	purpose, method, name string, userID *int64, img []byte, at time.Time, lat, lng *float64,
) (gen.Signature, error) {
	t := sealTarget{WorkOrderID: woID, InspectionID: inspectionID}
	if inspectionID != nil {
		p, err := inspectionPayload(ctx, q, *inspectionID)
		if err != nil {
			return gen.Signature{}, err
		}
		t.Inspection = &p
		if purpose == domain.SignContractorRep {
			if isig, err := q.GetActiveInspectionSignature(ctx, gen.GetActiveInspectionSignatureParams{InspectionID: inspectionID, Purpose: domain.SignInspector}); err == nil {
				t.Countersigns = isig.ContentHash
			}
		}
	} else {
		p, err := approvalPayload(ctx, q, woID)
		if err != nil {
			return gen.Signature{}, err
		}
		t.Approval = &p
	}
	var files []string
	acc := float32(8)
	ev := evidence{At: at, IP: "10.20.0.15", UserAgent: "Mozilla/5.0 (seed)", Lat: lat, Lng: lng, Consent: domain.ConsentText("ar", purpose)}
	if lat != nil {
		ev.Accuracy = &acc
	}
	return sealSignature(ctx, q, store, key, signPart{Purpose: purpose, Method: method, PNG: img, Name: name, UserID: userID}, t, ev, &files)
}

// dropFiles removes stored files after a failed transaction.
func (s *Server) dropFiles(ctx context.Context, keys []string) {
	for _, k := range keys {
		_ = s.store.Delete(ctx, k)
	}
}

// inspectionPayload is the signed snapshot of an inspection as it is now.
func inspectionPayload(ctx context.Context, q *gen.Queries, id int64) (domain.InspectionPayload, error) {
	in, err := q.GetInspection(ctx, id)
	if err != nil {
		return domain.InspectionPayload{}, err
	}
	items, err := q.ListInspectionItems(ctx, id)
	if err != nil {
		return domain.InspectionPayload{}, err
	}
	findings, err := q.ListFindingsByInspection(ctx, &id)
	if err != nil {
		return domain.InspectionPayload{}, err
	}
	p := domain.InspectionPayload{
		ID: in.ID, WorkOrder: in.WoRef, Stage: string(in.Stage), Attempt: in.Attempt,
		InspectedOn: in.InspectedOn.Format(time.DateOnly), Inspector: in.InspectorName, InspectorID: in.InspectorID,
		Checklist: in.TemplateName, CriticalFailed: in.CriticalFailed, Notes: in.Notes,
	}
	if in.Score != nil {
		p.Score = *in.Score
	}
	if in.Passed != nil {
		p.Passed = *in.Passed
	}
	for _, it := range items {
		si := domain.SealedItem{Code: it.Code, Note: it.Note}
		if it.Rating != nil {
			si.Rating = string(*it.Rating)
		}
		p.Items = append(p.Items, si)
	}
	for _, f := range findings {
		p.Findings = append(p.Findings, domain.SealedFinding{ID: f.ID, Criterion: f.CriterionCode})
	}
	p.Normalize()
	return p, nil
}

// errNotApprovable means a work order can't take a quality approval now.
var errNotApprovable = errors.New("work order is not accepted")

// approvalPayload is the signed snapshot of an accepted work order.
func approvalPayload(ctx context.Context, q *gen.Queries, woID int64) (domain.ApprovalPayload, error) {
	wo, err := q.GetWorkOrder(ctx, woID)
	if err != nil {
		return domain.ApprovalPayload{}, err
	}
	facts, err := q.AcceptanceFacts(ctx, woID)
	if err != nil {
		return domain.ApprovalPayload{}, err
	}
	p := domain.ApprovalPayload{WorkOrderID: wo.ID, WorkOrder: wo.Ref, Status: string(wo.Status), OpenFindings: facts.OpenFindings}
	ins, err := q.ListInspectionsByWorkOrder(ctx, woID)
	if err != nil {
		return p, err
	}
	var after *gen.ListInspectionsByWorkOrderRow
	for i := range ins {
		in := &ins[i]
		if in.Stage == gen.InspectionStageAfter && in.Status == gen.InspectionStatusSubmitted && (after == nil || in.Attempt > after.Attempt) {
			after = in
		}
	}
	if after != nil {
		p.AfterInspectionID = after.ID
		if after.Score != nil {
			p.AfterScore = *after.Score
		}
		if after.Passed != nil {
			p.AfterPassed = *after.Passed
		}
		sig, err := q.GetActiveInspectionSignature(ctx, gen.GetActiveInspectionSignatureParams{InspectionID: &after.ID, Purpose: domain.SignInspector})
		switch {
		case err == nil:
			p.AfterSeal = sig.ContentHash
		case !errors.Is(err, pgx.ErrNoRows):
			return p, err
		}
	}
	fs, err := q.ListFindingsByWorkOrder(ctx, woID)
	if err != nil {
		return p, err
	}
	for _, f := range fs {
		if f.Status == gen.FindingStatusClosed {
			p.ClosedFindings = append(p.ClosedFindings, f.ID)
		}
	}
	p.Normalize()
	return p, nil
}

// canApprove reports whether a work order can take a quality approval:
// accepted, with a sealed after-work inspector signature.
func canApprove(p domain.ApprovalPayload) bool {
	return p.Status == string(gen.WoStatusAccepted) && p.AfterInspectionID != 0 && p.AfterPassed && p.OpenFindings == 0
}

// revokeInspectionSignatures withdraws an inspection's signatures
// (e.g. when it is reopened for correction).
func (s *Server) revokeInspectionSignatures(ctx context.Context, q *gen.Queries, inspID int64, reason string) error {
	ids, err := q.RevokeInspectionSignatures(ctx, gen.RevokeInspectionSignaturesParams{
		RevokedBy: currentUserID(ctx), Reason: reason, InspectionID: &inspID,
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.audit(ctx, q, "signature", id, "revoked", map[string]any{"reason": reason})
	}
	return nil
}

// revokeApproval withdraws a work order's quality approval.
func (s *Server) revokeApproval(ctx context.Context, q *gen.Queries, woID int64, reason string) error {
	ids, err := q.RevokeQualityApproval(ctx, gen.RevokeQualityApprovalParams{
		RevokedBy: currentUserID(ctx), Reason: reason, WorkOrderID: woID,
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		s.audit(ctx, q, "signature", id, "revoked", map[string]any{"reason": reason})
	}
	return nil
}

// checkSignature verifies one signature: its seal and stored evidence, its
// image, and whether the signed record still matches.
func (s *Server) checkSignature(ctx context.Context, sig gen.Signature) views.SigCheck {
	out := views.SigCheck{Sig: sig}
	if sig.Method == domain.MethodLegacy {
		out.State = domain.SigLegacy
		return out
	}
	c := domain.SigCheck{Revoked: sig.RevokedAt != nil}
	var env domain.Envelope
	if err := json.Unmarshal(sig.Payload, &env); err == nil {
		_, hash := env.Canonical()
		c.HashOK = hash == sig.ContentHash && env.Purpose == sig.Purpose && env.Signer == sig.SignerName &&
			env.WorkOrderID == sig.WorkOrderID && env.SignedAt.Equal(sig.SignedAt) && env.ImageSHA256 == sig.ImageSha256
		out.Env = env
	}
	c.SealOK = domain.SealOK(s.cfg.SigningKeys(), sig.ContentHash, sig.Seal)
	if b, err := s.readStored(ctx, sig.ImageKey); err == nil {
		sum := sha256.Sum256(b)
		c.ImageOK = hex.EncodeToString(sum[:]) == env.ImageSHA256
	}
	switch {
	case env.Inspection != nil:
		if sig.InspectionID == nil {
			out.Changes = []string{"الفحص محذوف"}
			break
		}
		now, err := inspectionPayload(ctx, s.q, *sig.InspectionID)
		if err != nil {
			out.Changes = []string{"الفحص محذوف"}
			break
		}
		out.Changes = domain.InspectionChanges(*env.Inspection, now)
	case env.Approval != nil:
		now, err := approvalPayload(ctx, s.q, sig.WorkOrderID)
		if err != nil {
			out.Changes = []string{"رقم أمر العمل"}
			break
		}
		out.Changes = domain.ApprovalChanges(*env.Approval, now)
	case env.Record != nil:
		if sig.ViolationRecordID == nil {
			out.Changes = []string{"المحضر محذوف"}
			break
		}
		now, err := recordPayload(ctx, s.q, *sig.ViolationRecordID)
		if err != nil {
			out.Changes = []string{"المحضر محذوف"}
			break
		}
		out.Changes = domain.RecordChanges(*env.Record, now)
	default:
		c.HashOK = false
	}
	c.Unchanged = len(out.Changes) == 0
	out.State = domain.SignatureState(c)
	return out
}

// signatureImage serves a signature image to whoever may see its work order.
func (s *Server) signatureImage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		s.notFound(w, r)
		return
	}
	sig, err := s.q.GetSignature(ctx, id)
	if err != nil {
		s.dbError(w, r, err)
		return
	}
	f, err := s.store.Open(ctx, sig.ImageKey)
	if err != nil {
		s.notFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, "", sig.SignedAt, f)
}

// SeedRecordSignature signs a محضر إثبات حالة for demo data (cmd/seed), as
// the app would. countersigns is the inspector's content hash for the rep.
func SeedRecordSignature(ctx context.Context, q *gen.Queries, store storage.Store, key []byte, woID, recordID int64,
	purpose, method, name, reservations, countersigns string, userID *int64, img []byte, at time.Time,
) (gen.Signature, error) {
	p, err := recordPayload(ctx, q, recordID)
	if err != nil {
		return gen.Signature{}, err
	}
	t := sealTarget{WorkOrderID: woID, RecordID: &recordID, Record: &p, Countersigns: countersigns}
	var files []string
	ev := evidence{At: at, IP: "10.20.0.15", UserAgent: "Mozilla/5.0 (seed)", Consent: domain.ConsentText("ar", purpose)}
	sp := signPart{Purpose: purpose, Method: method, PNG: img, Name: name, UserID: userID, Reservations: reservations}
	return sealSignature(ctx, q, store, key, sp, t, ev, &files)
}
