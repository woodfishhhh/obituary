// Sun/moon morph toggle powered by @theme-toggles/react (MIT), paired with
// circular View Transitions API switching from the pointer/button origin.
import { Around } from "@theme-toggles/react";
import "@theme-toggles/react/styles/Around.css";
import type { MouseEvent } from "react";
import { useColorMode } from "../color_mode";
import { t } from "../i18n";

export default function ColorModeToggle({ className = "cal-icon color-mode-toggle" }: { className?: string }) {
  const colorMode = useColorMode();
  if (!colorMode) return null;

  const isDark = colorMode.resolved === "dark";
  const label = colorMode.mode === "system"
    ? (isDark ? t("colorMode.toggleSystemDark") : t("colorMode.toggleSystemLight"))
    : (isDark ? t("colorMode.toggleToLight") : t("colorMode.toggleToDark"));

  const handleClick = (e: MouseEvent<HTMLButtonElement>) => {
    const keyboard = e.clientX === 0 && e.clientY === 0;
    colorMode.toggle(keyboard ? e.currentTarget : { x: e.clientX, y: e.clientY });
  };

  return (
    <Around
      duration={460}
      toggled={isDark}
      className={className}
      title={label}
      aria-label={label}
      onClick={handleClick}
    />
  );
}
