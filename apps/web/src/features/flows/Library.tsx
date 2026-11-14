import { FlowErrorNotice as ErrorNotice } from "./Notice";
import { useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  FileCode2,
  Folder,
  Plus,
  Upload,
  ArrowUp,
  Download,
  Check,
  Search,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { useNavigate, projectFromURL } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import {
  Select,
  SelectContent,
  SelectTrigger,
  SelectValue,
  SelectItem,
} from "@keel/ui/components/select";
import { Collection } from "../admin/common";
import { WBHeader, type WorkbenchProps } from "./Workbench";
import { CodeEditor } from "./CodeEditor";
export type SelectedFile = {
  path: string;
  revision: number;
  file_ref: string;
  content: string;
  etag: string;
  sha256?: string;
  source?: string;
};
function base64(value: string) {
  const b = new TextEncoder().encode(value);
  let binary = "";
  b.forEach((c) => {
    binary += String.fromCharCode(c);
  });
  return btoa(binary);
}
export async function readNamespaceFile(
  project: string,
  path: string,
  revision: number,
  signal?: AbortSignal,
): Promise<SelectedFile> {
  const result = await api.GET("/flows/workbench/namespace-files/content", {
    signal,
    params: { header: { "X-Project-ID": project }, query: { path, revision } },
    parseAs: "text",
  });
  const content = unwrap(result);
  return {
    path,
    revision,
    content: String(content),
    file_ref: result.response.headers.get("X-File-Ref") || "",
    etag: (result.response.headers.get("ETag") || "").replaceAll('"', ""),
    sha256: result.response.headers.get("X-File-SHA256") || undefined,
    source: result.response.headers.get("X-File-Origin") || undefined,
  };
}
function FileBrowser({
  onPick,
  canEdit = false,
}: {
  onPick?: (file: SelectedFile) => void;
  canEdit?: boolean;
}) {
  const { t } = useTranslation();
  const project = projectFromURL()!;
  const [directory, setDirectory] = useState("/");
  const [cursor, setCursor] = useState<string>();
  const [selected, setSelected] = useState<string>();
  const [revision, setRevision] = useState<number>();
  const [draft, setDraft] = useState<string>();
  const [newFile, setNewFile] = useState(false);
  const [name, setName] = useState("script.sh");
  const files = useQuery({
    queryKey: ["flows-wb", project, "files", directory, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/namespace-files", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { path: directory, limit: 40, cursor },
          },
        }),
      ),
  });
  const revisions = useQuery({
    queryKey: ["flows-wb", project, "file-revisions", selected],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/namespace-files/revisions", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { path: selected!, limit: 200 },
          },
        }),
      ),
    enabled: !!selected,
  });
  const current = revision ?? revisions.data?.items[0]?.revision;
  const file = useQuery({
    queryKey: ["flows-wb", project, "file-content", selected, current],
    queryFn: ({ signal }) =>
      readNamespaceFile(project, selected!, current!, signal),
    enabled: !!selected && !!current,
  });
  const save = useMutation({
    mutationFn: async ({
      path,
      content,
      etag,
    }: {
      path: string;
      content: string;
      etag: string | null;
    }) =>
      unwrap(
        await api.PUT("/flows/workbench/namespace-files", {
          params: {
            header: {
              "X-Project-ID": project,
              "X-CSRF-Token": "",
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            path,
            content_base64: base64(content),
            directory: false,
            expected_etag: etag,
          },
        }),
      ),
    onSuccess: (v) => {
      toast.success(t("wb.savedToast"));
      setNewFile(false);
      setSelected(v.path);
      setRevision(v.revision || undefined);
      setDraft(undefined);
      void files.refetch();
      void revisions.refetch();
    },
  });
  const upload = async (file: File) => {
    const bytes = new Uint8Array(await file.arrayBuffer());
    let binary = "";
    bytes.forEach((b) => {
      binary += String.fromCharCode(b);
    });
    const result = await api.PUT("/flows/workbench/namespace-files", {
      params: {
        header: {
          "X-Project-ID": project,
          "X-CSRF-Token": "",
          "Idempotency-Key": crypto.randomUUID(),
        },
      },
      body: {
        path: directory.replace(/\/$/, "") + "/" + file.name,
        directory: false,
        content_base64: btoa(binary),
        expected_etag: null,
      },
    });
    unwrap(result);
    void files.refetch();
  };
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          variant="outline"
          size="icon"
          aria-label={t("wb.back")}
          disabled={directory === "/"}
          onClick={() => {
            setDirectory(directory.split("/").slice(0, -1).join("/") || "/");
            setCursor(undefined);
          }}
        >
          <ArrowUp className="size-4" />
        </Button>
        <span className="flex-1 font-mono text-sm">{directory}</span>
        {canEdit && (
          <>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setNewFile(true);
                setSelected(undefined);
                setDraft("");
              }}
            >
              <Plus className="size-4" />
              {t("wb.newFile")}
            </Button>
            <Button variant="outline" size="sm" asChild>
              <label>
                <Upload className="size-4" />
                {t("wb.upload")}
                <input
                  aria-label={t("wb.upload")}
                  className="sr-only"
                  type="file"
                  onChange={(e) => {
                    const file = e.target.files?.[0];
                    if (file)
                      void upload(file).catch((e) => toast.error(e.message));
                    e.target.value = "";
                  }}
                />
              </label>
            </Button>
          </>
        )}
      </div>
      <div className="grid min-h-80 gap-5 xl:grid-cols-[minmax(260px,1fr)_minmax(0,1.6fr)]">
        <div>
          <Collection
            query={files}
            columns={[
              {
                accessorKey: "path",
                header: t("wb.name"),
                cell: ({ row }) => (
                  <button
                    className={
                      "flex w-full items-center gap-2 py-2 text-left text-sm hover:text-primary " +
                      (selected === row.original.path
                        ? "font-semibold text-primary"
                        : "")
                    }
                    onClick={() => {
                      if (row.original.directory) {
                        setDirectory(row.original.path);
                        setCursor(undefined);
                      } else {
                        setSelected(row.original.path);
                        setRevision(undefined);
                        setDraft(undefined);
                        setNewFile(false);
                      }
                    }}
                  >
                    {row.original.directory ? (
                      <Folder className="size-4 text-muted-foreground" />
                    ) : (
                      <FileCode2 className="size-4 text-primary" />
                    )}
                    {row.original.path.split("/").pop()}
                  </button>
                ),
              },
              {
                accessorKey: "size_bytes",
                header: t("wb.bytes"),
                cell: ({ row }) => (
                  <span className="font-mono text-xs">
                    {row.original.size_bytes ?? "—"}
                  </span>
                ),
              },
            ]}
          />
          <div className="mt-3 flex justify-end gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={!cursor}
              onClick={() => setCursor(undefined)}
            >
              {t("p1.first")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!files.data?.has_more}
              onClick={() => setCursor(files.data?.next_cursor || undefined)}
            >
              {t("wb.next")}
            </Button>
          </div>
        </div>
        <div className="min-w-0 overflow-hidden rounded-lg border bg-surface">
          {selected || newFile ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
                {newFile ? (
                  <Input
                    aria-label={t("wb.filePath")}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    className="max-w-xs"
                  />
                ) : (
                  <span className="truncate font-mono text-xs">{selected}</span>
                )}
                {current && !newFile && (
                  <Select
                    value={String(current)}
                    onValueChange={(v) => {
                      setRevision(Number(v));
                      setDraft(undefined);
                    }}
                  >
                    <SelectTrigger
                      className="h-8 w-28"
                      aria-label={t("wb.fileRevision")}
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {revisions.data?.items.map((v) => (
                        <SelectItem key={v.revision} value={String(v.revision)}>
                          r{v.revision}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </div>
              <ErrorNotice
                error={file.error || revisions.error || save.error}
              />
              <div className="h-80">
                <CodeEditor
                  language={
                    (selected || name).endsWith(".py") ? "python" : "shell"
                  }
                  value={draft ?? file.data?.content ?? ""}
                  path={`keel://${project}/files/${encodeURIComponent(selected || name)}?revision=${current || "new"}`}
                  onChange={(v) => setDraft(v || "")}
                  options={{ readOnly: !canEdit }}
                />
              </div>
              {file.data?.sha256 && (
                <div className="border-t px-3 py-2 text-xs text-muted-foreground">
                  <span title={file.data.sha256} className="font-mono">
                    SHA256 {file.data.sha256.slice(0, 16)}…
                  </span>
                  {file.data.source && (
                    <span className="ml-3">{file.data.source}</span>
                  )}
                </div>
              )}
              <div className="flex flex-wrap justify-end gap-2 border-t px-3 py-3">
                {file.data && (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => {
                      const url = URL.createObjectURL(
                        new Blob([file.data.content]),
                      );
                      const a = document.createElement("a");
                      a.href = url;
                      a.download = selected!.split("/").pop()!;
                      a.click();
                      URL.revokeObjectURL(url);
                    }}
                  >
                    <Download className="size-4" />
                    {t("wb.download")}
                  </Button>
                )}
                {canEdit && (draft !== undefined || newFile) && (
                  <Button
                    size="sm"
                    disabled={save.isPending}
                    onClick={() =>
                      save.mutate({
                        path: newFile
                          ? directory.replace(/\/$/, "") + "/" + name
                          : selected!,
                        content: draft ?? file.data?.content ?? "",
                        etag: newFile ? null : (file.data?.etag ?? null),
                      })
                    }
                  >
                    {t("wb.saveFile")}
                  </Button>
                )}
                {onPick && file.data && (
                  <Button size="sm" onClick={() => onPick(file.data!)}>
                    <Check className="size-4" />
                    {t("wb.useFile")}
                  </Button>
                )}
              </div>
            </>
          ) : (
            <div className="flex h-full min-h-80 items-center justify-center text-sm text-muted-foreground">
              {t("wb.chooseFile")}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
export function FileRevisionPicker({
  open,
  onClose,
  onPick,
}: {
  open: boolean;
  onClose: () => void;
  onPick: (file: SelectedFile) => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
    >
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-5xl">
        <DialogHeader>
          <DialogTitle>{t("wb.chooseFile")}</DialogTitle>
          <DialogDescription>{t("wb.useFile")}</DialogDescription>
        </DialogHeader>
        <FileBrowser
          onPick={(file) => {
            onPick(file);
            onClose();
          }}
        />
      </DialogContent>
    </Dialog>
  );
}
export function FlowLibrary({ can }: WorkbenchProps) {
  const { t } = useTranslation();
  const project = projectFromURL()!;
  const navigate = useNavigate();
  const [tab, setTab] = useState("files");
  const [q, setQ] = useState("");
  const [cursor, setCursor] = useState<string>();
  const plugins = useQuery({
    queryKey: ["flows-wb", project, "plugins", q, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/plugins", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { q, limit: 40, cursor },
          },
        }),
      ),
    enabled: tab === "plugins",
  });
  const templates = useQuery({
    queryKey: ["flows-wb", project, "templates", q, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/blueprints", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { q, limit: 24, cursor },
          },
        }),
      ),
    enabled: tab === "templates",
  });
  const apply = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.GET("/flows/workbench/blueprints/{blueprint_id}", {
          params: {
            header: { "X-Project-ID": project },
            path: { blueprint_id: id },
          },
        }),
      ),
    onSuccess: (v) => {
      sessionStorage.setItem("flows-template:" + project, v.source);
      navigate("/flows/studio/new");
    },
  });
  return (
    <>
      <WBHeader title={t("wb.library")} />
      <Tabs
        value={tab}
        onValueChange={(v) => {
          setTab(v);
          setCursor(undefined);
          setQ("");
        }}
      >
        <TabsList className="mb-5">
          <TabsTrigger value="files">{t("wb.scriptsFiles")}</TabsTrigger>
          <TabsTrigger value="plugins">{t("wb.plugins")}</TabsTrigger>
          <TabsTrigger value="templates">{t("wb.templates")}</TabsTrigger>
        </TabsList>
      </Tabs>
      {tab === "files" ? (
        <FileBrowser canEdit={can("flows.manage")} />
      ) : (
        <>
          <div className="relative mb-4 max-w-sm">
            <Search className="absolute left-3 top-3 size-4 text-muted-foreground" />
            <Input
              className="pl-9"
              aria-label={t("p1.search")}
              placeholder={t("p1.search")}
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setCursor(undefined);
              }}
            />
          </div>
          <ErrorNotice error={apply.error} />
          {tab === "plugins" ? (
            <Collection
              query={plugins}
              columns={[
                {
                  accessorKey: "type",
                  header: t("wb.plugin"),
                  cell: ({ row }) => (
                    <div className="py-2">
                      <div className="font-mono text-xs">
                        {row.original.type}
                      </div>
                      <div className="mt-1 text-xs text-muted-foreground">
                        {row.original.title}
                      </div>
                    </div>
                  ),
                },
                {
                  accessorKey: "version",
                  header: t("wb.revision"),
                  cell: ({ row }) => (
                    <Badge variant="outline">
                      {row.original.version || "core"}
                    </Badge>
                  ),
                },
                { accessorKey: "kind", header: t("wb.task") },
              ]}
            />
          ) : (
            <Collection
              query={templates}
              columns={[
                {
                  accessorKey: "title",
                  header: t("wb.name"),
                  cell: ({ row }) => (
                    <div className="max-w-2xl py-2">
                      <div className="font-medium">{row.original.title}</div>
                      <p className="mt-1 line-clamp-2 text-xs text-muted-foreground">
                        {row.original.description}
                      </p>
                    </div>
                  ),
                },
                {
                  id: "apply",
                  header: "",
                  cell: ({ row }) =>
                    can("flows.manage") ? (
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => apply.mutate(row.original.blueprint_id)}
                        disabled={apply.isPending}
                      >
                        {t("wb.apply")}
                      </Button>
                    ) : null,
                },
              ]}
            />
          )}
          <div className="mt-4 flex justify-end gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => setCursor(undefined)}
              disabled={!cursor}
            >
              {t("p1.first")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={
                !(tab === "plugins" ? plugins.data : templates.data)?.has_more
              }
              onClick={() =>
                setCursor(
                  (tab === "plugins" ? plugins.data : templates.data)
                    ?.next_cursor || undefined,
                )
              }
            >
              {t("wb.next")}
            </Button>
          </div>
        </>
      )}
    </>
  );
}
