import type { LandingDict } from "./types";
import { zhDemoCopy } from "./demo-zh";

export const zhSiteCopy: Pick<LandingDict, "site" | "home" | "demo" | "meta"> = {
  demo: zhDemoCopy,
  meta: {
    home: {
      title: "Multica — 研發團隊的 Agent 工作台",
      description:
        "將 Antigravity、Claude Code、Codex 等 Agent 接上同一張看板，持續處理開發、審查與定期巡檢，由團隊逐項驗收。",
      ogTitle: "Multica — 研發團隊的 Agent 工作台",
      ogDescription: "讓團隊與現有的 Agent 共用看板，支援雲端與自架部署。",
    },
    about: {
      title: "關於我們",
      description: "認識 Multica（Multiplexed Information and Computing Agent），原始碼公開的研發團隊 Agent 工作台。",
      ogTitle: "關於 Multica",
      ogDescription: "Multica 的由來，以及我們為什麼為研發團隊打造 Agent 工作台。",
    },
    changelog: {
      title: "更新日誌",
      description: "看看 Multica 有什麼新變化：最新功能、改進和修復。",
      ogTitle: "更新日誌 | Multica",
      ogDescription: "Multica 的最新更新和版本發布。",
    },
    contactSales: {
      title: "聯絡商務",
      description: "和 Multica 團隊聊聊，如何讓你的研發團隊和現有 Agent 共用一個工作台。",
      ogTitle: "聯絡商務 — Multica",
      ogDescription: "介紹一下你的團隊，我們會在三個工作日內回覆。",
    },
    download: {
      title: "下載 Multica",
      description: "下載適用於 macOS、Windows 或 Linux 的 Multica，或在伺服器和遠端開發機上安裝 CLI。",
      ogTitle: "下載 Multica",
      ogDescription: "取得自帶守護程序的 Multica 桌面應用，或在伺服器和遠端開發機上安裝 CLI。",
    },
    licensing: {
      title: "授權協議",
      description: "什麼時候可以免費使用 Multica，什麼時候需要商業授權，用常見場景講清楚。",
      ogTitle: "授權協議 — Multica",
      ogDescription: "在組織內部自行架設免費。把 Multica 作為代管服務提供給他人，需要商業授權。",
    },
    pricing: {
      title: "定价",
      description: "小团队免费，Pro 和 Business 按成员计费，Scale 不数人头固定月费，Enterprise 满足安全和私有化部署需求。所有套餐的智能体都不限数量。",
      ogTitle: "定价 — Multica",
      ogDescription: "按团队成员付费，智能体随便用。",
    },
    privacy: {
      title: "隱私政策",
      description: "Multica 如何在 multica.ai 和 Multica Cloud 上收集、使用和保護個人資訊。",
      ogTitle: "隱私政策 — Multica",
      ogDescription: "Multica 如何收集、使用和保護個人資訊。",
    },
    terms: {
      title: "服务条款",
      description: "使用 multica.ai 上托管的 Multica 服务所适用的条款。",
      ogTitle: "服务条款 — Multica",
      ogDescription: "使用托管的 Multica 服务所适用的条款。",
    },
  },
  site: {
    nav: {
      product: "產品",
      solutions: "解決方案",
      resources: "資源",
      customers: "客戶",
      pricing: "價格",
      documentation: "文件",
      changelog: "更新日誌",
      useCases: "案例",
      blog: "部落格",
      download: "下載",
      company: "公司",
      about: "關於我們",
      careers: "加入我們",
      press: "媒體與品牌",
      contactSales: "聯絡商務",
      trust: "信任與合規",
      security: "安全",
      licensing: "授權協議",
      privacy: "隱私政策",
      terms: "服務條款",
    },
    header: {
      home: "Multica 首頁",
      navigation: "主導覽",
      docs: "文件",
      menu: "選單",
      githubStars: "GitHub，{count} 顆星",
      logIn: "登入",
      getStarted: "開始使用",
      dashboard: "進入工作台",
    },
    footer: {
      tagline: "研發團隊的 Agent 工作台。",
      navigation: "頁尾導覽",
      language: "語言",
      copyright: "© {year} Multica. 保留所有權利。",
      starTurns: "大家已經把這顆星吹轉了 {count} 圈",
    },
    localeSuggestion: {
      message: "Multica 提供中文版。",
      action: "切換到中文",
      dismiss: "關閉",
    },
    cta: {
      title: "今天就讓第一個AI 代理開工",
      lead: "接入你已經在用的AI 代理，給它指派第一個任務。",
      getStarted: "開始使用",
      bookDemo: "預約演示",
    },
  },
  home: {
    hero: {
      headline: "研發團隊的 Agent 工作台。",
      lead: "將團隊使用的 Antigravity、Claude Code、Codex 等 Agent 接上共用看板。例行修正、PR 審查與定時巡檢可在背景執行，每一步由團隊驗收。",
      download: "下載",
      downloadFor: "下載 {os} 版",
      alsoFor: "其他版本：{platforms}",
      bookDemo: "預約展示",
      workflowGroup: "工作流程",
      workflows: {
        ship: {
          label: "交付一個功能",
          short: "交付",
          description:
            "一個由工作流程驅動的 Multica 項目看板：任務依次經過方案、開發、程式碼審查、審批和已上線，輪流交給規劃AI 代理、程式開發AI 代理、審查AI 代理和一位同事",
        },
        triage: {
          label: "排查並修復 Bug",
          short: "修復 Bug",
          description:
            "自動化將錯誤歸入待處理，任務依序經過重現、修復、回覆與解決，由排查、QA 和開發 Agent 接力處理",
        },
        checks: {
          label: "夜間定期巡檢",
          short: "巡檢",
          description:
            "自動化在夜間建立任務，依序排查、修復、審查與合併，早上由研發團隊審查 PR",
        },
      },
    },
    logoWall: { title: "這些公司和高校的人在用 Multica" },
    features: {
      title: "為研發團隊使用的 Agent 打造",
      items: {
        runtimes: {
          title: "連線團隊的每臺電腦和伺服器",
          body: "一條命令即可連線筆電或團隊伺服器，並自動辨識 Antigravity、Claude Code、Codex 等程式開發工具。代管雲端沙箱即將推出。",
          alt: "執行環境頁面列出兩臺團隊電腦及辨識到的工具，並標示即將推出的 Multica Cloud。",
        },
        workflows: {
          title: "工作流程把每一步交接好",
          body: "給每個狀態指定負責人。任務進入下一步，就自動交給這一步的AI 代理或同事。",
          alt: "「交付一個功能」工作流程：方案交給 Lead Agent，開發交給 Backend Agent，程式碼審查交給 QA Agent，審批交給 Mia Chen，最後到已上線；右側打開了開發這一步的交接設置",
        },
        chat: {
          title: "在聊天里 @ AI 代理",
          body: "在 Slack、飛書、釘釘、企業微信、Telegram 或微信里都可以。AI 代理會讀完對話、建好任務，然後開工。",
          alt: "團隊聊天頻道：Mia 就導出失敗的問題 @ 了 Backend Agent，AI 代理在頻道里回復，附上它新建並正在處理的 Multica 任務連結",
        },
        autopilots: {
          title: "自動化在背景執行定期巡檢",
          body: "依排程排查錯誤、不穩定的單元測試與相依套件升級。闔上電腦後照常執行，早上即可審查 PR。",
          alt: "自動化清單顯示五項排程、各自的 Agent 和下次執行時間",
        },
        skills: {
          title: "全隊共享的技能",
          body: "團隊做一件事的方法只要寫一次，每個 AI 代理 都會照著做。",
          alt: "技能列表：團隊寫好的五個技能，以及用到它們的 AI 代理",
        },
      },
    },
    agents: {
      lead: "不用學新的AI 代理。",
      title: "直接用你已經在用的。",
      all: "全部 31 款 Agent",
    },
    updates: {
      eyebrow: "更新日誌",
      title: "最近發布。",
      latest: "最新",
      more: "+{count} 項",
      all: "全部版本",
    },
  },
};
