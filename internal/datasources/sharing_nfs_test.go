package datasources

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// --- fixtures ---------------------------------------------------------------

func strPtrNFS(s string) *string { return &s }

func testSharingNFS(id int64, path string) truenas.SharingNFS {
	return truenas.SharingNFS{
		ID:              id,
		Path:            path,
		Comment:         "docs",
		Aliases:         []string{},
		Networks:        []string{"10.0.0.0/24"},
		Hosts:           nil,
		Security:        []string{"SYS"},
		ReadOnly:        false,
		Enabled:         true,
		ExposeSnapshots: false,
		MaprootUser:     strPtrNFS("root"),
		Locked:          false,
	}
}

func nfsDataSourceWith(svc truenas.SharingNFSServiceAPI) *SharingNFSDataSource {
	return &SharingNFSDataSource{services: &services.TrueNASServices{SharingNFS: svc}}
}

func getSharingNFSDataSourceSchema(t *testing.T) datasource.SchemaResponse {
	t.Helper()
	resp := &datasource.SchemaResponse{}
	NewSharingNFSDataSource().Schema(context.Background(), datasource.SchemaRequest{}, resp)
	return *resp
}

func nfsDSObjectType() tftypes.Object {
	strList := tftypes.List{ElementType: tftypes.String}
	return tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"id":               tftypes.String,
		"path":             tftypes.String,
		"comment":          tftypes.String,
		"aliases":          strList,
		"networks":         strList,
		"hosts":            strList,
		"security":         strList,
		"read_only":        tftypes.Bool,
		"enabled":          tftypes.Bool,
		"expose_snapshots": tftypes.Bool,
		"maproot_user":     tftypes.String,
		"maproot_group":    tftypes.String,
		"mapall_user":      tftypes.String,
		"mapall_group":     tftypes.String,
		"locked":           tftypes.Bool,
	}}
}

// nfsDSConfig builds a config where only the lookup keys are set; every
// Computed attribute is null, which is what Terraform actually hands a data
// source before Read runs.
func nfsDSConfig(id, path any) tftypes.Value {
	nullList := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)
	return tftypes.NewValue(nfsDSObjectType(), map[string]tftypes.Value{
		"id":               tftypes.NewValue(tftypes.String, id),
		"path":             tftypes.NewValue(tftypes.String, path),
		"comment":          tftypes.NewValue(tftypes.String, nil),
		"aliases":          nullList,
		"networks":         nullList,
		"hosts":            nullList,
		"security":         nullList,
		"read_only":        tftypes.NewValue(tftypes.Bool, nil),
		"enabled":          tftypes.NewValue(tftypes.Bool, nil),
		"expose_snapshots": tftypes.NewValue(tftypes.Bool, nil),
		"maproot_user":     tftypes.NewValue(tftypes.String, nil),
		"maproot_group":    tftypes.NewValue(tftypes.String, nil),
		"mapall_user":      tftypes.NewValue(tftypes.String, nil),
		"mapall_group":     tftypes.NewValue(tftypes.String, nil),
		"locked":           tftypes.NewValue(tftypes.Bool, nil),
	})
}

func readNFSDataSource(t *testing.T, d *SharingNFSDataSource, id, path any) *datasource.ReadResponse {
	t.Helper()
	s := getSharingNFSDataSourceSchema(t)
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: s.Schema}}
	d.Read(context.Background(), datasource.ReadRequest{
		Config: tfsdk.Config{Schema: s.Schema, Raw: nfsDSConfig(id, path)},
	}, resp)
	return resp
}

// readModel pulls the populated model back out of state, so assertions are
// against what a practitioner would actually reference.
func readModel(t *testing.T, resp *datasource.ReadResponse) SharingNFSDataSourceModel {
	t.Helper()
	var m SharingNFSDataSourceModel
	if diags := resp.State.Get(context.Background(), &m); diags.HasError() {
		t.Fatalf("reading state: %v", diags.Errors())
	}
	return m
}

// --- construction -----------------------------------------------------------

func TestNewSharingNFSDataSource(t *testing.T) {
	ds := NewSharingNFSDataSource()
	if ds == nil {
		t.Fatal("expected non-nil data source")
	}
	_ = datasource.DataSource(ds)
	_ = datasource.DataSourceWithConfigure(ds.(*SharingNFSDataSource))
}

func TestSharingNFSDataSource_Metadata(t *testing.T) {
	resp := &datasource.MetadataResponse{}
	NewSharingNFSDataSource().Metadata(context.Background(),
		datasource.MetadataRequest{ProviderTypeName: "truenas"}, resp)
	if resp.TypeName != "truenas_sharing_nfs" {
		t.Errorf("TypeName = %q, want truenas_sharing_nfs", resp.TypeName)
	}
}

// id and path are the lookup keys, so both must be Optional as well as
// Computed — Computed-only would make them unsettable and the data source
// unusable.
func TestSharingNFSDataSource_Schema(t *testing.T) {
	s := getSharingNFSDataSourceSchema(t)
	if s.Schema.Description == "" {
		t.Error("expected non-empty schema description")
	}
	for _, name := range []string{"id", "path"} {
		attr, ok := s.Schema.Attributes[name]
		if !ok {
			t.Fatalf("missing %q attribute", name)
		}
		if !attr.IsOptional() {
			t.Errorf("%q must be optional — it is a lookup key", name)
		}
		if !attr.IsComputed() {
			t.Errorf("%q must be computed — it is populated by the other lookup key", name)
		}
	}
	for _, name := range []string{"comment", "aliases", "networks", "hosts", "security",
		"read_only", "enabled", "expose_snapshots", "maproot_user", "maproot_group",
		"mapall_user", "mapall_group", "locked"} {
		attr, ok := s.Schema.Attributes[name]
		if !ok {
			t.Fatalf("missing %q attribute", name)
		}
		if !attr.IsComputed() {
			t.Errorf("%q must be computed", name)
		}
		if attr.IsOptional() {
			t.Errorf("%q must not be optional — it is server state, not input", name)
		}
	}
}

func TestSharingNFSDataSource_Configure(t *testing.T) {
	t.Run("nil provider data is a no-op", func(t *testing.T) {
		d := &SharingNFSDataSource{}
		resp := &datasource.ConfigureResponse{}
		d.Configure(context.Background(), datasource.ConfigureRequest{}, resp)
		if resp.Diagnostics.HasError() {
			t.Errorf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
		}
		if d.services != nil {
			t.Error("services should stay nil")
		}
	})

	t.Run("correct type", func(t *testing.T) {
		d := &SharingNFSDataSource{}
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

	t.Run("wrong type errors", func(t *testing.T) {
		d := &SharingNFSDataSource{}
		resp := &datasource.ConfigureResponse{}
		d.Configure(context.Background(),
			datasource.ConfigureRequest{ProviderData: "not services"}, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected an error for the wrong ProviderData type")
		}
	})
}

// --- lookup by id -----------------------------------------------------------

func TestSharingNFSDataSource_Read_ByID(t *testing.T) {
	var gotID int64
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(_ context.Context, id int64) (*truenas.SharingNFS, error) {
			gotID = id
			s := testSharingNFS(7, "/mnt/tank/export")
			return &s, nil
		},
		ListFunc: func(context.Context) ([]truenas.SharingNFS, error) {
			t.Error("List must not be called when id is set")
			return nil, nil
		},
	})

	resp := readNFSDataSource(t, d, "7", nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	if gotID != 7 {
		t.Errorf("Get called with %d, want 7", gotID)
	}

	m := readModel(t, resp)
	if m.Path.ValueString() != "/mnt/tank/export" {
		t.Errorf("Path = %q", m.Path.ValueString())
	}
	if m.ID.ValueString() != "7" {
		t.Errorf("ID = %q, want 7", m.ID.ValueString())
	}
	if m.MaprootUser.IsNull() || m.MaprootUser.ValueString() != "root" {
		t.Errorf("MaprootUser = %v, want root", m.MaprootUser)
	}
}

func TestSharingNFSDataSource_Read_InvalidID(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			t.Error("Get must not be called for an unparseable id")
			return nil, nil
		},
	})
	resp := readNFSDataSource(t, d, "seven", nil)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a non-numeric id")
	}
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "seven") {
		t.Errorf("detail should name the offending value, got %q", d)
	}
}

func TestSharingNFSDataSource_Read_ByID_APIError(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return nil, errors.New("connection refused")
		},
	})
	resp := readNFSDataSource(t, d, "7", nil)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error")
	}
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "connection refused") {
		t.Errorf("detail should carry the underlying error, got %q", d)
	}
}

// A data source that cannot find its target is a configuration error, not a
// silent empty result — unlike a resource Read, which removes it from state.
func TestSharingNFSDataSource_Read_ByID_NotFound(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return nil, nil
		},
	})
	resp := readNFSDataSource(t, d, "7", nil)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when no export has that id")
	}
}

// --- lookup by path ---------------------------------------------------------

func TestSharingNFSDataSource_Read_ByPath(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			t.Error("Get must not be called when only path is set")
			return nil, nil
		},
		ListFunc: func(context.Context) ([]truenas.SharingNFS, error) {
			return []truenas.SharingNFS{
				testSharingNFS(1, "/mnt/tank/other"),
				testSharingNFS(2, "/mnt/tank/wanted"),
				testSharingNFS(3, "/mnt/tank/another"),
			}, nil
		},
	})

	resp := readNFSDataSource(t, d, nil, "/mnt/tank/wanted")
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	m := readModel(t, resp)
	if m.ID.ValueString() != "2" {
		t.Errorf("ID = %q, want 2 — the matching export, not a neighbour", m.ID.ValueString())
	}
}

// TrueNAS permits several exports of the same path with different host
// restrictions. Returning an arbitrary one would be a silently wrong answer.
func TestSharingNFSDataSource_Read_ByPath_Ambiguous(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		ListFunc: func(context.Context) ([]truenas.SharingNFS, error) {
			return []truenas.SharingNFS{
				testSharingNFS(1, "/mnt/tank/shared"),
				testSharingNFS(2, "/mnt/tank/shared"),
			}, nil
		},
	})
	resp := readNFSDataSource(t, d, nil, "/mnt/tank/shared")
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when a path matches more than one export")
	}
	detail := resp.Diagnostics.Errors()[0].Detail()
	if !strings.Contains(detail, "/mnt/tank/shared") {
		t.Errorf("detail should name the ambiguous path, got %q", detail)
	}
	if !strings.Contains(detail, "id") {
		t.Errorf("detail should point at the id workaround, got %q", detail)
	}
}

func TestSharingNFSDataSource_Read_ByPath_NotFound(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		ListFunc: func(context.Context) ([]truenas.SharingNFS, error) {
			return []truenas.SharingNFS{testSharingNFS(1, "/mnt/tank/other")}, nil
		},
	})
	resp := readNFSDataSource(t, d, nil, "/mnt/tank/missing")
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a path with no export")
	}
}

// An empty list must not be mistaken for a match; the loop never runs, and
// found stays nil.
func TestSharingNFSDataSource_Read_ByPath_EmptyList(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		ListFunc: func(context.Context) ([]truenas.SharingNFS, error) {
			return []truenas.SharingNFS{}, nil
		},
	})
	resp := readNFSDataSource(t, d, nil, "/mnt/tank/anything")
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when no exports exist at all")
	}
}

func TestSharingNFSDataSource_Read_ByPath_APIError(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		ListFunc: func(context.Context) ([]truenas.SharingNFS, error) {
			return nil, errors.New("websocket closed")
		},
	})
	resp := readNFSDataSource(t, d, nil, "/mnt/tank/x")
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error")
	}
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "websocket closed") {
		t.Errorf("detail should carry the underlying error, got %q", d)
	}
}

// --- lookup key validation --------------------------------------------------

func TestSharingNFSDataSource_Read_LookupKeys(t *testing.T) {
	tests := []struct {
		name    string
		id      any
		path    any
		wantErr string
	}{
		{
			name:    "both set is ambiguous",
			id:      "7",
			path:    "/mnt/tank/export",
			wantErr: "not both",
		},
		{
			name:    "neither set has no key",
			id:      nil,
			path:    nil,
			wantErr: "Set either id or path",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := nfsDataSourceWith(&truenas.MockSharingNFSService{
				GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
					t.Error("Get must not be called when the lookup keys are invalid")
					return nil, nil
				},
				ListFunc: func(context.Context) ([]truenas.SharingNFS, error) {
					t.Error("List must not be called when the lookup keys are invalid")
					return nil, nil
				},
			})
			resp := readNFSDataSource(t, d, tt.id, tt.path)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error for %s", tt.name)
			}
			if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, tt.wantErr) {
				t.Errorf("detail = %q, want it to contain %q", d, tt.wantErr)
			}
		})
	}
}

// --- mapping ----------------------------------------------------------------

// A Computed list a consumer will range over must be [] rather than null, or
// every `for_each` over it fails on an unset field.
func TestSharingNFSDataSource_Read_NilListsBecomeEmpty(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return &truenas.SharingNFS{
				ID: 7, Path: "/mnt/tank/x",
				Aliases: nil, Networks: nil, Hosts: nil, Security: nil,
			}, nil
		},
	})
	resp := readNFSDataSource(t, d, "7", nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	m := readModel(t, resp)
	for name, list := range map[string]interface{ IsNull() bool }{
		"aliases": m.Aliases, "networks": m.Networks,
		"hosts": m.Hosts, "security": m.Security,
	} {
		if list.IsNull() {
			t.Errorf("%s is null; a computed list must be [] so it can be ranged over", name)
		}
	}
	if got := len(m.Networks.Elements()); got != 0 {
		t.Errorf("networks has %d elements, want 0", got)
	}
}

// The inverse of the resource's invariant: an unmapped export reports null,
// distinguishable from one mapped to an empty name.
func TestSharingNFSDataSource_Read_NilMappingsStayNull(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return &truenas.SharingNFS{ID: 7, Path: "/mnt/tank/x"}, nil
		},
	})
	resp := readNFSDataSource(t, d, "7", nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	m := readModel(t, resp)
	for name, v := range map[string]interface {
		IsNull() bool
		ValueString() string
	}{
		"maproot_user": m.MaprootUser, "maproot_group": m.MaprootGroup,
		"mapall_user": m.MapallUser, "mapall_group": m.MapallGroup,
	} {
		if !v.IsNull() {
			t.Errorf("%s = %q, want null for an unmapped export", name, v.ValueString())
		}
	}
}

// An export mapped to the empty string is a different fact from an unmapped
// one, and must survive the round trip as such.
func TestSharingNFSDataSource_Read_EmptyMappingIsNotNull(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return &truenas.SharingNFS{
				ID: 7, Path: "/mnt/tank/x", MaprootUser: strPtrNFS(""),
			}, nil
		},
	})
	resp := readNFSDataSource(t, d, "7", nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	m := readModel(t, resp)
	if m.MaprootUser.IsNull() {
		t.Error("maproot_user is null; an explicit empty mapping must not collapse to null")
	}
	if m.MaprootUser.ValueString() != "" {
		t.Errorf("maproot_user = %q, want empty string", m.MaprootUser.ValueString())
	}
}

// Every scalar the client returns must land in state — a field silently
// dropped from the mapper is invisible until a practitioner references it.
func TestSharingNFSDataSource_Read_MapsAllFields(t *testing.T) {
	d := nfsDataSourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return &truenas.SharingNFS{
				ID: 9, Path: "/mnt/tank/full", Comment: "everything",
				Aliases: []string{"/alias"}, Networks: []string{"10.0.0.0/8"},
				Hosts: []string{"host1"}, Security: []string{"KRB5P"},
				ReadOnly: true, Enabled: true, ExposeSnapshots: true, Locked: true,
				MaprootUser: strPtrNFS("root"), MaprootGroup: strPtrNFS("wheel"),
				MapallUser: strPtrNFS("nobody"), MapallGroup: strPtrNFS("nogroup"),
			}, nil
		},
	})
	resp := readNFSDataSource(t, d, "9", nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	m := readModel(t, resp)

	for _, c := range []struct{ name, got, want string }{
		{"id", m.ID.ValueString(), "9"},
		{"path", m.Path.ValueString(), "/mnt/tank/full"},
		{"comment", m.Comment.ValueString(), "everything"},
		{"maproot_user", m.MaprootUser.ValueString(), "root"},
		{"maproot_group", m.MaprootGroup.ValueString(), "wheel"},
		{"mapall_user", m.MapallUser.ValueString(), "nobody"},
		{"mapall_group", m.MapallGroup.ValueString(), "nogroup"},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	for _, c := range []struct {
		name string
		got  bool
	}{
		{"read_only", m.ReadOnly.ValueBool()},
		{"enabled", m.Enabled.ValueBool()},
		{"expose_snapshots", m.ExposeSnapshots.ValueBool()},
		{"locked", m.Locked.ValueBool()},
	} {
		if !c.got {
			t.Errorf("%s = false, want true", c.name)
		}
	}
	for _, c := range []struct {
		name string
		n    int
	}{
		{"aliases", len(m.Aliases.Elements())},
		{"networks", len(m.Networks.Elements())},
		{"hosts", len(m.Hosts.Elements())},
		{"security", len(m.Security.Elements())},
	} {
		if c.n != 1 {
			t.Errorf("%s has %d elements, want 1", c.name, c.n)
		}
	}
}
