# Look up an export by the path it serves. This is the ergonomic key: adopting
# an existing export, you know the path you share, not the numeric id the
# middleware assigned it.
data "truenas_sharing_nfs" "media" {
  path = "/mnt/tank/media"
}

# Or by id, when the same path is exported more than once with different host
# restrictions — a path lookup is refused in that case rather than guessing.
data "truenas_sharing_nfs" "by_id" {
  id = "1"
}

output "media_networks" {
  value = data.truenas_sharing_nfs.media.networks
}
