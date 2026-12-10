import { type Variant, brand, din, mono } from "../../theme";
import Shell from "./index";

const variant: Variant = {
  id: "calendar",
  name: "I 日历",
  note: "命运日历：每一列是一天，文件排在它入土或火化的那一天；日期下面那条从钴蓝到金色的带子就是时间；把文件拖到后面的某一天就延长到那天",
  nav: "custom",
  home: "list",
  dark: false,
  Shell,
  tokens: {
    ...brand,
    "--bg": "#FFFFFF", "--panel": "#FFFFFF", "--panel-2": "#F3F5FA", "--hover": "#F2F4F9",
    "--line": "#E6E9F0", "--line-2": "#D0D6E2",
    "--text": "#111522", "--text-2": "#3A4256", "--muted": "#6E768A",
    "--accent": "#0048E8", "--on-accent": "#FFFFFF", "--on-accent-2": "#C9D8FF", "--accent-soft": "#EAF0FF",
    "--danger": "#111522", "--danger-soft": "#ECEEF3", "--warn": "#5C5000", "--warn-soft": "#FFF8C4", "--ok": "#0048E8",
    "--cal-danger": "#D92D20", "--cal-danger-hover": "#B42318", "--cal-danger-soft": "#FEF3F2",
    "--glint": "#B9D9FF", "--cream": "#FCEF8A",
    "--today": "#F6F9FF", "--weekend": "#FAFBFC", "--target": "#F9FBFF",
    "--chip-shadow": "rgba(17, 21, 34, 0.05)", "--chip-on-shadow": "rgba(0, 72, 232, 0.28)",
    "--scrim": "rgba(17, 21, 34, 0.32)",
    "--radius": "12px", "--radius-sm": "8px",
    "--shadow": "0 1px 2px rgba(17, 21, 34, 0.08), 0 0 0 1px rgba(17, 21, 34, 0.04)", "--shadow-pop": "0 16px 44px rgba(17, 21, 34, 0.18), 0 0 0 1px rgba(17, 21, 34, 0.05)",
    "--font": din, "--mono": mono, "--fs": "14px", "--row": "10px",
  },
  darkTokens: {
    "--cobalt": "#60A5FA", "--sky": "#38BDF8", "--gold": "#F5C451", "--on-gold": "#1A1404",
    "--life-a": "#60A5FA", "--life-b": "#F5C451",
    "--bg": "#0B0E14", "--panel": "#161C28", "--panel-2": "#111620", "--hover": "#1C2434",
    "--line": "rgba(255, 255, 255, 0.065)", "--line-2": "rgba(255, 255, 255, 0.12)",
    "--text": "#F1F5F9", "--text-2": "#9FB0C7", "--muted": "#78879E",
    "--accent": "#60A5FA", "--on-accent": "#F8FAFC", "--on-accent-2": "#DBEAFE", "--accent-soft": "rgba(96, 165, 250, 0.13)",
    "--danger": "#FCA5A5", "--danger-soft": "rgba(248, 113, 113, 0.13)", "--warn": "#FCD34D", "--warn-soft": "rgba(251, 191, 36, 0.12)", "--ok": "#34D399",
    "--cal-danger": "#F87171", "--cal-danger-hover": "#EF4444", "--cal-danger-soft": "rgba(248, 113, 113, 0.13)",
    "--glint": "#7DD3FC", "--cream": "#FDE68A",
    "--today": "rgba(96, 165, 250, 0.055)", "--weekend": "rgba(255, 255, 255, 0.014)", "--target": "rgba(96, 165, 250, 0.085)",
    "--chip-shadow": "rgba(0, 0, 0, 0.36)", "--chip-on-shadow": "rgba(37, 99, 235, 0.36)",
    "--scrim": "rgba(3, 6, 14, 0.7)",
    "--shadow": "0 1px 3px rgba(0, 0, 0, 0.36), inset 0 1px 0 rgba(255, 255, 255, 0.06)",
    "--shadow-pop": "0 20px 54px rgba(0, 0, 0, 0.62), 0 0 0 1px rgba(255, 255, 255, 0.09)",
  },
};

export default variant;
