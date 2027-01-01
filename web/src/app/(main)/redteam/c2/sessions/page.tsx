"use client";

import * as React from "react";

import Link from "next/link";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowDownToLineIcon,
  ArrowUpFromLineIcon,
  CrosshairIcon,
  FileUpIcon,
  PlayIcon,
  RefreshCwIcon,
  SkullIcon,
  TerminalIcon,
} from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useQueryState } from "@/hooks/use-query-state";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import {
  downloadBase64,
  formatBytes,
  formatUnixTime,
  isNativeFramework,
  type NeuroartexActionResult,
  type NeuroartexC2Session,
  type NeuroartexNativeTask,
  readFileAsBase64,
} from "@/lib/neuroartex";
import { refreshQueries } from "@/lib/query/client";
import { queryKeys } from "@/lib/query/keys";
import { useQueryErrorToast } from "@/lib/query/use-query-error-toast";

function statusVariant(status?: string): "default" | "secondary" | "destructive" | "outline" {
  if (status === "active" || status === "completed") return "default";
  if (status === "failed" || status === "killed") return "destructive";
  if (status === "queued" || status === "dispatched") return "outline";
  return "secondary";
}

function taskLabel(task: NeuroartexNativeTask): string {
  if (task.command) return task.command;
  if (task.remote) return task.remote;
  return "—";
}

function ActionResultView({ title, result }: { title: string; result: NeuroartexActionResult }) {
  const output = result.result?.output ?? result.output ?? result.task?.output ?? "";
  const error = result.wait_error ?? result.error ?? result.task?.error ?? "";
  return (
    <div className="rounded-lg border p-3">
      <div className="mb-2 flex flex-wrap items-center gap-2">
        <p className="font-medium text-sm">{title}</p>
        <Badge variant={result.ok ? "default" : "destructive"}>{result.ok ? t("OK") : t("Failed")}</Badge>
        {result.queued ? <Badge variant="outline">{t("Queued")}</Badge> : null}
        {result.task ? <Badge variant={statusVariant(result.task.status)}>{result.task.status}</Badge> : null}
      </div>
      {error ? <p className="mb-2 text-destructive text-xs">{error}</p> : null}
      {result.task?.command ? (
        <p className="mb-1 font-mono text-muted-foreground text-xs">$ {result.task.command}</p>
      ) : null}
      {output ? (
        <pre className="max-h-60 overflow-auto whitespace-pre-wrap rounded bg-muted p-2 font-mono text-xs">
          {String(output)}
        </pre>
      ) : null}
      {result.task?.id ? (
        <p className="mt-2 font-mono text-[11px] text-muted-foreground">task {result.task.id}</p>
      ) : null}
      {!output && !result.task && !error ? (
        <pre className="max-h-60 overflow-auto rounded bg-muted p-2 font-mono text-xs">
          {JSON.stringify(result, null, 2)}
        </pre>
      ) : null}
    </div>
  );
}

export default function C2SessionsPage() {
  const queryClient = useQueryClient();
  const [adapterParam, setAdapterParam] = useQueryState("adapter", "");
  const [sessionParam, setSessionParam] = useQueryState("session", "");

  const c2Query = useQuery({ queryKey: queryKeys.neuroartexC2(), queryFn: api.neuroartexC2 });
  useQueryErrorToast(c2Query, (message) => t("Load failed: {error}", { error: message }));
  const adapters = c2Query.data?.adapters ?? [];
  const adapterName = adapterParam || c2Query.data?.default || adapters[0]?.name || "";
  const adapter = adapters.find((a) => a.name === adapterName);

  React.useEffect(() => {
    if (!adapterParam && adapterName) setAdapterParam(adapterName);
  }, [adapterName, adapterParam, setAdapterParam]);

  const sessionsQuery = useQuery({
    queryKey: queryKeys.neuroartexC2Sessions(adapterName),
    queryFn: () => api.neuroartexC2Sessions(adapterName),
    enabled: Boolean(adapterName),
    refetchInterval: 5000,
  });
  useQueryErrorToast(sessionsQuery, (message) => t("Load failed: {error}", { error: message }));
  const sessions = sessionsQuery.data?.sessions ?? [];
  const selectedSession = sessions.find((s) => s.id === sessionParam);

  const tasksQuery = useQuery({
    queryKey: queryKeys.neuroartexC2Tasks(adapterName, sessionParam || undefined),
    queryFn: () => api.neuroartexC2Tasks(adapterName, sessionParam || undefined),
    enabled: Boolean(adapterName) && Boolean(sessionParam),
    refetchInterval: 4000,
  });
  const tasks = tasksQuery.data?.tasks ?? [];

  const arsenalQuery = useQuery({
    queryKey: queryKeys.neuroartexArsenal(),
    queryFn: api.neuroartexArsenal,
  });
  const artifacts = arsenalQuery.data?.artifacts ?? [];

  const [command, setCommand] = React.useState("");
  const [uploadRemote, setUploadRemote] = React.useState("");
  const [uploadFile, setUploadFile] = React.useState<File | null>(null);
  const [uploadArtifactId, setUploadArtifactId] = React.useState("");
  const [downloadRemote, setDownloadRemote] = React.useState("");
  const [lastAction, setLastAction] = React.useState<{ title: string; result: NeuroartexActionResult } | null>(null);
  const [selectedTaskId, setSelectedTaskId] = React.useState("");

  const taskDetailQuery = useQuery({
    queryKey: ["neuroartexC2Task", adapterName, selectedTaskId],
    queryFn: () => api.neuroartexC2Task(adapterName, selectedTaskId),
    enabled: Boolean(adapterName) && Boolean(selectedTaskId),
  });

  const reloadSessionState = React.useCallback(() => {
    void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexC2Sessions(adapterName) });
    void refreshQueries(queryClient, { queryKey: ["neuroartexC2Tasks", adapterName] });
    void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexC2() });
  }, [adapterName, queryClient]);

  const execute = useMutation({
    mutationFn: () => api.neuroartexC2Execute(adapterName, sessionParam, command.trim()),
    onSuccess: (result) => {
      setLastAction({ title: t("Command execution"), result });
      if (result.ok && !result.queued) toast.success(t("Command completed"));
      else if (result.ok) toast.message(t("Command queued; waiting for beacon"));
      else toast.error(result.error ?? result.wait_error ?? t("Command failed"));
      setCommand("");
      reloadSessionState();
    },
    onError: (e) => toast.error(t("Command failed: {error}", { error: e.message })),
  });

  const upload = useMutation({
    mutationFn: async () => {
      let filename = uploadFile?.name ?? "artifact.bin";
      let contentB64 = "";
      if (uploadArtifactId) {
        const artifact = artifacts.find((a) => a.id === uploadArtifactId);
        const downloaded = await api.neuroartexDownloadArsenal(uploadArtifactId);
        filename = artifact?.filename ?? downloaded.filename;
        contentB64 = await readFileAsBase64(downloaded.blob);
      } else if (uploadFile) {
        contentB64 = await readFileAsBase64(uploadFile);
      } else {
        throw new Error(t("Choose a file or an arsenal artifact"));
      }
      return api.neuroartexC2Upload(adapterName, {
        session: sessionParam,
        remote: uploadRemote.trim(),
        filename,
        content_base64: contentB64,
      });
    },
    onSuccess: (result) => {
      setLastAction({ title: t("File upload"), result });
      if (result.ok) toast.success(result.queued ? t("Upload queued") : t("File uploaded"));
      else toast.error(result.error ?? result.wait_error ?? t("Upload failed"));
      setUploadFile(null);
      setUploadArtifactId("");
      reloadSessionState();
    },
    onError: (e) => toast.error(t("Upload failed: {error}", { error: e.message })),
  });

  const download = useMutation({
    mutationFn: async () => {
      const result = await api.neuroartexC2Download(adapterName, sessionParam, downloadRemote.trim());
      if (result.content_base64) {
        downloadBase64(result.content_base64, result.filename ?? "download.bin");
      }
      return result;
    },
    onSuccess: (result) => {
      setLastAction({ title: t("File download"), result });
      if (result.ok && result.content_base64) toast.success(t("File downloaded"));
      else if (result.ok) toast.message(result.queued ? t("Download queued") : t("Download requested"));
      else toast.error(result.error ?? result.wait_error ?? t("Download failed"));
      reloadSessionState();
    },
    onError: (e) => toast.error(t("Download failed: {error}", { error: e.message })),
  });

  const kill = useMutation({
    mutationFn: () => api.neuroartexC2Kill(adapterName, sessionParam),
    onSuccess: (result) => {
      setLastAction({ title: t("Kill session"), result });
      if (result.ok) toast.success(t("Session killed"));
      else toast.error(result.error ?? t("Kill failed"));
      reloadSessionState();
    },
    onError: (e) => toast.error(t("Kill failed: {error}", { error: e.message })),
  });

  function enterSession(session: NeuroartexC2Session) {
    setSessionParam(session.id);
    setSelectedTaskId("");
    setLastAction(null);
  }

  const native = isNativeFramework(adapter?.framework);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 font-semibold text-xl">
            <TerminalIcon className="size-5" />
            {t("C2 Sessions")}
          </h1>
          <p className="text-muted-foreground text-sm">
            {t("Inspect active sessions and run real commands, file transfers and session control.")}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {adapterName ? (
            <Select value={adapterName} onValueChange={setAdapterParam}>
              <SelectTrigger className="w-56">
                <SelectValue placeholder={t("Select adapter")} />
              </SelectTrigger>
              <SelectContent>
                {adapters.map((a) => (
                  <SelectItem key={a.name} value={a.name}>
                    {a.name} · {a.framework}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          ) : null}
          <Button variant="outline" size="sm" onClick={reloadSessionState}>
            <RefreshCwIcon className="size-3.5" />
            {t("Refresh")}
          </Button>
          <Button variant="outline" size="sm" asChild>
            <Link href="/redteam/c2">
              <CrosshairIcon className="size-3.5" />
              {t("C2 Hub")}
            </Link>
          </Button>
        </div>
      </div>

      {!adapterName && !c2Query.isPending ? (
        <Card>
          <CardContent className="py-8 text-center text-muted-foreground text-sm">
            {t("No C2 adapter configured. Add one in the C2 Hub first.")}
          </CardContent>
        </Card>
      ) : null}

      <Card>
        <CardHeader className="pb-3">
          <CardTitle className="flex flex-wrap items-center gap-2 text-base">
            {t("Sessions")}
            <Badge variant="outline">{sessions.length}</Badge>
            {sessionsQuery.isFetching ? (
              <span className="text-muted-foreground text-xs">{t("Refreshing…")}</span>
            ) : null}
          </CardTitle>
        </CardHeader>
        <CardContent>
          {sessionsQuery.data?.error ? <p className="text-destructive text-sm">{sessionsQuery.data.error}</p> : null}
          {sessions.length === 0 ? (
            <p className="py-6 text-center text-muted-foreground text-sm">
              {t("No active sessions. Generate and run a beacon to see it here.")}
            </p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("Host")}</TableHead>
                  <TableHead>{t("User")}</TableHead>
                  <TableHead>{t("OS / Arch")}</TableHead>
                  <TableHead>{t("IP")}</TableHead>
                  <TableHead>{t("Status")}</TableHead>
                  <TableHead>{t("Sleep")}</TableHead>
                  <TableHead>{t("Last check-in")}</TableHead>
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {sessions.map((session) => (
                  <TableRow key={session.id} data-state={sessionParam === session.id ? "selected" : undefined}>
                    <TableCell>
                      <div className="font-medium">{session.hostname || "—"}</div>
                      <div className="font-mono text-muted-foreground text-xs">{session.id}</div>
                    </TableCell>
                    <TableCell>{session.username || "—"}</TableCell>
                    <TableCell>
                      {session.os || "—"} / {session.arch || "—"}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{session.ip || "—"}</TableCell>
                    <TableCell>
                      <Badge variant={statusVariant(session.status)}>{session.status || "unknown"}</Badge>
                    </TableCell>
                    <TableCell>{session.sleep || "—"}</TableCell>
                    <TableCell>{formatUnixTime(session.last_checkin)}</TableCell>
                    <TableCell>
                      <Button
                        size="sm"
                        variant={sessionParam === session.id ? "default" : "outline"}
                        onClick={() => enterSession(session)}
                      >
                        {t("Open")}
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      {sessionParam ? (
        <div className="grid gap-4 xl:grid-cols-2">
          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="flex flex-wrap items-center gap-2 text-base">
                {t("Session actions")}
                <span className="font-mono text-muted-foreground text-xs">{sessionParam}</span>
                {!selectedSession ? <Badge variant="secondary">{t("Not active")}</Badge> : null}
              </CardTitle>
              {selectedSession ? (
                <p className="text-muted-foreground text-xs">
                  {selectedSession.hostname} · {selectedSession.username}@{selectedSession.ip} · {selectedSession.os}/
                  {selectedSession.arch}
                </p>
              ) : null}
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              <div className="space-y-2">
                <Label htmlFor="c2-command">{t("Command")}</Label>
                <div className="flex gap-2">
                  <Input
                    id="c2-command"
                    value={command}
                    onChange={(e) => setCommand(e.target.value)}
                    placeholder="whoami"
                    onKeyDown={(e) => {
                      if (e.key === "Enter" && command.trim() && !execute.isPending) execute.mutate();
                    }}
                  />
                  <Button onClick={() => execute.mutate()} disabled={!command.trim() || execute.isPending}>
                    <PlayIcon className="size-3.5" />
                    {execute.isPending ? t("Running…") : t("Run")}
                  </Button>
                </div>
                <p className="text-muted-foreground text-xs">
                  {native
                    ? t("The command is queued for this beacon and waits up to 20 seconds for the result.")
                    : t("The command is sent through the configured external C2 adapter.")}
                </p>
              </div>

              <div className="space-y-2 rounded-lg border p-3">
                <div className="flex items-center gap-2 font-medium text-sm">
                  <ArrowUpFromLineIcon className="size-4" />
                  {t("Upload file")}
                </div>
                <div className="grid gap-2 sm:grid-cols-2">
                  <div className="space-y-1">
                    <Label htmlFor="up-remote">{t("Remote path")}</Label>
                    <Input
                      id="up-remote"
                      value={uploadRemote}
                      onChange={(e) => setUploadRemote(e.target.value)}
                      placeholder="/tmp/payload"
                    />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="up-artifact">{t("From Custom Arsenal")}</Label>
                    <Select
                      value={uploadArtifactId || "none"}
                      onValueChange={(value) => setUploadArtifactId(value === "none" ? "" : value)}
                    >
                      <SelectTrigger id="up-artifact" className="w-full">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="none">{t("No artifact")}</SelectItem>
                        {artifacts.map((a) => (
                          <SelectItem key={a.id} value={a.id}>
                            {a.name} ({formatBytes(a.size)})
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                </div>
                <div className="space-y-1">
                  <Label htmlFor="up-file">{t("Local file")}</Label>
                  <Input
                    id="up-file"
                    type="file"
                    onChange={(e) => setUploadFile(e.target.files?.[0] ?? null)}
                    disabled={Boolean(uploadArtifactId)}
                  />
                </div>
                <div className="flex justify-end">
                  <Button
                    variant="outline"
                    onClick={() => upload.mutate()}
                    disabled={upload.isPending || !uploadRemote.trim() || (!uploadFile && !uploadArtifactId)}
                  >
                    <FileUpIcon className="size-3.5" />
                    {upload.isPending ? t("Uploading…") : t("Upload")}
                  </Button>
                </div>
              </div>

              <div className="space-y-2 rounded-lg border p-3">
                <div className="flex items-center gap-2 font-medium text-sm">
                  <ArrowDownToLineIcon className="size-4" />
                  {t("Download file")}
                </div>
                <div className="flex gap-2">
                  <Input
                    value={downloadRemote}
                    onChange={(e) => setDownloadRemote(e.target.value)}
                    placeholder="/etc/hostname"
                    aria-label={t("Remote path")}
                  />
                  <Button
                    variant="outline"
                    onClick={() => download.mutate()}
                    disabled={!downloadRemote.trim() || download.isPending}
                  >
                    {download.isPending ? t("Downloading…") : t("Download")}
                  </Button>
                </div>
              </div>

              <div className="flex items-center justify-between rounded-lg border border-destructive/30 p-3">
                <div>
                  <p className="font-medium text-sm">{t("Kill session")}</p>
                  <p className="text-muted-foreground text-xs">
                    {t("Ask the beacon to terminate and mark the session as killed.")}
                  </p>
                </div>
                <Button variant="destructive" size="sm" onClick={() => kill.mutate()} disabled={kill.isPending}>
                  <SkullIcon className="size-3.5" />
                  {kill.isPending ? t("Killing…") : t("Kill")}
                </Button>
              </div>

              {lastAction ? <ActionResultView title={lastAction.title} result={lastAction.result} /> : null}
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="flex flex-wrap items-center gap-2 text-base">
                {t("Session tasks")}
                <Badge variant="outline">{tasks.length}</Badge>
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
              {!native ? (
                <p className="text-muted-foreground text-sm">
                  {t(
                    "Task history is available for the native adapter; external adapters show the action result directly.",
                  )}
                </p>
              ) : null}
              {native && tasks.length === 0 ? (
                <p className="py-6 text-center text-muted-foreground text-sm">{t("No tasks for this session yet.")}</p>
              ) : null}
              {tasks.map((task: NeuroartexNativeTask) => (
                <button
                  key={task.id}
                  type="button"
                  onClick={() => setSelectedTaskId(task.id)}
                  className={`w-full rounded-lg border p-3 text-start ${
                    selectedTaskId === task.id ? "border-primary/60 bg-primary/5" : ""
                  }`}
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge variant="outline">{task.kind}</Badge>
                      <Badge variant={statusVariant(task.status)}>{task.status}</Badge>
                      <span className="font-mono text-xs">{taskLabel(task)}</span>
                    </div>
                    <span className="text-muted-foreground text-xs">{formatUnixTime(task.created_at)}</span>
                  </div>
                  {task.output ? (
                    <pre className="mt-2 max-h-24 overflow-auto whitespace-pre-wrap font-mono text-xs">
                      {task.output}
                    </pre>
                  ) : null}
                  {task.error ? <p className="mt-1 text-destructive text-xs">{task.error}</p> : null}
                </button>
              ))}
              {selectedTaskId && taskDetailQuery.data ? (
                <pre className="max-h-56 overflow-auto rounded bg-muted p-2 font-mono text-xs">
                  {JSON.stringify(taskDetailQuery.data, null, 2)}
                </pre>
              ) : null}
            </CardContent>
          </Card>
        </div>
      ) : null}
    </div>
  );
}
