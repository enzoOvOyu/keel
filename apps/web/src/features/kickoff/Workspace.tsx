import { RecognitionReference } from "./RecognitionKnowledge";
import {
  evidencePreview,
  sourceAddress,
  SourceEvidence,
} from "./SourceEvidence";
import { BulkModelMatch } from "./BulkModelMatch";
import type { RowSelectionState } from "@tanstack/react-table";
import { EquipmentProfiles, useEquipmentProfiles } from "./EquipmentProfiles";
import { KickoffOverview } from "./Overview";
import { KickoffLayout } from "./Layout";
import { activeAdoption, ReviewTasks, useAdoption } from "./ReviewTasks";
import { ConnectionDecision, isConnectionDecision } from "./ConnectionDecision";
import { ReferenceCleanup } from "./ReferenceCleanup";
import { FilteredSourceRecords } from "./FilteredSourceRecords";
import {
  ImportOutcome,
  engineeringGroups,
  recognitionIssues,
  type EngineeringClasses,
} from "./ImportOutcome";
import {
  reviewLaneLabels,
  sourceEndpointGroup,
  type ReviewLane,
} from "./review-lanes";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { useDeferredValue, useRef, useState, type ReactNode } from "react";
import { ReviewRows, CandidateReview } from "./Review";
import {
  Link,
  useSearchParams,
  useLocation,
  useNavigate,
  useParams,
  Navigate,
} from "@/routing";
import {
  useMutation,
  useQuery,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  Upload,
  FileSpreadsheet,
  FileText,
  Check,
  Loader2,
  Ellipsis,
  CircleAlert,
  ChevronRight,
  ChevronsUpDown,
  Layers3,
  ScanLine,
  X,
} from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Card } from "@keel/ui/components/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@keel/ui/components/dropdown-menu";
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
const sourceFieldNames: Record<string, [string, string]> = {
  "device.name": ["设备名称", "Device name"],
  "device.model": ["设备型号", "Device model"],
  "device.manufacturer": ["设备厂商", "Device manufacturer"],
  "device.role": ["设备角色", "Device role"],
  "device.role_code": ["设备角色代码", "Device role code"],
  "endpoint_a.device": ["A 端设备", "A-side device"],
  "endpoint_a.port": ["A 端端口", "A-side port"],
  "endpoint_a.module.model": ["A 端模块型号", "A-side module model"],
  "endpoint_b.device": ["B 端设备", "B-side device"],
  "endpoint_b.port": ["B 端端口", "B-side port"],
  "endpoint_b.module.model": ["B 端模块型号", "B-side module model"],
  "cable.model": ["线缆型号", "Cable model"],
  "cable.length": ["线缆长度", "Cable length"],
  "location.rack": ["机柜编号", "Rack number"],
  "location.u_start": ["起始 U 位", "Start U"],
  "material.model": ["物料型号", "Material model"],
  "material.quantity": ["物料数量", "Material quantity"],
};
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
function State({
  state,
  incomplete = false,
}: {
  state: string;
  incomplete?: boolean;
}) {
  const w = useWords();
  const names: Record<string, string> = {
    uploaded: w("待开始", "Ready to start"),
    scanning: w("安全扫描", "Scanning"),
    extracting: w("读取资料", "Extracting"),
    normalizing: w("标准化", "Normalizing"),
    awaiting_review: w("待审核", "Awaiting review"),
    committing: w("正在入库", "Committing"),
    partially_committed: w("部分入库", "Partially committed"),
    cancelled: w("已取消", "Cancelled"),
    failed: w("处理失败", "Failed"),
    committed: w("已入库", "Committed"),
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
      {incomplete && state === "awaiting_review"
        ? w("部分识别未完成", "Recognition incomplete")
        : names[state] || state}
    </Badge>
  );
}
export function KickoffWorkspace() {
  const navigate = useNavigate();
  const pathname = useLocation().pathname;
  const overview = pathname === "/kickoff/sources";
  const uploading = pathname === "/kickoff/imports";
  const route = useParams<{ importId: string }>();
  const w = useWords();
  const scope = useEngineering();
  const { session } = useSession();
  const engineering = useEngineering();
  const can = (permission: string) =>
    !!engineering.data?.permissions.includes(permission);
  const [params, setParams] = useSearchParams();
  const legacyId = params.get("import");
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
    refetchInterval: (query) =>
      !overview &&
      !uploading &&
      query.state.data?.pages.some((page) =>
        page.items.some((item) => active(item.state)),
      )
        ? 4000
        : false,
  });
  const importItems = imports.data?.pages.flatMap((page) => page.items) || [];
  const id =
    route.importId ||
    params.get("task") ||
    legacyId ||
    (!overview && !uploading ? importItems[0]?.import_id : undefined);
  const selectTask = (importId: string) => {
    if (id === importId) return;
    if (route.importId) {
      const next = new URLSearchParams({ task: importId });
      if (params.get("view") === "processing") next.set("view", "processing");
      navigate(`/kickoff/results?${next}`);
      return;
    }
    setParams((previous) => {
      const next = new URLSearchParams(previous);
      if (next.get("view") !== "processing") next.delete("view");
      for (const name of ["lane", "status", "group"]) next.delete(name);
      next.set("task", importId);
      return next;
    });
  };
  if (legacyId)
    return (
      <Navigate
        replace
        to={`/kickoff/results/${encodeURIComponent(legacyId)}${params.get("view") ? `?view=${encodeURIComponent(params.get("view")!)}` : ""}`}
      />
    );
  return (
    <KickoffLayout
      title={
        overview
          ? w("智能资料导入开局", "Intelligent source kickoff")
          : uploading
            ? w("资料导入", "Source imports")
            : w("识别工作区", "Recognition workspace")
      }
      description={
        overview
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
              )
      }
    >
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
      ) : !overview && !uploading ? (
        <Card
          className="min-w-0 gap-0 p-4 lg:p-5"
          aria-label={w("任务详情", "Task details")}
        >
          {id ? (
            <ImportDetail
              key={key.join(":") + id}
              id={id}
              project={project}
              queryKey={key}
              renderTaskMenu={(name) => (
                <RecognitionTaskMenu
                  id={id}
                  name={name}
                  items={importItems}
                  onSelect={selectTask}
                  onLoadMore={
                    imports.hasNextPage
                      ? () => void imports.fetchNextPage()
                      : undefined
                  }
                  loadingMore={imports.isFetchingNextPage}
                />
              )}
            />
          ) : imports.isLoading ? (
            <Skeleton className="h-72" />
          ) : (
            <div className="flex min-h-72 flex-col items-center justify-center gap-3 text-center">
              <FileSpreadsheet className="size-8 text-muted-foreground" />
              <p className="text-sm text-muted-foreground">
                {w(
                  "上传资料后，最新识别任务会自动显示在这里。",
                  "Upload sources to see the latest recognition task here.",
                )}
              </p>
              <Button asChild variant="outline">
                <Link to="/kickoff/imports">
                  {w("导入资料", "Import sources")}
                </Link>
              </Button>
            </div>
          )}
        </Card>
      ) : (
        <>
          {overview && (
            <KickoffOverview
              key={key.join(":")}
              project={project}
              imports={imports.data?.pages.flatMap((p) => p.items) || []}
              loading={imports.isLoading}
              canUpload={can("kickoff.import.create")}
            />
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
    </KickoffLayout>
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
  const [equipmentProfiles, setEquipmentProfiles] =
    useEquipmentProfiles(project);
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
            header: headers(
              stableKey(
                `import:${mode}:${equipmentProfiles.join(",")}:${ids.join(",")}`,
              ),
            ),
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
            equipment_profiles: equipmentProfiles,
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
          <div className="mb-5">
            <EquipmentProfiles
              value={equipmentProfiles}
              onChange={setEquipmentProfiles}
              disabled={mutation.isPending}
            />
          </div>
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
function RecognitionTaskMenu({
  id,
  name,
  items,
  onSelect,
  onLoadMore,
  loadingMore,
}: {
  id: string;
  name?: string;
  items: Import[];
  onSelect: (id: string) => void;
  onLoadMore?: () => void;
  loadingMore: boolean;
}) {
  const w = useWords();
  const title =
    name ||
    items.find((item) => item.import_id === id)?.display_name ||
    w("选择识别任务", "Choose a recognition task");
  return (
    <h2 className="min-w-0">
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            className="-ml-2 h-auto max-w-[calc(100%+0.5rem)] justify-start px-2 py-1.5 text-base font-semibold"
            aria-label={w(
              `切换识别任务：${title}`,
              `Switch recognition task: ${title}`,
            )}
            title={title}
          >
            <span className="min-w-0 truncate">{title}</span>
            <ChevronsUpDown
              aria-hidden="true"
              className="size-4 text-muted-foreground"
            />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent
          align="start"
          className="w-80 max-w-[calc(100vw-2rem)]"
        >
          <DropdownMenuRadioGroup value={id} onValueChange={onSelect}>
            {items.map((item) => (
              <DropdownMenuRadioItem
                key={item.import_id}
                value={item.import_id}
                textValue={item.display_name}
                className="items-start py-2 data-[state=checked]:bg-primary/8 data-[state=checked]:text-primary"
              >
                <div className="min-w-0 flex-1">
                  <span className="block break-words font-medium">
                    {item.display_name}
                  </span>
                  <time
                    className="mt-0.5 block text-xs text-muted-foreground"
                    dateTime={item.created_at}
                  >
                    {new Date(item.created_at).toLocaleString()}
                  </time>
                </div>
                <State
                  state={item.state === "completed" ? "committed" : item.state}
                  incomplete={recognitionIssues(item).length > 0}
                />
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
          {onLoadMore && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                disabled={loadingMore}
                onSelect={(event) => {
                  event.preventDefault();
                  onLoadMore();
                }}
              >
                {loadingMore && (
                  <Loader2 aria-hidden="true" className="animate-spin" />
                )}
                {w("更多任务", "More tasks")}
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </h2>
  );
}

function ImportDetail({
  id,
  project,
  queryKey,
  renderTaskMenu,
}: {
  id: string;
  project: string;
  queryKey: unknown[];
  renderTaskMenu: (name?: string) => ReactNode;
}) {
  const w = useWords();
  const navigate = useNavigate();
  const engineering = useEngineering();
  const can = (permission: string) =>
    !!engineering.data?.permissions.includes(permission);
  const cache = useQueryClient();
  const [detailParams, setDetailParams] = useSearchParams();
  const [selection, setSelection] = useState<RowSelectionState>({});
  const requestedPanel =
    detailParams.get("view") === "commit"
      ? "records"
      : detailParams.get("view") || "outcome";
  const panel = ["outcome", "records", "processing"].includes(requestedPanel)
    ? requestedPanel
    : "outcome";
  const setPanel = (value: string) =>
    setDetailParams((previous) => {
      const next = new URLSearchParams(previous);
      next.set("view", value);
      return next;
    });
  const requestedLane = detailParams.get("lane") || "all";
  const lane = (
    [
      "attention",
      "dependency",
      "reference",
      "ready",
      "closed",
      "processing",
    ].includes(requestedLane)
      ? requestedLane
      : "all"
  ) as ReviewLane | "all";
  const requestedState = detailParams.get("status") || "all";
  const view = (
    [
      "suggested",
      "needs_input",
      "accepted",
      "rejected",
      "blocked",
      "unresolved",
    ].includes(requestedState)
      ? requestedState
      : "all"
  ) as Schemas["KickoffReviewState"] | "all";
  const group = detailParams.get("group") || "all";
  const setFilters = (
    nextFilters: { lane?: string; status?: string; group?: string },
    showRecords = false,
  ) => {
    setSelection({});
    setDetailParams((previous) => {
      const next = new URLSearchParams(previous);
      for (const [key, value] of Object.entries(nextFilters)) {
        if (value === "all") next.delete(key);
        else if (value) next.set(key, value);
      }
      if (showRecords) next.set("view", "records");
      return next;
    });
  };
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
  const adoption = useAdoption(id, !!job.data && job.data.state !== "uploaded");
  const adoptionState = adoption.data?.items.find((t) =>
    activeAdoption(t.state),
  )?.state;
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
  const queueLane =
    panel === "outcome" ? "attention" : lane === "all" ? undefined : lane;
  const [decisionSearch, setDecisionSearch] = useState("");
  const queueSearch = useDeferredValue(
    panel === "outcome" ? decisionSearch.trim() : "",
  );
  const [decisionResult, setDecisionResult] =
    useState<Schemas["KickoffReconcileResult"]>();
  const groups = useInfiniteQuery({
    queryKey: [
      ...queryKey,
      id,
      "review-groups",
      job.data?.review_revision,
      queueLane,
      queueSearch,
    ],
    enabled: !!job.data && !running && panel !== "processing",
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/review-queues", {
          signal,
          params: {
            query: {
              project_id: project,
              deployment_id: job.data?.scope.deployment_id || undefined,
              import_id: id,
              review_lane: queueLane,
              q: queueSearch || undefined,
              cursor: pageParam,
              limit: 24,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const groupRows = groups.data?.pages.flatMap((page) => page.items) ?? [];
  const listedGroup = groupRows.find((row) => row.group_id === group);
  const selectedGroup = useQuery({
    queryKey: [
      ...queryKey,
      id,
      "review-group",
      group,
      job.data?.review_revision,
    ],
    enabled:
      !!job.data &&
      !running &&
      panel === "records" &&
      group.startsWith(id + ":") &&
      !listedGroup,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/review-queues", {
          signal,
          params: {
            query: {
              project_id: project,
              deployment_id: job.data?.scope.deployment_id || undefined,
              import_id: id,
              group_id: group,
              limit: 1,
            },
          },
        }),
      ).items[0] ?? null,
  });
  const currentGroup = listedGroup ?? selectedGroup.data ?? undefined;
  const groupLabel = (code: string) =>
    (
      ({
        SCENARIO_INPUT_REQUIRED: w(
          "待识别或场景参考资料",
          "Uninterpreted or scenario source",
        ),
        NAMING_INFERENCE_CONFIRMATION_REQUIRED: w(
          "确认设备命名中的位置规律",
          "Confirm naming-based locations",
        ),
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
        SOURCE_PORT_MULTIPLE_PEERS: w(
          "同一端口有多个对端",
          "Multiple peers on one port",
        ),
        source_endpoint_review: w("确认端点设备", "Confirm endpoint device"),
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
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/candidates", {
          signal,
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
            equipment_profiles: old.equipment_profiles || [],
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
  if (!job.data)
    return (
      <section className="space-y-5">
        {renderTaskMenu()}
        {job.isLoading ? (
          <Skeleton className="h-64" />
        ) : (
          <ErrorNotice error={job.error} retry={() => void job.refetch()} />
        )}
      </section>
    );
  const data = job.data;
  const mappingSection = currentGroup?.group_id.startsWith(
    id + ":unmapped-region:",
  )
    ? sections.data?.items.find((section) =>
        currentGroup.group_id.endsWith(":" + section.section_id),
      )
    : undefined;
  const inspect = (nextLane?: ReviewLane, nextGroup?: string) =>
    setFilters(
      { lane: nextLane || "all", group: nextGroup || "all", status: "all" },
      true,
    );
  const endpointReviewCount =
    (
      data.engineering_summary?.source_endpoint_review as
        { count?: number } | undefined
    )?.count ?? 0;
  const candidateRows = candidates.data?.pages.flatMap((p) => p.items) || [];
  const selectedRows = candidateRows.filter(
    (c) =>
      selection[c.candidate_id] &&
      !c.committed_at &&
      !["accepted", "rejected", "superseded"].includes(c.review_state),
  );
  const visibleSelection: RowSelectionState = Object.fromEntries(
    selectedRows.map((c) => [c.candidate_id, true]),
  );
  const filters = {
    review_lane: lane === "all" ? undefined : lane,
    review_state: view === "all" ? undefined : view,
    issue_group_id: group === "all" ? undefined : group,
  };
  const selectedClass = engineeringGroups.find(
    ([key]) => group === `engineering:${key}`,
  )?.[0];
  const engineeringClasses = data.engineering_summary?.engineering_classes as
    EngineeringClasses | undefined;
  const filtered = lane !== "all" || group !== "all" || view !== "all";
  const laneLabels = [
    ["all", w("全部识别信息", "All extracted data")],
    ...Object.entries(reviewLaneLabels(w)),
  ] as [ReviewLane | "all", string][];
  const laneCounts =
    group === "all" && view === "all" ? data.review_summary : undefined;
  return (
    <section className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0 flex-1 basis-56">
          {renderTaskMenu(data.display_name)}
          <time
            className="block text-xs text-muted-foreground"
            dateTime={data.created_at}
          >
            {new Date(data.created_at).toLocaleString()}
          </time>
        </div>
        <div className="flex items-center gap-2">
          <State
            state={data.state === "completed" ? "committed" : data.state}
            incomplete={
              !!data.review_summary?.processing ||
              data.ai_state === "unavailable" ||
              recognitionIssues(data).length > 0
            }
          />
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
                  "智能识别尚未开启。原文已保存，未识别内容不需要你逐条判断。",
                  "Recognition is disabled. Source files are retained; uninterpreted rows are not human decisions.",
                )
              : w(
                  "智能识别尚未完成。已提取信息保留，未完成部分需要恢复识别，无需人工逐条核对。",
                  "Recognition is incomplete. Extracted data is retained; resume recognition instead of reviewing uninterpreted rows manually.",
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
              {data.failure.message || data.failure.code}
            </p>
          </div>
        </div>
      )}
      <Tabs
        activationMode="manual"
        value={
          (running && data.state !== "committing") || data.state === "uploaded"
            ? "processing"
            : panel
        }
        onValueChange={setPanel}
      >
        <TabsList className="mb-5 flex h-auto w-full flex-wrap justify-start">
          <TabsTrigger
            value="outcome"
            disabled={
              (running && data.state !== "committing") ||
              data.state === "uploaded"
            }
          >
            {w("识别概览", "Overview")}
          </TabsTrigger>
          <TabsTrigger
            value="records"
            disabled={
              (running && data.state !== "committing") ||
              data.state === "uploaded"
            }
          >
            {w("工程数据", "Engineering data")}
          </TabsTrigger>
          <TabsTrigger value="processing">
            {w("资料来源", "Source files")}
          </TabsTrigger>
        </TabsList>
        {panel !== "processing" &&
          (adoptionState ||
            panel !== "records" ||
            !(isConnectionDecision(currentGroup) || mappingSection)) &&
          (!running || data.state === "committing") && (
            <div className="mb-5 rounded-xl border bg-card px-4 py-3.5 sm:px-5">
              <ReviewTasks
                importId={id}
                queryKey={queryKey}
                job={data}
                tasks={adoption}
                scopeLabel={
                  panel === "records"
                    ? selectedRows.length
                      ? undefined
                      : filtered
                        ? w(
                            "范围：当前筛选的全部记录",
                            "Scope: all records matching the filters",
                          )
                        : w(
                            "范围：本批资料全部候选",
                            "Scope: all candidates in this import",
                          )
                    : w(
                        "范围：本批资料全部候选",
                        "Scope: all candidates in this import",
                      )
                }
                input={
                  panel === "records"
                    ? selectedRows.length
                      ? {
                          items: selectedRows.map((c) => ({
                            candidate_id: c.candidate_id,
                            expected_revision: c.revision,
                          })),
                        }
                      : { filters }
                    : { filters: {} }
                }
                label={
                  panel === "records" && selectedRows.length
                    ? w(
                        `确认所选 ${selectedRows.length} 条候选`,
                        `Confirm ${selectedRows.length} selected candidates`,
                      )
                    : w("选择全部", "Select all")
                }
              />
            </div>
          )}
        <TabsContent value="outcome">
          <ErrorNotice
            error={groups.error}
            retry={() => void groups.refetch()}
          />
          <div className="space-y-5">
            <ImportOutcome
              job={data}
              groups={groupRows}
              loading={groups.isLoading}
              more={groups.hasNextPage}
              loadingMore={groups.isFetchingNextPage}
              loadMore={() => void groups.fetchNextPage()}
              search={decisionSearch}
              onSearchChange={setDecisionSearch}
              inspect={inspect}
              recover={() => reprocess.mutate()}
              recovering={reprocess.isPending}
              canRecover={
                can("kickoff.import.create") && !!files.data && !running
              }
            />
          </div>
        </TabsContent>
        <TabsContent value="processing" className="space-y-4">
          <FilteredSourceRecords
            key={id}
            importId={id}
            count={Number(data.engineering_summary?.filtered_sources || 0)}
            reviewRevision={data.review_revision}
            queryKey={queryKey}
            inspect={setCandidate}
          />
          {files.isPending && <Skeleton className="h-20 rounded-xl" />}
          {files.data?.items.length === 0 && (
            <p className="rounded-xl border px-5 py-8 text-center text-sm text-muted-foreground">
              {w("暂无来源文件", "No source file")}
            </p>
          )}
          {files.data?.items.map((file) => {
            const sheets = sections.data?.items.filter(
              (section) =>
                section.source_document_id === file.source_document_id,
            );
            return (
              <article
                key={file.source_document_id}
                className="overflow-hidden rounded-xl border bg-card"
              >
                <div className="flex flex-wrap items-center gap-3 border-b px-4 py-3.5">
                  <FileSpreadsheet
                    aria-hidden="true"
                    className="size-5 shrink-0 text-primary"
                  />
                  <h3 className="min-w-0 flex-1 break-words text-sm font-semibold">
                    {file.filename}
                  </h3>
                  {running && (
                    <span
                      role="status"
                      className="flex items-center gap-1.5 text-xs text-muted-foreground"
                    >
                      <Loader2
                        aria-hidden="true"
                        className="size-3.5 animate-spin"
                      />
                      {w("后台识别中", "Processing in background")}
                    </span>
                  )}
                  {file.scan_state !== "scan_passed" && (
                    <State state={file.scan_state} />
                  )}
                  <State state={file.parse_state} />
                </div>
                <div className="space-y-3 p-4">
                  {file.failure && (
                    <p className="break-words text-sm text-destructive">
                      {file.failure.message}
                    </p>
                  )}
                  {sections.isPending && <Skeleton className="h-12" />}
                  {sheets?.length === 0 && !file.failure && (
                    <p className="text-sm text-muted-foreground">
                      {running
                        ? w(
                            "识别区段将在准备好后显示",
                            "Sections appear as they are recognized",
                          )
                        : w("暂无已识别区段", "No recognized sections")}
                    </p>
                  )}
                  {sheets?.map((section) => (
                    <SourceSection
                      key={section.section_id}
                      section={section}
                      onCorrect={
                        can("kickoff.import.create") &&
                        !running &&
                        ["awaiting_review", "failed"].includes(data.state)
                          ? () => setMapping(section)
                          : undefined
                      }
                    />
                  ))}
                </div>
              </article>
            );
          })}
        </TabsContent>
        <TabsContent value="records">
          <div className="overflow-hidden rounded-xl border bg-card">
            <h3 className="sr-only">
              {w("工程数据预览", "Engineering data preview")}
            </h3>
            <div className="flex flex-wrap items-center gap-2 border-b bg-muted/15 px-4 py-3">
              <Select
                value={lane}
                onValueChange={(v) =>
                  setFilters({
                    lane: v,
                    group: group.startsWith("engineering:") ? group : "all",
                  })
                }
              >
                <SelectTrigger
                  className="w-44"
                  aria-label={w("结果分类", "Result category")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {laneLabels.map(([key, label]) => (
                    <SelectItem key={key} value={key}>
                      {label}
                      {key !== "all" && laneCounts
                        ? ` · ${laneCounts[key] ?? 0}`
                        : ""}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                value={group}
                onValueChange={(v) => setFilters({ group: v })}
              >
                <SelectTrigger
                  className="w-64"
                  aria-label={w(
                    "工程与问题分组",
                    "Engineering and issue groups",
                  )}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">
                    {w("全部分组", "All groups")}
                  </SelectItem>
                  {engineeringGroups.map(([key, zh, en]) => (
                    <SelectItem value={`engineering:${key}`} key={key}>
                      {w(zh, en)}
                    </SelectItem>
                  ))}
                  {group === "topology:assembly" && (
                    <SelectItem value="topology:assembly">
                      {w("待采用或入库的整柜装配", "Pending rack assemblies")}
                    </SelectItem>
                  )}
                  {group === "topology:endpoints" && (
                    <SelectItem value="topology:endpoints">
                      {w("待确认的端接对端", "Pending connection endpoints")}
                    </SelectItem>
                  )}
                  {(endpointReviewCount > 0 || group === sourceEndpointGroup) &&
                    (lane === "all" || lane === "attention") && (
                      <SelectItem value={sourceEndpointGroup}>
                        {w("外联对端身份待确认", "Confirm external endpoints")}{" "}
                        · {endpointReviewCount}
                      </SelectItem>
                    )}
                  {!listedGroup && currentGroup && (
                    <SelectItem value={currentGroup.group_id}>
                      {currentGroup.subject_label ||
                        groupLabel(currentGroup.issue_type)}{" "}
                      · {currentGroup.count}
                    </SelectItem>
                  )}
                  {groupRows
                    .filter(
                      (g) =>
                        (g.issue_type !== sourceEndpointGroup ||
                          g.group_id === group) &&
                        (lane === "all" || g.review_lane === lane),
                    )
                    .map((g) => (
                      <SelectItem value={g.group_id} key={g.group_id}>
                        {g.subject_label || groupLabel(g.issue_type)} ·{" "}
                        {g.count}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
              <Select
                value={view}
                onValueChange={(v) => setFilters({ status: v })}
              >
                <SelectTrigger
                  className="w-40"
                  aria-label={w("处理状态", "Processing status")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {[
                    ["all", w("全部处理状态", "All statuses")],
                    ["suggested", w("未采用候选", "Unadopted candidates")],
                    ["needs_input", w("待处理", "Pending action")],
                    ["accepted", w("已采用", "Adopted")],
                    ["rejected", w("已忽略", "Ignored")],
                    ["blocked", w("存在冲突", "Blocked")],
                    ["unresolved", w("尚未确定", "Unresolved")],
                  ].map(([key, label]) => (
                    <SelectItem value={key} key={key}>
                      {label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <div className="ml-auto">
                <BulkModelMatch
                  job={data}
                  reprocess={
                    can("kickoff.import.create") && files.data && !running
                      ? () => reprocess.mutate()
                      : undefined
                  }
                  reprocessing={reprocess.isPending}
                />
              </div>
              {lane === "reference" && (
                <ReferenceCleanup
                  importId={id}
                  groupId={group === "all" ? undefined : group}
                  count={
                    group === "all"
                      ? (data.review_summary?.reference ?? 0)
                      : selectedClass
                        ? (engineeringClasses?.[selectedClass]
                            ?.source_reference ?? 0)
                        : (currentGroup?.count ?? 0)
                  }
                />
              )}
              {filtered && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    setFilters({ lane: "all", group: "all", status: "all" })
                  }
                >
                  <X className="size-3.5" />
                  {w("清除筛选", "Clear filters")}
                </Button>
              )}
            </div>
            {mappingSection &&
              can("kickoff.import.create") &&
              ["awaiting_review", "failed"].includes(data.state) && (
                <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
                  <p className="text-sm font-medium">{mappingSection.name}</p>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setMapping(mappingSection)}
                  >
                    {w("映射此区域", "Map this source region")}
                  </Button>
                </div>
              )}
            {currentGroup && isConnectionDecision(currentGroup) && (
              <ConnectionDecision
                key={currentGroup.group_id}
                group={currentGroup}
                job={data}
                canDecide={
                  can("kickoff.review.approve") &&
                  ["awaiting_review", "partially_committed"].includes(
                    data.state,
                  )
                }
                adoptionState={adoptionState}
                records={candidates.data?.pages.flatMap((p) => p.items) ?? []}
                queryKey={queryKey}
                onResolved={(result) => {
                  setDecisionResult(result);
                  setFilters({
                    lane: "attention",
                    group: "all",
                    status: "all",
                  });
                }}
              />
            )}
            {decisionResult && (
              <div
                role="status"
                className="flex items-center justify-between gap-3 border-b bg-accent px-4 py-2 text-sm"
              >
                <span>
                  {w(
                    "已重新核对 " +
                      decisionResult.processed +
                      " 条端接，" +
                      decisionResult.ready +
                      " 条可采用，" +
                      decisionResult.needs_input +
                      " 条仍需处理。",
                    "Rechecked " +
                      decisionResult.processed +
                      " connections. " +
                      decisionResult.ready +
                      " ready and " +
                      decisionResult.needs_input +
                      " still need attention.",
                  )}
                </span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={w("关闭结果提示", "Dismiss result")}
                  onClick={() => setDecisionResult(undefined)}
                >
                  <X className="size-4" />
                </Button>
              </div>
            )}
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
                        "调整筛选条件，或清除筛选查看本批全部信息。",
                        "Adjust the filters or clear them to browse this import.",
                      )}
                </p>
              </div>
            ) : (
              <ReviewRows
                key={`${id}:${lane}:${view}:${group}`}
                selection={visibleSelection}
                onSelectionChange={(next) =>
                  setSelection(
                    typeof next === "function" ? next(visibleSelection) : next,
                  )
                }
                items={candidates.data.pages.flatMap((p) => p.items)}
                open={setCandidate}
                job={data}
                queryKey={queryKey}
                locked={!!adoptionState}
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
      </Tabs>
      <Evidence
        candidate={candidate}
        onChange={setCandidate}
        close={() => setCandidate(undefined)}
        queryKey={queryKey}
        adoptionState={adoptionState}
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
function SourceSection({
  section,
  onCorrect,
}: {
  section: Section;
  onCorrect?: () => void;
}) {
  const w = useWords();
  const plan = section.metadata.engineering_plan;
  const suggestion = section.mapping_suggestion;
  const kinds: Record<
    Schemas["KickoffEngineeringPlan"]["regions"][number]["kind"],
    string
  > = {
    device: w("设备", "Devices"),
    physical_connection: w("物理端接", "Physical connections"),
    rack_placement: w("机柜落位", "Rack placement"),
    component: w("硬件组件", "Hardware components"),
    material_summary: w("物料汇总", "Material summary"),
    engineering_evidence: w("工程参考", "Engineering reference"),
  };
  const warnings = [
    ...new Set([...(plan?.warnings ?? []), ...(suggestion?.warnings ?? [])]),
  ];

  return (
    <section className="overflow-hidden rounded-lg border">
      <div className="flex flex-wrap items-center justify-between gap-2 bg-muted/20 px-4 py-3">
        <div className="min-w-0">
          <h4 className="break-words text-sm font-medium">{section.name}</h4>
          <p className="mt-1 text-xs text-muted-foreground">
            {section.row_count} {w("行", "rows")} · {section.headers.length}{" "}
            {w("列", "columns")}
          </p>
        </div>
        {onCorrect && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                aria-label={w("区段操作", "Section actions")}
              >
                <Ellipsis />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={onCorrect}>
                {w("修正映射", "Correct mapping")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      <div className="divide-y border-t">
        {plan?.regions.map((region, index) => (
          <details
            key={`${region.start_row}:${region.end_row}:${index}`}
            className="group/region"
          >
            <summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 hover:bg-muted/30 [&::-webkit-details-marker]:hidden">
              <ChevronRight className="size-3.5 text-muted-foreground group-open/region:rotate-90" />
              <Badge variant="secondary">{kinds[region.kind]}</Badge>
              <span className="min-w-0 flex-1 break-words text-sm">
                {region.name}
              </span>
              <span className="text-xs tabular-nums text-muted-foreground">
                {w(
                  `第 ${region.start_row}–${region.end_row} 行`,
                  `Rows ${region.start_row}–${region.end_row}`,
                )}
              </span>
            </summary>
            <dl className="space-y-1 px-4 pb-3 text-sm">
              {region.bindings.map((binding) => (
                <div
                  key={`${binding.column}:${binding.path}`}
                  className="grid grid-cols-[5rem_minmax(0,1fr)] gap-3"
                >
                  <dt className="text-muted-foreground">
                    {w(`第 ${binding.column} 列`, `Column ${binding.column}`)}
                  </dt>
                  <dd className="break-words">
                    {sourceFieldNames[binding.path]
                      ? w(...sourceFieldNames[binding.path])
                      : fieldLabel(binding.path, w)}
                    {binding.unit && ` (${binding.unit})`}
                  </dd>
                </div>
              ))}
            </dl>
          </details>
        ))}
        {!!suggestion && (
          <details className="px-4 py-2.5">
            <summary className="cursor-pointer text-sm font-medium">
              {w("建议字段映射", "Suggested column mapping")}
            </summary>
            {suggestion.source_region && (
              <p className="mt-2 text-xs text-muted-foreground">
                {suggestion.source_region.sheet} ·{" "}
                {w(
                  `第 ${suggestion.source_region.data_start}–${suggestion.source_region.data_end} 行`,
                  `Rows ${suggestion.source_region.data_start}–${suggestion.source_region.data_end}`,
                )}
              </p>
            )}
            <ul className="mt-2 space-y-1 text-sm">
              {suggestion.fields.map((field) => (
                <li
                  key={`${field.source_column}:${field.target_field_path}`}
                  className="break-words"
                >
                  {field.source_column} →{" "}
                  {fieldLabel(field.target_field_path, w)}
                </li>
              ))}
            </ul>
          </details>
        )}
        {section.headers.length > 0 && (
          <details className="px-4 py-2.5">
            <summary className="cursor-pointer text-sm text-muted-foreground">
              {w("原始表头", "Original headers")}
            </summary>
            <ul className="mt-2 flex flex-wrap gap-1.5">
              {section.headers.map((header, index) => (
                <li key={index}>
                  <Badge
                    variant="outline"
                    className="max-w-full whitespace-normal break-words"
                  >
                    {header || w("空表头", "Blank header")}
                  </Badge>
                </li>
              ))}
            </ul>
          </details>
        )}
        {warnings.length > 0 && (
          <ul className="space-y-1 px-4 py-2.5 text-xs text-muted-foreground">
            {warnings.map((warning) => (
              <li key={warning}>{warning}</li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

function Evidence({
  candidate,
  onChange,
  close,
  queryKey,
  adoptionState,
}: {
  candidate?: Candidate;
  onChange: (candidate: Candidate) => void;
  close: () => void;
  queryKey: unknown[];
  adoptionState?: string;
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
              adoptionState={adoptionState}
            />
          )}
          {candidate?.content.warnings.map((x, i) => (
            <p key={i} className="text-sm text-destructive">
              {x}
            </p>
          ))}
          {candidate && (
            <RecognitionReference
              candidate={candidate}
              w={w}
              inspect={(next) => {
                setEvidence(undefined);
                setReference(undefined);
                onChange(next);
              }}
            />
          )}
          <details className="rounded-lg border">
            <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
              {w("逐字段来源证据", "Field-level source evidence")}
            </summary>
            <div className="divide-y border-t">
              {candidate?.content.field_evidence.map((field, i) => {
                const length =
                  field.field_path === "length_mm" &&
                  typeof field.normalized_value === "number"
                    ? `${field.normalized_value / 1000} m`
                    : null;
                const value =
                  length ??
                  evidencePreview(field.normalized_value, field.raw_value, w);
                return (
                  <button
                    key={i}
                    type="button"
                    className="block w-full px-4 py-3 text-left hover:bg-muted/40 focus-visible:outline-ring"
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
                      {length === null
                        ? fieldLabel(field.field_path, w)
                        : w("线缆长度", "Cable length")}
                    </span>
                    <span className="mt-1 block break-words text-sm">
                      {value}
                    </span>
                    {field.source_kind === "project_file" && (
                      <span className="mt-1 block break-words text-xs text-muted-foreground">
                        {sourceAddress(field.resolved_locator, w)}
                      </span>
                    )}
                  </button>
                );
              })}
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
            <SourceEvidence evidence={data.data} w={w} />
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
