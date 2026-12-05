import { createContext, useContext } from "react";
import type { Api, OnboardingApi, SuggestedFolder } from "./types";
import { createMockApi } from "./mock";

export type { SuggestedFolder } from "./types";

export async function listSuggestedFolders(api: Api): Promise<SuggestedFolder[]> {
  if (!api.SuggestedFolders) return [];
  try {
    const res = await api.SuggestedFolders();
    return res.folders ?? [];
  } catch {
    return [];
  }
}

declare global {
  interface Window {
    go?: { gui?: { API?: Api }; main?: { Onboarding?: OnboardingApi } };
    runtime?: {
      ClipboardSetText?: (text: string) => Promise<boolean>;
      BrowserOpenURL?: (url: string) => void;
      Quit?: () => void;
      EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => () => void;
      EventsOff?: (eventName: string, ...additionalEventNames: string[]) => void;
      OnFileDrop?: (callback: (x: number, y: number, paths: string[]) => void, useDropTarget?: boolean) => void;
      OnFileDropOff?: () => void;
    };
  }
}

// Inside obit-gui the Wails binding exists; in `pnpm dev` and the playground
// the in-memory mock stands in for it.
export function defaultApi(): Api {
  return window.go?.gui?.API ?? createMockApi("normal");
}

// First-run onboarding only connects to the desktop Wails binding, so website
// demos and default mock previews are never interrupted. Pass ?onboarding=1 in
// dev preview to inspect the wizard without the desktop host.
export function onboardingApi(): OnboardingApi | null {
  if (typeof window === "undefined") return null;
  if (window.go?.main?.Onboarding) return window.go.main.Onboarding;
  if (typeof location !== "undefined" && new URLSearchParams(location.search).get("onboarding") === "1") {
    let done = false;
    return {
      async Status() {
        return {
          shouldShow: !done,
          forced: true,
          completed: done,
          downloadsPath: "C:\\Users\\me\\Downloads",
          desktopPath: "C:\\Users\\me\\Desktop",
          defaultAutostart: true,
          defaultContextMenu: true,
          defaultWatchDownloads: true,
          defaultWatchDesktop: false,
          autostartEnabled: false,
          downloadsWatchExists: false,
          desktopWatchExists: false,
          contextMenuSupported: true,
          contextMenuInstalled: false,
          contextMenuMode: "none",
          isWindows11: true,
          developerMode: false,
          shellExtPresent: true,
        };
      },
      async Complete(req) {
        done = true;
        return {
          completed: true,
          autostartApplied: req.enableAutostart,
          contextMenuApplied: req.enableContextMenu,
          downloadsWatchApplied: req.watchDownloads,
          downloadsNeedsApprove: false,
          desktopWatchApplied: req.watchDesktop,
          desktopNeedsApprove: false,
        };
      },
      async Skip() {
        done = true;
      },
      async Reset() {
        done = false;
      },
    };
  }
  return null;
}

export const ApiContext = createContext<Api>(createMockApi("normal"));
export const useApi = () => useContext(ApiContext);

export function errorText(error: unknown): string {
  if (typeof error === "string") return error;
  if (error instanceof Error) return error.message;
  return String(error);
}
