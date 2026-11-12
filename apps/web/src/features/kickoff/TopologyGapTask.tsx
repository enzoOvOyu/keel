import { AdoptPortGroup } from "./AdoptPortGroup";
import { AdoptPlacementGroup } from "./AdoptPlacementGroup";
import { useEngineering } from "../project/context";
import { useState } from "react";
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
}: {
  items: S["KickoffRuleResult"][];
  assets: S["CmdbAsset"][];
  close: () => void;
  updated: () => void;
  revisionId: string;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [index, setIndex] = useState(0);
  const [finished, setFinished] = useState<string[]>([]);
  const [binding, setBinding] = useState<S["CmdbAsset"][]>();
  const [evidence, setEvidence] = useState<string>();
  const item = items[index],
    context = item.preparation_context;
  const engineering = useEngineering();
  const canWrite =
    !!engineering.data?.permissions.includes("cmdb.assets.update");
  const loadedAsset = assets.find((a) => a.asset_id === item.entity_ref);
  const assetQuery = useQuery({
    queryKey: ["cmdb", "gap-asset", item.entity_ref],
    enabled: !loadedAsset,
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
      revisionId,
      context?.model_revision_id,
    ],
    enabled: !!context?.model_revision_id,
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
  const compatibleModelIds = items
    .filter(
      (i) => i.preparation_context?.suggested_values?.model_name === modelName,
    )
    .map((i) => i.entity_ref);
  const racks = assets.filter(
    (a) => a.asset_type === "rack" && a.display_name === suggested?.rack_name,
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
  const text =
    (
      {
        MODEL_REQUIRED: w(
          "选择并关联型号配置",
          "Associate a model configuration",
        ),
        PLACEMENT_REQUIRED: w("补齐机柜落位", "Complete rack placement"),
        PORT_SPECIFICATIONS_UNKNOWN: w(
          "完善已有端口规格",
          "Complete existing port specifications",
        ),
        PORTS_REQUIRED: w("采用端口结构", "Adopt port structures"),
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
        if (!v) close();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-3xl">
        <SheetHeader>
          <SheetTitle>{text}</SheetTitle>
          <SheetDescription>
            {w(
              "系统带入已知信息；保存后重新计算固定版本上的差额。",
              "Known information is supplied below. Recalculate the pinned gaps after saving.",
            )}{" "}
            · {finished.length}/{items.length}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-5 p-5">
          <ErrorNotice error={assetQuery.error || template.error} />
          <div className="flex gap-2 overflow-x-auto pb-2">
            {items.map((x, n) => (
              <Button
                key={x.result_id}
                variant={index === n ? "secondary" : "outline"}
                size="sm"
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
                      "预期模板与登记端口分别保存。只登记需要采用的结构，规划数据不会成为实际观测。",
                      "Expected templates and registered ports are separate. Adopt the required structure as planning data; it is not an observation.",
                    )
                  : w(
                      "下面直接复用现有工程操作和已识别值，不需要重新查找设备。",
                      "The existing engineering actions and recognized values are available below. No need to find the device again.",
                    )}
            </p>
            <p className="mt-2 text-xs text-muted-foreground">
              {context?.requirement_ids.join(" · ")} ·{" "}
              {context?.affected_views.join(" / ")}
            </p>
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
                    <Link to={`/kickoff/results/${src.import_id}?view=records`}>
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
            <AdoptPlacementGroup items={items} updated={updated} />
          )}
          {canWrite &&
            item.rule_id === "PORTS_REQUIRED" &&
            !!context?.recognized_ports?.length && (
              <AdoptPortGroup
                key={item.result_id}
                assetId={item.entity_ref}
                ports={context.recognized_ports}
                templates={template.data?.port_templates || []}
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
          ) : finished.includes(item.result_id) ? (
            <div className="rounded-lg border p-4 text-sm">
              {w(
                "本项已保存，完成本组后重新计算差额。",
                "Saved. Recalculate gaps after completing this group.",
              )}
            </div>
          ) : item.rule_id === "PLACEMENT_REQUIRED" ? (
            <PlacementForm
              key={item.result_id}
              assetId={item.entity_ref}
              rack={false}
              initial={{
                rack_id:
                  !context?.conflicting_fields?.includes("rack_name") &&
                  racks.length === 1
                    ? racks[0].asset_id
                    : undefined,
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
          ) : ["PORTS_REQUIRED", "PORT_SPECIFICATIONS_UNKNOWN"].includes(
              item.rule_id,
            ) ? (
            <NetworkEndpoints
              key={item.result_id}
              assetId={item.entity_ref}
              planning
              onSaved={updated}
              templates={template.data?.port_templates || []}
              templateEvidence={
                context?.model_revision_id
                  ? `cmdb:model_revision:${context.model_revision_id}`
                  : undefined
              }
            />
          ) : item.rule_id === "MODEL_REQUIRED" && asset ? (
            <Button
              onClick={() =>
                setBinding(
                  [
                    asset,
                    ...assets.filter((a) => a.asset_id !== asset.asset_id),
                  ]
                    .filter(
                      (a) =>
                        a.asset_type === asset.asset_type &&
                        (modelName
                          ? compatibleModelIds.includes(a.asset_id)
                          : a.asset_id === asset.asset_id),
                    )
                    .slice(0, 200),
                )
              }
            >
              {w(
                "为同类对象批量关联配置",
                "Associate configurations for this device group",
              )}
            </Button>
          ) : item.rule_id === "RACK_GEOMETRY_REQUIRED" ? (
            <Button asChild>
              <Link to="/cmdb/models" target="_blank" rel="noreferrer">
                {w("核验机柜型号配置", "Review the rack model configuration")}
              </Link>
            </Button>
          ) : (
            <p className="rounded-lg border p-4 text-sm text-muted-foreground">
              {w(
                "当前写入契约尚未开放此字段。角色未知会保留在未分类组，不要求填写无法保存的内容。",
                "The current write contract does not expose this field. Unknown roles remain unclassified; there is no unsupported input form.",
              )}
            </p>
          )}
          <div className="flex justify-end border-t pt-4">
            <Button
              variant="outline"
              onClick={() => {
                updated();
                close();
              }}
            >
              {w("完成本组，返回重算", "Finish group and recalculate")}
            </Button>
          </div>
          {binding?.length ? (
            <ModelBinding
              asset={binding[0]}
              assets={binding}
              onUpdated={updated}
              onClose={() => {
                setBinding(undefined);
                updated();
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
