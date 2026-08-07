package datasources

import (
	"context"
	"fmt"
	"strconv"

	truenas "github.com/deevus/truenas-go"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SharingNFSDataSource{}
var _ datasource.DataSourceWithConfigure = &SharingNFSDataSource{}

// SharingNFSDataSource looks up an existing NFS export.
type SharingNFSDataSource struct {
	services *services.TrueNASServices
}

// SharingNFSDataSourceModel describes the data source data model.
//
// Lookup is by id or by path; exactly one must be set. Path is the ergonomic
// key — a practitioner adopting an existing export knows the path they share,
// not the numeric id the middleware assigned it.
type SharingNFSDataSourceModel struct {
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

// NewSharingNFSDataSource creates a new SharingNFSDataSource.
func NewSharingNFSDataSource() datasource.DataSource {
	return &SharingNFSDataSource{}
}

func (d *SharingNFSDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_sharing_nfs"
}

func (d *SharingNFSDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Looks up an existing NFS export by ID or by exported path.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "NFS export ID. Set this or `path`, not both.",
				Optional:    true,
				Computed:    true,
			},
			"path": schema.StringAttribute{
				Description: "Exported filesystem path. Set this or `id`, not both.",
				Optional:    true,
				Computed:    true,
			},
			"comment":          schema.StringAttribute{Description: "Free-text description.", Computed: true},
			"aliases":          schema.ListAttribute{Description: "Alternate paths.", ElementType: types.StringType, Computed: true},
			"networks":         schema.ListAttribute{Description: "Permitted networks, in CIDR form.", ElementType: types.StringType, Computed: true},
			"hosts":            schema.ListAttribute{Description: "Permitted hosts.", ElementType: types.StringType, Computed: true},
			"security":         schema.ListAttribute{Description: "Security flavours.", ElementType: types.StringType, Computed: true},
			"read_only":        schema.BoolAttribute{Description: "Whether the export is read-only.", Computed: true},
			"enabled":          schema.BoolAttribute{Description: "Whether the export is enabled.", Computed: true},
			"expose_snapshots": schema.BoolAttribute{Description: "Whether snapshots are exposed.", Computed: true},
			"maproot_user":     schema.StringAttribute{Description: "Root user mapping, null when unset.", Computed: true},
			"maproot_group":    schema.StringAttribute{Description: "Root group mapping, null when unset.", Computed: true},
			"mapall_user":      schema.StringAttribute{Description: "All-user mapping, null when unset.", Computed: true},
			"mapall_group":     schema.StringAttribute{Description: "All-group mapping, null when unset.", Computed: true},
			"locked":           schema.BoolAttribute{Description: "Whether the dataset is locked by encryption.", Computed: true},
		},
	}
}

func (d *SharingNFSDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	svc, ok := req.ProviderData.(*services.TrueNASServices)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *services.TrueNASServices, got: %T.", req.ProviderData))
		return
	}
	d.services = svc
}

func (d *SharingNFSDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data SharingNFSDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	hasID := !data.ID.IsNull() && !data.ID.IsUnknown()
	hasPath := !data.Path.IsNull() && !data.Path.IsUnknown()

	switch {
	case hasID && hasPath:
		resp.Diagnostics.AddError("Ambiguous NFS export lookup",
			"Set either id or path, not both — if they disagree there is no correct answer.")
		return
	case !hasID && !hasPath:
		resp.Diagnostics.AddError("No NFS export lookup key",
			"Set either id or path to identify the export.")
		return
	}

	var found *truenas.SharingNFS
	if hasID {
		id, err := strconv.ParseInt(data.ID.ValueString(), 10, 64)
		if err != nil {
			resp.Diagnostics.AddError("Invalid ID",
				fmt.Sprintf("Unable to parse NFS export ID %q: %s", data.ID.ValueString(), err.Error()))
			return
		}
		share, err := d.services.SharingNFS.Get(ctx, id)
		if err != nil {
			resp.Diagnostics.AddError("Unable to Read NFS Export",
				fmt.Sprintf("Unable to read NFS export %d: %s", id, err.Error()))
			return
		}
		if share == nil {
			resp.Diagnostics.AddError("NFS Export Not Found",
				fmt.Sprintf("No NFS export with ID %d.", id))
			return
		}
		found = share
	} else {
		shares, err := d.services.SharingNFS.List(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Unable to List NFS Exports", err.Error())
			return
		}
		wanted := data.Path.ValueString()
		for i := range shares {
			if shares[i].Path != wanted {
				continue
			}
			if found != nil {
				// TrueNAS permits more than one export of the same path with
				// different host restrictions. Returning an arbitrary one would
				// be a silently wrong answer, so refuse and say why.
				resp.Diagnostics.AddError("Ambiguous NFS export path",
					fmt.Sprintf("More than one NFS export shares the path %q. Look it up by id instead.", wanted))
				return
			}
			found = &shares[i]
		}
		if found == nil {
			resp.Diagnostics.AddError("NFS Export Not Found",
				fmt.Sprintf("No NFS export for path %q.", wanted))
			return
		}
	}

	resp.Diagnostics.Append(mapSharingNFSToDataSourceModel(ctx, found, &data)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// mapSharingNFSToDataSourceModel writes a client object into the data source
// model. Kept separate from the resource's mapper on purpose: a data source
// always reports what the server holds, whereas the resource must preserve the
// practitioner's null-versus-empty intent across a refresh.
func mapSharingNFSToDataSourceModel(ctx context.Context, share *truenas.SharingNFS, data *SharingNFSDataSourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	data.ID = types.StringValue(strconv.FormatInt(share.ID, 10))
	data.Path = types.StringValue(share.Path)
	data.Comment = types.StringValue(share.Comment)
	data.ReadOnly = types.BoolValue(share.ReadOnly)
	data.Enabled = types.BoolValue(share.Enabled)
	data.ExposeSnapshots = types.BoolValue(share.ExposeSnapshots)
	data.Locked = types.BoolValue(share.Locked)

	// null stays null rather than becoming "", so a practitioner can tell an
	// unmapped export from one mapped to an empty name.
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
		list, d := types.ListValueFrom(ctx, types.StringType, nonNilStrings(l.src))
		diags.Append(d...)
		*l.dst = list
	}

	return diags
}

// nullableString maps the client's *string to a Terraform attribute,
// preserving nil as null.
func nullableString(s *string) types.String {
	if s == nil {
		return types.StringNull()
	}
	return types.StringValue(*s)
}

// nonNilStrings keeps a Computed list attribute as [] rather than null, which
// is what a data source consumer expects to be able to range over.
func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
