#!/bin/bash
# 生成 macOS 正式构建，默认输出包含 Go Server 和 Web 的应用包及 DMG。
set -euo pipefail

if [[ $(uname -s) != Darwin ]]; then
  printf '%s\n' '请在 macOS 上运行此打包脚本。' >&2
  exit 1
fi

cd -- "$(dirname -- "$0")/.."
exec go run ./cmd/package-desktop -install-web-deps "$@"
