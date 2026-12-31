#!/usr/bin/env bash
# 只构建和测试，不调用部署工具。
set -euo pipefail
cd "$(dirname "$0")"
test -d ../../frontend/node_modules || { echo "请先在 frontend 中运行 pnpm install --frozen-lockfile" >&2; exit 1; }
test -d .work/ui/node_modules || { echo '请先按 README 准备独立源码和依赖。' >&2; exit 1; }
node bundle.cjs
(
  cd .work
  node tests/session.mjs
  node tests/components.mjs
  node test-ui.mjs
)
for name in original-bridge bridge; do
  output=webchat-bridge
  if [[ "$name" == bridge ]]; then output=webchat-edit; fi
  (
    cd "$name"
    go vet ./...
    go test -count=1 ./...
    GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o "../.work/$output" .
  )
done
(cd .work/ui && npm run build)
