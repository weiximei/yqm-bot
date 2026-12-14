# Build the Windows release and require an NSIS installer in the output directory.
$ErrorActionPreference = 'Stop'

if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
    throw 'Run this packaging script on Windows.'
}

Push-Location -LiteralPath (Join-Path $PSScriptRoot '..')
try {
    & go.exe run ./cmd/package-desktop -install-web-deps @args -require-installer
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
