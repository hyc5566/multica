# Multica 繁中版修改特點與 merge 後核對清單

每次把上游合入 `zh-tw` 後，依本頁逐項檢查。先記錄 merge 前的 `zh-tw`、本次上游及 merge 結果的 SHA。按附錄找出各項檔案與接點，比對本次上游和 merge 結果，並執行該項驗證。碰到同一檔案承載多項行為時，各項都要核對。用「編號｜結果｜驗證方式與證據｜需處理的差異」留在該次同步單。

- **保留**：merge 後符合確認過的行為，記下通過的驗證。
- **已修回**：記下被覆蓋的行為、修正提交及重驗結果。
- **需裁決**：列出變動、影響及待決定事項。未能執行的必要驗證一併註明，交 hungyu 裁決後再確認該項。

新增、變更或退場任何繁中版專屬功能時，在**同一個 PR**更新本頁的行為、接點、驗證與檔案歸屬。各項行為以 2026-12-21 的 HYC-409 裁示為準。驗證步驟供後續同步使用。涉及資料庫、更新交易或實機操作時，使用隔離測試環境，正式操作依各維運程序的授權條件。

[舊維護說明](zh-tw-maintenance.md)保留重建歷史與功能背景。遇到歷史記載與目前樹狀內容不同時，以下列明查核基準及差異。

## 1. 語系與預設語言

- **目的**　保留臺灣繁體介面、上游語系支援及已儲存的使用者偏好。
- **hungyu 要的行為**　已確認。Web 新訪客在無有效偏好 cookie 時預設 `zh-Hant`，HTML 語言公布為 `zh-TW`，明確選過其他語言的訪客保留其偏好。`zh`、`zh-CN`、`zh-Hans`、`zh-TW` 及已儲存的舊中文偏好都載入 `zh-Hant`，原儲存值不改寫；語言選單只列一個中文選項。共用 Views 仍支援上游其餘語系。介面使用「任務」、「執行」、「時間軸」、`Agent` 和 `artifacts` 等既有譯名。
  上游的 `zh-Hans`、`zh-Hant` 語系檔與上游保持一致，不直接改字。臺灣用語只放在疊加層，載入時套用到 `zh-Hant`，優先順序為整句覆寫、術語表、上游原文。整句覆寫記下上游原始字串，供上游變更時核對。繁中版專屬的 key 放在 `additions.json`。未經確認的字詞不加入疊加層。
- **涉及的檔案**　見[附錄第 1 項](#files-01)的專屬／上游檔案清單。
- **上游接點**　Web proxy、登入／入口路由、request locale、HTML lang、入口頁字典、Core 的 `pick-locale.ts`、`locale-overlay.ts` 與 `zh-tw-glossary.json`、Views 的 `taiwan-locale-overlay.ts` 與 `locales/zh-tw/`、Mobile 的 `lib/i18n/resources.ts` 與 `locales/zh-tw/overlay.json`，以及桌面語系預期。合併時兩個中文語系目錄直接採用上游版本，其餘語系吸收上游新增 key、插值、複數規則及新語系，並保留繁中版功能新增的跨語系 key。文件站的臺灣用語內容位於 `/docs/zh`，入口頁的 `zh-Hant` 連結指向該處。
- **merge 後驗證**　執行 `ZH_TW_REPORT=zh-tw-report.json pnpm check:zh-tw`，報告中的 `simplified` 與 `interpolation` 應為空，並逐項處理 `overlays` 列出的上游原文變更、已刪除的 key、與上游撞名的 key 及術語表改動。再執行 `pnpm --filter @multica/web exec vitest run lib/locale-routing.test.ts lib/landing-locale-path.test.ts lib/docs-href.test.ts proxy.test.ts`、`pnpm --filter @multica/views exec vitest run locales`、`pnpm --filter @multica/core exec vitest run i18n` 與 `pnpm --filter @multica/mobile exec vitest run lib/i18n`。在乾淨瀏覽器開首頁、登入頁及任務詳情，再選英文重載。核對預設繁中、`lang="zh-TW"`、英文偏好以及 PR、喚醒、時間軸和附件文案。
- **相關單號**　HYCLV-64、HYCLV-202、HYC-404、HYC-410。

## 2. 中文文件與產品支援入口

- **目的**　讓繁中使用者從文件站、說明選單、回饋及 GitHub 入口找到本分支的內容。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。文件站的中文內容、導覽及站點中繼資料維持臺灣用語。共用說明、GitHub 星標、回饋與主題指南使用繁中 fork，下載及更新歷程使用站內入口。Help 與加星提示都開啟 fork 供手動加星。點擊後維持原星標狀態，因為 Web relay 與 Desktop bridge 的一鍵操作只支援上游 repository。中文文件站的內文連結須對應翻譯後的錨點。Weixin 指南仍走依目前語言解析的上游文件。
- **涉及的檔案**　見[附錄第 2 項](#files-02)的專屬／上游檔案清單。
- **上游接點**　Docs locale registry 和 MDX 導覽、Docs/Web 中繼資料、Views 的 help links、回饋、外觀及頻道對話框，以及 GitHub 星標的目的地與 bridge 可用性判斷。
- **merge 後驗證**　檢查 README、文件站中文導覽、安裝 runtime 指南、Help、回饋、主題指南與兩種頻道指南的目的地。分別從 Web 與 Desktop 測試 Help 和加星提示，確認只打開 fork，並檢查中文文件的交叉連結。執行 `pnpm --filter @multica/views exec vitest run layout/help-launcher.test.tsx star-prompt/star-prompt.test.tsx settings/components/messaging-channels.test.tsx`。
- **相關單號**　HYCLV-64、HYCLV-202、HYC-404、HYC-444。

## 3. Desktop 識別、圖示與 deep link

- **目的**　隔離繁中 App 的應用程式識別與資料目錄，維持 Web 登入交接。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。打包名稱為「Multica 繁中版」，bundle ID 為 `ai.multica.desktop.zh-tw.local`，App 的可執行檔由同一打包名稱決定。正式 App 以該名稱設定 `appData` 下的 `userData`，開發模式使用獨立路徑。兩版可並存，`multica://` 共用 scheme 由作業系統選擇處理者。macOS 套件用 ICNS，Dock 執行時及 Linux 尺寸資產沿用同一套圖示。
- **涉及的檔案**　見[附錄第 3 項](#files-03)的專屬／上游檔案清單。
- **上游接點**　Electron builder 的產品名、scheme、ICNS、macOS 最低版本及 `main/index.ts` 的單一實例鎖與繁中資料目錄。鎖取得後才載入 `main/main-app.ts`，由它處理登入與多視窗 deep link。
- **merge 後驗證**　比對 builder YAML、`main/index.ts` 的 `PACKAGED_APP_NAME`、`app.setPath` 和 scheme，檢查 `index.test.ts` 是否在載入主程式前先設定資料目錄及取得鎖。執行 Desktop 的 `desktop-deep-link.test.ts` 與 `App.auth-deep-link.test.tsx`。在隔離 Mac 核對既有 App 的 `Info.plist`、資料目錄、登入交接及 Dock／Finder 圖示。
- **相關單號**　HYC-26、HYCLV-202。權限提示的既有調查見 [Desktop 權限調查](desktop-permissions.zh-tw.md)。

## 4. 建置、版本與產物身分

- **目的**　讓 Server、CLI、LAN 與 macOS App 的發行能回溯到同一份原始碼。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。`scripts/zh-tw-version.mjs` 以 HEAD 和指定上游的實際 merge-base 找最近正式上游 tag，推算 `X.Y.Z-zh-tw.N+up.<七位上游 SHA>`。繁中序號受既有發行 tags 約束，同號重建須指向相同提交和基底，Desktop package 版本及顯式覆寫須與推算一致。本次快照的 Desktop package 版本為 `0.17.0-zh-tw.1+up.fa74937`。Apple Silicon 建置使用繁中 builder 及 ad hoc 簽章，App 內附同源 CLI。CLI 可驗證完整 build commit，發行腳本檢核二進位身分。
- **涉及的檔案**　見[附錄第 4 項](#files-04)的專屬／上游檔案清單。
- **上游接點**　Desktop package、打包及 bundle CLI 腳本、`Makefile`、容器 ldflags、LAN 設定、CLI 版本欄位和已發布 tags。
- **merge 後驗證**　準備完整 tag 快照後，執行 `node scripts/zh-tw-version.mjs --upstream <已釘選上游SHA> --json` 與 `node --test scripts/zh-tw-version.test.mjs apps/desktop/scripts/bundle-cli.node-test.mjs`。比較輸出的 HEAD、merge-base、版本和預備產物的完整 build commit。
- **相關單號**　HYC-26、HYC-39、HYC-92、HYC-444。參考 [既有維護說明](zh-tw-maintenance.md)。

## 5. 統一更新、App 協調器與頻道

- **目的**　使 App、內附 CLI 與 Desktop 管理的 daemon 成套更新，交易在重啟後可驗收與回復。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。`latest.json` 由繁中發行來源發佈，舊 `desktop` 保持空物件，支援協定的 App 使用 `coordinated_desktop`，舊客戶端需先完成明示導入。正常退出或明示重新啟動才進入安裝。App 協調器持久記錄閘門、交換、重啟、驗收和回復。驗收包含實際執行檔及完整提交、原 profile／daemon／Server 和 runtime 集合、三次新 heartbeat、恢復領取後的任務收據。HTTP 批次 heartbeat 只將成功回覆的 runtime 計入更新驗收。保留目前與前一版受管產物，驗收後才清理較舊且有歸屬的產物。版本判斷接受 `+up.<sha>`。
- **涉及的檔案**　見[附錄第 5 項](#files-05)的專屬／上游檔案清單。
- **上游接點**　Desktop quit、更新 IPC、preload、設定與通知、CLI update 入口、`server/internal/daemonupdate/`、發行 manifest、updater、頻道相容及 daemon 批次 heartbeat 的逐 runtime 回覆。共用的 daemon gate 見第 6 項。
- **merge 後驗證**　跑 Desktop 的 `zh-tw-app-update*.test.ts`、`zh-tw-update-controller.test.ts`、`zh-tw-update-swap.test.ts`、`version-decision.test.ts`，及 `node --test scripts/lan-release/stage-latest.test.mjs`。用 `TestUpdateAttestationHealthCountsAcknowledgedHeartbeats` 與 `TestDaemonHeartbeatBatch_AnswersEachRuntime` 核對批次回覆與 runtime 計數。依 [配套更新維護](unified-update.zh-tw.md) 在隔離 Mac 驗證新版接受、已起動候選接手、重啟續跑、回復及舊客戶端空頻道。
- **相關單號**　HYC-26、HYC-39、HYC-444。

## 6. Daemon 維護與受管換版

- **目的**　換版時持續排流、保留工作狀態，並保護受管與既有獨立安裝的權責。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。維護 gate 按 profile 持久保留，暫停領新工作並等在途工作排空，仍可回報狀態。Linux 無 App 端走受管 systemd 交易，驗明帳號、程序、執行檔、服務及 profile 後換檔，失敗走經核實的回復。Linux 安裝器的動態健康埠與舊 `daemon.endpoint.json` 仍相容。終態回報的持久佇列保有 runtime 與完成時間，以便重送並建立收據。現有 macOS `launchd-pinned` 安裝保留 profile 預約與本機協定防護，Desktop 只連線。獨立釘選的 daemon 維持由原管理者重啟。新裝依 HYC-26 走配套更新。
- **涉及的檔案**　見[附錄第 6 項](#files-06)的專屬／上游檔案清單。
- **上游接點**　daemon claim、health、lifecycle manager、profile lock、終態佇列與 CLI supervisor；Desktop daemon manager 同時承載第 5、8、15 項；Python updater 的交易與驗收接點見維運文件。
- **merge 後驗證**　跑 `maintenance_gate_test.go`、`lifecycle_manager_test.go`、`terminal_report_queue_test.go`、`cmd_daemon_endpoint_test.go`。依 [Daemon 維護](daemon-maintenance.zh-tw.md) 的參數準備兩個測試 binary，以 `scripts/deploy/test_update_daemon.py` 演練。另依 [既有 Mac 釘選防護](macos-pinned-daemon.zh-tw.md) 的驗收步驟，在隔離環境檢查排空、重啟、閘門保留、健康驗證失敗後回復，以及 Desktop 開關時釘選 profile 保持受管。
- **相關單號**　HYC-26、HYC-381、HYC-395。

## 7. Agent CLI、模型清單與登入復原

- **目的**　讓 daemon 維護已安裝的 provider CLI，提供每個 runtime 正確的模型與故障提示。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。daemon 啟動及主機本地時間 00:00／12:00 嘗試更新支援且已驗明來源的 Claude／Codex，等閒置再取得 claim barrier 與帳號鎖，保持 heartbeat。Claude 私有安裝及符號連結目的地受帳號家目錄限制，其他未知安裝和 custom profile 維持原狀。註冊／heartbeat 有節流地刷新模型，Codex 的備援目錄不覆蓋最近成功清單。支援的 Linux GNOME 內建 CLI 在認證失效可引導登入，重試條件含尚未執行工具、未取消且清理已確認。其他情境顯示手動登入指引。
- **涉及的檔案**　見[附錄第 7 項](#files-07)的專屬／上游檔案清單。
- **上游接點**　daemon probe、runtime registration、claim、health、provider 認證及任務重試；Server model catalog、服務端快取及 Redis 預約。
- **merge 後驗證**　按 [Agent CLI 維護](agent-cli-maintenance.zh-tw.md) 使用假 CLI 跑 `agent_cli_update_test.go`、`agent_maintenance_test.go`、`provider_auth_test.go`、`codex_model_refresh_test.go`。用隔離 DB／Redis 跑 `runtime_model_catalog_test.go` 的註冊與 heartbeat 相關測試，確認測試實際執行。手動檢查 [認證復原](daemon-provider-auth-recovery.zh-tw.md) 路徑。
- **相關單號**　HYCLV-159、HYCLV-481。

## 8. LAN 信任與 CA 輪替

- **目的**　讓 Desktop、CLI、daemon 及其啟動的 Agent 信任自架 TLS，保留外部 HTTPS 驗證。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。Desktop 保有內附及可輪替的 CA，核對清單與資產後才套用。受 Desktop 管理的 daemon 等閒置才更新信任，釘選 daemon 維持由其管理者處理。CLI 把自架 CA 和系統根憑證合用，任務子程序繼承所需 CA；custom env 的保留命名空間防護仍生效。provider HTTPS probe 另保留公用根與 hostname 驗證。
- **涉及的檔案**　見[附錄第 8 項](#files-08)的專屬／上游檔案清單。
- **上游接點**　Desktop trust／health／spawn、CLI TLS transport、daemon 組裝 task env（包含平台分支）、LAN installer、Caddy 信任資產與發行清單。
- **merge 後驗證**　跑 Desktop 的 `lan-trust.test.ts`、`lan-ca-update.test.ts`、`lan-trust-update.test.ts`，以及 `server/internal/cli/tls_test.go`、`server/internal/daemon/zhtw_launcher_test.go`、`node --test scripts/lan-release/install-tls.test.mjs`。用測試 CA 核對合法輪替、雜湊錯誤、閒置切換及對公用根的相容。
- **相關單號**　HYCLV-106、HYCLV-342。參考 [CA 自動更新](app-ca-updates.zh-tw.md)。

## 9. Provider usage 與額度快照

- **目的**　在 Agent 頁呈現 Claude、Codex、Antigravity 的最近有效帳戶額度。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。由 daemon 查詢，Server 留存正規化快照，頁面 GET 讀取快取。註冊與五分鐘排程共用預約，手動更新共用 60 秒冷卻並遵守更長的 Retry-After。失敗、缺窗或離線時保留最近成功觀測，已越過重置時間的窗不呈現百分比。Claude 支援 macOS 認證備援，Codex 無可用百分比的回應拒絕寫成成功。Antigravity 只讀官方 `agy usage --output-format json`，依 Gemini、Claude／GPT 兩組顯示 5 小時與每週額度，官方另外回傳的群組（例如 Argon）照回傳內容顯示，缺值及未知模型維持未知。與上游「Quota」共用同一個查詢函式及其保護：版本下限、關閉自動更新、逾時、輸出上限，以及輸出顯示跑過模型就停用。
- **涉及的檔案**　見[附錄第 9 項](#files-09)的專屬／上游檔案清單。
- **上游接點**　daemon probe dispatch、Server 路由與 refresh job、runtime 存取權與 scope、protocol pending work、快照 schema、Agent usage card。Antigravity 的接點是上游 `rate_limit_probe.go` 的 `probeAntigravityRateLimits`，它改為呼叫繁中版的 `runAntigravityUsage`，上游若修改探測流程或保護條件，要併入後者。已發行的 migrations 與清除順序見第 10、11 項。
- **merge 後驗證**　用 fixtures 跑 `(cd server/pkg/agent && python3 -m unittest provider_usage_probe_test)`、`antigravity_usage_test.go`、`rate_limit_probe_test.go`、`provider_usage_refresh_job_test.go`、`runtime_provider_usage_snapshot_test.go`、`agent-usage-summary.test.tsx`、`antigravity-usage.test.ts` 與 `runtime-quota-popover.test.tsx`。核對離線快照、手動倒數、錯誤保留、缺窗與未知模型。**每次同步上游後**，在有 agy 的機台執行 `agy usage --output-format json`，和用量卡片的來源資料逐窗比對（可用 [agy 額度核對](agy-quota.zh-tw.md#核對方式)的測試一次完成）。至少一個窗口低於 100% 才算驗過數字，全部都是 100% 時記為「未驗證」。**發版換機後**，再和用量卡片、底部列「Quota」的畫面數字逐窗比對。
- **相關單號**　HYCLV-80、HYCLV-93、HYCLV-292、HYCLV-363、HYC-406。

## 10. 任務額度 checkpoint 與 Chat 每次執行用量

- **目的**　同時呈現單次執行的 token 計量與執行前後的帳戶額度觀測。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。開始／結束處理觀測，逾時或回報失敗仍保留任務本身結果。任務歷史與 Chat 回覆／會話摘要呈現 token 明細及 checkpoint，明示帳戶共用、重疊執行、過時與重置跨窗，缺值維持未知。模型額度用回報中的模型身分比對。agy 依模型選取 Gemini、Claude／GPT 或官方另外回傳的 Argon 群組，取該組的 5 小時與每週窗口，沒有對應時保留未知。agy 的查詢時限為 8 秒，其他供應商為 3 秒，逾時不影響任務。原始觀測、時 rollup、日 rollup 與 checkpoint 依 180 天／13 個月／25 個月保留，刪除工作區會清除相關資料。
- **涉及的檔案**　見[附錄第 10 項](#files-10)的專屬／上游檔案清單。
- **上游接點**　daemon runner 前後鉤子、Server checkpoint 路由、任務歷史／Chat hydration、按工作區與會話 ID 讀取 Chat 詳情、WS 失效重讀、schema、工作區刪除、UI 比較及 CSV。
- **merge 後驗證**　跑 `task_quota_test.go`、`task_quota_checkpoint_test.go`、`workspace_delete_manifest_test.go`、`task-quota-comparison.test.ts`、`chat-quota.test.ts`、`issue-runs-dialog.test.tsx`。用隔離資料驗證重疊、相同觀測、跨重置窗、缺值、Chat 分頁與 CSV，確認額度變動標成帳戶觀測。Antigravity 的來源數字依第 9 項核對。
- **相關單號**　HYCLV-27、HYCLV-80、HYCLV-202、HYC-406。參考 [既有維護說明](zh-tw-maintenance.md) 的 checkpoint 與 Chat 段落。

## 11. Server 平順切換與 migration 帳本

- **目的**　以穩定入口切換 Server，並使既有繁中資料庫的遷移帳本可辨識。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。同 schema 時遵循預覽、候選 readiness、切流、舊版 drain 和流量回復程序；schema 有變時另依遷移計畫與可還原備份驗收。保留已發行的繁中 451–462 migration 完整檔名和內容。曾發行的 `757_agent_tool_details_visibility` 能對應改號的 `761_agent_tool_details_visibility`，loader 與 Server readiness 一致辨識。
- **涉及的檔案**　見[附錄第 11 項](#files-11)的專屬／上游檔案清單。
- **上游接點**　`CLAUDE.md`、`scripts/deploy/server-handoff.py`、候選健康檢查、Caddy／Compose、`cmd/migrate`、migration lint 及 readiness 帳本比對。
- **merge 後驗證**　以 `python3 scripts/deploy/test-server-handoff.py <舊測試映像> <候選測試映像>` 演練，另跑 `TestServerHealthReadyHandlerMigrationAlias`，用隔離 DB 驗證空帳本與舊帳本，確認已發行 SQL 沒有被重新執行。按 [Server 平順切換](server-handoff.zh-tw.md) 驗證同 schema 預覽及切回程序。
- **相關單號**　HYCLV-66、HYCLV-88、HYC-92。帳本相容提交見 `30a6729fdb`、`f3c71c47e3`。

## 12. Download 頁與自架安裝

- **目的**　使自架使用者能從本實例下載適用的 App／CLI，並選對服務和平台。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。Download 使用可配置的 release source，只顯示該版本有的資產及對應平台命令。自架 daemon 安裝使用服務端提供的 installer URL 與 setup target，缺設定就顯示未就緒。自架下載端點帶指定的內容型別與 UTF-8，發行下載頁簡介來自同版 release notes，產物與 checksum 就緒後才切頻道。既有自架 CLI URL 偏好會保留，CLI 有繁中版預設並仍可明示選公開 Cloud。
- **涉及的檔案**　見[附錄第 12 項](#files-12)的專屬／上游檔案清單。
- **上游接點**　Landing Download client、release asset parser、`/config`、Core install command builder、UI setup dialogs、Next.js selfhost header／routing、CLI setup 與 LAN publish 入口。
- **merge 後驗證**　跑 Web 的 `download-client.test.tsx`、`github-release.test.ts`、`parse-release-assets.test.ts`，以及 Core 的 `runtimes/commands.test.ts`、`TestTaiwanSetupDefaultsAndExistingURLs` 和 `bash scripts/install-selfhost.test.sh`。用假 release 檢查平台缺資產、缺安裝設定、URL 指向、下載 MIME／charset 及兩版簡介更新。
- **相關單號**　HYC-26、HYC-101。參考 [自架安裝](lan-installation.zh-tw.md)、[發佈程序](getting-started-publishing.zh-tw.md)。

## 13. Mika、onboarding 與新工作區文案

- **目的**　讓伺服器新建的引導及 UI 模板使用繁中術語。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。中文 Mika 開場、起始互動、引導與自動產生的工作區名稱使用臺灣用語，Mika 角色保留 Chief of Staff，產品角色稱 Agent。使用者自訂名稱與既有工作區內容保留。
- **涉及的檔案**　見[附錄第 13 項](#files-13)的專屬／上游檔案清單。
- **上游接點**　Server Mika 內建 Agent、開場 locale／插值與 onboarding handler，Views 引導模板及工作區名稱產生器。
- **merge 後驗證**　跑 `mika_onboarding_opening_test.go`、`mika_onboarding_endpoint_test.go`、`step-welcome.test.tsx`；用測試帳戶看預設中文和英文各一次的開場、範例工作及新工作區命名。
- **相關單號**　HYCLV-64、HYC-101。文字契約見 [既有維護說明](zh-tw-maintenance.md)。

## 14. CLI 互動文案及回傳契約

- **目的**　保留繁中後續操作提示，使終端機使用者能區分登入與連線問題。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。CLI 登入後提示「執行 'multica daemon start' 以啟動本機 Agent 執行環境」。Token 登入區分未授權和網路／憑證問題，後者保留已儲存配置。CLI 仍含英文訊息，結構化輸出與上游相容。更新與 launcher 依呼叫者的有效特定 exit code 回傳。
- **涉及的檔案**　見[附錄第 14 項](#files-14)的專屬／上游檔案清單。
- **上游接點**　CLI login／auth／setup、`cli.WithUserMessage`、exit code 分類、Web／Desktop 貼出的命令。
- **merge 後驗證**　跑 `cmd_login_test.go`、`cmd_setup_auth_test.go`、`cmd_update_test.go`。用 mock 請求核對 401 和信任錯誤兩種輸出，並檢查成功提示寫到 stderr。
- **相關單號**　HYCLV-64、HYC-404。auth status 歷史回歸提交 `dcb04e14aa`。

## 15. Desktop 每機器憑證與登入交接

- **目的**　維持每部 Desktop 對自己的 daemon 憑證負責，保留跨裝置登入與輪替的正常行為。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。Desktop 辨認目前機器、使用者及 Server 歸屬的 token，設定頁可用本機輪替流程替換自己的 token，其他機器維持各自的 token。釘選 profile 由原管理者掌控。Desktop 結束時只處理受自己管理的 daemon。Web callback 的測試保留 OAuth 授權碼單次交換預期。
- **涉及的檔案**　見[附錄第 15 項](#files-15)的專屬／上游檔案清單。
- **上游接點**　Desktop daemon manager、PAT owner metadata、IPC／preload、Views tokens settings、Server daemon 註冊與 OAuth callback。deep-link 協定見第 3 項。
- **merge 後驗證**　跑 `desktop-token.test.ts`、`daemon-manager-auth.test.ts`、`daemon-manager-quit.test.ts`、`desktop_machine_isolation_test.go`、`tokens-tab.test.tsx` 及 Web `app/auth/callback/page.test.tsx`，用兩個隔離 Desktop profile 核對各自輪替、重複 callback 與釘選防護。
- **相關單號**　HYC-26。回呼測試提交 `8499b19d8b`，操作背景見 [LAN 安裝](lan-installation.zh-tw.md)。

## 16. 任務描述與 Agent 資料明示儲存

- **目的**　讓編輯者決定何時寫回變更，並保護尚未儲存的草稿。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。單人模式的任務描述與 Agent 名稱、描述以「儲存變更／捨棄變更」處理。失焦與選取註解保留任務草稿，按儲存才綁定仍被引用的附件。Live editor 等單人草稿處理完成後接手，連線中斷帶回尚未持久化的內容。單人草稿可在重開任務時復原，斷線重連或離開頁面時仍要經明示儲存才能送出。Agent 的開場問題維持自動儲存。按 Escape、切換設定分頁或從瀏覽器返回時，仍會送出完整的開場問題，Agent 名稱與描述的草稿則須明示儲存才會寫回。
- **涉及的檔案**　見[附錄第 16 項](#files-16)的專屬／上游檔案清單。
- **上游接點**　Issue detail 的 solo/live editor、附件及 annotation 流程，Agent inspector 的 profile 與 conversation starters，新增按鈕的跨語系資源。
- **merge 後驗證**　跑 `issue-detail.test.tsx`、`agent-detail-inspector.description.test.tsx`、`agent-detail-inspector.profile.test.tsx`、`agent-detail-inspector.test.tsx`。手動測輸入、失焦、選文字、附件、儲存失敗重試與捨棄。模擬 live editor 中斷及接手。
- **相關單號**　HYCLV-88、HYC-101。整合提交 `687cd07efa`。

## 17. 可移動 Chat 浮動按鈕

- **目的**　讓 Web／Desktop 使用者移開擋到任務留言等控制項的 Chat 按鈕。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。滑鼠與觸控可拖動，6px 門檻保留點按，拖曳結束不開啟 Chat。按方向鍵移動 24px，Home 復位。以每個客戶端的正規化位置記憶，視窗改變大小時限制在可用範圍。
- **涉及的檔案**　見[附錄第 17 項](#files-17)的專屬／上游檔案清單。
- **上游接點**　共用 Chat store、`chat-fab.tsx`、浮鈕定位 hook、Chat locale 及 Web／Desktop 版面。
- **merge 後驗證**　執行 `pnpm --filter @multica/core exec vitest run chat/store.test.ts` 與 `pnpm --filter @multica/views exec vitest run chat/components/use-chat-fab-position.test.tsx`，再測觸控、移動、鍵盤復位、縮放與重載。
- **相關單號**　HYCLV-162。

## 18. Antigravity 串流與活動訊號

- **目的**　保留 agy 任務的活動辨識、串流相容與實際 token 資料。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。使用 `stream-json`，保留上游 DONE step 的去重與用量累計，必要時才使用 terminal usage。保留 fork 對沒有本文的步驟活動訊號及自訂 `--input-format` 防護。用量欄位直接採 provider 映射，接續會話時避免把先前用量當成當次增量。
- **涉及的檔案**　見[附錄第 18 項](#files-18)的專屬／上游檔案清單。
- **上游接點**　Antigravity adapter 的 args、step parser、活動與 session 回呼、失敗分類及終態用量。
- **merge 後驗證**　用假 CLI 執行 `(cd server && go test ./pkg/agent -run 'TestBuildAntigravityArgsFiltersBlockedCustomArgs|TestAntigravityBackendStreamJSONCapturesUsage|TestAntigravityBackendAnnouncesConversationBeforeCancel|TestAntigravityStreamUsageMapsProviderBucketsDirectly')`。核對無本文活動和 session 通知可分辨。
- **相關單號**　HYCLV-27。回歸提交 `4382e7bb32`。

## 19. CI、共通整合與測試修正

- **目的**　每次 merge 都在 `zh-tw` 跑完整 CI，讓回歸測試針對仍有效的產品契約。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。CI 的 push／PR base 同時涵蓋 `main` 與 `zh-tw`，保留既有檢查。整合測試對齊可見入口、等待真正就緒、locale／任務歷史、相對 stream URL 與假 CLI。Web 容器安裝依賴所需的 workspace manifest 隨上游變化一起核對。
- **涉及的檔案**　見[附錄第 19 項](#files-19)的專屬／上游檔案清單。
- **上游接點**　CI branch filters、Playwright fixtures、Go suite 的測試資料、Web Dockerfile、共用 Views 測試與新版元件定位器。
- **merge 後驗證**　確認 PR base `zh-tw` 有完整 CI。用隔離測試環境跑 `pnpm exec playwright test e2e/docs.spec.ts e2e/html-preview-fullscreen.spec.ts e2e/local-stream-compat.spec.ts`，抽查 Agent 搜尋、快速操作、任務歷史和 runtime sharing，並跑收據、相對時間、延後選單、提及選單及工作區搜尋的回歸測試，核對 Go fixture 測試沒有依賴外部真實 CLI。
- **相關單號**　HYC-92、HYC-101、HYC-409。

## 20. 已退場的看板欄寬選項

- **目的**　防止把歷史維護文件裡的緊緻版面補丁帶回現行分支。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。現行看板和泳道已回到上游欄寬及版面控制，繁中版的統一欄寬切換及其專屬測試已移除。歷史文件仍可查原設計。
- **涉及的檔案**　見[附錄第 20 項](#files-20)的專屬／上游檔案清單。
- **上游接點**　Board／swimlane 元件、`issues-header.tsx`、view store、locale 和顯示選單。
- **merge 後驗證**　用 `git show --stat 0a7fc3ea6f d5c744c1e8` 查退場範圍。用乾淨偏好及舊瀏覽器偏好各開一次看板與泳道，確認欄寬符合上游，顯示選單沒有舊版面切換。
- **相關單號**　HYCLV-43。

## 21. 登入驗證碼期限

- **目的**　使登入驗證信載明的期限與伺服器核發期限一致。
- **hungyu 要的行為**　已確認（hungyu 2026-12-21 於 HYC-409 准予補登後合併）。登入驗證碼自核發起有效 10 分鐘，與上游一致，驗證信也須明載 10 分鐘。本次盤點基準的信件仍寫 15 分鐘，文案修正見 HYC-473。
- **涉及的檔案**　見[附錄第 21 項](#files-21)的專屬／上游檔案清單。
- **上游接點**　登入驗證碼核發流程與 `server/internal/service/email.go` 的驗證信範本。
- **merge 後驗證**　在隔離測試環境執行 `(cd server && go test ./internal/handler -run '^TestVerificationCodeTenMinuteLifetime$')`，確認測試實際執行並通過。另檢查驗證信範本或測試寄出的信，確認文案載明 10 分鐘。
- **相關單號**　HYC-473。

## 22. Agent 工具權限與錯誤統計

- **目的**　由 daemon 與伺服器收集工具失敗、權限被拒和訊息遺失紀錄，讓可查閱原執行紀錄的人直接核對統計與明細。
- **hungyu 要的行為**　已確認（hungyu 2027-01-02 准予推送並列入繁中版特點）。以程式收集訊號，區分 CLI 回報、輸出規則、未知結果和非零結束。舊機台缺少資料時顯示中性說明，混用版本時顯示涵蓋範圍。沿用原執行紀錄的存取權限和清除流程。
- **涉及的檔案**　見[附錄第 22 項](#files-22)的專屬／上游檔案清單。
- **上游接點**　Claude、Codex、ACP、Antigravity 轉接器、daemon 工具結果上傳與 CLI 授權錯誤格式、任務訊息與執行紀錄、`/api/config` 能力旗標、用量頁、執行明細連結、migration loader、sqlc 及伺服器 readiness 帳本。
- **行為**　網頁與桌面 App 的**用量 → 工具錯誤**顯示事件總數、UTC 每日趨勢、權限被拒排行、高頻錯誤、遺失計數和近期明細。可依時間、機台、Agent、CLI 及類型篩選，明細可開啟原執行紀錄。同一工具結果可能同時符合多個分類，事件總數按工具結果去重。CLI 的結束代碼與狀態獨立於輸出規則訊號。非零結束也會發生在正常工作中，例如 grep 沒有相符項目。
- **收集接點**　Claude 用 `tool_result.is_error`，Codex 用執行／檔案變更／MCP 事件的狀態及結束代碼，Hermes 共用 ACP 轉接器以終止狀態確認工具結果。缺少狀態的更新可攜帶中途輸出，呼叫仍維持未結束，結果也維持未知。Antigravity 使用 step 結果及指令結束標頭。Daemon 在建立 8192 bytes 的預覽前，依工具名稱、Bash 語法和完整可用輸出辨識 SSH 金鑰、檔案權限、HTTP 401／403 和工具拒絕。靜態解析涵蓋換行、註解、迴圈、指令替換、常見包裝器和轉址，也辨識 Multica CLI 的環境變數別名。CLI 預先省略的輸出、動態組合的執行檔名稱、未涵蓋的 shell 語法或本地化診斷可能漏判。讀取文件或留言時，引用的錯誤字樣通常不計入。若失敗的讀取工具同時回傳格式與診斷相同的內容，或複合指令原樣印出診斷，內容和真正診斷仍可能無法區分。
- **伺服器與相容性**　可為 NULL 的欄位分別附在工具結果與執行列，沿用既有去重、資料清除及存取權限，包括私人聊天、私人專案和受限制的工具內容。統計層僅存標準化欄位和計數，舊資料不回填。掉訊息的來源分為 Claude 緩衝區和 daemon 上傳。執行結束後盡力送出計數，若 daemon 結束前一直連不上伺服器，該次計數可能未送達。新 daemon 用舊伺服器既有可接受的格式上報。舊伺服器的 `/api/config` 缺少 `tool_telemetry_supported` 時，頁面以中性訊息顯示功能尚未提供。
- **HTTP 權限辨識**　首行規則會略過 Claude 與 Antigravity 的結束代碼標頭。`gh` 也辨識輸出末尾的 `gh: … (HTTP 401／403)` 診斷，支援診斷另起一行或緊接在 API 的 JSON 回應後。`gh` 與 Multica CLI 的規則要求整次呼叫回報失敗。若複合指令中段被拒、整次呼叫最後成功，這兩種拒絕不會計入。
- **程式接點**　`server/pkg/agent/tool_outcome.go`、各 CLI 的轉接器、`server/internal/daemon/tool_telemetry.go`、`server/pkg/db/queries/tool_telemetry.sql`、`server/internal/handler/tool_telemetry.go` 及 `packages/views/dashboard/components/tool-telemetry-tab.tsx`。API 為 `GET /api/tasks/tool-telemetry`。支援 RFC 3339 的 `since`、`until`（最多 31 天），以及 `machine_id`（以可見的執行環境 ID 辨識同一 daemon）、`runtime_id`、`agent_id`、`cli`、`kind`。
- **與上游的相容性**　每次同步核對下列項目：
  - 混用新舊 daemon、伺服器與 App。舊 daemon 上傳成功，新增欄位保留 NULL；新 daemon 上傳至舊伺服器成功；新 App 連舊伺服器時，缺少能力旗標或資料均顯示中性說明。混合新舊機台時，核對頁面涵蓋範圍，並檢查回應、錯誤日誌及介面提示。
  - 核對 Claude、Codex、ACP 和 Antigravity 轉接器的成功、失敗與未知訊號，以及 Claude、Codex、`gh` 和 Multica CLI 的拒絕格式。CLI 或上游改版時，使用新版輸出的合成樣本跑正反例，涵蓋 `gh api` 的同行 JSON 診斷及讀取內容引用拒絕字樣。
  - 對最新版上游執行 migration 編號檢查。`1000001_tool_telemetry` 使用從 `1000000` 起的繁中版保留編號，與上游目前約千號的連續序列分開。確認 loader 數字排序、`server/sqlc.yaml` 的位數排序及 readiness 對完整檔名帳本的比對仍一致。發布後保留完整檔名。
  - 上游若推出同類功能，將統計涵蓋、舊版相容性、權限和資料遷移差異列為「需裁決」，交 hungyu 決定取捨。
- **merge 後驗證**　在隔離資料庫驗證全新安裝、舊 schema 升級、既有工具結果仍為 NULL，並確認 `/readyz` 回報 migration 通過。執行 `make sqlc`、migration 檢查與測試，以及 Go 的工具結果轉接、權限分類、遺失計數及 `TestToolTelemetry` 測試，再執行前端 API、統計頁、語系測試與型別檢查。使用具登入狀態的 Claude 和 Codex，以 `-tags agentintegration` 和 `MULTICA_RUN_REAL_AGENT_SMOKE=1` 執行 `TestRealToolTelemetry`。測試的 `DATABASE_URL` 必須指向隔離的本機資料庫，並用 `MULTICA_REAL_TOOL_TELEMETRY_CLAUDE_CONFIG_DIR` 指定已登入的 Claude 設定目錄。核對原始紀錄與 API 的計數。開啟有資料、涵蓋新舊機台及完全沒有統計的三種畫面。以新 App 連舊伺服器，確認介面可用且未呼叫舊伺服器缺少的路由。
- **上線與回復**　先升級資料庫及伺服器，再更新 daemon 與前端。回復時可先切回舊前端與 daemon，並回復伺服器版本。可保留新增的 nullable 欄位以保存已收集資料，需要移除欄位時，在確認可丟棄統計後才執行對應的 down migration。
- **相關單號**　HYC-593。

## 盤點基準與歸屬

2026-12-21 盤點 `origin/main` `fa74937183cf88afb532ba180e102119c5cef4cd` 與 `origin/zh-tw` `9c03f3d141e2c04f8131f954cd0d8f8b09dea915`，本次 merge-base 等於前者。以下按 `git log --no-merges origin/main..origin/zh-tw` 與 `git diff --stat origin/main...origin/zh-tw`，以 `git diff --name-status --no-renames origin/main...origin/zh-tw` 展開檔名，並核對 `docs/zh-tw-maintenance.md` 與 `docs/*.zh-tw.md`。基準涵蓋 676 個差異路徑（新增 241 個、修改 435 個）及 77 筆非合併提交。

每個路徑及提交依主要用途計一次。各項的「上游接點」也列出跨項共用檔案，核對時請一併檢查。跨層重建、同步及整合測試提交保留主要歸屬。第 19 項的 `cded92aa69` 涵蓋 CLI、Daemon、LAN、Server、Mika 與額度後端，第 10 項的 `687cd07efa` 涵蓋額度、明示儲存與 Chat 浮鈕等共用介面。查看個別提交的其他接點可用 `git show --stat <提交 SHA>`。本頁收錄盤點當時的差異，更新本頁的 PR 自身不計入基準。

2027-01-02 補列第 22 項。以本功能分支相對 `433fa01b95` 的差異核對 76 個涉及路徑及 5 筆提交，其中 12 個路徑已在 2026-12-21 基準內。將本次範圍與該基準去重合計為 740 個路徑（繁中專屬 262 個、上游檔案 478 個）及 82 筆非合併提交。第 22 項另列其全部涉及路徑，供同步時查核共用接點。

未歸類的差異路徑與非合併提交均為 0。

### 各項涉及檔案及歷史提交

展開對應編號可核對完整路徑。「zh-tw 專屬檔案」列出相對於 merge-base 新增的檔案。「改到上游檔案的地方」列出該基底已有而被分支修改的檔案。

<a name="files-01"></a>

<details>
<summary>1. 語系與預設語言（89 個檔案，7 筆提交）</summary>

**zh-tw 專屬檔案**

```text
apps/mobile/locales/zh-tw/overlay.json
packages/core/i18n/locale-overlay.test.ts
packages/core/i18n/locale-overlay.ts
packages/core/i18n/zh-tw-glossary.json
packages/views/locales/taiwan-locale-overlay.ts
packages/views/locales/zh-tw/additions.json
packages/views/locales/zh-tw/additions.zh-Hans.json
packages/views/locales/zh-tw/overrides.json
```

**改到上游檔案的地方**

```text
packages/core/i18n/pick-locale.ts
packages/core/i18n/pick-locale.test.ts
packages/core/i18n/user-locale-sync.tsx
packages/core/i18n/user-locale-sync.test.tsx
packages/views/locales/copy-hygiene.test.ts
apps/mobile/lib/i18n/resources.test.ts
apps/web/lib/docs-href.ts
apps/web/lib/docs-href.test.ts
apps/desktop/src/renderer/src/components/daemon-localization.test.tsx
apps/mobile/lib/chat-session-title.test.ts
apps/mobile/lib/dispatch-reason.test.ts
apps/mobile/lib/i18n/resources.ts
apps/mobile/lib/i18n/singleton.test.ts
apps/mobile/lib/run-failure-badge.test.ts
apps/web/app/global-error.test.tsx
apps/web/app/global-error.tsx
apps/web/app/layout.tsx
apps/web/app/not-found.test.tsx
apps/web/content/use-cases/auto-data-analysis.zh.mdx
apps/web/features/landing/components/shared.tsx
apps/web/features/landing/i18n/demo-zh.ts
apps/web/features/landing/i18n/en.ts
apps/web/features/landing/i18n/ja.ts
apps/web/features/landing/i18n/ko.ts
apps/web/features/landing/i18n/site-zh.ts
apps/web/features/landing/i18n/types.ts
apps/web/features/landing/i18n/zh.ts
apps/web/features/landing/llms-txt.test.ts
apps/web/features/landing/site/cloud-page.tsx
apps/web/features/landing/site/demo/cli-visuals.tsx
apps/web/features/landing/site/demo/cloud-visuals.tsx
apps/web/features/landing/site/demo/desktop-visuals.tsx
apps/web/features/landing/site/desktop-page.tsx
apps/web/features/landing/site/mobile-page.tsx
apps/web/features/landing/structured-data.test.ts
apps/web/features/landing/structured-data.ts
apps/web/lib/html-lang.ts
apps/web/lib/landing-locale-path.test.ts
apps/web/lib/landing-locale-path.ts
apps/web/lib/locale-routing.test.ts
apps/web/lib/locale-routing.ts
apps/web/lib/request-locale.ts
apps/web/lib/use-cases-i18n.ts
apps/web/proxy.test.ts
apps/web/proxy.ts
e2e/auth-callback-locale.spec.ts
packages/core/package.json
packages/views/common/agent-status-dot-i18n.test.tsx
packages/views/issues/components/autopilot-description-block.test.tsx
packages/views/locales/en/agents.json
packages/views/locales/en/chat.json
packages/views/locales/en/issues.json
packages/views/locales/en/settings.json
packages/views/locales/es/agents.json
packages/views/locales/es/chat.json
packages/views/locales/es/issues.json
packages/views/locales/es/settings.json
packages/views/locales/fr/agents.json
packages/views/locales/fr/chat.json
packages/views/locales/fr/issues.json
packages/views/locales/fr/settings.json
packages/views/locales/ja/agents.json
packages/views/locales/ja/chat.json
packages/views/locales/ja/issues.json
packages/views/locales/ja/settings.json
packages/views/locales/ko/agents.json
packages/views/locales/ko/chat.json
packages/views/locales/ko/issues.json
packages/views/locales/ko/settings.json
packages/views/locales/mcp.test.ts
packages/views/locales/pt-BR/agents.json
packages/views/locales/pt-BR/chat.json
packages/views/locales/pt-BR/issues.json
packages/views/locales/pt-BR/settings.json
packages/views/locales/ru/agents.json
packages/views/locales/ru/chat.json
packages/views/locales/ru/issues.json
packages/views/locales/ru/settings.json
packages/views/locales/zh-Hans.ts
packages/views/locales/zh-Hant.ts
packages/views/whats-new/releases.ts
packages/views/whats-new/whats-new-menu-panel.test.tsx
```

**歷史提交**

```text
4ef4b3bb3c Ship reviewed Taiwan terminology in current Chinese bundles
ae3677fb45 fix(i18n): align Taiwan character conversions with locale rules
ded018269c fix(i18n): correct Taiwan locale characters and quotes
738b23d947 fix(i18n): preserve full Taiwan catalogs and translate upstream 0.9.0 copy
6095663ca1 test(i18n): pin onboarding account language to Taiwan catalog
54e94b3b42 fix(i18n): label Taiwan landing and docs metadata consistently
8865940f82 feat(i18n): reconcile Taiwan copy across the seven-locale catalog
```

</details>

<a name="files-02"></a>

<details>
<summary>2. 中文文件與產品支援入口（92 個檔案，3 筆提交）</summary>

**zh-tw 專屬檔案**

無盤點差異。

**改到上游檔案的地方**

```text
README.md
README.zh.md
VISION.zh.md
apps/docs/app/[lang]/layout.tsx
apps/docs/content/docs/agents-create.zh.mdx
apps/docs/content/docs/agents.zh.mdx
apps/docs/content/docs/analytics.zh.mdx
apps/docs/content/docs/assigning-issues.zh.mdx
apps/docs/content/docs/auth-setup.zh.mdx
apps/docs/content/docs/auth-tokens.zh.mdx
apps/docs/content/docs/autopilots.zh.mdx
apps/docs/content/docs/billing.zh.mdx
apps/docs/content/docs/channels.zh.mdx
apps/docs/content/docs/chat.zh.mdx
apps/docs/content/docs/cli.zh.mdx
apps/docs/content/docs/cloud-quickstart.zh.mdx
apps/docs/content/docs/comments.zh.mdx
apps/docs/content/docs/community-maintained.zh.mdx
apps/docs/content/docs/compare/linear-jira.zh.mdx
apps/docs/content/docs/compare/openhands-devin-factory.zh.mdx
apps/docs/content/docs/compare/worktree-managers.zh.mdx
apps/docs/content/docs/concepts.zh.mdx
apps/docs/content/docs/daemon-runtimes.zh.mdx
apps/docs/content/docs/desktop-app.zh.mdx
apps/docs/content/docs/developers/architecture.zh.mdx
apps/docs/content/docs/developers/contributing.zh.mdx
apps/docs/content/docs/developers/conventions.ja.mdx
apps/docs/content/docs/developers/conventions.ko.mdx
apps/docs/content/docs/developers/conventions.mdx
apps/docs/content/docs/developers/conventions.zh.mdx
apps/docs/content/docs/developers/meta.zh.json
apps/docs/content/docs/developers/themes.zh.mdx
apps/docs/content/docs/dingtalk-bot-integration.zh.mdx
apps/docs/content/docs/environment-variables.zh.mdx
apps/docs/content/docs/environments.zh.mdx
apps/docs/content/docs/github-integration.zh.mdx
apps/docs/content/docs/how-multica-works.zh.mdx
apps/docs/content/docs/inbox.zh.mdx
apps/docs/content/docs/index.zh.mdx
apps/docs/content/docs/install-agent-runtime.zh.mdx
apps/docs/content/docs/issue-wakeups.zh.mdx
apps/docs/content/docs/issues.zh.mdx
apps/docs/content/docs/lark-bot-integration.zh.mdx
apps/docs/content/docs/members-roles.zh.mdx
apps/docs/content/docs/mentioning-agents.zh.mdx
apps/docs/content/docs/meta.zh.json
apps/docs/content/docs/mobile-app.zh.mdx
apps/docs/content/docs/project-resources.zh.mdx
apps/docs/content/docs/projects.zh.mdx
apps/docs/content/docs/providers.zh.mdx
apps/docs/content/docs/quick-actions.zh.mdx
apps/docs/content/docs/security-model.zh.mdx
apps/docs/content/docs/self-host-quickstart.zh.mdx
apps/docs/content/docs/shortcuts.zh.mdx
apps/docs/content/docs/skills.zh.mdx
apps/docs/content/docs/slack-bot-integration.zh.mdx
apps/docs/content/docs/squads.zh.mdx
apps/docs/content/docs/tasks.zh.mdx
apps/docs/content/docs/team-agent-pool.zh.mdx
apps/docs/content/docs/telegram-bot-integration.zh.mdx
apps/docs/content/docs/themes.zh.mdx
apps/docs/content/docs/triggering-agents.zh.mdx
apps/docs/content/docs/troubleshooting.zh.mdx
apps/docs/content/docs/tutorial.zh.mdx
apps/docs/content/docs/vcs-integration.zh.mdx
apps/docs/content/docs/workflows.zh.mdx
apps/docs/content/docs/workspaces.zh.mdx
apps/docs/lib/runtime-facts-coverage.test.ts
apps/docs/lib/translations.ts
apps/web/app/robots.test.ts
apps/web/app/robots.ts
apps/web/app/sitemap.test.ts
apps/web/features/landing/site/site-footer.tsx
packages/core/github/stars.ts
packages/views/agents/components/agent-channels-section.tsx
packages/views/autopilots/components/webhook-event-filter-section.test.tsx
packages/views/autopilots/components/webhook-event-filter-section.tsx
packages/views/layout/account-menu.tsx
packages/views/layout/feature-intro.test.tsx
packages/views/layout/feature-intro.tsx
packages/views/layout/help-launcher.test.tsx
packages/views/layout/help-launcher.tsx
packages/views/layout/help-links.ts
packages/views/modals/feedback.tsx
packages/views/platform/github-star.ts
packages/views/runtimes/components/runtime-docs.test.ts
packages/views/runtimes/components/runtime-docs.ts
packages/views/settings/components/appearance-tab.tsx
packages/views/settings/components/channel-connect-dialog.tsx
packages/views/settings/components/messaging-channels.test.tsx
packages/views/star-prompt/star-prompt.test.tsx
packages/views/star-prompt/star-prompt.tsx
```

**歷史提交**

```text
c93c4dbcdd Preserve Taiwan desktop and settings behavior after upstream sync
e929002e25 docs(zh-tw): use the current Left Chancellor title
8b0df24ae5 docs(zh-tw): translate new upstream guides and align Taiwan terminology
```

</details>

<a name="files-03"></a>

<details>
<summary>3. Desktop 識別、圖示與 deep link（24 個檔案，1 筆提交）</summary>

**zh-tw 專屬檔案**

```text
apps/desktop/electron-builder.zh-tw.yml
apps/desktop/src/main/desktop-deep-link.test.ts
apps/desktop/src/main/desktop-deep-link.ts
docs/desktop-permissions.zh-tw.md
scripts/generate-desktop-macos-icons.sh
```

**改到上游檔案的地方**

```text
apps/desktop/build/icon.icns
apps/desktop/build/icon.png
apps/desktop/build/icons/128x128.png
apps/desktop/build/icons/16x16.png
apps/desktop/build/icons/24x24.png
apps/desktop/build/icons/256x256.png
apps/desktop/build/icons/32x32.png
apps/desktop/build/icons/48x48.png
apps/desktop/build/icons/512x512.png
apps/desktop/build/icons/64x64.png
apps/desktop/electron-builder.yml
apps/desktop/resources/icon.png
apps/desktop/src/main/index.ts
apps/desktop/src/main/runtime-config-loader.test.ts
apps/desktop/src/renderer/src/App.auth-deep-link.test.tsx
apps/desktop/src/renderer/src/components/desktop-layout.tsx
apps/desktop/src/renderer/src/components/document-title-sync.test.tsx
apps/desktop/src/renderer/src/components/native-context-menu.test.tsx
apps/desktop/src/renderer/src/components/tab-bar.test.tsx
```

**歷史提交**

```text
e937a44317 feat(desktop): retain Taiwan identity and updater with multi-window support
```

</details>

<a name="files-04"></a>

<details>
<summary>4. 建置、版本與產物身分（17 個檔案，4 筆提交）</summary>

**zh-tw 專屬檔案**

```text
scripts/build-desktop-zh-tw-macos.sh
scripts/lan-release/build.sh
scripts/lan-release/test_release_verification.py
scripts/lan-release/verify_release_binary.py
scripts/zh-tw-version.mjs
scripts/zh-tw-version.test.mjs
```

**改到上游檔案的地方**

```text
Dockerfile
Makefile
apps/desktop/eslint.config.mjs
apps/desktop/package.json
apps/desktop/scripts/bundle-cli.mjs
apps/desktop/scripts/bundle-cli.node-test.mjs
apps/desktop/scripts/package-cli.test.mjs
apps/desktop/scripts/package.mjs
apps/desktop/scripts/package.test.mjs
pnpm-lock.yaml
server/cmd/multica/cmd_version.go
```

**歷史提交**

```text
4e77afd72f Set Desktop version for 0.17.0-zh-tw.1 release
7dea33591b test(release): exercise bundled CLI provenance with derived versions
e7e837109e feat(release): derive Taiwan versions from the actual upstream base
3445f2cf1e fix(release): retain verifiable binary build identity
```

</details>

<a name="files-05"></a>

<details>
<summary>5. 統一更新、App 協調器與頻道（111 個檔案，19 筆提交）</summary>

**zh-tw 專屬檔案**

```text
apps/desktop/src/main/zh-tw-app-update-runtime.test.ts
apps/desktop/src/main/zh-tw-app-update.test.ts
apps/desktop/src/main/zh-tw-app-update.ts
apps/desktop/src/main/zh-tw-cli-entry.test.ts
apps/desktop/src/main/zh-tw-cli-entry.ts
apps/desktop/src/main/zh-tw-update-controller.test.ts
apps/desktop/src/main/zh-tw-update-controller.ts
apps/desktop/src/main/zh-tw-update-swap.test.ts
apps/desktop/src/main/zh-tw-update-swap.ts
apps/desktop/src/renderer/src/components/taiwan-update-notification.test.tsx
apps/desktop/src/renderer/src/components/taiwan-update-notification.tsx
apps/desktop/src/renderer/src/hooks/use-updater-status.test.tsx
apps/desktop/src/renderer/src/hooks/use-updater-status.ts
docs/agent-update-guide.md.in
docs/unified-update.zh-tw.md
scripts/deploy/multica_update.py
scripts/deploy/rehearse-legacy-update.py
scripts/deploy/test_account_path_policy.py
scripts/deploy/test_account_uid_policy.py
scripts/deploy/test_multica_update.py
scripts/deploy/test_multica_update_process.py
scripts/lan-release/finalize-unified-release.py
scripts/lan-release/manifest.sh
scripts/lan-release/package-unified-update.py
scripts/lan-release/publish-latest.sh
scripts/lan-release/stage-latest.mjs
scripts/lan-release/stage-latest.test.mjs
server/cmd/multica/cmd_daemon_coordinated.go
server/cmd/multica/cmd_daemon_coordinated_test.go
server/internal/cli/update_zhtw.go
server/internal/cli/update_zhtw_test.go
server/internal/daemonupdate/abort_test.go
server/internal/daemonupdate/acceptance.go
server/internal/daemonupdate/acceptance_test.go
server/internal/daemonupdate/adopt.go
server/internal/daemonupdate/adopt_test.go
server/internal/daemonupdate/app_start.go
server/internal/daemonupdate/app_start_darwin_test.go
server/internal/daemonupdate/app_start_test.go
server/internal/daemonupdate/candidate_starting_test.go
server/internal/daemonupdate/cli_entry.go
server/internal/daemonupdate/cli_entry_test.go
server/internal/daemonupdate/exchange_darwin.go
server/internal/daemonupdate/exchange_linux.go
server/internal/daemonupdate/exchange_other.go
server/internal/daemonupdate/gate.go
server/internal/daemonupdate/gate_other.go
server/internal/daemonupdate/gate_test.go
server/internal/daemonupdate/gate_unix.go
server/internal/daemonupdate/health.go
server/internal/daemonupdate/health_test.go
server/internal/daemonupdate/integration_test.go
server/internal/daemonupdate/journal.go
server/internal/daemonupdate/legacy_app_processes.go
server/internal/daemonupdate/legacy_backup.go
server/internal/daemonupdate/legacy_device_other.go
server/internal/daemonupdate/legacy_device_unix.go
server/internal/daemonupdate/legacy_integration_test.go
server/internal/daemonupdate/legacy_inventory.go
server/internal/daemonupdate/legacy_inventory_test.go
server/internal/daemonupdate/legacy_local.go
server/internal/daemonupdate/legacy_local_test.go
server/internal/daemonupdate/legacy_preflight.go
server/internal/daemonupdate/legacy_restore.go
server/internal/daemonupdate/legacy_resume_cleanup_test.go
server/internal/daemonupdate/legacy_run.go
server/internal/daemonupdate/legacy_server_fixture_test.go
server/internal/daemonupdate/legacy_transaction.go
server/internal/daemonupdate/legacy_transaction_test.go
server/internal/daemonupdate/local.go
server/internal/daemonupdate/local_test.go
server/internal/daemonupdate/lock_other.go
server/internal/daemonupdate/lock_unix.go
server/internal/daemonupdate/mac_process.go
server/internal/daemonupdate/mac_process_other.go
server/internal/daemonupdate/mac_process_unix.go
server/internal/daemonupdate/mac_process_unix_test.go
server/internal/daemonupdate/machine_identity.go
server/internal/daemonupdate/machine_identity_other.go
server/internal/daemonupdate/machine_identity_test.go
server/internal/daemonupdate/machine_identity_unix.go
server/internal/daemonupdate/normal_fault_integration_test.go
server/internal/daemonupdate/preswap_rollback_regression_test.go
server/internal/daemonupdate/reauth.go
server/internal/daemonupdate/restart_acceptance_test.go
server/internal/daemonupdate/restart_entry_integration_test.go
server/internal/daemonupdate/rollback.go
server/internal/daemonupdate/rollback_test.go
server/internal/daemonupdate/run.go
server/internal/daemonupdate/shared_app_test.go
server/internal/daemonupdate/start.go
server/internal/daemonupdate/start_resume_test.go
server/internal/daemonupdate/swap.go
server/internal/daemonupdate/swap_test.go
server/internal/daemonupdate/transaction.go
server/internal/daemonupdate/transaction_test.go
```

**改到上游檔案的地方**

```text
apps/desktop/src/main/update-install-lifecycle.test.ts
apps/desktop/src/main/version-decision.test.ts
apps/desktop/src/main/version-decision.ts
apps/desktop/src/preload/index.d.ts
apps/desktop/src/preload/index.ts
apps/desktop/src/renderer/src/components/update-notification.test.tsx
apps/desktop/src/renderer/src/components/updates-settings-tab.test.tsx
apps/desktop/src/renderer/src/components/updates-settings-tab.tsx
apps/desktop/src/shared/updater-types.ts
packages/views/runtimes/components/update-section.tsx
server/cmd/multica/cmd_update.go
server/cmd/multica/cmd_update_test.go
server/internal/cli/errors.go
server/internal/cli/update.go
server/internal/handler/daemon_heartbeat_batch_test.go
```

**歷史提交**

```text
7c391750e1 Preserve Taiwan attestation across batched heartbeats
5e200ff594 fix(updater): accept versioned upstream commit metadata
200b73e572 fix(desktop): adopt a verified app already running during coordinated update
6c6ddebf67 fix(daemonupdate): wait for verified candidate to finish starting
77a512235e fix(daemonupdate): preserve localized macOS executable paths
f603cc6444 fix(update): identify macOS apps independently of parent directory names
d407653e69 fix(integration): preserve coordinated quit and durable completion evidence
ad4ca34a09 fix(update): accept upstream source metadata in Taiwan versions
991089bc28 fix(updater): classify real-UID-only process images conservatively
57b4e00295 Support protected extended home paths and bound user unit registration
7e805ed735 feat(update): verify private account-scoped Linux transactions
f86488cfb0 test(update): model native acceptance proof in portable fixtures
9f497b6806 docs(update): explain verified restart recovery and controller evidence
1c98d9fbde fix(update): authenticate restarted App transactions before acceptance
2b84ca49c0 fix(update): inspect App processes across Linux accounts
0e97f92e57 test(update): verify completion status in real daemon rehearsal
eef0fa25e0 feat(update): coordinate Taiwan App and systemd daemon updates
aed0a6d78e test(desktop): allow native startup time in app swap fixtures
e86e4290fd feat(desktop): automate Taiwan App updates with readiness rollback
```

</details>

<a name="files-06"></a>

<details>
<summary>6. Daemon 維護與受管換版（43 個檔案，10 筆提交）</summary>

**zh-tw 專屬檔案**

```text
docs/daemon-maintenance.zh-tw.md
docs/macos-pinned-daemon.zh-tw.md
scripts/deploy/manage-macos-daemon.py
scripts/deploy/stage-macos-daemon.py
scripts/deploy/test_maintenance_release.py
scripts/deploy/test_manage_macos_daemon.py
scripts/deploy/test_stage_macos_daemon.py
scripts/deploy/test_update_daemon.py
scripts/deploy/update-daemon.py
scripts/deploy/update-daemon.sh
server/cmd/multica/cmd_daemon_endpoint.go
server/cmd/multica/cmd_daemon_endpoint_test.go
server/cmd/multica/cmd_daemon_endpoint_unix.go
server/cmd/multica/cmd_daemon_endpoint_windows.go
server/cmd/multica/daemon_supervisor_zhtw.go
server/cmd/multica/daemon_supervisor_zhtw_test.go
server/internal/daemon/gate_identity_other.go
server/internal/daemon/gate_identity_unix.go
server/internal/daemon/lifecycle_manager.go
server/internal/daemon/lifecycle_manager_test.go
server/internal/daemon/maintenance_gate.go
server/internal/daemon/maintenance_gate_test.go
server/internal/daemon/update_attestation.go
server/internal/daemon/update_attestation_test.go
```

**改到上游檔案的地方**

```text
apps/desktop/src/main/cli-bootstrap.ts
apps/desktop/src/main/daemon-manager-quit.test.ts
apps/desktop/src/main/daemon-manager.ts
apps/desktop/src/renderer/src/components/daemon-runtime-card.test.tsx
apps/desktop/src/renderer/src/components/daemon-runtime-card.tsx
apps/desktop/src/renderer/src/components/daemon-settings-tab.tsx
apps/desktop/src/shared/daemon-types.ts
server/cmd/multica/cmd_daemon.go
server/cmd/multica/cmd_daemon_autostart.go
server/cmd/multica/cmd_daemon_autostart_test.go
server/internal/daemon/auto_update.go
server/internal/daemon/daemon.go
server/internal/daemon/daemon_test.go
server/internal/daemon/health.go
server/internal/daemon/health_test.go
server/internal/daemon/restart.go
server/internal/daemon/terminal_report_queue.go
server/internal/daemon/terminal_report_queue_test.go
server/internal/handler/daemon_claim_continuity_gap_test.go
```

**歷史提交**

```text
92f4457f02 test(desktop): align lifecycle fixtures with upstream quit and pin guards
b40605b0c1 fix(deploy): confirm daemon identity after releasing maintenance gate
ae74b88c99 feat(deploy): add gate-aware macOS pinned daemon handoff
c070cdf9a5 feat(desktop): connect to pinned daemons without taking ownership
b569dcfebc feat(daemon): enforce operator-owned launchd pinning
ec5877a40c docs(daemon): document legacy launcher bootstrap constraint
76bd2f90ef docs(daemon): record verified service entrypoints and state links
6f66b0a534 fix(deploy): report loss of profile claim protection explicitly
54d3d9f964 fix(deploy): preserve linked daemon profile state during maintenance
19eeebdf4a feat(daemon): add persistent maintenance gate and verified rollback
```

</details>

<a name="files-07"></a>

<details>
<summary>7. Agent CLI、模型清單與登入復原（26 個檔案，0 筆提交）</summary>

**zh-tw 專屬檔案**

```text
docs/agent-cli-maintenance.zh-tw.md
docs/daemon-provider-auth-recovery.zh-tw.md
server/internal/daemon/agent_cli_update.go
server/internal/daemon/agent_cli_update_test.go
server/internal/daemon/agent_maintenance.go
server/internal/daemon/agent_maintenance_lock_unix.go
server/internal/daemon/agent_maintenance_lock_windows.go
server/internal/daemon/agent_maintenance_test.go
server/internal/daemon/claude_private_test.go
server/internal/daemon/provider_auth.go
server/internal/daemon/provider_auth_test.go
server/pkg/agent/codex_model_refresh_test.go
```

**改到上游檔案的地方**

```text
server/internal/daemon/agents_probe.go
server/internal/daemon/config.go
server/internal/daemon/config_test.go
server/internal/handler/runtime_model_catalog.go
server/internal/handler/runtime_model_catalog_redis_cache.go
server/internal/handler/runtime_model_catalog_redis_cache_test.go
server/internal/handler/runtime_model_catalog_test.go
server/internal/handler/runtime_models.go
server/internal/handler/runtime_models_redis_store.go
server/internal/handler/runtime_models_redis_store_test.go
server/internal/handler/runtime_models_test.go
server/pkg/agent/claude_test.go
server/pkg/agent/models.go
server/pkg/agent/thinking.go
```

**歷史提交**

併入其他項目的跨層提交，見第 10、19 項。

</details>

<a name="files-08"></a>

<details>
<summary>8. LAN 信任與 CA 輪替（17 個檔案，0 筆提交）</summary>

**zh-tw 專屬檔案**

```text
apps/desktop/src/main/lan-ca-update.test.ts
apps/desktop/src/main/lan-ca-update.ts
apps/desktop/src/main/lan-trust-update.test.ts
apps/desktop/src/main/lan-trust.test.ts
apps/desktop/src/main/lan-trust.ts
config/s90-ca-manifest.json
docs/app-ca-updates.zh-tw.md
scripts/lan-release/Caddyfile.update-snippet
scripts/lan-release/install-tls.test.mjs
server/internal/cli/tls.go
server/internal/cli/tls_test.go
server/internal/daemon/zhtw_launcher_test.go
```

**改到上游檔案的地方**

```text
.gitignore
server/cmd/multica/main.go
server/internal/cli/client.go
server/internal/cli/stall.go
server/internal/daemon/wakeup.go
```

**歷史提交**

併入其他項目的跨層提交，見第 10、19 項。

</details>

<a name="files-09"></a>

<details>
<summary>9. Provider usage 與額度快照（33 個檔案，3 筆提交）</summary>

**zh-tw 專屬檔案**

```text
docs/agy-quota.zh-tw.md
packages/core/runtimes/provider-usage.test.ts
packages/core/runtimes/provider-usage.ts
packages/views/agents/components/agent-usage-summary.test.tsx
packages/views/agents/components/agent-usage-summary.tsx
packages/views/agents/components/antigravity-usage.test.ts
packages/views/agents/components/antigravity-usage.ts
scripts/deploy/desktop-quota-check.py
scripts/deploy/test-desktop-quota-check.py
scripts/provider-usage.sh
server/cmd/server/provider_usage_refresh_job.go
server/cmd/server/provider_usage_refresh_job_test.go
server/internal/handler/runtime_provider_usage_snapshot.go
server/internal/handler/runtime_provider_usage_snapshot_test.go
server/migrations/451_runtime_provider_usage_snapshot.down.sql
server/migrations/451_runtime_provider_usage_snapshot.up.sql
server/migrations/452_runtime_provider_usage_snapshot_key.down.sql
server/migrations/452_runtime_provider_usage_snapshot_key.up.sql
server/pkg/agent/antigravity_usage.go
server/pkg/agent/antigravity_usage_integration_test.go
server/pkg/agent/antigravity_usage_test.go
server/pkg/agent/provider_usage.go
server/pkg/agent/provider_usage_probe.md
server/pkg/agent/provider_usage_probe.py
server/pkg/agent/provider_usage_probe_test.py
server/pkg/agent/provider_usage_test.go
```

**改到上游檔案的地方**

```text
packages/views/agents/components/agent-detail-page.test.tsx
packages/views/agents/components/agent-detail-page.tsx
packages/views/runtimes/components/runtime-quota-popover.test.tsx
server/cmd/server/private_project_routes_test.go
server/internal/handler/agent.go
server/pkg/agent/rate_limit_probe.go
server/pkg/protocol/messages.go
```

**歷史提交**

```text
d30c2fc3ef Read Antigravity quota from unified credentials and per-model pools
31d8d5d556 feat(agents): show Antigravity quota group models and the Argon pool
6612806d8c fix(quota): restore agy CLI identity and daily host for Antigravity quota
```

</details>

<a name="files-10"></a>

<details>
<summary>10. 任務額度 checkpoint 與 Chat 每次執行用量（51 個檔案，1 筆提交）</summary>

**zh-tw 專屬檔案**

```text
packages/views/chat/components/chat-quota.test.ts
packages/views/chat/components/chat-quota.tsx
packages/views/issues/components/task-quota-comparison.test.ts
packages/views/issues/components/task-quota-comparison.ts
server/internal/daemon/task_quota.go
server/internal/daemon/task_quota_test.go
server/internal/handler/task_quota_checkpoint.go
server/internal/handler/task_quota_checkpoint_test.go
server/migrations/453_provider_quota_observation.down.sql
server/migrations/453_provider_quota_observation.up.sql
server/migrations/454_provider_quota_observation_key.down.sql
server/migrations/454_provider_quota_observation_key.up.sql
server/migrations/455_task_quota_checkpoint.down.sql
server/migrations/455_task_quota_checkpoint.up.sql
server/migrations/456_task_quota_checkpoint_key.down.sql
server/migrations/456_task_quota_checkpoint_key.up.sql
server/migrations/457_task_quota_checkpoint_workspace_time.down.sql
server/migrations/457_task_quota_checkpoint_workspace_time.up.sql
server/migrations/458_provider_quota_observation_received_at.down.sql
server/migrations/458_provider_quota_observation_received_at.up.sql
server/migrations/459_provider_quota_rollup.down.sql
server/migrations/459_provider_quota_rollup.up.sql
server/migrations/460_provider_quota_rollup_key.down.sql
server/migrations/460_provider_quota_rollup_key.up.sql
server/migrations/461_provider_quota_rollup_workspace_time.down.sql
server/migrations/461_provider_quota_rollup_workspace_time.up.sql
server/migrations/462_provider_quota_observation_id.down.sql
server/migrations/462_provider_quota_observation_id.up.sql
```

**改到上游檔案的地方**

```text
e2e/issue-task-history.spec.ts
packages/core/api/client.ts
packages/core/api/schemas.test.ts
packages/core/api/schemas.ts
packages/core/chat/queries.ts
packages/core/realtime/use-realtime-sync.ts
packages/core/types/agent.ts
packages/core/types/chat.ts
packages/core/types/index.ts
packages/views/chat/chat-page.tsx
packages/views/chat/components/chat-message-list.test.tsx
packages/views/chat/components/chat-message-list.tsx
packages/views/chat/components/chat-session-header.test.tsx
packages/views/chat/components/chat-session-header.tsx
packages/views/issues/components/issue-runs-dialog.test.tsx
packages/views/issues/components/issue-runs-dialog.tsx
server/cmd/server/main.go
server/cmd/server/router.go
server/internal/daemon/client.go
server/internal/handler/chat.go
server/internal/handler/workspace.go
server/internal/handler/workspace_delete_manifest_test.go
server/pkg/db/generated/models.go
```

**歷史提交**

```text
687cd07efa feat(zh-tw): integrate quota and explicit saves with upstream views
```

</details>

<a name="files-11"></a>

<details>
<summary>11. Server 平順切換與 migration 帳本（12 個檔案，2 筆提交）</summary>

**zh-tw 專屬檔案**

```text
deploy/lan/Caddyfile
deploy/lan/compose.yml
docs/server-handoff.zh-tw.md
scripts/deploy/README.md
scripts/deploy/server-handoff.py
scripts/deploy/test-server-handoff.py
```

**改到上游檔案的地方**

```text
CLAUDE.md
server/cmd/migrate/main.go
server/cmd/server/health.go
server/cmd/server/health_test.go
server/internal/migrations/migrations.go
server/internal/migrations/migrations_lint_test.go
```

**歷史提交**

```text
f3c71c47e3 fix(server): honor migration ledger aliases in readiness
30a6729fdb fix(sync): preserve released migration and align preview fixtures
```

</details>

<a name="files-12"></a>

<details>
<summary>12. Download 頁與自架安裝（54 個檔案，5 筆提交）</summary>

**zh-tw 專屬檔案**

```text
apps/web/app/(landing)/download/download-client.test.tsx
apps/web/features/landing/utils/release-source.ts
docs/download.zh-tw.html.in
docs/getting-started-publishing.zh-tw.md
docs/getting-started.zh-tw.html
docs/lan-installation.zh-tw.md
docs/selfhost-guideline.md
scripts/install-selfhost.sh
scripts/install-selfhost.test.sh
scripts/install-zh-tw-s90.sh
scripts/install-zh-tw.sh
scripts/lan-release/install.sh.in
scripts/lan-release/install.test.mjs
scripts/lan-release/render-download-page.sh
server/cmd/multica/cmd_setup_taiwan_test.go
```

**改到上游檔案的地方**

```text
.env.example
apps/desktop/src/shared/runtime-config.ts
apps/web/app/(landing)/download/download-client.tsx
apps/web/features/landing/components/download/all-platforms.test.tsx
apps/web/features/landing/components/download/all-platforms.tsx
apps/web/features/landing/components/download/cli-section.test.tsx
apps/web/features/landing/components/download/cli-section.tsx
apps/web/features/landing/components/download/hero.tsx
apps/web/features/landing/components/download/other-downloads.tsx
apps/web/features/landing/components/download/started.tsx
apps/web/features/landing/site/cli-page.tsx
apps/web/features/landing/utils/download-target.test.ts
apps/web/features/landing/utils/download-target.ts
apps/web/features/landing/utils/github-release.test.ts
apps/web/features/landing/utils/github-release.ts
apps/web/features/landing/utils/parse-release-assets.test.ts
apps/web/features/landing/utils/parse-release-assets.ts
apps/web/next.config.ts
docker-compose.selfhost.yml
packages/core/api/schema.test.ts
packages/core/config/index.ts
packages/core/platform/auth-initializer.tsx
packages/core/runtimes/commands.test.ts
packages/core/runtimes/commands.ts
packages/core/runtimes/index.ts
packages/core/runtimes/use-daemon-setup-commands.ts
packages/views/common/cli-install-command.test.tsx
packages/views/common/cli-install-command.tsx
packages/views/onboarding/steps/cli-install-instructions.test.tsx
packages/views/onboarding/steps/cli-install-instructions.tsx
packages/views/runtimes/components/connect-remote-dialog.test.tsx
packages/views/runtimes/components/connect-remote-dialog.tsx
packages/views/runtimes/components/runtimes-intro.tsx
server/cmd/multica/cmd_agent.go
server/cmd/multica/cmd_setup.go
server/cmd/multica/cmd_setup_test.go
server/internal/handler/config.go
server/internal/handler/config_test.go
server/internal/service/builtin_skills/multica-platform/references/runtimes.md
```

**歷史提交**

```text
ea637b14e0 docs: refresh self-hosted download entry points
e4653a7f9e fix(web): tailor self-hosted downloads and CLI bootstrap
abfc43039d feat(download): configure release source and show available App and CLI assets
40f858cb0d fix(runtimes): match daemon commands to the selected install platform
4a599fc8a9 docs(zh-tw): refresh Taiwan documentation and release tooling
```

</details>

<a name="files-13"></a>

<details>
<summary>13. Mika、onboarding 與新工作區文案（9 個檔案，0 筆提交）</summary>

**zh-tw 專屬檔案**

無盤點差異。

**改到上游檔案的地方**

```text
e2e/onboarding-smoke.spec.ts
packages/views/onboarding/steps/step-welcome.test.tsx
packages/views/onboarding/templates/install-runtime-issue.ts
packages/views/onboarding/templates/mika.ts
packages/views/workspace/celestial-workspace-names.ts
server/internal/handler/mika_agent.go
server/internal/handler/mika_onboarding_endpoint_test.go
server/internal/handler/mika_onboarding_opening.go
server/internal/handler/mika_onboarding_opening_test.go
```

**歷史提交**

併入其他項目的跨層提交，見第 10、19 項。

</details>

<a name="files-14"></a>

<details>
<summary>14. CLI 互動文案及回傳契約（4 個檔案，1 筆提交）</summary>

**zh-tw 專屬檔案**

```text
server/cmd/multica/cmd_setup_auth_test.go
```

**改到上游檔案的地方**

```text
server/cmd/multica/cmd_auth.go
server/cmd/multica/cmd_login.go
server/cmd/multica/cmd_login_test.go
```

**歷史提交**

```text
dcb04e14aa test(sync): align auth status assertions with upstream CLI behavior
```

</details>

<a name="files-15"></a>

<details>
<summary>15. Desktop 每機器憑證與登入交接（17 個檔案，1 筆提交）</summary>

**zh-tw 專屬檔案**

```text
apps/desktop/src/main/daemon-manager-auth.test.ts
apps/desktop/src/main/desktop-token.test.ts
apps/desktop/src/main/desktop-token.ts
apps/desktop/src/renderer/src/platform/desktop-token-control.ts
server/internal/handler/desktop_machine_isolation_test.go
```

**改到上游檔案的地方**

```text
apps/desktop/src/renderer/src/App.auth-recovery.test.tsx
apps/desktop/src/renderer/src/App.tsx
apps/desktop/src/renderer/src/pages/settings-page.tsx
apps/desktop/src/renderer/src/platform/daemon-reauth.test.ts
apps/desktop/src/renderer/src/platform/daemon-reauth.ts
apps/web/app/auth/callback/page.test.tsx
packages/views/settings/components/settings-page.tsx
packages/views/settings/components/tokens-tab.test.tsx
packages/views/settings/components/tokens-tab.tsx
packages/views/settings/index.ts
server/internal/handler/daemon.go
server/internal/handler/daemon_test.go
```

**歷史提交**

```text
8499b19d8b fix(auth): prevent repeated OAuth code exchange
```

</details>

<a name="files-16"></a>

<details>
<summary>16. 任務描述與 Agent 資料明示儲存（7 個檔案，0 筆提交）</summary>

**zh-tw 專屬檔案**

無盤點差異。

**改到上游檔案的地方**

```text
packages/views/agents/components/agent-detail-inspector.description.test.tsx
packages/views/agents/components/agent-detail-inspector.labels.test.tsx
packages/views/agents/components/agent-detail-inspector.test.tsx
packages/views/agents/components/agent-detail-inspector.profile.test.tsx
packages/views/agents/components/agent-detail-inspector.tsx
packages/views/issues/components/issue-detail.test.tsx
packages/views/issues/components/issue-detail.tsx
```

**歷史提交**

併入其他項目的跨層提交，見第 10、19 項。

</details>

<a name="files-17"></a>

<details>
<summary>17. 可移動 Chat 浮動按鈕（5 個檔案，0 筆提交）</summary>

**zh-tw 專屬檔案**

```text
packages/views/chat/components/use-chat-fab-position.test.tsx
packages/views/chat/components/use-chat-fab-position.ts
```

**改到上游檔案的地方**

```text
packages/core/chat/store.test.ts
packages/core/chat/store.ts
packages/views/chat/components/chat-fab.tsx
```

**歷史提交**

併入其他項目的跨層提交，見第 10、19 項。

</details>

<a name="files-18"></a>

<details>
<summary>18. Antigravity 串流與活動訊號（2 個檔案，1 筆提交）</summary>

**zh-tw 專屬檔案**

無盤點差異。

**改到上游檔案的地方**

```text
server/pkg/agent/antigravity.go
server/pkg/agent/antigravity_test.go
```

**歷史提交**

```text
4382e7bb32 test(agent): separate Antigravity activity from session announcement
```

</details>

<a name="files-19"></a>

<details>
<summary>19. CI、共通整合與測試修正（47 個檔案，17 筆提交）</summary>

**zh-tw 專屬檔案**

```text
docs/zh-tw-maintenance.md
```

**改到上游檔案的地方**

```text
.github/workflows/ci.yml
Dockerfile.web
e2e/agents-search-narrow.spec.ts
e2e/docs.spec.ts
e2e/fixtures.ts
e2e/html-preview-fullscreen.spec.ts
e2e/issues.spec.ts
e2e/local-stream-compat.spec.ts
e2e/project-creator-deletion.spec.ts
e2e/quick-actions.spec.ts
e2e/runtime-sharing.spec.ts
packages/views/agents/components/agent-activity-hover-content.test.tsx
packages/views/agents/components/agents-page.test.tsx
packages/views/agents/components/tabs/task-failure.test.ts
packages/views/agents/create/builder-workspace.test.tsx
packages/views/autopilots/components/schedule-editor/describe.test.ts
packages/views/autopilots/components/workspace-wakeups.test.tsx
packages/views/common/color-picker.test.tsx
packages/views/common/relative-time.test.tsx
packages/views/common/task-transcript/agent-transcript-dialog.test.tsx
packages/views/common/task-transcript/context-receipt.test.tsx
packages/views/docs/components/docs-home-page.test.tsx
packages/views/editor/extensions/block-insert-suggestion.test.tsx
packages/views/editor/extensions/mention-suggestion.test.tsx
packages/views/editor/html-viewport-frame.test.tsx
packages/views/editor/table-preview.test.tsx
packages/views/inbox/components/inbox-snooze-menu.test.tsx
packages/views/issues/components/execution-log-section.test.tsx
packages/views/issues/components/issue-sidebar-add-row.test.tsx
packages/views/issues/components/issue-sidebar-footer.test.tsx
packages/views/issues/components/source-context-viewer.test.tsx
packages/views/issues/components/system-wakeup-chip.test.tsx
packages/views/issues/components/wakeup-activity.test.tsx
packages/views/issues/components/wakeup-create.test.tsx
packages/views/issues/components/wakeups-section.test.tsx
packages/views/runtimes/components/charts/activity-heatmap.test.tsx
packages/views/runtimes/components/runtime-profiles-dialog.test.tsx
packages/views/search/search-command.test.tsx
packages/views/settings/components/preferences-tab.test.tsx
packages/views/squads/components/squads-page.test.tsx
playwright.config.ts
scripts/dev-env.test.sh
server/internal/daemon/empty_output_completion_test.go
server/internal/daemon/runtime_isolation_test.go
server/internal/handler/runtime_visibility_test.go
server/internal/service/chat_wakeup_test.go
```

**歷史提交**

```text
28929bad7f fix(sync): reconcile Taiwan contracts with upstream 0.15.0
872aecb0ab test(sync): align feature fixtures with the Taiwan edition
5a9832cdb5 fix(sync): align localized copy and backend tests with upstream contracts
d78b5e35c5 test(e2e): wait for upstream search, Docs, and preview interactions
d99719d986 test(sync): make Go fixtures independent of suite runtime
a6728b78ea fix(sync): reconcile Taiwan UI with upstream 0.13.0
9d260ecd65 fix(sync): reconcile Taiwan behavior with the v0.11.1 upstream contracts
a743fbbf9d test(integration): isolate CLI fixtures and align canonical navigation
2804a7321e test(e2e): use visible navigation and selected runtime controls
89a44fd965 test(e2e): align canonical issue routes and current filter controls
b23a50151d test(e2e): resolve relative stream capability URL
54405445c1 docs(zh-tw): record 0.8.2 integration baseline
ed9f6ca306 test(e2e): update app settings and hosted plugin contracts
0a18b3c9f8 test(integration): reconcile locale and history contracts after upstream sync
453e297c54 fix(build): include the shared test workspace in the web image
0f4f4e0fb1 test(zh-tw): use the typed timeline button query
cded92aa69 feat(zh-tw): rebuild Taiwan backend layers on upstream 0.8.1
```

</details>

<a name="files-20"></a>

<details>
<summary>20. 已退場的看板欄寬選項（0 個檔案，2 筆提交）</summary>

**zh-tw 專屬檔案**

無盤點差異。

**改到上游檔案的地方**

無盤點差異。

**歷史提交**

```text
d5c744c1e8 test(sync): retire checks for removed board width controls
0a7fc3ea6f fix(ui): restore upstream issue board widths
```

</details>

<a name="files-21"></a>

<details>
<summary>21. 登入驗證碼期限（2 個檔案，0 筆提交）</summary>

**zh-tw 專屬檔案**

```text
server/internal/handler/auth_code_lifetime_test.go
```

**改到上游檔案的地方**

```text
server/internal/service/email.go
```

**歷史提交**

無獨立歸入此項的提交。

</details>

<a name="files-22"></a>

<details>
<summary>22. Agent 工具權限與錯誤統計（76 個檔案，5 筆提交）</summary>

**zh-tw 專屬檔案**（21 個）

```text
docs/assets/tool-telemetry/tool-telemetry-data.png
docs/assets/tool-telemetry/tool-telemetry-empty.png
docs/assets/tool-telemetry/tool-telemetry-mixed.png
docs/zh-tw-features.md
packages/core/dashboard/tool-telemetry.ts
packages/views/dashboard/components/tool-telemetry-tab.tsx
packages/views/locales/zh-tw/additions.json
packages/views/locales/zh-tw/additions.zh-Hans.json
server/internal/daemon/tool_telemetry.go
server/internal/daemon/tool_telemetry_real_integration_test.go
server/internal/daemon/tool_telemetry_shell.go
server/internal/daemon/tool_telemetry_test.go
server/internal/handler/tool_telemetry.go
server/internal/handler/tool_telemetry_test.go
server/migrations/1000001_tool_telemetry.down.sql
server/migrations/1000001_tool_telemetry.up.sql
server/pkg/agent/tool_outcome.go
server/pkg/agent/tool_outcome_test.go
server/pkg/db/generated/tool_telemetry.sql.go
server/pkg/db/queries/tool_telemetry.sql
server/pkg/protocol/tool_telemetry.go
```

**改到上游檔案的地方**（55 個）

```text
apps/docs/content/docs/analytics.fr.mdx
apps/docs/content/docs/analytics.ja.mdx
apps/docs/content/docs/analytics.ko.mdx
apps/docs/content/docs/analytics.mdx
apps/docs/content/docs/analytics.pt-BR.mdx
apps/docs/content/docs/analytics.zh-Hant.mdx
apps/docs/content/docs/analytics.zh.mdx
packages/core/api/client.test.ts
packages/core/api/client.ts
packages/core/api/schemas.ts
packages/core/dashboard/index.ts
packages/core/dashboard/queries.ts
packages/views/common/task-transcript/agent-transcript-dialog.tsx
packages/views/dashboard/components/dashboard-page.test.tsx
packages/views/dashboard/components/dashboard-page.tsx
packages/views/locales/en/usage.json
packages/views/locales/es/usage.json
packages/views/locales/fr/usage.json
packages/views/locales/ja/usage.json
packages/views/locales/ko/usage.json
packages/views/locales/pt-BR/usage.json
packages/views/locales/ru/usage.json
server/cmd/server/router.go
server/go.mod
server/go.sum
server/internal/cli/errors.go
server/internal/cli/errors_test.go
server/internal/daemon/client.go
server/internal/daemon/daemon.go
server/internal/handler/config.go
server/internal/handler/daemon.go
server/internal/handler/project_access.go
server/pkg/agent/agent.go
server/pkg/agent/antigravity.go
server/pkg/agent/antigravity_tools_test.go
server/pkg/agent/claude.go
server/pkg/agent/claude_test.go
server/pkg/agent/codex.go
server/pkg/agent/codex_process.go
server/pkg/agent/hermes.go
server/pkg/db/generated/agent.sql.go
server/pkg/db/generated/autopilot.sql.go
server/pkg/db/generated/chat.sql.go
server/pkg/db/generated/chat_supplement.sql.go
server/pkg/db/generated/doc_task.sql.go
server/pkg/db/generated/models.go
server/pkg/db/generated/runtime.sql.go
server/pkg/db/generated/supplement.sql.go
server/pkg/db/generated/task_cleanup.sql.go
server/pkg/db/generated/task_message.sql.go
server/pkg/db/generated/wakeup.sql.go
server/pkg/db/generated/workflow_handoff.sql.go
server/pkg/db/queries/agent.sql
server/pkg/db/queries/task_message.sql
server/sqlc.yaml
```

**歷史提交**

```text
ba6e5fd56b feat: record tool failures and permission denials
62d47a3262 fix: recognize tool denials and preserve ACP updates
affdd47059 fix: recognize HTTP denials around CLI output
b7c4583920 fix: detect gh denials joined to JSON output
```

第 5 筆為本次 PR 的 migration 改號、特點文件及合成資料截圖。

</details>
