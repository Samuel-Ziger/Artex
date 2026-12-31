"use client";

import * as React from "react";

import type { Graph as G6Graph } from "@antv/g6";
import { Loader2Icon, RefreshCwIcon } from "lucide-react";

import { HttpCodeBlock } from "@/components/http-code-block";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Spinner } from "@/components/ui/spinner";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import type { SourceMapData, SourceMapNode, TrafficDetail } from "@/lib/types";

// The G6 canvas uses fixed hex (it does not read CSS variables), matching the
// asset coverage graph; the React chrome around it uses the design tokens.
const KIND_COLOR: Record<string, string> = {
  host: "#6366f1",
  page: "#2563eb",
  api: "#d97706",
  asset: "#64748b",
  doc: "#0891b2",
};
const KIND_SIZE: Record<string, number> = { host: 42, page: 30, api: 26, asset: 16, doc: 22 };
const REL_COLOR: Record<string, string> = { host: "#e2e8f0", nav: "#2563eb", redirect: "#d97706", link: "#cbd5e1" };

const KIND_LEGEND = [
  { kind: "host", label: "Host" },
  { kind: "page", label: "Page" },
  { kind: "api", label: "API" },
  { kind: "asset", label: "Asset" },
  { kind: "doc", label: "Document" },
];
const REL_LEGEND = [
  { rel: "nav", label: "Referer" },
  { rel: "redirect", label: "Redirect" },
  { rel: "link", label: "Link" },
];

// G6 v5 reads custom fields off the top level of each datum (the official
// force-layout convention); callbacks take `unknown` and cast back with nd/ed.
type SmNodeDatum = { id: string; kind: string; size: number; color: string; lbl: string };
type SmEdgeDatum = { id: string; source: string; target: string; rel: string };
const nd = (d: unknown) => d as SmNodeDatum;
const ed = (d: unknown) => d as SmEdgeDatum;

function kindColor(kind: string): string {
  return KIND_COLOR[kind] ?? "#64748b";
}
function kindSize(kind: string): number {
  return KIND_SIZE[kind] ?? 22;
}
function trunc(s: string, n = 28): string {
  return s.length > n ? `${s.slice(0, n - 1)}…` : s;
}

export function SourceMapGraph({ taskId }: { taskId: string }) {
  const containerRef = React.useRef<HTMLDivElement>(null);
  const graphRef = React.useRef<G6Graph | null>(null);
  const nodeMapRef = React.useRef<Map<string, SourceMapNode>>(new Map());

  const [data, setData] = React.useState<SourceMapData | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [selected, setSelected] = React.useState<SourceMapNode | null>(null);
  const [detail, setDetail] = React.useState<TrafficDetail | null>(null);
  const [detailLoading, setDetailLoading] = React.useState(false);

  // A monotonic request id: only the latest in-flight reload may commit state,
  // so a fast tab switch, unmount, or re-click cannot write a stale result. One
  // cancellation path covers both the mount effect and the Refresh button.
  const reqRef = React.useRef(0);
  const reload = React.useCallback(() => {
    reqRef.current += 1;
    const seq = reqRef.current;
    setLoading(true);
    setError(null);
    api
      .trafficSourceMap(taskId)
      .then((d) => {
        if (reqRef.current === seq) setData(d);
      })
      .catch((e: unknown) => {
        if (reqRef.current === seq) setError(e instanceof Error ? e.message : String(e));
      })
      .finally(() => {
        if (reqRef.current === seq) setLoading(false);
      });
  }, [taskId]);

  React.useEffect(() => {
    reload();
    return () => {
      reqRef.current += 1;
    };
  }, [reload]);

  // Build the graph whenever the data changes. Dynamic import avoids the window
  // dependency during SSR / Next static export.
  React.useEffect(() => {
    if (!data || error) return;
    const nodeMap = new Map<string, SourceMapNode>();
    for (const n of data.nodes) nodeMap.set(n.id, n);
    nodeMapRef.current = nodeMap;

    const gData = {
      nodes: data.nodes.map(
        (n): SmNodeDatum => ({
          id: n.id,
          kind: n.kind,
          size: kindSize(n.kind),
          color: kindColor(n.kind),
          lbl: trunc(n.label),
        }),
      ),
      // A deterministic unique id: the backend can emit parallel edges between
      // the same pair (e.g. a Referer "nav" and an HTML "link" src->dst), and G6
      // would otherwise collide their auto-generated ids and drop one or throw.
      edges: data.edges.map(
        (e): SmEdgeDatum => ({
          id: `${e.src}\u0000${e.dst}\u0000${e.rel}`,
          source: e.src,
          target: e.dst,
          rel: e.rel,
        }),
      ),
    };

    let destroyed = false;
    let graph: G6Graph | null = null;
    void (async () => {
      const { Graph } = await import("@antv/g6");
      if (destroyed || !containerRef.current) return;
      graph = new Graph({
        container: containerRef.current,
        autoResize: true,
        autoFit: "view",
        background: "#f8fafc",
        node: {
          style: {
            size: (d: unknown) => nd(d).size,
            fill: (d: unknown) => nd(d).color,
            stroke: "#ffffff",
            lineWidth: 1.5,
            labelText: (d: unknown) => nd(d).lbl,
            labelFontSize: 10,
            labelPlacement: "bottom",
            labelFill: "#475569",
            labelBackground: true,
            labelBackgroundFill: "rgba(255,255,255,0.78)",
            labelBackgroundRadius: 3,
            labelPadding: [1, 3],
          },
        },
        edge: {
          style: {
            stroke: (d: unknown) => REL_COLOR[ed(d).rel] ?? "#cbd5e1",
            lineWidth: (d: unknown) => (ed(d).rel === "host" ? 1 : 1.25),
            lineDash: (d: unknown) => (ed(d).rel === "host" ? [3, 3] : [0]),
            endArrow: (d: unknown) => ed(d).rel !== "host",
          },
        },
        layout: {
          type: "d3-force",
          collide: { radius: (d: unknown) => nd(d).size + 10 },
          manyBody: { strength: (d: unknown) => (nd(d).kind === "host" ? -280 : -120) },
          link: { distance: 72 },
        },
        behaviors: ["drag-element-force", "drag-canvas", "zoom-canvas"],
      });
      graph.on("node:click", (evt: unknown) => {
        const id = (evt as { target?: { id?: string } }).target?.id;
        if (!id) return;
        const n = nodeMapRef.current.get(id);
        if (n) setSelected(n);
      });
      graphRef.current = graph;
      try {
        graph.setData(gData);
      } catch {
        // G6 rejected the data (e.g. a duplicate id); leave the canvas empty
        // rather than throwing an unhandled rejection out of this IIFE.
        return;
      }
      void graph.render().catch(() => {
        // Pure teardown race (unmount mid-layout); functionality is unaffected.
      });
    })();

    return () => {
      destroyed = true;
      try {
        graph?.stopLayout();
      } catch {
        // the graph may not be built yet or may have no layout context
      }
      graph?.destroy();
      graphRef.current = null;
    };
  }, [data, error]);

  // Lazily load the clicked route's sample request/response.
  React.useEffect(() => {
    const sampleId = selected?.sample_id;
    if (!sampleId) {
      setDetail(null);
      return;
    }
    let alive = true;
    setDetailLoading(true);
    api
      .trafficExchange(sampleId)
      .then((d) => {
        if (alive) setDetail(d);
      })
      .catch(() => {
        if (alive) setDetail(null);
      })
      .finally(() => {
        if (alive) setDetailLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [selected]);

  const nodeCount = data?.nodes.length ?? 0;
  const edgeCount = data?.edges.length ?? 0;

  let body: React.ReactNode;
  if (error) {
    body = <div className="text-sm text-red-600 dark:text-red-400">{error}</div>;
  } else if (loading && !data) {
    body = (
      <div className="text-muted-foreground flex items-center gap-2 text-sm">
        <Spinner /> {t("Loading…")}
      </div>
    );
  } else if (nodeCount === 0) {
    body = (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>{t("No source map yet")}</EmptyTitle>
          <EmptyDescription>{t("Capture some traffic, then the site's structure shows up here.")}</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  } else {
    body = (
      <Card className="overflow-hidden">
        <CardContent className="p-0">
          <div ref={containerRef} className="h-[72vh] w-full" />
        </CardContent>
      </Card>
    );
  }

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="text-muted-foreground flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
          <span className="tabular-nums">
            {t("{n} routes", { n: nodeCount })} · {t("{n} links", { n: edgeCount })}
          </span>
          {data?.truncated ? (
            <span className="text-amber-600 tabular-nums dark:text-amber-500">
              {t("partial map · first {n} requests scanned", { n: data.scanned })}
            </span>
          ) : null}
          {KIND_LEGEND.map((k) => (
            <span key={k.kind} className="inline-flex items-center gap-1">
              <span className="size-2.5 rounded-full" style={{ backgroundColor: kindColor(k.kind) }} />
              {t(k.label)}
            </span>
          ))}
          {REL_LEGEND.map((rl) => (
            <span key={rl.rel} className="inline-flex items-center gap-1">
              <span className="h-0.5 w-3" style={{ backgroundColor: REL_COLOR[rl.rel] }} />
              {t(rl.label)}
            </span>
          ))}
        </div>
        <Button size="sm" variant="outline" className="h-8" disabled={loading} onClick={() => reload()}>
          {loading ? <Loader2Icon className="size-3.5 animate-spin" /> : <RefreshCwIcon className="size-3.5" />}
          {t("Refresh")}
        </Button>
      </div>

      {body}

      <Sheet open={selected !== null} onOpenChange={(open) => void (open || setSelected(null))}>
        <SheetContent className="flex w-full flex-col gap-0 sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle className="font-mono text-sm break-all">{selected?.label ?? ""}</SheetTitle>
            <SheetDescription>
              {selected ? `${selected.host}${selected.kind === "host" ? "" : ` · ${selected.kind}`}` : ""}
            </SheetDescription>
          </SheetHeader>
          <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-auto p-4">
            {selected ? (
              <div className="flex flex-wrap gap-1.5">
                {(selected.methods ?? []).map((m) => (
                  <Badge key={m} className="font-mono">
                    {m}
                  </Badge>
                ))}
                {(selected.statuses ?? []).map((st) => (
                  <Badge key={st} variant="outline" className="font-mono tabular-nums">
                    {st}
                  </Badge>
                ))}
                {selected.count > 0 ? (
                  <Badge variant="secondary" className="tabular-nums">
                    {t("{n} requests", { n: selected.count })}
                  </Badge>
                ) : null}
              </div>
            ) : null}
            {detailLoading ? (
              <div className="text-muted-foreground flex items-center gap-2 text-sm">
                <Spinner /> {t("Loading…")}
              </div>
            ) : detail ? (
              <>
                <HttpCodeBlock raw={detail.req} />
                <HttpCodeBlock raw={detail.resp} />
              </>
            ) : null}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
