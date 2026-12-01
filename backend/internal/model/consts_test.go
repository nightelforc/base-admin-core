package model

import "testing"

func TestIsValidPermissionCode(t *testing.T) {
	t.Parallel()

	valid := []string{
		"system:user:list",
		"system:user:reset-password",
		"system:log:export",
		"a:b:list",
	}
	for _, code := range valid {
		if !IsValidPermissionCode(code) {
			t.Errorf("IsValidPermissionCode(%q) = false, want true", code)
		}
	}

	invalid := []string{
		"",
		"system:user",
		"system::list",
		"System:user:list",
		"system:user:list:extra",
		"system:user:list ",
		"system:user_list:list",
		"1system:user:list",
	}
	for _, code := range invalid {
		if IsValidPermissionCode(code) {
			t.Errorf("IsValidPermissionCode(%q) = true, want false", code)
		}
	}
}

func TestPermissionAction(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"system:user:list":           PermActionList,
		"system:user:reset-password": PermActionResetPassword,
		"system:log:export":          PermActionExport,
		"system:role:assign":         PermActionAssign,
		"system:role:copy":           PermActionCopy,
	}
	for code, want := range cases {
		if got := PermissionAction(code); got != want {
			t.Errorf("PermissionAction(%q) = %q, want %q", code, got, want)
		}
	}

	for _, action := range []string{
		PermActionList, PermActionCreate, PermActionUpdate, PermActionDelete,
		PermActionExport, PermActionImport, PermActionAssign, PermActionCopy,
		PermActionResetPassword,
	} {
		if !IsValidPermissionAction(action) {
			t.Errorf("IsValidPermissionAction(%q) = false, want true", action)
		}
	}
	for _, action := range []string{"view", "read", "update-password", ""} {
		if IsValidPermissionAction(action) {
			t.Errorf("IsValidPermissionAction(%q) = true, want false", action)
		}
	}
}
