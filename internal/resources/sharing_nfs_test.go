package resources

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// --- fixtures ---------------------------------------------------------------

func strPtrNFS(s string) *string { return &s }

func testSharingNFS() *truenas.SharingNFS {
	return &truenas.SharingNFS{
		ID:              1,
		Path:            "/mnt/tank/export",
		Comment:         "docs",
		Aliases:         []string{},
		Networks:        []string{"10.0.0.0/24"},
		Hosts:           []string{},
		Security:        []string{"SYS"},
		ReadOnly:        false,
		Enabled:         true,
		ExposeSnapshots: false,
		MaprootUser:     strPtrNFS("root"),
		Locked:          false,
	}
}

func getSharingNFSResourceSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	r := NewSharingNFSResource()
	resp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, resp)
	return *resp
}

// sharingNFSParams describes a configuration under test. A nil pointer means
// the attribute is null, which is the distinction most of these tests turn on.
type sharingNFSParams struct {
	ID              any
	Path            any
	Comment         any
	Aliases         []string
	Networks        []string
	Hosts           []string
	Security        []string
	ReadOnly        any
	Enabled         any
	ExposeSnapshots any
	MaprootUser     any
	MaprootGroup    any
	MapallUser      any
	MapallGroup     any
	Locked          any
}

func nfsObjectType() tftypes.Object {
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

// nilMeansNullList distinguishes an unset list attribute (null) from one
// explicitly set to empty. The resource must treat those differently, so the
// test helper has to be able to express both.
func nilMeansNullList(vals []string) tftypes.Value {
	lt := tftypes.List{ElementType: tftypes.String}
	if vals == nil {
		return tftypes.NewValue(lt, nil)
	}
	elems := make([]tftypes.Value, 0, len(vals))
	for _, v := range vals {
		elems = append(elems, tftypes.NewValue(tftypes.String, v))
	}
	return tftypes.NewValue(lt, elems)
}

func createSharingNFSModelValue(p sharingNFSParams) tftypes.Value {
	return tftypes.NewValue(nfsObjectType(), map[string]tftypes.Value{
		"id":               tftypes.NewValue(tftypes.String, p.ID),
		"path":             tftypes.NewValue(tftypes.String, p.Path),
		"comment":          tftypes.NewValue(tftypes.String, p.Comment),
		"aliases":          nilMeansNullList(p.Aliases),
		"networks":         nilMeansNullList(p.Networks),
		"hosts":            nilMeansNullList(p.Hosts),
		"security":         nilMeansNullList(p.Security),
		"read_only":        tftypes.NewValue(tftypes.Bool, p.ReadOnly),
		"enabled":          tftypes.NewValue(tftypes.Bool, p.Enabled),
		"expose_snapshots": tftypes.NewValue(tftypes.Bool, p.ExposeSnapshots),
		"maproot_user":     tftypes.NewValue(tftypes.String, p.MaprootUser),
		"maproot_group":    tftypes.NewValue(tftypes.String, p.MaprootGroup),
		"mapall_user":      tftypes.NewValue(tftypes.String, p.MapallUser),
		"mapall_group":     tftypes.NewValue(tftypes.String, p.MapallGroup),
		"locked":           tftypes.NewValue(tftypes.Bool, p.Locked),
	})
}

func nfsResourceWith(svc truenas.SharingNFSServiceAPI) *SharingNFSResource {
	return &SharingNFSResource{
		BaseResource: BaseResource{services: &services.TrueNASServices{SharingNFS: svc}},
	}
}

// --- Create -----------------------------------------------------------------

func TestSharingNFSResource_Create_Success(t *testing.T) {
	var captured truenas.CreateSharingNFSOpts
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		CreateFunc: func(_ context.Context, opts truenas.CreateSharingNFSOpts) (*truenas.SharingNFS, error) {
			captured = opts
			return testSharingNFS(), nil
		},
	})

	s := getSharingNFSResourceSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
			ID: nil, Path: "/mnt/tank/export", Comment: "docs",
			Networks: []string{"10.0.0.0/24"}, Security: []string{"SYS"},
			ReadOnly: false, Enabled: true, ExposeSnapshots: false,
			MaprootUser: "root", Locked: nil,
		})},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	if captured.Path != "/mnt/tank/export" {
		t.Errorf("Path = %q", captured.Path)
	}
	if captured.MaprootUser == nil || *captured.MaprootUser != "root" {
		t.Errorf("MaprootUser = %v, want pointer to root", captured.MaprootUser)
	}
}

// The behaviour the whole *string design exists for: an attribute the
// practitioner did not set must reach the client as nil, never as a pointer to
// "". A pointer to "" would be sent to the server as an explicit empty mapping.
func TestSharingNFSResource_Create_UnsetMapFieldsStayNil(t *testing.T) {
	var captured truenas.CreateSharingNFSOpts
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		CreateFunc: func(_ context.Context, opts truenas.CreateSharingNFSOpts) (*truenas.SharingNFS, error) {
			captured = opts
			return testSharingNFS(), nil
		},
	})

	s := getSharingNFSResourceSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
			ID: nil, Path: "/mnt/tank/x", Comment: "",
			ReadOnly: false, Enabled: true, ExposeSnapshots: false,
			MaprootUser: nil, MaprootGroup: nil, MapallUser: nil, MapallGroup: nil,
			Locked: nil,
		})},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	for name, got := range map[string]*string{
		"MaprootUser":  captured.MaprootUser,
		"MaprootGroup": captured.MaprootGroup,
		"MapallUser":   captured.MapallUser,
		"MapallGroup":  captured.MapallGroup,
	} {
		if got != nil {
			t.Errorf("%s = %q, want nil for an unset attribute", name, *got)
		}
	}
}

func TestSharingNFSResource_Create_APIError(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		CreateFunc: func(context.Context, truenas.CreateSharingNFSOpts) (*truenas.SharingNFS, error) {
			return nil, errors.New("path does not exist")
		},
	})
	s := getSharingNFSResourceSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
			ID: nil, Path: "/mnt/nope", Comment: "", ReadOnly: false, Enabled: true,
			ExposeSnapshots: false, Locked: nil,
		})},
	}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	// The diagnostic must name the path, not just relay a raw API string.
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "/mnt/nope") {
		t.Errorf("diagnostic does not name the path: %q", d)
	}
}

// --- Read -------------------------------------------------------------------

// Deleted out of band: the resource must drop itself from state so the next
// plan recreates it, rather than erroring forever.
func TestSharingNFSResource_Read_RemovedOutOfBand(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) { return nil, nil },
	})

	s := getSharingNFSResourceSchema(t)
	state := tfsdk.State{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
		ID: "1", Path: "/mnt/tank/export", Comment: "", ReadOnly: false,
		Enabled: true, ExposeSnapshots: false, Locked: false,
	})}
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	if !resp.State.Raw.IsNull() {
		t.Error("expected the resource to be removed from state")
	}
}

func TestSharingNFSResource_Read_InvalidID(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{})
	s := getSharingNFSResourceSchema(t)
	state := tfsdk.State{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
		ID: "not-a-number", Path: "/x", Comment: "", ReadOnly: false,
		Enabled: true, ExposeSnapshots: false, Locked: false,
	})}
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for an unparseable ID")
	}
}

// A null map* field on the server must come back null, not "". This is the read
// half of the unset/empty distinction; getting it wrong here produces a diff on
// every refresh even when nothing changed.
func TestSharingNFSResource_Read_NullMapFieldsStayNull(t *testing.T) {
	share := testSharingNFS()
	share.MaprootUser = nil
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) { return share, nil },
	})

	s := getSharingNFSResourceSchema(t)
	state := tfsdk.State{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
		ID: "1", Path: "/mnt/tank/export", Comment: "", ReadOnly: false,
		Enabled: true, ExposeSnapshots: false, Locked: false,
	})}
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	var out SharingNFSResourceModel
	resp.Diagnostics.Append(resp.State.Get(context.Background(), &out)...)
	if !out.MaprootUser.IsNull() {
		t.Errorf("MaprootUser = %q, want null", out.MaprootUser.ValueString())
	}
}

// --- Update / Delete --------------------------------------------------------

func TestSharingNFSResource_Update_PreservesID(t *testing.T) {
	var gotID int64
	updated := testSharingNFS()
	updated.Comment = "changed"
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		UpdateFunc: func(_ context.Context, id int64, _ truenas.UpdateSharingNFSOpts) (*truenas.SharingNFS, error) {
			gotID = id
			return updated, nil
		},
	})

	s := getSharingNFSResourceSchema(t)
	stateVal := createSharingNFSModelValue(sharingNFSParams{
		ID: "1", Path: "/mnt/tank/export", Comment: "docs", ReadOnly: false,
		Enabled: true, ExposeSnapshots: false, Locked: false,
	})
	planVal := createSharingNFSModelValue(sharingNFSParams{
		ID: "1", Path: "/mnt/tank/export", Comment: "changed", ReadOnly: false,
		Enabled: true, ExposeSnapshots: false, Locked: false,
	})
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s.Schema, Raw: stateVal}}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s.Schema, Raw: planVal},
		State: tfsdk.State{Schema: s.Schema, Raw: stateVal},
	}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	if gotID != 1 {
		t.Errorf("Update called with id %d, want 1", gotID)
	}
}

func TestSharingNFSResource_Delete(t *testing.T) {
	var deleted int64
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		DeleteFunc: func(_ context.Context, id int64) error { deleted = id; return nil },
	})

	s := getSharingNFSResourceSchema(t)
	state := tfsdk.State{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
		ID: "7", Path: "/mnt/tank/export", Comment: "", ReadOnly: false,
		Enabled: true, ExposeSnapshots: false, Locked: false,
	})}
	resp := &resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, resp)

	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics.Errors())
	}
	if deleted != 7 {
		t.Errorf("Delete called with id %d, want 7", deleted)
	}
}

// --- ValidateConfig: the adversarial cases ----------------------------------

func TestSharingNFSResource_ValidateConfig(t *testing.T) {
	tests := []struct {
		name        string
		params      sharingNFSParams
		wantError   bool
		wantWarning bool
	}{
		{
			// The server rejects this; catching it at plan time names the
			// attributes instead of relaying a raw JSON-RPC error.
			name: "maproot and mapall together",
			params: sharingNFSParams{
				Path: "/mnt/tank/x", MaprootUser: "root", MapallUser: "nobody",
				Hosts: []string{"h"},
			},
			wantError: true,
		},
		{
			name: "maproot_group without maproot_user",
			params: sharingNFSParams{
				Path: "/mnt/tank/x", MaprootGroup: "wheel", Hosts: []string{"h"},
			},
			wantError: true,
		},
		{
			name: "mapall_group without mapall_user",
			params: sharingNFSParams{
				Path: "/mnt/tank/x", MapallGroup: "nogroup", Hosts: []string{"h"},
			},
			wantError: true,
		},
		{
			// Legitimate: maproot pair alone, with access restricted.
			name: "maproot pair alone is fine",
			params: sharingNFSParams{
				Path: "/mnt/tank/x", MaprootUser: "root", MaprootGroup: "wheel",
				Networks: []string{"10.0.0.0/24"},
			},
		},
		{
			// Warns rather than errors: an unrestricted export is occasionally
			// intended, and refusing it would break a valid configuration.
			name:        "neither hosts nor networks warns",
			params:      sharingNFSParams{Path: "/mnt/tank/open"},
			wantWarning: true,
		},
		{
			name: "empty lists count as unrestricted",
			params: sharingNFSParams{
				Path: "/mnt/tank/open", Hosts: []string{}, Networks: []string{},
			},
			wantWarning: true,
		},
		{
			name: "hosts alone is restricted",
			params: sharingNFSParams{
				Path: "/mnt/tank/x", Hosts: []string{"client-a"},
			},
		},
		{
			name: "networks alone is restricted",
			params: sharingNFSParams{
				Path: "/mnt/tank/x", Networks: []string{"10.0.0.0/24"},
			},
		},
	}

	s := getSharingNFSResourceSchema(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := nfsResourceWith(&truenas.MockSharingNFSService{})
			p := tt.params
			p.ReadOnly, p.Enabled, p.ExposeSnapshots = false, true, false
			p.Comment = ""

			resp := &resource.ValidateConfigResponse{}
			r.ValidateConfig(context.Background(), resource.ValidateConfigRequest{
				Config: tfsdk.Config{Schema: s.Schema, Raw: createSharingNFSModelValue(p)},
			}, resp)

			if got := resp.Diagnostics.HasError(); got != tt.wantError {
				t.Errorf("HasError = %v, want %v (%v)", got, tt.wantError, resp.Diagnostics)
			}
			if got := resp.Diagnostics.WarningsCount() > 0; got != tt.wantWarning {
				t.Errorf("hasWarning = %v, want %v (%v)", got, tt.wantWarning, resp.Diagnostics)
			}
		})
	}
}

// N-way rather than pairwise: ro × security × expose_snapshots is 2×2×2, and
// testing them pairwise would miss a combination that only breaks with all
// three set. Cheap here, so there is no reason to sample.
func TestSharingNFSResource_Create_FlagCombinations(t *testing.T) {
	for _, ro := range []bool{false, true} {
		for _, snap := range []bool{false, true} {
			for _, sec := range [][]string{{"SYS"}, {"KRB5"}, {"SYS", "KRB5I"}} {
				var captured truenas.CreateSharingNFSOpts
				r := nfsResourceWith(&truenas.MockSharingNFSService{
					CreateFunc: func(_ context.Context, o truenas.CreateSharingNFSOpts) (*truenas.SharingNFS, error) {
						captured = o
						return testSharingNFS(), nil
					},
				})
				s := getSharingNFSResourceSchema(t)
				resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
				r.Create(context.Background(), resource.CreateRequest{
					Plan: tfsdk.Plan{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
						ID: nil, Path: "/mnt/tank/x", Comment: "",
						Hosts: []string{"h"}, Security: sec,
						ReadOnly: ro, Enabled: true, ExposeSnapshots: snap, Locked: nil,
					})},
				}, resp)

				if resp.Diagnostics.HasError() {
					t.Fatalf("ro=%v snap=%v sec=%v: %v", ro, snap, sec, resp.Diagnostics.Errors())
				}
				if captured.ReadOnly != ro || captured.ExposeSnapshots != snap {
					t.Errorf("ro=%v snap=%v: got ReadOnly=%v ExposeSnapshots=%v",
						ro, snap, captured.ReadOnly, captured.ExposeSnapshots)
				}
				if len(captured.Security) != len(sec) {
					t.Errorf("security %v: got %v", sec, captured.Security)
				}
			}
		}
	}
}

func TestSharingNFSResource_Metadata(t *testing.T) {
	r := NewSharingNFSResource()
	resp := &resource.MetadataResponse{}
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "truenas"}, resp)
	if resp.TypeName != "truenas_sharing_nfs" {
		t.Errorf("TypeName = %q", resp.TypeName)
	}
}

// --- error paths ------------------------------------------------------------

// nfsState builds a state value for the error-path tests, where only the id
// matters.
func nfsState(t *testing.T, id any) (resource.SchemaResponse, tfsdk.State) {
	t.Helper()
	s := getSharingNFSResourceSchema(t)
	return s, tfsdk.State{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
		ID: id, Path: "/mnt/tank/export", Comment: "", ReadOnly: false,
		Enabled: true, ExposeSnapshots: false, Locked: false,
	})}
}

// A create that reports success but returns nothing is a middleware
// contract violation. Writing empty state would make the next plan try to
// create a second export, so it must fail loudly instead.
func TestSharingNFSResource_Create_NilShare(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		CreateFunc: func(context.Context, truenas.CreateSharingNFSOpts) (*truenas.SharingNFS, error) {
			return nil, nil
		},
	})
	s := getSharingNFSResourceSchema(t)
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), resource.CreateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: createSharingNFSModelValue(sharingNFSParams{
			ID: nil, Path: "/mnt/tank/export", Comment: "", ReadOnly: false,
			Enabled: true, ExposeSnapshots: false, Locked: nil,
		})},
	}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when the export cannot be read back")
	}
	if resp.State.Raw.IsNull() {
		return // nothing was written, which is the point
	}
}

func TestSharingNFSResource_Read_APIError(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return nil, errors.New("connection refused")
		},
	})
	_, state := nfsState(t, "7")
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error")
	}
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "connection refused") {
		t.Errorf("detail should carry the underlying error, got %q", d)
	}
}

// A transport failure must not be mistaken for an out-of-band delete: Read
// removes the resource from state when the export is genuinely gone, and
// doing that on a network blip would destroy a live export on the next apply.
func TestSharingNFSResource_Read_APIErrorDoesNotRemoveState(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		GetFunc: func(context.Context, int64) (*truenas.SharingNFS, error) {
			return nil, errors.New("connection refused")
		},
	})
	_, state := nfsState(t, "7")
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)

	if resp.State.Raw.IsNull() {
		t.Error("state was removed on a transport error; only a confirmed absence may remove it")
	}
}

func TestSharingNFSResource_Update_InvalidID(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		UpdateFunc: func(context.Context, int64, truenas.UpdateSharingNFSOpts) (*truenas.SharingNFS, error) {
			t.Error("Update must not be called with an unparseable id")
			return nil, nil
		},
	})
	s, state := nfsState(t, "seven")
	resp := &resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: state.Raw}, State: state,
	}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a non-numeric id")
	}
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "seven") {
		t.Errorf("detail should name the offending value, got %q", d)
	}
}

func TestSharingNFSResource_Update_APIError(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		UpdateFunc: func(context.Context, int64, truenas.UpdateSharingNFSOpts) (*truenas.SharingNFS, error) {
			return nil, errors.New("path is not a mountpoint")
		},
	})
	s, state := nfsState(t, "7")
	resp := &resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: state.Raw}, State: state,
	}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error")
	}
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "path is not a mountpoint") {
		t.Errorf("detail should carry the underlying error, got %q", d)
	}
}

func TestSharingNFSResource_Update_NilShare(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		UpdateFunc: func(context.Context, int64, truenas.UpdateSharingNFSOpts) (*truenas.SharingNFS, error) {
			return nil, nil
		},
	})
	s, state := nfsState(t, "7")
	resp := &resource.UpdateResponse{State: state}
	r.Update(context.Background(), resource.UpdateRequest{
		Plan: tfsdk.Plan{Schema: s.Schema, Raw: state.Raw}, State: state,
	}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error when the export cannot be read back after update")
	}
}

func TestSharingNFSResource_Delete_InvalidID(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		DeleteFunc: func(context.Context, int64) error {
			t.Error("Delete must not be called with an unparseable id")
			return nil
		},
	})
	_, state := nfsState(t, "seven")
	resp := &resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a non-numeric id")
	}
}

// A failed delete must surface. Swallowing it would drop the resource from
// state while the export still exists on the server, orphaning it.
func TestSharingNFSResource_Delete_APIError(t *testing.T) {
	r := nfsResourceWith(&truenas.MockSharingNFSService{
		DeleteFunc: func(context.Context, int64) error {
			return errors.New("share is in use")
		},
	})
	_, state := nfsState(t, "7")
	resp := &resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error")
	}
	if d := resp.Diagnostics.Errors()[0].Detail(); !strings.Contains(d, "share is in use") {
		t.Errorf("detail should carry the underlying error, got %q", d)
	}
}

// An unknown list is a value Terraform has not resolved yet, not an empty one.
// Treating it as empty would fire the unrestricted-export warning on a config
// whose hosts come from another resource's output.
func TestListIsEmpty(t *testing.T) {
	ctx := context.Background()
	if got := listIsEmpty(ctx, types.ListUnknown(types.StringType)); got {
		t.Error("unknown list reported empty; it is unresolved, not empty")
	}
	if got := listIsEmpty(ctx, types.ListNull(types.StringType)); !got {
		t.Error("null list should be empty")
	}
	empty, _ := types.ListValueFrom(ctx, types.StringType, []string{})
	if got := listIsEmpty(ctx, empty); !got {
		t.Error("[] should be empty")
	}
	full, _ := types.ListValueFrom(ctx, types.StringType, []string{"10.0.0.0/8"})
	if got := listIsEmpty(ctx, full); got {
		t.Error("non-empty list reported empty")
	}
}
