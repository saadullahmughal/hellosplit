# Security policy

## Supported versions

Only the latest release receives fixes. Check yours with `hellosplit -version`.

## Reporting a vulnerability

Please **do not open a public issue** for a security problem.

Use **Report a vulnerability** on this repository's **Security** tab (GitHub's private vulnerability reporting).
It opens a private conversation between you and the maintainer.

Helpful details:
- the HelloSplit version and your operating system;
- what you did, what you expected, and what happened;
- a minimal way to reproduce it (a command line or a small script is ideal).

## What to expect

HelloSplit is a small project with one maintainer, so reports are read and answered on a best-effort basis,
without fixed deadlines. A confirmed issue is fixed in a new release, and you are credited in the release notes
if you wish.

## Scope and trust notes

- HelloSplit listens only on loopback addresses and never decrypts or logs the contents of connections.
  Anything that lets another machine, or another local program, abuse the proxy, or that exhausts memory or CPU,
  is in scope.
- Release files are built by this repository's release workflow and carry signed build provenance. Verify a
  download with `gh attestation verify <file> -R <owner>/<repo>`, and compare it with `checksums.txt`.
