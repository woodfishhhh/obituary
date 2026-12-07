import type { Lang } from "@/locales";
import type { RadarCategoryId, ScenarioId } from "@/lib/lab-state";

export interface LabCopy {
  badge: string;
  head: string;
  lead: string;
  tabs: { challenge: string; radar: string; capsule: string; estimator: string };
  challenge: {
    progress: (done: number) => string;
    cleared: string;
    scenarioLabel: string;
    scenarios: Record<ScenarioId, { label: string; triggerCmd: string; targetFile: string; guardMsg: string; graveMsg: string; restoredMsg: string }>;
    steps: [string, string, string];
    actions: [string, string, string];
    replay: string;
    statusIdle: string;
    statusGuarded: string;
    statusBuried: string;
    statusRestored: string;
  };
  radar: {
    title: string;
    subtitle: string;
    readonlyNote: string;
    selectedSummary: (gb: number, files: number) => string;
    apply7d: string;
    applied7d: (gb: number) => string;
    reset: string;
    categories: Record<RadarCategoryId, { label: string; hint: string }>;
  };
  capsule: {
    title: string;
    subtitle: string;
    ttlLabel: string;
    ttls: [string, string, string];
    dropHint: string;
    droppedCount: (n: number) => string;
    reset: string;
    samples: { name: string; size: string; tag: string }[];
  };
  estimator: {
    title: string;
    subtitle: string;
    yearlyLabel: string;
    monthlyLabel: (gb: number) => string;
    sliders: { downloads: string; chat: string; captures: string; dev: string };
    unitPerMonth: string;
    unitPerYear: string;
  };
  cta: {
    ready: string;
    installLink: string;
    mirrorTag: string;
  };
}

const zhLab: LabCopy = {
  badge: "30 秒互动通关体验",
  head: "不用安装，先在这里亲手试一遍",
  lead: "点三下体验「拦误删 → 同盘进墓地 → 一键瞬间复活」，再顺手扫一眼空间雷达气泡、迷你投递胶囊和 C 盘年省空间估算。",
  tabs: {
    challenge: "30 秒误删复活",
    radar: "空间雷达气泡",
    capsule: "迷你投递胶囊",
    estimator: "C 盘节省估算",
  },
  challenge: {
    progress: (n) => `通关进度 ${n} / 3`,
    cleared: "已通关 · 后悔药生效！",
    scenarioLabel: "切换体验场景",
    scenarios: {
      desktop: {
        label: "日常手滑 Shift+Delete",
        triggerCmd: "Shift + Delete  年度汇报_终版.pptx",
        targetFile: "桌面/年度汇报_终版.pptx",
        guardMsg: "文件墓碑已拦下永久删除，改用同盘可复活下葬（0 拷贝，保留原属性）。",
        graveMsg: "已安全移入同盘墓地 #42 · 保留 7 天 · 随时可原样复活。",
        restoredMsg: "已无损放回「桌面/年度汇报_终版.pptx」，绝不覆盖同名新文件。",
      },
      agent: {
        label: "AI 一句 rm -rf",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "删除护栏已拦下 rm -rf，自动替换为等价的 obit rm -rf（原 rm 未执行）。",
        graveMsg: "整目录已秒移入墓地 #108 · 7 天内一条 obit resurrect 108 即可还原。",
        restoredMsg: "已原样放回 project/build/，目录结构与时间戳完整保留。",
      },
    },
    steps: ["1. 触发误删并拦截", "2. 同盘秒进墓地", "3. 一键瞬间复活"],
    actions: ["模拟手滑误删", "安全移入同盘墓地", "一键瞬间复活"],
    replay: "重新玩一遍",
    statusIdle: "等待触发：点击按钮模拟一次高危误删",
    statusGuarded: "已拦截：原文件完好无损，等待移入同盘墓地",
    statusBuried: "墓地中（7 天可复活）：点击立刻原样找回",
    statusRestored: "复活成功！原文件已完好回到原处",
  },
  radar: {
    title: "空间雷达只读体检（点击气泡勾选）",
    subtitle: "不删任何东西，先帮你把隐藏的大块垃圾按类别浮出来。",
    readonlyNote: "严格只读扫描 · 自动硬排除微信/QQ 聊天数据库与系统目录",
    selectedSummary: (gb, files) => `已选 ${gb.toFixed(1)} GB · ${files.toLocaleString()} 个可托管项`,
    apply7d: "给选中项一键设 7 天保质期",
    applied7d: (gb) => `已为 ${gb.toFixed(1)} GB 设好 7 天保质期（到期进墓地，7 天内仍可复活）`,
    reset: "重置勾选",
    categories: {
      apps: { label: "微信 / QQ 接收", hint: "仅扫接收文件，聊天库硬排除" },
      media: { label: "录屏与大文件", hint: "超过 100 MB 的临时视频/镜像" },
      archives: { label: "已解压压缩包", hint: "已有同名解压目录的 .zip/.7z" },
      installers: { label: "老安装包", hint: "装完即忘的 .exe / .dmg / .msi" },
      temp: { label: "7 天陈旧临时项", hint: "可选 %TEMP% 陈旧缓存" },
    },
  },
  capsule: {
    title: "随手丢 · 迷你投递胶囊窗预览",
    subtitle: "平时缩在桌面角落不挡视线，点击下面任意临时文件即可体验「一拖即设保质期」。",
    ttlLabel: "默认保质期",
    ttls: ["1 天后", "7 天后", "30 天后"],
    dropHint: "点击左侧任意文件，扔进迷你胶囊",
    droppedCount: (n) => `胶囊已托管 ${n} 项`,
    reset: "清空胶囊",
    samples: [
      { name: "安装包_v2.4.exe", size: "68 MB", tag: "下载" },
      { name: "微信视频_会议录屏.mp4", size: "240 MB", tag: "微信接收" },
      { name: "合同草稿_临时对比.docx", size: "4.2 MB", tag: "桌面" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "AI 产物" },
    ],
  },
  estimator: {
    title: "轻量 C 盘空间节省估算器",
    subtitle: "按你的日常使用习惯拖动滑块，看看一年能自动省出多少 C 盘空间。",
    yearlyLabel: "预计每年可自动释放",
    monthlyLabel: (gb) => `约 ${gb.toFixed(1)} GB / 月（保守按 75% 瞬态占比估算）`,
    sliders: {
      downloads: "浏览器下载与老安装包",
      chat: "微信 / QQ / 飞书接收文件",
      captures: "桌面截图与录屏",
      dev: "AI 临时目录 / 构建缓存",
    },
    unitPerMonth: "GB / 月",
    unitPerYear: "GB / 年",
  },
  cta: {
    ready: "体验完了？30 秒装到你的电脑上，永久免费开源",
    installLink: "查看命令行与多平台安装",
    mirrorTag: "国内镜像直连",
  },
};

const enLab: LabCopy = {
  badge: "30-Second Interactive Sandbox",
  head: "Try FileTomb right here before you install",
  lead: "Click through three steps — stop an accidental delete, bury on the same drive, and restore in one click — then explore Space Radar bubbles, the quick-drop capsule, and a disk-space estimator.",
  tabs: {
    challenge: "30s Delete & Restore",
    radar: "Space Radar Bubbles",
    capsule: "Quick-Drop Capsule",
    estimator: "Space Estimator",
  },
  challenge: {
    progress: (n) => `Progress ${n} / 3`,
    cleared: "Cleared — 7-day undo verified!",
    scenarioLabel: "Choose scenario",
    scenarios: {
      desktop: {
        label: "Accidental Shift+Delete",
        triggerCmd: "Shift + Delete  Q4_Report_Final.pptx",
        targetFile: "Desktop/Q4_Report_Final.pptx",
        guardMsg: "FileTomb intercepted the permanent delete and routed it to a same-drive restorable burial.",
        graveMsg: "Safely moved to same-drive grave #42 · kept for 7 days · one-click restore anytime.",
        restoredMsg: "Restored untouched to Desktop/Q4_Report_Final.pptx — newer files with the same name are never overwritten.",
      },
      agent: {
        label: "AI runs rm -rf",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "Delete guard blocked rm -rf and offered the safe equivalent obit rm -rf (raw rm never ran).",
        graveMsg: "Directory moved in 0-copy rename to grave #108 · restore anytime with obit resurrect 108.",
        restoredMsg: "Restored intact to project/build/ with original structure preserved.",
      },
    },
    steps: ["1. Intercept delete", "2. Same-drive burial", "3. Instant restore"],
    actions: ["Simulate accidental delete", "Move safely to graveyard", "Restore in one click"],
    replay: "Replay",
    statusIdle: "Ready: trigger a simulated destructive delete",
    statusGuarded: "Blocked: original file untouched, ready for safe burial",
    statusBuried: "In graveyard (7 days left): click to restore instantly",
    statusRestored: "Restored! Your file is back where it belongs",
  },
  radar: {
    title: "Read-only Space Radar (click bubbles to select)",
    subtitle: "Nothing is deleted — inspect where large temporary clutter hides first.",
    readonlyNote: "Strictly read-only scan · chat databases and system folders are hard-excluded",
    selectedSummary: (gb, files) => `Selected ${gb.toFixed(1)} GB · ${files.toLocaleString()} items`,
    apply7d: "Set 7-day lifespan on selection",
    applied7d: (gb) => `7-day lifespan scheduled for ${gb.toFixed(1)} GB (buried when due, restorable for 7 days)`,
    reset: "Reset",
    categories: {
      apps: { label: "Chat Receive Folders", hint: "Received files only; chat DBs untouched" },
      media: { label: "Captures & Large Files", hint: "Temporary recordings & images > 100 MB" },
      archives: { label: "Extracted Archives", hint: ".zip/.7z already unpacked beside them" },
      installers: { label: "Old Installers", hint: "Forgotten .exe / .dmg / .msi packages" },
      temp: { label: "7d Stale Temp Items", hint: "Opt-in stale %TEMP% leftovers" },
    },
  },
  capsule: {
    title: "Quick-Drop Mini Capsule Preview",
    subtitle: "Stays unobtrusive in the corner. Click any sample file below to drop it onto the capsule and assign an expiry.",
    ttlLabel: "Expiry",
    ttls: ["1 day", "7 days", "30 days"],
    dropHint: "Click any file on the left to drop it in",
    droppedCount: (n) => `${n} items tracked in capsule`,
    reset: "Clear capsule",
    samples: [
      { name: "installer_v2.4.exe", size: "68 MB", tag: "Downloads" },
      { name: "meeting_recording.mp4", size: "240 MB", tag: "Chat receive" },
      { name: "contract_draft_v2.docx", size: "4.2 MB", tag: "Desktop" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "AI artifact" },
    ],
  },
  estimator: {
    title: "Disk Space Savings Estimator",
    subtitle: "Adjust the sliders for your monthly clutter to see how much drive space FileTomb frees per year.",
    yearlyLabel: "Estimated space freed per year",
    monthlyLabel: (gb) => `~${gb.toFixed(1)} GB / month (conservative transient estimate)`,
    sliders: {
      downloads: "Downloads & old installers",
      chat: "WeChat / QQ / Telegram / Feishu files",
      captures: "Screenshots & screen recordings",
      dev: "AI scratch dirs & build caches",
    },
    unitPerMonth: "GB / mo",
    unitPerYear: "GB / yr",
  },
  cta: {
    ready: "Ready to keep your drive clean with a 7-day safety net? Free & open source.",
    installLink: "CLI & all platforms",
    mirrorTag: "CN mirror",
  },
};

const zhTwLab: LabCopy = {
  ...zhLab,
  badge: "30 秒互動通關體驗",
  head: "不用安裝，先在這裡親手試一遍",
  lead: "點三下體驗「攔誤刪 → 同磁碟進墓地 → 一鍵瞬間復活」，再看看空間雷達氣泡、迷你投遞膠囊與年省空間估算。",
  tabs: { challenge: "30 秒誤刪復活", radar: "空間雷達氣泡", capsule: "迷你投遞膠囊", estimator: "空間節省估算" },
  cta: { ready: "體驗完了？30 秒裝到你的電腦上，永久免費開源", installLink: "查看命令列與多平台安裝", mirrorTag: "鏡像直連" },
};

const jaLab: LabCopy = {
  ...enLab,
  badge: "30秒インタラクティブ体験",
  head: "インストール前にここで試す",
  lead: "「誤削除をブロック → 同ドライブ墓地へ移動 → ワンクリック復元」を3ステップで体験。Space Radarバブル、ミニドロップカプセル、容量節約シミュレーターも試せます。",
  tabs: { challenge: "30秒誤削除＆復元", radar: "Space Radar", capsule: "ミニカプセル", estimator: "容量節約試算" },
  cta: { ready: "気に入りましたか？無料・オープンソースで30秒インストール。", installLink: "CLI・他OSのインストール", mirrorTag: "ミラー" },
};

const koLab: LabCopy = {
  ...enLab,
  badge: "30초 인터랙티브 체험",
  head: "설치 전에 바로 체험해 보세요",
  lead: "오삭제 차단 → 같은 드라이브 묘지 이동 → 원클릭 복원을 3단계로 체험하고, Space Radar 버블과 미니 드롭 캡슐, 용량 절약 계산기를 살펴보세요.",
  tabs: { challenge: "30초 오삭제·복원", radar: "Space Radar", capsule: "미니 캡슐", estimator: "용량 절약 계산" },
  cta: { ready: "지금 바로 무료 오픈소스 FileTomb을 설치해 보세요.", installLink: "CLI 및 전체 플랫폼", mirrorTag: "미러" },
};

const deLab: LabCopy = {
  ...enLab,
  badge: "30-Sekunden-Sandbox",
  head: "Direkt hier vor der Installation ausprobieren",
  tabs: { challenge: "30s Schutz & Rettung", radar: "Space Radar", capsule: "Drop-Kapsel", estimator: "Speicher-Rechner" },
  cta: { ready: "Bereit für das 7-Tage-Sicherheitsnetz? Kostenlos & Open Source.", installLink: "CLI & alle Systeme", mirrorTag: "Mirror" },
};

const frLab: LabCopy = {
  ...enLab,
  badge: "Bac à sable 30 secondes",
  head: "Essayez FileTomb ici avant de l'installer",
  tabs: { challenge: "30s Protection & Retour", radar: "Space Radar", capsule: "Mini-capsule", estimator: "Estimateur d'espace" },
  cta: { ready: "Prêt à garder votre disque propre avec 7 jours de filet de sécurité ?", installLink: "CLI et autres systèmes", mirrorTag: "Miroir" },
};

const esLab: LabCopy = {
  ...enLab,
  badge: "Prueba interactiva de 30 s",
  head: "Pruébalo aquí antes de instalar",
  tabs: { challenge: "30s Borrado y Rescate", radar: "Space Radar", capsule: "Cápsula rápida", estimator: "Calculadora de espacio" },
  cta: { ready: "¿Listo para instalarlo? Gratis, abierto y 100% local.", installLink: "CLI y todas las plataformas", mirrorTag: "Espejo" },
};

const ptBrLab: LabCopy = {
  ...enLab,
  badge: "Teste interativo de 30 s",
  head: "Experimente aqui antes de instalar",
  tabs: { challenge: "30s Proteção e Resgate", radar: "Space Radar", capsule: "Cápsula rápida", estimator: "Estimador de espaço" },
  cta: { ready: "Pronto para instalar? Gratuito, código aberto e 100% local.", installLink: "CLI e todas as plataformas", mirrorTag: "Espelho" },
};

const ruLab: LabCopy = {
  ...enLab,
  badge: "Интерактивный тест за 30 сек",
  head: "Попробуйте FileTomb прямо здесь до установки",
  tabs: { challenge: "30с Защита и возврат", radar: "Space Radar", capsule: "Мини-капсула", estimator: "Оценка экономии" },
  cta: { ready: "Готовы установить? Бесплатно, открытый код, 100% локально.", installLink: "CLI и все платформы", mirrorTag: "Зеркало" },
};

const labByLang: Record<Lang, LabCopy> = {
  zh: zhLab,
  en: enLab,
  "zh-TW": zhTwLab,
  ja: jaLab,
  ko: koLab,
  de: deLab,
  es: esLab,
  fr: frLab,
  "pt-BR": ptBrLab,
  ru: ruLab,
};

export function getLabCopy(lang: Lang): LabCopy {
  return labByLang[lang] ?? enLab;
}
