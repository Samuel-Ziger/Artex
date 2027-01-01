"use client";

import * as React from "react";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CopyIcon, DownloadIcon, KeyRoundIcon, PlusIcon, RefreshCwIcon, Trash2Icon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import {
  downloadText,
  formatUnixTime,
  type NeuroartexC2Profile,
  type NeuroartexGeneratedPayload,
} from "@/lib/neuroartex";
import { refreshQueries } from "@/lib/query/client";
import { queryKeys } from "@/lib/query/keys";
import { useQueryErrorToast } from "@/lib/query/use-query-error-toast";

interface ProfileForm {
  id: string;
  name: string;
  protocol: string;
  host: string;
  port: string;
  sleep: string;
  jitter: string;
}

const EMPTY_PROFILE: ProfileForm = {
  id: "",
  name: "",
  protocol: "http",
  host: "",
  port: "8787",
  sleep: "5",
  jitter: "10",
};

export function BeaconSheet({
  adapterName,
  open,
  onOpenChange,
}: {
  adapterName: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const profilesQuery = useQuery({
    queryKey: queryKeys.neuroartexC2Profiles(adapterName),
    queryFn: () => api.neuroartexC2Profiles(adapterName),
    enabled: open && Boolean(adapterName),
  });
  const profiles = profilesQuery.data?.profiles ?? [];
  useQueryErrorToast(profilesQuery, (message) => t("Load failed: {error}", { error: message }));

  const [profileForm, setProfileForm] = React.useState<ProfileForm>(EMPTY_PROFILE);
  const [selectedProfile, setSelectedProfile] = React.useState("");
  const [protocol, setProtocol] = React.useState("http");
  const [host, setHost] = React.useState("");
  const [port, setPort] = React.useState("8787");
  const [osName, setOsName] = React.useState("linux");
  const [arch, setArch] = React.useState("amd64");
  const [generated, setGenerated] = React.useState<NeuroartexGeneratedPayload | null>(null);

  React.useEffect(() => {
    if (!open) return;
    setProfileForm(EMPTY_PROFILE);
    setGenerated(null);
  }, [open]);

  React.useEffect(() => {
    if (!selectedProfile && profiles.length > 0) {
      const preferred = profiles.find((p) => p.name === "default") ?? profiles[0];
      if (preferred) setSelectedProfile(preferred.id);
    }
  }, [profiles, selectedProfile]);

  const selected = React.useMemo(() => profiles.find((p) => p.id === selectedProfile), [profiles, selectedProfile]);

  React.useEffect(() => {
    if (!selected) return;
    setProtocol(selected.protocol || "http");
    setHost(selected.host || "");
    setPort(selected.port ? String(selected.port) : "8787");
  }, [selected]);

  const reload = React.useCallback(() => {
    void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexC2Profiles(adapterName) });
    void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexC2() });
  }, [adapterName, queryClient]);

  const saveProfile = useMutation({
    mutationFn: (form: ProfileForm) =>
      api.neuroartexSaveC2Profile(adapterName, {
        ...(form.id ? { id: form.id } : {}),
        name: form.name.trim(),
        protocol: form.protocol,
        host: form.host.trim(),
        port: Number(form.port) || 0,
        sleep: Number(form.sleep) || 5,
        jitter: Number(form.jitter) || 0,
      }),
    onSuccess: (res) => {
      toast.success(t("Beacon profile saved"));
      setProfileForm(EMPTY_PROFILE);
      setSelectedProfile(res.profile.id);
      reload();
    },
    onError: (e) => toast.error(t("Save failed: {error}", { error: e.message })),
  });

  const deleteProfile = useMutation({
    mutationFn: (id: string) => api.neuroartexDeleteC2Profile(adapterName, id),
    onSuccess: (_, id) => {
      toast.success(t("Beacon profile deleted"));
      if (selectedProfile === id) setSelectedProfile("");
      reload();
    },
    onError: (e) => toast.error(t("Delete failed: {error}", { error: e.message })),
  });

  const generate = useMutation({
    mutationFn: () =>
      api.neuroartexC2Generate(adapterName, {
        profile_id: selectedProfile,
        protocol,
        host: host.trim(),
        port: Number(port) || 0,
        os: osName,
        arch,
      }),
    onSuccess: (res) => {
      setGenerated(res);
      if (res.ok === false || res.error) {
        toast.error(res.error ?? t("Generation failed"));
        return;
      }
      toast.success(t("Beacon generated"));
      void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexC2() });
    },
    onError: (e) => toast.error(t("Generation failed: {error}", { error: e.message })),
  });

  function editProfile(profile: NeuroartexC2Profile) {
    setProfileForm({
      id: profile.id,
      name: profile.name,
      protocol: profile.protocol,
      host: profile.host,
      port: String(profile.port),
      sleep: String(profile.sleep),
      jitter: String(profile.jitter),
    });
  }

  function submitProfile() {
    if (!profileForm.name.trim()) {
      toast.error(t("Please fill in the name"));
      return;
    }
    saveProfile.mutate(profileForm);
  }

  function submitGenerate() {
    if (!host.trim() && !selected?.host) {
      toast.error(t("Host is required"));
      return;
    }
    generate.mutate();
  }

  const profileCount = profilesQuery.isPending ? "…" : String(profiles.length);
  const content = generated?.content ?? "";

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="w-full sm:max-w-2xl" side="right">
        <SheetHeader>
          <SheetTitle>{t("Native beacon")}</SheetTitle>
          <SheetDescription>
            {t("Manage native beacon profiles, generate a real beacon, and deploy it on a target.")}
          </SheetDescription>
        </SheetHeader>
        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 pb-4">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2 font-medium text-sm">
              <KeyRoundIcon className="size-4" />
              {t("Beacon profiles ({count})", { count: profileCount })}
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setProfileForm(EMPTY_PROFILE);
              }}
            >
              <PlusIcon className="size-3.5" />
              {t("New profile")}
            </Button>
          </div>

          {profilesQuery.error ? <p className="text-destructive text-sm">{profilesQuery.error.message}</p> : null}

          <div className="flex flex-col gap-2">
            {profiles.map((profile) => (
              <div
                key={profile.id}
                className={`flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3 ${
                  selectedProfile === profile.id ? "border-primary/60 bg-primary/5" : ""
                }`}
              >
                <button
                  type="button"
                  className="min-w-0 flex-1 text-start"
                  onClick={() => setSelectedProfile(profile.id)}
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium text-sm">{profile.name}</span>
                    {selectedProfile === profile.id ? <Badge variant="secondary">{t("Selected")}</Badge> : null}
                  </div>
                  <div className="mt-1 truncate font-mono text-muted-foreground text-xs">
                    {profile.protocol}://{profile.host || "—"}:{profile.port || "—"} · sleep {profile.sleep}s ±
                    {profile.jitter}% · key {profile.beacon_key}
                  </div>
                  <div className="mt-1 text-muted-foreground text-xs">
                    {t("Updated {time}", { time: formatUnixTime(profile.updated_at) })}
                  </div>
                </button>
                <div className="flex items-center gap-1">
                  <Button variant="outline" size="sm" onClick={() => editProfile(profile)}>
                    {t("Edit")}
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    onClick={() => deleteProfile.mutate(profile.id)}
                    disabled={deleteProfile.isPending}
                    aria-label={t("Delete profile")}
                  >
                    <Trash2Icon className="size-3.5" />
                  </Button>
                </div>
              </div>
            ))}
            {!profilesQuery.isPending && profiles.length === 0 ? (
              <p className="text-muted-foreground text-sm">{t("No beacon profiles yet.")}</p>
            ) : null}
          </div>

          <div className="rounded-lg border p-3">
            <div className="mb-3 flex items-center justify-between gap-2">
              <p className="font-medium text-sm">{profileForm.id ? t("Edit profile") : t("New profile")}</p>
              {profileForm.id ? (
                <Button variant="ghost" size="sm" onClick={() => setProfileForm(EMPTY_PROFILE)}>
                  {t("Cancel")}
                </Button>
              ) : null}
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="np-name">{t("Name")}</Label>
                <Input
                  id="np-name"
                  value={profileForm.name}
                  onChange={(e) => setProfileForm({ ...profileForm, name: e.target.value })}
                  placeholder="default"
                />
              </div>
              <div className="space-y-1">
                <Label htmlFor="np-protocol">{t("Protocol")}</Label>
                <Select
                  value={profileForm.protocol}
                  onValueChange={(value) => setProfileForm({ ...profileForm, protocol: value })}
                >
                  <SelectTrigger id="np-protocol" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="http">http</SelectItem>
                    <SelectItem value="https">https</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="np-host">{t("Host")}</Label>
                <Input
                  id="np-host"
                  value={profileForm.host}
                  onChange={(e) => setProfileForm({ ...profileForm, host: e.target.value })}
                  placeholder="c2.example.com"
                />
              </div>
              <div className="grid grid-cols-3 gap-2">
                <div className="space-y-1">
                  <Label htmlFor="np-port">{t("Port")}</Label>
                  <Input
                    id="np-port"
                    type="number"
                    value={profileForm.port}
                    onChange={(e) => setProfileForm({ ...profileForm, port: e.target.value })}
                  />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="np-sleep">{t("Sleep")}</Label>
                  <Input
                    id="np-sleep"
                    type="number"
                    value={profileForm.sleep}
                    onChange={(e) => setProfileForm({ ...profileForm, sleep: e.target.value })}
                  />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="np-jitter">{t("Jitter %")}</Label>
                  <Input
                    id="np-jitter"
                    type="number"
                    value={profileForm.jitter}
                    onChange={(e) => setProfileForm({ ...profileForm, jitter: e.target.value })}
                  />
                </div>
              </div>
            </div>
            <div className="mt-3 flex justify-end">
              <Button onClick={submitProfile} disabled={saveProfile.isPending}>
                {saveProfile.isPending ? t("Saving…") : t("Save profile")}
              </Button>
            </div>
          </div>

          <div className="rounded-lg border p-3">
            <p className="mb-3 font-medium text-sm">{t("Generate beacon")}</p>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="gen-profile">{t("Profile")}</Label>
                <Select value={selectedProfile} onValueChange={setSelectedProfile}>
                  <SelectTrigger id="gen-profile" className="w-full">
                    <SelectValue placeholder={t("Select profile")} />
                  </SelectTrigger>
                  <SelectContent>
                    {profiles.map((profile) => (
                      <SelectItem key={profile.id} value={profile.id}>
                        {profile.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="gen-protocol">{t("Protocol")}</Label>
                <Select value={protocol} onValueChange={setProtocol}>
                  <SelectTrigger id="gen-protocol" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="http">http</SelectItem>
                    <SelectItem value="https">https</SelectItem>
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="gen-host">{t("Host")}</Label>
                <Input
                  id="gen-host"
                  value={host}
                  onChange={(e) => setHost(e.target.value)}
                  placeholder="c2.example.com"
                />
              </div>
              <div className="grid grid-cols-3 gap-2">
                <div className="space-y-1">
                  <Label htmlFor="gen-port">{t("Port")}</Label>
                  <Input id="gen-port" type="number" value={port} onChange={(e) => setPort(e.target.value)} />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="gen-os">{t("OS")}</Label>
                  <Input id="gen-os" value={osName} onChange={(e) => setOsName(e.target.value)} placeholder="linux" />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="gen-arch">{t("Arch")}</Label>
                  <Input id="gen-arch" value={arch} onChange={(e) => setArch(e.target.value)} placeholder="amd64" />
                </div>
              </div>
            </div>
            <div className="mt-3 flex justify-end">
              <Button onClick={submitGenerate} disabled={generate.isPending}>
                {generate.isPending ? t("Generating…") : t("Generate beacon")}
              </Button>
            </div>
          </div>

          {generated ? (
            <div className="rounded-lg border p-3">
              <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                <div className="min-w-0">
                  <p className="font-medium text-sm">{generated.filename ?? t("Generated beacon")}</p>
                  <p className="truncate text-muted-foreground text-xs">
                    {generated.error
                      ? generated.error
                      : `${generated.protocol ?? protocol}://${generated.host ?? host}:${generated.port ?? port}`}
                  </p>
                </div>
                {content ? (
                  <div className="flex items-center gap-1">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => {
                        void navigator.clipboard?.writeText(content);
                        toast.success(t("Copied"));
                      }}
                    >
                      <CopyIcon className="size-3.5" />
                      {t("Copy")}
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => downloadText(content, generated.filename ?? "artex_beacon.py", "text/x-python")}
                    >
                      <DownloadIcon className="size-3.5" />
                      {t("Download")}
                    </Button>
                  </div>
                ) : null}
              </div>
              {content ? (
                <Textarea
                  readOnly
                  value={content}
                  className="h-56 max-h-56 font-mono text-xs"
                  aria-label={t("Generated beacon content")}
                />
              ) : (
                <pre className="max-h-56 overflow-auto rounded bg-muted p-2 font-mono text-xs">
                  {JSON.stringify(generated, null, 2)}
                </pre>
              )}
            </div>
          ) : null}

          <div className="flex justify-end">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                reload();
              }}
            >
              <RefreshCwIcon className="size-3.5" />
              {t("Refresh")}
            </Button>
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
