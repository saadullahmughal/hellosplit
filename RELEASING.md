# Releasing HelloSplit

A release is a **tag** (a named marker on one commit, like `v0.2.2`) plus a **GitHub Release** page that has
the downloadable programs. Pushing a version tag is what starts the release workflow; ordinary pushes only run CI.

This page is for the **maintainer**, currently one person: the repository owner. Everyone else is a contributor
and works from a fork (see [CONTRIBUTING.md](CONTRIBUTING.md)); nobody else has write access, so only the maintainer
can merge pull requests or push release tags.

## What runs when

| Event | Workflow | What it does |
|---|---|---|
| push to `main`, any pull request | `ci.yml` | vet + tests on Linux, Windows and macOS (Go 1.27.0 and the newest 1.27.x), race detector, gofmt, cross-compile of every target, and a release **dry run** that publishes nothing |
| push of a tag `v*` | `release.yml` | checks tag = version, vets and tests, builds every platform, publishes the GitHub Release (archives + `checksums.txt` + changelog) and attaches build-provenance attestations |

## Making a release

`main` is protected: changes arrive through a pull request that passes all CI checks, and **every commit must be
signed** (GitHub shows it as *Verified*). These rules apply to the maintainer too (there is no bypass). Commit with
signing on (see [CONTRIBUTING.md](CONTRIBUTING.md) for the setup).

Merge pull requests with **Create a merge commit**, which is the only method the repository allows. Squash and
rebase are switched off on purpose: both make GitHub create a *new* commit in place of yours, so your own signature
would not be on `main`. A merge commit keeps your original signed commits in the history unchanged; GitHub adds one
merge commit on top and signs that one with its own key.

1. Make sure `main` is green (the CI badge or the Actions tab).
2. On a branch, change `version` in `main.go` (for example to `"0.2.3"`); that is the only place the version
   lives (the docs do not mention it). Open a pull request, wait for the checks, merge it with **Create a merge commit**, then update your copy:
   `git switch main && git pull`.
3. Create a **signed** tag on that commit, check the signature, and push the tag. The tag must be `v` + the
   version in `main.go`:

   ```bash
   git tag -s v0.2.3 -m "HelloSplit 0.2.3"     # -s signs the tag with your key
   git tag -v v0.2.3                           # must print: Good signature from ...
   git push origin v0.2.3
   ```

   If `git tag -v` does not report a good signature, do not push: delete the local tag (`git tag -d v0.2.3`),
   fix your signing setup and tag again. To sign every tag by default: `git config --global tag.gpgsign true`.
   After the push, GitHub shows the tag as **Verified** on the Releases and Tags pages. (Tags up to `v0.2.2` were
   created before this rule and are unsigned.)

4. Watch the **release** run in the Actions tab. When it finishes, the Release appears under *Releases* with
   one archive per platform (`hellosplit_0.2.3_linux_amd64.tar.gz`, `..._windows_amd64.zip`, and so on) and `checksums.txt`.

If the run fails before the Release is created, fix the problem, delete the tag
(`git tag -d v0.2.3 && git push origin :refs/tags/v0.2.3`) and tag again. (If a one-off glitch caused it
and nothing needs to change, just use **Re-run failed jobs** on the run; the tag stays.)

If you protect `v*` tags with a ruleset (recommended), GitHub also blocks that delete: set the tag ruleset to
**Disabled**, delete and re-tag, then set it back to **Active**.

**With release immutability on** (Settings, Releases): once a release is *published*, its assets and its tag can no
longer be changed or deleted, and the tag name can never be reused. A mistake in a published release is fixed
with the next version number, not by editing. A run that fails before publishing leaves nothing locked, so the
steps above still work for that case. If a re-run complains that a release "already exists and is immutable",
use a new version.

## Checking who signed what on `main`

```bash
git log --format="%h %G? key=%GK %s" -10
```

`%G?` is `G` for a good signature. The maintainer's own commits show the maintainer's key; the merge commits that
GitHub creates show GitHub's key. Both are expected. A commit with `N` (no signature) or `B` (bad) on `main` should
not exist, because the signed-commits rule refuses it.

## Verifying a download

```bash
sha256sum -c checksums.txt --ignore-missing                      # the file matches the published checksum
gh attestation verify hellosplit_0.2.2_linux_amd64.tar.gz -R <owner>/<repo>   # it was built by this repo's workflow
```

Attestations prove where a file was built, not that the code is bug-free. They do not remove the Windows
SmartScreen or macOS Gatekeeper warnings (that needs paid code signing).

**`gh release verify` and `gh release verify-asset` do not work on this repository (yet).** The repository uses
SHA-256 object IDs (64 characters). With `gh` 2.92.0 those two commands look the release's attestation up under a
`sha1:` label and answer "no attestations for tag ...", although the attestation exists: the API finds it under
`sha256:`. This is a limitation of the `gh` version, not a problem with the release. Use `gh attestation verify`
(above) to check a file, and read the release's immutability from the API:

```bash
gh api repos/<owner>/<repo>/releases/tags/v0.2.3 --jq '{immutable, draft, published_at}'
```

Try the two commands again after a `gh` update; if they start working they are the more direct check.

## Notes

- Pre-releases: a tag such as `v0.3.0-rc1` is published as a pre-release automatically.
- What goes into each release archive: the program, `LICENSE`, `USAGE.md` (from `docs/USAGE.md`) and a `README.md`
  taken from `docs/bundle/README_<os>.md` for that archive's platform (`linux`, `darwin` or `windows`); see
  `archives.files` in `.goreleaser.yaml`. The `README.md` in the repository root is only the GitHub front page.
  Edit the platform instructions in `docs/bundle/`, and keep them free of version numbers.
- To try the packaging locally without publishing anything: `goreleaser release --snapshot --clean` (archives
  land in `dist/`). `build.ps1` / `build.sh all` only compile the programs into `dist/`; they make no archives.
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

## If more maintainers join later

Today one person maintains the repository, so the rules are set for one person: a pull request needs **0 approvals**
(you cannot approve your own change) and there is no bypass list. When a second maintainer joins:

- add them as a collaborator with the lowest role that works (**Write** can push branches and release tags, so only
  add people you trust with that);
- raise the required approvals on the `main` ruleset to 1, so every change gets a second pair of eyes;
- have each maintainer sign their own commits and tags with their own key, and update the checks above to expect
  more than one key.
