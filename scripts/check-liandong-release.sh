#!/usr/bin/env bash
# 在仓库根目录运行，检查已提交源码与实际嵌入的支付页面。
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
while read -r file; do
  git cat-file -e "HEAD:$file"
  test -s "$file"
done <<'FILES'
backend/internal/handler/liandong_assistant.go
backend/internal/service/liandong.go
backend/internal/service/liandong_bridge.go
frontend/src/views/user/LiandongNative.vue
frontend/src/views/user/useLiandong.ts
backend/migrations/436_liandong_assistant.sql
backend/migrations/437_liandong_wechat.sql
backend/migrations/438_liandong_cancel.sql
backend/migrations/439_liandong_pay_fen.sql
backend/migrations/440_liandong_activity_coupons.sql
FILES
git grep -qF 'authenticated.POST("/liandong/:action"' HEAD -- backend/internal/server/routes/user.go
git grep -qF 'v1.POST("/liandong-assistant/:action"' HEAD -- backend/internal/server/routes/user.go
git grep -qF 'liandong_display_name' HEAD -- backend/internal/handler/dto/settings.go
pages=(backend/internal/web/dist/assets/PaymentView-*.js)
test "${#pages[@]}" = 1
grep -qF 'liandong_store_pilot' "${pages[0]}"
grep -qF 'WeixinNative' "${pages[0]}"
for route in products order check cancel; do
  grep -rqF --include='*.js' "/liandong/$route" backend/internal/web/dist/assets
done
if [[ $# == 1 ]]; then
  for marker in '/liandong-assistant/:action' '/liandong/:action' 'LIANDONG_ASSISTANT_TOKEN' '440_liandong_activity_coupons.sql' "$(basename "${pages[0]}")"; do
    LC_ALL=C grep -aqF "$marker" "$1" || { echo "程序缺少 $marker" >&2; exit 1; }
  done
fi
