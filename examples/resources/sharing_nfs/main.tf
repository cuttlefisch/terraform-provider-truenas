# Export a dataset to a single subnet.
#
# networks (or hosts) is not required by the API, but an export with neither is
# reachable by any client that can route to the server. The provider warns in
# that case rather than refusing, since it is occasionally intended.
resource "truenas_sharing_nfs" "media" {
  path     = "/mnt/tank/media"
  comment  = "Media library"
  networks = ["10.0.0.0/24"]
  security = ["SYS"]
}

# Read-only export restricted to named hosts, with root squashed to a
# non-privileged account.
resource "truenas_sharing_nfs" "backups" {
  path      = "/mnt/tank/backups"
  comment   = "Backup target, read-only"
  hosts     = ["backup01.example.com", "backup02.example.com"]
  read_only = true

  # maproot_* remaps only root. Use mapall_* to remap every user — the two are
  # mutually exclusive and the provider rejects setting both.
  maproot_user  = "nobody"
  maproot_group = "nogroup"
}
