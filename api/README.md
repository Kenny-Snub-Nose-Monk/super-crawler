# api/ — 搜尋 API（Go）

網站搜尋與 Events 篩選的後端，跑在 Cloud Run。只用標準函式庫，沒有外部相依。

```bash
python3 scripts/export_site_data.py     # 產生 site/data（只需要跑一次，或資料有變時）
cd api && go run ./cmd/server           # http://localhost:8080，讀 ../site/data
go test ./...                           # PARITY=1 時，JS 比對不能略過
```

| 端點 | 用途 |
|---|---|
| `POST /api/search` | 搜尋頁與 Events 頁共用。`q` 是搜尋框，`filters` 是左欄的條件，兩邊同時成立 |
| `GET /api/events/{uid}` | 單一活動；重複刊登被收起來的 uid 也找得到 |
| `GET /api/health` | 目前用的資料版本 |

```bash
curl -s localhost:8080/api/search -d '{"q":"jazz this weekend","filters":{"free_only":true},"limit":5}'
```

`filters`：`keyword`、`types`、`city`、`start_after`、`start_before`（`YYYY-MM-DD` 當成台北時間整天）、`free_only`、`signup_open`、`exclude_online`、`english`、`new`。
另有 `sort`（`soonest`／`newest`）、`limit`（最多 25）、`cursor`（用上一頁的 `next_cursor`）。打錯欄位名會回 400，不會安靜地忽略。

## 行為必須與網站的 JS 一致

搬遷期間，`site/lib/search.js` 與這裡是同一套規則的兩份實作。`internal/server/parity_test.go` 讓兩邊跑同一批查詢、逐筆比對。
**先不要在這裡改搜尋行為**：等網站改呼叫 API、JS 那份與 `parity/` 刪掉之後，再處理 QA 的搜尋卡片。

## 資料

一個版本就是網站匯出的 `events.json` 與 `content.json`。設定 `DATA_BUCKET` 時改讀 Cloud Storage：

- `scripts/publish_bundle.sh <bucket>` 上傳到 `bundles/<version>/`，最後才改 `bundles/active.json`。
- API 最多每分鐘檢查一次 `active.json`，有新版就換；新版讀不到或是空的，就繼續用原本那版。
- 回滾：把 `active.json` 改指回上一版。

日誌不記查詢內容，使用者可能會把自己的稅務狀況打進搜尋框。
