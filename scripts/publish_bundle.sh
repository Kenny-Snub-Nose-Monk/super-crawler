#!/usr/bin/env bash
# 把網站匯出的資料發布成搜尋 API 的一個版本（先跑 scripts/export_site_data.py）：
#
#     gs://<bucket>/bundles/<version>/events.json、content.json
#     gs://<bucket>/bundles/active.json      指到目前的版本，最後才寫
#
# 回滾：把 active.json 改指回上一版，API 一分鐘內就會換回去。
#
# 用法：
#     scripts/publish_bundle.sh nexus-ma-staging-data
#     DRY_RUN=1 scripts/publish_bundle.sh nexus-ma-staging-data    # 只印出會傳什麼
set -euo pipefail

BUCKET="${1:?用法：publish_bundle.sh <bucket>}"
cd "$(dirname "$0")/../site/data"

# 版本 = 匯出時間 + 內容雜湊：同樣的內容不會撞到不同的資料
STAMP="$(jq -er .generated_at events.json | tr -d ':-' | cut -c1-15)"
HASH="$(cat events.json content.json | git hash-object --stdin | cut -c1-8)"
VERSION="$STAMP-$HASH"
jq -e '.events | length > 0' events.json >/dev/null || { echo "events.json 沒有活動，不發布" >&2; exit 1; }
jq -e '.guides | length > 0' content.json >/dev/null || { echo "content.json 沒有指南，不發布" >&2; exit 1; }

run() {
  if [ -n "${DRY_RUN:-}" ]; then echo "+ $*"; else "$@"; fi
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
printf '{"version":"%s"}\n' "$VERSION" > "$TMP/active.json"

run gcloud storage cp events.json content.json "gs://$BUCKET/bundles/$VERSION/"
run gcloud storage cp --cache-control=no-store "$TMP/active.json" "gs://$BUCKET/bundles/active.json"
echo "${DRY_RUN:+（dry run，沒有真的上傳）}已發布 $VERSION"
