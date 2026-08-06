package datasources

import (
	"context"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func getSystemVersionSchema(t *testing.T) datasource.SchemaResponse {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	NewSystemVersionDataSource().Schema(context.Background(), datasource.SchemaRequest{}, resp)
	return *resp
}

func systemVersionNullConfig() tftypes.Value {
	return tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"id":          tftypes.String,
		"raw":         tftypes.String,
		"major":       tftypes.Number,
		"minor":       tftypes.Number,
		"patch":       tftypes.Number,
		"build":       tftypes.Number,
		"flavor":      tftypes.String,
		"is_override": tftypes.Bool,
	}}, map[string]tftypes.Value{
		"id":          tftypes.NewValue(tftypes.String, nil),
		"raw":         tftypes.NewValue(tftypes.String, nil),
		"major":       tftypes.NewValue(tftypes.Number, nil),
		"minor":       tftypes.NewValue(tftypes.Number, nil),
		"patch":       tftypes.NewValue(tftypes.Number, nil),
		"build":       tftypes.NewValue(tftypes.Number, nil),
		"flavor":      tftypes.NewValue(tftypes.String, nil),
		"is_override": tftypes.NewValue(tftypes.Bool, nil),
	})
}

func readSystemVersion(t *testing.T, svcs *services.TrueNASServices) SystemVersionDataSourceModel {
	t.Helper()
	d := &SystemVersionDataSource{services: svcs}
	s := getSystemVersionSchema(t)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s.Schema}}
	d.Read(context.Background(), datasource.ReadRequest{
		Config: tfsdk.Config{Schema: s.Schema, Raw: systemVersionNullConfig()},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	var m SystemVersionDataSourceModel
	if diags := resp.State.Get(context.Background(), &m); diags.HasError() {
		t.Fatalf("reading state: %v", diags.Errors())
	}
	return m
}

func TestNewSystemVersionDataSource(t *testing.T) {
	ds := NewSystemVersionDataSource()
	if ds == nil {
		t.Fatal("expected non-nil data source")
	}
	_ = datasource.DataSource(ds)
	_ = datasource.DataSourceWithConfigure(ds.(*SystemVersionDataSource))
}

func TestSystemVersionDataSource_Metadata(t *testing.T) {
	resp := &datasource.MetadataResponse{}
	NewSystemVersionDataSource().Metadata(context.Background(),
		datasource.MetadataRequest{ProviderTypeName: "truenas"}, resp)
	if resp.TypeName != "truenas_system_version" {
		t.Errorf("TypeName = %q, want truenas_system_version", resp.TypeName)
	}
}

func TestSystemVersionDataSource_Schema(t *testing.T) {
	s := getSystemVersionSchema(t)
	if s.Schema.Description == "" {
		t.Error("expected non-empty schema description")
	}
	// All attributes are server state; none is an input.
	for _, name := range []string{"id", "raw", "major", "minor", "patch", "build", "flavor", "is_override"} {
		attr, ok := s.Schema.Attributes[name]
		if !ok {
			t.Fatalf("missing %q attribute", name)
		}
		if !attr.IsComputed() {
			t.Errorf("%q must be computed", name)
		}
		if attr.IsRequired() || attr.IsOptional() {
			t.Errorf("%q must not be settable", name)
		}
	}
}

func TestSystemVersionDataSource_Configure(t *testing.T) {
	t.Run("nil provider data is a no-op", func(t *testing.T) {
		d := &SystemVersionDataSource{}
		resp := &datasource.ConfigureResponse{}
		d.Configure(context.Background(), datasource.ConfigureRequest{}, resp)
		if resp.Diagnostics.HasError() {
			t.Errorf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
		}
	})

	t.Run("wrong type errors", func(t *testing.T) {
		d := &SystemVersionDataSource{}
		resp := &datasource.ConfigureResponse{}
		d.Configure(context.Background(),
			datasource.ConfigureRequest{ProviderData: 42}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected an error for the wrong ProviderData type")
		}
	})

	t.Run("correct type stores services", func(t *testing.T) {
		d := &SystemVersionDataSource{}
		svcs := &services.TrueNASServices{}
		resp := &datasource.ConfigureResponse{}
		d.Configure(context.Background(),
			datasource.ConfigureRequest{ProviderData: svcs}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
		}
		if d.services != svcs {
			t.Error("services not stored")
		}
	})
}

func TestSystemVersionDataSource_Read(t *testing.T) {
	m := readSystemVersion(t, &services.TrueNASServices{
		Version: truenas.Version{
			Major: 25, Minor: 4, Patch: 1, Build: 3,
			Flavor: truenas.FlavorScale, Raw: "TrueNAS-SCALE-25.04.1.3",
		},
	})

	if m.ID.ValueString() != "version" {
		t.Errorf("id = %q, want version", m.ID.ValueString())
	}
	if m.Raw.ValueString() != "TrueNAS-SCALE-25.04.1.3" {
		t.Errorf("raw = %q", m.Raw.ValueString())
	}
	for _, c := range []struct {
		name string
		got  int64
		want int64
	}{
		{"major", m.Major.ValueInt64(), 25},
		{"minor", m.Minor.ValueInt64(), 4},
		{"patch", m.Patch.ValueInt64(), 1},
		{"build", m.Build.ValueInt64(), 3},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
	if m.Flavor.ValueString() != "SCALE" {
		t.Errorf("flavor = %q, want SCALE", m.Flavor.ValueString())
	}
	if m.IsOverride.ValueBool() {
		t.Error("is_override = true for a detected version")
	}
}

// An operator debugging a version-dependent problem has to be able to tell
// ground truth from their own assertion.
func TestSystemVersionDataSource_Read_ReportsOverride(t *testing.T) {
	m := readSystemVersion(t, &services.TrueNASServices{
		Version:           truenas.Version{Major: 25, Minor: 10, Patch: 5, Raw: "25.10.5"},
		VersionIsOverride: true,
	})
	if !m.IsOverride.ValueBool() {
		t.Error("is_override = false, want true when the version came from truenas_version")
	}
	if m.Minor.ValueInt64() != 10 {
		t.Errorf("minor = %d, want 10 — the override, not the detected value", m.Minor.ValueInt64())
	}
}

// A zero version must round-trip as zeroes and an empty raw string rather than
// producing null attributes a consumer cannot reference.
func TestSystemVersionDataSource_Read_UndetectedVersion(t *testing.T) {
	m := readSystemVersion(t, &services.TrueNASServices{})

	if m.Raw.IsNull() {
		t.Error("raw is null; it must be an empty string so it can be referenced")
	}
	if m.Raw.ValueString() != "" {
		t.Errorf("raw = %q, want empty", m.Raw.ValueString())
	}
	if m.Major.IsNull() || m.Major.ValueInt64() != 0 {
		t.Errorf("major = %v, want 0", m.Major)
	}
	if m.Flavor.ValueString() != "" {
		t.Errorf("flavor = %q, want empty for an unidentified edition", m.Flavor.ValueString())
	}
}
