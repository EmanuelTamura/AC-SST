// Package config centraliza la configuración de AC-SST leída desde variables de entorno.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env         string // development | production
	Port        string
	DatabaseURL string
	PublicDir   string
	StorageDir  string
	MaxUploadMB int64
	AppBaseURL  string

	SessionTTL   time.Duration
	CookieSecure bool
	CORSOrigins  []string

	AdminEmail        string
	AdminPassword     string
	SeedDemo          bool
	SeedDemoUsers     bool
	DemoUsersPassword string

	AI        AIConfig
	IDempiere IDempiereConfig
}

type AIConfig struct {
	Provider string // anthropic | demo (auto: anthropic si existe ANTHROPIC_API_KEY)
	APIKey   string
	Model    string
	Effort   string
	Timeout  time.Duration
}

type IDempiereConfig struct {
	Mode          string // disabled | mock | rest
	BaseURL       string
	User          string
	Password      string
	ClientID      int
	RoleID        int
	OrgID         int
	WarehouseID   int
	Timeout       time.Duration
	OrgTable      string
	BPartnerTable string
	RequestTable  string
	RequestTypeID int
	InsecureTLS   bool
}

func (c Config) IsProduction() bool { return c.Env == "production" }

// loadDotEnv carga variables desde un archivo .env si existe, sin sobrescribir las ya
// definidas en el entorno. Admite comentarios completos e inline (" # ...").
func loadDotEnv(paths ...string) {
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			if i := strings.Index(v, " #"); i >= 0 {
				v = v[:i]
			}
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			if _, exists := os.LookupEnv(k); !exists {
				os.Setenv(k, v)
			}
		}
		return
	}
}

func Load() (Config, error) {
	loadDotEnv(get("ENV_FILE", ".env"), "../.env")
	c := Config{
		Env:               get("APP_ENV", "development"),
		Port:              get("PORT", "3000"),
		PublicDir:         get("PUBLIC_DIR", "./public"),
		StorageDir:        get("STORAGE_DIR", "./data/uploads"),
		MaxUploadMB:       int64(getInt("MAX_UPLOAD_MB", 50)),
		AppBaseURL:        strings.TrimRight(get("APP_BASE_URL", "http://localhost:3000"), "/"),
		SessionTTL:        time.Duration(getInt("SESSION_TTL_HOURS", 12)) * time.Hour,
		AdminEmail:        strings.ToLower(get("ADMIN_EMAIL", "admin@acsst.local")),
		AdminPassword:     os.Getenv("ADMIN_PASSWORD"),
		SeedDemo:          getBool("SEED_DEMO", true),
		DemoUsersPassword: os.Getenv("DEMO_USERS_PASSWORD"),
	}
	c.SeedDemoUsers = getBool("SEED_DEMO_USERS", !c.IsProduction())
	c.CookieSecure = getBool("COOKIE_SECURE", c.IsProduction())
	for _, o := range strings.Split(get("CORS_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.CORSOrigins = append(c.CORSOrigins, o)
		}
	}

	c.DatabaseURL = os.Getenv("DATABASE_URL")
	if c.DatabaseURL == "" {
		u := url.URL{
			Scheme: "postgres",
			User:   url.UserPassword(get("DB_USER", "acsst"), get("DB_PASSWORD", "")),
			Host:   get("DB_HOST", "localhost") + ":" + get("DB_PORT", "5432"),
			Path:   "/" + get("DB_NAME", "acsst"),
		}
		q := u.Query()
		q.Set("sslmode", get("DB_SSLMODE", "disable"))
		u.RawQuery = q.Encode()
		c.DatabaseURL = u.String()
	}

	apiKey := os.Getenv("ANTHROPIC_API_KEY")
	provider := strings.ToLower(get("AI_PROVIDER", ""))
	if provider == "" {
		provider = "demo"
		if apiKey != "" {
			provider = "anthropic"
		}
	}
	c.AI = AIConfig{
		Provider: provider,
		APIKey:   apiKey,
		Model:    get("AI_MODEL", "claude-opus-5-5"),
		Effort:   get("AI_EFFORT", "medium"),
		Timeout:  time.Duration(getInt("AI_TIMEOUT_SECONDS", 180)) * time.Second,
	}

	c.IDempiere = IDempiereConfig{
		Mode:          strings.ToLower(get("IDEMPIERE_MODE", "mock")),
		BaseURL:       strings.TrimRight(os.Getenv("IDEMPIERE_BASE_URL"), "/"),
		User:          os.Getenv("IDEMPIERE_USER"),
		Password:      os.Getenv("IDEMPIERE_PASSWORD"),
		ClientID:      getInt("IDEMPIERE_CLIENT_ID", 0),
		RoleID:        getInt("IDEMPIERE_ROLE_ID", 0),
		OrgID:         getInt("IDEMPIERE_ORG_ID", 0),
		WarehouseID:   getInt("IDEMPIERE_WAREHOUSE_ID", 0),
		Timeout:       time.Duration(getInt("IDEMPIERE_TIMEOUT_SECONDS", 20)) * time.Second,
		OrgTable:      get("IDEMPIERE_ORG_TABLE", "ad_org"),
		BPartnerTable: get("IDEMPIERE_BPARTNER_TABLE", "c_bpartner"),
		RequestTable:  get("IDEMPIERE_REQUEST_TABLE", "r_request"),
		RequestTypeID: getInt("IDEMPIERE_REQUEST_TYPE_ID", 0),
		InsecureTLS:   getBool("IDEMPIERE_INSECURE_TLS", false),
	}

	return c, c.validate()
}

func (c Config) validate() error {
	if c.Env != "development" && c.Env != "production" && c.Env != "test" {
		return fmt.Errorf("APP_ENV debe ser development, test o production")
	}
	if c.IsProduction() {
		if len(c.AdminPassword) > 0 && len(c.AdminPassword) < 12 {
			return fmt.Errorf("ADMIN_PASSWORD debe tener al menos 12 caracteres en producción")
		}
		if c.SeedDemoUsers {
			return fmt.Errorf("SEED_DEMO_USERS no está permitido en producción")
		}
	}
	switch c.AI.Provider {
	case "anthropic":
		if c.AI.APIKey == "" {
			return fmt.Errorf("AI_PROVIDER=anthropic requiere ANTHROPIC_API_KEY")
		}
	case "demo":
	default:
		return fmt.Errorf("AI_PROVIDER no soportado: %s", c.AI.Provider)
	}
	switch c.IDempiere.Mode {
	case "disabled", "mock":
	case "rest":
		if c.IDempiere.BaseURL == "" || c.IDempiere.User == "" {
			return fmt.Errorf("IDEMPIERE_MODE=rest requiere IDEMPIERE_BASE_URL e IDEMPIERE_USER")
		}
	default:
		return fmt.Errorf("IDEMPIERE_MODE no soportado: %s", c.IDempiere.Mode)
	}
	return nil
}

func get(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func getInt(k string, def int) int {
	if v, err := strconv.Atoi(get(k, "")); err == nil {
		return v
	}
	return def
}

func getBool(k string, def bool) bool {
	if v, err := strconv.ParseBool(get(k, "")); err == nil {
		return v
	}
	return def
}
