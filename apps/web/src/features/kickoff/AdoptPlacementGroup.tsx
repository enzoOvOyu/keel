import { useRef, useState } from "react";
import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectValue,
  SelectItem,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
type S = components["schemas"];
// Known source values are adopted as planned placements through the existing
// CMDB command. Each row has its own receipt; partial success is explicit.
export function AdoptPlacementGroup({
  items,
  updated,
}: {
  items: S["KickoffRuleResult"][];
  updated: () => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const [face, setFace] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [saved, setSaved] = useState<string[]>([]);
  const [failures, setFailures] = useState<{ name: string; message: string }[]>(
    [],
  );
  const attempt = useRef({
    key: crypto.randomUUID(),
    at: new Date().toISOString(),
  });
  const racks = useInfiniteQuery({
    queryKey: [
      "kickoff",
      "placement-racks",
      scope.data?.tenant_id,
      scope.data?.project_id,
    ],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          params: {
            query: {
              project_id: scope.data!.project_id!,
              asset_type: "rack",
              limit: 200,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const known = racks.data?.pages.flatMap((p) => p.items) || [];
  const eligible = items.flatMap((item) => {
    const c = item.preparation_context,
      v = c?.suggested_values;
    if (
      !c ||
      c.input_state !== "source_available" ||
      !v ||
      v.u_start == null ||
      v.u_height == null
    )
      return [];
    const match = known.filter((a) =>
      v.rack_id ? a.asset_id === v.rack_id : a.display_name === v.rack_name,
    );
    if (match.length !== 1) return [];
    const mounting = v.mounting_face || face;
    if (!["front", "rear", "both"].includes(mounting)) return [];
    const evidence = c.source_candidates.flatMap((s) => s.evidence_refs)[0];
    return evidence
      ? [
          {
            item,
            rack: match[0],
            values: v,
            mounting: mounting as "front" | "rear" | "both",
            evidence,
          },
        ]
      : [];
  });
  const apply = useMutation({
    mutationFn: async () => {
      let changed = false;
      const errors: { name: string; message: string }[] = [];
      for (const row of eligible) {
        if (saved.includes(row.item.entity_ref)) continue;
        try {
          unwrap(
            await api.POST("/cmdb/placements", {
              params: {
                header: {
                  ...csrfHeaders(),
                  "Idempotency-Key":
                    attempt.current.key + ":" + row.item.entity_ref,
                },
              },
              body: {
                asset_ci_id: row.item.entity_ref,
                rack_ci_id: row.rack.asset_id,
                u_start: row.values.u_start!,
                u_height: row.values.u_height!,
                mounting_face: row.mounting,
                valid_from: attempt.current.at,
                fact_state: "planned",
                evidence_ref: row.evidence,
              },
            }),
          );
          changed = true;
          setSaved((old) => [...old, row.item.entity_ref]);
        } catch (e) {
          errors.push({
            name: row.item.preparation_context!.display_name,
            message: e instanceof Error ? e.message : String(e),
          });
        }
      }
      setFailures(errors);
      if (changed) updated();
    },
  });
  return (
    <details className="rounded-lg border bg-card p-4">
      <summary className="cursor-pointer text-sm font-medium">
        {w("整组采用来源落位", "Adopt source placements together")}
      </summary>
      <div className="mt-3 space-y-3">
        <p className="text-xs leading-5 text-muted-foreground">
          {w(
            "保留每台设备已有的机柜、U位和高度，只对来源未写明的安装面统一选择。机柜身份不唯一、信息缺失或冲突的记录继续单独处理。",
            "Reuse each device’s rack, U position and height. Choose a shared mounting face only where absent. Ambiguous, incomplete or conflicting rows remain for individual decisions.",
          )}
        </p>
        <Select
          value={face}
          disabled={apply.isPending || saved.length > 0}
          onValueChange={(v) => {
            setFace(v);
            setConfirmed(false);
          }}
        >
          <SelectTrigger
            aria-label={w(
              "来源缺失时采用的安装面",
              "Mounting face for missing source values",
            )}
          >
            <SelectValue
              placeholder={w(
                "选择未明确的安装面",
                "Choose the missing mounting face",
              )}
            />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="front">{w("前面", "Front")}</SelectItem>
            <SelectItem value="rear">{w("后面", "Rear")}</SelectItem>
            <SelectItem value="both">{w("双面", "Both")}</SelectItem>
          </SelectContent>
        </Select>
        <ErrorNotice error={racks.error || apply.error} />
        {racks.hasNextPage && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => void racks.fetchNextPage()}
            disabled={racks.isFetchingNextPage}
          >
            {w("继续读取项目机柜", "Load more project racks")}
          </Button>
        )}
        <p className="text-xs">
          {w("可采用", "Ready to adopt")} {eligible.length} / {items.length} ·{" "}
          {w("已保存", "Saved")} {saved.length}
        </p>
        {eligible.length > 0 && (
          <div className="max-h-40 overflow-y-auto rounded border px-3">
            {eligible.map((row) => (
              <p
                key={row.item.entity_ref}
                className="border-b py-2 text-xs last:border-0"
              >
                {row.item.preparation_context?.display_name} →{" "}
                {row.rack.display_name} · U {row.values.u_start} ·{" "}
                {row.values.u_height} U · {row.mounting}
              </p>
            ))}
          </div>
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={!eligible.length || apply.isPending}
            onClick={() => setConfirmed(true)}
          >
            {w("确认上述范围与落位", "Confirm scope and placements")}
          </Button>
          <Button
            size="sm"
            disabled={
              !confirmed ||
              apply.isPending ||
              !scope.data?.permissions.includes("cmdb.assets.update")
            }
            onClick={() => apply.mutate()}
          >
            {apply.isPending
              ? w("正在保存", "Saving")
              : w("采用规划落位", "Adopt planned placements")}
          </Button>
        </div>
        {failures.map((f) => (
          <p key={f.name} className="text-xs text-destructive">
            {f.name} · {f.message}
          </p>
        ))}
      </div>
    </details>
  );
}
