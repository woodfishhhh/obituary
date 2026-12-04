import { EyeOff, FilePlus2, Hourglass, RotateCcw, Search, TimerReset } from "lucide-react";
import { useState } from "react";
import { useApi } from "../api";
import { EmptyIngestActions, useIngest } from "../components/DropIngestModal";
import { when } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { t, useTrackingHint } from "../i18n";
import { Button, Empty, Head, LifeLine, NameCell, Seg, SelectionBar, Skeleton, useBatch, useConfirm } from "../ui";
import { extendList, extendSpans, sourceLabel, spanLabel, useUpcomingFilters } from "../variants/shared";

type Range = "" | "24h" | "7d";

export default function Upcoming({ embedded = false }: { embedded?: boolean }) {
  const emptyHint = useTrackingHint("up.quietAll");
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const report = useBatch();
  const ingest = useIngest();
  const [range, setRange] = useState<Range>(embedded ? "" : "24h");
  const [span, setSpan] = useState("1d");
  const [chosen, setChosen] = useState<Set<number>>(new Set());
  const { data, error, loading } = useLoad(() => api.Upcoming(range), [api, range, version]);
  const items = data?.items ?? [];
  const uf = useUpcomingFilters(items);
  const shown = uf.filtered;
  const allOn = shown.length > 0 && shown.every((it) => chosen.has(it.id));
  const toggle = (id: number) => setChosen((s) => { const n = new Set(s); n.has(id) ? n.delete(id) : n.add(id); return n; });

  async function act(extending: boolean) {
    const refs = [...chosen].map((id) => `#${id}`);
    const paths = items.filter((it) => chosen.has(it.id)).map((it) => it.path);
    const label = spanLabel(span);
    const ok = await confirm({
      title: extending ? t("ask.extend", refs.length, label) : t("ask.cancel", refs.length),
      body: <><p>{extending ? t("ask.extendBody") : t("ask.cancelBody")}</p>{extending ? extendList(items.filter((it) => chosen.has(it.id)), span) : <ul>{paths.map((p) => <li key={p}>{p}</li>)}</ul>}</>,
      ok: extending ? t("extend") : t("stopTracking"),
      danger: !extending,
    });
    if (!ok) return;
    report(extending ? await api.Extend(refs, span) : await api.Cancel(refs), extending ? t("extend") : t("stopTracking"));
    setChosen(new Set());
    bump();
  }

  // A burial that failed: try it again now, or stop tracking it.
  async function retry(id: number) {
    if (!api.Retry) return;
    report(await api.Retry([`#${id}`]), t("up.retry"));
    bump();
  }
  async function spare(id: number, path: string) {
    if (!await confirm({ title: t("ask.cancel", 1), body: <><p>{t("ask.cancelBody")}</p><ul><li>{path}</li></ul></>, ok: t("stopTracking"), danger: true })) return;
    report(await api.Cancel([`#${id}`]), t("stopTracking"));
    bump();
  }

  return (
    <>
      <Head
        title={embedded ? undefined : t("head.upcoming")}
        actions={ingest.canPickFiles ? <Button kind="primary" icon={FilePlus2} onClick={() => void ingest.pickFiles()}>{t("drop.addFiles")}</Button> : undefined}
      >
        {items.length ? t("up.deck", range, items.length) : t("up.deckEmpty", range)}
      </Head>
      <div className="toolbar">
        <Seg<Range> label={t("range.label")} value={range} onChange={(v) => { setRange(v); setChosen(new Set()); }} options={[["24h", t("range.24h")], ["7d", t("range.7d")], ["", t("range.all")]]} />
        <label className="search">
          <Search aria-hidden />
          <input className="input" type="search" placeholder={t("up.searchPlaceholder")} aria-label={t("up.searchPlaceholder")} value={uf.query} onChange={(e) => uf.setQuery(e.target.value)} />
        </label>
        <select className="select" aria-label={t("up.filterSource")} value={uf.source} onChange={(e) => { uf.setSource(e.target.value); setChosen(new Set()); }}>
          {uf.options.map((o) => <option key={o.value} value={o.value} title={o.title}>{o.label}</option>)}
        </select>
        <span className="grow" />
        <select className="select" aria-label={t("howLong")} value={span} onChange={(e) => setSpan(e.target.value)} disabled={!chosen.size}>
          {extendSpans().map(([v, label]) => <option key={v} value={v}>{t("extendBy", label)}</option>)}
        </select>
        <Button kind="primary" icon={TimerReset} disabled={!chosen.size} onClick={() => act(true)}>{t("extend")}</Button>
        <Button kind="danger" icon={EyeOff} disabled={!chosen.size} onClick={() => act(false)}>{t("stopTracking")}</Button>
      </div>
      {error ? <div className="notice error">{t("up.readError", error)}</div> : null}
      <div className="card list">
        {loading && !data ? <Skeleton /> : shown.length === 0 ? (
          uf.hasActiveFilters ? (
            <Empty icon={Search} title={t("up.noMatch")} text={t("up.noMatchText")}>
              <Button onClick={uf.clearFilters}>{t("up.clearFilters")}</Button>
            </Empty>
          ) : (
            <Empty icon={Hourglass} title={t("up.quiet")} text={range ? t("up.quietRange") : emptyHint}>
              <EmptyIngestActions />
            </Empty>
          )
        ) : (
          <>
            <div className="row head-row cols-item">
              <input type="checkbox" aria-label={t("selectAll")} checked={allOn} onChange={() => setChosen(allOn ? new Set() : new Set(shown.map((it) => it.id)))} />
              <span>{t("col.path")}</span><span>{t("col.lifespan")}</span><span>{t("col.expires")}</span><span>{t("col.source")}</span>
            </div>
            {shown.map((it) => (
              <div key={it.id} className={`row cols-item${chosen.has(it.id) ? " chosen" : ""}`}>
                <input type="checkbox" aria-label={t("select", `#${it.id}`)} checked={chosen.has(it.id)} onChange={() => toggle(it.id)} />
                <div>
                  <NameCell path={it.path} isDir={it.isDir} note={it.note} kind={it.kind} />
                  {it.lastError ? (
                    <span className="toolbar" style={{ margin: 0 }}>
                      <span className="tag danger">{it.nextAttempt?.startsWith("9999") ? t("up.stuck", it.lastError) : it.lastError}</span>
                      {api.Retry ? <Button icon={RotateCcw} onClick={() => retry(it.id)}>{t("up.retry")}</Button> : null}
                      <Button icon={EyeOff} onClick={() => spare(it.id, it.path)}>{t("stopTracking")}</Button>
                    </span>
                  ) : null}
                </div>
                <LifeLine start={it.createdAt} end={it.expiresAt} left={(s) => t("life.left", s)} over={t("life.expired")} soonMs={3600e3} />
                <span className="when">{when(it.expiresAt)}</span>
                <span><span className="tag">{sourceLabel(it.source)}</span></span>
              </div>
            ))}
          </>
        )}
      </div>
      <SelectionBar count={chosen.size} onClear={() => setChosen(new Set())}>
        <select className="select" aria-label={t("howLong")} value={span} onChange={(e) => setSpan(e.target.value)}>
          {extendSpans().map(([v, label]) => <option key={v} value={v}>{t("extendBy", label)}</option>)}
        </select>
        <Button kind="primary" icon={TimerReset} onClick={() => act(true)}>{t("extend")}</Button>
        <Button kind="danger" icon={EyeOff} onClick={() => act(false)}>{t("stopTracking")}</Button>
      </SelectionBar>
    </>
  );
}
