# Build HelloSplit for every platform and assemble the release zip.
#   .\build.ps1                  vet + test + build all + package release\hellosplit.zip
#   .\build.ps1 -SkipTests       skip the unit tests
# Needs Go 1.22+ (on PATH, or at C:\Program Files\Go\bin\go.exe). Nothing here needs admin rights.
param([switch]$SkipTests)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$go = (Get-Command go -ErrorAction SilentlyContinue).Source
if (-not $go) { $go = 'C:\Program Files\Go\bin\go.exe' }
if (-not (Test-Path $go)) { throw 'Go was not found. Install Go 1.22 or newer.' }

& $go vet ./...
if ($LASTEXITCODE) { throw 'go vet failed' }
if (-not $SkipTests) {
    & $go test -count=1 ./...
    if ($LASTEXITCODE) { throw 'tests failed' }
}

# platform, arch, file name used in dist\ and (optionally) the path inside the zip
$targets = @(
    @('windows', 'amd64', 'hellosplit-windows-amd64.exe', 'windows/hellosplit.exe'),
    @('windows', 'arm64', 'hellosplit-windows-arm64.exe', $null),
    @('darwin',  'amd64', 'hellosplit-macos-intel',        'macos/hellosplit-macos-intel'),
    @('darwin',  'arm64', 'hellosplit-macos-apple-silicon', 'macos/hellosplit-macos-apple-silicon'),
    @('linux',   'amd64', 'hellosplit-linux-amd64',        'linux/hellosplit'),
    @('linux',   'arm64', 'hellosplit-linux-arm64',        $null)
)
New-Item -ItemType Directory -Force dist | Out-Null
Get-ChildItem dist -File | Remove-Item -Force
foreach ($t in $targets) {
    $env:GOOS = $t[0]; $env:GOARCH = $t[1]; $env:CGO_ENABLED = '0'
    & $go build -trimpath -buildvcs=false -ldflags '-s -w' -o (Join-Path 'dist' $t[2]) .   # -buildvcs=false: no git stamp, so builds are reproducible
    if ($LASTEXITCODE) { throw "build failed for $($t[0])/$($t[1])" }
    '{0,-8} {1,-6} -> dist\{2}' -f $t[0], $t[1], $t[2]
}
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED -ErrorAction SilentlyContinue

# assemble release\hellosplit\
$rel = Join-Path $PSScriptRoot 'release\hellosplit'
Remove-Item (Join-Path $PSScriptRoot 'release') -Recurse -Force -ErrorAction SilentlyContinue
foreach ($d in 'linux', 'windows', 'macos', 'src') { New-Item -ItemType Directory -Force (Join-Path $rel $d) | Out-Null }
$sums = @()
foreach ($t in $targets) {
    if (-not $t[3]) { continue }
    $dest = Join-Path $rel ($t[3] -replace '/', '\')
    Copy-Item (Join-Path 'dist' $t[2]) $dest
    $sums += '{0}  {1}' -f (Get-FileHash $dest -Algorithm SHA256).Hash.ToLower(), $t[3]
}
Copy-Item README.md, LICENSE $rel
Copy-Item *.go, go.mod, clienthello.bin (Join-Path $rel 'src')   # clienthello.bin is embedded into the program at build time
[System.IO.File]::WriteAllText((Join-Path $rel 'SHA256SUMS'), (($sums -join "`n") + "`n"))

# zip, with Unix permissions (0755 for the Linux/macOS programs) stored inside
Add-Type -AssemblyName System.IO.Compression
$zipPath = Join-Path $PSScriptRoot 'release\hellosplit.zip'
$fs = [System.IO.File]::Create($zipPath)
$zip = New-Object System.IO.Compression.ZipArchive($fs, [System.IO.Compression.ZipArchiveMode]::Create)
$exec = @('linux/hellosplit', 'macos/hellosplit-macos-intel', 'macos/hellosplit-macos-apple-silicon')
foreach ($f in Get-ChildItem $rel -Recurse -File | Sort-Object FullName) {
    $name = 'hellosplit/' + $f.FullName.Substring($rel.Length + 1).Replace('\', '/')
    $entry = $zip.CreateEntry($name, [System.IO.Compression.CompressionLevel]::Optimal)
    $mode = if ($exec -contains $name.Substring('hellosplit/'.Length)) { 0x81ED } else { 0x81A4 }   # 0100755 / 0100644
    $entry.ExternalAttributes = $mode -shl 16
    $es = $entry.Open(); $bytes = [System.IO.File]::ReadAllBytes($f.FullName); $es.Write($bytes, 0, $bytes.Length); $es.Close()
}
$zip.Dispose(); $fs.Close()
'zip: {0} ({1:N2} MB)  sha256 {2}' -f $zipPath, ((Get-Item $zipPath).Length / 1MB), (Get-FileHash $zipPath -Algorithm SHA256).Hash.ToLower()
