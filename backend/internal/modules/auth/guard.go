package auth

import (
	"context"
	"fmt"

	"acsst/internal/platform/database"
	"acsst/internal/platform/httpx"
)

// Guard aplica el control de acceso a nivel de registro: supervisores y auditores
// solo acceden a investigaciones autorizadas explícitamente (investigation_access).
type Guard struct{ DB *database.DB }

// Investigation verifica que la investigación exista y sea accesible para p.
func (g Guard) Investigation(ctx context.Context, p *Principal, invID int64) error {
	var exists, allowed bool
	err := g.DB.Pool.QueryRow(ctx, `SELECT TRUE,
		EXISTS (SELECT 1 FROM investigation_access WHERE investigation_id=$1 AND user_id=$2)
		FROM investigations WHERE id=$1`, invID, p.ID).Scan(&exists, &allowed)
	if err != nil || !exists {
		return httpx.NotFound("Investigación no encontrada")
	}
	if SeesAllInvestigations(p.Role) || allowed {
		return nil
	}
	return httpx.Forbidden("No tiene autorización sobre esta investigación")
}

// Accident verifica el acceso a un accidente a través de su investigación.
func (g Guard) Accident(ctx context.Context, p *Principal, accidentID int64) error {
	var invID int64
	if err := g.DB.Pool.QueryRow(ctx, `SELECT id FROM investigations WHERE accident_id=$1`, accidentID).Scan(&invID); err != nil {
		return httpx.NotFound("Accidente no encontrado")
	}
	return g.Investigation(ctx, p, invID)
}

// InvestigationOf resuelve la investigación de un registro hijo y verifica acceso.
// table debe ser un nombre de tabla controlado por el código (nunca entrada del usuario).
func (g Guard) InvestigationOf(ctx context.Context, p *Principal, table string, id int64) (int64, error) {
	var invID int64
	q := fmt.Sprintf(`SELECT investigation_id FROM %s WHERE id=$1`, table)
	if err := g.DB.Pool.QueryRow(ctx, q, id).Scan(&invID); err != nil {
		return 0, httpx.NotFound("Registro no encontrado")
	}
	return invID, g.Investigation(ctx, p, invID)
}

// ScopeSQL devuelve una condición SQL que restringe a investigaciones autorizadas.
// invColumn es la columna con el id de investigación (p. ej. "i.id"); argPos la
// posición del parámetro con el id de usuario.
func ScopeSQL(p *Principal, invColumn string, argPos int) (string, bool) {
	if SeesAllInvestigations(p.Role) {
		return "TRUE", false
	}
	return fmt.Sprintf("EXISTS (SELECT 1 FROM investigation_access ia WHERE ia.investigation_id = %s AND ia.user_id = $%d)", invColumn, argPos), true
}
