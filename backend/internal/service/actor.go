package service

import "strings"

// Actor is the identity of the caller for use cases that enforce
// authorisation rules (escalation, self-protection, super admin short-circuit).
//
// Handlers build it from middleware.Principal so the service layer never depends
// on HTTP types.
type Actor struct {
	UserID      int64
	SuperAdmin  bool
	Permissions []string
}

// Can reports whether the actor holds code. super_admin holds every code.
func (a Actor) Can(code string) bool {
	if a.SuperAdmin {
		return true
	}
	for _, held := range a.Permissions {
		if held == code {
			return true
		}
	}
	return false
}

// MissingPermissions returns the distinct non-empty codes the actor does not
// hold, in first-seen order. Escalation checks use it to explain a refusal.
func (a Actor) MissingPermissions(codes []string) []string {
	missing := make([]string, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		if !a.Can(code) {
			missing = append(missing, code)
		}
	}
	return missing
}
