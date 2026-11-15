import { Checkbox } from "@keel/ui/components/checkbox";
import { NetworkRoleGroup } from "./TopologyGroupInputs";
import { AdoptPortGroup } from "./AdoptPortGroup";
import { AdoptPlacementGroup } from "./AdoptPlacementGroup";
import { useEngineering } from "../project/context";
import { useRef, useState } from "react";
import { Link } from "@/routing";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { PlacementForm } from "../cmdb/Placements";
import { NetworkEndpoints } from "../cmdb/NetworkEndpoints";
import { ModelBinding } from "../cmdb/ModelBinding";
import { ErrorNotice } from "../admin/common";
type S = components["schemas"];
export function TopologyGapTask({
  items,
  assets,
  close,
  updated,
  revisionId,
  completed,
  sourceReviewPath,
}: {
  items: S["KickoffRuleResult"][];
  assets: S["CmdbAsset"][];
  close: () => void;
  updated: () => void;
  revisionId: string;
  completed: () => void;
  sourceReviewPath?: string;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [index, setIndex] = useState(0);
  const [saving, setSaving] = useState(false);
  const [selected, setSelected] = useState(() =>
    items.map((i) => i.entity_ref),
  );
  const groupItems = items.filter((i) => selected.includes(i.entity_ref));
  const [finished, setFinished] = useState<string[]>([]);
  const bindingChanged = useRef(false);
  const [binding, setBinding] = useState<S["CmdbAsset"][]>();
  const [chosenRack, setChosenRack] = useState<S["CmdbCatalogEntry"]>();
  const [bindingError, setBindingError] = useState<unknown>();
  const [loadingBinding, setLoadingBinding] = useState(false);
  const [evidence, setEvidence] = useState<string>();
  const item = items[index],
    context = item.preparation_context;
  const engineering = useEngineering();
  const canWrite =
    !!engineering.data?.permissions.includes("cmdb.assets.update");
  const sourceTask = [
    "SOURCE_RECORDS_PENDING",
    "SOURCE_RECORDS_OUTSIDE_REVISION",
  ].includes(item.rule_id);
  const loadedAsset = assets.find((a) => a.asset_id === item.entity_ref);
  const assetQuery = useQuery({
    queryKey: [
      "cmdb",
      "gap-asset",
      engineering.data?.project_id,
      item.entity_ref,
    ],
    enabled: !loadedAsset && !sourceTask,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}", {
          params: { path: { assetId: item.entity_ref } },
        }),
      ).data,
  });
  const asset = loadedAsset || assetQuery.data;
  const template = useQuery({
    queryKey: [
      "kickoff",
      "gap-template",
      engineering.data?.project_id,
      revisionId,
      context?.model_revision_id,
    ],
    enabled: !!context?.model_revision_id && !sourceTask,
    queryFn: async () => {
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/revisions/{revisionId}/model-revisions", {
            params: { path: { revisionId }, query: { cursor, limit: 200 } },
          }),
        );
        const found = page.items.find(
          (m) => m.model_revision_id === context?.model_revision_id,
        );
        if (found) return found;
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return null;
    },
  });
  const suggested = context?.suggested_values;
  const modelName = context?.suggested_values?.model_name;
  const racks = assets.filter(
    (a) =>
      a.asset_type === "rack" &&
      (suggested?.rack_id
        ? a.asset_id === suggested.rack_id
        : a.display_name === suggested?.rack_name),
  );
  const proof = useQuery({
    queryKey: ["kickoff", "gap-evidence", evidence],
    enabled: !!evidence,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/evidence/{evidenceId}", {
          params: { path: { evidenceId: evidence! } },
        }),
      ),
  });
  const done = async () => {
    setFinished((old) => [...old, item.result_id]);
    updated();
    const next = items.findIndex(
      (x, n) => n > index && !finished.includes(x.result_id),
    );
    if (next >= 0) setIndex(next);
  };
  const rackTask =
    context?.asset_type === "rack" &&
    ["MODEL_REQUIRED", "RACK_GEOMETRY_REQUIRED"].includes(item.rule_id);
  const rackModels = useQuery({
    queryKey: ["cmdb", "rack-preparation-models", engineering.data?.project_id],
    enabled: rackTask,
    queryFn: async () => {
      const entries: S["CmdbCatalogEntry"][] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/catalog", {
            params: {
              query: {
                model_type: "rack",
                state: "published",
                limit: 200,
                cursor,
              },
            },
          }),
        );
        entries.push(...page.items);
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return entries;
    },
  });
  const bindGroup = async (entry?: S["CmdbCatalogEntry"]) => {
    setChosenRack(entry);
    setLoadingBinding(true);
    setBindingError(undefined);
    try {
      const selected = groupItems.filter(
        (i) =>
          rackTask ||
          i.preparation_context?.suggested_values?.model_name === modelName,
      );
      const targets: S["CmdbAsset"][] = [];
      for (let n = 0; n < selected.length; n += 10)
        targets.push(
          ...(await Promise.all(
            selected.slice(n, n + 10).map(
              async (i) =>
                unwrap(
                  await api.GET("/cmdb/assets/{assetId}", {
                    params: { path: { assetId: i.entity_ref } },
                  }),
                ).data,
            ),
          )),
        );
      // A gap task may be stale: preserve bindings confirmed since calculation.
      const unbound = targets.filter((target) => !target.model_revision_id);
      if (!unbound.length) {
        throw new Error(
          w(
            "所选对象已有型号绑定，请刷新清单并核对原型号规格。",
            "Selected objects already have model bindings. Refresh the gaps and inspect their specifications.",
          ),
        );
      }
      setBinding(unbound);
    } catch (error) {
      setBindingError(error);
    } finally {
      setLoadingBinding(false);
    }
  };
  const text =
    (
      {
        SOURCE_RECORDS_PENDING: w(
          "完成已确认资料入库",
          "Commit confirmed source records",
        ),
        SOURCE_RECORDS_OUTSIDE_REVISION: w(
          "更新入库后的固定版本",
          "Refresh the committed revision",
        ),
        RACK_GEOMETRY_CONFLICT: w(
          "核对机柜几何版本",
          "Review rack geometry versions",
        ),
        MODEL_REQUIRED: w(
          "选择并关联型号配置",
          "Associate a model configuration",
        ),
        PLACEMENT_REQUIRED: w("补齐机柜落位", "Complete rack placement"),
        PORT_SPECIFICATIONS_UNKNOWN: w(
          "端接与型号预期能力（只读）",
          "Connections and expected model capabilities (read only)",
        ),
        PORTS_REQUIRED: w(
          "登记来源规划端点",
          "Register source-backed planned endpoints",
        ),
        NETWORK_ROLE_UNKNOWN: w(
          "网络角色待确认",
          "Network role remains unknown",
        ),
        RACK_GEOMETRY_REQUIRED: w(
          "补齐机柜型号几何",
          "Complete rack model geometry",
        ),
      } as Record<string, string>
    )[item.rule_id] || w("补充工程信息", "Complete engineering information");
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v && !saving) close();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-5xl">
        <SheetHeader>
          <SheetTitle>
            {rackTask
              ? w("为机柜选择容量配置", "Choose rack capacity configurations")
              : text}
          </SheetTitle>
          <SheetDescription>
            {w(
              "系统带入已知信息；保存后重新计算，新版本保留本次补录结果。",
              "Reuse known information. After saving, recalculate to capture the changes in a new revision.",
            )}{" "}
            · {items.length} {w("个工程对象", "engineering objects")}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-5 p-5">
          <ErrorNotice
            error={assetQuery.error || template.error || bindingError}
          />
          <details className="rounded-lg border p-3">
            <summary className="cursor-pointer text-sm">
              {w(
                `处理范围：选中 ${selected.length} / ${items.length} 个对象`,
                `Scope: ${selected.length} / ${items.length} objects selected`,
              )}
            </summary>
            <label className="mt-3 flex items-center gap-2 text-sm">
              <Checkbox
                disabled={saving}
                checked={selected.length === items.length}
                onCheckedChange={(v) =>
                  setSelected(v ? items.map((i) => i.entity_ref) : [])
                }
              />
              {w("选择整组", "Select group")}
            </label>
            <div className="mt-3 grid max-h-48 gap-2 overflow-auto sm:grid-cols-2">
              {items.map((i) => (
                <label
                  key={i.entity_ref}
                  className="flex items-center gap-2 text-sm"
                >
                  <Checkbox
                    disabled={saving}
                    checked={selected.includes(i.entity_ref)}
                    onCheckedChange={(v) =>
                      setSelected((old) =>
                        v
                          ? [...old, i.entity_ref]
                          : old.filter((id) => id !== i.entity_ref),
                      )
                    }
                  />
                  {i.preparation_context?.display_name ||
                    assets.find((a) => a.asset_id === i.entity_ref)
                      ?.display_name}
                </label>
              ))}
            </div>
          </details>
          <div className="flex gap-2 overflow-x-auto pb-2">
            {items.map((x, n) => (
              <Button
                key={x.result_id}
                variant={index === n ? "secondary" : "outline"}
                size="sm"
                disabled={saving}
                onClick={() => setIndex(n)}
              >
                {x.preparation_context?.display_name ||
                  assets.find((a) => a.asset_id === x.entity_ref)
                    ?.display_name ||
                  w("工程对象", "Engineering object")}
                {finished.includes(x.result_id) ? " ✓" : ""}
              </Button>
            ))}
          </div>
          <div className="rounded-lg border bg-muted/20 p-4">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-semibold">
                {context?.display_name || asset?.display_name}
              </h3>
              <Badge variant="outline">
                {context?.input_state === "source_available"
                  ? w("资料已提供", "Source available")
                  : context?.input_state === "template_available"
                    ? w("型号模板已提供", "Template available")
                    : context?.input_state === "conflict"
                      ? w("来源有冲突", "Conflicting inputs")
                      : w("待补充", "Input needed")}
              </Badge>
            </div>
            <p className="mt-2 text-xs leading-5 text-muted-foreground">
              {context?.input_state === "conflict"
                ? w(
                    "已有资料与型号或其他来源不一致，请核对后选择采用值。",
                    "Source values disagree with the model or another source. Resolve the difference before adopting values.",
                  )
                : item.rule_id === "PORTS_REQUIRED"
                  ? w(
                      "只登记端接资料明确提供的规划端点和技术。型号预期模板独立展示，名称不证明与实际笼位或网卡的对应关系。",
                      "Register only source-declared planned endpoints and technology. Expected templates are separate; names do not establish physical cage or NIC mappings.",
                    )
                  : w(
                      "下面直接复用现有工程操作和已识别值，不需要重新查找设备。",
                      "The existing engineering actions and recognized values are available below. No need to find the device again.",
                    )}
            </p>
            <p className="mt-2 text-xs text-muted-foreground">
              {w("影响视图：", "Affected views: ")}
              {context?.affected_views
                .map(
                  (v) =>
                    ({
                      global: w("全局拓扑", "Global topology"),
                      network_architecture: w(
                        "网络架构",
                        "Network architecture",
                      ),
                      physical_cabling: w("物理布线", "Physical cabling"),
                      link_tracing: w("链路追踪", "Link tracing"),
                      rack_detail: w("机柜详情", "Rack detail"),
                    })[v] || v,
                )
                .join(" / ")}
            </p>
            {!!context?.requirement_ids.length && (
              <p className="mt-2 text-xs text-muted-foreground">
                {w("需求编号：", "Requirements: ")}
                {context.requirement_ids.join(" / ")}
              </p>
            )}
            {modelName && (
              <p className="mt-2 text-sm">
                {w("识别型号：", "Recognized model: ")}
                {modelName}
              </p>
            )}
            {suggested?.rack_name && (
              <p className="mt-2 text-sm">
                {w("来源落位：", "Source placement: ")}
                {suggested.rack_name} · U {suggested.u_start ?? "—"} ·{" "}
                {suggested.u_height ?? context?.model_u_height ?? "—"} U
              </p>
            )}
            {context?.input_state === "conflict" &&
              context.model_u_height != null && (
                <p className="mt-2 text-xs text-muted-foreground">
                  {w("型号标准高度：", "Model height: ")}
                  {context.model_u_height} U ·{" "}
                  {w(
                    "有冲突的字段需明确选择，不自动采用。",
                    "Conflicting fields require an explicit decision.",
                  )}
                </p>
              )}
            {context?.expected_port_count != null &&
              context.expected_port_count > 0 && (
                <p className="mt-2 text-sm">
                  {w("型号预期端口：", "Expected model ports: ")}
                  {context.expected_port_count}
                </p>
              )}
            <div className="mt-3 flex flex-wrap gap-2">
              {context?.source_candidates.map((src) => (
                <span key={src.candidate_id} className="flex gap-1">
                  <Button variant="link" size="sm" asChild>
                    <Link
                      to={
                        sourceReviewPath ||
                        `/kickoff/results/${src.import_id}?view=records`
                      }
                    >
                      {w("查看来源记录", "Source record")}
                    </Link>
                  </Button>
                  {src.evidence_refs[0] && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => setEvidence(src.evidence_refs[0])}
                    >
                      {w("原始证据", "Original evidence")}
                    </Button>
                  )}
                </span>
              ))}
            </div>
          </div>
          {template.data?.port_templates?.length ? (
            <details className="rounded-lg border p-4">
              <summary className="cursor-pointer text-sm font-medium">
                {w("查看已继承的端口模板", "Inspect inherited port templates")}{" "}
                · {template.data.port_templates.length}
              </summary>
              <div className="mt-3 max-h-60 overflow-y-auto text-xs">
                {template.data.port_templates.map((port) => (
                  <p key={port.template_path} className="border-b py-2">
                    {port.name} · {port.port_kind} ·{" "}
                    {port.supported_speed_bps
                      .map((n) => `${n / 1e9}G`)
                      .join(" / ")}
                    {port.breakout_modes?.length
                      ? ` · ${w("分拆需明确选择模式", "Breakout requires an explicit mode")}`
                      : ""}
                  </p>
                ))}
              </div>
            </details>
          ) : null}
          {canWrite && item.rule_id === "PLACEMENT_REQUIRED" && (
            <AdoptPlacementGroup items={groupItems} updated={updated} />
          )}
          {canWrite &&
            item.rule_id === "PORTS_REQUIRED" &&
            !!context?.recognized_ports?.length && (
              <AdoptPortGroup
                key={item.result_id}
                assetId={item.entity_ref}
                ports={context.recognized_ports}
                updated={updated}
              />
            )}
          {!canWrite ? (
            <p className="text-sm text-muted-foreground">
              {w(
                "当前权限可查看缺口和证据，补录需要资产修改权限。",
                "You can inspect gaps and evidence. Completing inputs requires asset update permission.",
              )}
            </p>
          ) : assetQuery.isLoading ? (
            <p role="status" className="text-sm text-muted-foreground">
              {w("正在读取工程对象…", "Loading engineering objects…")}
            </p>
          ) : finished.includes(item.result_id) ? (
            <div className="rounded-lg border p-4 text-sm">
              {w(
                "本项已保存，完成本组后重新计算差额。",
                "Saved. Recalculate gaps after completing this group.",
              )}
            </div>
          ) : sourceTask ? (
            <div className="space-y-3 rounded-lg border p-4">
              <p className="text-sm leading-6">{item.message}</p>
              <Button variant="outline" asChild>
                <Link
                  to={
                    sourceReviewPath ||
                    `/kickoff/results?task=${item.entity_ref}&view=records&status=accepted`
                  }
                >
                  {sourceReviewPath
                    ? w(
                        "返回集中核查查看入库结果",
                        "Review the engineering commit",
                      )
                    : w(
                        "打开原任务继续采用与入库",
                        "Continue adoption and commit in the source task",
                      )}
                </Link>
              </Button>
            </div>
          ) : item.rule_id === "RACK_GEOMETRY_CONFLICT" ? (
            <div className="space-y-3 rounded-lg border p-4">
              <p className="text-sm leading-6">{item.message}</p>
              <Button variant="outline" asChild>
                <Link to={`/cmdb/assets/${item.entity_ref}`}>
                  {w(
                    "核对已有机柜与落位",
                    "Review the rack and existing placements",
                  )}
                </Link>
              </Button>
            </div>
          ) : item.rule_id === "PLACEMENT_REQUIRED" ? (
            <PlacementForm
              key={item.result_id}
              assetId={item.entity_ref}
              rack={false}
              initial={{
                rack_id:
                  (!context?.conflicting_fields?.includes("rack_id")
                    ? suggested?.rack_id
                    : undefined) ??
                  (!context?.conflicting_fields?.includes("rack_name") &&
                  racks.length === 1
                    ? racks[0].asset_id
                    : undefined),
                u_start: context?.conflicting_fields?.includes("u_start")
                  ? undefined
                  : suggested?.u_start,
                u_height: context?.conflicting_fields?.includes("u_height")
                  ? undefined
                  : (suggested?.u_height ??
                    context?.model_u_height ??
                    undefined),
                mounting_face: context?.conflicting_fields?.includes(
                  "mounting_face",
                )
                  ? undefined
                  : suggested?.mounting_face,
                evidence_ref: context?.source_candidates[0]?.evidence_refs[0],
              }}
              done={done}
            />
          ) : item.rule_id === "PORT_SPECIFICATIONS_UNKNOWN" ? (
            <p className="rounded-lg border p-4 text-sm text-muted-foreground">
              {w(
                "已有来源端接可用于规划拓扑。型号端口模板独立描述预期能力；实际网卡、物理笼位及分拆映射等待 Fabric/Provision 实施证据，不在此补录。",
                "Source connections support the planned topology. Model port templates describe expected capabilities separately; NIC, cage and breakout mappings await Fabric/Provision implementation evidence.",
              )}
            </p>
          ) : item.rule_id === "NETWORK_ROLE_UNKNOWN" ? (
            <NetworkRoleGroup
              items={groupItems}
              updated={updated}
              busyChanged={setSaving}
            />
          ) : item.rule_id === "PORTS_REQUIRED" ? (
            <NetworkEndpoints
              key={item.result_id}
              assetId={item.entity_ref}
              planning
              onSaved={updated}
            />
          ) : item.rule_id === "RACK_GEOMETRY_REQUIRED" ? (
            <div className="rounded-lg border p-4 text-sm text-muted-foreground">
              {w(
                "机柜已有型号绑定；原型号缺少柜高，只影响精确立面与容量。核对已绑定型号的规格或通过 CMDB 明确审阅型号变更后重新计算，不通过批量补录替换已有绑定。",
                "This rack already has a model binding. Missing height affects exact elevation and capacity. Inspect its specifications or explicitly review a model change in CMDB, then recalculate.",
              )}
              <Button className="mt-3" variant="outline" asChild>
                <Link to={`/cmdb/assets/${item.entity_ref}`}>
                  {w("查看机柜与型号", "Inspect rack and model")}
                </Link>
              </Button>
            </div>
          ) : item.rule_id === "MODEL_REQUIRED" && asset ? (
            <div className="space-y-4 rounded-lg border p-4">
              <p className="text-sm leading-6">
                {rackTask
                  ? w(
                      "这些机柜已有稳定身份和落位记录，只缺用于展示的容量配置。选择实际适用的 48U、52U 或厂商型号，一次关联本组机柜。通用容量模板不会虚构宽深、承重或供电参数。",
                      "These racks have identities and placements. Choose a 48U, 52U or vendor configuration for this group. Generic capacity templates do not invent dimensions, load ratings or power specifications.",
                    )
                  : w(
                      "为本组同型号设备选择已发布配置，复用其预期结构。",
                      "Select a published configuration for this device group to reuse expected structures.",
                    )}
              </p>
              {rackTask && (
                <div className="flex flex-wrap gap-2">
                  {rackModels.data?.map((entry) => (
                    <Button
                      key={entry.model.model_id}
                      variant="outline"
                      disabled={loadingBinding || !groupItems.length}
                      onClick={() => void bindGroup(entry)}
                    >
                      {entry.model.model_name} ·{" "}
                      {entry.revision?.revision_label}
                    </Button>
                  ))}
                </div>
              )}
              <ErrorNotice error={rackModels.error} />
              <Button
                disabled={loadingBinding || !groupItems.length}
                onClick={() => void bindGroup()}
              >
                {loadingBinding
                  ? w("正在加载对象…", "Loading objects…")
                  : w(
                      `为选中 ${groupItems.length} 个对象选择配置`,
                      `Choose a configuration for ${groupItems.length} objects`,
                    )}
              </Button>
            </div>
          ) : (
            <p className="rounded-lg border p-4 text-sm text-muted-foreground">
              {w(
                "查看上方来源与错误信息，重新读取工程对象后继续处理。",
                "Inspect the source and any error above, then reload the engineering object to continue.",
              )}
            </p>
          )}
          <div className="flex justify-end border-t pt-4">
            <Button variant="outline" disabled={saving} onClick={close}>
              {w("返回任务列表", "Back to tasks")}
            </Button>
          </div>
          {binding?.length ? (
            <ModelBinding
              initialModel={chosenRack?.model}
              initialRevision={chosenRack?.revision?.model_revision_id}
              asset={binding[0]}
              assets={binding}
              onUpdated={() => {
                bindingChanged.current = true;
                updated();
              }}
              onCompleted={() => {
                setBinding(undefined);
                close();
                completed();
              }}
              onClose={() => {
                setBinding(undefined);
                if (bindingChanged.current) {
                  close();
                  completed();
                }
              }}
            />
          ) : null}
        </div>
        <Dialog
          open={!!evidence}
          onOpenChange={(v) => {
            if (!v) setEvidence(undefined);
          }}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{w("原始证据", "Original evidence")}</DialogTitle>
              <DialogDescription>
                {w(
                  "服务端解析的当前项目来源定位与原始值。",
                  "Server-resolved project evidence location and original value.",
                )}
              </DialogDescription>
            </DialogHeader>
            <ErrorNotice error={proof.error} />
            {proof.data && (
              <div className="space-y-3 text-sm">
                <p className="break-words text-xs text-muted-foreground">
                  {JSON.stringify(proof.data.locator)}
                </p>
                <p className="break-words">
                  {typeof proof.data.raw_value === "string"
                    ? proof.data.raw_value
                    : JSON.stringify(proof.data.raw_value)}
                </p>
              </div>
            )}
          </DialogContent>
        </Dialog>
      </SheetContent>
    </Sheet>
  );
}
