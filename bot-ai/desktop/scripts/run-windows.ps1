# 从任意目录启动 Windows 源码版，Desktop 入口负责 Web 热更新和连接本机服务。
$ErrorActionPreference = 'Stop'

if ([Environment]::OSVersion.Platform -ne [PlatformID]::Win32NT) {
    throw 'Run this script on Windows.'
}

Push-Location -LiteralPath (Join-Path $PSScriptRoot '..')
try {
    if ((-not (Test-Path -LiteralPath '../web/node_modules/.bin/vite.cmd' -PathType Leaf)) -or
        (-not (Test-Path -LiteralPath '../web/node_modules/.bin/vue-tsc.cmd' -PathType Leaf))) {
        & npm.cmd --prefix ../web ci
        if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    }

    & go.exe run ./cmd/run-desktop @args
    exit $LASTEXITCODE
} finally {
    Pop-Location
}
