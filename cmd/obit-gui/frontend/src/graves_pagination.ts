import type { GraveSort } from "./daily_ux";
import type { GraveRow, GraveyardPage } from "./types";

export interface GravesQuery {
  filter: string;
  sort: GraveSort;
  limit?: number;
}

export interface GravesFetchRequest {
  filter: string;
  limit: number;
  after: string;
  sort: GraveSort;
}

export interface GravesPaginationState {
  data?: GraveyardPage;
  error?: string;
  loading: boolean;
  loadingMore: boolean;
}

export interface GravesPaginationOptions {
  fetchPage: (req: GravesFetchRequest) => Promise<GraveyardPage>;
  formatError: (error: unknown) => string;
  onChange?: (state: GravesPaginationState) => void;
  defaultLimit?: number;
}

export interface GravesPaginationController {
  getState(): GravesPaginationState;
  reset(query: GravesQuery): Promise<void>;
  loadMore(): Promise<void>;
  cancel(): void;
}

export const INITIAL_GRAVES_STATE: GravesPaginationState = {
  loading: true,
  loadingMore: false,
};

export function graveRowKey(r: GraveRow): string {
  return `${r.status}:${r.id}:${r.pending?.manifest ?? ""}`;
}

export function mergeGravePages(current: GraveyardPage, next: GraveyardPage): GraveyardPage {
  const seen = new Set(current.rows.map(graveRowKey));
  const rows = [...current.rows];
  for (const r of next.rows) {
    const key = graveRowKey(r);
    if (!seen.has(key)) {
      seen.add(key);
      rows.push(r);
    }
  }
  return { ...next, rows };
}

export function createGravesPaginationController(options: GravesPaginationOptions): GravesPaginationController {
  const defaultLimit = options.defaultLimit ?? 200;
  let state: GravesPaginationState = { ...INITIAL_GRAVES_STATE };
  let queryGen = 0;
  let activeQuery = { filter: "", sort: "recent" as GraveSort, limit: defaultLimit };

  function setState(next: GravesPaginationState) {
    state = next;
    options.onChange?.(next);
  }

  return {
    getState: () => state,

    cancel() {
      queryGen++;
    },

    async reset(query: GravesQuery) {
      const gen = ++queryGen;
      activeQuery = { filter: query.filter, sort: query.sort, limit: query.limit ?? defaultLimit };
      setState({ ...state, loading: true, loadingMore: false });
      try {
        const data = await options.fetchPage({
          filter: activeQuery.filter,
          limit: activeQuery.limit,
          after: "",
          sort: activeQuery.sort,
        });
        if (gen !== queryGen) return;
        setState({ data, error: undefined, loading: false, loadingMore: false });
      } catch (error) {
        if (gen !== queryGen) return;
        setState({ data: undefined, error: options.formatError(error), loading: false, loadingMore: false });
      }
    },

    async loadMore() {
      if (state.loading || state.loadingMore || !state.data?.hasMore || !state.data.nextAfter) return;
      const gen = queryGen;
      const after = state.data.nextAfter;
      const { filter, sort, limit } = activeQuery;
      setState({ ...state, loadingMore: true });
      try {
        const next = await options.fetchPage({ filter, limit, after, sort });
        if (gen !== queryGen) return;
        const current = state.data;
        if (!current) return;
        setState({ data: mergeGravePages(current, next), error: undefined, loading: false, loadingMore: false });
      } catch (error) {
        if (gen !== queryGen) return;
        setState({ ...state, error: options.formatError(error), loadingMore: false });
      }
    },
  };
}
