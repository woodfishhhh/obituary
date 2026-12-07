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
    scenarios: Record<
      ScenarioId,
      { label: string; triggerCmd: string; targetFile: string; guardMsg: string; graveMsg: string; restoredMsg: string }
    >;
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
    categories: Record<RadarCategoryId, { label: string; shortLabel: string; hint: string }>;
  };
  capsule: {
    title: string;
    subtitle: string;
    ttlLabel: string;
    ttls: [string, string, string];
    dropAction: string;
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
    steps: ["触发误删并拦截", "同盘秒进墓地", "一键瞬间复活"],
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
      apps: { label: "微信 / QQ 接收", shortLabel: "微信/QQ", hint: "仅扫接收文件，聊天库硬排除" },
      media: { label: "录屏与大文件", shortLabel: "录屏大文件", hint: "超过 100 MB 的临时视频/镜像" },
      archives: { label: "已解压压缩包", shortLabel: "已解压包", hint: "已有同名解压目录的 .zip/.7z" },
      installers: { label: "老安装包", shortLabel: "老安装包", hint: "装完即忘的 .exe / .dmg / .msi" },
      temp: { label: "7 天陈旧临时项", shortLabel: "陈旧临时", hint: "可选 %TEMP% 陈旧缓存" },
    },
  },
  capsule: {
    title: "随手丢 · 迷你投递胶囊窗预览",
    subtitle: "平时缩在桌面角落不挡视线，点击下面任意临时文件即可体验「一拖即设保质期」。",
    ttlLabel: "默认保质期",
    ttls: ["1 天后", "7 天后", "30 天后"],
    dropAction: "+ 投进胶囊",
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
    steps: ["Intercept delete", "Same-drive burial", "Instant restore"],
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
      apps: { label: "Chat Receive Folders", shortLabel: "Chat files", hint: "Received files only; chat DBs untouched" },
      media: { label: "Captures & Large Files", shortLabel: "Captures", hint: "Temporary recordings & images > 100 MB" },
      archives: { label: "Extracted Archives", shortLabel: "Archives", hint: ".zip/.7z already unpacked beside them" },
      installers: { label: "Old Installers", shortLabel: "Installers", hint: "Forgotten .exe / .dmg / .msi packages" },
      temp: { label: "7d Stale Temp Items", shortLabel: "Temp", hint: "Opt-in stale %TEMP% leftovers" },
    },
  },
  capsule: {
    title: "Quick-Drop Mini Capsule Preview",
    subtitle: "Stays unobtrusive in the corner. Click any sample file below to drop it onto the capsule and assign an expiry.",
    ttlLabel: "Expiry",
    ttls: ["1 day", "7 days", "30 days"],
    dropAction: "+ Drop",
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
  badge: "30 秒互動通關體驗",
  head: "不用安裝，先在這裡親手試一遍",
  lead: "點三下體驗「攔誤刪 → 同磁碟進墓地 → 一鍵瞬間復活」，再順手看看空間雷達氣泡、迷你投遞膠囊與磁碟年省空間估算。",
  tabs: {
    challenge: "30 秒誤刪復活",
    radar: "空間雷達氣泡",
    capsule: "迷你投遞膠囊",
    estimator: "空間節省估算",
  },
  challenge: {
    progress: (n) => `通關進度 ${n} / 3`,
    cleared: "已通關 · 後悔藥生效！",
    scenarioLabel: "切換體驗情境",
    scenarios: {
      desktop: {
        label: "日常手滑 Shift+Delete",
        triggerCmd: "Shift + Delete  年度簡報_終版.pptx",
        targetFile: "桌面/年度簡報_終版.pptx",
        guardMsg: "文件墓碑已攔下永久刪除，改用同磁碟可復活下葬（零拷貝，保留原屬性）。",
        graveMsg: "已安全移入同磁碟墓地 #42 · 保留 7 天 · 隨時可原樣復活。",
        restoredMsg: "已無損放回「桌面/年度簡報_終版.pptx」，絕不覆蓋同名新檔案。",
      },
      agent: {
        label: "AI 一句 rm -rf",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "刪除護欄已攔下 rm -rf，自動改為等價的 obit rm -rf（原 rm 未執行）。",
        graveMsg: "整份資料夾已秒移入墓地 #108 · 7 天內一條 obit resurrect 108 即可還原。",
        restoredMsg: "已原樣放回 project/build/，資料夾結構與時間戳記完整保留。",
      },
    },
    steps: ["觸發誤刪並攔截", "同磁碟秒進墓地", "一鍵瞬間復活"],
    actions: ["模擬手滑誤刪", "安全移入同磁碟墓地", "一鍵瞬間復活"],
    replay: "重新體驗一次",
    statusIdle: "等待觸發：點選按鈕模擬一次高風險誤刪",
    statusGuarded: "已攔截：原始檔案完好無損，等待移入同磁碟墓地",
    statusBuried: "墓地中（7 天可復活）：點選立刻原樣找回",
    statusRestored: "復活成功！原始檔案已完好回到原處",
  },
  radar: {
    title: "空間雷達唯讀健檢（點選氣泡勾選）",
    subtitle: "不刪任何檔案，先幫你把藏在角落的大塊暫存檔按類別浮出來。",
    readonlyNote: "嚴格唯讀掃描 · 自動硬排除微信 / QQ 聊天資料庫與系統目錄",
    selectedSummary: (gb, files) => `已選 ${gb.toFixed(1)} GB · ${files.toLocaleString()} 個可託管項目`,
    apply7d: "為選取項目一鍵設 7 天保存期限",
    applied7d: (gb) => `已為 ${gb.toFixed(1)} GB 設好 7 天保存期限（到期進墓地，7 天內仍可復活）`,
    reset: "重設勾選",
    categories: {
      apps: { label: "微信 / QQ 接收檔案", shortLabel: "微信/QQ", hint: "僅掃描接收檔，聊天資料庫硬排除" },
      media: { label: "螢幕錄影與大檔", shortLabel: "錄影大檔", hint: "超過 100 MB 的暫存影片或映像檔" },
      archives: { label: "已解壓壓縮檔", shortLabel: "已解壓檔", hint: "已有同名解壓目錄的 .zip / .7z" },
      installers: { label: "舊安裝檔", shortLabel: "舊安裝檔", hint: "裝完即忘的 .exe / .dmg / .msi" },
      temp: { label: "7 天陳舊暫存項", shortLabel: "陳舊暫存", hint: "可選 %TEMP% 陳舊快取" },
    },
  },
  capsule: {
    title: "隨手丟 · 迷你投遞膠囊視窗預覽",
    subtitle: "平時縮在桌面角落不擋視線，點選下方任意暫存檔即可體驗「一拖即設保存期限」。",
    ttlLabel: "預設保存期限",
    ttls: ["1 天後", "7 天後", "30 天後"],
    dropAction: "+ 投入膠囊",
    dropHint: "點選左側任意檔案，丟進迷你膠囊",
    droppedCount: (n) => `膠囊已託管 ${n} 項`,
    reset: "清空膠囊",
    samples: [
      { name: "安裝檔_v2.4.exe", size: "68 MB", tag: "下載" },
      { name: "會議螢幕錄影.mp4", size: "240 MB", tag: "通訊接收" },
      { name: "合約草稿_比對版.docx", size: "4.2 MB", tag: "桌面" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "AI 產物" },
    ],
  },
  estimator: {
    title: "輕量磁碟空間節省估算器",
    subtitle: "依你的日常使用習慣拖動滑桿，看看一年能自動清出多少磁碟空間。",
    yearlyLabel: "預估每年可自動釋放",
    monthlyLabel: (gb) => `約 ${gb.toFixed(1)} GB / 月（保守以 75% 暫存占比估算）`,
    sliders: {
      downloads: "瀏覽器下載與舊安裝檔",
      chat: "微信 / QQ / 飛書接收檔案",
      captures: "桌面截圖與螢幕錄影",
      dev: "AI 暫存目錄與建置快取",
    },
    unitPerMonth: "GB / 月",
    unitPerYear: "GB / 年",
  },
  cta: {
    ready: "體驗完了？30 秒裝到你的電腦上，永久免費開源",
    installLink: "查看命令列與多平台安裝",
    mirrorTag: "鏡像直連",
  },
};

const jaLab: LabCopy = {
  badge: "30秒インタラクティブ体験",
  head: "インストール前にここで試す",
  lead: "「誤削除をブロック → 同ドライブ墓地へ移動 → ワンクリック復元」を3ステップで体験。Space Radarバブル、ミニドロップカプセル、容量節約シミュレーターも試せます。",
  tabs: {
    challenge: "30秒誤削除＆復元",
    radar: "Space Radar",
    capsule: "ミニカプセル",
    estimator: "容量節約試算",
  },
  challenge: {
    progress: (n) => `進捗 ${n} / 3`,
    cleared: "クリア · 7日間の復元保証を確認！",
    scenarioLabel: "シナリオを切り替え",
    scenarios: {
      desktop: {
        label: "うっかり Shift+Delete",
        triggerCmd: "Shift + Delete  年間レポート_最終版.pptx",
        targetFile: "Desktop/年間レポート_最終版.pptx",
        guardMsg: "FileTombが完全削除を止め、同一ドライブ上の復元可能な墓地移動へ切り替えました。",
        graveMsg: "同一ドライブの墓地 #42 へ安全に移動しました · 7日間保持 · いつでもワンクリック復元。",
        restoredMsg: "Desktop/年間レポート_最終版.pptx へ元のまま復元しました（同名の新しいファイルは上書きしません）。",
      },
      agent: {
        label: "AI が rm -rf を実行",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "削除ガードが rm -rf を遮断し、安全な obit rm -rf に案内しました（元の rm は未実行）。",
        graveMsg: "ディレクトリごと墓地 #108 へ瞬時に移動 · 7日以内なら obit resurrect 108 で復元できます。",
        restoredMsg: "project/build/ を元の構造とタイムスタンプのまま復元しました。",
      },
    },
    steps: ["誤削除をブロック", "同ドライブ墓地へ移動", "ワンクリック復元"],
    actions: ["誤削除をシミュレート", "墓地へ安全に移動", "ワンクリックで復元"],
    replay: "もう一度試す",
    statusIdle: "待機中：ボタンを押して危険な削除を再現",
    statusGuarded: "ブロック済み：元ファイルは無傷、墓地へ移動できます",
    statusBuried: "墓地で保管中（7日間復元可）：クリックですぐ元に戻せます",
    statusRestored: "復元完了！元の場所へそのまま戻りました",
  },
  radar: {
    title: "読み取り専用 Space Radar（バブルをクリックして選択）",
    subtitle: "何も削除せず、大きな一時ファイルがどこに溜まっているかをカテゴリ別に可視化します。",
    readonlyNote: "完全読み取り専用 · チャットDBとシステム領域は自動除外",
    selectedSummary: (gb, files) => `選択中 ${gb.toFixed(1)} GB · ${files.toLocaleString()} 件`,
    apply7d: "選択項目に7日の寿命を設定",
    applied7d: (gb) => `${gb.toFixed(1)} GB に7日の寿命を設定しました（期限後に墓地へ移動、さらに7日間復元可）`,
    reset: "リセット",
    categories: {
      apps: { label: "チャット受信ファイル", shortLabel: "チャット", hint: "受信ファイルのみ対象、トークDBは除外" },
      media: { label: "画面録画・大容量ファイル", shortLabel: "録画・大型", hint: "100 MB 超の一時動画やイメージ" },
      archives: { label: "展開済みアーカイブ", shortLabel: "展開済み", hint: "同名フォルダ展開済みの .zip / .7z" },
      installers: { label: "古いインストーラー", shortLabel: "インストーラ", hint: "使い終わった .exe / .dmg / .msi" },
      temp: { label: "7日以上放置の一時項目", shortLabel: "一時項目", hint: "任意選択の古い %TEMP% キャッシュ" },
    },
  },
  capsule: {
    title: "クイックドロップ · ミニカプセルのプレビュー",
    subtitle: "普段は画面隅で控えめに待機。下のサンプルをクリックしてカプセルに投げ込み、寿命設定を体験できます。",
    ttlLabel: "既定の寿命",
    ttls: ["1日後", "7日後", "30日後"],
    dropAction: "+ 投入",
    dropHint: "左のファイルをクリックしてカプセルへ投入",
    droppedCount: (n) => `カプセルで ${n} 件を管理中`,
    reset: "カプセルを空にする",
    samples: [
      { name: "installer_v2.4.exe", size: "68 MB", tag: "ダウンロード" },
      { name: "meeting_recording.mp4", size: "240 MB", tag: "チャット受信" },
      { name: "contract_draft_v2.docx", size: "4.2 MB", tag: "デスクトップ" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "AI 生成物" },
    ],
  },
  estimator: {
    title: "ディスク容量節約シミュレーター",
    subtitle: "毎月の不要ファイル量に合わせてスライダーを動かすと、年間で自動解放できる容量が分かります。",
    yearlyLabel: "年間の推定自動解放容量",
    monthlyLabel: (gb) => `月あたり約 ${gb.toFixed(1)} GB（一時ファイルの75%回収で控えめに試算）`,
    sliders: {
      downloads: "ダウンロードと古いインストーラー",
      chat: "チャットアプリの受信ファイル",
      captures: "スクリーンショットと画面録画",
      dev: "AI 一時作業ディレクトリ・ビルドキャッシュ",
    },
    unitPerMonth: "GB / 月",
    unitPerYear: "GB / 年",
  },
  cta: {
    ready: "気に入りましたか？無料・オープンソースで30秒インストール。",
    installLink: "CLI・他OSのインストール",
    mirrorTag: "ミラー",
  },
};

const koLab: LabCopy = {
  badge: "30초 인터랙티브 체험",
  head: "설치 전에 바로 체험해 보세요",
  lead: "오삭제 차단 → 같은 드라이브 묘지 이동 → 원클릭 복원을 3단계로 체험하고, Space Radar 버블과 미니 드롭 캡슐, 용량 절약 계산기를 살펴보세요.",
  tabs: {
    challenge: "30초 오삭제·복원",
    radar: "Space Radar",
    capsule: "미니 캡슐",
    estimator: "용량 절약 계산",
  },
  challenge: {
    progress: (n) => `진행률 ${n} / 3`,
    cleared: "완료 · 7일 복원 안전망 확인!",
    scenarioLabel: "체험 시나리오 선택",
    scenarios: {
      desktop: {
        label: "실수로 Shift+Delete",
        triggerCmd: "Shift + Delete  연간보고서_최종.pptx",
        targetFile: "Desktop/연간보고서_최종.pptx",
        guardMsg: "FileTomb이 영구 삭제를 가로채고 같은 드라이브의 복원 가능한 묘지 이동으로 전환했습니다.",
        graveMsg: "같은 드라이브 묘지 #42로 안전하게 이동 · 7일간 보관 · 언제든 원클릭 복원 가능.",
        restoredMsg: "Desktop/연간보고서_최종.pptx 위치로 손실 없이 복원했습니다(동일 이름의 새 파일은 덮어쓰지 않음).",
      },
      agent: {
        label: "AI가 rm -rf 실행",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "삭제 가드가 rm -rf를 차단하고 안전한 obit rm -rf를 안내했습니다(원본 rm 미실행).",
        graveMsg: "폴더 전체를 묘지 #108로 즉시 이동 · 7일 안에 obit resurrect 108로 복원 가능합니다.",
        restoredMsg: "project/build/ 폴더를 원래 구조와 타임스탬프 그대로 복원했습니다.",
      },
    },
    steps: ["오삭제 감지 및 차단", "같은 드라이브 묘지 이동", "원클릭 즉시 복원"],
    actions: ["실수 삭제 시뮬레이션", "묘지로 안전하게 이동", "원클릭으로 복원"],
    replay: "다시 해보기",
    statusIdle: "대기 중: 버튼을 눌러 위험한 삭제를 재현하세요",
    statusGuarded: "차단됨: 원본 파일은 안전하며 묘지 이동을 기다리는 중",
    statusBuried: "묘지 보관 중(7일 복원 가능): 클릭해 즉시 되돌리기",
    statusRestored: "복원 완료! 원본 파일이 원래 자리로 돌아왔습니다",
  },
  radar: {
    title: "읽기 전용 Space Radar (버블을 클릭해 선택)",
    subtitle: "아무것도 삭제하지 않고, 숨어 있는 대용량 임시 파일만 카테고리별로 먼저 보여줍니다.",
    readonlyNote: "엄격한 읽기 전용 스캔 · 메신저 채팅 DB와 시스템 폴더 자동 제외",
    selectedSummary: (gb, files) => `선택됨 ${gb.toFixed(1)} GB · ${files.toLocaleString()}개 항목`,
    apply7d: "선택 항목에 7일 수명 지정",
    applied7d: (gb) => `${gb.toFixed(1)} GB에 7일 수명을 지정했습니다(만료 시 묘지 이동, 7일간 복원 가능)`,
    reset: "선택 초기화",
    categories: {
      apps: { label: "메신저 수신 파일", shortLabel: "채팅 파일", hint: "수신 파일만 검사, 채팅 DB는 완전 제외" },
      media: { label: "화면 녹화 및 대용량", shortLabel: "녹화·대용량", hint: "100 MB 초과 임시 영상·이미지" },
      archives: { label: "압축 해제된 파일", shortLabel: "압축 해제", hint: "이미 풀린 폴더가 있는 .zip / .7z" },
      installers: { label: "오래된 설치 파일", shortLabel: "설치 파일", hint: "설치 후 남은 .exe / .dmg / .msi" },
      temp: { label: "7일 지난 임시 항목", shortLabel: "임시 항목", hint: "선택형 오래된 %TEMP% 잔여물" },
    },
  },
  capsule: {
    title: "바로 던지기 · 미니 드롭 캡슐 미리보기",
    subtitle: "평소엔 화면 구석에 조용히 머뭅니다. 아래 샘플 파일을 클릭해 캡슐에 넣고 만료 기한을 정해 보세요.",
    ttlLabel: "기본 만료",
    ttls: ["1일 후", "7일 후", "30일 후"],
    dropAction: "+ 넣기",
    dropHint: "왼쪽 파일을 클릭해 미니 캡슐에 넣어 보세요",
    droppedCount: (n) => `캡슐에서 ${n}개 항목 관리 중`,
    reset: "캡슐 비우기",
    samples: [
      { name: "installer_v2.4.exe", size: "68 MB", tag: "다운로드" },
      { name: "meeting_recording.mp4", size: "240 MB", tag: "메신저 수신" },
      { name: "contract_draft_v2.docx", size: "4.2 MB", tag: "바탕화면" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "AI 산출물" },
    ],
  },
  estimator: {
    title: "디스크 공간 절약 계산기",
    subtitle: "매달 쌓이는 임시 파일 양에 맞춰 슬라이더를 조절해 연간 자동 확보 용량을 확인하세요.",
    yearlyLabel: "연간 예상 자동 확보 용량",
    monthlyLabel: (gb) => `월 약 ${gb.toFixed(1)} GB (임시 파일 75% 회수 기준 보수적 추정)`,
    sliders: {
      downloads: "브라우저 다운로드 및 오래된 설치 파일",
      chat: "메신저 수신 파일",
      captures: "스크린샷 및 화면 녹화",
      dev: "AI 임시 폴더 및 빌드 캐시",
    },
    unitPerMonth: "GB / 월",
    unitPerYear: "GB / 년",
  },
  cta: {
    ready: "지금 바로 무료 오픈소스 FileTomb을 설치해 보세요.",
    installLink: "CLI 및 전체 플랫폼",
    mirrorTag: "미러",
  },
};

const deLab: LabCopy = {
  badge: "30-Sekunden-Sandbox",
  head: "Direkt hier vor der Installation ausprobieren",
  lead: "Erlebe in drei Klicks „Löschung abfangen → Auf demselben Laufwerk sichern → Sofort wiederherstellen“ und teste Space Radar, Drop-Kapsel sowie den Speicher-Rechner.",
  tabs: {
    challenge: "30s Schutz & Rettung",
    radar: "Space Radar",
    capsule: "Drop-Kapsel",
    estimator: "Speicher-Rechner",
  },
  challenge: {
    progress: (n) => `Fortschritt ${n} / 3`,
    cleared: "Geschafft · 7-Tage-Rettung bestätigt!",
    scenarioLabel: "Szenario wählen",
    scenarios: {
      desktop: {
        label: "Versehentliches Umschalt+Entf",
        triggerCmd: "Shift + Delete  Jahresbericht_Final.pptx",
        targetFile: "Desktop/Jahresbericht_Final.pptx",
        guardMsg: "FileTomb hat das endgültige Löschen gestoppt und in ein wiederherstellbares Grab auf demselben Laufwerk umgeleitet.",
        graveMsg: "Sicher in Grab #42 verschoben (ohne Kopieren) · 7 Tage aufbewahrt · jederzeit mit einem Klick zurück.",
        restoredMsg: "Unversehrt nach Desktop/Jahresbericht_Final.pptx wiederhergestellt — neuere Dateien gleichen Namens werden nie überschrieben.",
      },
      agent: {
        label: "KI führt rm -rf aus",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "Der Löschschutz blockierte rm -rf und bot das sichere Gegenstück obit rm -rf an (rm lief nie).",
        graveMsg: "Verzeichnis direkt in Grab #108 verschoben · binnen 7 Tagen per obit resurrect 108 wiederherstellbar.",
        restoredMsg: "Vollständig nach project/build/ inklusive Struktur und Zeitstempeln wiederhergestellt.",
      },
    },
    steps: ["Löschung abfangen", "Sicher auf Laufwerk begraben", "Sofort wiederherstellen"],
    actions: ["Versehentliches Löschen testen", "Sicher ins Grab verschieben", "Mit einem Klick retten"],
    replay: "Nochmal spielen",
    statusIdle: "Bereit: Simuliere eine riskante Löschaktion",
    statusGuarded: "Blockiert: Originaldatei unberührt, bereit für das Grab",
    statusBuried: "Im Grab (7 Tage rettbar): Klicken zum sofortigen Zurückholen",
    statusRestored: "Gerettet! Deine Datei liegt wieder am Ursprungsort",
  },
  radar: {
    title: "Nur-Lese Space Radar (Blasen anklicken)",
    subtitle: "Es wird nichts gelöscht — sieh zuerst, wo sich große temporäre Dateien verstecken.",
    readonlyNote: "Strikt nur lesend · Chat-Datenbanken & Systemordner fest ausgeschlossen",
    selectedSummary: (gb, files) => `Ausgewählt: ${gb.toFixed(1)} GB · ${files.toLocaleString()} Einträge`,
    apply7d: "7-Tage-Lebensdauer setzen",
    applied7d: (gb) => `7-Tage-Lebensdauer für ${gb.toFixed(1)} GB geplant (nach Ablauf im Grab, 7 Tage rettbar)`,
    reset: "Zurücksetzen",
    categories: {
      apps: { label: "Chat-Downloads", shortLabel: "Chat-Daten", hint: "Nur empfangene Dateien, Chat-DBs bleiben unberührt" },
      media: { label: "Aufnahmen & große Dateien", shortLabel: "Aufnahmen", hint: "Temporäre Videos & Images > 100 MB" },
      archives: { label: "Entpackte Archive", shortLabel: "Archive", hint: "Bereits entpackte .zip- / .7z-Dateien" },
      installers: { label: "Alte Installer", shortLabel: "Installer", hint: "Vergessene .exe- / .dmg- / .msi-Pakete" },
      temp: { label: "7 Tage alte Temp-Reste", shortLabel: "Temp", hint: "Optionale veraltete %TEMP%-Reste" },
    },
  },
  capsule: {
    title: "Quick-Drop · Mini-Kapsel in der Vorschau",
    subtitle: "Bleibt unauffällig in der Bildschirmecke. Klicke unten eine Beispieldatei an, um sie mit Ablaufdatum abzulegen.",
    ttlLabel: "Ablauf",
    ttls: ["1 Tag", "7 Tage", "30 Tage"],
    dropAction: "+ Ablegen",
    dropHint: "Links eine Datei anklicken, um sie abzulegen",
    droppedCount: (n) => `${n} Dateien in der Kapsel`,
    reset: "Kapsel leeren",
    samples: [
      { name: "installer_v2.4.exe", size: "68 MB", tag: "Downloads" },
      { name: "meeting_recording.mp4", size: "240 MB", tag: "Chat" },
      { name: "vertrag_entwurf_v2.docx", size: "4.2 MB", tag: "Desktop" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "KI-Artefakt" },
    ],
  },
  estimator: {
    title: "Speicherplatz-Rechner",
    subtitle: "Passe die Regler an deinen monatlichen Datenballast an und sieh, wie viel Platz pro Jahr automatisch frei wird.",
    yearlyLabel: "Geschätzter freier Speicher pro Jahr",
    monthlyLabel: (gb) => `ca. ${gb.toFixed(1)} GB / Monat (konservative Schätzung)`,
    sliders: {
      downloads: "Downloads & alte Installer",
      chat: "Dateien aus Chat-Apps",
      captures: "Screenshots & Bildschirmaufnahmen",
      dev: "KI-Arbeitsordner & Build-Caches",
    },
    unitPerMonth: "GB / Mon.",
    unitPerYear: "GB / Jahr",
  },
  cta: {
    ready: "Bereit für das 7-Tage-Sicherheitsnetz? Kostenlos & Open Source.",
    installLink: "CLI & alle Systeme",
    mirrorTag: "Mirror",
  },
};

const frLab: LabCopy = {
  badge: "Bac à sable 30 secondes",
  head: "Essayez FileTomb ici avant de l'installer",
  lead: "Testez en trois clics « Bloquer une suppression → Mettre au cimetière sur le même disque → Restaurer en un clic », puis explorez Space Radar, la mini-capsule et l'estimateur d'espace.",
  tabs: {
    challenge: "30s Protection & Retour",
    radar: "Space Radar",
    capsule: "Mini-capsule",
    estimator: "Estimateur d'espace",
  },
  challenge: {
    progress: (n) => `Progression ${n} / 3`,
    cleared: "Validé · Filet de 7 jours confirmé !",
    scenarioLabel: "Choisir un scénario",
    scenarios: {
      desktop: {
        label: "Maj+Suppr par erreur",
        triggerCmd: "Shift + Delete  Rapport_Annuel_Final.pptx",
        targetFile: "Bureau/Rapport_Annuel_Final.pptx",
        guardMsg: "FileTomb a intercepté la suppression définitive et l'a convertie en mise en cimetière restaurable sur le même disque.",
        graveMsg: "Déplacé sans copie dans la tombe #42 · conservé 7 jours · restaurable en un clic.",
        restoredMsg: "Restauré intact dans Bureau/Rapport_Annuel_Final.pptx sans jamais écraser un fichier plus récent.",
      },
      agent: {
        label: "L'IA lance rm -rf",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "Le garde-fou a bloqué rm -rf et proposé l'équivalent sûr obit rm -rf (rm n'a jamais tourné).",
        graveMsg: "Dossier déplacé instantanément dans la tombe #108 · restaurable sous 7 jours via obit resurrect 108.",
        restoredMsg: "Restauré à l'identique dans project/build/ avec sa structure et ses dates intactes.",
      },
    },
    steps: ["Bloquer la suppression", "Cimetière sur même disque", "Restauration en un clic"],
    actions: ["Simuler un oubli", "Déplacer au cimetière", "Restaurer en un clic"],
    replay: "Rejouer",
    statusIdle: "Prêt : déclenchez une suppression simulée",
    statusGuarded: "Bloqué : le fichier reste intact, prêt pour le cimetière",
    statusBuried: "Au cimetière (7 jours restants) : cliquez pour restaurer",
    statusRestored: "Restauré ! Votre fichier est revenu à sa place",
  },
  radar: {
    title: "Space Radar en lecture seule (cliquez sur les bulles)",
    subtitle: "Rien n'est supprimé : repérez d'abord où se cachent les gros fichiers temporaires.",
    readonlyNote: "Scan strictement lecture seule · bases de chat et dossiers système exclus",
    selectedSummary: (gb, files) => `Sélection : ${gb.toFixed(1)} Go · ${files.toLocaleString()} éléments`,
    apply7d: "Fixer une durée de 7 jours",
    applied7d: (gb) => `Durée de 7 jours planifiée pour ${gb.toFixed(1)} Go (cimetière à échéance, restaurable 7 jours)`,
    reset: "Réinitialiser",
    categories: {
      apps: { label: "Fichiers reçus par chat", shortLabel: "Chats", hint: "Fichiers reçus uniquement, bases intactes" },
      media: { label: "Captures et gros fichiers", shortLabel: "Captures", hint: "Vidéos et images temporaires > 100 Mo" },
      archives: { label: "Archives déjà extraites", shortLabel: "Archives", hint: ".zip / .7z déjà décompressés à côté" },
      installers: { label: "Anciens installeurs", shortLabel: "Installeurs", hint: "Paquets .exe / .dmg / .msi oubliés" },
      temp: { label: "Temporaires de 7 jours", shortLabel: "Temp", hint: "Anciens restes %TEMP% optionnels" },
    },
  },
  capsule: {
    title: "Aperçu de la mini-capsule de dépôt rapide",
    subtitle: "Discrète dans un coin de l'écran. Cliquez sur un fichier ci-dessous pour le déposer avec une date d'expiration.",
    ttlLabel: "Expiration",
    ttls: ["1 jour", "7 jours", "30 jours"],
    dropAction: "+ Déposer",
    dropHint: "Cliquez sur un fichier à gauche pour le déposer",
    droppedCount: (n) => `${n} éléments suivis dans la capsule`,
    reset: "Vider la capsule",
    samples: [
      { name: "installer_v2.4.exe", size: "68 Mo", tag: "Téléchargements" },
      { name: "capture_reunion.mp4", size: "240 Mo", tag: "Chat" },
      { name: "contrat_brouillon_v2.docx", size: "4,2 Mo", tag: "Bureau" },
      { name: "playwright-trace.zip", size: "31 Mo", tag: "Sortie IA" },
    ],
  },
  estimator: {
    title: "Estimateur d'espace disque libéré",
    subtitle: "Ajustez les curseurs selon vos fichiers temporaires mensuels pour estimer l'espace récupéré sur un an.",
    yearlyLabel: "Espace estimé libéré par an",
    monthlyLabel: (gb) => `~${gb.toFixed(1)} Go / mois (estimation prudente sur fichiers temporaires)`,
    sliders: {
      downloads: "Téléchargements et anciens installeurs",
      chat: "Fichiers reçus dans les messageries",
      captures: "Captures d'écran et enregistrements",
      dev: "Dossiers temporaires IA et caches de build",
    },
    unitPerMonth: "Go / mois",
    unitPerYear: "Go / an",
  },
  cta: {
    ready: "Prêt à garder votre disque propre avec 7 jours de filet de sécurité ?",
    installLink: "CLI et autres systèmes",
    mirrorTag: "Miroir",
  },
};

const esLab: LabCopy = {
  badge: "Prueba interactiva de 30 s",
  head: "Pruébalo aquí antes de instalar",
  lead: "Recorre tres pasos — frena un borrado accidental, guárdalo en el cementerio del mismo disco y recupéralo en un clic — y explora Space Radar, la cápsula rápida y el calculador de espacio.",
  tabs: {
    challenge: "30s Borrado y Rescate",
    radar: "Space Radar",
    capsule: "Cápsula rápida",
    estimator: "Calculadora de espacio",
  },
  challenge: {
    progress: (n) => `Progreso ${n} / 3`,
    cleared: "¡Completado · Red de 7 días verificada!",
    scenarioLabel: "Elegir escenario",
    scenarios: {
      desktop: {
        label: "Shift+Supr por accidente",
        triggerCmd: "Shift + Delete  Informe_Anual_Final.pptx",
        targetFile: "Escritorio/Informe_Anual_Final.pptx",
        guardMsg: "FileTomb interceptó el borrado permanente y lo envió al cementerio recuperable del mismo disco.",
        graveMsg: "Movido sin copiar a la tumba #42 · guardado 7 días · recuperación en un clic.",
        restoredMsg: "Restaurado intacto en Escritorio/Informe_Anual_Final.pptx sin sobrescribir archivos más nuevos.",
      },
      agent: {
        label: "La IA ejecuta rm -rf",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "El escudo bloqueó rm -rf y sugirió el equivalente seguro obit rm -rf (rm nunca se ejecutó).",
        graveMsg: "Carpeta movida al instante a la tumba #108 · recupérala durante 7 días con obit resurrect 108.",
        restoredMsg: "Restaurada íntegra en project/build/ conservando estructura y fechas.",
      },
    },
    steps: ["Interceptar borrado", "Cementerio en mismo disco", "Rescate en un clic"],
    actions: ["Simular borrado accidental", "Mover al cementerio", "Restaurar en un clic"],
    replay: "Repetir",
    statusIdle: "Listo: activa una simulación de borrado peligroso",
    statusGuarded: "Bloqueado: archivo original intacto, listo para resguardar",
    statusBuried: "En cementerio (7 días disponibles): pulsa para restaurar ya",
    statusRestored: "¡Restaurado! Tu archivo volvió exactamente a su lugar",
  },
  radar: {
    title: "Space Radar de solo lectura (haz clic en las burbujas)",
    subtitle: "No borra nada: primero te muestra dónde se esconden los archivos temporales grandes.",
    readonlyNote: "Escaneo estrictamente solo lectura · bases de chat y sistema excluidos",
    selectedSummary: (gb, files) => `Seleccionado: ${gb.toFixed(1)} GB · ${files.toLocaleString()} elementos`,
    apply7d: "Asignar 7 días de vida",
    applied7d: (gb) => `Vida de 7 días programada para ${gb.toFixed(1)} GB (pasa al cementerio al vencer, rescatable 7 días)`,
    reset: "Restablecer",
    categories: {
      apps: { label: "Archivos recibidos en chats", shortLabel: "Chats", hint: "Solo archivos recibidos; bases de chat intactas" },
      media: { label: "Grabaciones y archivos grandes", shortLabel: "Capturas", hint: "Videos e imágenes temporales > 100 MB" },
      archives: { label: "Comprimidos ya extraídos", shortLabel: "Archivos", hint: ".zip / .7z ya descomprimidos al lado" },
      installers: { label: "Instaladores antiguos", shortLabel: "Paquetes", hint: "Instaladores .exe / .dmg / .msi olvidados" },
      temp: { label: "Temporales de 7 días", shortLabel: "Temp", hint: "Restos opcionales antiguos en %TEMP%" },
    },
  },
  capsule: {
    title: "Vista previa de la cápsula rápida",
    subtitle: "Permanece discreta en una esquina. Haz clic en cualquier archivo de prueba para asignarle fecha de caducidad.",
    ttlLabel: "Caducidad",
    ttls: ["1 día", "7 días", "30 días"],
    dropAction: "+ Soltar",
    dropHint: "Haz clic en un archivo a la izquierda para soltarlo",
    droppedCount: (n) => `${n} elementos en la cápsula`,
    reset: "Vaciar cápsula",
    samples: [
      { name: "installer_v2.4.exe", size: "68 MB", tag: "Descargas" },
      { name: "grabacion_reunion.mp4", size: "240 MB", tag: "Chat" },
      { name: "contrato_borrador_v2.docx", size: "4,2 MB", tag: "Escritorio" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "Salida IA" },
    ],
  },
  estimator: {
    title: "Calculadora de ahorro de disco",
    subtitle: "Mueve los controles según tus archivos temporales mensuales para estimar cuánto espacio liberas al año.",
    yearlyLabel: "Espacio estimado liberado al año",
    monthlyLabel: (gb) => `~${gb.toFixed(1)} GB / mes (estimación conservadora)`,
    sliders: {
      downloads: "Descargas e instaladores antiguos",
      chat: "Archivos de apps de mensajería",
      captures: "Capturas y grabaciones de pantalla",
      dev: "Carpetas temporales de IA y cachés de build",
    },
    unitPerMonth: "GB / mes",
    unitPerYear: "GB / año",
  },
  cta: {
    ready: "¿Listo para instalarlo? Gratis, abierto y 100% local.",
    installLink: "CLI y todas las plataformas",
    mirrorTag: "Espejo",
  },
};

const ptBrLab: LabCopy = {
  badge: "Teste interativo de 30 s",
  head: "Experimente aqui antes de instalar",
  lead: "Siga três passos — bloqueie uma exclusão acidental, envie ao cemitério no mesmo disco e restaure em um clique — depois teste o Space Radar, a cápsula rápida e o estimador de espaço.",
  tabs: {
    challenge: "30s Proteção e Resgate",
    radar: "Space Radar",
    capsule: "Cápsula rápida",
    estimator: "Estimador de espaço",
  },
  challenge: {
    progress: (n) => `Progresso ${n} / 3`,
    cleared: "Concluído · Rede de 7 dias confirmada!",
    scenarioLabel: "Escolher cenário",
    scenarios: {
      desktop: {
        label: "Shift+Delete por engano",
        triggerCmd: "Shift + Delete  Relatorio_Anual_Final.pptx",
        targetFile: "Desktop/Relatorio_Anual_Final.pptx",
        guardMsg: "O FileTomb interceptou a exclusão permanente e redirecionou para um sepultamento restaurável no mesmo disco.",
        graveMsg: "Movido sem cópia para o túmulo #42 · mantido por 7 dias · restauração em um clique.",
        restoredMsg: "Restaurado intacto em Desktop/Relatorio_Anual_Final.pptx sem sobrescrever arquivos novos.",
      },
      agent: {
        label: "IA executa rm -rf",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "A proteção bloqueou rm -rf e indicou o equivalente seguro obit rm -rf (o rm original não rodou).",
        graveMsg: "Pasta movida na hora para o túmulo #108 · restaure em até 7 dias com obit resurrect 108.",
        restoredMsg: "Restaurada intacta em project/build/ com estrutura e datas preservadas.",
      },
    },
    steps: ["Interceptar exclusão", "Cemitério no mesmo disco", "Resgate em um clique"],
    actions: ["Simular exclusão acidental", "Mover para o cemitério", "Restaurar em um clique"],
    replay: "Jogar novamente",
    statusIdle: "Pronto: acione uma simulação de exclusão de risco",
    statusGuarded: "Bloqueado: arquivo original intacto, pronto para guardar",
    statusBuried: "No cemitério (7 dias disponíveis): clique para restaurar",
    statusRestored: "Restaurado! Seu arquivo voltou ao lugar original",
  },
  radar: {
    title: "Space Radar somente leitura (clique nas bolhas)",
    subtitle: "Nada é apagado — veja primeiro onde grandes arquivos temporários estão ocupando espaço.",
    readonlyNote: "Varredura somente leitura · bancos de chat e pastas do sistema excluídos",
    selectedSummary: (gb, files) => `Selecionado: ${gb.toFixed(1)} GB · ${files.toLocaleString()} itens`,
    apply7d: "Definir validade de 7 dias",
    applied7d: (gb) => `Validade de 7 dias definida para ${gb.toFixed(1)} GB (vai ao cemitério ao vencer, restaurável por 7 dias)`,
    reset: "Redefinir",
    categories: {
      apps: { label: "Arquivos recebidos em chats", shortLabel: "Chats", hint: "Apenas arquivos recebidos; bancos de chat intactos" },
      media: { label: "Gravações e arquivos grandes", shortLabel: "Capturas", hint: "Vídeos e imagens temporárias > 100 MB" },
      archives: { label: "Compactados já extraídos", shortLabel: "Arquivos", hint: ".zip / .7z já descompactados ao lado" },
      installers: { label: "Instaladores antigos", shortLabel: "Pacotes", hint: "Pacotes .exe / .dmg / .msi esquecidos" },
      temp: { label: "Temporários de 7 dias", shortLabel: "Temp", hint: "Restos antigos opcionais em %TEMP%" },
    },
  },
  capsule: {
    title: "Prévia da minicápsula de entrega rápida",
    subtitle: "Fica discreta no canto da tela. Clique em qualquer arquivo de exemplo para definir o prazo de validade.",
    ttlLabel: "Validade",
    ttls: ["1 dia", "7 dias", "30 dias"],
    dropAction: "+ Soltar",
    dropHint: "Clique em um arquivo à esquerda para soltar na cápsula",
    droppedCount: (n) => `${n} itens acompanhados na cápsula`,
    reset: "Limpar cápsula",
    samples: [
      { name: "installer_v2.4.exe", size: "68 MB", tag: "Downloads" },
      { name: "gravacao_reuniao.mp4", size: "240 MB", tag: "Chat" },
      { name: "contrato_rascunho_v2.docx", size: "4,2 MB", tag: "Desktop" },
      { name: "playwright-trace.zip", size: "31 MB", tag: "Saída de IA" },
    ],
  },
  estimator: {
    title: "Estimador de economia de disco",
    subtitle: "Ajuste os controles conforme seus temporários mensais para estimar quanto espaço é liberado por ano.",
    yearlyLabel: "Espaço estimado liberado por ano",
    monthlyLabel: (gb) => `~${gb.toFixed(1)} GB / mês (estimativa conservadora)`,
    sliders: {
      downloads: "Downloads e instaladores antigos",
      chat: "Arquivos recebidos em mensageiros",
      captures: "Capturas e gravações de tela",
      dev: "Pastas temporárias de IA e caches de build",
    },
    unitPerMonth: "GB / mês",
    unitPerYear: "GB / ano",
  },
  cta: {
    ready: "Pronto para instalar? Gratuito, código aberto e 100% local.",
    installLink: "CLI e todas as plataformas",
    mirrorTag: "Espelho",
  },
};

const ruLab: LabCopy = {
  badge: "Интерактивный тест за 30 сек",
  head: "Попробуйте FileTomb прямо здесь до установки",
  lead: "Пройдите три шага — перехват удаления, безопасный перенос на том же диске и возврат в один клик — затем изучите Space Radar, мини-капсулу и оценку экономии места.",
  tabs: {
    challenge: "30с Защита и возврат",
    radar: "Space Radar",
    capsule: "Мини-капсула",
    estimator: "Оценка экономии",
  },
  challenge: {
    progress: (n) => `Прогресс ${n} / 3`,
    cleared: "Пройдено · 7 дней на возврат работают!",
    scenarioLabel: "Выбрать сценарий",
    scenarios: {
      desktop: {
        label: "Случайный Shift+Delete",
        triggerCmd: "Shift + Delete  Годовой_отчет_финал.pptx",
        targetFile: "Desktop/Годовой_отчет_финал.pptx",
        guardMsg: "FileTomb перехватил безвозвратное удаление и перевёл файл в восстановимое хранилище на том же диске.",
        graveMsg: "Перенесён без копирования в архив #42 · хранится 7 дней · возврат в один клик.",
        restoredMsg: "Возвращён без потерь в Desktop/Годовой_отчет_финал.pptx — более новые файлы с тем же именем не затираются.",
      },
      agent: {
        label: "ИИ запускает rm -rf",
        triggerCmd: "rm -rf build/ dist/ .cache/",
        targetFile: "project/build/",
        guardMsg: "Защита заблокировала rm -rf и предложила безопасный аналог obit rm -rf (исходный rm не запускался).",
        graveMsg: "Папка мгновенно перенесена в архив #108 · за 7 дней её легко вернуть командой obit resurrect 108.",
        restoredMsg: "Восстановлена в project/build/ с исходной структурой и метками времени.",
      },
    },
    steps: ["Перехват удаления", "Перенос на том же диске", "Возврат в один клик"],
    actions: ["Симулировать удаление", "Безопасно перенести", "Вернуть в один клик"],
    replay: "Пройти ещё раз",
    statusIdle: "Готово: запустите симуляцию опасного удаления",
    statusGuarded: "Перехвачено: исходный файл цел и готов к безопасному переносу",
    statusBuried: "В хранилище (7 дней на возврат): нажмите для мгновенного восстановления",
    statusRestored: "Восстановлено! Файл снова на своём месте",
  },
  radar: {
    title: "Space Radar только для чтения (нажмите на пузыри)",
    subtitle: "Ничего не удаляется — сначала покажем, где скопились крупные временные файлы.",
    readonlyNote: "Строго чтение · базы чатов и системные папки жёстко исключены",
    selectedSummary: (gb, files) => `Выбрано ${gb.toFixed(1)} ГБ · ${files.toLocaleString()} объектов`,
    apply7d: "Задать срок жизни 7 дней",
    applied7d: (gb) => `Для ${gb.toFixed(1)} ГБ задан срок 7 дней (по истечении — в хранилище ещё на 7 дней)`,
    reset: "Сбросить",
    categories: {
      apps: { label: "Файлы из мессенджеров", shortLabel: "Чаты", hint: "Только полученные файлы, базы чатов не тронуты" },
      media: { label: "Записи экрана и крупные файлы", shortLabel: "Записи", hint: "Временные видео и образы > 100 МБ" },
      archives: { label: "Распакованные архивы", shortLabel: "Архивы", hint: ".zip / .7z, рядом с которыми уже есть папка" },
      installers: { label: "Старые установщики", shortLabel: "Пакеты", hint: "Забытые .exe / .dmg / .msi" },
      temp: { label: "Временные старше 7 дней", shortLabel: "Времен.", hint: "Опциональные старые остатки %TEMP%" },
    },
  },
  capsule: {
    title: "Предпросмотр мини-капсулы быстрого сброса",
    subtitle: "Тихо ждёт в углу экрана. Нажмите на любой тестовый файл, чтобы задать ему срок жизни.",
    ttlLabel: "Срок",
    ttls: ["1 день", "7 дней", "30 дней"],
    dropAction: "+ Бросить",
    dropHint: "Нажмите на файл слева, чтобы отправить в капсулу",
    droppedCount: (n) => `В капсуле отслеживается: ${n}`,
    reset: "Очистить капсулу",
    samples: [
      { name: "installer_v2.4.exe", size: "68 МБ", tag: "Загрузки" },
      { name: "meeting_recording.mp4", size: "240 МБ", tag: "Чат" },
      { name: "contract_draft_v2.docx", size: "4,2 МБ", tag: "Рабочий стол" },
      { name: "playwright-trace.zip", size: "31 МБ", tag: "Вывод ИИ" },
    ],
  },
  estimator: {
    title: "Оценка экономии места на диске",
    subtitle: "Настройте ползунки под ваш ежемесячный поток временных файлов, чтобы увидеть годовую экономию.",
    yearlyLabel: "Ожидаемая экономия за год",
    monthlyLabel: (gb) => `~${gb.toFixed(1)} ГБ / мес (осторожная оценка)`,
    sliders: {
      downloads: "Загрузки и старые установщики",
      chat: "Файлы из мессенджеров",
      captures: "Скриншоты и записи экрана",
      dev: "Временные папки ИИ и кэш сборок",
    },
    unitPerMonth: "ГБ / мес",
    unitPerYear: "ГБ / год",
  },
  cta: {
    ready: "Готовы установить? Бесплатно, открытый код, 100% локально.",
    installLink: "CLI и все платформы",
    mirrorTag: "Зеркало",
  },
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
