import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import type { S, Target, Words } from "./ExecutionShared";

const selectStyle = "h-9 min-w-0 rounded-md border bg-background px-2 text-sm";
import { Plus, Trash2 } from "lucide-react";
import { Link } from "@/routing";
import { ImplementationGroupParameters } from "./ImplementationGroupParameters";
import { targetKind } from "./TargetKind";
type Group = S["ProvisionImplementationGroup"];
const fallbackKind = (t: Target) =>
  targetKind(t.asset_type, t.device_role, t.baseline?.expected_gpu_count) ??
  "server";
export function GroupEditor({
  initial,
  targets,
  sources,
  writable,
  busy,
  save,
  commands,
  w,
  roleLabel,
}: {
  initial: Group[];
  targets: Target[];
  sources: S["ProvisionImplementationTargetInput"][];
  writable: boolean;
  busy: boolean;
  save: (groups: Group[]) => void;
  commands?: string;
  w: Words;
  roleLabel: (kind: string) => string;
}) {
  const kindsByTarget = new Map(
    sources.map((source) => [source.target_id, source.kind]),
  );
  const kindOf = (target: Target) =>
    (kindsByTarget.get(target.target_id) as
      Group["kind"] | "storageAppliance" | undefined) ?? fallbackKind(target);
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
                    packages: [],
                    services: [],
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
            <ImplementationGroupParameters
              key={index}
              group={group}
              sources={sources}
              targets={targets}
              patch={patch}
              w={w}
            />
            <section className="space-y-2">
              <h2 className="font-medium">
                {w("附加软件包", "Additional packages")}
              </h2>
              {group.packages.map(
                (p, i) =>
                  !p.component && (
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
                  ),
              )}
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
