import { Archive, Flame, Search, Sparkles } from "lucide-react";
import { Fragment, useMemo, useState } from "react";
import { useApi } from "../api";
import { EmptyIngestActions } from "../components/DropIngestModal";
import RecoveryDiagnosticsCard from "../components/RecoveryDiagnosticsCard";
import SpaceAchievementBar from "../components/SpaceAchievementBar";
import { bytes, when } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { t } from "../i18n";
import { Button, Empty, GraveQuotaBar, Head, LifeLine, NameCell, Seg, SelectionBar, Skeleton, isContainer, useBatch, useConfirm, useResurrectReport } from "../ui";
import { compareFiniteTimes, isRecentBurial, useSelection, type GraveSort } from "../variants/shared";

const pendingTone: Record<string, string> = { pending: "warn", interrupted: "warn", purging: "warn", empty: "warn", unverifiable: "danger" };
const pendingText = (status: string): [string, string] | undefined =>
  pendingTone[status] ? [t(`grave.status.${status as "pending" | "interrupted" | "purging" | "empty" | "unverifiable"}`), pendingTone[status]] : undefined;

export default function Graveyard({ embedded = false }: { embedded?: boolean }) {
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const report = useBatch();
  const resurrected = useResurrectReport();
  const [filter, setFilter] = useState("");
  const [sort, setSort] = useState<GraveSort>("recent");
  const { data, error, loading } = useLoad(() => api.Graveyard({ filter, limit: 200, after: "" }), [api, filter, version]);

  const rawRows = data?.rows ?? [];
  const rows = useMemo(() => {
    const copy = [...rawRows];
    copy.sort((a, b) => {
      const ba = a.burial;
      const bb = b.burial;
      if (!ba && !bb) return b.id - a.id;
      if (!ba) return 1;
      if (!bb) return -1;
      const cmp = sort === "recent"
        ? compareFiniteTimes(ba.buriedAt, bb.buriedAt, true)
        : compareFiniteTimes(ba.purgeAt, bb.purgeAt, false);
      if (cmp !== 0) return cmp;
      return sort === "recent" ? b.id - a.id : a.id - b.id;
    });
    return copy;
  }, [rawRows, sort]);

  const buried = useMemo(() => rows.filter((r) => r.status === "buried"), [rows]);
  const sel = useSelection(useMemo(() => buried.map((r) => r.id), [buried]));
  const recentCount = useMemo(() => buried.filter((r) => r.burial && isRecentBurial(r.burial.buriedAt)).length, [buried]);
  const size = rows.reduce((n, r) => n + (r.burial?.size ?? 0), 0);

  async function act(method: "Resurrect" | "Purge") {
    const ids = sel.chosen;
    if (!ids.length) return;
    const refs = ids.map((id) => `#${id}`);
    const paths = buried.filter((r) => sel.has(r.id)).map((r) => r.burial?.path ?? `#${r.id}`);
    const purging = method === "Purge";
    const ok = await confirm({
      title: purging ? t("ask.purge", refs.length) : t("ask.resurrect", refs.length),
      body: <><p>{purging ? t("ask.purgeBody") : t("ask.resurrectBody")}</p><ul>{paths.map((p) => <li key={p}>{p}</li>)}</ul></>,
      ok: purging ? t("purge") : t("resurrect"),
      danger: purging,
    });
    if (!ok) return;
    const reply = await api[method](refs);
    if (purging) report(reply, t("purge"));
    else resurrected(reply);
    sel.clear();
    bump();
  }

  let shownGroup: "" | "recent" | "earlier" = "";

  return (
    <>
      <Head
        title={embedded ? undefined : t("head.graveyard")}
        actions={
          <div className="toolbar" style={{ margin: 0 }}>
            <Seg<GraveSort> label={t("grave.sortLabel")} value={sort} onChange={setSort} options={[["recent", t("grave.sortRecent")], ["purge", t("grave.sortPurge")]]} />
            <label className="search"><Search aria-hidden /><input className="input" type="search" placeholder={t("filterByPath")} aria-label={t("filterByPath")} value={filter} onChange={(e) => setFilter(e.target.value)} /></label>
            <Button kind="gold" icon={Sparkles} disabled={!sel.chosen.length} onClick={() => act("Resurrect")}>{t("resurrect")}</Button>
            <Button kind="danger" icon={Flame} disabled={!sel.chosen.length} onClick={() => act("Purge")}>{t("purge")}</Button>
          </div>
        }
      >
        {data?.total
          ? (sort === "recent" ? t("grave.recentDeck", data.total, recentCount, bytes(size)) : t("grave.deck", data.total, bytes(size)))
          : t("grave.deckEmpty")}
      </Head>
      <div className="grave-head-bars">
        <SpaceAchievementBar graveBytes={data?.graveBytes ?? size} />
        <GraveQuotaBar used={data?.graveBytes ?? size} max={data?.graveMaxBytes} />
      </div>
      {error ? <div className="notice error">{t("grave.readError", error)}</div> : null}
      {data?.pendingCount ? <RecoveryDiagnosticsCard scope="graves" /> : null}
      {data?.pendingCount && !api.RecoveryDiagnostics ? <div className="notice warn">{t("grave.pending", data.pendingCount)}</div> : null}
      <div className="card list">
        {loading && !data ? <Skeleton /> : rows.length === 0 ? (
          <Empty icon={Archive} title={filter ? t("grave.noMatch") : t("grave.empty")} text={filter ? t("notInPath", filter) : t("grave.emptyText")}>
            {!filter ? <EmptyIngestActions /> : null}
          </Empty>
        ) : (
          <>
            <div className="row head-row cols-grave">
              <input type="checkbox" aria-label={t("selectAll")} checked={sel.all} disabled={!buried.length} onChange={sel.toggleAll} />
              <span>{t("col.original")}</span><span>{t("col.untilPurge")}</span><span className="num">{t("col.size")}</span><span>{t("col.buried")}</span>
            </div>
            {rows.map((r) => {
              const b = r.burial;
              const tag = pendingText(r.status);
              const recent = Boolean(b && isRecentBurial(b.buriedAt));
              let groupHeader: string | null = null;
              if (sort === "recent" && recentCount > 0) {
                const nextGroup = recent ? "recent" : "earlier";
                if (nextGroup !== shownGroup) {
                  shownGroup = nextGroup;
                  groupHeader = nextGroup === "recent" ? t("grave.recent24h") : t("grave.earlierGroup");
                }
              }
              return (
                <Fragment key={r.id}>
                  {groupHeader ? (
                    <div className={`row group-row${shownGroup === "recent" ? " recent" : ""}`}>
                      <span>{groupHeader}</span>
                    </div>
                  ) : null}
                  <div className={`row cols-grave${sel.has(r.id) ? " chosen" : ""}${sort === "recent" && recent ? " recent-row" : ""}`}>
                    {r.status === "buried" ? <input type="checkbox" aria-label={t("select", `#${r.id}`)} checked={sel.has(r.id)} onChange={() => sel.toggle(r.id)} /> : <span />}
                    <div>
                      <NameCell path={b?.path ?? r.pending?.path ?? r.pending?.manifest ?? ""} isDir={b?.isDir} note={b?.note} kind={b?.kind} />
                      <div className="row-tags">
                        {sort === "recent" && recent ? <span className="tag ok">{t("grave.recent24hBadge")}</span> : null}
                        {tag ? <span className={`tag ${tag[1]}`}>{tag[0]}</span> : null}
                      </div>
                    </div>
                    {b ? <LifeLine start={b.buriedAt} end={b.purgeAt} left={(s) => t("life.canResurrect", s)} over={t("life.awaitPurge")} /> : <span />}
                    <span className="num">{b ? (isContainer(b.kind) ? t("container.size") : bytes(b.size)) : ""}</span>
                    <span className="when">{when(b?.buriedAt)}</span>
                  </div>
                </Fragment>
              );
            })}
          </>
        )}
      </div>
      <SelectionBar count={sel.chosen.length} onClear={sel.clear}>
        <Button kind="gold" icon={Sparkles} onClick={() => act("Resurrect")}>{t("resurrect")}</Button>
        <Button kind="danger" icon={Flame} onClick={() => act("Purge")}>{t("purge")}</Button>
      </SelectionBar>
    </>
  );
}
