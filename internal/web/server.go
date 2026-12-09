// Package web is the HTTP layer: routing, middleware and handlers.
package web

import (
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HZamzami/kidana-quality/internal/auth"
	"github.com/HZamzami/kidana-quality/internal/config"
	"github.com/HZamzami/kidana-quality/internal/db/gen"
	"github.com/HZamzami/kidana-quality/internal/storage"
	"github.com/HZamzami/kidana-quality/internal/views"
	webassets "github.com/HZamzami/kidana-quality/web"
)

type Server struct {
	cfg     config.Config
	log     *slog.Logger
	pool    *pgxpool.Pool
	q       *gen.Queries
	sm      *scs.SessionManager
	store   storage.Store
	limiter *auth.LoginLimiter
	oidc    *ssoClient
}

func New(cfg config.Config, log *slog.Logger, pool *pgxpool.Pool, store storage.Store) *Server {
	sm := scs.New()
	sm.Store = pgxstore.New(pool)
	sm.Lifetime = cfg.SessionLifetime
	sm.IdleTimeout = 4 * time.Hour
	sm.Cookie.Name = "kidana_session"
	sm.Cookie.HttpOnly = true
	sm.Cookie.SameSite = http.SameSiteLaxMode
	sm.Cookie.Secure = cfg.SessionSecure

	if cfg.OIDCEnabled() {
		views.SSOLabel = cfg.OIDCLabel
	}
	return &Server{
		cfg:     cfg,
		log:     log,
		pool:    pool,
		q:       gen.New(pool),
		sm:      sm,
		store:   store,
		limiter: auth.NewLoginLimiter(time.Minute, 5),
		oidc:    &ssoClient{},
	}
}

// Handler returns the fully wrapped HTTP handler.
func (s *Server) Handler() http.Handler {
	staticFS, _ := fs.Sub(webassets.Static, "static")
	static := http.StripPrefix("/static/", http.FileServerFS(staticFS))

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", s.healthz)
	root.Handle("GET /static/", cacheStatic(static, s.cfg.IsDev()))
	root.HandleFunc("GET /sw.js", s.serviceWorker)
	root.HandleFunc("GET /manifest.webmanifest", s.manifest)

	// Everything below uses sessions.
	app := http.NewServeMux()
	app.HandleFunc("GET /login", s.loginPage)
	app.HandleFunc("POST /login", s.loginSubmit)
	app.HandleFunc("POST /lang", s.setLang)
	app.HandleFunc("GET /offline", s.offlinePage)
	app.HandleFunc("GET /login/2fa", s.twoFactorPage)
	app.HandleFunc("POST /login/2fa", s.twoFactorSubmit)
	app.HandleFunc("GET /forgot", s.forgotPage)
	app.HandleFunc("POST /forgot", s.forgotSubmit)
	app.HandleFunc("GET /reset/{token}", s.resetPage)
	app.HandleFunc("POST /reset/{token}", s.resetSubmit)
	app.HandleFunc("GET /auth/oidc", s.oidcStart)
	app.HandleFunc("GET /auth/oidc/callback", s.oidcCallback)

	authed := http.NewServeMux()
	s.routes(authed)
	app.Handle("/", s.requireUser(s.drillsOnlyGuard(authed)))

	root.Handle("/", s.sm.LoadAndSave(s.loadUser(app)))

	// CSRF: reject cross-origin unsafe requests using Sec-Fetch-Site / Origin.
	csrf := http.NewCrossOriginProtection()

	var h http.Handler = root
	h = csrf.Handler(h)
	h = securityHeaders(h)
	h = s.recoverPanics(h)
	h = s.logRequests(h)
	return h
}

func (s *Server) routes(mux *http.ServeMux) {
	edit := s.requireRole(gen.UserRoleAdmin, gen.UserRoleInspector)
	admin := s.requireRole(gen.UserRoleAdmin)

	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("GET /account/password", s.passwordPage)
	mux.HandleFunc("POST /account/password", s.passwordSubmit)
	mux.HandleFunc("GET /account/security", s.securityPage)
	mux.HandleFunc("POST /account/2fa/start", s.twoFAStart)
	mux.HandleFunc("POST /account/2fa/confirm", s.twoFAConfirm)
	mux.HandleFunc("POST /account/2fa/disable", s.twoFADisable)
	mux.HandleFunc("POST /account/2fa/recovery", s.twoFARecovery)
	mux.HandleFunc("GET /account/signature.png", s.accountSignatureImage)
	mux.HandleFunc("POST /account/signature", s.accountSignatureSave)
	mux.HandleFunc("POST /account/signature/delete", s.accountSignatureDelete)

	// dashboard
	mux.HandleFunc("GET /{$}", s.dashboard)

	// work orders
	mux.HandleFunc("GET /work-orders", s.workOrdersList)
	mux.HandleFunc("GET /work-orders/new", edit(s.workOrderNew))
	mux.HandleFunc("POST /work-orders", edit(s.workOrderCreate))
	mux.HandleFunc("GET /work-orders/print", s.workOrdersPrint)
	mux.HandleFunc("GET /work-orders/{id}", s.workOrderShow)
	mux.HandleFunc("GET /work-orders/{id}/print", s.workOrderPrint)
	mux.HandleFunc("GET /work-orders/{id}/edit", edit(s.workOrderEdit))
	mux.HandleFunc("POST /work-orders/{id}", edit(s.workOrderUpdate))
	mux.HandleFunc("POST /work-orders/{id}/inspections", edit(s.inspectionStart))
	mux.HandleFunc("POST /work-orders/{id}/delete", admin(s.workOrderDelete))
	mux.HandleFunc("POST /work-orders/{id}/assignments", edit(s.assignmentCreate))
	mux.HandleFunc("POST /work-orders/{id}/approve", admin(s.workOrderApprove))
	mux.HandleFunc("POST /work-orders/{id}/approve/revoke", admin(s.workOrderApprovalRevoke))

	// search and saved views
	mux.HandleFunc("GET /search", s.search)

	// contractor performance
	mux.HandleFunc("GET /contractors", s.contractorsPage)
	mux.HandleFunc("GET /contractors/{id}", s.contractorPage)
	mux.HandleFunc("GET /reports/contractor/{id}", s.contractorReport)

	// assets (built from work orders)
	mux.HandleFunc("GET /assets", s.assetsList)
	mux.HandleFunc("GET /assets/{id}", s.assetShow)
	mux.HandleFunc("POST /assets/{id}", edit(s.assetUpdate))

	// tasks, assignments and notifications
	mux.HandleFunc("GET /my/tasks", s.tasksPage)
	mux.HandleFunc("POST /assignments/{id}", edit(s.assignmentUpdate))
	mux.HandleFunc("POST /assignments/{id}/cancel", edit(s.assignmentCancel))
	mux.HandleFunc("GET /notifications", s.notificationsPage)
	mux.HandleFunc("GET /notifications/bell", s.notificationsBell)
	mux.HandleFunc("POST /notifications/{id}/open", s.notificationOpen)
	mux.HandleFunc("POST /notifications/read-all", s.notificationsReadAll)

	// inspections
	mux.HandleFunc("GET /inspections/{id}", s.inspectionShow)
	mux.HandleFunc("GET /inspections/{id}/review", s.inspectionReview)
	mux.HandleFunc("POST /inspections/{id}/items/{cid}", edit(s.inspectionItemSave))
	mux.HandleFunc("POST /inspections/{id}/header", edit(s.inspectionHeaderSave))
	mux.HandleFunc("POST /inspections/{id}/findings", edit(s.inspectionFindingCreate))
	mux.HandleFunc("POST /inspections/{id}/photos", edit(s.inspectionPhotoUpload))
	mux.HandleFunc("POST /inspections/{id}/location", edit(s.inspectionLocation))
	mux.HandleFunc("GET /attachments/{id}/annotate", edit(s.annotatePage))
	mux.HandleFunc("POST /attachments/{id}/annotate", edit(s.annotateSave))
	mux.HandleFunc("POST /inspections/{id}/submit", edit(s.inspectionSubmit))
	mux.HandleFunc("POST /inspections/{id}/delete", edit(s.inspectionDelete))
	mux.HandleFunc("POST /inspections/{id}/reopen", admin(s.inspectionReopen))

	// Signatures: images and verification by printed code.
	mux.HandleFunc("GET /signatures/{id}/image", s.signatureImage)
	mux.HandleFunc("GET /verify", s.verifyPage)
	mux.HandleFunc("GET /verify/{code}", s.verifyCode)

	// findings
	mux.HandleFunc("GET /findings", s.findingsList)
	mux.HandleFunc("GET /findings/export.xlsx", s.findingsExport)
	mux.HandleFunc("GET /findings/print", s.findingsPrint)
	mux.HandleFunc("POST /findings/{id}/photos", edit(s.findingPhotoUpload))
	mux.HandleFunc("GET /findings/{id}/edit", s.findingEdit)
	mux.HandleFunc("POST /findings/{id}", edit(s.findingUpdate))
	mux.HandleFunc("POST /findings/{id}/close", edit(s.findingClose))
	mux.HandleFunc("POST /findings/{id}/reopen", edit(s.findingReopen))
	mux.HandleFunc("POST /findings/{id}/delete", edit(s.findingDelete))

	// محضر إثبات حالة: formal signed records of a violation on a work order
	mux.HandleFunc("GET /records", s.recordsList)
	mux.HandleFunc("GET /records/new", edit(s.recordNew))
	mux.HandleFunc("POST /records/new", edit(s.recordCreate))
	mux.HandleFunc("GET /records/{id}", s.recordShow)
	mux.HandleFunc("GET /records/{id}/print", s.recordPrint)
	mux.HandleFunc("GET /records/{id}/edit", edit(s.recordEdit))
	mux.HandleFunc("POST /records/{id}", edit(s.recordUpdate))
	mux.HandleFunc("POST /records/{id}/photos", edit(s.recordPhotoUpload))
	mux.HandleFunc("POST /records/{id}/photos/{aid}/delete", edit(s.recordPhotoDelete))
	mux.HandleFunc("POST /records/{id}/sign", edit(s.recordSign))
	mux.HandleFunc("POST /records/{id}/delete", edit(s.recordDelete))

	// help: a plain-language guide, and the first-visit banner
	mux.HandleFunc("GET /help", s.helpPage)
	mux.HandleFunc("POST /help/dismiss", s.helpDismiss)

	// safety incidents (near miss / LTA): staff report; contractors read their own
	mux.HandleFunc("GET /incidents", s.incidentsList)
	mux.HandleFunc("GET /incidents/new", edit(s.incidentNew))
	mux.HandleFunc("POST /incidents/new", edit(s.incidentCreate))
	mux.HandleFunc("GET /work-orders/{id}/incidents/new", edit(s.incidentNew))
	mux.HandleFunc("POST /incidents/{id}/external", edit(s.incidentExternalAdd))
	mux.HandleFunc("POST /incidents/{id}/external/{rid}/delete", edit(s.incidentExternalDelete))
	mux.HandleFunc("GET /incidents/{id}", s.incidentShow)
	mux.HandleFunc("GET /incidents/{id}/edit", edit(s.incidentEdit))
	mux.HandleFunc("POST /incidents/{id}", edit(s.incidentUpdate))
	mux.HandleFunc("POST /incidents/{id}/close", edit(s.incidentClose))
	mux.HandleFunc("POST /incidents/{id}/reopen", edit(s.incidentReopen))
	mux.HandleFunc("POST /incidents/{id}/actions", edit(s.incidentAction))
	mux.HandleFunc("POST /incidents/{id}/photos", edit(s.incidentPhotoUpload))
	mux.HandleFunc("POST /incidents/{id}/delete", edit(s.incidentDelete))

	// الفرضيات (contractor response drills): staff and seasonal فرضيات
	// evaluators run them; the handlers check who may see or fill each one.
	run := s.requireRole(gen.UserRoleAdmin, gen.UserRoleInspector, gen.UserRoleDrillEvaluator)
	mux.HandleFunc("GET /drills", s.drillsDashboard)
	mux.HandleFunc("GET /drills/mine", s.drillsMine)
	mux.HandleFunc("GET /drills/list", s.drillsList)
	mux.HandleFunc("GET /drills/export.xlsx", s.drillsExport)
	mux.HandleFunc("GET /drills/new", run(s.drillNew))
	mux.HandleFunc("POST /drills/new", run(s.drillCreate))
	mux.HandleFunc("GET /drills/{id}", s.drillShow)
	mux.HandleFunc("GET /drills/{id}/print", s.drillPrint)
	mux.HandleFunc("POST /drills/{id}/times", run(s.drillTimes))
	mux.HandleFunc("POST /drills/{id}/results/{pos}", run(s.drillResult))
	mux.HandleFunc("POST /drills/{id}/details", run(s.drillDetails))
	mux.HandleFunc("POST /drills/{id}/photos", run(s.drillPhotoUpload))
	mux.HandleFunc("POST /drills/{id}/photos/{aid}/delete", run(s.drillPhotoDelete))
	mux.HandleFunc("POST /drills/{id}/no-show", run(s.drillNoShow))
	mux.HandleFunc("POST /drills/{id}/no-show/undo", run(s.drillNoShowUndo))
	mux.HandleFunc("POST /drills/{id}/submit", run(s.drillSubmit))
	mux.HandleFunc("POST /drills/{id}/repeat", run(s.drillRepeat))
	mux.HandleFunc("POST /drills/{id}/delete", run(s.drillDelete))
	mux.HandleFunc("POST /drills/{id}/reopen", run(s.drillReopen)) // admins; the evaluator within 24 h
	mux.HandleFunc("GET /drill-plans", s.drillPlans)
	mux.HandleFunc("GET /drill-plans/new", admin(s.drillPlanNew))
	mux.HandleFunc("POST /drill-plans/new", admin(s.drillPlanSave))
	mux.HandleFunc("GET /drill-plans/import", admin(s.drillPlanImportPage))
	mux.HandleFunc("POST /drill-plans/import", admin(s.drillPlanImport))
	mux.HandleFunc("GET /drill-plans/template.xlsx", admin(s.drillPlanTemplate))
	mux.HandleFunc("GET /drill-plans/{id}", admin(s.drillPlanEdit))
	mux.HandleFunc("POST /drill-plans/{id}", admin(s.drillPlanSave))
	mux.HandleFunc("POST /drill-plans/{id}/delete", admin(s.drillPlanDelete))
	mux.HandleFunc("GET /drill-utilities", admin(s.utilitiesPage))
	mux.HandleFunc("POST /drill-utilities/new", admin(s.utilityAdd))
	mux.HandleFunc("POST /drill-utilities/{id}", admin(s.utilityUpdate))
	mux.HandleFunc("POST /drill-utilities/{id}/delete", admin(s.utilityDelete))
	mux.HandleFunc("GET /drill-scenarios", admin(s.drillScenarios))
	mux.HandleFunc("GET /drill-scenarios/new", admin(s.drillScenarioNew))
	mux.HandleFunc("POST /drill-scenarios/new", admin(s.drillScenarioSave))
	mux.HandleFunc("GET /drill-scenarios/{id}", admin(s.drillScenarioEdit))
	mux.HandleFunc("POST /drill-scenarios/{id}", admin(s.drillScenarioSave))

	// attachments
	mux.HandleFunc("GET /attachments/{id}", s.attachmentGet)
	mux.HandleFunc("POST /attachments/{id}/delete", edit(s.attachmentDelete))

	// reports & data
	mux.HandleFunc("GET /reports/print", s.reportPrint)
	mux.HandleFunc("GET /reports/export.xlsx", s.exportExcel)
	mux.HandleFunc("GET /data", s.dataPage)
	mux.HandleFunc("GET /data/work-orders-template.xlsx", edit(s.workOrderTemplate))
	mux.HandleFunc("POST /data/import", edit(s.importExcel))

	// admin
	mux.HandleFunc("GET /admin", admin(s.adminHome))
	mux.HandleFunc("GET /admin/lookups/asset-groups/template.xlsx", admin(s.assetGroupsTemplate))
	mux.HandleFunc("POST /admin/lookups/asset-groups/import", admin(s.assetGroupsImport))
	mux.HandleFunc("GET /admin/lookups/{kind}", admin(s.lookupList))
	mux.HandleFunc("POST /admin/lookups/{kind}", admin(s.lookupCreate))
	mux.HandleFunc("POST /admin/lookups/{kind}/{id}", admin(s.lookupUpdate))
	mux.HandleFunc("GET /admin/users", admin(s.usersList))
	mux.HandleFunc("POST /admin/users", admin(s.userCreate))
	mux.HandleFunc("POST /admin/users/{id}", admin(s.userUpdate))
	mux.HandleFunc("POST /admin/users/{id}/password", admin(s.userResetPassword))
	mux.HandleFunc("POST /admin/users/{id}/reset-link", admin(s.adminResetLink))
	mux.HandleFunc("POST /admin/users/{id}/2fa-reset", admin(s.adminReset2FA))
	mux.HandleFunc("GET /admin/audit", admin(s.auditPage))
	mux.HandleFunc("GET /admin/sla", admin(s.slaPage))
	mux.HandleFunc("POST /admin/sla", admin(s.slaSave))
	mux.HandleFunc("GET /admin/checklists", admin(s.checklistsList))
	mux.HandleFunc("GET /admin/checklists/new", admin(s.checklistNew))
	mux.HandleFunc("GET /admin/checklists/{id}", admin(s.checklistShow))
	mux.HandleFunc("POST /admin/checklists/{id}/deactivate", admin(s.checklistDeactivate))
	mux.HandleFunc("GET /admin/checklists/{id}/new-version", admin(s.checklistNewVersion))
	mux.HandleFunc("POST /admin/checklists", admin(s.checklistCreate))

	mux.HandleFunc("/", s.notFound)
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if err := s.pool.Ping(r.Context()); err != nil {
		http.Error(w, "db unavailable", http.StatusServiceUnavailable)
		return
	}
	_, _ = w.Write([]byte("ok"))
}

func cacheStatic(next http.Handler, dev bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dev {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		}
		next.ServeHTTP(w, r)
	})
}
