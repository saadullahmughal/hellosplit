# Contributing to HelloSplit

Thanks for helping. HelloSplit is a small project with one maintainer (the repository owner), so replies are
best-effort, but every pull request is read. Everyone else works as a **contributor**: you work in your own fork and
send a pull request. Only the maintainer has write access to this repository, merges pull requests and makes releases.

## Ground rules

- **Keep it generic.** HelloSplit is a general tool. Do not add code, defaults or examples tied to one particular
  app, website or company.
- **Keep its promises.** It listens on loopback only, never decrypts traffic, never logs payloads, and only
  reshapes the first TLS record. Changes that weaken any of these will not be merged.
- **Security problems:** do not open a public issue. Follow [SECURITY.md](SECURITY.md).

## Making a change

1. **Fork** the repository, then create a branch in your fork (never work on `main`).
2. You need **Go 1.27 or newer**. Before you push, run these from the project folder:

   ```bash
   gofmt -l .            # prints nothing when formatting is right (fix with: gofmt -w .)
   go vet ./...
   go test ./...
   ```

3. Add or update **tests** for behaviour you change (`main_test.go` shows the style).
4. Open a **pull request** against `main` and describe what changed and why.

The CI runs the tests on Linux, Windows and macOS, plus a race-detector run, a gofmt and cross-compile check and
a release dry run. All of these checks must pass before a change can be merged.

## Your commits must be signed

`main` only accepts **signed and verified** commits. Pull requests are merged with a **merge commit**, which adds
your commits to `main` exactly as you made them (the repository does not allow squash or rebase merges, because
those would replace your commit with a new one and your signature would be lost). That means **every commit in your
pull request must be signed and show as Verified on GitHub**; one unsigned commit blocks the merge. Sign your
commits before you open the PR.

1. Set up signing once, either way works:
   - **GPG key:** `git config --global user.signingkey <KEYID>` and `git config --global commit.gpgsign true`
   - **SSH key:** `git config --global gpg.format ssh`, `git config --global user.signingkey ~/.ssh/id_ed25519.pub`
     and `git config --global commit.gpgsign true`
2. Add the **public** key to your GitHub account (Settings, SSH and GPG keys; for an SSH key choose the type
   *Signing Key*).
3. Make a commit and check that GitHub shows the **Verified** badge next to it.

If you already have unsigned commits on your branch, sign them and update the branch:

```bash
git rebase -i origin/main --exec "git commit --amend --no-edit -S"
git push --force-with-lease
```

(Force-pushing is fine on your own branch; it is only blocked on `main`.) Details:
[GitHub: About commit signature verification](https://docs.github.com/en/authentication/managing-commit-signature-verification/about-commit-signature-verification).

**If `main` moves on while your pull request is open**, bring your branch up to date with
`git fetch origin` and `git rebase origin/main`, then `git push --force-with-lease`. With `commit.gpgsign` turned
on, git signs the rewritten commits again automatically. Please avoid merging `main` into your branch.

## Changing the GitHub workflows

Every GitHub Action in `.github/workflows/` is pinned to a full commit hash, with the version in a comment
(for example `actions/checkout@<40 characters> # v7.0.1`). GitHub rejects an action that is not pinned this way.
Dependabot updates the hashes. If you add or change an action, look up its commit hash and pin it.

## Releases

Only the maintainer makes releases; see [RELEASING.md](RELEASING.md). Release tags are **signed** with the maintainer's
key, so there is nothing for contributors to do. Your commits, with your signatures, will be part of the history of
the release.

## License

By contributing you agree that your contribution is licensed under the project's [MIT License](LICENSE).
