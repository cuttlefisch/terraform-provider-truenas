package resources

import (
	"context"
	"fmt"
	"strconv"

	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &SharingNFSResource{}
	_ resource.ResourceWithConfigure      = &SharingNFSResource{}
	_ resource.ResourceWithImportState    = &SharingNFSResource{}
	_ resource.ResourceWithValidateConfig = &SharingNFSResource{}
)

// SharingNFSResourceModel describes the resource data model.
//
// The four map* attributes are plain Optional with no Computed default, which
// is deliberate and load-bearing. Giving them a Computed default would make an
// unset attribute indistinguishable from one explicitly set to "", collapsing
// exactly the distinction the client layer models with *string — and producing
// a plan that never converges.
type SharingNFSResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Path            types.String `tfsdk:"path"`
	Comment         types.String `tfsdk:"comment"`
	Aliases         types.List   `tfsdk:"aliases"`
	Networks        types.List   `tfsdk:"networks"`
	Hosts           types.List   `tfsdk:"hosts"`
	Security        types.List   `tfsdk:"security"`
	ReadOnly        types.Bool   `tfsdk:"read_only"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	ExposeSnapshots types.Bool   `tfsdk:"expose_snapshots"`
	MaprootUser     types.String `tfsdk:"maproot_user"`
	MaprootGroup    types.String `tfsdk:"maproot_group"`
	MapallUser      types.String `tfsdk:"mapall_user"`
	MapallGroup     types.String `tfsdk:"mapall_group"`
	Locked          types.Bool   `tfsdk:"locked"`
}

// SharingNFSResource defines the resource implementation.
type SharingNFSResource struct {
	BaseResource
}

// NewSharingNFSResource creates a new SharingNFSResource.
func NewSharingNFSResource() resource.Resource {
	return &SharingNFSResource{}
}

func (r *SharingNFSResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sharing_nfs"
}

func (r *SharingNFSResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an NFS export. The dataset must already exist and be mounted; " +
			"this resource shares a path, it does not create one.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "NFS export ID.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"path": schema.StringAttribute{
				Description: "Filesystem path to export, e.g. /mnt/tank/media.",
				Required:    true,
			},
			"comment": schema.StringAttribute{
				Description: "Free-text description.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
			},
			"aliases": schema.ListAttribute{
				Description: "Alternate paths this export is also reachable at.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"networks": schema.ListAttribute{
				Description: "Networks permitted to access the export, in CIDR form. " +
					"Empty means every network, subject to `hosts`.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"hosts": schema.ListAttribute{
				Description: "Hosts permitted to access the export. " +
					"Empty means every host, subject to `networks`.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"security": schema.ListAttribute{
				Description: "Security flavours, in preference order: SYS, KRB5, KRB5I, KRB5P.",
				ElementType: types.StringType,
				Optional:    true,
			},
			"read_only": schema.BoolAttribute{
				Description: "Export read-only.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"enabled": schema.BoolAttribute{
				Description: "Enable the export.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"expose_snapshots": schema.BoolAttribute{
				Description: "Expose the .zfs/snapshot directory to clients (NFSv4 only).",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},

			// No Computed default on any of the four below: see the note on
			// SharingNFSResourceModel. Unset must stay distinguishable from "".
			"maproot_user": schema.StringAttribute{
				Description: "Map the root user to this user. Conflicts with mapall_user.",
				Optional:    true,
			},
			"maproot_group": schema.StringAttribute{
				Description: "Map the root group to this group. Requires maproot_user.",
				Optional:    true,
			},
			"mapall_user": schema.StringAttribute{
				Description: "Map every user to this user. Conflicts with maproot_user.",
				Optional:    true,
			},
			"mapall_group": schema.StringAttribute{
				Description: "Map every group to this group. Requires mapall_user.",
				Optional:    true,
			},

			"locked": schema.BoolAttribute{
				Description: "Whether the underlying dataset is locked by encryption. Server-owned.",
				Computed:    true,
			},
		},
	}
}

// ValidateConfig rejects combinations the server would reject, at plan time.
//
// A plan-time error is worth more than an apply-time one: it costs nothing to
// produce, it names the attribute rather than surfacing a raw JSON-RPC error,
// and it happens before any other resource in the graph has been touched.
func (r *SharingNFSResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data SharingNFSResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	maproot := !data.MaprootUser.IsNull() || !data.MaprootGroup.IsNull()
	mapall := !data.MapallUser.IsNull() || !data.MapallGroup.IsNull()

	if maproot && mapall {
		resp.Diagnostics.AddError(
			"Conflicting NFS user mapping",
			"maproot_* and mapall_* are mutually exclusive: maproot remaps only root, "+
				"mapall remaps every user. Set one pair or the other, not both.",
		)
	}
	if !data.MaprootGroup.IsNull() && data.MaprootUser.IsNull() {
		resp.Diagnostics.AddError(
			"maproot_group without maproot_user",
			"maproot_group has no effect unless maproot_user is also set.",
		)
	}
	if !data.MapallGroup.IsNull() && data.MapallUser.IsNull() {
		resp.Diagnostics.AddError(
			"mapall_group without mapall_user",
			"mapall_group has no effect unless mapall_user is also set.",
		)
	}

	// An export with neither hosts nor networks is reachable by anything that
	// can route to the server. That is occasionally intended and frequently
	// not, so it warns rather than errors — refusing it would break a
	// legitimate configuration, and staying silent would ship a surprise.
	hostsEmpty := listIsEmpty(ctx, data.Hosts)
	networksEmpty := listIsEmpty(ctx, data.Networks)
	if hostsEmpty && networksEmpty && !data.Path.IsNull() && !data.Path.IsUnknown() {
		resp.Diagnostics.AddWarning(
			"NFS export is unrestricted",
			fmt.Sprintf("%s sets neither hosts nor networks, so any client that can reach "+
				"this server may mount it. Set hosts or networks to restrict access.",
				data.Path.ValueString()),
		)
	}
}

// listIsEmpty reports whether a list attribute is unset or has no elements.
// Unknown lists are treated as non-empty: a value that has not been resolved
// yet must not trigger a warning about what it might turn out to be.
func listIsEmpty(ctx context.Context, l types.List) bool {
	if l.IsUnknown() {
		return false
	}
	if l.IsNull() {
		return true
	}
	return len(l.Elements()) == 0
}

func (r *SharingNFSResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data SharingNFSResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	opts, diags := buildSharingNFSOpts(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	share, err := r.services.SharingNFS.Create(ctx, opts)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create NFS Export",
			fmt.Sprintf("Unable to create NFS export for %s: %s", data.Path.ValueString(), err.Error()))
		return
	}
	if share == nil {
		resp.Diagnostics.AddError("NFS Export Not Found",
			"The NFS export was created but could not be read back.")
		return
	}

	resp.Diagnostics.Append(mapSharingNFSToModel(ctx, share, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SharingNFSResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data SharingNFSResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.ParseInt(data.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid ID",
			fmt.Sprintf("Unable to parse NFS export ID %q: %s", data.ID.ValueString(), err.Error()))
		return
	}

	share, err := r.services.SharingNFS.Get(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read NFS Export",
			fmt.Sprintf("Unable to read NFS export %d: %s", id, err.Error()))
		return
	}
	if share == nil {
		// Deleted out of band. Removing it from state lets the next plan
		// recreate it rather than failing forever.
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(mapSharingNFSToModel(ctx, share, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SharingNFSResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data SharingNFSResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state SharingNFSResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid ID",
			fmt.Sprintf("Unable to parse NFS export ID %q: %s", state.ID.ValueString(), err.Error()))
		return
	}

	opts, diags := buildSharingNFSOpts(ctx, &data)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	share, err := r.services.SharingNFS.Update(ctx, id, opts)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update NFS Export",
			fmt.Sprintf("Unable to update NFS export %d: %s", id, err.Error()))
		return
	}
	if share == nil {
		resp.Diagnostics.AddError("NFS Export Not Found",
			fmt.Sprintf("NFS export %d could not be read back after update.", id))
		return
	}

	data.ID = state.ID
	resp.Diagnostics.Append(mapSharingNFSToModel(ctx, share, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *SharingNFSResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data SharingNFSResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.ParseInt(data.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid ID",
			fmt.Sprintf("Unable to parse NFS export ID %q: %s", data.ID.ValueString(), err.Error()))
		return
	}

	if err := r.services.SharingNFS.Delete(ctx, id); err != nil {
		resp.Diagnostics.AddError("Unable to Delete NFS Export",
			fmt.Sprintf("Unable to delete NFS export %d: %s", id, err.Error()))
	}
}

// buildSharingNFSOpts converts the plan into client options.
//
// A null string attribute becomes a nil *string rather than a pointer to "",
// preserving the unset/empty distinction all the way to the wire.
func buildSharingNFSOpts(ctx context.Context, data *SharingNFSResourceModel) (truenas.CreateSharingNFSOpts, diag.Diagnostics) {
	var diags diag.Diagnostics

	opts := truenas.CreateSharingNFSOpts{
		Path:            data.Path.ValueString(),
		Comment:         data.Comment.ValueString(),
		ReadOnly:        data.ReadOnly.ValueBool(),
		ExposeSnapshots: data.ExposeSnapshots.ValueBool(),
		MaprootUser:     optionalString(data.MaprootUser),
		MaprootGroup:    optionalString(data.MaprootGroup),
		MapallUser:      optionalString(data.MapallUser),
		MapallGroup:     optionalString(data.MapallGroup),
	}

	if !data.Enabled.IsNull() && !data.Enabled.IsUnknown() {
		enabled := data.Enabled.ValueBool()
		opts.Enabled = &enabled
	}

	for _, l := range []struct {
		list types.List
		dst  *[]string
	}{
		{data.Aliases, &opts.Aliases},
		{data.Networks, &opts.Networks},
		{data.Hosts, &opts.Hosts},
		{data.Security, &opts.Security},
	} {
		if l.list.IsNull() || l.list.IsUnknown() {
			continue
		}
		var vals []string
		diags.Append(l.list.ElementsAs(ctx, &vals, false)...)
		*l.dst = vals
	}

	return opts, diags
}

// optionalString maps a Terraform string attribute to *string, with null and
// unknown both meaning "not set".
func optionalString(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

// mapSharingNFSToModel writes a client object back into the Terraform model.
//
// The map* fields round-trip through types.StringNull rather than
// types.StringValue("") when the server reports null, which is what keeps an
// unset attribute from drifting into an explicitly-empty one on refresh.
func mapSharingNFSToModel(ctx context.Context, share *truenas.SharingNFS, data *SharingNFSResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	data.ID = types.StringValue(strconv.FormatInt(share.ID, 10))
	data.Path = types.StringValue(share.Path)
	data.Comment = types.StringValue(share.Comment)
	data.ReadOnly = types.BoolValue(share.ReadOnly)
	data.Enabled = types.BoolValue(share.Enabled)
	data.ExposeSnapshots = types.BoolValue(share.ExposeSnapshots)
	data.Locked = types.BoolValue(share.Locked)

	data.MaprootUser = nullableString(share.MaprootUser)
	data.MaprootGroup = nullableString(share.MaprootGroup)
	data.MapallUser = nullableString(share.MapallUser)
	data.MapallGroup = nullableString(share.MapallGroup)

	for _, l := range []struct {
		src []string
		dst *types.List
	}{
		{share.Aliases, &data.Aliases},
		{share.Networks, &data.Networks},
		{share.Hosts, &data.Hosts},
		{share.Security, &data.Security},
	} {
		// An empty slice from the server maps back to a null list when the
		// configuration left the attribute unset, so an omitted optional list
		// does not show as a diff against []. If the practitioner wrote an
		// explicit empty list, state already holds one and this preserves it.
		if len(l.src) == 0 && l.dst.IsNull() {
			continue
		}
		list, d := types.ListValueFrom(ctx, types.StringType, l.src)
		diags.Append(d...)
		*l.dst = list
	}

	return diags
}

// nullableString maps the client's *string back to a Terraform attribute,
// preserving nil as null rather than flattening it to "".
func nullableString(s *string) types.String {
	if s == nil {
		return types.StringNull()
	}
	return types.StringValue(*s)
}
