# HelloSplit for Linux

A tiny local proxy that splits the first TLS record of every HTTPS connection into two valid records,
then passes everything else through untouched.

**Why:** some networks reset HTTPS connections when a browser-style TLS handshake arrives in one piece.
Sending the identical handshake bytes in two records gets past filters that only inspect the first chunk.
HelloSplit never decrypts or modifies your traffic, needs no admin/root, no certificates and no system
changes, listens on loopback (`127.0.0.1`) only, and never logs payloads. It is not a VPN.

Developed by Saadullah. Design, code and testing assistance from Claude (Anthropic).

## What's in this download

```
hellosplit   the program (Linux, one static file, nothing else to install)
README.md    this file
USAGE.md     options, -launch, the log, troubleshooting and limits
LICENSE      MIT License
```

This is the Linux build; your download is named `hellosplit_<version>_linux_amd64.tar.gz` (Intel/AMD, e.g.
Linux Mint, Ubuntu, Debian) or `hellosplit_<version>_linux_arm64.tar.gz` (ARM, e.g. Raspberry Pi). Check with
`uname -m`: `x86_64` is amd64, `aarch64` is arm64. Other platforms and the source code are on the
[Releases page](https://github.com/saadullahmughal/hellosplit/releases) and in the
[repository](https://github.com/saadullahmughal/hellosplit).

## Check the download (optional but recommended)

Download `checksums.txt` from the same release page, put it next to the archive and run:

```bash
sha256sum -c checksums.txt --ignore-missing        # should print: hellosplit_..._linux_....tar.gz: OK
```

## Install

```bash
mkdir hellosplit && tar -xzf hellosplit_*_linux_*.tar.gz -C hellosplit && cd hellosplit
install -D -m 755 hellosplit ~/.local/bin/hellosplit
~/.local/bin/hellosplit -test example.com          # use the host that fails for you
```

Mint only adds `~/.local/bin` to PATH at login, so until you log out and in once, use the full path
`~/.local/bin/hellosplit` (or run `./hellosplit` from the extracted folder). Then run the proxy and leave it open:

```bash
hellosplit
```

In another terminal, start the app that fails with the proxy flag (the app must be fully quit first, see
"Troubleshooting" in `USAGE.md`):

```bash
google-chrome --proxy-server=http://127.0.0.1:8899       # any Chrome/Chromium/Electron app
./MyApp.AppImage --proxy-server=http://127.0.0.1:8899    # AppImage
curl -x http://127.0.0.1:8899 https://example.com/       # curl
```

Or let HelloSplit start the app and stop with it: `hellosplit -launch google-chrome` (see "`-launch`" in `USAGE.md`).

To use an app from the menu, copy its `.desktop` file to `~/.local/share/applications/` and add the flag to
its `Exec=` line.

## Optional: start at login

```bash
mkdir -p ~/.config/systemd/user ~/.cache
cat > ~/.config/systemd/user/hellosplit.service <<'EOF'
[Unit]
Description=HelloSplit local proxy
[Service]
ExecStart=%h/.local/bin/hellosplit -log %h/.cache/hellosplit.log
Restart=on-failure
[Install]
WantedBy=default.target
EOF
systemctl --user enable --now hellosplit
```

## More

Everything else (all options, the log format, troubleshooting, limits) is in `USAGE.md`.
`./hellosplit -help` prints a short summary. HelloSplit is released under the MIT License (`LICENSE`),
provided "as is", without warranty.
