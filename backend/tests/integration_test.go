//go:build integration

// Pruebas de integración de la API contra PostgreSQL real.
//
// ATENCIÓN: borran y recrean el esquema "public" de la base indicada. Use una base
// dedicada cuyo nombre contenga "test":
//
//	TEST_DATABASE_URL=postgres://acsst:clave@localhost:5432/acsst_test?sslmode=disable \
//	  go test -tags=integration -count=1 ./tests/...
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"acsst/internal/modules/ai"
	"acsst/internal/modules/idempiere"
	"acsst/internal/platform/config"
	"acsst/internal/platform/database"
	"acsst/internal/platform/storage"
	"acsst/internal/seed"
	"acsst/internal/server"
	"acsst/migrations"
)

// Contraseñas generadas solo para esta base de pruebas desechable.
const (
	adminPW = "AdminPrueba2026x"
	demoPW  = "DemoPrueba2026x"
)

type env struct {
	t   *testing.T
	srv *httptest.Server
}

type resp struct {
	Status int
	Body   map[string]any
	Raw    []byte
	Header http.Header
}

func (e *env) call(method, path, token string, body any, hdr ...string) resp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := resp{Status: res.StatusCode, Raw: raw, Header: res.Header}
	_ = json.Unmarshal(raw, &out.Body)
	return out
}

func (e *env) expect(r resp, want int, what string) {
	e.t.Helper()
	if r.Status != want {
		e.t.Fatalf("%s: HTTP %d, se esperaba %d. Respuesta: %s", what, r.Status, want, r.Raw)
	}
}

func (e *env) login(email, pw string) string {
	e.t.Helper()
	r := e.call("POST", "/api/auth/login", "", map[string]string{"email": email, "password": pw})
	e.expect(r, 200, "login "+email)
	return r.Body["token"].(string)
}

func data(r resp) map[string]any { return r.Body["data"].(map[string]any) }
func list(r resp) []any          { l, _ := r.Body["data"].([]any); return l }
func num(v any) int64            { return int64(v.(float64)) }

func setup(t *testing.T) (*env, *database.DB, func() *database.DB) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("defina TEST_DATABASE_URL para ejecutar las pruebas de integración")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.Contains(strings.ToLower(strings.TrimPrefix(u.Path, "/")), "test") {
		t.Fatal("por seguridad, TEST_DATABASE_URL debe apuntar a una base cuyo nombre contenga «test»")
	}
	ctx := context.Background()
	db, err := database.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, migrations.FS); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Env: "test", AdminEmail: "admin@acsst.local", AdminPassword: adminPW,
		SeedDemo: true, SeedDemoUsers: true, DemoUsersPassword: demoPW,
		SessionTTL: time.Hour, MaxUploadMB: 5, AppBaseURL: "http://localhost", PublicDir: t.TempDir(),
		IDempiere: config.IDempiereConfig{Mode: "mock"},
	}
	if err := seed.EnsureUsers(ctx, db, cfg); err != nil {
		t.Fatal(err)
	}
	if err := seed.EnsureDemo(ctx, db, store); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.New(server.Deps{Cfg: cfg, DB: db, Store: store, AI: ai.DemoProvider{}, ERP: &idempiere.MockAdapter{}}))
	t.Cleanup(srv.Close)
	t.Cleanup(db.Close)
	reconnect := func() *database.DB {
		d, err := database.Connect(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(d.Close)
		return d
	}
	return &env{t: t, srv: srv}, db, reconnect
}

func TestAPIIntegration(t *testing.T) {
	e, _, reconnect := setup(t)

	// --- Autenticación
	e.expect(e.call("POST", "/api/auth/login", "", map[string]string{"email": "investigador@acsst.local", "password": "incorrecta-123"}), 401, "login inválido")
	e.expect(e.call("GET", "/api/accidents", "", nil), 401, "sin sesión")
	admin := e.login("admin@acsst.local", adminPW)
	inv := e.login("investigador@acsst.local", demoPW)
	sup := e.login("supervisor@acsst.local", demoPW)
	aud := e.login("auditor@acsst.local", demoPW)

	// --- Permisos en el backend
	e.expect(e.call("GET", "/api/users", sup, nil), 403, "supervisor no gestiona usuarios")
	e.expect(e.call("GET", "/api/integrations/idempiere/status", inv, nil), 403, "investigador sin integración")
	e.expect(e.call("GET", "/api/audit", aud, nil), 403, "auditor sin auditoría")
	e.expect(e.call("GET", "/api/users", admin, nil), 200, "admin gestiona usuarios")

	// --- Separación de datos demostrativos
	real := e.call("GET", "/api/accidents", inv, nil)
	e.expect(real, 200, "accidentes reales")
	if len(list(real)) != 0 {
		t.Fatalf("la base nueva no debe tener accidentes reales; hay %d", len(list(real)))
	}
	demo := e.call("GET", "/api/accidents?dataset=demo", inv, nil)
	if len(list(demo)) == 0 {
		t.Fatal("debe existir el caso demostrativo")
	}
	for _, a := range list(demo) {
		if a.(map[string]any)["is_demo"] != true {
			t.Fatal("el listado demostrativo contiene registros reales")
		}
	}
	e.expect(e.call("GET", "/api/accidents?dataset=todos", inv, nil), 400, "dataset inválido")

	// --- Acceso por investigación y enmascaramiento de datos personales
	supList := list(e.call("GET", "/api/accidents?dataset=demo", sup, nil))
	if len(supList) != 1 || len(supList) >= len(list(demo)) {
		t.Fatalf("el supervisor solo debe ver la investigación asignada; ve %d", len(supList))
	}
	assigned := num(supList[0].(map[string]any)["id"])
	other := int64(0)
	for _, a := range list(demo) {
		if id := num(a.(map[string]any)["id"]); id != assigned {
			other = id
			break
		}
	}
	e.expect(e.call("GET", fmt.Sprintf("/api/accidents/%d", other), sup, nil), 403, "supervisor sin acceso")
	supAcc := data(e.call("GET", fmt.Sprintf("/api/accidents/%d", assigned), sup, nil))
	if w, ok := supAcc["worker"].(map[string]any); !ok || w["restricted"] != true || w["document_number"] != "••••••" {
		t.Fatalf("los datos del trabajador deben enmascararse al supervisor: %v", supAcc["worker"])
	}
	invAcc := data(e.call("GET", fmt.Sprintf("/api/accidents/%d", assigned), inv, nil))
	if w := invAcc["worker"].(map[string]any); w["restricted"] == true {
		t.Fatal("el investigador debe ver los datos del trabajador")
	}

	// --- Registro de accidente (validación + transacción con investigación)
	companies := list(e.call("GET", "/api/companies?dataset=demo", inv, nil))
	company := num(companies[0].(map[string]any)["id"])
	bad := e.call("POST", "/api/accidents", inv, map[string]any{"occurred_at": "2999-01-01T10:00:00Z", "company_id": company, "narrative": "corto", "accident_type": "x", "severity": ""})
	e.expect(bad, 422, "accidente inválido")
	fields := bad.Body["error"].(map[string]any)["fields"].(map[string]any)
	for _, f := range []string{"occurred_at", "narrative", "accident_type", "severity"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("falta el error de validación de %s: %v", f, fields)
		}
	}
	e.expect(e.call("POST", "/api/accidents", sup, map[string]any{}), 403, "supervisor no registra accidentes")
	created := e.call("POST", "/api/accidents", inv, map[string]any{
		"occurred_at": time.Now().Add(-48 * time.Hour).Format(time.RFC3339), "company_id": company,
		"narrative":     "Prueba de integración: el trabajador resbaló en un piso mojado sin señalización.",
		"accident_type": "caida_mismo_nivel", "severity": "leve", "rest_days": 1,
	})
	e.expect(created, 201, "registrar accidente")
	acc := data(created)
	if !strings.HasPrefix(acc["code"].(string), "DEMO-") || acc["is_demo"] != true {
		t.Fatalf("un accidente de la empresa demostrativa debe ser demostrativo: %v", acc)
	}
	accID, invID := num(acc["id"]), num(acc["investigation_id"])

	// --- Árbol de causas: reglas metodológicas
	an := e.call("POST", fmt.Sprintf("/api/investigations/%d/analyses", invID), inv, map[string]any{"methodology_code": "cause_tree", "title": "Árbol", "problem_statement": "Caída en pasillo"})
	e.expect(an, 201, "crear análisis")
	anID := num(data(an)["id"])
	nodeID := map[string]int64{}
	// El árbol nace con el hecho final tomado del problema planteado.
	full := data(e.call("GET", fmt.Sprintf("/api/analyses/%d", anID), inv, nil))
	for _, x := range full["nodes"].([]any) {
		if m := x.(map[string]any); m["level"] == "hecho_final" {
			nodeID["Contusión en la rodilla"] = num(m["id"])
		}
	}
	if nodeID["Contusión en la rodilla"] == 0 {
		t.Fatal("el árbol debe crearse con su hecho final")
	}
	e.expect(e.call("POST", fmt.Sprintf("/api/analyses/%d/nodes", anID), inv, map[string]any{"level": "hecho_final", "description": "Otro final"}), 422, "segundo hecho final")
	for _, n := range []struct{ level, desc string }{{"antecedente", "Piso mojado"}, {"antecedente", "Fuga en la tubería"}} {
		r := e.call("POST", fmt.Sprintf("/api/analyses/%d/nodes", anID), inv, map[string]any{"level": n.level, "description": n.desc, "verification": "hipotesis"})
		e.expect(r, 201, "nodo "+n.desc)
		for _, x := range data(r)["nodes"].([]any) {
			m := x.(map[string]any)
			nodeID[m["description"].(string)] = num(m["id"])
		}
	}
	link := func(from, to string) resp {
		return e.call("POST", fmt.Sprintf("/api/analyses/%d/links", anID), inv, map[string]any{"from_node_id": nodeID[from], "to_node_id": nodeID[to]})
	}
	e.expect(link("Piso mojado", "Contusión en la rodilla"), 201, "vínculo válido")
	e.expect(link("Fuga en la tubería", "Piso mojado"), 201, "vínculo válido")
	if r := link("Piso mojado", "Fuga en la tubería"); r.Status < 400 || r.Status >= 500 {
		t.Fatalf("un ciclo debe rechazarse: HTTP %d", r.Status)
	}
	if r := link("Contusión en la rodilla", "Fuga en la tubería"); r.Status < 400 || r.Status >= 500 {
		t.Fatalf("el hecho final no puede ser antecedente: HTTP %d", r.Status)
	}
	e.expect(e.call("POST", fmt.Sprintf("/api/analyses/%d/nodes", anID), aud, map[string]any{"level": "antecedente", "description": "x"}), 403, "auditor solo lectura")

	// --- Cinco porqués sin límite de cinco niveles
	fw := e.call("POST", fmt.Sprintf("/api/investigations/%d/analyses", invID), inv, map[string]any{"methodology_code": "five_whys", "title": "Porqués", "problem_statement": "Caída"})
	fwID := num(data(fw)["id"])
	var parent any
	for i := 1; i <= 7; i++ {
		r := e.call("POST", fmt.Sprintf("/api/analyses/%d/whys", fwID), inv, map[string]any{"parent_id": parent, "question": fmt.Sprintf("¿Por qué %d?", i), "answer": fmt.Sprintf("Respuesta %d", i), "verification": "hipotesis"})
		e.expect(r, 201, fmt.Sprintf("porqué %d", i))
		whys := data(r)["whys"].([]any)
		parent = num(whys[len(whys)-1].(map[string]any)["id"])
	}

	// --- Cierre bloqueado sin requisitos
	if r := e.call("POST", fmt.Sprintf("/api/investigations/%d/status", invID), inv, map[string]any{"status": "cerrada"}); r.Status != 400 && r.Status != 409 {
		t.Fatalf("el cierre sin requisitos debe rechazarse: HTTP %d", r.Status)
	}

	// --- Hipótesis: no se confirma sin evidencia
	h := e.call("POST", fmt.Sprintf("/api/investigations/%d/hypotheses", invID), inv, map[string]any{"statement": "La fuga proviene del techo", "status": "pendiente_verificacion"})
	e.expect(h, 201, "hipótesis")
	e.expect(e.call("PUT", fmt.Sprintf("/api/hypotheses/%d", num(data(h)["id"])), inv, map[string]any{"statement": "La fuga proviene del techo", "status": "confirmada"}), 422, "confirmar sin evidencia")

	// --- Plan de acción: seguimiento y eficacia
	cause := e.call("POST", fmt.Sprintf("/api/investigations/%d/causes", invID), inv, map[string]any{"cause_level": "condicion_subestandar", "description": "Piso mojado sin señalización", "verification": "confirmada"})
	e.expect(cause, 201, "causa")
	act := e.call("POST", fmt.Sprintf("/api/investigations/%d/actions", invID), inv, map[string]any{
		"cause_id": num(data(cause)["id"]), "action_type": "correctiva", "description": "Reparar la tubería", "control_level": "ingenieria",
		"responsible_name": "Mantenimiento", "start_date": time.Now().Format("2006-01-02"), "due_date": time.Now().AddDate(0, 1, 0).Format("2006-01-02"),
	})
	e.expect(act, 201, "acción")
	actID := num(data(act)["id"])
	e.expect(e.call("POST", fmt.Sprintf("/api/actions/%d/verify", actID), inv, map[string]any{"effectiveness": "eficaz", "notes": "x"}), 422, "verificar sin implementar")
	e.expect(e.call("POST", fmt.Sprintf("/api/actions/%d/followups", actID), inv, map[string]any{"note": "Listo", "progress_pct": 100, "status": "implementada"}), 422, "implementada sin evidencia")
	e.expect(e.call("POST", fmt.Sprintf("/api/actions/%d/followups", actID), inv, map[string]any{"note": "Listo", "progress_pct": 100, "status": "implementada", "compliance_evidence": "OT-1 cerrada"}), 201, "implementada")
	e.expect(e.call("POST", fmt.Sprintf("/api/actions/%d/verify", actID), inv, map[string]any{"effectiveness": "eficaz", "notes": "Sin filtraciones"}), 200, "verificar eficacia")

	// --- iDempiere (adaptador de pruebas): exportación con control de duplicados
	exp := e.call("POST", fmt.Sprintf("/api/integrations/idempiere/export/actions/%d", actID), admin, nil)
	e.expect(exp, 200, "exportar acción")
	if exp.Body["adapter"] != "mock" {
		t.Errorf("la exportación debe identificar el adaptador de pruebas: %v", exp.Body)
	}
	e.expect(e.call("POST", fmt.Sprintf("/api/integrations/idempiere/export/actions/%d", actID), admin, nil), 409, "exportación duplicada")

	// --- Asistente en modo demostrativo
	st := e.call("GET", "/api/ai/status", inv, nil)
	if st.Body["mode"] != "demostrativo" {
		t.Fatalf("sin clave el asistente debe estar en modo demostrativo: %v", st.Body)
	}
	run := e.call("POST", fmt.Sprintf("/api/investigations/%d/ai/run", invID), inv, map[string]any{"task": "causas"})
	e.expect(run, 201, "ejecutar asistente")
	sugs := list(e.call("GET", fmt.Sprintf("/api/investigations/%d/ai", invID), inv, nil))
	for _, s := range sugs {
		m := s.(map[string]any)
		if m["status"] != "pendiente" || m["run_mode"] != "demostrativo" {
			t.Fatalf("las sugerencias nuevas deben quedar pendientes y marcadas como demostrativas: %v", m)
		}
		if strings.HasPrefix(m["kind"].(string), "causa") && m["statement_type"] != "hipotesis" {
			t.Fatalf("una causa sugerida debe ser hipótesis: %v", m)
		}
	}

	// --- Informe PDF
	rep := e.call("POST", fmt.Sprintf("/api/investigations/%d/reports", invID), inv, nil)
	e.expect(rep, 201, "generar informe")
	pdf := e.call("GET", fmt.Sprintf("/api/reports/%d/file", num(data(rep)["id"])), inv, nil)
	e.expect(pdf, 200, "descargar informe")
	if !bytes.HasPrefix(pdf.Raw, []byte("%PDF")) {
		t.Fatal("el informe debe ser un PDF")
	}

	// --- Indicadores calculados en la base
	dash := e.call("GET", "/api/stats/dashboard?dataset=demo", aud, nil)
	e.expect(dash, 200, "indicadores")
	if num(dash.Body["totals"].(map[string]any)["accidents"]) < 1 {
		t.Fatal("los indicadores demostrativos deben contar accidentes")
	}

	// --- Mitigación CSRF para sesiones por cookie
	lr := e.call("POST", "/api/auth/login", "", map[string]string{"email": "investigador@acsst.local", "password": demoPW})
	cookie := ""
	for _, c := range lr.Header.Values("Set-Cookie") {
		cookie = strings.SplitN(c, ";", 2)[0]
	}
	e.expect(e.call("POST", fmt.Sprintf("/api/investigations/%d/hypotheses", invID), "", map[string]any{"statement": "x"}, "Cookie", cookie), 403, "escritura por cookie sin cabecera")
	e.expect(e.call("GET", "/api/auth/me", "", nil, "Cookie", cookie), 200, "lectura por cookie")

	// --- Eliminación restringida al administrador
	e.expect(e.call("DELETE", fmt.Sprintf("/api/accidents/%d", accID), inv, nil), 403, "investigador no elimina")

	// --- Persistencia: los datos siguen tras una nueva conexión
	db2 := reconnect()
	var n int
	if err := db2.Pool.QueryRow(context.Background(), `SELECT count(*) FROM corrective_actions WHERE id=$1`, actID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("la acción debe persistir: n=%d err=%v", n, err)
	}

	e.expect(e.call("DELETE", fmt.Sprintf("/api/accidents/%d", accID), admin, nil), 204, "admin elimina")
	e.expect(e.call("GET", fmt.Sprintf("/api/accidents/%d", accID), admin, nil), 404, "accidente eliminado")

	// --- Cierre de sesión revoca el token
	e.expect(e.call("POST", "/api/auth/logout", inv, nil), 204, "logout")
	e.expect(e.call("GET", "/api/auth/me", inv, nil), 401, "token revocado")
}
