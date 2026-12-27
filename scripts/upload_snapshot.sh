#!/usr/bin/env bash
# 把這次抓取的結果另存一份到 Cloud Storage：
#
#     gs://<bucket>/snapshots/<commit 時間>-<commit>/events.jsonl
#     gs://<bucket>/snapshots/<commit 時間>-<commit>/tax/...
#     gs://<bucket>/snapshots/latest.json      指到最新一份
#
# 每次抓取一個資料夾，只新增不覆蓋；latest.json 最後才寫，所以讀的人不會讀到傳一半的快照。
# 要退回上一週，把 latest.json 改指到舊的資料夾就好。
#
# 用法：
#     scripts/upload_snapshot.sh nexus-ma-staging-data
#     DRY_RUN=1 scripts/upload_snapshot.sh nexus-ma-staging-data    # 只印出會傳什麼
set -euo pipefail

BUCKET="${1:?用法：upload_snapshot.sh <bucket>}"
cd "$(dirname "$0")/.."

# 名稱取自最後一個動到 data/ 的 commit：同一份資料重跑，會寫到同一個資料夾
COMMIT="$(git log -1 --format=%H -- data)"
STAMP="$(TZ=UTC git log -1 --date=format-local:%Y%m%dT%H%M%SZ --format=%cd "$COMMIT")"
NAME="$STAMP-${COMMIT:0:7}"
DEST="gs://$BUCKET/snapshots/$NAME"

[ -s data/events.jsonl ] || { echo "data/events.jsonl 是空的，不上傳" >&2; exit 1; }
if ! git diff --quiet HEAD -- data; then
  echo "data/ 有還沒 commit 的變更，快照名稱會對不上內容，不上傳" >&2
  exit 1
fi

run() {
  if [ -n "${DRY_RUN:-}" ]; then echo "+ $*"; else "$@"; fi
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
printf '{"snapshot":"%s","commit":"%s","events":%d}\n' \
  "$NAME" "$COMMIT" "$(wc -l < data/events.jsonl)" > "$TMP/latest.json"

run gcloud storage cp data/events.jsonl "$DEST/events.jsonl"
run gcloud storage rsync --recursive data/tax "$DEST/tax"
run gcloud storage cp --cache-control=no-cache "$TMP/latest.json" "gs://$BUCKET/snapshots/latest.json"
echo "${DRY_RUN:+（dry run，沒有真的上傳）}已上傳 $DEST"
cat "$TMP/latest.json"
