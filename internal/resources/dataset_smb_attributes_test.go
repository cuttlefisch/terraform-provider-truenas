package resources

import (
	"context"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// --- schema shape -------------------------------------------------------------

// Which plan modifier each attribute carries is dictated by the API, not by
// taste: pool.dataset.update accepts acltype and aclmode and rejects
// casesensitivity and share_type. Getting this backwards means either offering
// an update the server will refuse, or destroying a dataset for a change that
// could have been applied in place.
func TestDatasetResource_SMBAttributes_Schema(t *testing.T) {
	s := getDatasetResourceSchema(t)

	for _, name := range []string{"acltype", "aclmode", "casesensitivity", "share_type"} {
		attr, ok := s.Schema.Attributes[name]
		if !ok {
			t.Fatalf("missing %q attribute", name)
		}
		if !attr.IsOptional() {
			t.Errorf("%q must be optional", name)
		}
		if !attr.IsComputed() {
			t.Errorf("%q must be computed so that removing it from config keeps the prior value", name)
		}
	}
}

// A mutable property must not force replacement. Destroying a dataset to
// change something pool.dataset.update accepts would be gratuitous data loss.
func TestDatasetResource_MutableACLFields_DoNotForceReplacement(t *testing.T) {
	for _, name := range []string{"acltype", "aclmode"} {
		t.Run(name, func(t *testing.T) {
			plan := planForDatasetAttrChange(t, name, "OFF", "NFSV4")
			if plan.RequiresReplace {
				t.Errorf("%q forced replacement; pool.dataset.update accepts it", name)
			}
		})
	}
}

// casesensitivity is create-only AND readable, so a plain RequiresReplace is
// correct: the state value it compares against is real.
func TestDatasetResource_CaseSensitivity_ForcesReplacement(t *testing.T) {
	plan := planForDatasetAttrChange(t, "casesensitivity", "SENSITIVE", "INSENSITIVE")
	if !plan.RequiresReplace {
		t.Error("casesensitivity did not force replacement; pool.dataset.update rejects it, " +
			"so an in-place update would fail at apply")
	}
}

func TestDatasetResource_ShareType_ForcesReplacementWhenKnown(t *testing.T) {
	plan := planForDatasetAttrChange(t, "share_type", "GENERIC", "SMB")
	if !plan.RequiresReplace {
		t.Error("share_type did not force replacement from a known prior value")
	}
}

// The case this plan modifier exists for. share_type is write-only, so an
// imported dataset always arrives with it null. Under a plain RequiresReplace,
// adding share_type to an imported dataset's config would read as null -> SMB
// and plan a DESTROY. Importing a dataset in order to manage it must never be
// the thing that destroys it.
func TestDatasetResource_ShareType_DoesNotForceReplacementFromNull(t *testing.T) {
	plan := planForDatasetAttrChange(t, "share_type", nil, "SMB")
	if plan.RequiresReplace {
		t.Error("share_type forced replacement from a null prior value — this destroys " +
			"a freshly imported dataset the first time share_type is configured")
	}
}

func TestDatasetResource_ShareType_NoReplacementWhenUnchanged(t *testing.T) {
	plan := planForDatasetAttrChange(t, "share_type", "SMB", "SMB")
	if plan.RequiresReplace {
		t.Error("share_type forced replacement despite no change")
	}
}

// planForDatasetAttrChange runs the named attribute's plan modifiers for a
// state -> plan transition and returns the response.
func planForDatasetAttrChange(t *testing.T, attrName string, stateVal, planVal any) planmodifier.StringResponse {
	t.Helper()

	s := getDatasetResourceSchema(t)
	attr, ok := s.Schema.Attributes[attrName].(schema.StringAttribute)
	if !ok {
		t.Fatalf("%q is not a StringAttribute", attrName)
	}

	// State and Plan must carry real objects. RequiresReplace short-circuits
	// when State.Raw is null (that means a create) or Plan.Raw is null (a
	// destroy), so a request without them silently exercises nothing.
	stateRaw := newDatasetValue(map[string]tftypes.Value{
		"id":     tftypes.NewValue(tftypes.String, "tank/ds"),
		attrName: tftypes.NewValue(tftypes.String, stateVal),
	})
	planRaw := newDatasetValue(map[string]tftypes.Value{
		"id":     tftypes.NewValue(tftypes.String, "tank/ds"),
		attrName: tftypes.NewValue(tftypes.String, planVal),
	})

	req := planmodifier.StringRequest{
		Path:        path.Root(attrName),
		State:       tfsdk.State{Schema: s.Schema, Raw: stateRaw},
		Plan:        tfsdk.Plan{Schema: s.Schema, Raw: planRaw},
		StateValue:  stringOrNull(stateVal),
		PlanValue:   stringOrNull(planVal),
		ConfigValue: stringOrNull(planVal),
	}
	resp := planmodifier.StringResponse{PlanValue: req.PlanValue}

	for _, m := range attr.PlanModifiers {
		// UseStateForUnknown only acts on unknown values and is not what these
		// tests are about; running it is harmless.
		m.PlanModifyString(context.Background(), req, &resp)
	}
	return resp
}

func stringOrNull(v any) types.String {
	if v == nil {
		return types.StringNull()
	}
	return types.StringValue(v.(string))
}

// --- create ------------------------------------------------------------------

// All four are settable at create; this is the only chance to set the two
// immutable ones.
func TestDatasetResource_Create_SendsAllFourSMBFields(t *testing.T) {
	var captured truenas.CreateDatasetOpts
	r := &DatasetResource{BaseResource: BaseResource{services: &services.TrueNASServices{
		Dataset: &truenas.MockDatasetService{
			CreateDatasetFunc: func(_ context.Context, opts truenas.CreateDatasetOpts) (*truenas.Dataset, error) {
				captured = opts
				return &truenas.Dataset{
					ID: "tank/smb", Mountpoint: "/mnt/tank/smb",
					ACLType: "NFSV4", ACLMode: "RESTRICTED", CaseSensitivity: "INSENSITIVE",
				}, nil
			},
		}}}}

	s := getDatasetResourceSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: newDatasetValue(map[string]tftypes.Value{
			"pool":            tftypes.NewValue(tftypes.String, "tank"),
			"path":            tftypes.NewValue(tftypes.String, "smb"),
			"acltype":         tftypes.NewValue(tftypes.String, "NFSV4"),
			"aclmode":         tftypes.NewValue(tftypes.String, "RESTRICTED"),
			"casesensitivity": tftypes.NewValue(tftypes.String, "INSENSITIVE"),
			"share_type":      tftypes.NewValue(tftypes.String, "SMB"),
		})},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	for name, got := range map[string]string{
		"ACLType":         captured.ACLType,
		"ACLMode":         captured.ACLMode,
		"CaseSensitivity": captured.CaseSensitivity,
		"ShareType":       captured.ShareType,
	} {
		if got == "" {
			t.Errorf("%s was not sent to the API", name)
		}
	}
	if captured.ShareType != "SMB" {
		t.Errorf("ShareType = %q, want SMB", captured.ShareType)
	}
}

// An unset field must be omitted, not sent as "". The API treats an empty
// string as an invalid enum, so sending one turns "use the server default"
// into a create failure.
func TestDatasetResource_Create_OmitsUnsetSMBFields(t *testing.T) {
	var captured truenas.CreateDatasetOpts
	r := &DatasetResource{BaseResource: BaseResource{services: &services.TrueNASServices{
		Dataset: &truenas.MockDatasetService{
			CreateDatasetFunc: func(_ context.Context, opts truenas.CreateDatasetOpts) (*truenas.Dataset, error) {
				captured = opts
				return &truenas.Dataset{ID: "tank/plain", Mountpoint: "/mnt/tank/plain"}, nil
			},
		}}}}

	s := getDatasetResourceSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: newDatasetValue(map[string]tftypes.Value{
			"pool": tftypes.NewValue(tftypes.String, "tank"),
			"path": tftypes.NewValue(tftypes.String, "plain"),
		})},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	for name, got := range map[string]string{
		"ACLType":         captured.ACLType,
		"ACLMode":         captured.ACLMode,
		"CaseSensitivity": captured.CaseSensitivity,
		"ShareType":       captured.ShareType,
	} {
		if got != "" {
			t.Errorf("%s = %q for an unset attribute; it must be omitted", name, got)
		}
	}
}

// --- read --------------------------------------------------------------------

// The three readable properties round-trip; share_type does not exist on the
// wire and must survive a refresh untouched. Blanking it would show a diff on
// every plan and, with RequiresReplace, propose destroying the dataset.
func TestDatasetResource_Read_PreservesShareTypeAndRefreshesTheRest(t *testing.T) {
	data := DatasetResourceModel{
		ID:              types.StringValue("tank/smb"),
		ShareType:       types.StringValue("SMB"),
		ACLType:         types.StringValue("stale"),
		ACLMode:         types.StringValue("stale"),
		CaseSensitivity: types.StringValue("stale"),
	}

	mapDatasetToModel(&truenas.Dataset{
		ID: "tank/smb", Mountpoint: "/mnt/tank/smb",
		ACLType: "NFSV4", ACLMode: "RESTRICTED", CaseSensitivity: "INSENSITIVE",
	}, &data)

	if data.ShareType.ValueString() != "SMB" {
		t.Errorf("share_type = %q after refresh; it is write-only and must be preserved",
			data.ShareType.ValueString())
	}
	for name, got := range map[string]string{
		"acltype":         data.ACLType.ValueString(),
		"aclmode":         data.ACLMode.ValueString(),
		"casesensitivity": data.CaseSensitivity.ValueString(),
	} {
		if got == "stale" {
			t.Errorf("%s was not refreshed from the API", name)
		}
	}
}

// --- update ------------------------------------------------------------------

// Only acltype and aclmode may reach update. The other two carry
// RequiresReplace, so a change produces a new dataset instead — but if that
// ever regressed, sending them would make the server reject the whole update.
func TestDatasetResource_Update_SendsOnlyMutableACLFields(t *testing.T) {
	var captured truenas.UpdateDatasetOpts
	r := &DatasetResource{BaseResource: BaseResource{services: &services.TrueNASServices{
		Dataset: &truenas.MockDatasetService{
			UpdateDatasetFunc: func(_ context.Context, _ string, opts truenas.UpdateDatasetOpts) (*truenas.Dataset, error) {
				captured = opts
				return &truenas.Dataset{
					ID: "tank/smb", Mountpoint: "/mnt/tank/smb",
					ACLType: "POSIX", ACLMode: "PASSTHROUGH", CaseSensitivity: "INSENSITIVE",
				}, nil
			},
			GetDatasetFunc: func(context.Context, string) (*truenas.Dataset, error) {
				return &truenas.Dataset{
					ID: "tank/smb", Mountpoint: "/mnt/tank/smb",
					ACLType: "POSIX", ACLMode: "PASSTHROUGH", CaseSensitivity: "INSENSITIVE",
				}, nil
			},
		}}}}

	s := getDatasetResourceSchema(t)
	state := newDatasetValue(map[string]tftypes.Value{
		"id":              tftypes.NewValue(tftypes.String, "tank/smb"),
		"pool":            tftypes.NewValue(tftypes.String, "tank"),
		"path":            tftypes.NewValue(tftypes.String, "smb"),
		"mount_path":      tftypes.NewValue(tftypes.String, "/mnt/tank/smb"),
		"acltype":         tftypes.NewValue(tftypes.String, "NFSV4"),
		"aclmode":         tftypes.NewValue(tftypes.String, "RESTRICTED"),
		"casesensitivity": tftypes.NewValue(tftypes.String, "INSENSITIVE"),
		"share_type":      tftypes.NewValue(tftypes.String, "SMB"),
	})
	plan := newDatasetValue(map[string]tftypes.Value{
		"id":              tftypes.NewValue(tftypes.String, "tank/smb"),
		"pool":            tftypes.NewValue(tftypes.String, "tank"),
		"path":            tftypes.NewValue(tftypes.String, "smb"),
		"mount_path":      tftypes.NewValue(tftypes.String, "/mnt/tank/smb"),
		"acltype":         tftypes.NewValue(tftypes.String, "POSIX"),
		"aclmode":         tftypes.NewValue(tftypes.String, "PASSTHROUGH"),
		"casesensitivity": tftypes.NewValue(tftypes.String, "INSENSITIVE"),
		"share_type":      tftypes.NewValue(tftypes.String, "SMB"),
	})

	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s.Schema, Raw: state}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s.Schema, Raw: plan},
		State: tfsdk.State{Schema: s.Schema, Raw: state},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	if captured.ACLType != "POSIX" {
		t.Errorf("ACLType = %q, want POSIX", captured.ACLType)
	}
	if captured.ACLMode != "PASSTHROUGH" {
		t.Errorf("ACLMode = %q, want PASSTHROUGH", captured.ACLMode)
	}
}
