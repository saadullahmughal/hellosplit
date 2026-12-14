# HelloSplit for Windows

A tiny local proxy that splits the first TLS record of every HTTPS connection into two valid records,
then passes everything else through untouched.

**Why:** some networks reset HTTPS connections when a browser-style TLS handshake arrives in one piece.
Sending the identical handshake bytes in two records gets past filters that only inspect the first chunk.
HelloSplit never decrypts or modifies your traffic, needs no admin rights, no certificates and no system
changes, listens on loopback (`127.0.0.1`) only, and never logs payloads. It is not a VPN.

Developed by Saadullah. Design, code and testing assistance from Claude (Anthropic).

## What's in this download

```
hellosplit.exe   the program (one file, nothing else to install)
README.md        this file
USAGE.md         options, -launch, the log, troubleshooting and limits
LICENSE          MIT License
```

This is the Windows build; your download is named `hellosplit_<version>_windows_amd64.zip` (Intel/AMD, which
is what most PCs have) or `hellosplit_<version>_windows_arm64.zip` (ARM PCs). Other platforms and the source
code are on the [Releases page](https://github.com/saadullahmughal/hellosplit/releases) and in the
[repository](https://github.com/saadullahmughal/hellosplit).

## Check the download (optional but recommended)

Download `checksums.txt` from the same release page. In PowerShell, in the folder with the zip:

```powershell
(Get-FileHash .\hellosplit_*_windows_amd64.zip).Hash      # compare with the matching line in checksums.txt (case-insensitive)
```

## Run

Extract the zip (right-click, Extract All), open PowerShell in the extracted folder and run:

```powershell
.\hellosplit.exe -test example.com          # use the host that fails for you
.\hellosplit.exe                            # run the proxy; leave the window open
```

Then start the app that fails (fully quit first) with the proxy flag:

```powershell
& "C:\Path\To\app.exe" --proxy-server=http://127.0.0.1:8899
```

Or let HelloSplit start the app and stop with it: `.\hellosplit.exe -launch "C:\Path\To\app"` (see "`-launch`"
in `USAGE.md`).

For a shortcut, append the flag to the shortcut's Target. To run HelloSplit from anywhere, copy `hellosplit.exe`
to a folder that is already on your PATH.

**SmartScreen.** Windows may show a "Windows protected your PC" prompt for an unsigned program: choose "More info",
then "Run anyway". You can also build it yourself from the source (see the repository).

## More

Everything else (all options, the log format, troubleshooting, limits) is in `USAGE.md`.
`.\hellosplit.exe -help` prints a short summary. HelloSplit is released under the MIT License (`LICENSE`),
provided "as is", without warranty.
