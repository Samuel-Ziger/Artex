"use client";

import * as React from "react";

import Link from "next/link";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ActivityIcon,
  CrosshairIcon,
  PencilIcon,
  PlusIcon,
  RadarIcon,
  RefreshCwIcon,
  TerminalIcon,
  Trash2Icon,
  ZapIcon,
} from "lucide-react";
import { toast } from "sonner";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Switch } from "@/components/ui/switch";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { isNativeFramework, type NeuroartexC2Adapter, type NeuroartexTestResult } from "@/lib/neuroartex";
import { refreshQueries } from "@/lib/query/client";
import { queryKeys } from "@/lib/query/keys";
import { useQueryErrorToast } from "@/lib/query/use-query-error-toast";

import { BeaconSheet } from "./_components/beacon-sheet";

interface AdapterForm {
  name: string;
  framework: string;
  url: string;
  token: string;
  token_env: string;
  timeout_seconds: string;
  enabled: boolean;
  verify_tls: boolean;
}

const EMPTY_FORM: AdapterForm = {
  name: "",
  framework: "native",
  url: "",
  token: "",
  token_env: "",
  timeout_seconds: "30",
  enabled: true,
  verify_tls: true,
};

const FRAMEWORKS = ["native", "cobalt_strike", "sliver", "mythic", "havoc", "custom"];

export default function C2HubPage() {
  const queryClient = useQueryClient();
  const c2Query = useQuery({ queryKey: queryKeys.neuroartexC2(), queryFn: api.neuroartexC2 });
  useQueryErrorToast(c2Query, (message) => t("Load failed: {error}", { error: message }));
  const adapters = c2Query.data?.adapters ?? [];

  const [editorOpen, setEditorOpen] = React.useState(false);
  const [editingName, setEditingName] = React.useState<string | null>(null);
  const [form, setForm] = React.useState<AdapterForm>(EMPTY_FORM);
  const [testResults, setTestResults] = React.useState<Record<string, NeuroartexTestResult>>({});
  const [deleting, setDeleting] = React.useState<NeuroartexC2Adapter | null>(null);
  const [beaconAdapter, setBeaconAdapter] = React.useState<string | null>(null);

  const reload = React.useCallback(() => {
    void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexC2() });
    void refreshQueries(queryClient, { queryKey: ["neuroartexC2Sessions"] });
  }, [queryClient]);

  const save = useMutation({
    mutationFn: (input: AdapterForm) =>
      api.neuroartexSaveC2({
        name: input.name.trim(),
        framework: input.framework,
        enabled: input.enabled,
        ...(input.framework !== "native" && input.url.trim() ? { url: input.url.trim() } : {}),
        ...(input.token.trim() ? { token: input.token.trim() } : {}),
        ...(input.token_env.trim() ? { token_env: input.token_env.trim() } : {}),
        ...(Number(input.timeout_seconds) ? { timeout_seconds: Number(input.timeout_seconds) } : {}),
        verify_tls: input.verify_tls,
      }),
    onSuccess: () => {
      toast.success(editingName ? t("C2 adapter updated") : t("C2 adapter added"));
      setEditorOpen(false);
      setEditingName(null);
      setForm(EMPTY_FORM);
      reload();
    },
    onError: (e) => toast.error(t("Save failed: {error}", { error: e.message })),
  });

  const remove = useMutation({
    mutationFn: (name: string) => api.neuroartexDeleteC2(name),
    onSuccess: () => {
      toast.success(t("C2 adapter deleted"));
      setDeleting(null);
      reload();
    },
    onError: (e) => toast.error(t("Delete failed: {error}", { error: e.message })),
  });

  const test = useMutation({
    mutationFn: (name: string) => api.neuroartexTestC2(name),
    onSuccess: (result, name) => {
      setTestResults((prev) => ({ ...prev, [name]: result }));
      if (result.ok) toast.success(t("Adapter reachable"));
      else toast.error(result.error ?? t("Adapter unreachable"));
    },
    onError: (e, name) => {
      setTestResults((prev) => ({ ...prev, [name]: { ok: false, error: e.message } }));
      toast.error(t("Test failed: {error}", { error: e.message }));
    },
  });

  function openAdd() {
    setEditingName(null);
    setForm(EMPTY_FORM);
    setEditorOpen(true);
  }

  function openEdit(adapter: NeuroartexC2Adapter) {
    setEditingName(adapter.name);
    setForm({
      name: adapter.name,
      framework: adapter.framework,
      url: adapter.url ?? "",
      token: "",
      token_env: "",
      timeout_seconds: adapter.timeout_seconds ? String(adapter.timeout_seconds) : "30",
      enabled: adapter.enabled,
      verify_tls: true,
    });
    setEditorOpen(true);
  }

  function submit() {
    if (!form.name.trim()) {
      toast.error(t("Please fill in the name"));
      return;
    }
    if (form.framework !== "native" && form.framework !== "sliver" && !form.url.trim() && !editingName) {
      toast.error(t("Please fill in the URL"));
      return;
    }
    save.mutate(form);
  }

  const totalSessions = adapters.reduce((sum, a) => sum + (a.stats?.sessions_active ?? 0), 0);
  const totalProfiles = adapters.reduce((sum, a) => sum + (a.stats?.profiles ?? 0), 0);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 font-semibold text-xl">
            <CrosshairIcon className="size-5" />
            {t("C2 Hub")}
          </h1>
          <p className="text-muted-foreground text-sm">
            {t("Configure C2 adapters, manage native beacons, and launch real beacon operations.")}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={reload}>
            <RefreshCwIcon className="size-3.5" />
            {t("Refresh")}
          </Button>
          <Button size="sm" onClick={openAdd}>
            <PlusIcon className="size-3.5" />
            {t("Add adapter")}
          </Button>
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-3">
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-muted-foreground text-xs uppercase">{t("Configured adapters")}</CardTitle>
          </CardHeader>
          <CardContent className="font-semibold text-2xl">{adapters.length}</CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-muted-foreground text-xs uppercase">{t("Active sessions")}</CardTitle>
          </CardHeader>
          <CardContent className="font-semibold text-2xl">{totalSessions}</CardContent>
        </Card>
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-muted-foreground text-xs uppercase">{t("Native profiles")}</CardTitle>
          </CardHeader>
          <CardContent className="font-semibold text-2xl">{totalProfiles}</CardContent>
        </Card>
      </div>

      {c2Query.error ? <p className="text-destructive text-sm">{c2Query.error.message}</p> : null}

      {!c2Query.isPending && adapters.length === 0 ? (
        <Card>
          <CardContent className="flex flex-col items-center gap-3 py-10 text-center">
            <RadarIcon className="size-8 text-muted-foreground" />
            <div>
              <p className="font-medium">{t("No C2 adapters configured")}</p>
              <p className="text-muted-foreground text-sm">
                {t("Add the built-in native adapter to generate and control real beacons.")}
              </p>
            </div>
            <Button onClick={openAdd}>
              <PlusIcon className="size-3.5" />
              {t("Add adapter")}
            </Button>
          </CardContent>
        </Card>
      ) : null}

      <div className="grid gap-3 lg:grid-cols-2">
        {adapters.map((adapter) => {
          const result = testResults[adapter.name];
          return (
            <Card key={adapter.name}>
              <CardHeader className="pb-3">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <CardTitle className="flex flex-wrap items-center gap-2 text-base">
                      {adapter.name}
                      <Badge variant="outline">{adapter.framework}</Badge>
                      {c2Query.data?.default === adapter.name ? (
                        <Badge variant="secondary">{t("Default")}</Badge>
                      ) : null}
                      <Badge variant={adapter.enabled ? "default" : "secondary"}>
                        {adapter.enabled ? t("Enabled") : t("Disabled")}
                      </Badge>
                    </CardTitle>
                    <p className="mt-1 break-all text-muted-foreground text-xs">
                      {isNativeFramework(adapter.framework)
                        ? `${t("Native filesystem protocol")} · ${adapter.state_dir ?? ""}`
                        : adapter.url || "—"}
                    </p>
                  </div>
                  <div className="flex items-center gap-1">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => test.mutate(adapter.name)}
                      disabled={test.isPending && test.variables === adapter.name}
                    >
                      <ZapIcon className="size-3.5" />
                      {t("Test")}
                    </Button>
                    <Button variant="ghost" size="icon-sm" onClick={() => openEdit(adapter)} aria-label={t("Edit")}>
                      <PencilIcon className="size-3.5" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onClick={() => setDeleting(adapter)}
                      aria-label={t("Delete")}
                    >
                      <Trash2Icon className="size-3.5" />
                    </Button>
                  </div>
                </div>
              </CardHeader>
              <CardContent className="flex flex-col gap-3">
                {isNativeFramework(adapter.framework) && adapter.stats ? (
                  <div className="grid grid-cols-2 gap-2 text-sm sm:grid-cols-4">
                    <div className="rounded-md border p-2">
                      <div className="text-muted-foreground text-xs">{t("Profiles")}</div>
                      <div className="font-medium">{adapter.stats.profiles ?? 0}</div>
                    </div>
                    <div className="rounded-md border p-2">
                      <div className="text-muted-foreground text-xs">{t("Sessions")}</div>
                      <div className="font-medium">
                        {adapter.stats.sessions_active ?? 0}/{adapter.stats.sessions_total ?? 0}
                      </div>
                    </div>
                    <div className="rounded-md border p-2">
                      <div className="text-muted-foreground text-xs">{t("Tasks queued")}</div>
                      <div className="font-medium">{adapter.stats.tasks_queued ?? 0}</div>
                    </div>
                    <div className="rounded-md border p-2">
                      <div className="text-muted-foreground text-xs">{t("Tasks total")}</div>
                      <div className="font-medium">{adapter.stats.tasks_total ?? 0}</div>
                    </div>
                  </div>
                ) : null}

                {result ? (
                  <pre className="max-h-40 overflow-auto rounded-md border bg-muted/50 p-2 font-mono text-xs">
                    {JSON.stringify(result, null, 2)}
                  </pre>
                ) : null}

                <div className="flex flex-wrap items-center gap-2">
                  <Button variant="outline" size="sm" asChild>
                    <Link href={`/redteam/c2/sessions?adapter=${encodeURIComponent(adapter.name)}`}>
                      <TerminalIcon className="size-3.5" />
                      {t("Open sessions")}
                    </Link>
                  </Button>
                  {isNativeFramework(adapter.framework) ? (
                    <Button variant="outline" size="sm" onClick={() => setBeaconAdapter(adapter.name)}>
                      <ActivityIcon className="size-3.5" />
                      {t("Profiles & beacon")}
                    </Button>
                  ) : null}
                </div>
              </CardContent>
            </Card>
          );
        })}
      </div>

      <Sheet
        open={editorOpen}
        onOpenChange={(open) => {
          setEditorOpen(open);
          if (!open) {
            setEditingName(null);
            setForm(EMPTY_FORM);
          }
        }}
      >
        <SheetContent className="w-full sm:max-w-md" side="right">
          <SheetHeader>
            <SheetTitle>{editingName ? t("Edit adapter") : t("Add C2 adapter")}</SheetTitle>
            <SheetDescription>
              {t("Adapters are stored in the backend C2 config and used by the worker for real C2 operations.")}
            </SheetDescription>
          </SheetHeader>
          <div className="flex flex-col gap-3 overflow-y-auto px-4 pb-4">
            <div className="space-y-1">
              <Label htmlFor="c2-name">{t("Name")}</Label>
              <Input
                id="c2-name"
                value={form.name}
                disabled={Boolean(editingName)}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="native"
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="c2-framework">{t("Framework")}</Label>
              <Select
                value={form.framework}
                onValueChange={(value) => setForm({ ...form, framework: value })}
                disabled={Boolean(editingName)}
              >
                <SelectTrigger id="c2-framework" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {FRAMEWORKS.map((framework) => (
                    <SelectItem key={framework} value={framework}>
                      {framework}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            {!isNativeFramework(form.framework) ? (
              <>
                <div className="space-y-1">
                  <Label htmlFor="c2-url">{t("URL")}</Label>
                  <Input
                    id="c2-url"
                    value={form.url}
                    onChange={(e) => setForm({ ...form, url: e.target.value })}
                    placeholder="https://c2.example.com"
                  />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="c2-token">{t("Token")}</Label>
                  <Input
                    id="c2-token"
                    type="password"
                    value={form.token}
                    onChange={(e) => setForm({ ...form, token: e.target.value })}
                    placeholder={t("Leave empty to keep current token")}
                  />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="c2-token-env">{t("Token env var")}</Label>
                  <Input
                    id="c2-token-env"
                    value={form.token_env}
                    onChange={(e) => setForm({ ...form, token_env: e.target.value })}
                    placeholder="COBALT_API_TOKEN"
                  />
                </div>
              </>
            ) : (
              <p className="rounded-md border bg-muted/40 p-3 text-muted-foreground text-xs">
                {t(
                  "Native mode needs no external server URL; beacons enroll against the NeuroArtex API and exchange work through the native state directory.",
                )}
              </p>
            )}
            <div className="space-y-1">
              <Label htmlFor="c2-timeout">{t("Timeout seconds")}</Label>
              <Input
                id="c2-timeout"
                type="number"
                value={form.timeout_seconds}
                onChange={(e) => setForm({ ...form, timeout_seconds: e.target.value })}
              />
            </div>
            <div className="flex items-center justify-between rounded-md border p-3">
              <Label htmlFor="c2-enabled">{t("Enabled")}</Label>
              <Switch
                id="c2-enabled"
                checked={form.enabled}
                onCheckedChange={(checked) => setForm({ ...form, enabled: checked })}
              />
            </div>
            <div className="flex items-center justify-between rounded-md border p-3">
              <Label htmlFor="c2-tls">{t("Verify TLS")}</Label>
              <Switch
                id="c2-tls"
                checked={form.verify_tls}
                onCheckedChange={(checked) => setForm({ ...form, verify_tls: checked })}
              />
            </div>
            <div className="mt-2 flex justify-end gap-2">
              <Button variant="outline" onClick={() => setEditorOpen(false)}>
                {t("Cancel")}
              </Button>
              <Button onClick={submit} disabled={save.isPending}>
                {save.isPending ? t("Saving…") : t("Save")}
              </Button>
            </div>
          </div>
        </SheetContent>
      </Sheet>

      <AlertDialog open={deleting !== null} onOpenChange={(open) => !open && setDeleting(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("Delete C2 adapter?")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("Remove {name} from the C2 config. Existing sessions and tasks are not deleted.", {
                name: deleting?.name ?? "",
              })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("Cancel")}</AlertDialogCancel>
            <AlertDialogAction onClick={() => deleting && remove.mutate(deleting.name)} disabled={remove.isPending}>
              {t("Delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {beaconAdapter ? (
        <BeaconSheet adapterName={beaconAdapter} open onOpenChange={(open) => !open && setBeaconAdapter(null)} />
      ) : null}
    </div>
  );
}
