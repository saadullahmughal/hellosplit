# Build HelloSplit for every platform into .\dist (the PowerShell twin of "build.sh all").
#   .\build.ps1                  vet + test + build all platforms into dist\
#   .\build.ps1 -SkipTests       skip the unit tests
# Release archives are made by GoReleaser in CI, not by this script (see RELEASING.md).
# Needs Go 1.27+ (on PATH, or at C:\Program Files\Go\bin\go.exe). Nothing here needs admin rights.
param([switch]$SkipTests)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$go = (Get-Command go -ErrorAction SilentlyContinue).Source
if (-not $go) { $go = 'C:\Program Files\Go\bin\go.exe' }
if (-not (Test-Path $go)) { throw 'Go was not found. Install Go 1.27 or newer.' }

& $go vet ./...
if ($LASTEXITCODE) { throw 'go vet failed' }
if (-not $SkipTests) {
    & $go test -count=1 ./...
    if ($LASTEXITCODE) { throw 'tests failed' }
}

# platform, arch, file name used in dist\
$targets = @(
    @('windows', 'amd64', 'hellosplit-windows-amd64.exe'),
    @('windows', 'arm64', 'hellosplit-windows-arm64.exe'),
    @('darwin',  'amd64', 'hellosplit-macos-intel'),
    @('darwin',  'arm64', 'hellosplit-macos-apple-silicon'),
    @('linux',   'amd64', 'hellosplit-linux-amd64'),
    @('linux',   'arm64', 'hellosplit-linux-arm64')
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
