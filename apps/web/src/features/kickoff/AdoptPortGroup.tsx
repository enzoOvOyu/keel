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
  templates,
  updated,
}: {
  assetId: string;
  ports: NonNullable<S["KickoffTopologyGapContext"]["recognized_ports"]>;
  templates: S["CmdbPortTemplate"][];
  updated: () => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [fallback, setFallback] = useState("");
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
  const rows = ports.map((port, index) => {
    const matches = templates.filter(
      (t) => t.name === port.name && !t.component_template_ref,
    );
    const template = matches.length === 1 ? matches[0] : undefined;
    return {
      port,
      index,
      kind: template?.port_kind || fallback,
      speeds: template?.supported_speed_bps || [],
    };
  });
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
          "名称和证据直接来自已识别端接。名称与根端口模板完全匹配时复用其规格；其他端口只补充类型，未提供的支持速率保持未知。不会创建分拆模式或组件归属。",
          "Names and evidence come from recognized connections. Exact root-template matches supply specifications. Choose a type for other ports; undeclared supported speeds stay unknown. Breakout modes and component ownership are not inferred.",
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
          aria-label={w("未匹配模板端口的类型", "Type for unmatched ports")}
        >
          <SelectValue
            placeholder={w(
              "仅为规格未知的端口选择类型",
              "Choose the type for ports with unknown specifications",
            )}
          />
        </SelectTrigger>
        <SelectContent>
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
