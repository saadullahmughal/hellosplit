# Releasing HelloSplit

A release is a **tag** (a named marker on one commit, like `v0.2.2`) plus a **GitHub Release** page that has
the downloadable programs. Pushing a version tag is what starts the release workflow; ordinary pushes only run CI.

## What runs when

| Event | Workflow | What it does |
|---|---|---|
| push to `main`, any pull request | `ci.yml` | vet + tests on Linux, Windows and macOS (Go 1.27.0 and the newest 1.27.x), race detector, gofmt, cross-compile of every target, and a release **dry run** that publishes nothing |
| push of a tag `v*` | `release.yml` | checks tag = version, vets and tests, builds every platform, publishes the GitHub Release (archives + `checksums.txt` + changelog) and attaches build-provenance attestations |

## Making a release

1. Make sure `main` is green (the CI badge or the Actions tab).
2. Change `version` in `main.go` (for example to `"0.2.2"`) and the heading in `README.md`, then commit and push.
3. Tag that commit and push the tag. The tag must be `v` + the version in `main.go`:

   ```bash
   git tag v0.2.2
   git push origin v0.2.2
   ```

4. Watch the **release** run in the Actions tab. When it finishes, the Release appears under *Releases* with
   one archive per platform (`hellosplit_0.2.2_linux_amd64.tar.gz`, `..._windows_amd64.zip`, and so on) and `checksums.txt`.

If the run fails before the Release is created, fix the problem, delete the tag
(`git tag -d v0.2.2 && git push origin :refs/tags/v0.2.2`) and tag again. (If a one-off glitch caused it
and nothing needs to change, just use **Re-run failed jobs** on the run; the tag stays.)

If you protect `v*` tags with a ruleset (recommended), GitHub also blocks that delete: set the tag ruleset to
**Disabled**, delete and re-tag, then set it back to **Active**.

## Verifying a download

```bash
sha256sum -c checksums.txt --ignore-missing                      # the file matches the published checksum
gh attestation verify hellosplit_0.2.2_linux_amd64.tar.gz -R <owner>/<repo>   # it was built by this repo's workflow
```

Attestations prove where a file was built, not that the code is bug-free. They do not remove the Windows
SmartScreen or macOS Gatekeeper warnings (that needs paid code signing).

## Notes

- Pre-releases: a tag such as `v0.3.0-rc1` is published as a pre-release automatically.
- Local packaging for sending someone a single zip is still `build.ps1` (not used by CI).
- The release job runs on one Linux runner and cross-compiles everything, which keeps it fast.
- The release tooling is pinned too: GoReleaser to an exact version (`version:` in `release.yml` and in the
  dry-run job of `ci.yml`) and the release job to the `ubuntu-26.04` runner image. Dependabot does not track
  either, so bump them yourself now and then: check GoReleaser's releases page, and watch the runner-images
  announcements for an image being retired. CI tests on the `-latest` images, so it warns early when they change.
- Go is pinned to the 1.27 line (`1.27.x`, the newest patch) in CI and releases. When Go 1.28 is out and you
  want it, raise the `go` line in `go.mod` and the versions in both workflows together.
- Every GitHub Action in the workflows is pinned to a full commit hash (the version is in the comment after it),
  so a tag that is moved or hijacked upstream cannot change what runs. Dependabot (`.github/dependabot.yml`)
  keeps the hashes current by opening a pull request when a new version exists.
