package antigravity

import (
	"testing"

	"github.com/KogenAI/kogen-executor/executor"
)

func TestDescribeImages(t *testing.T) {
	d := New().Describe()
	if !d.Capabilities.Images {
		t.Errorf("Capabilities.Images got %v, want true", d.Capabilities.Images)
	}
	cases := []struct {
		name string
		role string
	}{
		{name: "shape", role: executor.RoleShape},
		{name: "build", role: executor.RoleBuild},
		{name: "review", role: executor.RoleReview},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc, ok := d.RoleCapabilities[tc.role]
			if !ok {
				t.Fatalf("RoleCapabilities[%q] missing, want present", tc.role)
			}
			if !rc.Images {
				t.Errorf("RoleCapabilities[%q].Images got %v, want true", tc.role, rc.Images)
			}
		})
	}
	rc, ok := d.For(executor.RoleReview)
	if !ok {
		t.Fatalf("For(%q) ok got false, want true", executor.RoleReview)
	}
	if !rc.Images {
		t.Errorf("For(%q).Images got %v, want true", executor.RoleReview, rc.Images)
	}
}
