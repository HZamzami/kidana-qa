package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/dates"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/domain"
	"github.com/HZamzami/kidana-quality/internal/views"
)

func isHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

// render writes a templ component with the given status.
func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		s.log.Error("render", slog.String("path", r.URL.Path), slog.Any("err", err))
	}
}

// redirect works for both normal and htmx requests.
func redirect(w http.ResponseWriter, r *http.Request, url string) {
	if isHTMX(r) {
		w.Header().Set("HX-Redirect", url)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, url, http.StatusSeeOther)
}

func (s *Server) flash(ctx context.Context, msg, tone string) {
	s.sm.Put(ctx, sessionFlash, msg)
	s.sm.Put(ctx, sessionFlashT, tone)
}

// toast asks the client to show a toast after an htmx swap.
// HTTP header values are read as Latin-1 by browsers, so every non-ASCII
// character is escaped (\uXXXX) or Arabic text arrives garbled.
func toast(w http.ResponseWriter, msg, tone string) {
	b, _ := json.Marshal(map[string]any{"toast": map[string]string{"message": msg, "tone": tone}})
	w.Header().Set("HX-Trigger", asciiJSON(b))
}

func asciiJSON(b []byte) string {
	var sb strings.Builder
	for _, r := range string(b) {
		if r < 0x80 {
			sb.WriteRune(r)
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			fmt.Fprintf(&sb, "\\u%04x", u)
		}
	}
	return sb.String()
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("server error", slog.String("method", r.Method), slog.String("path", r.URL.Path), slog.Any("err", err))
	s.render(w, r, http.StatusInternalServerError, views.ErrorPage(http.StatusInternalServerError, appctx.T(r.Context(), "حدث خطأ غير متوقع. حاول مرة أخرى، وإن تكرر الخطأ أبلغ مدير النظام.")))
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusNotFound, views.ErrorPage(http.StatusNotFound, appctx.T(r.Context(), "الصفحة أو السجل المطلوب غير موجود.")))
}

func (s *Server) forbidden(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusForbidden, views.ErrorPage(http.StatusForbidden, appctx.T(r.Context(), "ليست لديك صلاحية لهذا الإجراء.")))
}

func (s *Server) badRequest(w http.ResponseWriter, r *http.Request, msg string) {
	s.render(w, r, http.StatusBadRequest, views.ErrorPage(http.StatusBadRequest, msg))
}

// dbError maps "no rows" to 404 and everything else to 500.
func (s *Server) dbError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, pgx.ErrNoRows) {
		s.notFound(w, r)
		return
	}
	s.serverError(w, r, err)
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

func currentUserID(ctx context.Context) *int64 {
	if u := appctx.User(ctx); u != nil {
		id := u.ID
		return &id
	}
	return nil
}

// audit records a change. Failures are logged but never block the request.
func (s *Server) audit(ctx context.Context, q *gen.Queries, entity string, id int64, action string, details map[string]any) {
	if details == nil {
		details = map[string]any{}
	}
	b, _ := json.Marshal(details)
	if err := q.InsertAudit(ctx, gen.InsertAuditParams{
		UserID: currentUserID(ctx), Entity: entity, EntityID: id, Action: action, Details: b,
	}); err != nil {
		s.log.Warn("audit", slog.Any("err", err))
	}
}

// ---------------------------------------------------------------- form parsing

// form collects values and validation errors for one submitted form.
type form struct {
	r      *http.Request
	Errors map[string]string
}

func newForm(r *http.Request) *form { return &form{r: r, Errors: map[string]string{}} }

func (f *form) Str(name string) string { return strings.TrimSpace(f.r.PostFormValue(name)) }

func (f *form) Required(name, label string) string {
	v := f.Str(name)
	if v == "" {
		f.Errors[name] = appctx.Tf(f.r.Context(), "حقل «%s» مطلوب", label)
	}
	return v
}

func (f *form) MaxLen(name string, n int) {
	if len([]rune(f.Str(name))) > n {
		f.Errors[name] = appctx.Tf(f.r.Context(), "النص أطول من المسموح (%d حرفاً)", n)
	}
}

// OptID parses an optional positive id ("" → nil).
func (f *form) OptID(name string) *int64 {
	v := f.Str(name)
	if v == "" {
		return nil
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		f.Errors[name] = appctx.T(f.r.Context(), "قيمة غير صالحة")
		return nil
	}
	return &id
}

func (f *form) ReqID(name, label string) int64 {
	id := f.OptID(name)
	if id == nil {
		if _, bad := f.Errors[name]; !bad {
			f.Errors[name] = appctx.Tf(f.r.Context(), "حقل «%s» مطلوب", label)
		}
		return 0
	}
	return *id
}

func (f *form) Int(name string, def int) int {
	v := domain.ASCIIDigits(f.Str(name))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		f.Errors[name] = appctx.T(f.r.Context(), "أدخل رقماً صحيحاً")
		return def
	}
	return n
}

// OptDate parses an optional yyyy-mm-dd date.
func (f *form) OptDate(name string) *time.Time {
	v := f.Str(name)
	if v == "" {
		return nil
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		f.Errors[name] = appctx.T(f.r.Context(), "تاريخ غير صالح")
		return nil
	}
	return &t
}

func (f *form) Bool(name string) bool {
	v := f.Str(name)
	return v == "on" || v == "true" || v == "1"
}

func (f *form) Valid() bool { return len(f.Errors) == 0 }

// Other reads the «أخرى» text box <name>_other for a single choice: empty
// unless choice is «أخرى», and required when it is.
func (f *form) Other(name, choice string) string {
	v, ok := domain.OtherText(choice, f.Str(name+"_other"))
	if !ok {
		f.otherError(name, v)
	}
	return v
}

// OtherIn is Other for a multiple choice.
func (f *form) OtherIn(name string, choices []string) string {
	v, ok := domain.OtherTextIn(choices, f.Str(name+"_other"))
	if !ok {
		f.otherError(name, v)
	}
	return v
}

func (f *form) otherError(name, v string) {
	if v == "" {
		f.Errors[name+"_other"] = appctx.T(f.r.Context(), "اكتب ما هو «أخرى»")
	} else {
		f.Errors[name+"_other"] = appctx.Tf(f.r.Context(), "النص أطول من المسموح (%d حرفاً)", domain.MaxOtherLen)
	}
}

// Phone reads an optional phone number.
func (f *form) Phone(name string) string {
	v, ok := domain.NormPhone(f.Str(name))
	if !ok {
		f.Errors[name] = appctx.T(f.r.Context(), "رقم جوال غير صالح (مثال 0551234567)")
	}
	return v
}

// People reads a views.PeopleRows list (<prefix>_name, <prefix>_phone).
func (f *form) People(prefix string) []domain.Person {
	ps, bad := domain.CleanPeople(f.r.PostForm[prefix+"_name"], f.r.PostForm[prefix+"_phone"])
	switch {
	case bad > domain.MaxPeople:
		f.Errors[prefix] = appctx.Tf(f.r.Context(), "الحد الأقصى %d", domain.MaxPeople)
	case bad > 0:
		f.Errors[prefix] = appctx.Tf(f.r.Context(), "السطر %d: اكتب الاسم، ورقم الجوال إن وُجد بصيغة صحيحة (مثال 0551234567)", bad)
	}
	return ps
}

// ---------------------------------------------------------------- query parsing

func queryID(r *http.Request, name string) *int64 {
	id, err := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	if err != nil || id <= 0 {
		return nil
	}
	return &id
}

func queryStr(r *http.Request, name string) *string {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return nil
	}
	return &v
}

func queryDate(r *http.Request, name string) *time.Time {
	t, err := time.Parse(time.DateOnly, r.URL.Query().Get(name))
	if err != nil {
		return nil
	}
	return &t
}

// isoDay is yyyy-mm-dd, or "" for no date (for the change history).
func isoDay(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

// userActive: the account is switched on and its end date, if any, hasn't
// passed (seasonal accounts switch themselves off).
func userActive(u gen.User) bool {
	return domain.AccountActive(u.Active, u.ActiveUntil, dates.Today())
}
