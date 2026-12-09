# HelloSplit 0.2.2

A tiny local proxy that splits the first TLS record of every HTTPS connection into two valid records,
then passes everything else through untouched.

Developed by Saadullah. Design, code and testing assistance from Claude (Anthropic).

**Why:** some networks reset HTTPS connections when a browser-style TLS handshake arrives in one piece.
Sending the identical handshake bytes in two records gets past filters that only inspect the first chunk.
HelloSplit never decrypts or modifies your traffic, needs no admin/root, no certificates and no system
changes, listens on loopback (`127.0.0.1`) only, and never logs payloads. It is not a VPN.

## What's in this zip

```
README.md                this file
LICENSE                  MIT License
SHA256SUMS               checksums of the four programs below
linux/hellosplit         Linux 64-bit (Intel/AMD), e.g. Linux Mint
windows/hellosplit.exe   Windows 64-bit (Intel/AMD)
macos/hellosplit-macos-intel            macOS, Intel Macs
macos/hellosplit-macos-apple-silicon    macOS, M1/M2/M3 and later
src/                     full source (Go) with tests, go.mod and clienthello.bin (a sample handshake used by -test)
```

Other builds (Linux ARM, Windows ARM) can be made from `src/` (see "Building from source").
The macOS builds are untested on real Macs.

## Linux (Mint / Ubuntu / Debian)

```bash
unzip hellosplit.zip && cd hellosplit
sha256sum -c SHA256SUMS --ignore-missing         # linux/hellosplit: OK
install -D -m 755 linux/hellosplit ~/.local/bin/hellosplit
~/.local/bin/hellosplit -test example.com        # use the host that fails for you
```

Mint only adds `~/.local/bin` to PATH at login, so until you log out and in once, use the full path
`~/.local/bin/hellosplit` (or run `./linux/hellosplit` from the unzipped folder). Then run the proxy and leave it open:

```bash
hellosplit
```

In another terminal, start the app that fails with the proxy flag (the app must be fully quit first, see
"Troubleshooting"):

```bash
google-chrome --proxy-server=http://127.0.0.1:8899       # any Chrome/Chromium/Electron app
./MyApp.AppImage --proxy-server=http://127.0.0.1:8899    # AppImage
curl -x http://127.0.0.1:8899 https://example.com/       # curl
```

To use an app from the menu, copy its `.desktop` file to `~/.local/share/applications/` and add the flag to
its `Exec=` line. Optional autostart at login:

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

## Windows

PowerShell, in the unzipped folder:

```powershell
(Get-FileHash .\windows\hellosplit.exe).Hash        # compare with SHA256SUMS (case-insensitive)
.\windows\hellosplit.exe -test example.com          # use the host that fails for you
.\windows\hellosplit.exe                            # run the proxy; leave the window open
```

Then start the app that fails (fully quit first) with the proxy flag:

```powershell
& "C:\Path\To\app.exe" --proxy-server=http://127.0.0.1:8899
```

Windows may show a SmartScreen prompt for an unsigned program: "More info" then "Run anyway", or build it
yourself from `src/`. For a shortcut, append the flag to the shortcut's Target.
To run it from anywhere, copy `hellosplit.exe` to a folder that is already on your PATH.

## macOS

Pick the file for your chip (Apple menu, About This Mac: "Apple M..." = apple-silicon, "Intel" = intel).
In Terminal, in the unzipped folder:

```bash
chmod +x macos/hellosplit-macos-apple-silicon                    # or ...-intel
xattr -d com.apple.quarantine macos/hellosplit-macos-apple-silicon 2>/dev/null   # unsigned download: allow it once
shasum -a 256 macos/hellosplit-macos-apple-silicon               # compare with SHA256SUMS
./macos/hellosplit-macos-apple-silicon -test example.com         # use the host that fails for you
./macos/hellosplit-macos-apple-silicon                           # run the proxy; leave it open
```

Then start the app that fails (fully quit first) with the proxy flag, for example:

```bash
open -a "Google Chrome" --args --proxy-server=http://127.0.0.1:8899
curl -x http://127.0.0.1:8899 https://example.com/
```

If macOS still refuses to open the program: System Settings, Privacy & Security, "Allow Anyway", or build it
yourself from `src/`.

## Let HelloSplit start the app for you (`-launch`)

Instead of two steps, give HelloSplit the program to start. It runs the proxy, starts the program with
`--proxy-server=http://127.0.0.1:8899`, and stops by itself when the program exits (and passes on the
program's exit code). The program can be a path (absolute or relative; the extension is optional on
Windows) or a command name found on `PATH`. Anything after `--` is passed to the program, and HelloSplit's
own options go **before** `-launch`.

```bash
hellosplit -launch /opt/myapp/myapp
hellosplit -y -launch myapp -- --some-flag       # name on PATH, plus an extra flag for the program
hellosplit -launch ./myapp                       # a bare name is only looked up on PATH, so use ./ for the current folder
```

```powershell
hellosplit -launch "C:\Path\To\app"              # .exe not needed
```

On macOS, give the program inside the app bundle (`MyApp.app/Contents/MacOS/MyApp`), not the `.app` folder.

**Heads-up you will see.** `-launch` only helps programs that understand the Chromium flag
`--proxy-server`: Chrome, Chromium, Edge and Electron apps (tested with one Electron app, not with all).
Other programs ignore the flag, so HelloSplit does nothing for them, or they may refuse to start.
Before starting anything, HelloSplit shows a short plain-language note with the exact command it will run,
then asks you to type `y` (or `yes`) to go on. Pressing Enter, or anything else, cancels and starts nothing.
Add `-y` (or `-yes`) to skip the question, for example in scripts or shortcuts: `hellosplit -y -launch myapp`.

**Already open?** If a program with the same file name seems to be running, HelloSplit says so: an open
app hands off to the running copy and ignores the proxy flag. It then asks "Start it anyway?" (default no),
and `-y` does **not** override this check. Close the app completely first (including tray icons and
"keep running in the background" options).

**Ctrl-C** while a program is launched: HelloSplit waits up to 5 seconds for the program to exit (it usually
gets Ctrl-C too). Press Ctrl-C again to stop sooner; the program then keeps running but no longer has a proxy.

The launched program's own console output is hidden; add `-app-output` to see it.

## Options

| Option | Default | Meaning |
|---|---|---|
| `-listen` | `127.0.0.1:8899` | address to listen on (loopback only; others are refused) |
| `-split` | `50` | bytes of the handshake in the first fragment (0 = off) |
| `-delay` | `50ms` | pause between the two fragments |
| `-log` | `hellosplit.log` | log file next to the program (`-` = no file, show on the console instead) |
| `-show-logs`, `-v` | | also print the connection log on the terminal (hidden by default; always saved to the log file) |
| `-test host` | | check a host (a name, `host:port` or URL; port 443 is used): does the network reset the normal handshake, and does splitting fix it? |
| `-launch program` | | start `program` (path or name on PATH) with the proxy flag; stop when it exits (asks first) |
| `-y`, `-yes` | | with `-launch`: answer yes automatically (does not override the "already running" check) |
| `-app-output` | | with `-launch`: also show the launched program's own console output |
| `-help`, `-version` | | usage and credits |

`-test` prints `RESULT: PASS` when the network resets the normal handshake and HelloSplit gets past it,
"no filtering detected" when that host isn't being blocked right now, and `FAIL` (exit code 1) when the host
could not be reached or splitting did not help. A bad host argument exits with code 2.

## The log

The terminal stays quiet by default: a start line and, with `-launch`, a start and a stop line. Every tunnel,
and every refused request, is written to the log file; a tunnel is logged when it closes (tunnels still open
when HelloSplit stops are logged as `shutdown`). Add `-show-logs` (or `-v`) to watch it live as well.

- **Where:** next to the program (for example `~/.local/bin/hellosplit.log`). Use an absolute path with `-log`
  to put it elsewhere. If the file cannot be written (read-only folder), HelloSplit says so and shows the log on
  the console instead. When it passes 10 MB it is moved to `<name>.1` once (one old copy is kept).
- **Format:** `CONNECT host:443  hello=1793B  split@50  ok  0.31s  up=2.3KB down=4.2KB`
- **Results:** `ok` is healthy. `tls-alert` means the server answered with a TLS alert. `RESET-from-server`
  means the network or server still reset that connection. `closed-no-data` / `client-closed` mean no reply
  arrived before one side left. `dial-failed` means the host could not be reached.

## Troubleshooting

- **"cannot listen ... in use":** a copy is already running (stop it, or use `-listen 127.0.0.1:8900`).
- **Still failing:** confirm the app was fully quit (no tray icon, no background process) and started with the
  flag; try `-split 5` or `-delay 100ms`. If `-test` says FAIL, splitting doesn't help on that network; use a VPN.
- **"-launch ... looks like it is already running":** close that program completely and run the command again.
- **Slower first connection:** each new connection waits `-delay` (50 ms) between the two fragments.

## Building from source

Needs Go 1.22 or newer (on macOS 26 or later use Go 1.24 or newer: older Go versions produce macOS programs
that the system refuses to start, with "dyld: missing LC_UUID load command"). From the `src/` folder:

```bash
go vet ./... && go test ./...                              # checks and unit tests
go build -trimpath -buildvcs=false -ldflags "-s -w" -o hellosplit .        # build for this machine
GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags "-s -w" -o hellosplit-linux-arm64 .   # another platform
```

## Limits

Handles only `CONNECT` to port 443 (request lines are limited to 16 KB, and at most 1024 tunnels are open at
once). It reshapes only the first TLS record, so it stops working if a network begins reassembling the
handshake before inspecting it. There is no idle timeout on open tunnels. Detection of an already-running
program compares the file name (Windows) or the full path (Linux, macOS), so a launcher script or `.cmd` file
that starts a different program is not recognised.

## License

MIT License, Copyright (c) 2026 Saadullah. See the `LICENSE` file. Provided "as is", without warranty.
