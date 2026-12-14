#!/bin/bash
# 打包 Linux 正式版，默认使用当前 Go 架构，可通过 -platform 指定交叉构建目标。
set -euo pipefail

cd -- "$(dirname -- "$0")/.."
desktop_arch=$(go env GOARCH)
exec go run ./cmd/package-desktop -install-web-deps -platform "linux/$desktop_arch" "$@"
