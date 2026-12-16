package auth

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRolePermissions(t *testing.T) {
	cases := []struct {
		role, perm string
		want       bool
	}{
		{RoleAdmin, PermUsersManage, true},
		{RoleAdmin, "cualquier:permiso", true},
		{RoleInvestigator, PermWorkersSensitive, true},
		{RoleInvestigator, PermAIUse, true},
		{RoleInvestigator, PermUsersManage, false},
		{RoleSupervisor, PermActionsVerify, true},
		{RoleSupervisor, PermWorkersSensitive, false},
		{RoleSupervisor, PermAIUse, false},
		{RoleAuditor, PermStatsRead, true},
		{RoleAuditor, PermActionsVerify, false},
		{RoleAuditor, PermWorkersManage, false},
		{"desconocido", PermStatsRead, false},
	}
	for _, c := range cases {
		if got := Can(c.role, c.perm); got != c.want {
			t.Errorf("Can(%s, %s) = %v, se esperaba %v", c.role, c.perm, got, c.want)
		}
	}
	if SeesAllInvestigations(RoleSupervisor) || SeesAllInvestigations(RoleAuditor) {
		t.Error("supervisor y auditor solo ven investigaciones asignadas")
	}
	if !ValidRole(RoleAuditor) || ValidRole("root") {
		t.Error("ValidRole incorrecto")
	}
}

func TestPasswordPolicy(t *testing.T) {
	bad := []string{"corta1", "soloLetrasLargas", "1234567890123", strings.Repeat("a1", 40)}
	for _, pw := range bad {
		if ValidatePasswordPolicy(pw) == nil {
			t.Errorf("%q debería rechazarse", pw)
		}
	}
	if err := ValidatePasswordPolicy("Investigacion2026"); err != nil {
		t.Errorf("contraseña válida rechazada: %v", err)
	}
	if err := ValidatePasswordPolicy(RandomPassword()); err != nil {
		t.Errorf("RandomPassword no cumple la política: %v", err)
	}
}

func TestTokensAreHashed(t *testing.T) {
	tok, hash := newToken()
	if tok == "" || hash == tok || hashToken(tok) != hash {
		t.Fatal("el token debe almacenarse solo como hash")
	}
	tok2, _ := newToken()
	if tok == tok2 {
		t.Fatal("los tokens deben ser aleatorios")
	}
}

func TestTokenFromPrefersBearer(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/x", nil)
	r.Header.Set("Authorization", "Bearer abc")
	r.Header.Set("Cookie", CookieName+"=cookie")
	if tok, viaCookie := tokenFrom(r); tok != "abc" || viaCookie {
		t.Fatalf("debe usar el Bearer: %q %v", tok, viaCookie)
	}
	r = httptest.NewRequest("GET", "/api/x", nil)
	r.Header.Set("Cookie", CookieName+"=cookie")
	if tok, viaCookie := tokenFrom(r); tok != "cookie" || !viaCookie {
		t.Fatalf("debe usar la cookie: %q %v", tok, viaCookie)
	}
}
