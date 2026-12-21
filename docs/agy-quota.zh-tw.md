# agy 的供應商配額窗口

HYCLV-80 候選功能，基底 `zh-tw`：`b7934d3c5482b4d73d4c40f4888df365debf7c0b`。
本文件是與程式綁定的主要規格／重建指引；候選驗證不代表正式部署。

## 已查證的來源（2026-09-13，Asia/Taipei）

m5 `chy1010-linker-m5.local` 上 agy-hud plugin 0.3.3，Git HEAD
`54bced590656e7b671b87469c44273cbb1d356d9`，帶有未提交客製修改。
來源位於 `~/.gemini/config/plugins/agy-hud/runtime`；執行副本
`~/.gemini/antigravity-cli/agy-hud-runtime/runtime` 的相關檔案雜湊一致。

- `quota/cloud.js:177` 使用 `fetchAvailableModels`。
- `quota/models.js:95` 依距離重置時間是否小於 12 小時推測窗口；週額度即將重置時會誤判。
- `renderer/quota-render.js:35` 的四格解析來自未提交修改；`:127` 缺窗口補剩餘 100%，不能作為真實用量。
- 不採用這些推測、補值或 HUD 快取；模型資料相等也不是共用池證據。

另外從 `~/.local/bin/agy` 的內建 protobuf descriptor 確認
`RetrieveUserQuotaSummaryRequest/Response`、HTTP POST 與 body `*`。
該 binary SHA256：`cabadc15a61944372bede1fdff186701c17467dd9d718e97dc79283055d3c101`。
2026-09-13，由 s90 經既有 SSH 通道在 m5 記憶體內使用當地登入憑證，
POST 下列 endpoint、body `{}`，得到 HTTP 200 與以下分組。未執行模型、未寫入 m5，
未保存原始回應或憑證。此來源是 agy 使用的 Google 後端，並非保證相容的公開 API。

`https://cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary`

> 現行規則見下方「2026-11-19：agy CLI 身分與 daily 端點」，本段為歷史紀錄。

以上端點已於 HYCLV-363 修正為正式環境。2026-10-19 由 s90 透過既有 SSH、
以 Python 直接探測 m2：同一憑證查舊 `daily-cloudcode-pa.googleapis.com` 只有
第三方池，查正式 `cloudcode-pa.googleapis.com` 則取得完整四窗；在 daily 請求
補上 `loadCodeAssist` 取得的 project 仍無 Gemini 窗口。原 9/13 的 daily 來源
僅為歷史證據，不再作為預設環境。不要以 partial 就判定帳號不支援 Gemini，
也不必改回逐模型配額或推算 5hr／weekly。

| 回應 group | bucketId | window | UI 語意 |
| --- | --- | --- | --- |
| Gemini Models | gemini-5h | 5h | Google 模型共用 5 小時額度 |
| Gemini Models | gemini-weekly | weekly | Google 模型共用每週額度 |
| Claude and GPT models | 3p-5h | 5h | Claude／GPT 共用 5 小時額度 |
| Claude and GPT models | 3p-weekly | weekly | Claude／GPT 共用每週額度 |

`remainingFraction` 是剩餘比例，已用百分比為 `100 - remainingFraction * 100`。
`resetTime` 為 RFC3339；窗口只依明確的 `window`，不根據倒數時間判斷。
群組有自己的 buckets；也支援 schema 定義的頂層 buckets。各 bucket 保留獨立 ID，
不合計、平均、取第一個模型或依相同比例去重。重複 ID／無法辨識結構會回報錯誤。

## 2026-11-19：agy CLI 身分與 daily 端點

0.8.1 重建時 probe 退回通用 `antigravity/0.0.0` User-Agent 與正式主機，所有 agy runtime
只拿到 Claude／GPT 池，快照長期 partial，頁面上 Gemini 兩格只剩占位。當日由 s90 透過既有
SSH，在 mycc 與 m5 以當地登入憑證直接 POST（未執行模型、未保存原始回應或憑證）查證：

- 決定是否回傳 Gemini 群組的是 User-Agent，不是主機：通用身分在兩台主機都只有 `3p-*`；
  agy CLI 身分 `antigravity/cli/<版本> (aidev_client; os_type=…; arch=…; auth_method=consumer)`
  在兩台主機都回傳完整群組。
- agy 1.5.12 只呼叫 `daily-cloudcode-pa`（m5 近期日誌一萬三千餘次，正式主機零次）。
  daily 的 `gemini-weekly` 有實際用量與固定重置時間；正式主機同帳號顯示未使用、重置時間隨查詢時間滾動。
  因此改回 daily 主機加 CLI 身分（與 `49b4c9d510` 相同結論）。
- 新增 `Gemini 4 Argon` 群組，只有 `gemini-argon-wtu-weekly` 一個每週窗口，與 Gemini 池分開計算。
- 群組 description 為 `Models within this group: A, B` 時，probe 轉成窗口的 `models` 清單，
  頁面在每張卡片列出共用該額度的模型；其他 description（例如 Argon 的方案說明）不當成模型清單。

模型對應：`gemini-*-argon*` → Argon 池，其餘 `gemini-*` → Gemini 池，`claude-*`／`gpt-*` → 第三方池。
Task quota 依此只選取所用模型所屬池的窗口。

## 2026-12-20：agy 1.5.30 憑證改名與逐模型額度格式

更新到 0.15.0-zh-tw.1 之後，agy runtime 的額度顯示不出來，原因有兩個。

**憑證改名。** agy 1.5.30 把 Linux 的 `antigravity-oauth-token` 改名為
`antigravity-oauth-token-unified`，macOS Keychain 帳號從 `gemini`／`antigravity` 改為
`gemini`／`antigravity-unified`。新檔欄位結構不變（`token.access_token`／`refresh_token`／`expiry`）。

- Keychain 先找 `antigravity-unified`，找不到再找 `antigravity`；值可以是 `go-keyring-base64:` 或純 JSON。
- 檔案搜尋 `~/.gemini/antigravity-cli/antigravity-oauth-token*`，只認內含 access token 的 JSON。
  新舊檔都在時用 `-unified`；`antigravity-oauth-token-unified-session` 這類空檔或非憑證檔不採用。
- 續期判斷（`antigravity_refresh_available`）讀同一份選中的檔。選中的 `-unified` 過期時不改用舊檔。
- 順序仍是 Keychain → `agy-hud-token.json` → 選中的原生檔；只有全部都沒有可用憑證時才回 `auth_required`。

**額度改成逐模型格式。** `retrieveUserQuotaSummary` 只回一個「All Models」群組，
裡面是個別模型的 bucket，只有 `bucketId`／`displayName`／`remainingFraction`。群組說明：
「Gemini Pro, Gemini Flash, and Claude/GPT models have separate quota pools, each with a per-week and
per-5-hour cap; this shows the one closest to being reached.」

- probe 把個別模型歸成三個額度池：`claude-*`／`gpt-*` → `pool-3p`（Claude／GPT）、
  名稱含 `flash` 的 Gemini → `pool-gemini-flash`、其餘 Gemini（含 Gemini 4 Neon／Carbon／Hydrogen／Argon、
  Gemini 3.1 Pro）→ `pool-gemini-pro`。其他系列的模型保留成獨立窗口，快照標 partial。
- 每池顯示成員中剩餘最少的值，也就是「最接近用完的那個上限還剩多少」；`models` 列出成員的 displayName。
- 若最接近用完的 bucket 帶 `resetTime`：距現在 5 小時內視為 5 小時上限，一週內視為每週上限，
  其他不標週期。週上限即將在 5 小時內重置時會被判成 5 小時上限，這是已知限制。
  2026-12-20 在 Linux 測試機查到的回應全部剩 100%，沒有 `resetTime`，這條路徑目前只有測試覆蓋。
- 舊格式（`gemini-5h` 等帶 `window` 的 bucket）仍走原本的解析，Google 改回來時照常顯示。
- 頁面上原本 5 小時／每週兩欄改為三張池卡片，標題「Gemini Pro／Gemini Flash／其他供應商（Claude／GPT）· 共用額度」，
  窗口文字為「最接近用完的上限（5 小時或每週）」，有推斷週期時顯示「5 小時上限 · 最接近用完」或
  「每週上限 · 最接近用完」，卡片下方加一行說明。
- Task quota 依模型選池：新格式選上述三池之一，舊格式沿用 Gemini／Argon／第三方池。

**未查證的歸類。** Google 公開文件（`antigravity.google/docs/models.md`、`plans.md`）沒有寫各 Gemini 4
模型屬於 Pro 池還是 Flash 池。目前依名稱歸類，Gemini 4 全系列都算 Pro 池。同池成員在有消耗的帳號上
應該顯示相同的 `remainingFraction`；若看到 Hydrogen 等模型跟 Pro 池其他成員數值不同，就要調整
`antigravity_model_pool()` 與前端、handler 的對應。

**版本號。** User-Agent 的版本改讀 daemon 註冊的 agy 執行檔（環境變數 `MULTICA_ANTIGRAVITY_CLI_PATH`，
沒有就找 `PATH` 上的 `agy`）的 `--version`，5 秒逾時，讀不到用內建預設值（1.6.1）。
`--version` 不登入、不連網、不執行模型。

**查證紀錄（2026-12-20，Linux 測試機）。** agy 1.6.1；`~/.gemini/antigravity-cli/` 只有 `-unified` 檔與空的
`-unified-session` 檔。用本機憑證 POST daily 端點（憑證只在程式內使用，未輸出），回應為 1 個群組、
32 個模型 bucket，歸類後 Gemini Pro 15 個、Gemini Flash 9 個、Claude／GPT 8 個，三池都剩 100%。
`v1internal:retrieveUserQuota` 回 38 個 `modelId`／`tokenType`／`remainingFraction`，同樣沒有週期與重置時間。

## 顯示與缺值規則

- 舊格式：Agents 頁面顯示兩個共用池、各自 5 小時與每週窗口；目前模型所屬池的兩窗一起標示。
  逐模型格式見上一節，三池各一張卡片。
- Gemini model ID 前綴對應 Google；Claude／GPT model ID 前綴對應第三方池。
  未知模型不任意標成第一個池。未來其他供應商／獨立 bucket 原樣保留，不硬併進第三方池。
- 缺失、非數字、布林值、非有限值、超過 0–1 的 fraction、disabled 或 remainingAmount
  不轉成百分比。amount 是不同單位，不能當 fraction；UI 顯示「來源未提供可用的百分比」。
- 缺任一已知窗口或有不可用數值／未知窗口週期，快照標 partial。UI 缺窗只加無數值的占位，
  不生成假重置時間。來源完全沒有 bucket 或結構錯誤時回報 error，保留上次成功快照。
- 過重置時間隱藏百分比；超過既有快照時效或重新整理失敗時沿用既有歷史資料提示。
- 舊 daemon 回傳的模型額度仍可顯示，但不將它改稱 5 小時或週用量。
- Task quota consumers 選取所用模型對應的兩窗並標記 provider/shared，仍不是單次任務消耗。
  歷史 model-ID／tiered 快照保留原有精確比對；未知模型不暴露全部窗口。

## 重建位置與隔離

1. `server/pkg/agent/provider_usage_probe.py`：更換 Antigravity 的單一直接查詢 endpoint 與 normalizer。
   保留既有憑證、TLS、限流與錯誤處理；不引入新的憑證、帳號快取或設定欄位。
2. daemon 仍透過 `observeTaskQuota`／provider_usage dispatch 上報原有正規化格式。
   Server snapshot key 仍為 daemon + provider 或獨立 profile；UI query key 仍包含 runtime ID。
3. `packages/views/agents/components/antigravity-usage.ts` 與 `agent-usage-summary.tsx`：共用 Web／Desktop
   呈現，沿用正規化 duration、百分比、resetTime 與現有橫向捲動。en 與 zh-Hans（繁中版）新增文案。
4. `server/internal/handler/task_quota_checkpoint.go`：接上新池 ID，保留歷史快照處理。
5. 不需要 migration、額外 HTTP route、新 dependency 或 m5 plugin 修改。

既有 `MULTICA_PROVIDER_USAGE_PYTHON` 可指定 daemon 使用的直譯器；候選測試在 s90 使用
`$HOME/miniconda3/envs/hungyu/bin/python`。其餘限流/TLS 設定見
[直接配額 probe](../server/pkg/agent/provider_usage_probe.md)。

## 驗證與發布

- Python：`"$HOME/miniconda3/envs/hungyu/bin/python" -m unittest server/pkg/agent/provider_usage_probe_test.py`
- UI：`pnpm --filter @multica/views test agents/components/agent-usage-summary.test.tsx agents/components/antigravity-usage.test.ts`
- 既有隔離／重新整理：`pnpm --filter @multica/core test runtimes/provider-usage.test.ts`
- 型別：`pnpm --filter @multica/views typecheck`
- Go probe：在 server 執行 `GOMAXPROCS=2 go test -p 2 ./pkg/agent -run '^TestParseProviderUsageProbe' -count=1`。
- Handler 純測試需要先處理 `handler_test.go` 的 TestMain：`-run` 仍會執行 DB 初始化。
  本候選用 Go overlay 僅略過 TestMain DB setup，執行 TaskQuota 與 in-memory provider roundtrip，
  不連正式或預設 DB；未宣稱通過 DB 整合測試。完整套件需另備隔離資料庫。
- CLI 建置：在 server 執行 `GOMAXPROCS=2 go build -p 2 -o <候選路徑> ./cmd/multica`。
- 畫面證據是實際元件搭配合成測試資料與共用 design tokens 的瀏覽器預覽，非正式頁面截圖。

發布需另核准，並更新實際執行 agy 的 daemon（含嵌入的 probe）、Server 的 task quota consumer，
以及使用 Agents UI 的 Web／Desktop。僅改 UI 無法使舊 daemon 取得真實四窗口。
不同帳號方案或未來 schema 仍須依實際回應確認；失敗不可回退到 HUD 的推算百分比。
正式版本切換／恢復依 [Server 交接程序](server-handoff.zh-tw.md)，本候選不執行部署。

## 2026-09-13：有效登入憑證選取

讀取 Keychain 與 agy 專用檔案時，忽略已過期或無法解析有效期的憑證；有效 Keychain 優先，其次為 Terminal 更新的 agy-hud-token.json，最後為 antigravity-oauth-token。HUD 列表跳過過期項目。舊格式未記錄有效期時維持相容，仍以官方 API 的驗證結果為準。
不再拿通用 Gemini oauth_creds.json 作為 agy 憑證，避免查到其他產品／帳號的額度。不自行續期、改寫憑證或執行模型請求；所有來源失效時仍顯示 auth_required。
回歸測試涵蓋過期檔遮蔽有效HUD、過期Keychain、時區／過期邊界／格式錯誤，以及不使用通用Gemini登入。

憑證 expiry 的 Go RFC3339Nano 小數秒先正規化為六位，再解析，以相容 m2 Python 3.10；測試包含1、5、9位小數。


## 2026-09-15：HYCLV-93 到期後續期與混合版本修復

此次現場發現 m2／m5 的 App .14、daemon .12 均已安裝且運作；Multica 登入有效，
但 Google access token 到期後，額度排程持續得到 auth_required，Server 保留過期快照。
9/13 的選取修正只跳過過期來源，沒有後續續期流程；本節取代前節「不自行續期」對 daemon
排程的限制，Python 直接 probe 仍不寫入憑證。

- Python 只有在所有 access token 都無法使用，且原生 agy Keychain／專用檔案存在已到期、
  可解析 expiry 與 refresh_token 時，回傳不含秘密的續期提示；不使用通用 Gemini 登入。
- 手動／排程的內建 agy runtime 使用已註冊執行檔，固定執行一次未快取的 `models`，
  最多10秒；由原生 CLI 管理 Google 更新。它不執行模型推論，stdout／stderr 不上報。
  完成後重新查官方 quota，只有此查詢成功才更新成功快照。無憑證、無有效 refresh token、
  撤銷授權或更新失敗仍明示失敗，不能把原生命令退出0當成額度成功。
- 手動／排程總期限45秒；任務 checkpoint維持3秒，即使等待共用刷新也不能拖長任務。
  不在任務前後自動續期，不變更其他provider或custom profile的憑證行為。
- 最新zh-tw曾遺漏.14兩個既有判斷：只有真的共用池資料才補缺窗口；精確獨立model bucket
  優先於推測的共用池。已恢復並加入回歸；不是重新設計畫面。
- 一排額度卡片維持目前5h、weekly、其餘；offline仍顯示保留快照並停用手動按鈕，
  授權失敗改說明額度憑證／續期，避免宣稱整個 Agent 未登入。

沒有新DB欄位、schema migration、provider端點或相依套件。`credential_refresh_needed`
只供本地daemon判斷，既有Server忽略未知欄位即可接受結果。相容於既有.6 Server；
仍需對發布成品完成真實兩機驗證，mock通過不代表Google續期／App重開已驗收。

重建採兩條候選：最新zh-tw維護分支與從已部署.14基底c0f305ab4回補的發布候選，
後者只帶本議題修復，避免把未部署的上游升級一起帶入兩台Mac。m5原autoStart=false
另需核准改為true（autoStop=false）；此為原生偏好，並非程式版本能自行代替。

限制：不自動切換不同帳號，不因401就遍歷可能屬於其他帳號的token。Custom profile
續期未啟用；現有quota helper仍以daemon OS user取得資料，不能宣稱支援profile專屬帳號。
Google撤銷refresh grant、Keychain不可讀且無專用檔案，仍可能需要使用者授權；兩機到期後
更新、App重開、重連、CA持久性與跨至少一次真實expiry邊界的驗收均應分項記錄。

### 更新 App 後自動檢查憑證與額度

維運更新可用 [`desktop-quota-check.py`](../scripts/deploy/desktop-quota-check.py)
的 `--update-command` 包住已核准的安裝指令：安裝完成、預期版本 daemon 就緒後，
自動要求一次額度刷新，必要時沿用 `.15` 原生續期，再驗證本次結果及 Server 快照。
有效憑證直接沿用，不強制更新，也不把「有 refresh token」當作成功證據。
失敗時回傳非零退出碼，保留舊快照但不判為通過。續期授權被撤銷時仍須重新登入。

此入口供維運更新使用，並非 Electron 內建更新器已新增功能；單獨替換 App 後，
若沒有呼叫此入口，仍由既有 daemon 額度排程處理。操作與測試方式見
[部署工具說明](../scripts/deploy/README.md#desktop-update-credential-check)。
