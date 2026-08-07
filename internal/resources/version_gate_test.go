package resources

import (
	"strings"
	"testing"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

func v(major, minor, patch int, raw string) truenas.Version {
	return truenas.Version{Major: major, Minor: minor, Patch: patch, Raw: raw}
}

func TestRequireVersion_Allows(t *testing.T) {
	tests := []struct {
		name     string
		detected truenas.Version
		major    int
		minor    int
	}{
		{"exact match", v(25, 10, 0, "TrueNAS-25.10.0"), 25, 10},
		{"later patch", v(25, 10, 5, "TrueNAS-25.10.5"), 25, 10},
		{"later minor", v(25, 10, 0, "TrueNAS-25.10.0"), 25, 4},
		{"later major", v(26, 4, 0, "TrueNAS-26.04.0"), 25, 10},
		// TrueNAS minors are calendar months, so a naive numeric compare that
		// treats "04" as 4 and "10" as 10 must still order 25.04 before 25.10.
		{"25.04 satisfies a 25.04 floor", v(25, 4, 1, "TrueNAS-25.04.1"), 25, 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diags diag.Diagnostics
			if ok := RequireVersion(&diags, tt.detected, "truenas_sharing_smb", tt.major, tt.minor); !ok {
				t.Errorf("RequireVersion = false, want true")
			}
			if diags.HasError() {
				t.Errorf("unexpected diagnostics: %v", diags.Errors())
			}
		})
	}
}

// The case the whole design exists for: production runs 25.04.1, and a
// 25.10-only resource must refuse without taking anything else down.
func TestRequireVersion_RefusesOlder(t *testing.T) {
	var diags diag.Diagnostics
	ok := RequireVersion(&diags, v(25, 4, 1, "TrueNAS-SCALE-25.04.1"), "truenas_sharing_smb", 25, 10)

	if ok {
		t.Fatal("RequireVersion = true, want false for 25.04 against a 25.10 floor")
	}
	if !diags.HasError() {
		t.Fatal("expected an error diagnostic")
	}

	e := diags.Errors()[0]
	if !strings.Contains(e.Summary(), "truenas_sharing_smb") {
		t.Errorf("summary should name the resource, got %q", e.Summary())
	}
	// "25.10" not "25.1" — the minor is a calendar month and must render
	// zero-padded, or the message tells the operator to install a version
	// that does not exist.
	if !strings.Contains(e.Summary(), "25.10") {
		t.Errorf("summary should state the required version as 25.10, got %q", e.Summary())
	}
	if !strings.Contains(e.Detail(), "TrueNAS-SCALE-25.04.1") {
		t.Errorf("detail should quote the raw server version, got %q", e.Detail())
	}
	// The operator must be told the blast radius is one resource, or they will
	// reasonably assume the provider is broken against their server.
	if !strings.Contains(e.Detail(), "other resources are unaffected") {
		t.Errorf("detail should scope the failure to this resource, got %q", e.Detail())
	}
}

// An undetected version is a different problem from an old one, and pointing
// the operator at an upgrade would send them the wrong way.
func TestRequireVersion_UndetectedIsItsOwnError(t *testing.T) {
	var diags diag.Diagnostics
	ok := RequireVersion(&diags, truenas.Version{}, "truenas_sharing_smb", 25, 10)

	if ok {
		t.Fatal("RequireVersion = true, want false for an undetected version")
	}
	e := diags.Errors()[0]
	if !strings.Contains(e.Summary(), "Cannot Determine") {
		t.Errorf("summary should say the version is unknown, got %q", e.Summary())
	}
	if !strings.Contains(e.Detail(), "truenas_version") {
		t.Errorf("detail should point at the truenas_version override, got %q", e.Detail())
	}
	if strings.Contains(e.Detail(), "Upgrade the server") {
		t.Error("an undetected version must not be reported as an outdated one")
	}
}

// A zero version would otherwise render as "0.00.0", which reads as a real
// server running something ancient.
func TestVersionLabel(t *testing.T) {
	if got := versionLabel(v(25, 4, 1, "TrueNAS-SCALE-25.04.1")); got != "TrueNAS-SCALE-25.04.1" {
		t.Errorf("versionLabel = %q, want the raw string", got)
	}
	if got := versionLabel(v(25, 10, 5, "")); got != "25.10.5" {
		t.Errorf("versionLabel = %q, want a reconstructed 25.10.5 when raw is empty", got)
	}
}

// Every diagnostic must be an error, never a warning. A warning would let a
// plan proceed to apply against a server that cannot serve the request, and
// the failure would surface as an opaque middleware error instead.
func TestRequireVersion_FailsHardNotSoft(t *testing.T) {
	var diags diag.Diagnostics
	RequireVersion(&diags, v(24, 10, 0, "TrueNAS-24.10.0"), "truenas_sharing_smb", 25, 10)

	if diags.WarningsCount() != 0 {
		t.Errorf("expected no warnings, got %d", diags.WarningsCount())
	}
	if diags.ErrorsCount() != 1 {
		t.Errorf("expected exactly 1 error, got %d", diags.ErrorsCount())
	}
}
