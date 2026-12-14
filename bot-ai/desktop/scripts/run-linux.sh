#!/bin/bash
# 从任意目录启动 Linux 源码版，Desktop 入口负责 Web 热更新和连接本机服务。
set -euo pipefail

if [[ $(uname -s) != Linux ]]; then
  printf '%s\n' '请在 Linux 桌面环境中运行此脚本。' >&2
  exit 1
fi

cd -- "$(dirname -- "$0")/.."
if [[ ! -x ../web/node_modules/.bin/vite || ! -x ../web/node_modules/.bin/vue-tsc ]]; then
  npm --prefix ../web ci
fi

exec go run ./cmd/run-desktop "$@"
