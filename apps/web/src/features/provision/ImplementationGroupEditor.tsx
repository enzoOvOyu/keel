import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { ErrorNotice } from "../admin/common";
import type { S, Target, Words } from "./ExecutionShared";

const selectStyle = "h-9 min-w-0 rounded-md border bg-background px-2 text-sm";
import { Plus, Trash2 } from "lucide-react";
import { Link } from "@/routing";
import { useAlignmentLinks } from "./AlignmentNetworkPlan";
import { ImplementationReleasedPlan } from "./ImplementationReleasedPlan";
import { targetKind } from "./TargetKind";
type Group = S["ProvisionImplementationGroup"];
const kindOf = (t: Target) =>
  targetKind(t.asset_type, t.device_role, t.baseline?.expected_gpu_count) ??
  "server";
export function GroupEditor({
  initial,
  targets,
  cacheKey,
  writable,
  busy,
  save,
  commands,
  w,
  roleLabel,
}: {
  initial: Group[];
  targets: Target[];
  cacheKey: unknown[];
  writable: boolean;
  busy: boolean;
  save: (groups: Group[]) => void;
  commands?: string;
  w: Words;
  roleLabel: (kind: string) => string;
}) {
  const [groups, setGroups] = useState(() => {
    if (initial.length) return initial;
    const groups = new Map<Group["kind"], Group>();
    for (const target of targets) {
      const kind = kindOf(target);
      if (kind === "storageAppliance") continue;
      const group = groups.get(kind) ?? {
        kind,
        name: roleLabel(kind),
        target_ids: [],
        packages: [],
        services: [],
        addresses: [],
      };
      group.target_ids.push(target.target_id);
      groups.set(kind, group);
    }
    return [...groups.values()];
  });
  const [index, setIndex] = useState(0);
  const group = groups[index];
  const kinds = [
    ...new Set(
      targets
        .map(kindOf)
        .filter((k): k is Group["kind"] => k !== "storageAppliance"),
    ),
  ];
  const patch = (patch: Partial<Group>) =>
    setGroups((rows) =>
      rows.map((row, i) => (i === index ? { ...row, ...patch } : row)),
    );
  const otherTargets = new Set(
    groups.flatMap((row, i) => (i === index ? [] : row.target_ids)),
  );
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        save(groups);
      }}
      className="space-y-3"
    >
      <div className="flex justify-between gap-2">
        <Button
          type="button"
          variant="outline"
          disabled={!writable || !kinds.length}
          onClick={() => {
            setIndex(groups.length);
            setGroups([
              ...groups,
              {
                name: "",
                kind: kinds[0]!,
                target_ids: [],
                packages: [],
                services: [],
                addresses: [],
              },
            ]);
          }}
        >
          <Plus />
          {w("新增实施组", "Add group")}
        </Button>
        <div className="flex gap-2">
          {commands && (
            <Button asChild variant="outline">
              <Link to={commands}>{w("查看命令", "View commands")}</Link>
            </Button>
          )}
          <Button disabled={!writable || busy || !groups.length}>
            {w("保存方案", "Save plan")}
          </Button>
        </div>
      </div>
      <div className="grid min-w-0 gap-3 lg:grid-cols-[15rem_minmax(0,1fr)]">
        <aside className="space-y-1 rounded-lg border bg-card p-2">
          {groups.map((g, i) => (
            <Button
              type="button"
              key={i}
              className="w-full justify-between"
              variant={i === index ? "secondary" : "ghost"}
              onClick={() => setIndex(i)}
            >
              {g.name || roleLabel(g.kind)}
              <span>{g.target_ids.length}</span>
            </Button>
          ))}
        </aside>
        {group ? (
          <fieldset
            disabled={!writable || busy}
            className="min-w-0 space-y-4 rounded-lg border bg-card p-4"
          >
            <div className="grid gap-2 sm:grid-cols-[1fr_1fr_auto]">
              <Input
                required
                aria-label={w("组名称", "Group name")}
                placeholder={w("组名称", "Group name")}
                value={group.name}
                onChange={(e) => patch({ name: e.target.value })}
              />
              <select
                value={group.kind}
                aria-label={w("服务器类型", "Server type")}
                className={selectStyle}
                onChange={(e) =>
                  patch({
                    kind: e.target.value as Group["kind"],
                    target_ids: [],
                    addresses: [],
                  })
                }
              >
                {kinds.map((k) => (
                  <option key={k} value={k}>
                    {roleLabel(k)}
                  </option>
                ))}
              </select>
              <Button
                type="button"
                variant="ghost"
                aria-label={w("删除组", "Remove group")}
                onClick={() => {
                  setGroups(groups.filter((_, i) => i !== index));
                  setIndex(Math.max(0, index - 1));
                }}
              >
                <Trash2 />
              </Button>
            </div>
            <section>
              <h2 className="mb-2 font-medium">{w("目标设备", "Targets")}</h2>
              <div className="grid max-h-44 gap-2 overflow-auto sm:grid-cols-2">
                {targets
                  .filter((t) => kindOf(t) === group.kind)
                  .map((t) => (
                    <label key={t.target_id} className="flex gap-2 text-sm">
                      <input
                        type="checkbox"
                        disabled={otherTargets.has(t.target_id)}
                        checked={group.target_ids.includes(t.target_id)}
                        onChange={(e) =>
                          patch(
                            e.target.checked
                              ? {
                                  target_ids: [
                                    ...group.target_ids,
                                    t.target_id,
                                  ],
                                }
                              : {
                                  target_ids: group.target_ids.filter(
                                    (id) => id !== t.target_id,
                                  ),
                                  addresses: group.addresses.filter(
                                    (a) => a.target_id !== t.target_id,
                                  ),
                                },
                          )
                        }
                      />
                      {t.display_name}
                      {t.model_name && (
                        <span className="text-muted-foreground">
                          {t.model_name}
                        </span>
                      )}
                    </label>
                  ))}
              </div>
            </section>
            <ImplementationReleasedPlan
              targets={targets.filter((t) =>
                group.target_ids.includes(t.target_id),
              )}
              cacheKey={cacheKey}
              w={w}
            />
            <section className="space-y-2">
              <h2 className="font-medium">
                {w("安装软件包", "Install packages")}
              </h2>
              {group.packages.map((p, i) => (
                <div key={i} className="flex gap-2">
                  <Input
                    required
                    aria-label={w("包名", "Package name")}
                    placeholder={w("包名", "Package name")}
                    value={p.name}
                    onChange={(e) =>
                      patch({
                        packages: group.packages.map((x, j) =>
                          i === j ? { ...x, name: e.target.value } : x,
                        ),
                      })
                    }
                  />
                  <Input
                    required
                    aria-label={w("精确版本", "Exact version")}
                    placeholder={w("精确版本", "Exact version")}
                    value={p.version}
                    onChange={(e) =>
                      patch({
                        packages: group.packages.map((x, j) =>
                          i === j ? { ...x, version: e.target.value } : x,
                        ),
                      })
                    }
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    aria-label={w("移除包", "Remove package")}
                    onClick={() =>
                      patch({
                        packages: group.packages.filter((_, j) => i !== j),
                      })
                    }
                  >
                    <Trash2 />
                  </Button>
                </div>
              ))}
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() =>
                  patch({
                    packages: [...group.packages, { name: "", version: "" }],
                  })
                }
              >
                <Plus />
                {w("添加软件包", "Add package")}
              </Button>
            </section>
            <section className="space-y-2">
              <h2 className="font-medium">{w("服务", "Services")}</h2>
              {group.services.map((item, i) => (
                <div key={i} className="flex flex-wrap items-center gap-2">
                  <Input
                    required
                    className="w-48"
                    aria-label={w("服务名", "Service name")}
                    placeholder="example.service"
                    value={item.name}
                    onChange={(e) =>
                      patch({
                        services: group.services.map((x, j) =>
                          i === j ? { ...x, name: e.target.value } : x,
                        ),
                      })
                    }
                  />
                  {(["active", "enabled"] as const).map((field) => (
                    <label key={field} className="flex gap-1 text-sm">
                      <input
                        type="checkbox"
                        checked={item[field]}
                        onChange={(e) =>
                          patch({
                            services: group.services.map((x, j) =>
                              i === j ? { ...x, [field]: e.target.checked } : x,
                            ),
                          })
                        }
                      />
                      {field === "active"
                        ? w("运行", "Active")
                        : w("开机启用", "Enabled at boot")}
                    </label>
                  ))}
                  <Button
                    type="button"
                    variant="ghost"
                    aria-label={w("移除服务", "Remove service")}
                    onClick={() =>
                      patch({
                        services: group.services.filter((_, j) => i !== j),
                      })
                    }
                  >
                    <Trash2 />
                  </Button>
                </div>
              ))}
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() =>
                  patch({
                    services: [
                      ...group.services,
                      { name: "", active: true, enabled: true },
                    ],
                  })
                }
              >
                <Plus />
                {w("添加服务", "Add service")}
              </Button>
            </section>
            <section className="space-y-2">
              <h2 className="font-medium">
                {w("逐机静态地址", "Per-host static addresses")}
              </h2>
              {group.addresses.map((address, i) => (
                <AddressRow
                  key={i}
                  address={address}
                  targets={targets.filter((t) =>
                    group.target_ids.includes(t.target_id),
                  )}
                  cacheKey={cacheKey}
                  w={w}
                  update={(data) =>
                    patch({
                      addresses: group.addresses.map((x, j) =>
                        i === j ? { ...x, ...data } : x,
                      ),
                    })
                  }
                  remove={() =>
                    patch({
                      addresses: group.addresses.filter((_, j) => i !== j),
                    })
                  }
                />
              ))}
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={!group.target_ids.length}
                onClick={() =>
                  patch({
                    addresses: [
                      ...group.addresses,
                      {
                        target_id: group.target_ids[0]!,
                        connection_id: "",
                        cidr: "",
                      },
                    ],
                  })
                }
              >
                <Plus />
                {w("添加地址", "Add address")}
              </Button>
            </section>
          </fieldset>
        ) : (
          <p className="text-sm text-muted-foreground">
            {w(
              "建立实施组后设置服务器参数。",
              "Create a group to configure servers.",
            )}
          </p>
        )}
      </div>
    </form>
  );
}

function AddressRow({
  address,
  targets,
  cacheKey,
  w,
  update,
  remove,
}: {
  address: Group["addresses"][number];
  targets: Target[];
  cacheKey: unknown[];
  w: Words;
  update: (data: Partial<Group["addresses"][number]>) => void;
  remove: () => void;
}) {
  const target = targets.find((t) => t.target_id === address.target_id);
  const links = useAlignmentLinks(
    target ?? ({ target_id: "" } as Target),
    cacheKey,
  );
  return (
    <div className="grid gap-2 md:grid-cols-[1fr_1fr_1fr_1fr_auto]">
      <select
        className={selectStyle}
        aria-label={w("服务器", "Server")}
        value={address.target_id}
        onChange={(e) =>
          update({ target_id: e.target.value, connection_id: "" })
        }
      >
        {targets.map((t) => (
          <option key={t.target_id} value={t.target_id}>
            {t.display_name}
          </option>
        ))}
      </select>
      <select
        required
        className={selectStyle}
        aria-label={w("规划网口", "Planned port")}
        value={address.connection_id}
        onChange={(e) => update({ connection_id: e.target.value })}
      >
        <option value="">{w("选择网口", "Select a port")}</option>
        {links.data
          ?.filter(
            (l) =>
              l.fabric_type !== "oob" &&
              l.technology !== "infiniband" &&
              !l.bond_id,
          )
          .map((l) => (
            <option value={l.connection_id} key={l.connection_id}>
              {l.local_port_name} · {l.network_group || l.fabric_type}
            </option>
          ))}
      </select>
      <Input
        required
        aria-label="IP / CIDR"
        placeholder="IP / CIDR"
        value={address.cidr}
        onChange={(e) => update({ cidr: e.target.value.trim() })}
      />
      <Input
        aria-label={w("网关", "Gateway")}
        placeholder={w("网关", "Gateway")}
        value={address.gateway ?? ""}
        onChange={(e) =>
          update({ gateway: e.target.value.trim() || undefined })
        }
      />
      <div className="col-span-full grid gap-2 md:grid-cols-3">
        <Input
          type="number"
          min={1}
          max={4294967295}
          aria-label={w("路由表", "Routing table")}
          placeholder={w("路由表", "Routing table")}
          value={address.route_table ?? ""}
          onChange={(e) =>
            update({
              route_table: e.target.value ? Number(e.target.value) : undefined,
            })
          }
        />
        <Input
          type="number"
          min={1}
          max={4294967295}
          aria-label={w("规则优先级", "Rule priority")}
          placeholder={w("规则优先级", "Rule priority")}
          value={address.rule_priority ?? ""}
          onChange={(e) =>
            update({
              rule_priority: e.target.value
                ? Number(e.target.value)
                : undefined,
            })
          }
        />
        <Input
          aria-label={w("源 CIDR", "Source CIDR")}
          placeholder={w("源 CIDR（可选）", "Source CIDR (optional)")}
          value={address.source_cidr ?? ""}
          onChange={(e) =>
            update({ source_cidr: e.target.value.trim() || undefined })
          }
        />
      </div>
      <Button
        type="button"
        variant="ghost"
        aria-label={w("移除地址", "Remove address")}
        onClick={remove}
      >
        <Trash2 />
      </Button>
      <ErrorNotice error={links.error} />
    </div>
  );
}
