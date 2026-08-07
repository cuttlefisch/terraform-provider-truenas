module github.com/deevus/terraform-provider-truenas

go 1.25.5

// Build toolchain, distinct from the `go` directive above (which is the
// minimum language version consumers must support — deliberately left at
// 1.25.5 so this does not force a floor on anyone).
//
// Pinned to a patch release because go1.25.5's standard library carries 12
// vulnerabilities reachable from this code (net/url, crypto/tls, and others,
// fixed across 1.25.6–1.25.12). actions/setup-go reads this line in
// preference to the `go` directive, so CI builds and scans with it too.
toolchain go1.25.12

require (
	github.com/deevus/truenas-go v0.5.0
	github.com/hashicorp/terraform-plugin-framework v1.19.0
	github.com/hashicorp/terraform-plugin-framework-validators v0.19.0
	github.com/hashicorp/terraform-plugin-go v0.31.0
	github.com/hashicorp/terraform-plugin-log v0.11.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	al.essio.dev/pkg/shellescape v1.6.0 // indirect
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/fatih/color v1.19.0 // indirect
	github.com/golang/protobuf v1.5.4 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/hashicorp/go-hclog v1.6.3 // indirect
	github.com/hashicorp/go-plugin v1.8.0 // indirect
	github.com/hashicorp/go-uuid v1.0.3 // indirect
	github.com/hashicorp/terraform-registry-address v0.5.0 // indirect
	github.com/hashicorp/terraform-svchost v0.2.1 // indirect
	github.com/hashicorp/yamux v0.1.2 // indirect
	github.com/mattn/go-colorable v0.1.15 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mitchellh/go-testing-interface v1.14.1 // indirect
	github.com/oklog/run v1.2.0 // indirect
	github.com/vmihailenco/msgpack/v5 v5.4.1 // indirect
	github.com/vmihailenco/tagparser/v2 v2.0.0 // indirect
	golang.org/x/crypto v0.54.0 // indirect
	golang.org/x/net v0.57.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	golang.org/x/text v0.40.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260803160001-6ac0973c030d // indirect
	google.golang.org/grpc v1.83.0 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
)

// Consume the maintained fork rather than upstream, while keeping upstream's
// module path so this repo stays mergeable back to deevus/terraform-provider-truenas.
//
// The fork deliberately does NOT rename its module — it still declares
// `module github.com/deevus/truenas-go`. Go resolves a replace to a different
// repository regardless, verified with `go list -m`:
//
//     github.com/deevus/truenas-go v0.5.0 => github.com/cuttlefisch/truenas-go v0.8.0
//
// so every import path in this repo is unchanged and a rebase onto upstream
// touches nothing but this block.
//
// REMOVE THIS BLOCK if upstream merges the fork's work and publishes a release
// containing it. At that point the require line above is enough on its own, and
// leaving the replace here would silently pin the provider to a fork that has
// stopped being the source of truth.
replace github.com/deevus/truenas-go => github.com/cuttlefisch/truenas-go v0.8.0
