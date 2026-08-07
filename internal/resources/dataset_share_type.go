package resources

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

// requiresReplaceIfShareTypeKnown forces replacement when share_type changes,
// but only when the prior state actually holds a value.
//
// share_type is create-only, so a change genuinely does require a new dataset.
// A plain RequiresReplace would be right if state could be trusted — but
// share_type is also WRITE-ONLY: pool.dataset.query never returns it, so an
// imported dataset arrives with share_type null no matter what it was created
// with. Under a plain RequiresReplace, adding share_type to the configuration
// of a freshly imported dataset would read as null -> "SMB" and plan a
// destroy. Importing a dataset in order to manage it must never be the thing
// that destroys it.
//
// So: null prior state means "unknown, not different". The configured value is
// recorded and nothing is destroyed. That is the honest reading — the provider
// cannot tell whether it matches the server, and guessing in the destructive
// direction is the worst of the available guesses.
//
// The cost is that a genuinely wrong share_type on an imported dataset goes
// unnoticed. That is acceptable: share_type only ever acted at creation, and
// its lasting effects live in acltype, aclmode and casesensitivity, all three
// of which ARE read back and will show drift on their own.
func requiresReplaceIfShareTypeKnown() planmodifier.String {
	return stringplanmodifier.RequiresReplaceIf(
		func(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			// No prior value to disagree with — the dataset was imported, or
			// share_type was never set. Record the config and move on.
			if req.StateValue.IsNull() {
				resp.RequiresReplace = false
				return
			}
			resp.RequiresReplace = !req.PlanValue.Equal(req.StateValue)
		},
		"Recreates the dataset when share_type changes from a known value.",
		"Recreates the dataset when `share_type` changes from a known value.",
	)
}
