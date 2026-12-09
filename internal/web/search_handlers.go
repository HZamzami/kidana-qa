package web

import (
	"net/http"
	"strings"

	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/views"
)

// search looks across work orders, assets and findings. An exact work order
// number goes straight to that work order.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	d := views.SearchData{Q: q}
	if q == "" {
		s.render(w, r, http.StatusOK, views.SearchPage(d))
		return
	}
	if wo, err := s.q.FindWorkOrderByAnyRef(ctx, q); err == nil {
		http.Redirect(w, r, "/work-orders/"+idStr(wo.ID), http.StatusSeeOther)
		return
	}
	var err error
	if d.WorkOrders, err = s.q.ListWorkOrders(ctx, gen.ListWorkOrdersParams{Q: &q, Lim: 20}); err != nil {
		s.serverError(w, r, err)
		return
	}
	if d.Assets, err = s.q.ListAssets(ctx, gen.ListAssetsParams{Q: &q, Lim: 20}); err != nil {
		s.serverError(w, r, err)
		return
	}
	fs, err := s.q.ListFindings(ctx, gen.ListFindingsParams{Q: &q})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if len(fs) > 20 {
		fs = fs[:20]
	}
	d.Findings = fs
	s.render(w, r, http.StatusOK, views.SearchPage(d))
}
