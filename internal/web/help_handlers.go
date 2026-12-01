package web

import (
	"net/http"

	"github.com/HZamzami/kidana-quality/internal/appctx"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// helpPage shows the plain-language guide. Opening it counts as having seen
// the "new here?" banner.
func (s *Server) helpPage(w http.ResponseWriter, r *http.Request) {
	s.markOnboarded(r)
	s.render(w, r, http.StatusOK, views.HelpPage())
}

// helpDismiss hides the "new here?" banner for good.
func (s *Server) helpDismiss(w http.ResponseWriter, r *http.Request) {
	s.markOnboarded(r)
	http.Redirect(w, r, backTo(r), http.StatusSeeOther)
}

func (s *Server) markOnboarded(r *http.Request) {
	if u := appctx.User(r.Context()); u != nil && u.OnboardedAt == nil {
		if err := s.q.SetUserOnboarded(r.Context(), u.ID); err != nil {
			s.log.Warn("onboarded", "user", u.ID, "err", err)
		}
	}
}
