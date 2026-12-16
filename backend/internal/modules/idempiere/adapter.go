// Package idempiere aísla la integración con iDempiere ERP detrás de una interfaz
// (Adapter). La lógica de investigación nunca llama al ERP directamente.
//
// Implementaciones:
//   - RestAdapter: cliente para el plugin REST de iDempiere (idempiere-rest, /api/v1).
//     Los endpoints y nombres de columnas siguen la documentación pública del plugin y
//     DEBEN verificarse contra la versión y configuración de la instancia real.
//   - MockAdapter: ADAPTADOR DE PRUEBAS. Devuelve datos simulados claramente
//     identificados; permite probar el flujo sin un ERP disponible.
package idempiere

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"acsst/internal/platform/config"
)

type Exchange struct {
	Method       string
	Endpoint     string
	RequestBody  string
	Status       int
	ResponseBody string
}

type ExtOrg struct {
	ID          int64  `json:"id"`
	Value       string `json:"value"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type ExtEmployee struct {
	ID    int64  `json:"id"`
	Value string `json:"value"`
	Name  string `json:"name"`
	TaxID string `json:"tax_id"`
}

type RequestPayload struct {
	Summary   string
	DueDate   time.Time
	Reference string
	OrgID     int
}

type Adapter interface {
	Name() string
	TestConnection(ctx context.Context) ([]Exchange, error)
	ListOrganizations(ctx context.Context) ([]ExtOrg, []Exchange, error)
	ListEmployees(ctx context.Context) ([]ExtEmployee, []Exchange, error)
	CreateRequest(ctx context.Context, p RequestPayload) (string, []Exchange, error)
}

// ---------------------------------------------------------------------------
// Adaptador REST
// ---------------------------------------------------------------------------

type RestAdapter struct {
	cfg    config.IDempiereConfig
	client *http.Client
	mu     sync.Mutex
	token  string
	expiry time.Time
}

func NewRest(cfg config.IDempiereConfig) *RestAdapter {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.InsecureTLS {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // solo para entornos de prueba con certificados autofirmados
	}
	return &RestAdapter{cfg: cfg, client: &http.Client{Timeout: cfg.Timeout, Transport: tr}}
}

func (a *RestAdapter) Name() string { return "rest" }

func redact(body string) string {
	if strings.Contains(body, "password") {
		var m map[string]any
		if json.Unmarshal([]byte(body), &m) == nil {
			if _, ok := m["password"]; ok {
				m["password"] = "***"
			}
			b, _ := json.Marshal(m)
			return string(b)
		}
	}
	return body
}

func (a *RestAdapter) do(ctx context.Context, method, path string, body any, auth bool) (int, []byte, Exchange, error) {
	var reqBody []byte
	if body != nil {
		reqBody, _ = json.Marshal(body)
	}
	ex := Exchange{Method: method, Endpoint: path, RequestBody: redact(string(reqBody))}
	req, err := http.NewRequestWithContext(ctx, method, a.cfg.BaseURL+path, bytes.NewReader(reqBody))
	if err != nil {
		return 0, nil, ex, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if auth {
		tok, err := a.ensureToken(ctx, nil)
		if err != nil {
			return 0, nil, ex, err
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, nil, ex, fmt.Errorf("no se pudo conectar con iDempiere: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	ex.Status = resp.StatusCode
	ex.ResponseBody = truncate(string(b), 4000)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, b, ex, fmt.Errorf("iDempiere respondió HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, b, ex, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// ensureToken autentica contra /api/v1/auth/tokens (con parámetros de cliente/rol/organización).
func (a *RestAdapter) ensureToken(ctx context.Context, log *[]Exchange) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && time.Now().Before(a.expiry) {
		return a.token, nil
	}
	body := map[string]any{
		"userName": a.cfg.User,
		"password": a.cfg.Password,
		"parameters": map[string]any{
			"clientId": a.cfg.ClientID, "roleId": a.cfg.RoleID, "organizationId": a.cfg.OrgID, "warehouseId": a.cfg.WarehouseID, "language": "es_CO",
		},
	}
	_, b, ex, err := a.do(ctx, http.MethodPost, "/api/v1/auth/tokens", body, false)
	if log != nil {
		*log = append(*log, ex)
	}
	if err != nil {
		return "", fmt.Errorf("autenticación en iDempiere fallida: %w", err)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(b, &out); err != nil || out.Token == "" {
		return "", errors.New("respuesta de autenticación de iDempiere sin token (verifique IDEMPIERE_CLIENT_ID/ROLE_ID/ORG_ID)")
	}
	a.token = out.Token
	a.expiry = time.Now().Add(50 * time.Minute)
	return a.token, nil
}

func (a *RestAdapter) TestConnection(ctx context.Context) ([]Exchange, error) {
	var log []Exchange
	a.mu.Lock()
	a.token = ""
	a.mu.Unlock()
	_, err := a.ensureToken(ctx, &log)
	return log, err
}

type modelPage struct {
	Records []map[string]any `json:"records"`
}

func (a *RestAdapter) list(ctx context.Context, table, filter string) ([]map[string]any, []Exchange, error) {
	q := url.Values{}
	if filter != "" {
		q.Set("$filter", filter)
	}
	path := "/api/v1/models/" + url.PathEscape(table) + "?" + q.Encode()
	_, b, ex, err := a.do(ctx, http.MethodGet, path, nil, true)
	log := []Exchange{ex}
	if err != nil {
		return nil, log, err
	}
	var page modelPage
	if err := json.Unmarshal(b, &page); err != nil {
		return nil, log, fmt.Errorf("respuesta de iDempiere con formato inesperado: %w", err)
	}
	return page.Records, log, nil
}

func num(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case map[string]any:
		return num(x["id"])
	}
	return 0
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func (a *RestAdapter) ListOrganizations(ctx context.Context) ([]ExtOrg, []Exchange, error) {
	recs, log, err := a.list(ctx, a.cfg.OrgTable, "IsActive eq true")
	if err != nil {
		return nil, log, err
	}
	out := []ExtOrg{}
	for _, r := range recs {
		o := ExtOrg{ID: num(r["id"]), Value: str(r["Value"]), Name: str(r["Name"]), Description: str(r["Description"])}
		if o.ID == 0 || o.Name == "" {
			continue // se ignoran registros sin identificador o nombre (validación de respuesta)
		}
		out = append(out, o)
	}
	return out, log, nil
}

func (a *RestAdapter) ListEmployees(ctx context.Context) ([]ExtEmployee, []Exchange, error) {
	recs, log, err := a.list(ctx, a.cfg.BPartnerTable, "IsEmployee eq true and IsActive eq true")
	if err != nil {
		return nil, log, err
	}
	out := []ExtEmployee{}
	for _, r := range recs {
		e := ExtEmployee{ID: num(r["id"]), Value: str(r["Value"]), Name: str(r["Name"]), TaxID: str(r["TaxID"])}
		if e.ID == 0 || e.Name == "" {
			continue
		}
		out = append(out, e)
	}
	return out, log, nil
}

// CreateRequest registra una acción como Solicitud (R_Request) en iDempiere.
func (a *RestAdapter) CreateRequest(ctx context.Context, p RequestPayload) (string, []Exchange, error) {
	if a.cfg.RequestTypeID == 0 {
		return "", nil, errors.New("configure IDEMPIERE_REQUEST_TYPE_ID (R_RequestType) para exportar acciones")
	}
	body := map[string]any{
		"AD_Org_ID":        map[string]any{"id": p.OrgID},
		"R_RequestType_ID": map[string]any{"id": a.cfg.RequestTypeID},
		"Summary":          p.Summary,
		"DateNextAction":   p.DueDate.Format("2006-01-02"),
		"DocumentNo":       p.Reference,
	}
	_, b, ex, err := a.do(ctx, http.MethodPost, "/api/v1/models/"+url.PathEscape(a.cfg.RequestTable), body, true)
	log := []Exchange{ex}
	if err != nil {
		return "", log, err
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil || num(out["id"]) == 0 {
		return "", log, errors.New("iDempiere no devolvió el identificador del registro creado")
	}
	return fmt.Sprintf("%d", num(out["id"])), log, nil
}

// ---------------------------------------------------------------------------
// Adaptador de pruebas
// ---------------------------------------------------------------------------

// MockAdapter es el ADAPTADOR DE PRUEBAS: NO se comunica con iDempiere.
type MockAdapter struct {
	mu  sync.Mutex
	seq int
}

func (m *MockAdapter) Name() string { return "mock" }

func mockEx(method, path, req, resp string) Exchange {
	return Exchange{Method: method, Endpoint: "[SIMULADO] " + path, RequestBody: req, Status: 200, ResponseBody: resp}
}

func (m *MockAdapter) TestConnection(context.Context) ([]Exchange, error) {
	return []Exchange{mockEx("POST", "/api/v1/auth/tokens", `{"userName":"***"}`, `{"token":"simulado"}`)}, nil
}

func (m *MockAdapter) ListOrganizations(context.Context) ([]ExtOrg, []Exchange, error) {
	orgs := []ExtOrg{
		{ID: 50001, Value: "SIM-PLANTA", Name: "Planta Industrial (SIMULADO iDempiere)", Description: "Organización ficticia del adaptador de pruebas"},
		{ID: 50002, Value: "SIM-ALMACEN", Name: "Centro de Distribución (SIMULADO iDempiere)", Description: "Organización ficticia del adaptador de pruebas"},
	}
	b, _ := json.Marshal(orgs)
	return orgs, []Exchange{mockEx("GET", "/api/v1/models/ad_org?$filter=IsActive eq true", "", string(b))}, nil
}

func (m *MockAdapter) ListEmployees(context.Context) ([]ExtEmployee, []Exchange, error) {
	emps := []ExtEmployee{
		{ID: 60001, Value: "SIM-E001", Name: "Empleado Simulado Uno", TaxID: "SIM-00000001"},
		{ID: 60002, Value: "SIM-E002", Name: "Empleado Simulado Dos", TaxID: "SIM-00000002"},
	}
	b, _ := json.Marshal(emps)
	return emps, []Exchange{mockEx("GET", "/api/v1/models/c_bpartner?$filter=IsEmployee eq true", "", string(b))}, nil
}

func (m *MockAdapter) CreateRequest(_ context.Context, p RequestPayload) (string, []Exchange, error) {
	m.mu.Lock()
	m.seq++
	id := fmt.Sprintf("SIM-REQ-%d-%d", time.Now().Unix(), m.seq)
	m.mu.Unlock()
	req, _ := json.Marshal(map[string]any{"Summary": p.Summary, "DateNextAction": p.DueDate.Format("2006-01-02"), "DocumentNo": p.Reference})
	return id, []Exchange{mockEx("POST", "/api/v1/models/r_request", string(req), `{"id":"`+id+`"}`)}, nil
}
