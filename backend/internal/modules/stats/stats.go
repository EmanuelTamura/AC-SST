// Package stats calcula indicadores y estadísticas directamente en PostgreSQL.
package stats

import (
	"fmt"
	"net/http"
	"time"

	"acsst/internal/modules/auth"
	"acsst/internal/modules/catalogs"
	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

type Bucket struct {
	Code  string `json:"code"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type Handler struct{ DB *database.DB }

// Dashboard devuelve los indicadores con filtros por fecha, empresa, área y tipo.
func (h Handler) Dashboard(w http.ResponseWriter, r *http.Request) error {
	p := auth.FromContext(r.Context())
	demo, err := httpx.Dataset(r)
	if err != nil {
		return err
	}
	companyID, err := httpx.QueryInt64(r, "company_id")
	if err != nil {
		return err
	}
	areaID, err := httpx.QueryInt64(r, "area_id")
	if err != nil {
		return err
	}
	from, err := httpx.QueryDate(r, "from")
	if err != nil {
		return err
	}
	to, err := httpx.QueryDate(r, "to")
	if err != nil {
		return err
	}
	if to != nil {
		t := to.Add(24 * time.Hour)
		to = &t
	}
	accType := r.URL.Query().Get("accident_type")
	scope, _ := auth.ScopeSQL(p, "i.id", 7)
	// CTE común con los accidentes filtrados y autorizados.
	base := `WITH f AS (SELECT a.*, i.id AS inv_id, i.status AS inv_status FROM accidents a JOIN investigations i ON i.accident_id=a.id
		WHERE a.is_demo=$1 AND ($2::bigint IS NULL OR a.company_id=$2) AND ($3::bigint IS NULL OR a.area_id=$3)
		AND ($4::timestamptz IS NULL OR a.occurred_at >= $4) AND ($5::timestamptz IS NULL OR a.occurred_at < $5)
		AND ($6 = '' OR a.accident_type=$6) AND ($7::bigint IS NOT NULL) AND ` + scope + `) `
	args := []any{demo, companyID, areaID, from, to, accType, p.ID}
	ctx := r.Context()

	var totals struct {
		Accidents       int     `json:"accidents"`
		Investigated    int     `json:"investigated"`
		Closed          int     `json:"closed"`
		CompletionPct   float64 `json:"completion_pct"`
		RestDays        int     `json:"rest_days"`
		PendingActions  int     `json:"pending_actions"`
		OverdueActions  int     `json:"overdue_actions"`
		VerifiedActions int     `json:"verified_actions"`
		PendingHyp      int     `json:"pending_hypotheses"`
	}
	err = h.DB.Pool.QueryRow(ctx, base+`SELECT count(*),
		count(*) FILTER (WHERE inv_status <> 'abierta'),
		count(*) FILTER (WHERE inv_status = 'cerrada'),
		COALESCE(sum(rest_days),0),
		(SELECT count(*) FROM corrective_actions x WHERE x.investigation_id IN (SELECT inv_id FROM f) AND x.status NOT IN ('verificada','cancelada')),
		(SELECT count(*) FROM corrective_actions x WHERE x.investigation_id IN (SELECT inv_id FROM f) AND x.status NOT IN ('implementada','verificada','cancelada') AND x.due_date < CURRENT_DATE),
		(SELECT count(*) FROM corrective_actions x WHERE x.investigation_id IN (SELECT inv_id FROM f) AND x.status = 'verificada'),
		(SELECT count(*) FROM hypotheses x WHERE x.investigation_id IN (SELECT inv_id FROM f) AND x.status = 'pendiente_verificacion')
		FROM f`, args...).Scan(&totals.Accidents, &totals.Investigated, &totals.Closed, &totals.RestDays,
		&totals.PendingActions, &totals.OverdueActions, &totals.VerifiedActions, &totals.PendingHyp)
	if err != nil {
		return err
	}
	if totals.Accidents > 0 {
		totals.CompletionPct = float64(totals.Closed) * 100 / float64(totals.Accidents)
	}

	group := func(sql, catalog string) ([]Bucket, error) {
		rows, err := h.DB.Pool.Query(ctx, base+sql, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []Bucket{}
		for rows.Next() {
			var b Bucket
			if err := rows.Scan(&b.Code, &b.Count); err != nil {
				return nil, err
			}
			b.Label = b.Code
			if catalog != "" {
				b.Label = catalogs.Label(catalog, b.Code)
			}
			out = append(out, b)
		}
		return out, rows.Err()
	}
	byType, err := group(`SELECT accident_type, count(*) FROM f GROUP BY 1 ORDER BY 2 DESC`, "accident_type")
	if err != nil {
		return err
	}
	bySeverity, err := group(`SELECT severity, count(*) FROM f GROUP BY 1 ORDER BY 2 DESC`, "severity")
	if err != nil {
		return err
	}
	byArea, err := group(`SELECT COALESCE(ar.name,'Sin área'), count(*) FROM f LEFT JOIN areas ar ON ar.id=f.area_id GROUP BY 1 ORDER BY 2 DESC LIMIT 12`, "")
	if err != nil {
		return err
	}
	byStatus, err := group(`SELECT inv_status, count(*) FROM f GROUP BY 1 ORDER BY array_position(ARRAY['abierta','en_analisis','en_revision','cerrada'], inv_status)`, "investigation_status")
	if err != nil {
		return err
	}
	byPeriod, err := group(`SELECT to_char(date_trunc('month', occurred_at), 'YYYY-MM'), count(*) FROM f GROUP BY 1 ORDER BY 1`, "")
	if err != nil {
		return err
	}
	causesByLevel, err := group(`SELECT c.cause_level, count(*) FROM identified_causes c WHERE c.investigation_id IN (SELECT inv_id FROM f)
		AND c.verification='confirmada' GROUP BY 1 ORDER BY 2 DESC`, "cause_level")
	if err != nil {
		return err
	}
	causesByCategory, err := group(`SELECT n.category, count(*) FROM causal_nodes n JOIN causal_analyses x ON x.id=n.analysis_id
		WHERE x.investigation_id IN (SELECT inv_id FROM f) AND n.verification='hecho_comprobado' AND n.category <> ''
		AND n.level IN ('falta_control','causa_basica','causa_inmediata') GROUP BY 1 ORDER BY 2 DESC LIMIT 10`, "loss_category")
	if err != nil {
		return err
	}
	topCauses, err := group(`SELECT c.description, count(*) FROM identified_causes c WHERE c.investigation_id IN (SELECT inv_id FROM f)
		AND c.verification='confirmada' GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 8`, "")
	if err != nil {
		return err
	}
	actionsByLevel, err := group(`SELECT x.control_level, count(*) FROM corrective_actions x WHERE x.investigation_id IN (SELECT inv_id FROM f)
		AND x.status <> 'cancelada' GROUP BY 1 ORDER BY array_position(ARRAY['eliminacion','sustitucion','ingenieria','administrativo','epp'], x.control_level)`, "control_level")
	if err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{
		"dataset":            map[bool]string{true: "demo", false: "real"}[demo],
		"generated_at":       time.Now(),
		"totals":             totals,
		"by_type":            byType,
		"by_severity":        bySeverity,
		"by_area":            byArea,
		"by_status":          byStatus,
		"by_period":          byPeriod,
		"causes_by_level":    causesByLevel,
		"causes_by_category": causesByCategory,
		"top_causes":         topCauses,
		"actions_by_level":   actionsByLevel,
		"filters":            fmt.Sprintf("%v", r.URL.Query()),
	})
}
