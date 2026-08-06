package resources

import (
	"fmt"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
)

// RequireVersion reports whether the connected TrueNAS is new enough to manage
// resourceType, appending an actionable diagnostic when it is not.
//
// Gating is PER RESOURCE, never provider-wide. A survey of bpg/proxmox,
// gitlab, kubernetes, vault, keycloak, vsphere and artifactory found that no
// mature provider hard-fails at connect time on backend version — bpg/proxmox
// documents a "7.x not supported" floor with no code behind it at all. Failing
// the whole provider would mean that adding one 25.10-only resource breaks
// every unrelated resource against a 25.04 server, which is a far worse outcome
// than the one resource refusing to plan.
//
// So a resource that needs a newer server calls this from its own Create and
// Update, and everything else keeps working. Read and Delete deliberately do
// NOT gate: state for such a resource can only exist if it was created against
// a server that supported it, and blocking Delete would strand it in state with
// no way to remove it.
//
// The shape follows Vault's MountCreateContextWrapper — the check lives at the
// operation boundary rather than in a central registry, so the requirement sits
// next to the code that actually depends on it and cannot drift from it.
func RequireVersion(diags *diag.Diagnostics, detected truenas.Version, resourceType string, major, minor int) bool {
	if detected.AtLeast(major, minor) {
		return true
	}

	// An undetected version is reported separately. Saying "requires 25.10, got
	// 0.0" invites the reader to conclude their server is ancient, when in fact
	// the provider never learned what it is.
	if detected.IsZero() {
		diags.AddError(
			fmt.Sprintf("Cannot Determine TrueNAS Version for %s", resourceType),
			fmt.Sprintf("%s requires TrueNAS %d.%02d or later, but the provider could not "+
				"detect the server version. Set truenas_version on the provider to state it "+
				"explicitly.", resourceType, major, minor),
		)
		return false
	}

	diags.AddError(
		fmt.Sprintf("%s Requires TrueNAS %d.%02d or Later", resourceType, major, minor),
		fmt.Sprintf("The server reports %s. %s cannot be managed on this version; "+
			"other resources are unaffected. Upgrade the server, or remove this "+
			"resource from the configuration.", versionLabel(detected), resourceType),
	)
	return false
}

// versionLabel renders a version for an error message, preferring the raw
// string the server actually sent so an operator can match it against what
// the UI shows.
func versionLabel(v truenas.Version) string {
	if v.Raw != "" {
		return v.Raw
	}
	return fmt.Sprintf("%d.%02d.%d", v.Major, v.Minor, v.Patch)
}
