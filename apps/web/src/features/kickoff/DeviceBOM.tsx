import { useEffect, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useSearchParams } from "react-router-dom";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { FileSpreadsheet, Loader2, Upload } from "lucide-react";
import { Choice, Field } from "./InteractiveFields";
import { DemandConfigurationPicker } from "./DemandConfigurationPicker";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { TaskRecord, useTaskLabels } from "./TaskRecord";
import { planningHeaders } from "./interactive-api";
import type { PlanningInput } from "./InteractiveInputs";

type S = components["schemas"];
type Material = S["KickoffPlanningMaterialDemand"];
type Category = S["KickoffPlanningBOMCategory"];
type BOM = S["KickoffPlanningBOM"];
type Row = S["KickoffPlanningBOMItem"];
type Words = (zh: string, en: string) => string;

const categories: Category[] = ["equipment", "materials"];
const pending = (task?: BOM) =>
  task?.status === "queued" || task?.status === "running";
const labels = (w: Words): Record<Category, string> => ({
  equipment: w("设备 BOM","Equipment BOM"),
  materials: w("线缆与光模块 BOM","Cable and optic BOM"),
  gpu: "GPU BOM",
  cpu: "CPU BOM",
  storage: w("存储 BOM", "Storage BOM"),
  network: w("网络 BOM", "Network BOM"),
});

function useBOMScope() {
  const scope = useEngineering().data;
  return [scope?.project_id, scope?.deployment_id] as const;
}

const readBOMTasks = async (
  signal: AbortSignal,
  query: { category?: Category; cursor?: string; limit: number },
) =>
  unwrap(
    await api.GET("/kickoff/interactive/resources/bom", {
      signal,
      params: { header: planningHeaders(), query },
    }),
  );

export function DeviceBOM({
  value,
  change,
  disabled,
  w,
  onApplied,
}: {
  value: PlanningInput;
  change: (value: PlanningInput) => void;
  disabled: boolean;
  w: Words;
  onApplied: () => void;
}) {
  const scope = useBOMScope();
  const client = useQueryClient();
  const [params, setParams] = useSearchParams();
  const selectedCategory = params.get("bom_category") as Category;
  const category = categories.includes(selectedCategory)
    ? selectedCategory
    : "equipment";
  const requested = params.get("bom");
  const fileRef = useRef<HTMLInputElement>(null);
  // 文件选择器可能在 URL 完成切换前打开，上传使用刚选中的分类。
  const pendingCategory = useRef<Category | undefined>(undefined);
  useEffect(() => {
    if (pendingCategory.current === category)
      pendingCategory.current = undefined;
  }, [category]);
  const key = ["interactive", "bom-tasks", ...scope] as const;
  const recent = useQuery({
    queryKey: [...key, "latest", category],
    enabled: !requested && !!scope[0],
    queryFn: ({ signal }) => readBOMTasks(signal, { category, limit: 1 }),
  });
  const bomId = requested || recent.data?.items[0]?.bom_id;
  const query = useQuery({
    queryKey: ["interactive", "bom-result", ...scope, bomId],
    enabled: !!scope[0] && !!bomId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/resources/bom/{bomId}", {
          signal,
          params: { header: planningHeaders(), path: { bomId: bomId! } },
        }),
      ),
    refetchInterval: (q) => (pending(q.state.data) ? 1800 : false),
    staleTime: 1200,
  });
  const select = (nextCategory: Category, id?: string) => {
    pendingCategory.current =
      nextCategory === category ? undefined : nextCategory;
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        next.set("bom_category", nextCategory);
        if (id) next.set("bom", id);
        else next.delete("bom");
        return next;
      },
      { replace: true },
    );
  };
  const upload = useMutation({
    mutationFn: async ({
      file,
      category,
    }: {
      file: File;
      category: Category;
    }) => {
      const form = new FormData();
      form.append("file", file);
      form.append("category", category);
      return unwrap(
        await api.POST("/kickoff/interactive/resources/bom", {
          params: { header: planningHeaders() },
          body: { file: file.name, category },
          bodySerializer: () => form,
        }),
      );
    },
    onSuccess: (task) => {
      client.setQueryData(
        ["interactive", "bom-result", ...scope, task.bom_id],
        task,
      );
      void client.invalidateQueries({ queryKey: key });
      select(task.category, task.bom_id);
    },
  });
  const task = query.data;
  const waiting =
    upload.isPending || recent.isLoading || query.isLoading || pending(task);
  const failures: Record<string, string> = {
    BOM_AI_UNAVAILABLE: w(
      "AI 识别暂不可用，未能确定此清单的字段。请稍后重试。",
      "AI recognition is unavailable and the BOM fields could not be determined. Try again later.",
    ),
    BOM_COLUMNS_REQUIRED: w(
      "清单需要包含型号或料号、数量。",
      "The BOM needs a model or part number and a quantity.",
    ),
    BOM_TOO_MANY_LINES: w(
      "单份 BOM 最多 1,000 条，请拆分后上传。",
      "Split the BOM into files of up to 1,000 lines.",
    ),
    RESOURCE_PARSE_FAILED: w(
      "无法读取清单，请检查工作簿或 CSV 格式。",
      "The BOM could not be read. Check the workbook or CSV format.",
    ),
  };
  return (
    <div className="space-y-4 p-5">
      <div
        role="group"
        aria-label={w("清单类型", "BOM category")}
        className="flex flex-wrap gap-2"
      >
        {categories.map((item) => (
          <Button
            key={item}
            type="button"
            variant={category === item ? "secondary" : "outline"}
            size="sm"
            aria-pressed={category === item}
            disabled={upload.isPending}
            onClick={() => {
              upload.reset();
              select(item);
            }}
          >
            {labels(w)[item]}
          </Button>
        ))}
      </div>
      <div className="overflow-hidden rounded-xl border">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
          <span className="flex min-w-0 items-center gap-2 text-sm font-medium">
            <FileSpreadsheet className="size-4 shrink-0 text-primary" />
            <span className="truncate">
              {task?.filename ?? labels(w)[category]}
              {task?.ai_status === "completed" &&
                task.status === "succeeded" && (
                  <Badge variant="secondary">
                    {w("AI 已识别", "AI recognized")}
                  </Badge>
                )}
            </span>
          </span>
          <input
            ref={fileRef}
            type="file"
            accept=".xlsx,.csv"
            hidden
            aria-label={w("上传清单", "Upload BOM")}
            onChange={(event) => {
              const file = event.currentTarget.files?.[0];
              event.currentTarget.value = "";
              if (file)
                upload.mutate({
                  file,
                  category: pendingCategory.current ?? category,
                });
            }}
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={waiting || disabled}
            onClick={() => fileRef.current?.click()}
          >
            <Upload className="size-4" />
            {task ? w("更换清单", "Replace BOM") : w("上传清单", "Upload BOM")}
          </Button>
        </div>
        <ErrorNotice error={upload.error || recent.error || query.error} />
        {waiting ? (
          <div
            className="flex min-h-32 items-center justify-center gap-2 px-4 text-sm"
            role="status"
          >
            <Loader2 className="size-4 animate-spin text-primary" />
            {task?.status === "queued"
              ? w("等待识别", "Queued")
              : w("正在识别清单", "Recognizing BOM")}
          </div>
        ) : task?.status === "succeeded" ? (
          <>
            {(task.ai_status === "partial" ||
              task.ai_status === "local_only") && (
              <p
                className="border-b px-4 py-2 text-sm text-muted-foreground"
                role="status"
              >
                {task.ai_status === "partial"
                  ? w(
                      "部分区域按表头解析，请核对是否有遗漏。",
                      "Some blocks used header parsing. Check for missing lines.",
                    )
                  : w(
                      "AI 识别暂不可用，以下是按表头解析的结果。",
                      "AI was unavailable. These results were parsed from headers.",
                    )}
              </p>
            )}
            <BOMResult
              key={task.bom_id}
              result={task}
              value={value}
              change={change}
              disabled={disabled}
              w={w}
              onApplied={onApplied}
            />
          </>
        ) : task?.status === "failed" || task?.status === "cancelled" ? (
          <p className="p-4 text-sm text-destructive" role="alert">
            {task.status === "cancelled"
              ? w("识别已取消。", "Recognition cancelled.")
              : (failures[task.failure_code ?? ""] ??
                w(
                  "清单识别失败，请重新上传。",
                  "BOM recognition failed. Upload the file again.",
                ))}
          </p>
        ) : !upload.error && !query.error && !recent.error ? (
          <p className="p-4 text-sm text-muted-foreground">
            {w(
              "上传 XLSX 或 CSV 清单，核对后加入本期需求。",
              "Upload an XLSX or CSV BOM and review it before adding demand.",
            )}
          </p>
        ) : null}
      </div>
    </div>
  );
}

export function DeviceBOMTasks({
  onOpen,
  w,
}: {
  onOpen: (task: BOM) => void;
  w: Words;
}) {
  const scope = useBOMScope();
  const { date } = useTaskLabels();
  const query = useInfiniteQuery({
    queryKey: ["interactive", "bom-tasks", ...scope],
    enabled: !!scope[0],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      readBOMTasks(signal, { cursor: pageParam, limit: 20 }),
    getNextPageParam: (page) => page.next_cursor || undefined,
    refetchInterval: (q) =>
      q.state.data?.pages.some((page) => page.items.some(pending))
        ? 2000
        : false,
  });
  const tasks = query.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <div className="p-5" role="status">
          <Loader2 className="size-4 animate-spin" />
        </div>
      ) : !query.error && !tasks.length ? (
        <p className="p-5 text-sm text-muted-foreground">
          {w("暂无客户 BOM 识别任务。", "No customer BOM recognition tasks.")}
        </p>
      ) : (
        tasks.map((task) => (
          <TaskRecord
            key={task.bom_id}
            title={task.filename}
            state={task.status}
            time={date(task.created_at)}
            progress={undefined}
          >
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs text-muted-foreground">
                {labels(w)[task.category]}
              </span>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => onOpen(task)}
              >
                {w("打开任务", "Open task")}
              </Button>
            </div>
          </TaskRecord>
        ))
      )}
      {query.hasNextPage && (
        <div className="border-t p-3">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={query.isFetchingNextPage}
            onClick={() => void query.fetchNextPage()}
          >
            {w("加载更多", "Load more")}
          </Button>
        </div>
      )}
    </section>
  );
}

function matchedConfiguration(row: Row) {
  if (row.material) return row.material.label;
  if (row.device?.model_revision_id) return row.device.model_description;
  return row.unresolved_quantity?.model_revision_id
    ? row.unresolved_quantity.label
    : undefined;
}

function BOMModelMatch({ row, w }: { row: Row; w: Words }) {
  const configuration = matchedConfiguration(row);
  const [issueZh, issueEn] = row.issue?.split(" / ") ?? [];
  return (
    <>
      {configuration && (
        <div className="mt-1 flex flex-wrap items-baseline gap-x-2 gap-y-1">
          <span className="text-xs font-medium text-emerald-700 dark:text-emerald-400">
            {w("已匹配", "Matched")}
          </span>
          <span className="font-medium">{configuration}</span>
        </div>
      )}
      {issueZh && (
        <p className="mt-1 text-xs text-muted-foreground">
          {w(issueZh, issueEn || issueZh)}
        </p>
      )}
    </>
  );
}

function BOMResult({
  result,
  value,
  change,
  disabled,
  w,
  onApplied,
}: {
  result: BOM;
  value: PlanningInput;
  change: (value: PlanningInput) => void;
  disabled: boolean;
  w: Words;
  onApplied: () => void;
}) {
  const [rows, setRows] = useState<Row[]>(() => {
    const existing = new Map(value.device_groups.map(group => [group.group_key, group]));
    return (result.items ?? []).map(row => {
      const group = row.device && existing.get(row.device.group_key);
      return group?.model_revision_id && group.purpose
        ? { ...row, device: group, quantity: group.quantity, issue: undefined }
        : row;
    });
  });
  const [selected, setSelected] = useState<number>();
  const category = result.category;
  const kindLabel = (kind: string) => {
    const labels: Record<string, string> = {
      cable: w("线缆", "Cable"),
      optic: w("光模块", "Optic"),
      server: w("服务器", "Server"),
      rack_scale_system: w("整柜系统", "Rack-scale system"),
      storage: w("存储设备", "Storage system"),
      switch: w("交换机", "Switch"),
    };
    return labels[kind] ?? kind;
  };
  const roles: Record<string, [string, string]> = {
    gpu_compute: ["GPU 计算", "GPU compute"],
    cpu_compute: ["CPU 计算", "CPU compute"],
    leaf: ["计算 Leaf", "Compute Leaf"],
    spine: ["计算 Spine", "Compute Spine"],
    super_spine: ["Super Spine", "Super Spine"],
    management_switch: ["带内交换机", "In-band switch"],
    management_server: ["管理服务器", "Management server"],
    storage_switch: ["存储交换机", "Storage switch"],
    storage_server: ["存储服务器", "Storage server"],
    storage_backend_switch: ["存储后端交换机", "Storage backend switch"],
    oob_switch: ["带外交换机", "OOB switch"],
    oob_aggregation: ["带外汇聚", "OOB aggregation"],
  };
  const apply = () => {
    const groups = new Map(
      value.device_groups.map((group) => [group.group_key, group]),
    );
    const demands = new Map(
      (value.material_demands ?? []).filter(row=> category!=="materials" || !row.bom_source_id).map((row) => [row.model_revision_id, row]),
    );
    const imported = new Map<string, Material>();
    for (const row of rows) {
      if (row.device?.model_revision_id && row.device.purpose)
        groups.set(row.device.group_key, row.device);
      if (row.material) {
        const prior = imported.get(row.material.model_revision_id);
        imported.set(row.material.model_revision_id, {
          ...row.material,
          bom_source_id: result.source_document_id,
          quantity: row.material.quantity + (prior?.quantity ?? 0),
          source_uses: [...new Set([...(prior?.source_uses ?? []), ...(row.material.source_uses ?? (row.source_use?[row.source_use]:[]))])],
          applications: [...new Set([...(prior?.applications ?? []), ...(row.material.applications ?? [])])],
        });
      }
    }
    for (const [id, row] of imported) demands.set(id, row);
    if (
      groups.size > 200 ||
      demands.size > 200 ||
      [...imported.values()].some((row) => row.quantity > 100000)
    )
      return false;
    change({
      ...value,
      ...(imported.size ? {cabling_method:"recommend" as const,site_constraints:{...value.site_constraints,allowed_cable_media:undefined,preferred_cabling:undefined}} : {}),
      device_groups: [...groups.values()],
      material_demands: [...demands.values()],
      resource_source_ids: [
        ...new Set([
          ...(value.resource_source_ids ?? []),
          result.source_document_id,
        ]),
      ],
    });
    return true;
  };
  const [applyError, setApplyError] = useState(false);
  const eligible = rows.filter(
    (row) =>
      row.material || (row.device?.model_revision_id && row.device.purpose),
  ).length;
  const matched = rows.filter(matchedConfiguration).length;
  const active = selected == null ? undefined : rows[selected];
  const editRow = (row: Row) =>
    setRows((current) =>
      current.map((item, index) => (index === selected ? row : item)),
    );
  return (
    <div className="space-y-4 p-4">
      <div className="text-sm" aria-live="polite">
        {w(
          `已匹配型号 ${matched} 条 · ${eligible} 条可加入 · ${rows.length - eligible} 条待核对`,
          `${matched} models matched · ${eligible} ready to add · ${rows.length - eligible} to review`,
        )}
      </div>
      <div className="max-h-72 overflow-auto rounded-md border">
        <table className="w-full text-left text-sm">
          <thead className="sticky top-0 bg-surface text-xs text-muted-foreground">
            <tr>
              <th scope="col" className="px-3 py-2">
                {w("型号 / 料号", "Model / part")}
              </th>
              <th scope="col">{w("数量", "Qty")}</th>
              <th scope="col">{w("型号匹配结果", "Model match result")}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row, index) => (
              <tr
                key={row.sheet + ":" + row.row}
                className={
                  selected === index ? "border-t bg-muted" : "border-t"
                }
              >
                <td className="px-3 py-2">
                  <Button
                    type="button"
                    variant="link"
                    className="h-auto whitespace-normal p-0 text-left"
                    onClick={() => setSelected(index)}
                  >
                    {row.model}
                  </Button>
                  <div className="text-xs text-muted-foreground">
                    {row.sheet} · {row.row}
                  </div>
                </td>
                <td className="tabular-nums">{row.quantity || "—"}</td>
                <td className="py-2 pr-2">
                  {row.device && (
                    <div>
                      {kindLabel(row.device.asset_type)}
                      {row.device.role &&
                        ` · ${roles[row.device.role] ? w(...roles[row.device.role]) : row.device.role}`}
                    </div>
                  )}
                  {row.unresolved_quantity && (
                    <div>
                      {kindLabel(row.unresolved_quantity.asset_type)}
                      {row.unresolved_quantity.role &&
                        roles[row.unresolved_quantity.role] &&
                        ` · ${w(...roles[row.unresolved_quantity.role])}`}
                    </div>
                  )}
                  {row.material_type && (
                    <div>{[kindLabel(row.material_type),row.source_use,row.standard_length_m ? row.standard_length_m+" m":undefined].filter(Boolean).join(" · ")}</div>
                  )}
                  <BOMModelMatch row={row} w={w} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {active && active.quantity === 0 && (
        <div key={selected} className="space-y-3 rounded-md border p-3">
          <p className="text-sm font-medium">{active.model}</p>
          <Field label={w("确认本期订购数量", "Confirm requested quantity")}>
            <Input
              type="number"
              defaultValue=""
              min={1}
              max={100000}
              onBlur={(event) => {
                const quantity = event.currentTarget.valueAsNumber;
                if (
                  !Number.isInteger(quantity) ||
                  quantity < 1 ||
                  quantity > 100000
                )
                  return;
                const match = active.unresolved_quantity;
                const row: Row = {
                  ...active,
                  unresolved_quantity: undefined,
                  quantity,
                  issue: undefined,
                };
                if (
                  match?.asset_type === "cable" ||
                  match?.asset_type === "optic"
                ) {
                  row.material_type = match.asset_type;
                  if (match.model_revision_id)
                    row.material = {
                      material_type: match.asset_type,
                      applications:active.applications,
                      source_uses:active.source_use?[active.source_use]:undefined,
                      model_revision_id: match.model_revision_id,
                      label: match.label,
                      quantity,
                    };
                } else if (match?.group_key) {
                  row.device = {
                    group_key: match.group_key,
                    asset_type: match.asset_type,
                    model_description: match.label,
                    model_revision_id: match.model_revision_id,
                    purpose: match.purpose ?? "",
                    converged_service: match.converged_service,
                    role: match.role || undefined,
                    platform: match.platform,
                    quantity,
                  };
                }
                if (!row.material && !row.device?.model_revision_id)
                  row.issue = w("请选择型号配置", "Select a configuration");
                else if (row.device && !row.device.purpose)
                  row.issue = w("请确认设备用途", "Confirm the equipment role");
                editRow(row);
              }}
            />
          </Field>
        </div>
      )}
      {active && active.quantity > 0 && (
        <div key={selected} className="space-y-3 rounded-md border p-3">
          <p className="text-sm font-medium">{active.model}</p>
          {!active.device && !active.material_type && (
            <Choice
              label={w("设备或物料类型", "Equipment or material type")}
              value=""
              options={[
                ["", w("请选择", "Select type")],
                ...[
                  "server",
                  "switch",
                  "storage",
                  "rack_scale_system",
                  "cable",
                  "optic",
                ].map((kind): [string, string] => [kind, kindLabel(kind)]),
              ]}
              onChange={(kind) => {
                if (!kind) return;
                const issue = w("请选择型号配置", "Select a configuration");
                if (kind === "cable" || kind === "optic") {
                  editRow({ ...active, material_type: kind, issue });
                  return;
                }
                const purpose =
                  kind === "storage"
                    ? "storage"
                    : kind === "rack_scale_system"
                      ? "compute"
                      : "";
                editRow({
                  ...active,
                  issue,
                  device: {
                    group_key: `${category.toUpperCase()}-${active.row}-${result.bom_id.slice(0, 8)}-${selected}`,
                    asset_type: kind,
                    model_description: active.model,
                    purpose,
                    quantity: active.quantity,
                  },
                });
              }}
            />
          )}
          {active.device && ["server", "switch"].includes(active.device.asset_type) && (
            <Choice
              label={w("设备角色", "Equipment role")}
              value={active.device.role ?? ""}
              options={[
                ["", w("请选择", "Select role")],
                ...Object.entries(roles)
                  .filter(([role]) =>
                    active.device?.asset_type === "switch"
                      ? ["leaf", "spine", "super_spine"].includes(role) ||
                        role.includes("switch") ||
                        role === "oob_aggregation"
                      : role.endsWith("_server") || role.endsWith("_compute"),
                  )
                  .map(([role, name]): [string, string] => [role, w(...name)]),
              ]}
              onChange={(role) => {
                if (!role) return;
                const purpose =
                  role === "cpu_compute"
                    ? "cpu_compute"
                    : role.startsWith("management")
                      ? "management"
                      : role.startsWith("storage_backend")
                        ? "storage_backend"
                        : role.startsWith("storage")
                          ? "storage"
                          : role.startsWith("oob")
                            ? "oob"
                            : "compute";
                editRow({
                  ...active,
                  device: { ...active.device!, role, purpose, platform: purpose === "compute" ? active.device!.platform : undefined },
                  issue: active.device!.model_revision_id
                    ? undefined
                    : w("请选择型号配置", "Select a configuration"),
                });
              }}
            />
          )}
          {(active.device || active.material_type) && (
            <DemandConfigurationPicker
              modelType={active.device?.asset_type ?? active.material_type!}
              standardLengthM={active.material_type==="cable"?active.standard_length_m:undefined}
              initialSearch={active.model}
              value={
                active.device?.model_revision_id ??
                active.material?.model_revision_id ??
                ""
              }
              onChange={() => {}}
              onSelect={(id, label, configuration) => {
                if (active.device) {
                  const platform =
                    configuration?.specification.infrastructure
                      ?.compute_platform;
                  editRow({
                    ...active,
                    issue: active.device.purpose
                      ? undefined
                      : w("请选择设备用途", "Select the equipment role"),
                    device: {
                      ...active.device,
                      model_revision_id: id,
                      model_description: label,
                      platform:
                        active.device.purpose === "compute"
                          ? platform
                          : undefined,
                    },
                  });
                } else if (active.material_type) {
                  editRow({
                    ...active,
                    issue: undefined,
                    material: {
                      ...active.material,
                      applications: active.applications,
                      source_uses:active.source_use?[active.source_use]:undefined,
                      model_revision_id: id,
                      material_type: active.material_type,
                      quantity: active.quantity,
                      label,
                    },
                  });
                }
              }}
            />
          )}
        </div>
      )}
      {applyError && (
        <p role="alert" className="text-sm text-destructive">
          {w(
            "设备组和物料分别最多 200 项，单一 SKU 最多 100,000 件。",
            "Up to 200 groups and material lines, and 100,000 units per SKU.",
          )}
        </p>
      )}
      {category==="materials" && eligible<rows.length && <p className="text-sm text-muted-foreground">{w("点选待核对的行，确认对应的已发布型号和数量后应用整份物料清单。","Select each unresolved line and confirm its catalog model and quantity before applying the complete material BOM.")}</p>}
      <div className="flex justify-end">
        <Button
          type="button"
          disabled={!eligible || disabled || (category==="materials" && eligible!==rows.length)}
          onClick={() => {
            if (apply()) {
              setApplyError(false);
              if (eligible === rows.length) onApplied();
            } else setApplyError(true);
          }}
        >
          {w(
            `加入 ${eligible} 条已匹配需求`,
            `Apply ${eligible} matched lines`,
          )}
        </Button>
      </div>
    </div>
  );
}
