# Report the TrueNAS version the provider resolved at configure time.
data "truenas_system_version" "current" {}

output "truenas_version" {
  value = data.truenas_system_version.current.raw
}

# Version-conditional configuration. TrueNAS minor versions are calendar
# months, so 25.04 precedes 25.10 — compare major and minor together rather
# than treating the version as a decimal.
locals {
  is_25_10_or_later = (
    data.truenas_system_version.current.major > 25 ||
    (data.truenas_system_version.current.major == 25 &&
    data.truenas_system_version.current.minor >= 10)
  )
}

# Guard against acting on a version you asserted rather than one that was
# detected — is_override is true when the provider's truenas_version attribute
# supplied the answer.
check "version_is_detected" {
  assert {
    condition     = !data.truenas_system_version.current.is_override
    error_message = "Acting on an overridden TrueNAS version; unset truenas_version to use the detected one."
  }
}
