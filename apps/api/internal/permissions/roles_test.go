package permissions

import "testing"

func TestCanManageOperations(t *testing.T) {
	for _, tc := range []struct {
		role    string
		allowed bool
	}{{"ADMIN", true}, {"MANAGER", true}, {"MEMBER", false}, {"", false}, {"OWNER", false}} {
		if got := CanManageOperations(tc.role); got != tc.allowed {
			t.Errorf("role %q: got %v, want %v", tc.role, got, tc.allowed)
		}
	}
}
