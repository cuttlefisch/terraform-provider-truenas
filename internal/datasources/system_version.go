package datasources

import (
	"context"
	"fmt"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &SystemVersionDataSource{}
var _ datasource.DataSourceWithConfigure = &SystemVersionDataSource{}

// SystemVersionDataSource exposes the TrueNAS version the provider resolved.
type SystemVersionDataSource struct {
	services *services.TrueNASServices
}

// SystemVersionDataSourceModel describes the data source data model.
type SystemVersionDataSourceModel struct {
	ID         types.String `tfsdk:"id"`
	Raw        types.String `tfsdk:"raw"`
	Major      types.Int64  `tfsdk:"major"`
	Minor      types.Int64  `tfsdk:"minor"`
	Patch      types.Int64  `tfsdk:"patch"`
	Build      types.Int64  `tfsdk:"build"`
	Flavor     types.String `tfsdk:"flavor"`
	IsOverride types.Bool   `tfsdk:"is_override"`
}

// NewSystemVersionDataSource creates a new SystemVersionDataSource.
func NewSystemVersionDataSource() datasource.DataSource {
	return &SystemVersionDataSource{}
}

func (d *SystemVersionDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_system_version"
}

func (d *SystemVersionDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reports the TrueNAS version the provider resolved at configure time. " +
			"Useful for writing version-conditional configuration, and for confirming what " +
			"the provider believes it is talking to when a truenas_version override is set.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Always \"version\". Terraform requires data sources to carry an id.",
				Computed:    true,
			},
			"raw": schema.StringAttribute{
				Description: "The version string as reported by the server, e.g. \"TrueNAS-SCALE-25.04.1\". " +
					"Empty when the version was not detected.",
				Computed: true,
			},
			"major": schema.Int64Attribute{
				Description: "Major version, e.g. 25.",
				Computed:    true,
			},
			"minor": schema.Int64Attribute{
				Description: "Minor version, e.g. 10. Note TrueNAS minors are calendar months, " +
					"so 25.04 precedes 25.10.",
				Computed: true,
			},
			"patch": schema.Int64Attribute{
				Description: "Patch version.",
				Computed:    true,
			},
			"build": schema.Int64Attribute{
				Description: "Build number, or 0 when the version carries no build component.",
				Computed:    true,
			},
			"flavor": schema.StringAttribute{
				Description: "Edition: \"SCALE\", \"COMMUNITY\", or empty when not identifiable.",
				Computed:    true,
			},
			"is_override": schema.BoolAttribute{
				Description: "True when this version came from the provider's truenas_version " +
					"attribute rather than from the server.",
				Computed: true,
			},
		},
	}
}

func (d *SystemVersionDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *SystemVersionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data SystemVersionDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// No API call: the version was resolved once at Configure time and cached.
	// Calling system.version here would re-derive the same answer per refresh
	// and would ignore a truenas_version override, reporting something
	// different from what the provider is actually acting on.
	v := d.services.Version

	data.ID = types.StringValue("version")
	data.Raw = types.StringValue(v.Raw)
	data.Major = types.Int64Value(int64(v.Major))
	data.Minor = types.Int64Value(int64(v.Minor))
	data.Patch = types.Int64Value(int64(v.Patch))
	data.Build = types.Int64Value(int64(v.Build))
	data.Flavor = types.StringValue(string(v.Flavor))
	data.IsOverride = types.BoolValue(d.services.VersionIsOverride)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
