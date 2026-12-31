"use client";

import * as React from "react";

import { DownloadIcon, Loader2Icon, PlayIcon, RadioIcon, SquareIcon } from "lucide-react";
import { toast } from "sonner";

import { HttpCodeBlock } from "@/components/http-code-block";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Spinner } from "@/components/ui/spinner";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { formatBytes, formatShortDateTime } from "@/lib/format";
import { createNonOverlappingLoader, setVisibleInterval } from "@/lib/polling";
import { httpStatusTone } from "@/lib/status";
import type { ProxySessionState, Task, TrafficDetail, TrafficExchange } from "@/lib/types";
import { cn } from "@/lib/utils";

import { SourceMapGraph } from "./_components/source-map-graph";

const CAPTURES_POLL_MS = 2_000;

function taskLabel(task: Task): string {
  const name = task.name?.trim();
  if (name) return name;
  const desc = task.description.trim();
  if (desc) return desc.length > 64 ? `${desc.slice(0, 64)}…` : desc;
  return `#${task.id}`;
}

function sessionStatusLabel(status: string): string {
  switch (status) {
    case "capturing":
      return t("Recording");
    case "analyzing":
      return t("Analyzing");
    case "analyzed":
      return t("Analyzed");
    case "finished":
      return t("Finished");
    default:
      return status;
  }
}

export default function BrowserPentestPage() {
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [taskId, setTaskId] = React.useState("");
  const [session, setSession] = React.useState<ProxySessionState | null>(null);
  const [captures, setCaptures] = React.useState<TrafficExchange[]>([]);
  const [selected, setSelected] = React.useState<TrafficExchange | null>(null);
  const [detail, setDetail] = React.useState<TrafficDetail | null>(null);
  const [detailLoading, setDetailLoading] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [loading, setLoading] = React.useState(false);
  const [view, setView] = React.useState<"captures" | "map">("captures");

  // Load the task list once; preselect the active task, else the first one.
  React.useEffect(() => {
    let alive = true;
    api
      .tasks()
      .then((r) => {
        if (!alive) return;
        setTasks(r.tasks);
        setTaskId((cur) => {
          if (cur) return cur;
          if (r.active) return r.active;
          return r.tasks[0]?.id ?? "";
        });
      })
      .catch((e: unknown) => toast.error(e instanceof Error ? e.message : String(e)));
    return () => {
      alive = false;
    };
  }, []);

  // One non-overlapping loader for the selected task's session + its captures,
  // so the poll never stacks requests. While a session is capturing the
  // captures are scoped to its start time; otherwise the whole task is shown.
  const load = React.useMemo(
    () =>
      createNonOverlappingLoader(async () => {
        if (!taskId) {
          setSession(null);
          setCaptures([]);
          return;
        }
        try {
          const state = await api.proxySession(taskId);
          setSession(state);
          const since = state.active?.started_at;
          const r = await api.traffic(0, 200, "", "", "", since ? { taskId, since } : { taskId });
          setCaptures(r.exchanges ?? []);
        } catch {
          // Transient poll error — keep the last good view and try again next tick.
        }
      }),
    [taskId],
  );

  React.useEffect(() => {
    if (!taskId) return;
    setLoading(true);
    void load().finally(() => setLoading(false));
    return setVisibleInterval(load, CAPTURES_POLL_MS);
  }, [taskId, load]);

  // Lazily fetch the raw request/response of the selected capture.
  React.useEffect(() => {
    if (!selected) {
      setDetail(null);
      return;
    }
    let alive = true;
    setDetailLoading(true);
    api
      .trafficExchange(selected.id)
      .then((d) => {
        if (alive) setDetail(d);
      })
      .catch(() => {
        if (alive) setDetail({ req: t("(failed to load the messages)"), resp: "" });
      })
      .finally(() => {
        if (alive) setDetailLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [selected]);

  const active = session?.active ?? null;
  const enabled = session?.enabled ?? true;
  const proxyAddr = active?.proxy_addr ?? "";

  const start = async () => {
    if (!taskId) return;
    setBusy(true);
    try {
      await api.proxySessionStart(taskId);
      toast.success(t("Capture started"));
      await load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const finish = async () => {
    if (!taskId) return;
    setBusy(true);
    try {
      await api.proxySessionFinish(taskId);
      toast.success(t("Capture finished — analysis dispatched to the planner"));
      await load();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const downloadCA = async () => {
    if (!taskId) return;
    try {
      await api.proxySessionCA(taskId);
      toast.success(t("CA certificate downloaded"));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    }
  };

  let capturesSection: React.ReactNode;
  if (!taskId) {
    capturesSection = <div className="text-muted-foreground text-sm">{t("Select a task to begin.")}</div>;
  } else if (loading && captures.length === 0) {
    capturesSection = (
      <div className="text-muted-foreground flex items-center gap-2 text-sm">
        <Spinner /> {t("Loading…")}
      </div>
    );
  } else if (captures.length === 0) {
    capturesSection = (
      <Empty>
        <EmptyHeader>
          <EmptyTitle>{t("No captures yet")}</EmptyTitle>
          <EmptyDescription>
            {active
              ? t("Browse the target in your browser — captured requests show up here.")
              : t("Start a capture, then browse the target in your browser.")}
          </EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  } else {
    capturesSection = (
      <Card className="overflow-hidden">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-40">{t("Time")}</TableHead>
              <TableHead className="w-20">{t("Method")}</TableHead>
              <TableHead>{t("URL")}</TableHead>
              <TableHead className="w-20">{t("Status")}</TableHead>
              <TableHead className="w-24 text-end">{t("Size")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {captures.map((e) => (
              <TableRow
                key={e.id}
                className={cn("cursor-pointer", selected?.id === e.id && "bg-accent hover:bg-accent")}
                onClick={() => setSelected(e)}
              >
                <TableCell className="text-muted-foreground text-xs tabular-nums">
                  {formatShortDateTime(e.ts)}
                </TableCell>
                <TableCell>
                  <Badge className="shrink-0 font-mono">{e.method}</Badge>
                </TableCell>
                <TableCell className="max-w-0 truncate font-mono text-xs">{e.url}</TableCell>
                <TableCell>
                  <span className={cn("font-mono text-xs font-semibold tabular-nums", httpStatusTone(e.status))}>
                    {e.status || "—"}
                  </span>
                </TableCell>
                <TableCell className="text-end text-xs tabular-nums">{formatBytes(e.resp_len)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Card>
    );
  }

  return (
    <div className="flex flex-1 flex-col gap-3">
      <div className="flex flex-wrap items-end justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">{t("Browser Pentest")}</h1>
          <p className="text-muted-foreground text-sm">
            {t(
              "Point your own browser at a per-task recording proxy. On finish, the capture is correlated and the access-control / IDOR checks are dispatched.",
            )}
          </p>
        </div>
        {active ? (
          <Badge variant="secondary" className="gap-1.5">
            <RadioIcon className="size-3.5 animate-pulse" />
            {sessionStatusLabel(active.status)}
          </Badge>
        ) : null}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Select value={taskId} onValueChange={setTaskId}>
          <SelectTrigger className="min-w-64">
            <SelectValue placeholder={t("Select a task")} />
          </SelectTrigger>
          <SelectContent>
            {tasks.map((task) => (
              <SelectItem key={task.id} value={task.id}>
                <span className="text-muted-foreground font-mono text-xs">#{task.id}</span> {taskLabel(task)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        {active ? (
          <Button size="sm" variant="outline" className="h-8" disabled={busy} onClick={() => void finish()}>
            {busy ? <Loader2Icon className="size-3.5 animate-spin" /> : <SquareIcon className="size-3.5" />}
            {t("Finish")}
          </Button>
        ) : (
          <Button size="sm" className="h-8" disabled={busy || !taskId || !enabled} onClick={() => void start()}>
            {busy ? <Loader2Icon className="size-3.5 animate-spin" /> : <PlayIcon className="size-3.5" />}
            {t("Start capture")}
          </Button>
        )}
      </div>

      {!enabled ? (
        <div className="text-sm text-amber-700 dark:text-amber-400">
          {t("Traffic capture is off — turn it on to record a session.")}
        </div>
      ) : null}

      {active ? (
        <Card className="flex flex-col gap-3 p-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-muted-foreground shrink-0 text-xs font-medium">{t("Proxy address")}</span>
            <Input
              readOnly
              value={proxyAddr}
              aria-label={t("Proxy address")}
              className="h-8 min-w-56 flex-1 font-mono text-xs"
            />
            <Button
              size="sm"
              variant="outline"
              className="h-8"
              disabled={!active.ca_url}
              onClick={() => void downloadCA()}
            >
              <DownloadIcon className="size-3.5" />
              {t("Download CA")}
            </Button>
          </div>
          <ol className="text-muted-foreground list-decimal space-y-1 pl-5 text-xs">
            <li>
              {t(
                "In Firefox: Settings → Privacy & Security → Certificates → View Certificates → Authorities → Import the downloaded CA and trust it to identify websites.",
              )}
            </li>
            <li>
              {t(
                'In Firefox: Settings → Network Settings → Manual proxy — set the HTTP proxy to the address above and enable "Also use this proxy for HTTPS".',
              )}
            </li>
            <li>{t("Browse the authorized target — captured requests appear below in real time.")}</li>
            <li>{t("Click Finish to correlate the capture and dispatch the access-control checks.")}</li>
          </ol>
        </Card>
      ) : null}

      <Tabs value={view} onValueChange={(v) => setView(v as "captures" | "map")}>
        <TabsList>
          <TabsTrigger value="captures">{t("Captures")}</TabsTrigger>
          <TabsTrigger value="map">{t("Source map")}</TabsTrigger>
        </TabsList>
        <TabsContent value="captures" className="mt-3">
          {capturesSection}
        </TabsContent>
        <TabsContent value="map" className="mt-3">
          {view === "map" && taskId ? <SourceMapGraph taskId={taskId} /> : null}
        </TabsContent>
      </Tabs>

      {session && session.sessions.length > 0 ? (
        <div className="flex flex-col gap-1">
          <span className="text-muted-foreground text-xs font-medium">{t("Recent sessions")}</span>
          <div className="flex flex-wrap gap-2">
            {session.sessions.map((s) => (
              <Badge key={s.session_id} variant="outline" className="gap-1.5 font-normal">
                {sessionStatusLabel(s.status)}
                <span className="text-muted-foreground tabular-nums">{formatShortDateTime(s.started_at ?? "")}</span>
              </Badge>
            ))}
          </div>
        </div>
      ) : null}

      <Sheet open={selected !== null} onOpenChange={(open) => void (open || setSelected(null))}>
        <SheetContent className="flex w-full flex-col gap-0 sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle className="font-mono text-sm break-all">
              {selected ? `${selected.method} ${selected.url}` : ""}
            </SheetTitle>
            <SheetDescription>
              {selected ? `${selected.host} · ${selected.status} · ${formatBytes(selected.resp_len)}` : ""}
            </SheetDescription>
          </SheetHeader>
          <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-auto p-4">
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
