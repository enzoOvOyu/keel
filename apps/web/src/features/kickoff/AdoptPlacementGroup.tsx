import { useMemo, useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectValue,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { PlacementForm } from "../cmdb/Placements";
import { useEngineering } from "../project/context";
import { newPlanningID } from "./interactive-api";

type S = components["schemas"];
type Face = S["CmdbPlacementCreate"]["mounting_face"];

export function AdoptPlacementGroup({
  items,
  initialItem,
  close,
  updated,
  sourceReviewPath,
}: {
  items: S["KickoffRuleResult"][];
  initialItem?: string;
  close: () => void;
  updated: () => void;
  sourceReviewPath?: string;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const project = scope.data?.project_id;
  const deployment = scope.data?.deployment_id;
  const canWrite = scope.data?.permissions.includes("cmdb.assets.update");
  const [face, setFace] = useState<Face | "">("");
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [detail, setDetail] = useState(initialItem);
  const [proofId, setProofId] = useState<string>();
  const [receipts, setReceipts] = useState<
    Record<string, { error?: string; face?: Face }>
  >({});
  const attempts = useRef(new Map<string, { key: string; at: string }>());
  const racks = useQuery({
    queryKey: ["cmdb", "placement-racks", project, deployment],
    enabled: !!project,
    queryFn: async () => {
      const all: S["CmdbAsset"][] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/assets", {
            params: {
              query: {
                project_id: project!,
                asset_type: "rack",
                limit: 200,
                cursor,
              },
            },
          }),
        );
        all.push(...page.items);
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return all;
    },
  });
  const proof = useQuery({
    queryKey: ["kickoff", "gap-evidence", project, proofId],
    enabled: !!proofId,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/evidence/{evidenceId}", {
          params: { path: { evidenceId: proofId! } },
        }),
      ),
  });
  const rows = useMemo(
    () =>
      items
        .map((item) => {
          const context = item.preparation_context;
          const values = context?.suggested_values;
          const matching = racks.data?.filter((rack) =>
            values?.rack_id
              ? rack.asset_id === values.rack_id
              : rack.display_name === values?.rack_name,
          );
          const rack = matching?.length === 1 ? matching[0] : undefined;
          const placementRackId = values?.rack_id ?? rack?.asset_id;
          const source = context?.source_candidates.find(
            (candidate) => candidate.evidence_refs.length,
          );
          const evidence = source?.evidence_refs[0];
          const ready =
            context?.input_state === "source_available" &&
            !!placementRackId &&
            values?.u_start != null &&
            values.u_height != null &&
            !!evidence;
          return {
            context,
            values,
            placementRackId,
            evidence,
            ready,
            id: item.entity_ref,
            name: context?.display_name || item.entity_ref,
            rackName:
              rack?.display_name || values?.rack_name || placementRackId || "—",
          };
        })
        .sort(
          (a, b) =>
            a.rackName.localeCompare(b.rackName, undefined, {
              numeric: true,
            }) ||
            (a.values?.u_start ?? Infinity) - (b.values?.u_start ?? Infinity) ||
            a.name.localeCompare(b.name),
        ),
    [items, racks.data],
  );
  const visible = rows.filter((row) =>
    [
      row.name,
      row.rackName,
      row.context?.asset_type,
      row.context?.asset_type === "switch" ? "交换机" : undefined,
      row.values?.model_name,
    ].some((value) =>
      value?.toLowerCase().includes(search.trim().toLowerCase()),
    ),
  );
  const saved = (id: string) => !!receipts[id] && !receipts[id].error;
  const selectable = visible.filter((row) => row.ready && !saved(row.id));
  const group = rows.filter(
    (row) => row.ready && !saved(row.id) && selected.includes(row.id),
  );
  const active = rows.find((row) => row.id === detail);
  const apply = useMutation({
    mutationFn: async (batch: typeof group) => {
      let changed = false;
      for (const row of batch) {
        const mounting = (row.values?.mounting_face || face) as Face;
        const attemptKey = row.id + ":" + mounting;
        let attempt = attempts.current.get(attemptKey);
        if (!attempt) {
          attempt = { key: newPlanningID(), at: new Date().toISOString() };
          attempts.current.set(attemptKey, attempt);
        }
        try {
          unwrap(
            await api.POST("/cmdb/placements", {
              params: {
                header: { ...csrfHeaders(), "Idempotency-Key": attempt.key },
              },
              body: {
                asset_ci_id: row.id,
                rack_ci_id: row.placementRackId!,
                u_start: row.values!.u_start!,
                u_height: row.values!.u_height!,
                mounting_face: mounting,
                valid_from: attempt.at,
                fact_state: "planned",
                evidence_ref: row.evidence!,
              },
            }),
          );
          changed = true;
          setReceipts((old) => ({ ...old, [row.id]: { face: mounting } }));
          setSelected((old) => old.filter((id) => id !== row.id));
        } catch (e) {
          setReceipts((old) => ({
            ...old,
            [row.id]: { error: e instanceof Error ? e.message : String(e) },
          }));
        }
      }
      if (changed) updated();
    },
  });
  const someSelected = selectable.some((row) => selected.includes(row.id));
  const allSelected =
    selectable.length > 0 &&
    selectable.every((row) => selected.includes(row.id));
  const byFace: Record<Face, string> = {
    front: w("前面", "Front"),
    rear: w("后面", "Rear"),
    both: w("双面", "Both"),
  };
  const savedCount = rows.filter((row) => saved(row.id)).length;
  const failedCount = rows.filter((row) => receipts[row.id]?.error).length;
  const missingFace = group.some((row) => !row.values?.mounting_face);
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !apply.isPending) close();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-5xl">
        <SheetHeader>
          <SheetTitle>
            {w("补充机柜落位", "Complete rack placements")}
          </SheetTitle>
          <SheetDescription>
            {w(
              `机柜视图 · ${rows.length} 台设备`,
              `Rack view · ${rows.length} devices`,
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-4 px-4 pb-4">
          <ErrorNotice error={racks.error || apply.error} />
          <div className="flex flex-wrap items-end gap-3">
            <label className="grid flex-1 gap-1 text-sm">
              {w("筛选设备", "Filter devices")}
              <Input
                value={search}
                disabled={apply.isPending}
                onChange={(event) => {
                  setSearch(event.target.value);
                  setSelected([]);
                }}
                placeholder={w("设备、机柜或型号", "Device, rack or model")}
              />
            </label>
            {canWrite && (
              <div className="grid gap-1 text-sm">
                {w(
                  "批量安装面（仅填空缺）",
                  "Mounting face for missing values",
                )}
                <Select
                  value={face}
                  disabled={apply.isPending}
                  onValueChange={(value) => setFace(value as Face)}
                >
                  <SelectTrigger
                    aria-label={w("批量安装面", "Batch mounting face")}
                  >
                    <SelectValue placeholder={w("选择安装面", "Choose face")} />
                  </SelectTrigger>
                  <SelectContent>
                    {(Object.keys(byFace) as Face[]).map((value) => (
                      <SelectItem key={value} value={value}>
                        {byFace[value]}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}
            {canWrite && (
              <Button
                disabled={
                  !group.length || (!face && missingFace) || apply.isPending
                }
                onClick={() => apply.mutate(group)}
              >
                {apply.isPending
                  ? w("正在保存…", "Saving…")
                  : w(
                      `保存选中 ${group.length} 台`,
                      `Save ${group.length} selected devices`,
                    )}
              </Button>
            )}
          </div>
          <p role="status" className="text-sm text-muted-foreground">
            {w(
              `已选 ${selected.length} · 已保存 ${savedCount} · 失败 ${failedCount}`,
              `Selected ${selected.length} · Saved ${savedCount} · Failed ${failedCount}`,
            )}
          </p>
          {!canWrite && (
            <p className="text-sm">
              {w(
                "补录需要资产修改权限。",
                "Asset update permission is required.",
              )}
            </p>
          )}
          <div className="max-h-[55vh] overflow-auto rounded-lg border">
            <table className="w-full text-left text-sm">
              <thead className="sticky top-0 z-10 bg-background">
                <tr className="border-b">
                  {canWrite && (
                    <th className="p-2">
                      <Checkbox
                        aria-label={w(
                          "选择筛选结果中可批量保存的设备",
                          "Select eligible filtered devices",
                        )}
                        checked={
                          allSelected ||
                          (someSelected ? "indeterminate" : false)
                        }
                        disabled={apply.isPending || !selectable.length}
                        onCheckedChange={(checked) => {
                          const ids = selectable.map((row) => row.id);
                          setSelected((old) =>
                            checked
                              ? [...new Set([...old, ...ids])]
                              : old.filter((id) => !ids.includes(id)),
                          );
                        }}
                      />
                    </th>
                  )}
                  <th className="p-2">{w("设备", "Device")}</th>
                  <th className="p-2">{w("机柜", "Rack")}</th>
                  <th className="p-2">{w("起始 U", "Start U")}</th>
                  <th className="p-2">{w("占高", "Height")}</th>
                  <th className="p-2">{w("安装面", "Face")}</th>
                  <th className="p-2">{w("状态", "Status")}</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((row) => {
                  const displayFace =
                    receipts[row.id]?.face ||
                    row.values?.mounting_face ||
                    (selected.includes(row.id) ? face : "");
                  return (
                    <tr key={row.id} className="border-b last:border-0">
                      {canWrite && (
                        <td className="p-2">
                          <Checkbox
                            aria-label={row.name}
                            checked={selected.includes(row.id)}
                            disabled={
                              apply.isPending || !row.ready || saved(row.id)
                            }
                            onCheckedChange={(checked) =>
                              setSelected((old) =>
                                checked
                                  ? [...old, row.id]
                                  : old.filter((id) => id !== row.id),
                              )
                            }
                          />
                        </td>
                      )}
                      <td className="p-2">
                        <button
                          type="button"
                          className="text-left text-primary underline-offset-4 hover:underline"
                          aria-expanded={detail === row.id}
                          disabled={apply.isPending}
                          onClick={() => {
                            setDetail(detail === row.id ? undefined : row.id);
                            setProofId(undefined);
                          }}
                        >
                          {row.name}
                        </button>
                      </td>
                      <td className="p-2">{row.rackName}</td>
                      <td className="p-2">{row.values?.u_start ?? "—"}</td>
                      <td className="p-2">
                        {row.values?.u_height == null
                          ? "—"
                          : `${row.values.u_height}U`}
                      </td>
                      <td className="p-2">
                        {displayFace ? byFace[displayFace as Face] : "—"}
                      </td>
                      <td className="p-2">
                        {receipts[row.id]?.error ? (
                          <span role="alert" className="text-destructive">
                            {receipts[row.id].error}
                          </span>
                        ) : saved(row.id) ? (
                          w("已保存", "Saved")
                        ) : row.ready ? (
                          w("可批量保存", "Batch eligible")
                        ) : row.context?.input_state === "conflict" ? (
                          w("来源冲突", "Source conflict")
                        ) : racks.isPending && row.values?.rack_name ? (
                          w("核对机柜中", "Checking rack")
                        ) : (
                          w("待单独核对", "Needs review")
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            {!visible.length && (
              <p className="p-4 text-sm">
                {w("没有匹配的设备", "No matching devices")}
              </p>
            )}
          </div>
          {active && (
            <section
              aria-label={w("单台设备落位", "Individual device placement")}
              className="space-y-3 rounded-lg border p-4"
            >
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-sm font-medium">{active.name}</h3>
                {active.context?.source_candidates.map((source) => (
                  <div key={source.candidate_id} className="flex gap-1">
                    <Button size="sm" variant="link" asChild>
                      <Link
                        to={
                          sourceReviewPath ||
                          `/kickoff/results/${source.import_id}?view=records`
                        }
                      >
                        {w("来源记录", "Source record")}
                      </Link>
                    </Button>
                    {source.evidence_refs[0] && (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setProofId(source.evidence_refs[0])}
                      >
                        {w("原始证据", "Original evidence")}
                      </Button>
                    )}
                  </div>
                ))}
              </div>
              <ErrorNotice error={proof.error} />
              {proof.data && (
                <div className="break-words text-sm">
                  <p>{JSON.stringify(proof.data.locator)}</p>
                  <p>
                    {typeof proof.data.raw_value === "string"
                      ? proof.data.raw_value
                      : JSON.stringify(proof.data.raw_value)}
                  </p>
                </div>
              )}
              {canWrite && !saved(active.id) && !apply.isPending && (
                <PlacementForm
                  key={active.id}
                  assetId={active.id}
                  rack={false}
                  initial={{
                    rack_id: active.context?.conflicting_fields?.some(
                      (field) => field === "rack_name" || field === "rack_id",
                    )
                      ? undefined
                      : active.placementRackId,
                    u_start: active.context?.conflicting_fields?.includes(
                      "u_start",
                    )
                      ? undefined
                      : active.values?.u_start,
                    u_height: active.context?.conflicting_fields?.includes(
                      "u_height",
                    )
                      ? undefined
                      : active.values?.u_height,
                    mounting_face: active.context?.conflicting_fields?.includes(
                      "mounting_face",
                    )
                      ? undefined
                      : active.values?.mounting_face,
                    evidence_ref: active.evidence,
                  }}
                  done={async () => {
                    setReceipts((old) => ({ ...old, [active.id]: {} }));
                    setSelected((old) => old.filter((id) => id !== active.id));
                    updated();
                  }}
                />
              )}
            </section>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
