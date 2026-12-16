// Package seed crea los datos iniciales: usuario administrador, usuarios de
// demostración (solo desarrollo) y el CASO DEMOSTRATIVO — DATOS FICTICIOS.
package seed

import (
	"context"
	"log/slog"

	"acsst/internal/modules/auth"
	"acsst/internal/platform/config"
	"acsst/internal/platform/database"
)

// EnsureUsers crea el administrador inicial si no hay usuarios, y los usuarios de
// demostración si SEED_DEMO_USERS=true. Nunca se usan contraseñas fijas: se toman de
// variables de entorno o se generan aleatoriamente y se muestran una sola vez en el log.
func EnsureUsers(ctx context.Context, db *database.DB, cfg config.Config) error {
	var count int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		pw, mustChange := cfg.AdminPassword, false
		if pw == "" {
			pw, mustChange = auth.RandomPassword(), true
		}
		if err := createUser(ctx, db, cfg.AdminEmail, "Administrador AC-SST", auth.RoleAdmin, pw, mustChange); err != nil {
			return err
		}
		if mustChange {
			slog.Warn("ADMINISTRADOR INICIAL CREADO con contraseña temporal (cámbiela en el primer acceso)", "email", cfg.AdminEmail, "password", pw)
		} else {
			slog.Info("administrador inicial creado desde ADMIN_PASSWORD", "email", cfg.AdminEmail)
		}
	}
	if !cfg.SeedDemoUsers {
		return nil
	}
	demo := []struct{ email, name, role string }{
		{"investigador@acsst.local", "Investigadora SST (demo)", auth.RoleInvestigator},
		{"supervisor@acsst.local", "Supervisor de Almacén (demo)", auth.RoleSupervisor},
		{"auditor@acsst.local", "Auditor externo (demo)", auth.RoleAuditor},
	}
	for _, u := range demo {
		var exists bool
		if err := db.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)`, u.email).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		pw := cfg.DemoUsersPassword
		generated := pw == ""
		if generated {
			pw = auth.RandomPassword()
		}
		if err := createUser(ctx, db, u.email, u.name, u.role, pw, false); err != nil {
			return err
		}
		if generated {
			slog.Warn("usuario de demostración creado (solo desarrollo)", "email", u.email, "role", u.role, "password", pw)
		} else {
			slog.Info("usuario de demostración creado con DEMO_USERS_PASSWORD", "email", u.email, "role", u.role)
		}
	}
	return nil
}

func createUser(ctx context.Context, db *database.DB, email, name, role, pw string, mustChange bool) error {
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	_, err = db.Pool.Exec(ctx, `INSERT INTO users (email, full_name, password_hash, role_code, must_change_password) VALUES ($1,$2,$3,$4,$5)`,
		email, name, hash, role, mustChange)
	return err
}
