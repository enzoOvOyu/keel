import { useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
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
type S = components["schemas"];
export function AdoptPortGroup({
  assetId,
  ports,
  updated,
}: {
  assetId: string;
  ports: NonNullable<S["KickoffTopologyGapContext"]["recognized_ports"]>;
  updated: () => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [fallback, setFallback] = useState("unknown");
  const [confirmed, setConfirmed] = useState(false);
  const [saved, setSaved] = useState<string[]>([]);
  const [failures, setFailures] = useState<{ name: string; message: string }[]>(
    [],
  );
  const attempt = useRef({
    key: crypto.randomUUID(),
    at: new Date().toISOString(),
  });
  const revisions = useRef(new Map<string, number>());
  const rows = ports.map((port, index) => ({
    port,
    index,
    kind: fallback,
    speeds: [] as number[],
  }));
  const eligible = rows.filter(
    (r) => r.kind && r.port.evidence_refs.length > 0,
  );
  const apply = useMutation({
    mutationFn: async () => {
      const errors: { name: string; message: string }[] = [];
      let changed = false;
      for (const row of eligible) {
        if (saved.includes(row.port.name)) continue;
        try {
          if (!revisions.current.has(row.port.name)) {
            const owner = unwrap(
              await api.GET("/cmdb/assets/{assetId}", {
                params: { path: { assetId } },
              }),
            );
            revisions.current.set(row.port.name, owner.data.revision);
          }
          unwrap(
            await api.POST("/cmdb/assets/{assetId}/ports", {
              params: {
                path: { assetId },
                header: {
                  ...csrfHeaders(),
                  "If-Match": String(revisions.current.get(row.port.name)),
                  "Idempotency-Key": attempt.current.key + ":" + row.index,
                },
              },
              body: {
                name: row.port.name,
                port_kind: row.kind,
                supported_speed_bps: row.speeds,
                component_id: null,
                ib_port_guid: null,
                fact_state: "planned",
                valid_from: attempt.current.at,
                evidence_ref: row.port.evidence_refs[0],
              },
            }),
          );
          changed = true;
          setSaved((old) => [...old, row.port.name]);
        } catch (e) {
          errors.push({
            name: row.port.name,
            message: e instanceof Error ? e.message : String(e),
          });
        }
      }
      setFailures(errors);
      if (changed) updated();
    },
  });
  return (
    <section className="space-y-3 rounded-lg border p-4">
      <h4 className="text-sm font-semibold">
        {w("采用端接表中的端口", "Adopt ports from the connection schedule")} ·{" "}
        {ports.length}
      </h4>
      <p className="text-xs leading-5 text-muted-foreground">
        {w(
          "名称和证据直接来自已识别端接，仅登记资料中的规划端点。技术未明确时保留未知，不按名称套用型号模板；实际物理端口、组件和分拆映射待实施阶段确认。",
          "Register only source-backed planned endpoints. Keep undeclared technology unknown; names do not map model templates. Physical port, component and breakout mappings await implementation evidence.",
        )}
      </p>
      <Select
        value={fallback}
        disabled={apply.isPending || saved.length > 0}
        onValueChange={(v) => {
          setFallback(v);
          setConfirmed(false);
        }}
      >
        <SelectTrigger
          aria-label={w(
            "来源明确的规划技术（可未知）",
            "Source-declared planned technology (unknown allowed)",
          )}
        >
          <SelectValue
            placeholder={w(
              "资料未明确时保持未知",
              "Keep unknown unless declared in the source",
            )}
          />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="unknown">
            {w("未知（资料未明确）", "Unknown (not declared)")}
          </SelectItem>
          <SelectItem value="ethernet">Ethernet</SelectItem>
          <SelectItem value="infiniband">InfiniBand</SelectItem>
          <SelectItem value="management">
            {w("管理端口", "Management")}
          </SelectItem>
          <SelectItem value="other">{w("其他", "Other")}</SelectItem>
        </SelectContent>
      </Select>
      <div className="max-h-48 divide-y overflow-y-auto rounded border px-3">
        {rows.map((r) => (
          <p key={r.port.name} className="py-2 text-xs">
            {r.port.name} · {r.kind || w("类型待确定", "Type unknown")} ·{" "}
            {r.speeds.length
              ? r.speeds.map((n) => `${n / 1e9}G`).join(" / ")
              : w("支持速率未知", "Supported speeds unknown")}
            {saved.includes(r.port.name) ? " ✓" : ""}
          </p>
        ))}
      </div>
      <p className="text-xs text-muted-foreground">
        {w("可采用", "Ready")} {eligible.length}/{ports.length} ·{" "}
        {w("已保存", "Saved")} {saved.length}
      </p>
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={!eligible.length || apply.isPending}
          onClick={() => setConfirmed(true)}
        >
          {w("确认上述端口与类型", "Confirm ports and types")}
        </Button>
        <Button
          size="sm"
          disabled={!confirmed || apply.isPending}
          onClick={() => apply.mutate()}
        >
          {apply.isPending
            ? w("正在保存", "Saving")
            : w("登记为规划端口", "Register planned ports")}
        </Button>
      </div>
      <ErrorNotice error={apply.error} />
      {failures.map((f) => (
        <p key={f.name} className="text-xs text-destructive">
          {f.name} · {f.message}
        </p>
      ))}
    </section>
  );
}
