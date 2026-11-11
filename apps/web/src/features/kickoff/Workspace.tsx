import { ReviewTasks } from "./ReviewTasks";
import { RefreshAssociations } from "./RefreshAssociations";
import { ImportOutcome, type ReviewLane } from "./ImportOutcome";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { useRef, useState } from "react";
import { ReviewRows, CommitPanel, CandidateReview } from "./Review";
import {
  Link,
  useSearchParams,
  useLocation,
  useNavigate,
  useParams,
  Navigate,
} from "react-router-dom";
import {
  useMutation,
  useQuery,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowUpRight,
  ArrowRight,
  Upload,
  FileSpreadsheet,
  FileText,
  Check,
  Loader2,
  ArrowLeft,
  SlidersHorizontal,
  CircleAlert,
  Layers3,
  ScanLine,
  X,
} from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { ErrorNotice } from "../admin/common";

type Schemas = components["schemas"];
type Import = Schemas["KickoffImport"];
type Candidate = Schemas["KickoffCandidate"];
type Section = Schemas["KickoffSection"];
const headers = (key?: string) => ({
  ...csrfHeaders(),
  "Idempotency-Key": key || crypto.randomUUID(),
});
const active = (state?: string) =>
  !!state &&
  [
    "scanning",
    "inspecting",
    "extracting",
    "normalizing",
    "resolving",
    "validating",
    "committing",
  ].includes(state);
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
function State({ state }: { state: string }) {
  const w = useWords();
  const names: Record<string, string> = {
    uploaded: w("待开始", "Ready to start"),
    scanning: w("安全扫描", "Scanning"),
    extracting: w("读取资料", "Extracting"),
    normalizing: w("标准化", "Normalizing"),
    awaiting_review: w("识别已完成 · 待入库", "Extracted · not committed"),
    committing: w("正在入库", "Committing"),
    partially_committed: w("部分入库", "Partially committed"),
    cancelled: w("已取消", "Cancelled"),
    failed: w("处理失败", "Failed"),
    completed: w("已完成", "Completed"),
    pending: w("等待处理", "Queued"),
    scan_passed: w("扫描通过", "Scan passed"),
    quarantined: w("已隔离", "Quarantined"),
    unsupported: w("不支持", "Unsupported"),
    processing: w("解析中", "Parsing"),
    partial: w("部分完成", "Partial"),
    not_started: w("尚未解析", "Not parsed"),
  };
  return (
    <Badge variant="outline" className="gap-1.5 font-normal">
      {active(state) && <Loader2 className="size-3 animate-spin" />}
      {names[state] || state}
    </Badge>
  );
}
export function KickoffWorkspace() {
  const navigate = useNavigate();
  const pathname = useLocation().pathname;
  const overview = pathname === "/kickoff";
  const uploading = pathname === "/kickoff/imports";
  const route = useParams<{ importId: string }>();
  const w = useWords();
  const scope = useEngineering();
  const { session } = useSession();
  const engineering = useEngineering();
  const can = (permission: string) =>
    !!engineering.data?.permissions.includes(permission);
  const [params] = useSearchParams();
  const legacyId = params.get("import");
  const id = route.importId || legacyId;
  const project = scope.data?.project_id;
  const key = [
    "kickoff",
    session?.tenant_id,
    project,
    scope.data?.deployment_id,
  ];
  const imports = useInfiniteQuery({
    queryKey: [...key, "imports"],
    enabled: !!project && can("kickoff.import.read"),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/imports", {
          params: {
            query: {
              project_id: project!,
              deployment_id: scope.data?.deployment_id || undefined,
              limit: 20,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  if (legacyId)
    return (
      <Navigate
        replace
        to={`/kickoff/results/${encodeURIComponent(legacyId)}${params.get("view") ? `?view=${encodeURIComponent(params.get("view")!)}` : ""}`}
      />
    );
  return (
    <div className="mx-auto max-w-[1440px] space-y-7">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="mb-2 flex items-center gap-2 text-xs font-medium uppercase tracking-widest text-muted-foreground">
            <Layers3 className="size-3.5" />
            Engineering kickoff
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {overview
              ? w("工程开局", "Engineering kickoff")
              : uploading
                ? w("资料导入", "Source imports")
                : w("识别工作区", "Recognition workspace")}
          </h1>
          <p className="mt-2 text-sm text-muted-foreground">
            {overview
              ? w(
                  "从项目资料到可用工程数据，按下一步行动推进。",
                  "Move from project sources to usable engineering data, one clear action at a time.",
                )
              : uploading
                ? w(
                    "上传工程资料，后台自动完成识别与整理。",
                    "Upload engineering sources for background recognition and organization.",
                  )
                : w(
                    "查看识别结果、追溯证据，集中处理工程问题。",
                    "Explore results, trace evidence and resolve engineering decisions together.",
                  )}
          </p>
        </div>
        <Badge variant="secondary" className="font-normal">
          {w("项目资料 · 私有空间", "Project sources · Private workspace")}
        </Badge>
      </header>
      <nav
        aria-label={w("开局导航", "Kickoff navigation")}
        className="flex gap-6 overflow-x-auto border-b text-sm"
      >
        <Link
          to="/kickoff"
          className={`whitespace-nowrap border-b-2 pb-3 ${overview ? "border-primary font-medium" : "border-transparent text-muted-foreground"}`}
        >
          {w("工程开局", "Overview")}
        </Link>
        <Link
          to="/kickoff/imports"
          className={`whitespace-nowrap border-b-2 pb-3 ${uploading ? "border-primary font-medium" : "border-transparent text-muted-foreground"}`}
        >
          {w("资料导入", "Source imports")}
        </Link>
        <Link
          to="/kickoff/results"
          aria-current={!overview && !uploading ? "page" : undefined}
          className={`whitespace-nowrap border-b-2 pb-3 ${!overview && !uploading ? "border-primary font-medium" : "border-transparent text-muted-foreground"}`}
        >
          {w("识别工作区", "Recognition workspace")}
        </Link>
        <Link
          to="/kickoff/scenarios"
          className="whitespace-nowrap pb-3 text-muted-foreground"
        >
          {w("场景准备", "Scenarios")}
        </Link>
        {[w("发布记录", "Releases")].map((x) => (
          <span
            key={x}
            title={w(
              "后续实施步骤开放",
              "Available in a later implementation step",
            )}
            aria-disabled="true"
            className="whitespace-nowrap pb-3 text-muted-foreground/50"
          >
            {x}
          </span>
        ))}
      </nav>
      <ErrorNotice
        error={scope.error || imports.error}
        retry={() => void imports.refetch()}
      />
      {!project ? (
        <div className="rounded-xl border bg-card px-6 py-12 text-center">
          <Layers3 className="mx-auto mb-4 size-8 text-muted-foreground" />
          <h2 className="font-semibold">
            {w("先选择一个项目", "Choose a project to begin")}
          </h2>
          <p className="mt-2 text-sm text-muted-foreground">
            {w(
              "资料、候选与来源证据始终保留在当前项目内。",
              "Sources, candidates and evidence stay within your project.",
            )}
          </p>
          <Button asChild variant="outline" className="mt-5">
            <Link to="/projects">
              {w("前往项目", "Open projects")}
              <ArrowRight />
            </Link>
          </Button>
        </div>
      ) : !can("kickoff.import.read") ? (
        <p role="alert">
          {w("没有此项目的导入读取权限", "Import read access is required")}
        </p>
      ) : id ? (
        <ImportDetail
          key={key.join(":") + id}
          id={id}
          project={project}
          queryKey={key}
          close={() => navigate("/kickoff/results")}
        />
      ) : (
        <>
          {overview && (
            <div className="space-y-5">
              <div className="rounded-xl border bg-card p-6">
                <div className="flex items-center gap-3">
                  <ScanLine className="size-5 text-primary" />
                  <h2 className="font-semibold">
                    {w(
                      "让资料整理在后台完成",
                      "Let engineering preparation happen in the background",
                    )}
                  </h2>
                </div>
                <p className="mt-3 max-w-2xl text-sm leading-6 text-muted-foreground">
                  {w(
                    "上传现有清单或端接资料，系统理解资料结构、整理工程信息并保留来源。识别完成后，在工作区集中处理需要判断的内容。",
                    "Upload inventories or connection schedules. The system interprets their structure, organizes engineering information and retains evidence. Resolve the decisions that remain in the workspace.",
                  )}
                </p>
                <Button className="mt-5" asChild>
                  <Link
                    to={
                      imports.data?.pages[0].items.length
                        ? "/kickoff/results"
                        : "/kickoff/imports"
                    }
                  >
                    {imports.data?.pages[0].items.length
                      ? w("继续工程准备", "Continue preparation")
                      : w("开始导入资料", "Import your sources")}
                    <ArrowRight />
                  </Link>
                </Button>
              </div>
              <div className="grid gap-4 md:grid-cols-2">
                {[
                  {
                    to: "/kickoff/imports",
                    icon: Upload,
                    title: w("添加工程资料", "Add engineering sources"),
                    text: w(
                      "上传 XLSX / CSV，保留原文与处理进度。",
                      "Upload XLSX / CSV and retain sources and processing progress.",
                    ),
                  },
                  {
                    to: "/kickoff/results",
                    icon: ScanLine,
                    title: w(
                      "处理识别结果",
                      "Work with recognized information",
                    ),
                    text: w(
                      "查看结果和证据，整组关联型号、审阅工程变更。",
                      "Inspect results and evidence, associate model groups and review changes.",
                    ),
                  },
                ].map((item) => (
                  <Link
                    key={item.to}
                    to={item.to}
                    className="group rounded-xl border bg-card p-5 transition-colors hover:bg-muted/30 focus-visible:outline-ring"
                  >
                    <item.icon className="mb-3 size-5 text-muted-foreground" />
                    <h3 className="flex items-center justify-between text-sm font-semibold">
                      {item.title}
                      <ArrowUpRight className="size-4 text-muted-foreground" />
                    </h3>
                    <p className="mt-2 text-xs leading-5 text-muted-foreground">
                      {item.text}
                    </p>
                  </Link>
                ))}
              </div>
            </div>
          )}
          {uploading && can("kickoff.import.create") && (
            <UploadPanel
              key={key.join(":")}
              project={project}
              deployment={scope.data?.deployment_id || null}
              onCreated={(id) => {
                void imports.refetch();
                navigate(`/kickoff/results/${id}?view=processing`);
              }}
            />
          )}
          {!overview && !uploading && (
            <section>
              <div className="mb-4 flex items-center justify-between">
                <h2 className="text-sm font-semibold">
                  {w("识别任务", "Recognition tasks")}
                </h2>
                <span className="text-xs text-muted-foreground">
                  {w(
                    "可随时离开，后台继续处理",
                    "Processing continues when you leave",
                  )}
                </span>
              </div>
              <div className="overflow-hidden rounded-xl border bg-card">
                {imports.isLoading ? (
                  <Skeleton className="m-5 h-24" />
                ) : !imports.data?.pages[0].items.length ? (
                  <p className="px-6 py-8 text-sm text-muted-foreground">
                    {w(
                      "尚无导入记录。添加设备清单、上架表或连接表，开始整理工程资料。",
                      "No imports yet. Start with an inventory, placement plan or connection schedule.",
                    )}
                  </p>
                ) : (
                  imports.data.pages
                    .flatMap((p) => p.items)
                    .map((item) => (
                      <button
                        key={item.import_id}
                        onClick={() =>
                          navigate(`/kickoff/results/${item.import_id}`)
                        }
                        className="flex w-full items-center gap-4 border-b px-5 py-4 text-left last:border-0 hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-ring"
                      >
                        <FileSpreadsheet className="size-5 shrink-0 text-muted-foreground" />
                        <div className="min-w-0 flex-1">
                          <p className="truncate text-sm font-medium">
                            {item.display_name}
                          </p>
                          <p className="mt-1 text-xs text-muted-foreground">
                            {new Date(item.created_at).toLocaleString()} ·{" "}
                            {item.counts.processed}{" "}
                            {w("条已解析", "records extracted")}
                          </p>
                        </div>
                        <State state={item.state} />
                        <ArrowUpRight className="size-4 text-muted-foreground" />
                      </button>
                    ))
                )}
              </div>
              {imports.hasNextPage && (
                <Button
                  variant="ghost"
                  className="mt-3"
                  onClick={() => void imports.fetchNextPage()}
                  disabled={imports.isFetchingNextPage}
                >
                  {w("加载更多", "Load more")}
                </Button>
              )}
            </section>
          )}
          {uploading && (
            <p className="text-sm text-muted-foreground">
              {w(
                "已上传的任务和历史结果统一保存在",
                "Uploaded tasks and historical results are available in ",
              )}{" "}
              <Link
                className="font-medium text-primary hover:underline"
                to="/kickoff/results"
              >
                {w("识别工作区", "Recognition workspace")} →
              </Link>
            </p>
          )}
        </>
      )}
    </div>
  );
}
function UploadPanel({
  project,
  deployment,
  onCreated,
}: {
  project: string;
  deployment: string | null;
  onCreated: (id: string) => void;
}) {
  const w = useWords();
  const input = useRef<HTMLInputElement>(null);
  const [files, setFiles] = useState<File[]>([]);
  const [drag, setDrag] = useState(false);
  const [progress, setProgress] = useState("");
  const [mode, setMode] = useState<Schemas["KickoffImportMode"]>("initial");
  const uploaded = useRef(new Map<File, string>());
  const requestKeys = useRef(new Map<string, string>());
  const stableKey = (key: string) => {
    let value = requestKeys.current.get(key);
    if (!value) {
      value = crypto.randomUUID();
      requestKeys.current.set(key, value);
    }
    return value;
  };
  const mutation = useMutation({
    mutationFn: async () => {
      const ids: string[] = [];
      for (const file of files) {
        setProgress(file.name);
        const existing = uploaded.current.get(file);
        if (existing) {
          ids.push(existing);
          continue;
        }
        const form = new FormData();
        form.set("project_id", project);
        if (deployment) form.set("deployment_id", deployment);
        form.set("file", file);
        const data = unwrap(
          await api.POST("/kickoff/files", {
            params: {
              header: headers(
                stableKey(
                  `file:${file.name}:${file.size}:${file.lastModified}`,
                ),
              ),
            },
            body: { project_id: project, file: "" },
            bodySerializer: () => form,
          }),
        );
        uploaded.current.set(file, data.source_document_id);
        ids.push(data.source_document_id);
      }
      const job = unwrap(
        await api.POST("/kickoff/imports", {
          params: {
            header: headers(stableKey(`import:${mode}:${ids.join(",")}`)),
          },
          body: {
            project_id: project,
            deployment_id: deployment,
            display_name:
              files.length === 1
                ? files[0].name
                : `${files[0].name} + ${files.length - 1}`,
            mode,
            source_document_ids: ids,
          },
        }),
      );
      if (job.state === "uploaded")
        unwrap(
          await api.POST("/kickoff/imports/{importId}/start", {
            params: {
              path: { importId: job.import_id },
              header: headers(stableKey("start:" + job.import_id)),
            },
            body: { expected_revision: job.revision },
          }),
        );
      onCreated(job.import_id);
    },
  });
  return (
    <section className="overflow-hidden rounded-xl border bg-card shadow-sm">
      <div className="grid lg:grid-cols-[1fr_1.1fr]">
        <div className="flex flex-col justify-center p-6 lg:p-8">
          <div className="mb-5 flex size-11 items-center justify-center rounded-xl bg-primary/10 text-primary">
            <Upload className="size-5" />
          </div>
          <h2 className="text-xl font-semibold tracking-tight">
            {w("把资料交给 Keel", "Start with what you have")}
          </h2>
          <p className="mt-3 max-w-md text-sm leading-6 text-muted-foreground">
            {w(
              "上传现有表格与文档。系统扫描、分区解析并保留原始证据；你只需关注无法确定的字段。",
              "Upload your spreadsheets and documents. Keel scans, extracts and preserves the evidence. Focus on the fields that need your input.",
            )}
          </p>
          <div className="mt-6 flex flex-wrap gap-x-5 gap-y-2 text-xs text-muted-foreground">
            <span className="flex items-center gap-1.5">
              <ScanLine className="size-3.5" />
              {w("先扫描，后解析", "Scan before parsing")}
            </span>
            <span className="flex items-center gap-1.5">
              <Check className="size-3.5" />
              {w("原始文件可追溯", "Source provenance retained")}
            </span>
          </div>
        </div>
        <div className="border-t bg-muted/20 p-5 lg:border-t-0 lg:border-l lg:p-6">
          <div
            onDragOver={(e) => {
              e.preventDefault();
              if (!mutation.isPending) setDrag(true);
            }}
            onDragLeave={() => setDrag(false)}
            onDrop={(e) => {
              e.preventDefault();
              setDrag(false);
              if (!mutation.isPending)
                setFiles((prev) => [
                  ...prev,
                  ...Array.from(e.dataTransfer.files),
                ]);
            }}
            className={`flex min-h-44 flex-col items-center justify-center rounded-lg border border-dashed p-5 text-center transition-colors ${drag ? "border-primary bg-primary/5" : "border-border bg-background"}`}
          >
            <Upload className="mb-3 size-6 text-muted-foreground" />
            <p className="text-sm font-medium">
              {w(
                "拖入项目资料，或选择文件",
                "Drop project sources, or choose files",
              )}
            </p>
            <p className="mt-2 text-xs text-muted-foreground">
              XLSX · CSV · JSON · YAML · PDF
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {w(
                "每个文件不超过 64 MB · PDF 仅提取文本",
                "Up to 64 MB per file · Text PDFs only",
              )}
            </p>
            <Button
              variant="outline"
              size="sm"
              className="mt-4"
              disabled={mutation.isPending}
              onClick={() => input.current?.click()}
            >
              {w("选择文件", "Choose files")}
            </Button>
            <input
              ref={input}
              type="file"
              multiple
              accept=".xlsx,.csv,.json,.yaml,.yml,.pdf"
              aria-label={w("上传项目资料", "Upload project sources")}
              className="sr-only"
              disabled={mutation.isPending}
              onChange={(e) => {
                setFiles((prev) => [
                  ...prev,
                  ...Array.from(e.target.files || []),
                ]);
                e.target.value = "";
              }}
            />
          </div>
          {files.length > 0 && (
            <div className="mt-3 space-y-2">
              {files.map((f, i) => (
                <div key={i} className="flex items-center gap-2 text-xs">
                  <FileText className="size-3.5 shrink-0" />
                  <span className="min-w-0 flex-1 truncate">{f.name}</span>
                  <span
                    className={
                      f.size > 64 * 1024 * 1024
                        ? "text-destructive"
                        : "text-muted-foreground"
                    }
                  >
                    {(f.size / 1024 / 1024).toFixed(1)} MB
                  </span>
                  <Button
                    size="icon"
                    variant="ghost"
                    className="size-6"
                    aria-label={w("移除 ", "Remove ") + f.name}
                    disabled={mutation.isPending}
                    onClick={() => setFiles(files.filter((_, j) => i !== j))}
                  >
                    <X className="size-3" />
                  </Button>
                </div>
              ))}
              <Select
                value={mode}
                onValueChange={(v) =>
                  setMode(v as Schemas["KickoffImportMode"])
                }
                disabled={mutation.isPending}
              >
                <SelectTrigger aria-label={w("导入方式", "Import mode")}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {[
                    ["initial", w("初始资料", "Initial sources")],
                    ["incremental", w("增量补充", "Incremental enrichment")],
                    ["reconcile", w("核对资料", "Reconciliation")],
                    ["correction", w("纠正资料", "Correction")],
                  ].map(([value, label]) => (
                    <SelectItem key={value} value={value}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                className="mt-3 w-full"
                disabled={
                  mutation.isPending ||
                  files.some(
                    (f) => f.size === 0 || f.size > 64 * 1024 * 1024,
                  ) ||
                  files.length > 200
                }
                onClick={() => mutation.mutate()}
              >
                {mutation.isPending ? (
                  <Loader2 className="animate-spin" />
                ) : (
                  <ArrowRight />
                )}
                {mutation.isPending
                  ? w("正在上传", "Uploading")
                  : w("开始解析", "Start import")}
              </Button>
              {mutation.isPending && (
                <p
                  aria-live="polite"
                  className="truncate text-xs text-muted-foreground"
                >
                  {progress}
                </p>
              )}
            </div>
          )}
          <ErrorNotice error={mutation.error} />
        </div>
      </div>
      <div className="border-t px-6 py-3 text-xs text-muted-foreground">
        {w(
          "当前使用确定性解析，外部 AI 未启用。解析结果保留为候选，不会自动写入正式工程事实。",
          "Deterministic extraction · External AI is off · Extracted candidates do not automatically become engineering facts.",
        )}
      </div>
    </section>
  );
}
function ImportDetail({
  id,
  project,
  queryKey,
  close,
}: {
  id: string;
  project: string;
  queryKey: unknown[];
  close: () => void;
}) {
  const w = useWords();
  const navigate = useNavigate();
  const engineering = useEngineering();
  const can = (permission: string) =>
    !!engineering.data?.permissions.includes(permission);
  const cache = useQueryClient();
  const [view, setView] = useState<
    "all" | "needs_input" | "suggested" | "accepted"
  >("all");
  const [detailParams, setDetailParams] = useSearchParams();
  const requestedPanel = detailParams.get("view") || "outcome";
  const panel = ["outcome", "records", "processing", "commit"].includes(
    requestedPanel,
  )
    ? requestedPanel
    : "outcome";
  const setPanel = (value: string) =>
    setDetailParams((previous) => {
      const next = new URLSearchParams(previous);
      next.set("view", value);
      return next;
    });
  const [lane, setLane] = useState<ReviewLane | "all">("all");
  const [group, setGroup] = useState("all");
  const [candidate, setCandidate] = useState<Candidate>();
  const [mapping, setMapping] = useState<Section>();
  const job = useQuery({
    queryKey: [...queryKey, id],
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}", {
          params: { path: { importId: id } },
        }),
      ),
    refetchInterval: (q) => (active(q.state.data?.state) ? 1500 : false),
  });
  const running = active(job.data?.state);
  const files = useQuery({
    queryKey: [...queryKey, id, "files", job.data?.state],
    enabled: !!job.data,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/files", {
          params: { path: { importId: id }, query: { limit: 200 } },
        }),
      ),
    refetchInterval: running ? 2500 : false,
  });
  const sections = useQuery({
    queryKey: [...queryKey, id, "sections", job.data?.state],
    enabled: !!job.data,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/sections", {
          params: { path: { importId: id }, query: { limit: 200 } },
        }),
      ),
    refetchInterval: running ? 2500 : false,
  });
  const groups = useQuery({
    queryKey: [...queryKey, id, "review-groups", job.data?.revision],
    enabled: !!job.data,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/review-queues", {
          params: {
            query: {
              project_id: project,
              deployment_id: job.data?.scope.deployment_id || undefined,
              import_id: id,
              limit: 200,
            },
          },
        }),
      ),
  });
  const groupLabel = (code: string) =>
    (
      ({
        ready_to_create: w("新建规划资产", "New planned assets"),
        ready_to_bind: w("关联已有资产", "Existing asset associations"),
        ready_to_enrich: w("补齐已有事实", "Fact enrichment"),
        ready_to_update: w("变更已有值", "Existing value changes"),
        ready_to_no_change: w("无变化记录", "Unchanged records"),
        ready_to_relate: w("工程关系", "Engineering relationships"),
        unmapped_fields: w("字段映射", "Field mapping"),
        source_review: w("来源核查", "Source review"),
        IDENTITY_REVIEW_REQUIRED: w("身份匹配", "Identity matching"),
        ASSET_FIELDS_REQUIRED: w("资产信息缺失", "Missing asset information"),
        MODEL_REVISION_REQUIRED: w(
          "型号配置消歧",
          "Model configuration selection",
        ),
        MANUFACTURER_SCOPE_REQUIRED: w(
          "SN 制造商作用域",
          "Serial manufacturer scope",
        ),
        PLACEMENT_IDENTITIES_REQUIRED: w(
          "落位对象待建立",
          "Placement dependencies",
        ),
        CONNECTION_ENDPOINTS_REQUIRED: w(
          "连接端点待建立",
          "Connection dependencies",
        ),
        MOUNTING_FACE_REQUIRED: w("安装面待确认", "Mounting face confirmation"),
        DOMAIN_RESOLUTION_REQUIRED: w("领域依赖待确认", "Domain dependencies"),
      }) as Record<string, string>
    )[code] || code;
  const candidates = useInfiniteQuery({
    queryKey: [
      ...queryKey,
      id,
      "candidates",
      view,
      lane,
      group,
      job.data?.review_revision,
      job.data?.state,
    ],
    enabled: !!job.data && panel === "records",
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/candidates", {
          params: {
            path: { importId: id },
            query: {
              limit: 50,
              cursor: pageParam,
              review_lane: lane === "all" ? undefined : lane,
              review_state: view === "all" ? undefined : view,
              issue_group_id: group === "all" ? undefined : group,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
    refetchInterval: running ? 2500 : false,
  });
  const command = useMutation({
    mutationFn: async (action: "start" | "retry" | "cancel") => {
      if (!job.data) return;
      const options = {
        params: { path: { importId: id }, header: headers() },
        body: { expected_revision: job.data.revision },
      };
      if (action === "start")
        return unwrap(
          await api.POST("/kickoff/imports/{importId}/start", options),
        );
      if (action === "retry")
        return unwrap(
          await api.POST("/kickoff/imports/{importId}/retry", options),
        );
      return unwrap(
        await api.POST("/kickoff/imports/{importId}/cancel", options),
      );
    },
    onSettled: () => cache.invalidateQueries({ queryKey }),
  });
  const reprocess = useMutation({
    mutationFn: async () => {
      if (!job.data || !files.data) return;
      const old = job.data;
      const next = unwrap(
        await api.POST("/kickoff/imports", {
          params: { header: headers(`${id}:reprocess:${old.revision}`) },
          body: {
            project_id: project,
            deployment_id: old.scope.deployment_id,
            display_name: old.display_name,
            mode: old.mode,
            source_document_ids: files.data.items.map(
              (f) => f.source_document_id,
            ),
            mapping_revision_ids: old.versions.mapping_revision_ids,
            reprocess_of_import_id: id,
          },
        }),
      );
      if (next.state === "uploaded")
        unwrap(
          await api.POST("/kickoff/imports/{importId}/start", {
            params: {
              path: { importId: next.import_id },
              header: headers(`${next.import_id}:start`),
            },
            body: { expected_revision: next.revision },
          }),
        );
      return next.import_id;
    },
    onSuccess: (next) => {
      void cache.invalidateQueries({ queryKey });
      if (next) navigate(`/kickoff/results/${next}?view=processing`);
    },
  });
  if (job.isLoading) return <Skeleton className="h-64" />;
  if (!job.data)
    return <ErrorNotice error={job.error} retry={() => void job.refetch()} />;
  const data = job.data;
  const inspect = (nextLane?: ReviewLane, nextGroup?: string) => {
    setLane(nextLane || "all");
    setGroup(nextGroup || "all");
    setView("all");
    setPanel("records");
  };
  return (
    <section className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3">
          <Button
            variant="ghost"
            size="icon"
            aria-label={w("返回识别任务", "Back to recognition tasks")}
            onClick={close}
          >
            <ArrowLeft />
          </Button>
          <div className="min-w-0">
            <h2 className="truncate font-semibold">{data.display_name}</h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {new Date(data.created_at).toLocaleString()}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <State state={data.state} />
          {can("kickoff.import.create") && (
            <>
              {data.state === "awaiting_review" && panel === "processing" && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={reprocess.isPending || !files.data}
                  onClick={() => reprocess.mutate()}
                >
                  {reprocess.isPending && <Loader2 className="animate-spin" />}
                  {w("重新处理全部", "Reprocess all sources")}
                </Button>
              )}
              {data.state === "uploaded" && (
                <Button
                  size="sm"
                  disabled={command.isPending}
                  onClick={() => command.mutate("start")}
                >
                  {w("开始解析", "Start import")}
                </Button>
              )}
              {(["failed", "cancelled"].includes(data.state) ||
                (data.state === "awaiting_review" &&
                  data.counts.failed > 0)) && (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={command.isPending}
                  onClick={() => command.mutate("retry")}
                >
                  {w("重试未完成文件", "Retry unfinished files")}
                </Button>
              )}
              {running && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={command.isPending}
                  onClick={() => command.mutate("cancel")}
                >
                  {w("取消处理", "Cancel")}
                </Button>
              )}
            </>
          )}
        </div>
      </div>
      <ErrorNotice
        error={
          job.error ||
          command.error ||
          reprocess.error ||
          files.error ||
          candidates.error ||
          sections.error
        }
      />
      {!running &&
        !Number(data.engineering_summary?.retained_engineering_values || 0) &&
        data.ai_state !== "available" && (
          <p role="status" className="text-sm leading-6 text-muted-foreground">
            {data.ai_state === "disabled"
              ? w(
                  "AI 语义增强未开启；可继续查看原文、调整字段映射和处理候选。",
                  "AI enrichment is disabled. Review source evidence, adjust field mappings and continue with candidates.",
                )
              : w(
                  "AI 语义增强未完整完成；确定性结果已保留，请人工核对待处理项。",
                  "AI enrichment is incomplete. Deterministic results are retained; review the outstanding items manually.",
                )}
          </p>
        )}
      {data.failure && (
        <div
          role="status"
          className="flex items-start gap-3 rounded-lg border border-destructive/20 bg-destructive/5 p-4 text-sm"
        >
          <CircleAlert className="mt-0.5 size-4 shrink-0" />
          <div>
            {w(
              "部分资料未能完成处理，已成功解析的数据仍保留。",
              "Some sources could not be processed. Successfully extracted data is retained.",
            )}
            <p className="mt-1 text-xs text-muted-foreground">
              {data.failure.code}
            </p>
          </div>
        </div>
      )}
      <ReviewTasks importId={id} queryKey={queryKey} />
      <Tabs
        activationMode="manual"
        value={running || data.state === "uploaded" ? "processing" : panel}
        onValueChange={setPanel}
      >
        <TabsList className="mb-5 flex h-auto w-full flex-wrap justify-start">
          <TabsTrigger
            value="outcome"
            disabled={running || data.state === "uploaded"}
          >
            {w("识别摘要", "Summary")}
          </TabsTrigger>
          <TabsTrigger
            value="records"
            disabled={running || data.state === "uploaded"}
          >
            {w("识别结果", "Results")}
          </TabsTrigger>
          <TabsTrigger value="processing">
            {w("处理过程与来源", "Processing & sources")}
          </TabsTrigger>
          <TabsTrigger
            value="commit"
            disabled={running || data.state === "uploaded"}
          >
            {w("审阅与入库", "Review & commit")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="outcome">
          <ErrorNotice
            error={groups.error}
            retry={() => void groups.refetch()}
          />
          <RefreshAssociations
            job={data}
            queryKey={queryKey}
            allowed={can("kickoff.review.approve")}
          />
          <ImportOutcome
            job={data}
            groups={groups.data?.items || []}
            loading={groups.isLoading}
            more={!!groups.data?.next_cursor}
            inspect={inspect}
            sources={() => setPanel("processing")}
          />
        </TabsContent>
        <TabsContent value="processing" className="space-y-5">
          <div className="rounded-xl border bg-card p-5">
            <h3 className="text-sm font-semibold">
              {running
                ? w("正在理解工程资料", "Understanding engineering sources")
                : w("处理记录", "Processing history")}
            </h3>
            <p className="mt-2 text-sm text-muted-foreground">
              {running
                ? w(
                    "后台持续处理，可离开页面。已提取内容和证据会自动保存。",
                    "Processing continues in the background. Extracted information and evidence are saved automatically.",
                  )
                : w(
                    "查看文件与区域来源。仅在识别有误时展开高级映射修正。",
                    "Inspect file and region sources. Open advanced mapping only to correct an interpretation.",
                  )}
            </p>
          </div>
          {(data.stage_runs?.length || 0) > 0 && (
            <div
              className="divide-y rounded-xl border bg-card"
              aria-live="polite"
            >
              {data.stage_runs?.map((stage) => (
                <div
                  key={stage.stage_run_id}
                  className="flex flex-wrap items-center gap-3 px-4 py-3"
                >
                  <div className="flex size-8 shrink-0 items-center justify-center rounded-full bg-muted">
                    {stage.state === "running" ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : stage.state === "succeeded" ? (
                      <Check className="size-4" />
                    ) : (
                      <FileText className="size-4" />
                    )}
                  </div>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-medium">
                      {stage.stage === "scanning"
                        ? w("文件安全检查", "File safety check")
                        : w("提取与标准化", "Extract & normalize")}
                    </p>
                    <p className="truncate text-xs text-muted-foreground">
                      {files.data?.items.find(
                        (f) =>
                          f.source_document_id === stage.source_document_id,
                      )?.filename || data.display_name}
                    </p>
                  </div>
                  <span className="text-xs text-muted-foreground">
                    {stage.output_rows ?? 0} {w("行", "rows")}
                  </span>
                  <Badge variant="outline">
                    {stage.state === "succeeded"
                      ? w("完成", "Completed")
                      : stage.state === "running"
                        ? w("处理中", "Processing")
                        : stage.state === "failed"
                          ? w("处理失败", "Failed")
                          : stage.state}
                  </Badge>
                </div>
              ))}
            </div>
          )}
          <div className="space-y-3">
            <h3 className="px-1 text-xs font-medium text-muted-foreground">
              {w("项目资料", "Project sources")}
            </h3>
            {files.data?.items.map((file) => (
              <div
                key={file.source_document_id}
                className="rounded-lg border bg-card p-4"
              >
                <div className="flex gap-2">
                  <FileSpreadsheet className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                  <p className="break-words text-sm font-medium">
                    {file.filename}
                  </p>
                </div>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  <State state={file.scan_state} />
                  <State state={file.parse_state} />
                </div>
                {file.failure && (
                  <p className="mt-2 break-words text-xs text-destructive">
                    {file.failure.message}
                  </p>
                )}
                {sections.data?.items
                  .filter(
                    (s) => s.source_document_id === file.source_document_id,
                  )
                  .map((s) => (
                    <div key={s.section_id} className="mt-3 border-t pt-3">
                      <p className="truncate text-xs font-medium">{s.name}</p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {s.row_count} {w("行", "rows")} · {s.headers.length}{" "}
                        {w("列", "columns")}
                      </p>
                      {can("kickoff.import.create") && (
                        <details className="mt-2">
                          <summary className="cursor-pointer text-xs text-muted-foreground">
                            {w(
                              "高级：修正识别",
                              "Advanced: correct interpretation",
                            )}
                          </summary>
                          <p className="mt-2 text-xs text-muted-foreground">
                            {w(
                              "只在字段含义或区域范围识别错误时使用；正常结果无需重新映射。",
                              "Use only for incorrect field meanings or region boundaries. Normal results need no remapping.",
                            )}
                          </p>
                          <Button
                            variant="ghost"
                            size="sm"
                            className="mt-2 h-7 px-1 text-xs"
                            disabled={
                              running ||
                              !["awaiting_review", "failed"].includes(
                                data.state,
                              )
                            }
                            onClick={() => setMapping(s)}
                          >
                            <SlidersHorizontal className="size-3" />
                            {w("修正此区域映射", "Correct region mapping")}
                          </Button>
                        </details>
                      )}
                    </div>
                  ))}
              </div>
            ))}
          </div>
        </TabsContent>
        <TabsContent value="records">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 className="text-sm font-semibold">
                {w("已识别的工程信息", "Extracted engineering information")}
              </h3>
              <p className="mt-1 text-xs text-muted-foreground">
                {w(
                  "按需查看证据；依赖记录不要求逐条确认。只有可入库变更进入批量审核。",
                  "Inspect evidence as needed. Dependencies do not require row-by-row confirmation. Prepared changes can be reviewed in batches.",
                )}
              </p>
            </div>
            <Select
              value={lane}
              onValueChange={(v) => {
                setLane(v as ReviewLane | "all");
                setGroup("all");
                setView("all");
              }}
            >
              <SelectTrigger
                className="w-48"
                aria-label={w("结果分类", "Result category")}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {[
                  ["all", w("全部识别结果", "All results")],
                  ["attention", w("需要你判断", "Your decisions")],
                  ["dependency", w("入库依赖", "Dependencies")],
                  ["reference", w("场景参考", "Scenario references")],
                  ["ready", w("可批量审阅", "Prepared changes")],
                  ["closed", w("已处理", "Processed")],
                ].map(([key, label]) => (
                  <SelectItem key={key} value={key}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="min-w-0 overflow-hidden rounded-xl border bg-card">
            <div className="flex items-center justify-between border-b px-4 py-3">
              <div className="flex gap-1">
                <Button
                  variant={lane === "attention" ? "secondary" : "ghost"}
                  size="sm"
                  onClick={() => inspect("attention")}
                >
                  {w("需要你判断", "Your decisions")}
                  <span className="ml-1 text-xs text-muted-foreground">
                    {data.review_summary?.attention ?? 0}
                  </span>
                </Button>
                <Button
                  variant={
                    view === "all" && lane === "all" && group === "all"
                      ? "secondary"
                      : "ghost"
                  }
                  size="sm"
                  onClick={() => inspect()}
                >
                  {w("全部记录", "All records")}
                </Button>
              </div>
              {running && (
                <Loader2
                  aria-label={w("处理中", "Processing")}
                  className="size-4 animate-spin text-muted-foreground"
                />
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
              <Select
                value={group}
                onValueChange={(value) => {
                  setGroup(value);
                  setView("all");
                }}
              >
                <SelectTrigger
                  className="w-full sm:w-72"
                  aria-label={w("问题分组", "Issue group")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">
                    {w("全部问题分组", "All issue groups")}
                  </SelectItem>
                  {groups.data?.items
                    .filter((g) => lane === "all" || g.review_lane === lane)
                    .map((g) => (
                      <SelectItem value={g.group_id} key={g.group_id}>
                        {g.subject_label || groupLabel(g.issue_type)} ·{" "}
                        {g.count}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
              <Button
                variant={lane === "ready" ? "secondary" : "ghost"}
                size="sm"
                onClick={() => {
                  inspect("ready");
                }}
              >
                {w("可批量审阅", "Prepared changes")}
              </Button>
              <Button
                variant={view === "accepted" ? "secondary" : "ghost"}
                size="sm"
                onClick={() => {
                  setLane("all");
                  setView("accepted");
                  setGroup("all");
                }}
              >
                {w("已确认", "Approved")}
              </Button>
            </div>
            <ErrorNotice error={groups.error} />
            {candidates.isLoading ? (
              <Skeleton className="m-5 h-36" />
            ) : !candidates.data?.pages[0].items.length ? (
              <div className="px-5 py-14 text-center">
                <div className="mx-auto mb-3 flex size-10 items-center justify-center rounded-full bg-muted">
                  {running ? (
                    <Loader2 className="size-5 animate-spin" />
                  ) : (
                    <Check className="size-5 text-muted-foreground" />
                  )}
                </div>
                <h3 className="text-sm font-medium">
                  {running
                    ? w("正在整理项目资料", "Preparing your sources")
                    : data.counts.processed > 0
                      ? w(
                          "当前筛选没有匹配记录",
                          "No records match these filters",
                        )
                      : w("还没有解析记录", "No records extracted yet")}
                </h3>
                <p className="mt-2 text-xs text-muted-foreground">
                  {running
                    ? w(
                        "可离开此页面，处理结果会自动保存。",
                        "You can leave this page. Progress is saved automatically.",
                      )
                    : w(
                        "分类、问题分组和审核状态共同决定结果，可调整筛选条件。空结果不代表工程校验已通过。",
                        "Category, issue group and review status are combined. Adjust filters to see other results. An empty result is not engineering approval.",
                      )}
                </p>
              </div>
            ) : (
              <ReviewRows
                key={`${id}:${lane}:${view}:${group}`}
                filters={{
                  review_lane: lane === "all" ? undefined : lane,
                  review_state: view === "all" ? undefined : view,
                  issue_group_id: group === "all" ? undefined : group,
                }}
                items={candidates.data.pages.flatMap((p) => p.items)}
                open={setCandidate}
                job={data}
                queryKey={queryKey}
              />
            )}
            {candidates.hasNextPage && (
              <Button
                variant="ghost"
                className="m-3"
                disabled={candidates.isFetchingNextPage}
                onClick={() => void candidates.fetchNextPage()}
              >
                {w("加载更多", "Load more")}
              </Button>
            )}
          </div>
        </TabsContent>
        <TabsContent value="commit">
          <div className="mb-5 rounded-lg border bg-card p-4">
            <h3 className="text-sm font-semibold">
              {w(
                "把准备好的变更提交到 CMDB",
                "Commit prepared changes to CMDB",
              )}
            </h3>
            <p className="mt-2 text-sm text-muted-foreground">
              {w(
                "先在识别结果中批量审阅可入库变更，再预览提交范围。未解决的型号与对象依赖不会因页面分类而被自动批准。",
                "Review prepared changes in batches, then preview the commit scope. Classifying a dependency never approves unresolved models or identities.",
              )}
            </p>
            <Button
              className="mt-3"
              variant="outline"
              onClick={() => inspect("ready")}
            >
              {w("查看可批量审阅的变更", "Review prepared changes")}
            </Button>
          </div>
          <CommitPanel job={data} queryKey={queryKey} />
        </TabsContent>
      </Tabs>
      <Evidence
        candidate={candidate}
        onChange={setCandidate}
        close={() => setCandidate(undefined)}
        queryKey={queryKey}
      />
      {mapping && (
        <Mapping
          key={mapping.section_id}
          section={mapping}
          job={data}
          project={project}
          close={() => setMapping(undefined)}
          done={() => {
            setMapping(undefined);
            void cache.invalidateQueries({ queryKey });
          }}
        />
      )}
    </section>
  );
}
function Evidence({
  candidate,
  onChange,
  close,
  queryKey,
}: {
  candidate?: Candidate;
  onChange: (candidate: Candidate) => void;
  close: () => void;
  queryKey: unknown[];
}) {
  const w = useWords();
  const [evidence, setEvidence] = useState<string>();
  const [reference, setReference] =
    useState<Candidate["content"]["field_evidence"][number]>();
  const data = useQuery({
    queryKey: [...queryKey, "evidence", evidence],
    enabled: !!candidate && !!evidence,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/evidence/{evidenceId}", {
          params: { path: { evidenceId: evidence! } },
        }),
      ),
  });
  return (
    <Sheet
      open={!!candidate}
      onOpenChange={(open) => {
        if (!open) {
          close();
          setEvidence(undefined);
          setReference(undefined);
        }
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>
            {w("记录与来源证据", "Record & source evidence")}
          </SheetTitle>
          <SheetDescription>
            {w(
              "原始值始终保留，标准化不会改写来源。",
              "Original values are retained. Normalization never rewrites the source.",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-5 px-5 pb-6">
          {candidate && (
            <CandidateReview
              key={`${candidate.candidate_id}:${candidate.revision}`}
              candidate={candidate}
              onChange={onChange}
              queryKey={queryKey}
            />
          )}
          {candidate?.content.warnings.map((x, i) => (
            <p key={i} className="text-sm text-destructive">
              {x}
            </p>
          ))}
          <details className="rounded-lg border">
            <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
              {w("逐字段来源证据", "Field-level source evidence")}
            </summary>
            <div className="divide-y">
              {candidate?.content.field_evidence.map((field, i) => (
                <button
                  key={i}
                  className="block w-full px-4 py-3 text-left hover:bg-muted/40"
                  onClick={() => {
                    setEvidence(field.project_evidence_ref || undefined);
                    setReference(
                      field.source_kind === "knowledge_pack"
                        ? field
                        : undefined,
                    );
                  }}
                >
                  <span className="text-xs text-muted-foreground">
                    {fieldLabel(field.field_path, w)}
                  </span>
                  <p className="mt-1 break-words text-sm">
                    {typeof (
                      field.normalized_value ??
                      field.raw_value ??
                      "—"
                    ) === "object"
                      ? JSON.stringify(
                          field.normalized_value ?? field.raw_value,
                        )
                      : String(
                          field.normalized_value ?? field.raw_value ?? "—",
                        )}
                  </p>
                </button>
              ))}
            </div>
          </details>
          {reference && (
            <div className="space-y-3 rounded-lg bg-muted/40 p-4">
              <h3 className="text-sm font-semibold">
                {String(
                  reference.resolved_locator.title ||
                    w("知识来源原文", "Knowledge source excerpt"),
                )}
              </h3>
              <p className="text-xs text-muted-foreground">
                {String(reference.resolved_locator.document_version || "")} ·{" "}
                {reference.resolved_locator.page
                  ? `${w("页", "Page")} ${String(reference.resolved_locator.page)}`
                  : String(reference.resolved_locator.section || "")}
              </p>
              <p className="whitespace-pre-wrap break-words text-sm leading-6">
                {typeof reference.raw_value === "string"
                  ? reference.raw_value
                  : JSON.stringify(reference.raw_value)}
              </p>
              {typeof reference.resolved_locator.canonical_url === "string" && (
                <a
                  href={reference.resolved_locator.canonical_url}
                  target="_blank"
                  rel="noreferrer"
                  className="text-xs text-primary underline"
                >
                  {w("查看官方来源", "Open official reference")} ↗
                </a>
              )}
              <p className="text-xs text-muted-foreground">
                {w(
                  "此处保留本次候选引用的原文快照；正式采用前仍需规则校验与人工审核。",
                  "This is the evidence snapshot cited by this candidate. Deterministic validation and review are still required.",
                )}
              </p>
            </div>
          )}
          <ErrorNotice error={data.error} />
          {data.isFetching && <Skeleton className="h-24" />}
          {evidence && data.data && (
            <div className="space-y-3 rounded-lg bg-muted/40 p-4">
              <h3 className="text-sm font-semibold">
                {w("原始证据", "Original evidence")}
              </h3>
              <p className="break-words text-xs text-muted-foreground">
                {JSON.stringify(data.data.locator)}
              </p>
              <pre className="whitespace-pre-wrap break-all text-sm">
                {JSON.stringify(data.data.raw_value, null, 2)}
              </pre>
            </div>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
const fieldNames: Record<string, [string, string]> = {
  display_name: ["设备名称", "Device name"],
  asset_type: ["设备类型", "Device type"],
  model_name: ["型号", "Model"],
  manufacturer: ["厂商", "Manufacturer"],
  serial_number: ["序列号", "Serial number"],
  asset_id: ["已有资产标识", "Existing asset ID"],
  rack_name: ["机柜", "Rack"],
  u_start: ["起始 U 位", "Start U"],
  u_height: ["高度 U", "Height U"],
  interface_name: ["接口", "Interface"],
  mac: ["MAC 地址", "MAC address"],
  address: ["IP 地址", "IP address"],
  cidr: ["网段", "CIDR"],
  network_name: ["网络名称", "Network"],
  endpoint_a: ["A 端", "Endpoint A"],
  endpoint_b: ["B 端", "Endpoint B"],
  cable_type: ["线缆类型", "Cable type"],
  length_mm: ["长度 (mm)", "Length (mm)"],
  component_type: ["组件类型", "Component type"],
  parent_asset_id: ["所属资产标识", "Parent asset ID"],
  slot_name: ["槽位", "Slot"],
  os_family: ["操作系统", "OS family"],
  image_digest: ["镜像摘要", "Image digest"],
  firmware_version: ["固件版本", "Firmware version"],
  power_w: ["功率 (W)", "Power (W)"],
  power_feed: ["供电支路", "Power feed"],
};
const fieldLabel = (key: string, w: (zh: string, en: string) => string) =>
  fieldNames[key] ? w(...fieldNames[key]) : key.replace(/^source\./, "");
const fields = [
  "display_name",
  "asset_type",
  "model_name",
  "manufacturer",
  "serial_number",
  "asset_id",
  "rack_name",
  "rack_id",
  "mounting_face",
  "relationship_action",
  "port_name",
  "port_kind",
  "supported_speed_bps",
  "interface_kind",
  "network_purpose",
  "u_start",
  "u_height",
  "interface_name",
  "mac",
  "address",
  "cidr",
  "network_name",
  "endpoint_a",
  "endpoint_b",
  "cable_type",
  "length_mm",
  "component_type",
  "parent_asset_id",
  "slot_name",
  "os_family",
  "image_digest",
  "firmware_version",
  "power_w",
  "power_feed",
];
function Mapping({
  section,
  job,
  project,
  close,
  done,
}: {
  section: Section;
  job: Import;
  project: string;
  close: () => void;
  done: () => void;
}) {
  const w = useWords();
  const [name, setName] = useState(section.name);
  const [intent, setIntent] = useState<Schemas["KickoffIntent"]>(
    section.mapping_suggestion?.intent ?? "asset_inventory",
  );
  const [mapping, setMapping] = useState<Record<string, string>>(() =>
    Object.fromEntries(
      (section.mapping_suggestion?.fields ?? []).map((f) => [
        f.source_column,
        f.target_field_path,
      ]),
    ),
  );
  const [region, setRegion] = useState<
    Schemas["KickoffSourceRegion"] | undefined
  >(section.mapping_suggestion?.source_region);
  const columns = region
    ? Array.from(
        {
          length: Math.max(
            0,
            Math.min(200, region.column_end - region.column_start + 1),
          ),
        },
        (_, i) => `column_${region.column_start + i}`,
      )
    : [...new Set([...section.headers, ...Object.keys(mapping)])];
  const [profile, setProfile] = useState("new");
  const profiles = useQuery({
    queryKey: ["kickoff", project, "mappings"],
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/mapping-profiles", {
          params: { query: { project_id: project, limit: 200 } },
        }),
      ),
  });
  const save = useMutation({
    mutationFn: async () => {
      const revision =
        profile === "new"
          ? unwrap(
              await api.POST("/kickoff/mapping-profiles", {
                params: { header: headers() },
                body: {
                  project_id: project,
                  display_name: name,
                  intent,
                  source_region: region,
                  fields: Object.entries(mapping)
                    .filter(
                      ([column, v]) => v !== "none" && columns.includes(column),
                    )
                    .map(([source_column, target_field_path]) => ({
                      ...(section.mapping_suggestion?.fields.find(
                        (f) =>
                          f.source_column === source_column &&
                          f.target_field_path === target_field_path,
                      ) ?? { normalizer: "trim" as const }),
                      source_column,
                      target_field_path,
                    })),
                },
              }),
            ).mapping_revision_id
          : profile;
      return unwrap(
        await api.POST("/kickoff/imports/{importId}/mapping", {
          params: { path: { importId: job.import_id }, header: headers() },
          body: {
            expected_revision: job.revision,
            mapping_revision_ids: [
              ...new Set([...job.versions.mapping_revision_ids, revision]),
            ],
          },
        }),
      );
    },
    onSuccess: done,
  });
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) close();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>{w("字段映射", "Column mapping")}</SheetTitle>
          <SheetDescription>
            {section.name} ·{" "}
            {w(
              "保存为项目内可复用规则，重新生成候选，保留原始证据。",
              "Save a reusable project rule. Rebuild candidates while preserving original evidence.",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-5 px-5 pb-6">
          {section.mapping_suggestion && (
            <div className="rounded-md border bg-muted/30 p-3 text-sm">
              <p>
                {w(
                  "已识别映射建议，确认后应用到整个数据区域。",
                  "Suggested mapping — confirm to apply to the full data region.",
                )}
              </p>
              {section.mapping_suggestion.source_region && (
                <p className="mt-1 font-mono text-muted-foreground">
                  {section.mapping_suggestion.source_region.sheet} · R
                  {section.mapping_suggestion.source_region.data_start}:R
                  {section.mapping_suggestion.source_region.data_end} · C
                  {section.mapping_suggestion.source_region.column_start}:C
                  {section.mapping_suggestion.source_region.column_end}
                </p>
              )}
              {section.mapping_suggestion.warnings.map((warning, i) => (
                <p key={i} className="mt-1 text-muted-foreground">
                  {warning}
                </p>
              ))}
            </div>
          )}
          <Label>{w("映射规则", "Mapping profile")}</Label>
          <Select value={profile} onValueChange={setProfile}>
            <SelectTrigger aria-label={w("映射规则", "Mapping profile")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="new">
                {w("新建字段映射", "Create a mapping")}
              </SelectItem>
              {profiles.data?.items.map((p) => (
                <SelectItem
                  key={p.mapping_revision_id}
                  value={p.mapping_revision_id}
                >
                  {p.display_name} · v{p.revision}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {profile === "new" && (
            <>
              <div className="space-y-2">
                <Label htmlFor="mapping-name">
                  {w("规则名称", "Profile name")}
                </Label>
                <Input
                  id="mapping-name"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label>{w("资料用途", "Source intent")}</Label>
                <Select
                  value={intent}
                  onValueChange={(v) =>
                    setIntent(v as Schemas["KickoffIntent"])
                  }
                >
                  <SelectTrigger aria-label={w("资料用途", "Source intent")}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {(
                      [
                        ["asset_inventory", w("设备清单", "Asset inventory")],
                        ["rack_placement", w("上架位置", "Rack placement")],
                        [
                          "physical_connectivity",
                          w("物理连接", "Physical connections"),
                        ],
                        ["ip_plan", w("现有 IP 计划", "Existing IP plan")],
                        ["hardware_inventory", w("硬件组件", "Components")],
                        [
                          "provisioning_target",
                          w("装机目标", "Provisioning targets"),
                        ],
                        ["power_plan", w("供电计划", "Power plan")],
                      ] as const
                    ).map(([k, v]) => (
                      <SelectItem value={k} key={k}>
                        {v}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <details className="rounded-md border p-3" open={!!region}>
                <summary className="cursor-pointer text-sm font-medium">
                  {w(
                    "多表头 / 独立数据区域",
                    "Multiple headers / separate table region",
                  )}
                </summary>
                <div className="mt-3 space-y-3">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      setRegion(
                        region
                          ? undefined
                          : {
                              source_document_id: section.source_document_id,
                              sheet: section.name,
                              header_start: 1,
                              header_end: 1,
                              data_start: 2,
                              data_end: Math.max(2, section.row_count + 1),
                              column_start: 1,
                              column_end: Math.max(1, section.headers.length),
                            },
                      )
                    }
                  >
                    {region
                      ? w("恢复默认解析", "Use default interpretation")
                      : w("指定数据区域", "Specify a table region")}
                  </Button>
                  {region && (
                    <div className="grid grid-cols-2 gap-3">
                      <div className="col-span-2 space-y-1">
                        <Label htmlFor="region-sheet">
                          {w(
                            "Sheet（CSV 填 CSV）",
                            "Sheet (CSV for CSV files)",
                          )}
                        </Label>
                        <Input
                          id="region-sheet"
                          value={region.sheet}
                          onChange={(e) =>
                            setRegion({ ...region, sheet: e.target.value })
                          }
                        />
                      </div>
                      {(
                        [
                          ["header_start", w("表头起始行", "First header row")],
                          ["header_end", w("表头结束行", "Last header row")],
                          ["data_start", w("数据起始行", "First data row")],
                          ["data_end", w("数据结束行", "Last data row")],
                          ["column_start", w("起始列", "First column")],
                          ["column_end", w("结束列", "Last column")],
                        ] as const
                      ).map(([key, label]) => (
                        <div className="space-y-1" key={key}>
                          <Label htmlFor={`region-${key}`}>{label}</Label>
                          <Input
                            id={`region-${key}`}
                            type="number"
                            min={1}
                            value={region[key]}
                            onChange={(e) =>
                              setRegion({
                                ...region,
                                [key]: Number(e.target.value),
                              })
                            }
                          />
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              </details>
              <div className="space-y-3">
                {columns.map((h, i) => (
                  <div
                    key={i}
                    className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] items-center gap-3"
                  >
                    <Label className="break-words">{h}</Label>
                    <Select
                      value={mapping[h] || "none"}
                      onValueChange={(v) => setMapping({ ...mapping, [h]: v })}
                    >
                      <SelectTrigger aria-label={h}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="_ignore">
                          {w(
                            "仅保留证据，不提取事实",
                            "Evidence only, no fact",
                          )}
                        </SelectItem>
                        <SelectItem value="none">
                          {w(
                            "保留原值 / 自动识别",
                            "Keep original / Auto-detect",
                          )}
                        </SelectItem>
                        {fields.map((f) => (
                          <SelectItem key={f} value={f}>
                            {fieldLabel(f, w)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                ))}
              </div>
            </>
          )}
          <ErrorNotice error={profiles.error || save.error} />
          <Button
            className="w-full"
            disabled={
              save.isPending ||
              (profile === "new" &&
                (!name.trim() ||
                  !Object.values(mapping).some((v) => v !== "none")))
            }
            onClick={() => save.mutate()}
          >
            {save.isPending && <Loader2 className="animate-spin" />}
            {w("保存并重新解析", "Apply and reprocess")}
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  );
}
