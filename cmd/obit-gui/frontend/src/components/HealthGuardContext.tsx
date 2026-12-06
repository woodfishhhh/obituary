import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { errorText, useApi } from "../api";
import { useRefresh } from "../hooks";
import { t } from "../i18n";
import { useToast } from "../ui";
import HealthGuardModal from "./HealthGuardModal";
import {
  beginHealthFetch,
  beginHealthRepair,
  finishHealthFetch,
  finishHealthFetchError,
  finishHealthRepairError,
  finishHealthRepairResult,
  initialHealthGuardState,
  type HealthGuardState,
} from "./health_guard_state";
import "./HealthGuard.css";

export interface HealthGuardContextValue {
  state: HealthGuardState;
  detailsOpen: boolean;
  openDetails: () => void;
  closeDetails: () => void;
  recheck: () => Promise<void>;
  repair: (actionId: string) => Promise<void>;
}

const HealthGuardContext = createContext<HealthGuardContextValue>({
  state: initialHealthGuardState(),
  detailsOpen: false,
  openDetails: () => {},
  closeDetails: () => {},
  recheck: async () => {},
  repair: async () => {},
});

export function useHealthGuard() {
  return useContext(HealthGuardContext);
}

export function HealthGuardProvider({
  detailsOpen,
  onDetailsOpenChange,
  onOpenRadar,
  children,
}: {
  detailsOpen: boolean;
  onDetailsOpenChange: (open: boolean) => void;
  onOpenRadar?: () => void;
  children: ReactNode;
}) {
  const api = useApi();
  const toast = useToast();
  const { version, bump } = useRefresh();
  const [state, setState] = useState<HealthGuardState>(initialHealthGuardState);
  const seqRef = useRef(0);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const recheck = useCallback(async () => {
    if (!api.HealthSummary) return;
    let seq = 0;
    setState((prev) => {
      const started = beginHealthFetch(prev);
      seq = started.seq;
      seqRef.current = seq;
      return started.state;
    });
    try {
      const summary = await api.HealthSummary();
      if (!mountedRef.current || seq !== seqRef.current) return;
      setState((prev) => finishHealthFetch(prev, seq, summary));
    } catch {
      if (!mountedRef.current || seq !== seqRef.current) return;
      setState((prev) => finishHealthFetchError(prev, seq));
    }
  }, [api]);

  useEffect(() => {
    void recheck();
  }, [recheck, version]);

  const repair = useCallback(async (actionId: string) => {
    if (!api.RepairHealthAction) return;
    setState((prev) => {
      const next = beginHealthRepair(prev, actionId);
      seqRef.current = next.fetchSeq;
      return next;
    });
    try {
      const result = await api.RepairHealthAction(actionId);
      if (!mountedRef.current) return;
      setState((prev) => finishHealthRepairResult(prev, result, t("health.repairFailed")));
      if (result.error || !result.repaired) {
        toast(result.error || t("health.repairFailed"), "error");
      } else if (actionId === "open_vault_dir") {
        toast(t("health.toast.openedVault"));
      } else if (result.health.healthy) {
        toast(t("health.toast.allHealthy"));
      } else {
        toast(t("health.toast.repaired"));
      }
      if (result.changed) {
        bump();
      }
    } catch (err) {
      if (!mountedRef.current) return;
      const msg = errorText(err) || t("health.repairFailed");
      setState((prev) => finishHealthRepairError(prev, msg));
      toast(msg, "error");
      void recheck();
    }
  }, [api, bump, recheck, toast]);

  const openDetails = useCallback(() => {
    onDetailsOpenChange(true);
  }, [onDetailsOpenChange]);

  const closeDetails = useCallback(() => {
    onDetailsOpenChange(false);
  }, [onDetailsOpenChange]);

  const value = useMemo<HealthGuardContextValue>(
    () => ({
      state,
      detailsOpen,
      openDetails,
      closeDetails,
      recheck,
      repair,
    }),
    [state, detailsOpen, openDetails, closeDetails, recheck, repair],
  );

  return (
    <HealthGuardContext.Provider value={value}>
      {children}
      <HealthGuardModal
        open={detailsOpen}
        onOpenChange={onDetailsOpenChange}
        onOpenRadar={onOpenRadar}
      />
    </HealthGuardContext.Provider>
  );
}
