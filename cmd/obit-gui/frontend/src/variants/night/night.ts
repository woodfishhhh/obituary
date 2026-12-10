import { type Variant, brand, manrope, mono } from "../../theme";
import Shell from "../../shells/Classic";

const variant: Variant = {
  id: "night",
  name: "B 夜航",
  note: "深色、安静、精密，像 Raycast 和 Linear 的暗色：近黑底、细线、蓝色信号、金色只给复活",
  nav: "topbar",
  home: "list",
  dark: true,
  Shell,
  tokens: {
    ...brand,
    "--bg": "#0B0D11", "--panel": "#13161C", "--panel-2": "#191D26", "--hover": "rgba(255, 255, 255, 0.045)",
    "--line": "rgba(255, 255, 255, 0.075)", "--line-2": "rgba(255, 255, 255, 0.13)",
    "--text": "#F1F3F7", "--text-2": "#B8C0CE", "--muted": "#7A8396",
    "--accent": "#60A5FA", "--on-accent": "#07111F", "--accent-soft": "rgba(96, 165, 250, 0.12)",
    "--gold": "#F5C451", "--on-gold": "#1A1404",
    "--danger": "#F87171", "--danger-soft": "rgba(248, 113, 113, 0.12)", "--warn": "#FBBF24", "--warn-soft": "rgba(251, 191, 36, 0.12)", "--ok": "#34D399",
    "--nav-bg": "#0D1016", "--nav-text": "#F1F3F7", "--nav-muted": "#858E9F", "--nav-active": "rgba(255, 255, 255, 0.075)", "--nav-active-text": "#F8FAFC", "--nav-line": "rgba(255, 255, 255, 0.075)",
    "--radius": "12px", "--radius-sm": "8px",
    "--shadow": "0 1px 3px rgba(0, 0, 0, 0.36), inset 0 1px 0 rgba(255, 255, 255, 0.04)", "--shadow-pop": "0 20px 52px rgba(0, 0, 0, 0.62), 0 0 0 1px rgba(255, 255, 255, 0.09)",
    "--font": manrope, "--mono": mono, "--fs": "14px", "--row": "11px",
    "--life-a": "#60A5FA", "--life-b": "#F5C451",
  },
};

export default variant;
