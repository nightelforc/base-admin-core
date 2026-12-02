package service

import (
	"reflect"
	"testing"

	"github.com/nightelforc/base-admin-core/backend/internal/model"
)

func TestActorCan(t *testing.T) {
	t.Parallel()

	super := Actor{SuperAdmin: true}
	if !super.Can("anything:at:all") {
		t.Error("super admin must pass every permission check")
	}

	reader := Actor{Permissions: []string{model.PermUserList}}
	if !reader.Can(model.PermUserList) {
		t.Error("actor with the code must pass")
	}
	if reader.Can(model.PermUserDelete) {
		t.Error("actor without the code must fail")
	}
}

func TestActorMissingPermissions(t *testing.T) {
	t.Parallel()

	actor := Actor{Permissions: []string{model.PermUserList, model.PermRoleList}}

	if missing := actor.MissingPermissions([]string{
		model.PermRoleList, model.PermUserList, model.PermRoleList, "",
	}); len(missing) != 0 {
		t.Errorf("MissingPermissions = %v, want none", missing)
	}

	got := actor.MissingPermissions([]string{
		model.PermUserCreate, model.PermUserList, model.PermRoleDelete, model.PermUserCreate,
	})
	want := []string{model.PermUserCreate, model.PermRoleDelete}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MissingPermissions = %v, want %v (dedup, first-seen order)", got, want)
	}

	super := Actor{SuperAdmin: true}
	if missing := super.MissingPermissions([]string{model.PermRoleDelete}); len(missing) != 0 {
		t.Errorf("super admin MissingPermissions = %v, want none", missing)
	}
}
