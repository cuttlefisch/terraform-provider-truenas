package services

import (
	truenas "github.com/deevus/truenas-go"
	"github.com/deevus/truenas-go/client"
)

// TrueNASServices holds typed service instances for all TrueNAS API namespaces.
// Resources and datasources access services through this registry.
type TrueNASServices struct {
	// Client provides backward-compatible access to the raw client.Client
	// for resources that haven't been migrated to typed services yet.
	// Remove this field once all resources use typed service methods.
	Client client.Client

	// Version is the TrueNAS version the provider resolved at Configure time:
	// detected from the server, or the truenas_version override when set.
	//
	// It is stored rather than re-read from Client because the two can differ —
	// an override deliberately replaces what the client detected — and because
	// Client.Version() panics if called before Connect.
	Version truenas.Version

	// VersionIsOverride records that Version came from the truenas_version
	// attribute rather than the server, so the system_version data source can
	// report which it is. An operator debugging a version-dependent problem
	// needs to know whether they are looking at ground truth or at their own
	// assertion.
	VersionIsOverride bool

	App        truenas.AppServiceAPI
	CloudSync  truenas.CloudSyncServiceAPI
	Cron       truenas.CronServiceAPI
	Dataset    truenas.DatasetServiceAPI
	Filesystem truenas.FilesystemServiceAPI
	SharingNFS truenas.SharingNFSServiceAPI
	Snapshot   truenas.SnapshotServiceAPI
	Virt       truenas.VirtServiceAPI
	VM         truenas.VMServiceAPI
}
