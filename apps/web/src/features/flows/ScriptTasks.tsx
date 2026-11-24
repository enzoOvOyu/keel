import { useRef, useState } from "react";
import { keepPreviousData, useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowLeft,
  ArrowUpRight,
  GitBranch,
  Network,
  Plus,
  Play,
  RefreshCw,
  Search,
  Server,
  Trash2,
  Upload,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Badge } from "@keel/ui/components/badge";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@keel/ui/components/popover";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Table,
  TableHeader,
  TableRow,
  TableHead,
  TableBody,
  TableCell,
} from "@keel/ui/components/table";
import {
  Link,
  useLocation,
  useNavigate,
  useSearchParams,
  projectFromURL,
} from "@/routing";
import { useEngineering } from "../project/context";
import { DateValue, Field } from "../admin/common";
import { FlowErrorNotice } from "./Notice";
import { WBHeader } from "./Workbench";
import { ScriptTaskRecord } from "./ScriptTaskRecord";
import { isActiveState, NativeState } from "./ExecutionState";
import { CodeEditor } from "./CodeEditor";
import { FileRevisionPicker, type SelectedFile } from "./Library";
import "./scriptTasksI18n";
import "./lifecycleI18n";
type Submit = components["schemas"]["ScriptBatchSubmit"];
type Asset = components["schemas"]["CmdbAsset"];
type Summary = components["schemas"]["ScriptBatchSummary"];
const sourceIcons = { flows: GitBranch, fabric: Network, provision: Server };

function TaskSource({ source }: { source: Summary["caller_module"] }) {
  const { t } = useTranslation();
  const Icon = sourceIcons[source];
  return (
    <Badge variant="secondary" className="gap-1.5 whitespace-nowrap">
      <Icon className="size-3.5" aria-hidden />
      {t("scripts.origin." + source)}
    </Badge>
  );
}

function TaskStatus({ summary }: { summary: Summary }) {
  const { t } = useTranslation();
  const status = summary.runtime?.status;
  const tone =
    summary.dispatch_state === "failed" || status === "failed"
      ? "border-destructive/20 text-destructive"
      : status === "success"
        ? "border-success/20 text-success"
        : status === "warning"
          ? "border-warning/20 text-warning"
          : status === "running"
            ? "border-primary/20 text-primary"
            : "text-muted-foreground";
  return (
    <Badge variant="outline" className={tone}>
      {summary.dispatch_state === "dispatched"
        ? t("batch.status." + (status || "unknown"))
        : t("scripts.dispatchState." + summary.dispatch_state)}
    </Badge>
  );
}
export function ScriptTasksWorkspace() {
  const { t } = useTranslation(),
    engineering = useEngineering(),
    project = projectFromURL()!,
    { pathname } = useLocation();
  const [scope] = useSearchParams();
  const id = pathname.match(/^\/flows\/jobs\/([^/]+)$/)?.[1];
  const can = (p: string) => !!engineering.data?.permissions.includes(p);
  if (engineering.isPending) return <p>{t("lc.loading")}</p>;
  if (engineering.error) return <FlowErrorNotice error={engineering.error} />;
  if (!can("autojobs.execution.read"))
    return <p role="alert">{t("flows.denied")}</p>;
  return id ? (
    <ScriptBatchDetail
      key={project + id + (scope.get("deployment_id") || "")}
      project={project}
      id={id}
      canAnalyze={can("flows.manage")}
    />
  ) : (
    <ScriptBatchList
      key={project}
      project={project}
      canLaunch={can("autojobs.execution.launch")}
    />
  );
}
function ScriptBatchList({
  project,
  canLaunch,
}: {
  project: string;
  canLaunch: boolean;
}) {
  const { t } = useTranslation();
  const launchButton = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false),
    [search, setSearch] = useState(""),
    [q, setQ] = useState(""),
    [cursor, setCursor] = useState<string>();
  const batches = useQuery({
    queryKey: ["script-batches", project, q, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/script-batches", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { q: q || undefined, cursor, limit: 25 },
          },
        }),
      ),
    refetchInterval: 10000,
    refetchIntervalInBackground: false,
    retry: false,
  });
  return (
    <div className="space-y-5">
      <WBHeader title={t("flows.jobs")}>
        <Button
          ref={launchButton}
          disabled={!canLaunch}
          onClick={() => setOpen(true)}
        >
          <Plus className="size-4" />
          {t("scripts.new")}
        </Button>
      </WBHeader>
      <form
        className="flex items-center gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setQ(search);
          setCursor(undefined);
        }}
      >
        <div className="relative min-w-0 w-full max-w-sm">
          <Search
            className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
            aria-hidden
          />
          <Input
            className="pl-9"
            aria-label={t("scripts.search")}
            placeholder={t("scripts.search")}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
        <Button variant="outline">{t("p1.searchAction")}</Button>
      </form>
      <FlowErrorNotice
        error={batches.error}
        retry={() => void batches.refetch()}
      />
      {batches.isPending ? (
        <Skeleton className="h-40 rounded-xl" aria-label={t("lc.loading")} />
      ) : batches.data?.items.length ? (
        <div className="overflow-hidden rounded-xl border bg-surface">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-2/5">{t("scripts.taskName")}</TableHead>
                <TableHead>{t("scripts.caller")}</TableHead>
                <TableHead>{t("scripts.runtimeState")}</TableHead>
                <TableHead>{t("scripts.completion")}</TableHead>
                <TableHead>{t("scripts.submitted")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {batches.data.items.map((row) => (
                <TableRow key={row.batch_id}>
                  <TableCell className="py-3">
                    <Link
                      className="group/link inline-flex items-center gap-2 rounded-sm font-medium text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      to={"/flows/jobs/" + row.batch_id}
                    >
                      {row.name}
                      <ArrowUpRight
                        className="size-3.5 shrink-0 text-muted-foreground group-hover/link:text-primary"
                        aria-hidden
                      />
                    </Link>
                  </TableCell>
                  <TableCell>
                    <TaskSource source={row.caller_module} />
                  </TableCell>
                  <TableCell>
                    <TaskStatus summary={row} />
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {row.runtime ? (
                      <div className="flex items-center gap-2">
                        <span>
                          {row.runtime.completed_count}/{row.target_count}
                        </span>
                        {row.runtime.failed_count > 0 && (
                          <span className="text-xs text-destructive">
                            {t("scripts.failedCount", {
                              count: row.runtime.failed_count,
                            })}
                          </span>
                        )}
                      </div>
                    ) : (
                      <span className="text-muted-foreground">
                        {t("scripts.targetTotal", { count: row.target_count })}
                      </span>
                    )}
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    <DateValue value={row.submitted_at} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        !batches.error && (
          <div className="rounded-lg border bg-surface px-6 py-14 text-center">
            <p className="font-medium">
              {t(q ? "scripts.noMatches" : "scripts.empty")}
            </p>
            {!q && canLaunch && (
              <p className="mt-2 text-sm text-muted-foreground">
                {t("scripts.emptyHelp")}
              </p>
            )}
          </div>
        )
      )}
      {(cursor || batches.data?.has_more) && (
        <div className="flex justify-end gap-2">
          <Button
            size="sm"
            variant="ghost"
            disabled={!cursor}
            onClick={() => setCursor(undefined)}
          >
            {t("p1.first")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!batches.data?.has_more}
            onClick={() => setCursor(batches.data?.next_cursor || undefined)}
          >
            {t("wb.next")}
          </Button>
        </div>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          className="max-h-[92vh] overflow-y-auto sm:max-w-6xl"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            launchButton.current?.focus();
          }}
        >
          <DialogHeader>
            <DialogTitle>{t("scripts.new")}</DialogTitle>
            <DialogDescription>{t("scripts.submitHelp")}</DialogDescription>
          </DialogHeader>
          {open && <ScriptBatchForm project={project} />}
        </DialogContent>
      </Dialog>
    </div>
  );
}
function ScriptBatchForm({ project }: { project: string }) {
  const { t } = useTranslation(),
    navigate = useNavigate();
  const [name, setName] = useState(""),
    [language, setLanguage] = useState<"shell" | "python">("shell"),
    [content, setContent] = useState(""),
    [file, setFile] = useState<SelectedFile>(),
    [picker, setPicker] = useState(false),
    [profile, setProfile] = useState(""),
    [username, setUsername] = useState(""),
    [targets, setTargets] = useState<
      Record<
        string,
        { label: string; host: string; port: number; username: string }
      >
    >({}),
    [search, setSearch] = useState(""),
    [cursor, setCursor] = useState<string>(),
    [params, setParams] = useState<{ key: string; value: string }[]>([]),
    [args, setArgs] = useState(""),
    [concurrency, setConcurrency] = useState(10),
    [timeout, setTimeoutValue] = useState(600),
    [error, setError] = useState<string>();
  const attempt = useRef<{ body: string; key: string } | undefined>(undefined);
  const options = useQuery({
    queryKey: ["script-batches", project, "options"],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": project } },
        }),
      ),
    retry: false,
  });
  const assets = useQuery({
    queryKey: ["script-batches", project, "assets", search, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          signal,
          params: { query: { q: search || undefined, cursor, limit: 10 } },
        }),
      ),
    retry: false,
  });
  const credential =
    profile ||
    (options.data?.profiles.length === 1
      ? options.data.profiles[0].credential_ref
      : "");
  const submit = useMutation({
    mutationFn: async (body: Submit) => {
      const fingerprint = JSON.stringify(body);
      if (attempt.current?.body !== fingerprint)
        attempt.current = { body: fingerprint, key: crypto.randomUUID() };
      return unwrap(
        await api.POST("/flows/script-batches", {
          params: {
            header: {
              "X-Project-ID": project,
              "Idempotency-Key": attempt.current.key,
              "X-CSRF-Token": "",
            },
          },
          body,
        }),
      );
    },
    onSuccess: (row) => navigate("/flows/jobs/" + row.batch_id),
  });
  const execute = () => {
    setError(undefined);
    const selected = Object.entries(targets);
    const env: Record<string, string> = {};
    if (
      !name.trim() ||
      (!file && !content.trim()) ||
      !credential ||
      !selected.length
    ) {
      setError(t("scripts.required"));
      return;
    }
    if (
      params.some(
        (p) =>
          !p.key ||
          !/^[A-Za-z_][A-Za-z0-9_]*$/.test(p.key) ||
          p.key.startsWith("KEEL_"),
      ) ||
      new Set(params.map((p) => p.key)).size !== params.length
    ) {
      setError(t("scripts.badParameter"));
      return;
    }
    for (const p of params) env[p.key] = p.value;
    if (
      selected.some(
        ([, v]) => !v.host.trim() || !(v.username || username).trim(),
      )
    ) {
      setError(t("scripts.connectionsRequired"));
      return;
    }
    submit.mutate({
      name: name.trim(),
      credential_ref: credential,
      script: file
        ? { language, file_ref: file.file_ref }
        : { language, content },
      targets: selected.map(([asset_id, v]) => ({
        asset_id,
        host: v.host.trim(),
        port: v.port,
        username: (v.username || username).trim(),
      })),
      parameters: env,
      arguments: args ? args.split("\n") : [],
      concurrency,
      timeout_seconds: timeout,
    });
  };
  const choose = (asset: Asset, checked: boolean) =>
    setTargets((old) => {
      const next = { ...old };
      if (checked)
        next[asset.asset_id] = {
          label: asset.display_name,
          host: "",
          port: 22,
          username: "",
        };
      else delete next[asset.asset_id];
      return next;
    });
  const upload = async (file: File) => {
    if (file.size > 262144) {
      setError(t("scripts.sizeLimit"));
      return;
    }
    setFile(undefined);
    setContent(await file.text());
    if (file.name.endsWith(".py")) setLanguage("python");
    if (!name) setName(file.name);
  };
  return (
    <form
      className="space-y-6"
      onSubmit={(e) => {
        e.preventDefault();
        execute();
      }}
    >
      <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_320px]">
        <div className="space-y-4">
          <Field label={t("scripts.name")}>
            <Input
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={120}
              required
            />
          </Field>
          <div className="flex flex-wrap items-center gap-2">
            <Select
              value={language}
              onValueChange={(v) => setLanguage(v as "shell" | "python")}
            >
              <SelectTrigger
                className="w-32"
                aria-label={t("scripts.language")}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="shell">Shell</SelectItem>
                <SelectItem value="python">Python</SelectItem>
              </SelectContent>
            </Select>
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => setPicker(true)}
            >
              {t("scripts.pickFile")}
            </Button>
            <label className="cursor-pointer text-xs text-primary">
              <span className="inline-flex items-center gap-1">
                <Upload className="size-3.5" />
                {t("scripts.upload")}
              </span>
              <input
                className="sr-only"
                type="file"
                accept=".sh,.bash,.py,.txt"
                aria-label={t("scripts.upload")}
                onChange={(e) => {
                  if (e.target.files?.[0]) void upload(e.target.files[0]);
                }}
              />
            </label>
            {file && (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => {
                  setContent(file.content || "");
                  setFile(undefined);
                }}
              >
                {t("scripts.inline")}
              </Button>
            )}
          </div>
          {file ? (
            <div className="rounded-md border bg-muted/30 p-4">
              <p className="text-sm font-medium">
                {file.path} · r{file.revision}
              </p>
              <p className="mt-2 break-all font-mono text-xs text-muted-foreground">
                SHA256 {file.sha256}
              </p>
              <p className="mt-2 text-xs text-muted-foreground">
                {t("scripts.fixedFile")}
              </p>
            </div>
          ) : (
            <div
              className="h-64 overflow-hidden rounded-md border"
              data-testid="batch-script-editor"
            >
              <CodeEditor
                language={language === "shell" ? "shell" : "python"}
                value={content}
                onChange={(v) => setContent(v || "")}
                options={{
                  ariaLabel: t("scripts.script"),
                  minimap: { enabled: false },
                }}
              />
            </div>
          )}
          <p className="text-xs text-muted-foreground">
            {t("scripts.scriptHelp")}
          </p>
        </div>
        <div className="space-y-4 rounded-lg border bg-muted/20 p-4">
          <Field
            label={t("scripts.credential")}
            help={t("scripts.credentialHelp")}
          >
            <Select value={credential} onValueChange={setProfile}>
              <SelectTrigger aria-label={t("scripts.credential")}>
                <SelectValue placeholder={t("scripts.choose")} />
              </SelectTrigger>
              <SelectContent>
                {options.data?.profiles.map((v) => (
                  <SelectItem value={v.credential_ref} key={v.credential_ref}>
                    {v.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          {options.data?.profiles.length === 0 && (
            <p className="text-sm text-warning" role="alert">
              {t("scripts.noCredential")}
            </p>
          )}
          <FlowErrorNotice error={options.error} />
          <Field label={t("scripts.username")} help={t("scripts.usernameHelp")}>
            <Input
              autoComplete="off"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder="SSH username"
            />
          </Field>
          <Field
            label={t("scripts.concurrency")}
            help={t("scripts.concurrencyHelp")}
          >
            <Input
              type="number"
              min={1}
              max={50}
              value={concurrency}
              onChange={(e) => setConcurrency(Number(e.target.value))}
            />
          </Field>
          <Field label={t("scripts.timeout")} help={t("scripts.timeoutHelp")}>
            <Input
              type="number"
              min={10}
              max={86400}
              value={timeout}
              onChange={(e) => setTimeoutValue(Number(e.target.value))}
            />
          </Field>
        </div>
      </div>
      <section className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h3 className="text-sm font-semibold">
            {t("scripts.targets")} · {Object.keys(targets).length}
          </h3>
          <Input
            className="max-w-xs"
            aria-label={t("scripts.findNode")}
            placeholder={t("scripts.findNode")}
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setCursor(undefined);
            }}
          />
        </div>
        <p className="text-xs text-muted-foreground">
          {t("scripts.targetHelp")}
        </p>
        <FlowErrorNotice error={assets.error} />
        <div className="max-h-64 overflow-y-auto rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-10" />
                <TableHead>{t("scripts.device")}</TableHead>
                <TableHead>{t("scripts.type")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {assets.data?.items.map((asset) => (
                <TableRow key={asset.asset_id}>
                  <TableCell>
                    <Checkbox
                      aria-label={asset.display_name}
                      checked={!!targets[asset.asset_id]}
                      onCheckedChange={(v) => choose(asset, v === true)}
                    />
                  </TableCell>
                  <TableCell>{asset.display_name}</TableCell>
                  <TableCell className="text-xs text-muted-foreground">
                    {asset.asset_type}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {assets.isPending && <p className="p-3 text-xs">{t("lc.loading")}</p>}
          {assets.data?.items.length === 0 && (
            <p className="p-4 text-sm text-muted-foreground">
              {t("scripts.noTargets")}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-2">
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={!cursor}
            onClick={() => setCursor(undefined)}
          >
            {t("p1.first")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={!assets.data?.has_more}
            onClick={() => setCursor(assets.data?.next_cursor || undefined)}
          >
            {t("wb.next")}
          </Button>
        </div>
        {Object.keys(targets).length > 0 && (
          <div className="overflow-auto rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("scripts.selected")}</TableHead>
                  <TableHead>{t("scripts.host")}</TableHead>
                  <TableHead className="w-24">{t("scripts.port")}</TableHead>
                  <TableHead>{t("scripts.overrideUser")}</TableHead>
                  <TableHead />
                </TableRow>
              </TableHeader>
              <TableBody>
                {Object.entries(targets).map(([id, node]) => (
                  <TableRow key={id}>
                    <TableCell>{node.label}</TableCell>
                    <TableCell>
                      <Input
                        aria-label={t("scripts.host") + " " + node.label}
                        value={node.host}
                        onChange={(e) =>
                          setTargets((old) => ({
                            ...old,
                            [id]: { ...old[id], host: e.target.value },
                          }))
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <Input
                        aria-label={t("scripts.port") + " " + node.label}
                        type="number"
                        min={1}
                        max={65535}
                        value={node.port}
                        onChange={(e) =>
                          setTargets((old) => ({
                            ...old,
                            [id]: { ...old[id], port: Number(e.target.value) },
                          }))
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <Input
                        aria-label={
                          t("scripts.overrideUser") + " " + node.label
                        }
                        placeholder={username}
                        value={node.username}
                        onChange={(e) =>
                          setTargets((old) => ({
                            ...old,
                            [id]: { ...old[id], username: e.target.value },
                          }))
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        aria-label={t("scripts.remove") + " " + node.label}
                        onClick={() =>
                          setTargets((old) => {
                            const v = { ...old };
                            delete v[id];
                            return v;
                          })
                        }
                      >
                        <Trash2 className="size-4" />
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </section>
      <details className="rounded-md border p-4">
        <summary className="cursor-pointer text-sm font-medium">
          {t("scripts.parameters")}
        </summary>
        <p className="my-3 text-xs text-muted-foreground">
          {t("scripts.parametersHelp")}
        </p>
        {params.map((p, i) => (
          <div className="mb-2 flex gap-2" key={i}>
            <Input
              aria-label={t("scripts.paramName") + " " + (i + 1)}
              placeholder="NAME"
              value={p.key}
              onChange={(e) =>
                setParams((old) =>
                  old.map((v, j) =>
                    j === i ? { ...v, key: e.target.value } : v,
                  ),
                )
              }
            />
            <Input
              aria-label={t("scripts.paramValue") + " " + (i + 1)}
              value={p.value}
              onChange={(e) =>
                setParams((old) =>
                  old.map((v, j) =>
                    j === i ? { ...v, value: e.target.value } : v,
                  ),
                )
              }
            />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t("scripts.removeParameter") + " " + (i + 1)}
              onClick={() => setParams((old) => old.filter((_, j) => j !== i))}
            >
              <Trash2 className="size-4" />
            </Button>
          </div>
        ))}
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => setParams((old) => [...old, { key: "", value: "" }])}
        >
          <Plus className="size-3.5" />
          {t("scripts.addParameter")}
        </Button>
        <Field label={t("scripts.arguments")} help={t("scripts.argumentsHelp")}>
          <Textarea
            value={args}
            onChange={(e) => setArgs(e.target.value)}
            rows={2}
          />
        </Field>
      </details>
      {error && (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      )}
      <FlowErrorNotice error={submit.error} />
      <div className="sticky -bottom-6 z-10 flex items-center justify-between gap-3 border-t bg-surface py-4">
        <span className="text-xs text-muted-foreground">
          {t("scripts.executionMeaning")}
        </span>
        <Button type="submit" disabled={submit.isPending || !credential}>
          <Play className="size-4" />
          {submit.isPending ? t("scripts.submitting") : t("scripts.execute")}
        </Button>
      </div>
      <FileRevisionPicker
        open={picker}
        onClose={() => setPicker(false)}
        onPick={setFile}
        scriptOnly
      />
    </form>
  );
}
function ScriptBatchDetail({
  project,
  id,
  canAnalyze,
}: {
  project: string;
  id: string;
  canAnalyze: boolean;
}) {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const cursor = params.get("nodes") || undefined;
  const search = params.get("unit_q") || undefined;
  const status = params.get("unit_status") === "failed" ? "failed" : undefined;
  const query = useQuery({
    placeholderData: keepPreviousData,
    queryKey: [
      "script-batches",
      project,
      params.get("deployment_id"),
      "detail",
      id,
      cursor,
      search,
      status,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/script-batches/{batch_id}", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { batch_id: id },
            query: {
              limit: 40,
              cursor,
              view: "directory",
              q: search,
              unit_status: status,
            },
          },
        }),
      ),
    refetchInterval: (q) => {
      const d = q.state.data;
      if (!d) return false;
      return d.summary.dispatch_state === "unknown" ||
        d.summary.dispatch_state === "accepted" ||
        isActiveState(d.execution?.native_state ?? "") ||
        !!(
          d.progress &&
          d.progress.counts.running + d.progress.counts.pending > 0
        )
        ? 3000
        : false;
    },
    retry: false,
    refetchIntervalInBackground: false,
  });
  const d = query.data;
  const summary = d?.summary;
  const counts = d?.progress?.counts;
  return (
    <div className="space-y-3">
      <header className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <Button size="icon-sm" variant="ghost" asChild>
            <Link to="/flows/jobs" aria-label={t("wb.back")}>
              <ArrowLeft className="size-4" />
            </Link>
          </Button>
          <h1 className="min-w-0 break-words text-xl font-semibold tracking-tight">
            {summary?.name || t("scripts.details")}
          </h1>
          {summary && <TaskSource source={summary.caller_module} />}
          {summary && <TaskStatus summary={summary} />}
        </div>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2 text-xs text-muted-foreground">
          {counts && (
            <span
              className="flex flex-wrap items-center gap-2 tabular-nums"
              data-testid="batch-completion"
            >
              <strong className="font-medium text-foreground">
                {t("scripts.nodesCompleted", {
                  completed: counts.completed,
                  total: counts.total,
                })}
              </strong>
              {counts.failed > 0 && (
                <span className="font-medium text-destructive">
                  {t("scripts.failedCount", { count: counts.failed })}
                </span>
              )}
              {counts.running > 0 && (
                <span>
                  {t("batch.status.running")} {counts.running}
                </span>
              )}
            </span>
          )}
          {summary && (
            <span className="inline-flex flex-wrap items-baseline gap-x-1.5">
              {t(d?.execution?.ended_at ? "batch.end" : "scripts.submitted")}
              <DateValue
                value={d?.execution?.ended_at || summary.submitted_at}
              />
            </span>
          )}
          {d && (
            <Popover>
              <PopoverTrigger asChild>
                <Button size="sm" variant="ghost">
                  {t("record.taskInfo")}
                </Button>
              </PopoverTrigger>
              <PopoverContent
                align="end"
                className="w-[min(28rem,calc(100vw-2rem))]"
              >
                <dl className="grid gap-3 text-xs sm:grid-cols-2">
                  <div>
                    <dt className="text-muted-foreground">{t("batch.id")}</dt>
                    <dd className="break-all font-mono">
                      {d.summary.batch_id}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-muted-foreground">
                      {t("scripts.language")}
                    </dt>
                    <dd>
                      {d.summary.language === "python" ? "Python" : "Shell"}
                    </dd>
                  </div>
                  {d.summary.business_ref && (
                    <div>
                      <dt className="text-muted-foreground">
                        {t("scripts.businessRef")}
                      </dt>
                      <dd className="break-all font-mono">
                        {d.summary.business_ref}
                      </dd>
                    </div>
                  )}
                  <div>
                    <dt className="text-muted-foreground">
                      {t("scripts.submitted")}
                    </dt>
                    <dd>
                      <DateValue value={d.summary.submitted_at} />
                    </dd>
                  </div>
                  {d.execution && (
                    <>
                      <div>
                        <dt className="text-muted-foreground">
                          {t("scripts.executionId")}
                        </dt>
                        <dd className="break-all font-mono">
                          {d.execution.execution_id}
                        </dd>
                      </div>
                      <div>
                        <dt className="text-muted-foreground">
                          {t("batch.engine")}
                        </dt>
                        <dd>
                          <NativeState value={d.execution.native_state} />
                        </dd>
                      </div>
                      <div>
                        <dt className="text-muted-foreground">
                          {t("batch.start")}
                        </dt>
                        <dd>
                          <DateValue value={d.execution.started_at} />
                        </dd>
                      </div>
                      <div>
                        <dt className="text-muted-foreground">
                          {t("batch.end")}
                        </dt>
                        <dd>
                          <DateValue value={d.execution.ended_at} />
                        </dd>
                      </div>
                    </>
                  )}
                </dl>
              </PopoverContent>
            </Popover>
          )}
          <Button
            size="icon-sm"
            variant="outline"
            aria-label={t("wb.refresh")}
            title={t("wb.refresh")}
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            <RefreshCw className="size-3.5" aria-hidden />
          </Button>
        </div>
      </header>
      <FlowErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-44 rounded-xl" aria-label={t("lc.loading")} />
      ) : (
        d && (
          <ScriptTaskRecord
            project={project}
            detail={d}
            fetching={query.isFetching}
            canAnalyze={canAnalyze}
          />
        )
      )}
    </div>
  );
}
