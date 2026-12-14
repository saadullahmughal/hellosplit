# HelloSplit

A tiny local proxy that splits the first TLS record of every HTTPS connection into two valid records,
then passes everything else through untouched.

Developed by Saadullah. Design, code and testing assistance from Claude (Anthropic).

**Why:** some networks reset HTTPS connections when a browser-style TLS handshake arrives in one piece.
Sending the identical handshake bytes in two records gets past filters that only inspect the first chunk.
HelloSplit never decrypts or modifies your traffic, needs no admin/root, no certificates and no system
changes, listens on loopback (`127.0.0.1`) only, and never logs payloads. It is not a VPN.

## Download

Get the archive for your system from the [latest release](https://github.com/saadullahmughal/hellosplit/releases/latest).
Each archive holds the program for one platform, plus its own `README.md` with step-by-step instructions for
that platform, `USAGE.md` and `LICENSE`. `<version>` is the release number.

| System | Download |
|---|---|
| Linux, Intel/AMD (Mint, Ubuntu, Debian ...) | `hellosplit_<version>_linux_amd64.tar.gz` |
| Linux, ARM (e.g. Raspberry Pi) | `hellosplit_<version>_linux_arm64.tar.gz` |
| Windows, Intel/AMD | `hellosplit_<version>_windows_amd64.zip` |
| Windows, ARM | `hellosplit_<version>_windows_arm64.zip` |
| macOS, Apple silicon (M1 and later) | `hellosplit_<version>_darwin_arm64.tar.gz` |
| macOS, Intel | `hellosplit_<version>_darwin_amd64.tar.gz` |

`checksums.txt` on the same page lists the SHA-256 of every archive, and each file also has a signed
build-provenance attestation (see [RELEASING.md](RELEASING.md#verifying-a-download)). The macOS builds are
untested on real Macs.

## Quick start

1. Extract the archive and follow the `README.md` inside it. The same instructions are here:
   [Linux](docs/bundle/README_linux.md), [Windows](docs/bundle/README_windows.md),
   [macOS](docs/bundle/README_darwin.md).
2. Check that it helps on your network: `hellosplit -test example.com` (use a host that fails for you).
3. Run `hellosplit` and leave it open, then start the app that fails with `--proxy-server=http://127.0.0.1:8899`
   (the app must be fully quit first). Or let HelloSplit do both: `hellosplit -launch <program>`.

All options, `-launch`, the log format, troubleshooting and limits: [docs/USAGE.md](docs/USAGE.md).

## Building from source

Needs Go 1.27 or newer. From the repository folder:

```bash
go vet ./... && go test ./...                              # checks and unit tests
go build -trimpath -buildvcs=false -ldflags "-s -w" -o hellosplit .        # build for this machine
GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags "-s -w" -o hellosplit-linux-arm64 .   # another platform
```

`clienthello.bin` (a sample handshake used by `-test`) is embedded into the program at build time. The release
archives are built by GoReleaser from the same code (see [RELEASING.md](RELEASING.md)).

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems privately as described in
[SECURITY.md](SECURITY.md).

## License

MIT License, Copyright (c) 2026 Saadullah. See the `LICENSE` file. Provided "as is", without warranty.
