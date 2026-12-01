package handler

import (
	"testing"

	"github.com/gin-gonic/gin/binding"
)

func TestUpdateUserRequestRequiresStatus(t *testing.T) {
	t.Parallel()

	enabled := int16(1)
	if err := binding.Validator.ValidateStruct(&updateUserRequest{Status: &enabled}); err != nil {
		t.Fatalf("status=1 should be valid: %v", err)
	}

	disabled := int16(0)
	if err := binding.Validator.ValidateStruct(&updateUserRequest{Status: &disabled}); err != nil {
		t.Fatalf("status=0 should be valid: %v", err)
	}

	if err := binding.Validator.ValidateStruct(&updateUserRequest{}); err == nil {
		t.Error("missing status must be rejected")
	}

	invalid := int16(2)
	if err := binding.Validator.ValidateStruct(&updateUserRequest{Status: &invalid}); err == nil {
		t.Error("status=2 must be rejected")
	}
}
