# HelloSplit usage guide

This guide is the same for every platform and ships inside every release download as `USAGE.md`. How to
download, check and start the program on your system is in the `README.md` next to it. In the commands below,
`hellosplit` means the program you downloaded (`hellosplit.exe` on Windows); use its full path if it is not on
your `PATH`.

## Let HelloSplit start the app for you (`-launch`)

Instead of two steps (start the proxy, then start the app with the proxy flag), give HelloSplit the program to
start. It runs the proxy, starts the program with `--proxy-server=http://127.0.0.1:8899`, and stops by itself
when the program exits (and passes on the program's exit code). The program can be a path (absolute or relative;
the extension is optional on Windows) or a command name found on `PATH`. Anything after `--` is passed to the
program, and HelloSplit's own options go **before** `-launch`.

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

## Limits

Handles only `CONNECT` to port 443 (request lines are limited to 16 KB, and at most 1024 tunnels are open at
once). It reshapes only the first TLS record, so it stops working if a network begins reassembling the
handshake before inspecting it. There is no idle timeout on open tunnels. Detection of an already-running
program compares the file name (Windows) or the full path (Linux, macOS), so a launcher script or `.cmd` file
that starts a different program is not recognised.
