# HelloSplit for macOS

A tiny local proxy that splits the first TLS record of every HTTPS connection into two valid records,
then passes everything else through untouched.

**Why:** some networks reset HTTPS connections when a browser-style TLS handshake arrives in one piece.
Sending the identical handshake bytes in two records gets past filters that only inspect the first chunk.
HelloSplit never decrypts or modifies your traffic, needs no admin rights, no certificates and no system
changes, listens on loopback (`127.0.0.1`) only, and never logs payloads. It is not a VPN.

Developed by Saadullah. Design, code and testing assistance from Claude (Anthropic).

## What's in this download

```
hellosplit   the program (macOS, one file, nothing else to install)
README.md    this file
USAGE.md     options, -launch, the log, troubleshooting and limits
LICENSE      MIT License
```

Pick the download for your chip (Apple menu, About This Mac): "Apple M..." is
`hellosplit_<version>_darwin_arm64.tar.gz`, "Intel" is `hellosplit_<version>_darwin_amd64.tar.gz`. Other
platforms and the source code are on the [Releases page](https://github.com/saadullahmughal/hellosplit/releases)
and in the [repository](https://github.com/saadullahmughal/hellosplit). The macOS builds have not been tested
on real Macs.

## Check the download (optional but recommended)

Download `checksums.txt` from the same release page, put it next to the archive and run in Terminal:

```bash
shasum -a 256 -c checksums.txt --ignore-missing      # should print: hellosplit_..._darwin_....tar.gz: OK
```

## Run

In Terminal:

```bash
mkdir hellosplit && tar -xzf hellosplit_*_darwin_*.tar.gz -C hellosplit && cd hellosplit
xattr -d com.apple.quarantine hellosplit 2>/dev/null   # unsigned download: allow it once
./hellosplit -test example.com                         # use the host that fails for you
./hellosplit                                           # run the proxy; leave it open
```

Then start the app that fails (fully quit first) with the proxy flag, for example:

```bash
open -a "Google Chrome" --args --proxy-server=http://127.0.0.1:8899
curl -x http://127.0.0.1:8899 https://example.com/
```

Or let HelloSplit start the app and stop with it, giving the program inside the app bundle:
`./hellosplit -launch "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"` (see "`-launch`" in
`USAGE.md`).

If macOS still refuses to open the program: System Settings, Privacy & Security, "Allow Anyway", or build it
yourself from the source (see the repository).

## More

Everything else (all options, the log format, troubleshooting, limits) is in `USAGE.md`.
`./hellosplit -help` prints a short summary. HelloSplit is released under the MIT License (`LICENSE`),
provided "as is", without warranty.
