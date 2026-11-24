import { useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Loader2, Plus, Trash2, Save } from "lucide-react";
import { ErrorNotice } from "../admin/common";
import { syncAddressPlan } from "./addressing-api";
import { useEngineering } from "../project/context";
type S = components["schemas"];
export function AddressEditor({
  ids,
  focusAddress,
  workspace,
  queryKey,
  syncPlan = true,
  onSaved,
  onCancel,
}: {
  ids: string[];
  focusAddress?: "management" | "loopback";
  workspace: S["FabricWorkspace"];
  queryKey: unknown[];
  syncPlan?: boolean;
  onSaved: () => void;
  onCancel: () => void;
}) {
  const { i18n } = useTranslation();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const cache = useQueryClient();
  const engineering = useEngineering();
  const can = engineering.data?.permissions.includes("fabric.blueprint.write");
  const [page, setPage] = useState(0);
  const pageIds = ids.slice(page * 25, (page + 1) * 25);
  const [edits, setEdits] = useState<
    Record<string, S["FabricPreparationItem"]>
  >({});
  const [savedCount, setSavedCount] = useState(0);
  const [pasteError, setPasteError] = useState("");
  const source = useQuery({
    queryKey: [...queryKey, "address-editor", workspace.revision, pageIds],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: pageIds.join(","), limit: 25 } },
        })
        .then(unwrap),
    retry: false,
  });
  const prep = new Map(source.data?.preparation?.map((v) => [v.asset_id, v]));
  const update = (id: string, patch: Partial<S["FabricPreparationItem"]>) =>
    setEdits((all) => ({
      ...all,
      [id]: {
        ...(all[id] || {
          asset_id: id,
          expected_revision: prep.get(id)?.revision || 0,
        }),
        ...patch,
      },
    }));
  const goals = (id: string) =>
    edits[id]?.addressing || prep.get(id)?.addressing || [];
  const setGoal = (
    id: string,
    purpose: S["FabricInterfaceAddressTarget"]["purpose"],
    key: string,
    value: string,
  ) => {
    const all = [...goals(id)];
    const index = all.findIndex((v) => v.purpose === purpose);
    const old = all[index] || {
      purpose,
      interface_name: purpose === "management" ? "eth0" : "lo",
      addresses: [],
      vrf: purpose === "management" ? "mgmt" : "default",
    };
    const next = {
      ...old,
      [key]:
        key === "addresses"
          ? value.split(/[;,\n；\s]+/).filter(Boolean)
          : value || undefined,
    };
    if (index < 0) all.push(next);
    else all[index] = next;
    update(id, {
      addressing:
        key === "addresses" && !value.trim()
          ? all.filter((v) => v.purpose !== purpose)
          : all,
    });
  };
  const save = useMutation({
    mutationFn: async () => {
      const values = Object.values(edits);
      setSavedCount(0);
      for (let i = 0; i < values.length; i += 200) {
        await api
          .PUT("/fabric/devices/preparation", {
            params: { header: csrfHeaders() },
            body: {
              workspace_revision: workspace.revision,
              items: values.slice(i, i + 200),
            },
          })
          .then(unwrap);
        setSavedCount(i + values.slice(i, i + 200).length);
        setEdits((current) => {
          const next = { ...current };
          for (const item of values.slice(i, i + 200))
            delete next[item.asset_id];
          return next;
        });
      }
      setEdits({});
      // 原确认接口固定新地址目标；不重新调用AI，不修改旧命令工件或执行设备。
      if (syncPlan) await syncAddressPlan(workspace.revision);
    },
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey });
      onSaved();
    },
    onError: () => {
      void cache.invalidateQueries({ queryKey });
    },
  });
  const entries = source.data?.items || [];
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <span className="text-sm">
          {ids.length}
          {w(" 台设备 · 仅保存修改项", " devices · save edited values")}
        </span>
        <div className="flex gap-2">
          <Button
            variant="outline"
            onClick={onCancel}
            disabled={save.isPending}
          >
            {w("取消", "Cancel")}
          </Button>
          <Button
            disabled={
              !can ||
              (!Object.keys(edits).length && !savedCount) ||
              save.isPending
            }
            onClick={() => save.mutate()}
          >
            {save.isPending ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <Save className="size-4" />
            )}
            {syncPlan
              ? w("保存并更新规划", "Save & update plan")
              : w("保存地址", "Save addresses")}
          </Button>
        </div>
      </div>
      <ErrorNotice error={source.error || save.error} />
      {savedCount > 0 && save.error && (
        <p className="text-sm text-warning">
          {w(
            `已保存 ${savedCount} 台地址。请刷新规划确认同步结果。`,
            `${savedCount} device addresses saved. Refresh the plan to check synchronization.`,
          )}
        </p>
      )}
      {pasteError && (
        <p role="alert" className="text-sm text-destructive">
          {pasteError}
        </p>
      )}
      <div
        className="overflow-auto rounded-lg border"
        onPaste={(event) => {
          const text = event.clipboardData.getData("text/plain");
          if (!text.includes("\t") && !text.includes("\n")) return;
          const input = event.target as HTMLInputElement;
          const id = input.dataset.asset;
          const col = Number(input.dataset.column);
          if (!id || !Number.isInteger(col)) return;
          event.preventDefault();
          const rows = text
            .trimEnd()
            .split(/\r?\n/)
            .map((line) => line.split("\t"));
          const offset = entries.findIndex((d) => d.ci_id === id);
          if (offset < 0 || offset + rows.length > entries.length) {
            setPasteError(
              w(
                "粘贴范围超过当前页或可编辑列，请分批粘贴或使用Excel导入",
                "Pasted rows exceed this page. Paste in batches or import Excel.",
              ),
            );
            return;
          }
          setPasteError("");
          setEdits((previous) => {
            const next = { ...previous };
            for (let row = 0; row < rows.length; row++) {
              const asset = entries[offset + row].ci_id;
              const current = prep.get(asset);
              const value = {
                ...(next[asset] || {
                  asset_id: asset,
                  expected_revision: current?.revision || 0,
                }),
              };
              const addresses = structuredClone(
                value.addressing || current?.addressing || [],
              );
              rows[row].forEach((raw, index) => {
                const column = col + index;
                if (column > 4) return;
                if (column === 0) {
                  value.management_host = raw;
                  return;
                }
                const purpose = column === 4 ? "loopback" : "management";
                let goal = addresses.find((v) => v.purpose === purpose);
                if (!goal) {
                  goal = {
                    purpose,
                    interface_name: purpose === "management" ? "eth0" : "lo",
                    addresses: [],
                  };
                  addresses.push(goal);
                }
                if (column === 1 || column === 4)
                  goal.addresses = raw.split(/[;,；\s]+/).filter(Boolean);
                else if (column === 2) goal.gateway = raw || undefined;
                else goal.vrf = raw || undefined;
              });
              value.addressing = addresses.filter((v) => v.addresses.length);
              next[asset] = value;
            }
            return next;
          });
        }}
      >
        <table className="w-full min-w-[750px] text-left text-sm">
          <thead className="bg-muted/40">
            <tr>
              {[
                w("设备", "Device"),
                w("当前接入地址", "Current access address"),
                w("管理IP/前缀", "Management IP/prefix"),
                w("网关", "Gateway"),
                "VRF",
                w("Loopback IP/前缀", "Loopback IP/prefix"),
              ].map((h) => (
                <th key={h} className="px-3 py-2 font-medium">
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {entries.map((d) => {
              const all = goals(d.ci_id);
              const m = all.find((v) => v.purpose === "management"),
                l = all.find((v) => v.purpose === "loopback");
              return (
                <tr key={d.ci_id} className="border-t">
                  <td className="max-w-52 px-3 py-3 font-medium">
                    {d.display_name}
                  </td>
                  <td className="px-2 py-3">
                    <Input
                      disabled={!can || save.isPending}
                      data-asset={d.ci_id}
                      data-column={0}
                      aria-label={
                        d.display_name +
                        " " +
                        w("当前接入地址", "Current access address")
                      }
                      value={
                        edits[d.ci_id]?.management_host ??
                        prep.get(d.ci_id)?.management_host ??
                        ""
                      }
                      onChange={(e) =>
                        update(d.ci_id, { management_host: e.target.value })
                      }
                    />
                  </td>
                  {(
                    [
                      [
                        "management",
                        "addresses",
                        m?.addresses.join("; ") || "",
                        "192.0.2.10/24",
                      ],
                      ["management", "gateway", m?.gateway || "", "192.0.2.1"],
                      ["management", "vrf", m?.vrf || "", "mgmt"],
                      [
                        "loopback",
                        "addresses",
                        l?.addresses.join("; ") || "",
                        "10.255.0.1/32",
                      ],
                    ] as const
                  ).map(([purpose, key, value, hint], column) => (
                    <td key={purpose + key} className="px-2 py-3">
                      <Input
                        disabled={!can || save.isPending}
                        data-asset={d.ci_id}
                        data-column={column + 1}
                        autoFocus={
                          focusAddress === purpose && key === "addresses"
                        }
                        aria-label={`${d.display_name} ${purpose} ${key}`}
                        placeholder={hint}
                        value={value}
                        onChange={(e) =>
                          setGoal(d.ci_id, purpose, key, e.target.value)
                        }
                      />
                    </td>
                  ))}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {ids.length > 25 && (
        <div className="flex items-center justify-end gap-2 text-sm">
          <Button
            variant="outline"
            disabled={!page || save.isPending}
            onClick={() => setPage((p) => p - 1)}
          >
            {w("上一页", "Previous")}
          </Button>
          {page + 1} / {Math.ceil(ids.length / 25)}
          <Button
            variant="outline"
            disabled={(page + 1) * 25 >= ids.length || save.isPending}
            onClick={() => setPage((p) => p + 1)}
          >
            {w("下一页", "Next")}
          </Button>
        </div>
      )}
      {ids.length === 1 && entries[0] && (
        <section className="space-y-3 rounded-lg border p-4">
          <div className="flex items-center justify-between">
            <h3 className="font-medium">
              {w("接口地址与接入设置", "Interface addresses & access settings")}
            </h3>
            <Button
              size="sm"
              variant="outline"
              disabled={!can || save.isPending}
              onClick={() =>
                update(ids[0], {
                  addressing: [
                    ...goals(ids[0]),
                    { purpose: "interface", interface_name: "", addresses: [] },
                  ],
                })
              }
            >
              <Plus className="size-3" />
              {w("添加接口地址", "Add interface addresses")}
            </Button>
          </div>
          {goals(ids[0]).map((g, i) => (
            <div
              key={i}
              className="grid grid-cols-[1fr_1fr_2fr_auto] items-end gap-2"
            >
              <div>
                <Label>{w("接口", "Interface")}</Label>
                <Input
                  disabled={!can || save.isPending}
                  value={g.interface_name}
                  onChange={(e) => {
                    const a = [...goals(ids[0])];
                    a[i] = { ...g, interface_name: e.target.value };
                    update(ids[0], { addressing: a });
                  }}
                />
              </div>
              <div>
                <Label>VRF</Label>
                <Input
                  disabled={!can || save.isPending}
                  value={g.vrf || ""}
                  onChange={(e) => {
                    const a = [...goals(ids[0])];
                    a[i] = { ...g, vrf: e.target.value || undefined };
                    update(ids[0], { addressing: a });
                  }}
                />
              </div>
              <div>
                <Label>
                  {w(
                    "IP/前缀，多个用分号分隔",
                    "IP/prefix; semicolon separated",
                  )}
                </Label>
                <Input
                  disabled={!can || save.isPending}
                  value={g.addresses.join("; ")}
                  onChange={(e) => {
                    const a = [...goals(ids[0])];
                    a[i] = {
                      ...g,
                      addresses: e.target.value
                        .split(/[;,\s；]+/)
                        .filter(Boolean),
                    };
                    update(ids[0], { addressing: a });
                  }}
                />
              </div>
              <Button
                variant="ghost"
                size="icon"
                disabled={!can || save.isPending}
                aria-label={w("删除地址目标", "Remove address target")}
                onClick={() =>
                  update(ids[0], {
                    addressing: goals(ids[0]).filter((_, j) => j !== i),
                  })
                }
              >
                <Trash2 className="size-4" />
              </Button>
            </div>
          ))}
          <details className="text-sm">
            <summary className="cursor-pointer text-muted-foreground">
              {w("登录用户与端口", "Login user & port")}
            </summary>
            <div className="mt-3 grid grid-cols-2 gap-3">
              <Input
                disabled={!can || save.isPending}
                aria-label="SSH username"
                placeholder="SSH username"
                value={
                  edits[ids[0]]?.ssh_username ??
                  prep.get(ids[0])?.ssh_username ??
                  ""
                }
                onChange={(e) =>
                  update(ids[0], { ssh_username: e.target.value })
                }
              />
              <Input
                disabled={!can || save.isPending}
                aria-label="SSH port"
                type="number"
                min={1}
                max={65535}
                value={
                  edits[ids[0]]?.ssh_port ?? prep.get(ids[0])?.ssh_port ?? 22
                }
                onChange={(e) =>
                  update(ids[0], { ssh_port: Number(e.target.value) })
                }
              />
            </div>
          </details>
        </section>
      )}
    </div>
  );
}
