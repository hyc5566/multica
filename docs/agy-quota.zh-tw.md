# Antigravity（agy）額度

本文件說明繁中版如何取得並顯示 Antigravity 額度，以及每次同步上游後怎麼核對。

## 資料來源

額度只來自官方指令：

```bash
AGY_CLI_DISABLE_AUTO_UPDATE=true agy usage --output-format json
```

登入與 token 續期由 agy 處理。繁中版不讀 agy 的憑證檔或 Keychain，也不直接呼叫 Google 端點。

| 顯示位置 | 進入點 | 更新時機 |
| --- | --- | --- |
| Agent 頁用量卡片 | `ProbeProviderUsage` | 五分鐘排程、手動更新 |
| 任務額度 checkpoint | `ProbeProviderUsage` | 任務開始前、結束後 |
| 側邊欄與 runtime 頁「Quota」（上游功能） | `ProbeRateLimits` | daemon 啟動後及每十分鐘 |

兩個進入點都經過 `runAntigravityUsage`（`server/pkg/agent/antigravity_usage.go`），共用以下保護：

- agy 低於 1.5.22 時不執行，因為舊版沒有唯讀的 `usage` 子指令。
- 環境變數沿用上游的 `antigravityMissingDefaults`，和執行任務時一致，並在空的暫存目錄執行：
  - `AGY_CLI_DISABLE_AUTO_UPDATE=true`：關閉自動更新。
  - `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true`：只在 Linux 沒有可用 keyring、且有統一登入檔時設定，讓 agy 讀該檔。
  - daemon 環境已有設定時，保留原值。
- `--version` 最多 5 秒，`usage` 最多 25 秒，標準輸出最多 512 KiB。
- 輸出顯示跑過模型（`num_turns`、`conversation_id`、`denied_actions`），或輸出過長而無法確認時，丟棄結果。
  卡片、checkpoint 與「Quota」都會停用這個指令，直到 daemon 重新啟動。

runtime 使用自訂 profile 時，執行該 profile 的 agy。找不到執行檔時回報 `unavailable`，不改查其他 agy。

## 輸出格式

agy 1.6.2 與 1.6.4 都回傳兩個群組，各有兩個窗口：

| 群組 | bucket ID | `window` |
| --- | --- | --- |
| Gemini Models | `gemini-5h`、`gemini-weekly` | `5h`、`weekly` |
| Claude and GPT models | `3p-5h`、`3p-weekly` | `5h`、`weekly` |

- `remaining_fraction` 是剩餘比例，已用百分比為 `100 - remaining_fraction * 100`。
- 有消耗的窗口另有 `reset_time`。沒有就顯示重置時間未知。
- 週期只看 `window`，不從重置時間推算。
- 群組說明以 `Models within this group:` 開頭時，後面的名稱列為共用該額度的模型。其他說明不當成模型清單。

## 顯示與缺值規則

- 用量卡片依 Gemini、Claude／GPT 兩組，各顯示 5 小時與每週額度，並標示目前模型所屬的一組。
- 官方回傳其他群組（例如 Argon）時，照回傳的群組名稱與窗口顯示，不併入前兩組。
- `gemini-*-argon*` 模型對應 `gemini-argon-*`，其餘 `gemini-*` 對應 Gemini，`claude-*`／`gpt-*` 對應第三方組。
  未知模型不標示任何一組。任務額度只取所用模型那一組的窗口。
- 缺值、`disabled` 或超出 0–1 的數值維持未知，不補成 100% 或 0%。
- 四個已知窗口缺任何一個，或有窗口沒有數值、週期不明時，快照標為 `partial`，缺少的窗口顯示沒有數值的占位。
- 沒有任何 bucket、ID 空白或重複時回報 `error`。未登入時回報 `auth_required`。兩者都保留上次成功的快照。
- 超過重置時間的窗口不顯示百分比。

任務 checkpoint 的查詢時限是 8 秒，其他供應商維持 3 秒。`agy usage` 實測約 1.3–4.3 秒，用 3 秒會讓較慢的機器每次都逾時。
查詢失敗或逾時不影響任務執行。成功結果在 30 秒內共用。

## 核對方式

### 每次同步上游後

在有 agy 且已登入的機台，從 `server/` 執行：

```bash
MULTICA_RUN_REAL_AGENT_SMOKE=1 go test -tags agentintegration ./pkg/agent \
  -run '^TestAntigravityRealUsageMatchesOfficialCommand$' -count=1 -v
```

測試會執行 `agy usage --output-format json`，再逐窗比對用量卡片與「Quota」的來源資料。它只讀額度，不執行模型。
機台沒有 Go 時，在別台用 `go test -c -tags agentintegration` 建出測試檔再複製過去。

- `PASS`：窗口齊全，數值相差不超過 2 個百分點，而且至少一個窗口低於 100%。
- `SKIP`：訊息為 `NOT VERIFIED` 表示全部都是 100%，看不出數字對錯，**不算通過**。使用帳號後再測。
- `FAIL`：先看 agy 的輸出格式是否改變。

官方指令本身會在幾組數值間跳動。2026-12-23 連續查詢時，同一帳號的 Gemini 每週額度在 77.72%、78.53%、78.60% 之間來回，
所以容許小幅差距。單次差距很小時不必追查，持續偏向同一邊才需要。

### 發版換機後

執行 `agy usage --output-format json`，和畫面上的用量卡片、側邊欄「Quota」逐窗比對。看不到畫面時註明未核對，不用程式結果代替。

### 自動化測試

```bash
(cd server && go test ./pkg/agent -run 'Antigravity|ProviderUsage' -count=1)
(cd server && go test ./internal/daemon -run 'Quota|RateLimit' -count=1)
(cd server && go test ./internal/handler -run TaskQuota -count=1)   # 需要隔離的測試資料庫
pnpm --filter @multica/views exec vitest run agents/components/agent-usage-summary.test.tsx \
  agents/components/antigravity-usage.test.ts runtimes/components/runtime-quota-popover.test.tsx
```

handler 測試連不到資料庫時會整包略過並顯示成功，要確認輸出裡真的有執行測試。

## 為什麼不再直接查 Google 端點

舊做法讀取 agy 的憑證，直接呼叫 `v1internal:retrieveUserQuotaSummary`，再自行推算額度。這條路徑已移除：

- 回應內容隨主機、User-Agent 與 agy 版本改變，曾多次造成窗口缺漏。
- agy 1.5.30 改了憑證名稱，舊程式因此回報 `auth_required`。
- 端點後來只回傳逐模型的數值。2026-12-23 實測，由它推算的三個額度池都剩 100%，
  同時間 `agy usage` 的 Gemini 每週額度剩約 78%、5 小時額度剩約 94%。

不要恢復這條路徑，也不要在官方指令失敗時改用推算值。
