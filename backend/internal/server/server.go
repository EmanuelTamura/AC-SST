// Package server compone el monolito modular: crea los módulos, registra las rutas de
// la API REST y sirve las aplicaciones frontend compiladas (portal, web y PWA).
package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"acsst/api"
	"acsst/internal/modules/accidents"
	"acsst/internal/modules/actions"
	"acsst/internal/modules/ai"
	"acsst/internal/modules/audit"
	"acsst/internal/modules/auth"
	"acsst/internal/modules/catalogs"
	"acsst/internal/modules/causal"
	"acsst/internal/modules/evidence"
	"acsst/internal/modules/idempiere"
	"acsst/internal/modules/investigations"
	"acsst/internal/modules/organizations"
	"acsst/internal/modules/reports"
	"acsst/internal/modules/stats"
	"acsst/internal/modules/users"
	"acsst/internal/platform/config"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
	"acsst/internal/platform/storage"
)

const Version = "1.0.0"

type Deps struct {
	Cfg   config.Config
	DB    *database.DB
	Store storage.Store
	AI    ai.Provider
	ERP   idempiere.Adapter
}

func New(d Deps) http.Handler {
	authSvc := &auth.Service{DB: d.DB, SessionTTL: d.Cfg.SessionTTL, CookieSecure: d.Cfg.CookieSecure, AppBaseURL: d.Cfg.AppBaseURL, Production: d.Cfg.IsProduction()}
	guard := auth.Guard{DB: d.DB}

	usersH := users.Handler{DB: d.DB, Auth: authSvc}
	orgH := organizations.Handler{DB: d.DB}
	accH := accidents.Handler{DB: d.DB, Guard: guard}
	invH := investigations.Handler{DB: d.DB, Guard: guard}
	evH := evidence.Handler{DB: d.DB, Guard: guard, Store: d.Store, MaxBytes: d.Cfg.MaxUploadMB << 20}
	caH := causal.Handler{DB: d.DB, Guard: guard}
	aiH := ai.Handler{DB: d.DB, Guard: guard, Provider: d.AI}
	actH := actions.Handler{DB: d.DB, Guard: guard}
	repH := reports.Handler{DB: d.DB, Guard: guard, Store: d.Store}
	stH := stats.Handler{DB: d.DB}
	auH := audit.Handler{DB: d.DB}
	erpH := idempiere.Handler{DB: d.DB, Adapter: d.ERP, Cfg: d.Cfg.IDempiere}

	// Rutas protegidas: se montan en un mux interno envuelto por Authenticate.
	p := http.NewServeMux()
	R := func(pattern, perm string, h httpx.HandlerFunc) { p.Handle(pattern, auth.Require(perm, h)) }

	// Autenticación (sesión iniciada)
	p.Handle("GET /api/auth/me", httpx.HandlerFunc(authSvc.HandleMe))
	p.Handle("POST /api/auth/logout", httpx.HandlerFunc(authSvc.HandleLogout))
	p.Handle("POST /api/auth/change-password", httpx.HandlerFunc(authSvc.HandleChangePassword))
	R("GET /api/catalogs", "", catalogs.Handle)

	// Usuarios y roles
	R("GET /api/users", auth.PermUsersManage, usersH.List)
	R("POST /api/users", auth.PermUsersManage, usersH.Create)
	R("PUT /api/users/{id}", auth.PermUsersManage, usersH.Update)
	R("POST /api/users/{id}/reset-link", auth.PermUsersManage, usersH.ResetLink)
	R("GET /api/roles", auth.PermUsersManage, usersH.Roles)
	R("GET /api/users/directory", auth.PermAccidentsRead, usersH.Directory)

	// Empresas, áreas, trabajadores
	R("GET /api/companies", auth.PermOrgsRead, orgH.ListCompanies)
	R("POST /api/companies", auth.PermOrgsManage, orgH.CreateCompany)
	R("PUT /api/companies/{id}", auth.PermOrgsManage, orgH.UpdateCompany)
	R("DELETE /api/companies/{id}", auth.PermOrgsManage, orgH.DeleteCompany)
	R("GET /api/companies/{id}/areas", auth.PermOrgsRead, orgH.ListAreas)
	R("POST /api/companies/{id}/areas", auth.PermOrgsManage, orgH.CreateArea)
	R("PUT /api/areas/{id}", auth.PermOrgsManage, orgH.UpdateArea)
	R("DELETE /api/areas/{id}", auth.PermOrgsManage, orgH.DeleteArea)
	R("GET /api/companies/{id}/workers", auth.PermOrgsRead, orgH.ListWorkers)
	R("POST /api/companies/{id}/workers", auth.PermWorkersManage, orgH.CreateWorker)
	R("PUT /api/workers/{id}", auth.PermWorkersManage, orgH.UpdateWorker)
	R("DELETE /api/workers/{id}", auth.PermWorkersManage, orgH.DeleteWorker)

	// Accidentes
	R("GET /api/accidents", auth.PermAccidentsRead, accH.List)
	R("POST /api/accidents", auth.PermAccidentsWrite, accH.Create)
	R("GET /api/accidents/{id}", auth.PermAccidentsRead, accH.Detail)
	R("PUT /api/accidents/{id}", auth.PermAccidentsWrite, accH.Update)
	R("DELETE /api/accidents/{id}", auth.PermAccidentsWrite, accH.Delete)

	// Investigaciones, acceso, hipótesis y causas
	R("GET /api/investigations", auth.PermAccidentsRead, invH.List)
	R("GET /api/investigations/{id}", auth.PermAccidentsRead, invH.Detail)
	R("PUT /api/investigations/{id}", auth.PermInvestigationWrite, invH.Update)
	R("POST /api/investigations/{id}/status", auth.PermInvestigationWrite, invH.ChangeStatus)
	R("GET /api/investigations/{id}/access", auth.PermInvestigationGrant, invH.ListAccess)
	R("POST /api/investigations/{id}/access", auth.PermInvestigationGrant, invH.GrantAccess)
	R("DELETE /api/investigations/{id}/access/{userId}", auth.PermInvestigationGrant, invH.RevokeAccess)
	R("GET /api/investigations/{id}/hypotheses", auth.PermAccidentsRead, invH.ListHypotheses)
	R("POST /api/investigations/{id}/hypotheses", auth.PermAnalysisWrite, invH.CreateHypothesis)
	R("PUT /api/hypotheses/{id}", auth.PermAnalysisWrite, invH.UpdateHypothesis)
	R("DELETE /api/hypotheses/{id}", auth.PermAnalysisWrite, invH.DeleteHypothesis)
	R("GET /api/investigations/{id}/causes", auth.PermAccidentsRead, invH.ListCauses)
	R("POST /api/investigations/{id}/causes", auth.PermAnalysisWrite, invH.CreateCause)
	R("PUT /api/causes/{id}", auth.PermAnalysisWrite, invH.UpdateCause)
	R("DELETE /api/causes/{id}", auth.PermAnalysisWrite, invH.DeleteCause)

	// Evidencias
	R("GET /api/investigations/{id}/evidence", auth.PermEvidenceRead, evH.List)
	R("POST /api/investigations/{id}/evidence", auth.PermEvidenceWrite, evH.Upload)
	R("PUT /api/evidence/{id}", auth.PermEvidenceWrite, evH.Update)
	R("DELETE /api/evidence/{id}", auth.PermEvidenceWrite, evH.Delete)
	R("GET /api/evidence/{id}/file", auth.PermEvidenceRead, evH.Download)

	// Análisis causal
	R("GET /api/investigations/{id}/analyses", auth.PermAccidentsRead, caH.List)
	R("POST /api/investigations/{id}/analyses", auth.PermAnalysisWrite, caH.Create)
	R("GET /api/analyses/{id}", auth.PermAccidentsRead, caH.Detail)
	R("PUT /api/analyses/{id}", auth.PermAnalysisWrite, caH.Update)
	R("DELETE /api/analyses/{id}", auth.PermAnalysisWrite, caH.Delete)
	R("POST /api/analyses/{id}/nodes", auth.PermAnalysisWrite, caH.CreateNode)
	R("PUT /api/nodes/{id}", auth.PermAnalysisWrite, caH.UpdateNode)
	R("DELETE /api/nodes/{id}", auth.PermAnalysisWrite, caH.DeleteNode)
	R("POST /api/analyses/{id}/links", auth.PermAnalysisWrite, caH.CreateLink)
	R("DELETE /api/links/{id}", auth.PermAnalysisWrite, caH.DeleteLink)
	R("POST /api/analyses/{id}/whys", auth.PermAnalysisWrite, caH.CreateWhy)
	R("PUT /api/whys/{id}", auth.PermAnalysisWrite, caH.UpdateWhy)
	R("DELETE /api/whys/{id}", auth.PermAnalysisWrite, caH.DeleteWhy)

	// Asistente de IA
	R("GET /api/ai/status", auth.PermAccidentsRead, aiH.Status)
	R("GET /api/investigations/{id}/ai", auth.PermAccidentsRead, aiH.List)
	R("POST /api/investigations/{id}/ai/run", auth.PermAIUse, aiH.RunTask)
	R("PATCH /api/ai/suggestions/{id}", auth.PermAIUse, aiH.Review)
	R("POST /api/ai/suggestions/{id}/promote", auth.PermAIUse, aiH.Promote)

	// Acciones correctivas y preventivas
	R("GET /api/actions", auth.PermAccidentsRead, actH.ListAll)
	R("GET /api/investigations/{id}/actions", auth.PermAccidentsRead, actH.ListByInvestigation)
	R("POST /api/investigations/{id}/actions", auth.PermActionsWrite, actH.Create)
	R("PUT /api/actions/{id}", auth.PermActionsWrite, actH.Update)
	R("DELETE /api/actions/{id}", auth.PermActionsWrite, actH.Delete)
	R("GET /api/actions/{id}/followups", auth.PermAccidentsRead, actH.ListFollowups)
	R("POST /api/actions/{id}/followups", auth.PermActionsFollowup, actH.AddFollowup)
	R("POST /api/actions/{id}/verify", auth.PermActionsVerify, actH.Verify)

	// Informes
	R("GET /api/investigations/{id}/reports", auth.PermReportsRead, repH.List)
	R("POST /api/investigations/{id}/reports", auth.PermReportsGenerate, repH.Generate)
	R("GET /api/reports/{id}/file", auth.PermReportsRead, repH.Download)

	// Indicadores y auditoría
	R("GET /api/stats/dashboard", auth.PermStatsRead, stH.Dashboard)
	R("GET /api/audit", auth.PermAuditRead, auH.List)

	// Integración iDempiere
	R("GET /api/integrations/idempiere/status", auth.PermIntegrationManage, erpH.Status)
	R("POST /api/integrations/idempiere/test", auth.PermIntegrationManage, erpH.Test)
	R("POST /api/integrations/idempiere/import/organizations", auth.PermIntegrationManage, erpH.ImportOrganizations)
	R("POST /api/integrations/idempiere/import/employees", auth.PermIntegrationManage, erpH.ImportEmployees)
	R("POST /api/integrations/idempiere/export/actions/{id}", auth.PermIntegrationManage, erpH.ExportAction)
	R("GET /api/integrations/idempiere/logs", auth.PermIntegrationManage, erpH.Logs)

	p.Handle("/api/", httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		return httpx.NotFound("Ruta de API inexistente: " + r.Method + " " + r.URL.Path)
	}))

	// Rutas públicas
	mux := http.NewServeMux()
	mux.Handle("POST /api/auth/login", loginLimiter(httpx.HandlerFunc(authSvc.HandleLogin)))
	mux.Handle("POST /api/auth/forgot-password", loginLimiter(httpx.HandlerFunc(authSvc.HandleForgot)))
	mux.Handle("POST /api/auth/reset-password", loginLimiter(httpx.HandlerFunc(authSvc.HandleReset)))
	mux.Handle("GET /api/health", httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		dbOK := d.DB.Pool.Ping(ctx) == nil
		status := http.StatusOK
		if !dbOK {
			status = http.StatusServiceUnavailable
		}
		erp := d.Cfg.IDempiere.Mode
		return httpx.JSON(w, status, map[string]any{"status": map[bool]string{true: "ok", false: "degradado"}[dbOK], "version": Version,
			"database": map[string]any{"engine": "postgresql", "connected": dbOK}, "ai_mode": d.AI.Mode(), "idempiere_mode": erp, "time": time.Now()})
	}))
	mux.HandleFunc("GET /api/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
		_, _ = w.Write(api.OpenAPI)
	})
	mux.HandleFunc("GET /api/docs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(swaggerHTML))
	})
	mux.Handle("/api/", authSvc.Authenticate(p))

	// Frontends compilados
	mux.Handle("/app/", spa("/app/", filepath.Join(d.Cfg.PublicDir, "pwa")))
	mux.Handle("/admin/", spa("/admin/", filepath.Join(d.Cfg.PublicDir, "admin")))
	mux.HandleFunc("GET /app", redirect("/app/"))
	mux.HandleFunc("GET /admin", redirect("/admin/"))
	mux.Handle("/", spa("/", filepath.Join(d.Cfg.PublicDir, "portal")))

	var h http.Handler = mux
	h = httpx.CORS(d.Cfg.CORSOrigins)(h)
	h = httpx.SecurityHeaders(h)
	h = httpx.Recover(h)
	h = httpx.Logger(h)
	return h
}

func redirect(to string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusMovedPermanently) }
}

// spa sirve una aplicación compilada con fallback a index.html (enrutamiento del cliente).
func spa(prefix, dir string) http.Handler {
	fs := http.StripPrefix(strings.TrimSuffix(prefix, "/"), http.FileServer(http.Dir(dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := filepath.Join(dir, "index.html")
		if _, err := os.Stat(index); err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>AC-SST</title><body style="font-family:sans-serif;padding:40px;color:#0e2a55">
				<h2>AC-SST — frontend no compilado</h2><p>Ejecute <code>npm run build:all</code> o use Docker. La API está disponible en <a href="/api/health">/api/health</a> y la documentación en <a href="/api/docs">/api/docs</a>.</p>`))
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, strings.TrimSuffix(prefix, "/"))
		full := filepath.Join(dir, filepath.FromSlash(filepath.Clean("/"+rel)))
		if st, err := os.Stat(full); err != nil || st.IsDir() && rel != "/" && rel != "" {
			if strings.HasPrefix(rel, "/assets/") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, index)
			return
		}
		if strings.HasPrefix(rel, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fs.ServeHTTP(w, r)
	})
}

const swaggerHTML = `<!doctype html><html lang="es"><head><meta charset="utf-8"><title>AC-SST · API REST</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css"></head>
<body><div id="ui"></div><script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url:'/api/openapi.yaml',dom_id:'#ui',persistAuthorization:true});</script></body></html>`
