# Releasing

Two repositories, version-coupled, released in a fixed order. Nothing here was
written down before 2026-08-06, which is why it is now.

## The order, and why it is not arbitrary

```
1.  truenas-go        mise run release      → tag vX.Y.Z, push
2.  this repo         bump go.mod replace   → to that tag
3.  this repo         mise run release      → tag vA.B.C, push
```

The provider consumes the client through a `replace` directive, so a provider
release that references a client tag which does not exist yet produces a build
that cannot be reproduced from a clean checkout. `.mise/tasks/check-versions`
enforces the dependency direction: with `CHECK_CLIENT_TAG=1` it verifies the
`replace` target is a real tag on `cuttlefisch/truenas-go`.

Note `go.mod` names the client version **twice**:

```go
require github.com/deevus/truenas-go v0.5.0            // upstream's version — do not chase it
replace github.com/deevus/truenas-go => github.com/cuttlefisch/truenas-go v0.6.0   // what actually compiles
```

The `require` deliberately stays at upstream's version so this repo remains
mergeable back to `deevus/terraform-provider-truenas`. Only the `replace` moves.

## Cutting a release

```sh
mise run release            # computes the version from conventional commits
mise run release 0.17.0     # or state it explicitly
```

The task is **Check → Plan → Confirm → Apply**. It refuses to run off `main`,
with a dirty tree, out of sync with `origin`, or with a failing `mise run ci`.
It shows the release notes, then requires typing `yes`. Nothing unreleased
exits without prompting.

It creates a commit and a **signed annotated tag**, then prints the push
command. It does not push — that step stays deliberate.

### Where the version number comes from

`git-cliff --bumped-version`, computed from conventional commits: `feat` →
minor, everything else → patch. `[bump] breaking_always_bump_major = false` in
`cliff.toml` means a `!` commit bumps the minor rather than cutting 1.0.0,
because we are deliberately on 0.x and a one-way door should not be opened by a
commit message.

**The computed number is a suggestion.** Commit-type inference gets things
wrong — `build(deps): consume the maintained truenas-go fork` swapped the entire
client library and reads as a patch. Override it when it is wrong; that is what
the explicit argument and the confirmation step are for.

## Publishing to the Terraform Registry — currently OFF

**A tag does not publish.** The `goreleaser` job is gated on the
`PUBLISH_TO_REGISTRY` repository variable, and a `publish-status` job reports
which path a tag took, so a tag push is never silently inert.

It is off because this fork cannot publish:

- the fork has **no `GPG_PRIVATE_KEY` secret**, so the GPG import step fails
- the committed `GPG_PUBLIC_KEY.asc` is RSA-4096 and registry-compatible, but
  its UID is **`TrueNAS Provider CI <simon@simonhartcher.com>`** — upstream's
  key, whose private half we do not have
- `main.go` declares `registry.terraform.io/deevus/truenas`
- `registry.terraform.io/deevus/truenas` is live; `cuttlefisch/truenas` is 404

### To turn it on

1. Generate an **RSA or DSA** GPG key — the registry supports no others, so an
   ed25519 key will be rejected.
2. Publish the public half and upload it to the registry under the namespace.
3. Claim `cuttlefisch/truenas` on registry.terraform.io.
4. Set `GPG_PRIVATE_KEY` on the fork (passphrase-less; the workflow uses
   `--batch` with no passphrase).
5. Change `Address` in `main.go` to the new namespace.
6. Set the repository variable `PUBLISH_TO_REGISTRY=true`.

Step 5 is not cosmetic: it forks the user base from `deevus/truenas` and would
have to be reverted if this work is ever merged upstream. Treat it as a
decision, not a step.

## Versioning policy

**0.x until the production path ships.** ADR-003 (drops the mandatory SSH
block), ADR-006 (dataset delete behaviour) and ADR-007 (dataset schema) are all
breaking and still ahead. HashiCorp advises against staying on 0.x
indefinitely, and we should not — but 0.x is the honest signal while
compatibility genuinely is not guaranteed.

Cut **1.0.0** when the SMB/NFS production path ships and ADR-011's deprecation
cycles have run, and flip `breaking_always_bump_major` to `true` in the same
change.

Per HashiCorp: majors no more than once a year, and deprecations get at least
one minor cycle before removal — which is exactly what ADR-011 already requires.

## Known wart: the orphaned `v0.4.0` tag

`v0.4.0` points at `ac111a8`, which is **not an ancestor of `main`** and is
contained in no branch — its branch was rebased away. git-cliff correctly omits
it, which is why `CHANGELOG.md` has no `## [0.4.0]` section and cannot be made
to grow one: those commits are not in `main`.

It is left in place deliberately. Deleting a published tag breaks anyone who
pinned it, for a cosmetic gain. (The orphaned commit is, fittingly,
`ci: fix release process with git-cliff integration`.)

## Historical tag inconsistency

Five tags here are lightweight (`v0.1.0`–`v0.1.2`, `v0.4.0`, `v0.5.0`), sixteen
are annotated-unsigned, and none is signed. In `truenas-go`, eleven of twelve
are lightweight. Consistency starts from the next release rather than by
rewriting published tags.
