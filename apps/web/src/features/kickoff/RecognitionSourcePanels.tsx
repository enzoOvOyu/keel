import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ChevronRight, Ellipsis, Loader2 } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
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
import { ErrorNotice } from "../admin/common";
import { RecognitionReference } from "./RecognitionKnowledge";
import {
  evidencePreview,
  sourceAddress,
  SourceEvidence,
} from "./SourceEvidence";
import { CandidateReview } from "./Review";
import { recognitionHeaders, useRecognitionWords } from "./recognition";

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
export function SourceSection({
  section,
  onCorrect,
}: {
  section: Section;
  onCorrect?: () => void;
}) {
  const w = useRecognitionWords();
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

export function RecognitionEvidence({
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
  const w = useRecognitionWords();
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
export function RecognitionMapping({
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
  const w = useRecognitionWords();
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
                params: { header: recognitionHeaders() },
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
          params: {
            path: { importId: job.import_id },
            header: recognitionHeaders(),
          },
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
