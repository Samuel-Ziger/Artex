"use client";

import * as React from "react";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { DownloadIcon, PackageIcon, PlusIcon, RefreshCwIcon, Trash2Icon, UploadIcon } from "lucide-react";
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Textarea } from "@/components/ui/textarea";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import {
  formatBytes,
  formatUnixTime,
  type NeuroartexArsenalArtifact,
  readFileAsBase64,
  splitList,
  triggerBlobDownload,
} from "@/lib/neuroartex";
import { refreshQueries } from "@/lib/query/client";
import { queryKeys } from "@/lib/query/keys";
import { useQueryErrorToast } from "@/lib/query/use-query-error-toast";

const TYPES = ["payload", "implant", "loader", "script", "tool", "wordlist", "config", "other"];
const PLATFORMS = ["multi", "windows", "linux", "macos", "android", "web"];

export default function CustomArsenalPage() {
  const queryClient = useQueryClient();
  const arsenalQuery = useQuery({ queryKey: queryKeys.neuroartexArsenal(), queryFn: api.neuroartexArsenal });
  useQueryErrorToast(arsenalQuery, (message) => t("Load failed: {error}", { error: message }));
  const artifacts = arsenalQuery.data?.artifacts ?? [];

  const [open, setOpen] = React.useState(false);
  const [name, setName] = React.useState("");
  const [type, setType] = React.useState("payload");
  const [platform, setPlatform] = React.useState("multi");
  const [arch, setArch] = React.useState("");
  const [description, setDescription] = React.useState("");
  const [tags, setTags] = React.useState("");
  const [mitre, setMitre] = React.useState("");
  const [source, setSource] = React.useState("upload");
  const [file, setFile] = React.useState<File | null>(null);
  const [deleting, setDeleting] = React.useState<NeuroartexArsenalArtifact | null>(null);

  const reload = React.useCallback(() => {
    void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexArsenal() });
  }, [queryClient]);

  const upload = useMutation({
    mutationFn: async () => {
      if (!file) throw new Error(t("Choose a file to upload"));
      if (file.size > 20 * 1024 * 1024) throw new Error(t("File exceeds the 20 MiB limit"));
      const contentBase64 = await readFileAsBase64(file);
      return api.neuroartexUploadArsenal({
        name: name.trim() || file.name,
        type,
        platform,
        arch: arch.trim(),
        description: description.trim(),
        tags: splitList(tags),
        mitre: splitList(mitre),
        filename: file.name,
        source: source.trim() || "upload",
        content_base64: contentBase64,
      });
    },
    onSuccess: () => {
      toast.success(t("Artifact uploaded"));
      setOpen(false);
      setName("");
      setArch("");
      setDescription("");
      setTags("");
      setMitre("");
      setFile(null);
      reload();
    },
    onError: (e) => toast.error(t("Upload failed: {error}", { error: e.message })),
  });

  const remove = useMutation({
    mutationFn: (id: string) => api.neuroartexDeleteArsenal(id),
    onSuccess: () => {
      toast.success(t("Artifact deleted"));
      setDeleting(null);
      reload();
    },
    onError: (e) => toast.error(t("Delete failed: {error}", { error: e.message })),
  });

  async function downloadArtifact(artifact: NeuroartexArsenalArtifact) {
    try {
      const { blob, filename } = await api.neuroartexDownloadArsenal(artifact.id);
      triggerBlobDownload(blob, artifact.filename || filename);
    } catch (e) {
      toast.error(t("Download failed: {error}", { error: e instanceof Error ? e.message : String(e) }));
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 font-semibold text-xl">
            <PackageIcon className="size-5" />
            {t("Custom Arsenal")}
          </h1>
          <p className="text-muted-foreground text-sm">
            {t("Store your own beacons, loaders, payloads and tools and deploy them from C2 sessions.")}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={reload}>
            <RefreshCwIcon className="size-3.5" />
            {t("Refresh")}
          </Button>
          <Button size="sm" onClick={() => setOpen(true)}>
            <PlusIcon className="size-3.5" />
            {t("Upload artifact")}
          </Button>
        </div>
      </div>

      {arsenalQuery.error ? <p className="text-destructive text-sm">{arsenalQuery.error.message}</p> : null}

      <Card>
        <CardHeader className="pb-3">
          <CardTitle className="flex items-center gap-2 text-base">
            {t("Artifacts")}
            <Badge variant="outline">{artifacts.length}</Badge>
          </CardTitle>
        </CardHeader>
        <CardContent>
          {artifacts.length === 0 && !arsenalQuery.isPending ? (
            <div className="flex flex-col items-center gap-2 py-10 text-center">
              <PackageIcon className="size-8 text-muted-foreground" />
              <p className="font-medium">{t("No custom artifacts yet")}</p>
              <p className="text-muted-foreground text-sm">
                {t("Upload a payload or tool to make it available to the worker and C2 sessions.")}
              </p>
            </div>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("Name")}</TableHead>
                  <TableHead>{t("Type")}</TableHead>
                  <TableHead>{t("Platform")}</TableHead>
                  <TableHead>{t("Size")}</TableHead>
                  <TableHead>{t("SHA-256")}</TableHead>
                  <TableHead>{t("Tags")}</TableHead>
                  <TableHead>{t("Uploaded")}</TableHead>
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {artifacts.map((artifact) => (
                  <TableRow key={artifact.id}>
                    <TableCell>
                      <div className="font-medium">{artifact.name}</div>
                      <div className="max-w-80 truncate text-muted-foreground text-xs">
                        {artifact.description || artifact.filename}
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">{artifact.type}</Badge>
                    </TableCell>
                    <TableCell>
                      {artifact.platform}
                      {artifact.arch ? ` / ${artifact.arch}` : ""}
                    </TableCell>
                    <TableCell>{formatBytes(artifact.size)}</TableCell>
                    <TableCell className="font-mono text-xs" title={artifact.sha256}>
                      {artifact.sha256.slice(0, 12)}…
                    </TableCell>
                    <TableCell>
                      <div className="flex max-w-56 flex-wrap gap-1">
                        {(artifact.tags ?? []).map((tag) => (
                          <Badge key={tag} variant="secondary">
                            {tag}
                          </Badge>
                        ))}
                        {(artifact.mitre ?? []).map((id) => (
                          <Badge key={id} variant="outline">
                            {id}
                          </Badge>
                        ))}
                      </div>
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">
                      {formatUnixTime(artifact.created_at)}
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center gap-1">
                        <Button
                          variant="outline"
                          size="icon-sm"
                          onClick={() => void downloadArtifact(artifact)}
                          aria-label={t("Download")}
                        >
                          <DownloadIcon className="size-3.5" />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onClick={() => setDeleting(artifact)}
                          aria-label={t("Delete")}
                        >
                          <Trash2Icon className="size-3.5" />
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>

      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="w-full sm:max-w-lg" side="right">
          <SheetHeader>
            <SheetTitle>{t("Upload artifact")}</SheetTitle>
            <SheetDescription>
              {t("Artifacts are stored in the backend Custom Arsenal (maximum 20 MiB).")}
            </SheetDescription>
          </SheetHeader>
          <div className="flex flex-col gap-3 overflow-y-auto px-4 pb-4">
            <div className="space-y-1">
              <Label htmlFor="ar-file">{t("File")}</Label>
              <Input id="ar-file" type="file" onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
              {file ? (
                <p className="text-muted-foreground text-xs">
                  {file.name} · {formatBytes(file.size)}
                </p>
              ) : null}
            </div>
            <div className="space-y-1">
              <Label htmlFor="ar-name">{t("Name")}</Label>
              <Input
                id="ar-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={file?.name ?? "my-beacon.exe"}
              />
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="ar-type">{t("Type")}</Label>
                <Select value={type} onValueChange={setType}>
                  <SelectTrigger id="ar-type" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {TYPES.map((value) => (
                      <SelectItem key={value} value={value}>
                        {value}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="ar-platform">{t("Platform")}</Label>
                <Select value={platform} onValueChange={setPlatform}>
                  <SelectTrigger id="ar-platform" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {PLATFORMS.map((value) => (
                      <SelectItem key={value} value={value}>
                        {value}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <div className="space-y-1">
                <Label htmlFor="ar-arch">{t("Arch")}</Label>
                <Input id="ar-arch" value={arch} onChange={(e) => setArch(e.target.value)} placeholder="x64" />
              </div>
              <div className="space-y-1">
                <Label htmlFor="ar-source">{t("Source")}</Label>
                <Input id="ar-source" value={source} onChange={(e) => setSource(e.target.value)} />
              </div>
            </div>
            <div className="space-y-1">
              <Label htmlFor="ar-desc">{t("Description")}</Label>
              <Textarea
                id="ar-desc"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder={t("What this artifact does")}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="ar-tags">{t("Tags (comma separated)")}</Label>
              <Input
                id="ar-tags"
                value={tags}
                onChange={(e) => setTags(e.target.value)}
                placeholder="c2, beacon, custom"
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="ar-mitre">{t("MITRE IDs (comma separated)")}</Label>
              <Input id="ar-mitre" value={mitre} onChange={(e) => setMitre(e.target.value)} placeholder="T1071.001" />
            </div>
            <div className="mt-2 flex justify-end gap-2">
              <Button variant="outline" onClick={() => setOpen(false)}>
                {t("Cancel")}
              </Button>
              <Button onClick={() => upload.mutate()} disabled={upload.isPending || !file}>
                <UploadIcon className="size-3.5" />
                {upload.isPending ? t("Uploading…") : t("Upload")}
              </Button>
            </div>
          </div>
        </SheetContent>
      </Sheet>

      <AlertDialog open={deleting !== null} onOpenChange={(isOpen) => !isOpen && setDeleting(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t("Delete artifact?")}</AlertDialogTitle>
            <AlertDialogDescription>
              {t("This permanently removes {name} from the Custom Arsenal.", { name: deleting?.name ?? "" })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t("Cancel")}</AlertDialogCancel>
            <AlertDialogAction onClick={() => deleting && remove.mutate(deleting.id)} disabled={remove.isPending}>
              {t("Delete")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
