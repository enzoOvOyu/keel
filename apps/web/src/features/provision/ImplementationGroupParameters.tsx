import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Plus, Trash2, HardDrive } from "lucide-react";
import { UbuntuBaselineSelector } from "./UbuntuBaselineSelector";
import { selectStyle, type Stage } from "./WorkbenchControls";
import type { S, Target, Words } from "./ExecutionShared";

type Group = S["ProvisionImplementationGroup"];
type Source = S["ProvisionImplementationTargetInput"];
function ListField({
  label,
  value = [],
  onChange,
  example,
}: {
  label: string;
  value?: string[];
  onChange: (values: string[]) => void;
  example?: string;
}) {
  const [typing, setTyping] = useState<string>();
  return (
    <label className="grid gap-1.5 text-sm">
      {label}
      <Input
        placeholder={example}
        value={typing ?? value.join(", ")}
        onFocus={(e) => setTyping(e.target.value)}
        onChange={(e) => {
          setTyping(e.target.value);
          onChange(e.target.value.split(/[\s,，]+/).filter(Boolean));
        }}
        onBlur={() => setTyping(undefined)}
      />
    </label>
  );
}
function Remove({ onClick, label }: { onClick: () => void; label: string }) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      aria-label={label}
      title={label}
      onClick={onClick}
    >
      <Trash2 />
    </Button>
  );
}
function SectionTitle({
  name,
  children,
}: {
  name: string;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <h3 className="text-sm font-semibold">{name}</h3>
      {children}
    </div>
  );
}
export function GroupParameters({
  stage,
  batch,
  cacheKey,
  group,
  sources,
  targets,
  patch,
  w,
}: {
  stage: Stage;
  batch: string;
  cacheKey: unknown[];
  group: Group;
  sources: Source[];
  targets: Target[];
  patch: (g: Partial<Group>) => void;
  w: Words;
}) {
  const [extraModules, setExtraModules] = useState(false);
  const [newKey, setNewKey] = useState("");
  const [newValue, setNewValue] = useState("");
  const post = group.post ?? {},
    volumes = group.volumes ?? [];
  const setVolume = (i: number, data: Partial<(typeof volumes)[number]>) =>
    patch({
      volumes: volumes.map((v, j) => (i === j ? { ...v, ...data } : v)),
    });
  if (stage === "os") {
    return (
      <div className="space-y-5">
        <UbuntuBaselineSelector
          batch={batch}
          cacheKey={cacheKey}
          group={group}
          sources={sources}
          models={targets
            .filter((t) => sources.some((s) => s.target_id === t.target_id))
            .map((t) => t.model_name ?? "")}
          patch={patch}
          w={w}
        />
        <section className="space-y-2 border-t pt-4">
          <ListField
            label={w(
              "驱动安装后加载的模块（选填）",
              "Modules to load after driver installation (optional)",
            )}
            value={group.os?.modules}
            example="mlx5_ib"
            onChange={(modules) => patch({ os: { ...group.os, modules } })}
          />
          <p className="text-xs text-muted-foreground">
            {w(
              "在目标内核运行、驱动安装完成后加载，并核对模块实际状态。",
              "Load and verify modules after the target kernel and drivers are ready.",
            )}
          </p>
        </section>
      </div>
    );
  }
  if (stage === "disk")
    return (
      <section className="space-y-3">
        <SectionTitle name={w("持久数据卷", "Persistent data volumes")}>
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              patch({
                volumes: [
                  ...volumes,
                  {
                    mode: "existing",
                    source: "",
                    filesystem: "xfs",
                    mount_point: "",
                  },
                ],
              })
            }
          >
            <Plus />
            {w("配置数据卷", "Configure volume")}
          </Button>
        </SectionTitle>
        {!volumes.length && (
          <p className="py-6 text-sm text-muted-foreground">
            {w(
              "本组沿用现有磁盘布局。",
              "This group keeps its current disk layout.",
            )}
          </p>
        )}
        {volumes.map((v, i) => (
          <div key={i} className="space-y-3 border-t pt-4">
            <div className="flex flex-wrap items-center gap-2">
              <HardDrive className="size-4 text-primary" />
              <select
                aria-label={w("卷操作", "Volume operation")}
                className={selectStyle + " flex-1"}
                value={v.mode}
                onChange={(e) =>
                  setVolume(i, {
                    mode: e.target.value as typeof v.mode,
                    ...(e.target.value !== "create"
                      ? { layout: undefined }
                      : { multipath_min_paths: undefined }),
                    ...(e.target.value === "create" && v.filesystem === "nfs4"
                      ? { filesystem: "xfs", source: "" }
                      : {}),
                    ...(e.target.value !== "create"
                      ? { initializer_target_id: undefined }
                      : {}),
                  })
                }
              >
                <option value="existing">
                  {w("核对已有卷", "Verify existing volume")}
                </option>
                <option value="mount">
                  {w("挂载已分配卷", "Mount assigned volume")}
                </option>
                <option value="create">
                  {w("初始化空白数据卷", "Initialize blank data volume")}
                </option>
              </select>
              <Remove
                label={w("移除数据卷", "Remove volume")}
                onClick={() =>
                  patch({ volumes: volumes.filter((_, j) => j !== i) })
                }
              />
            </div>
            {v.mode === "create" && v.filesystem !== "nfs4" && (
              <label className="grid gap-1 text-sm">
                {w("数据卷布局", "Data volume layout")}
                <select
                  className={selectStyle}
                  value={v.layout?.kind ?? ""}
                  onChange={(e) => {
                    const kind = e.target.value as
                      NonNullable<typeof v.layout>["kind"] | "";
                    setVolume(i, {
                      source: "",
                      multipath_min_paths: undefined,
                      initializer_target_id: undefined,
                      layout: kind
                        ? {
                            kind,
                            name: v.layout?.name ?? "data",
                            ...(v.selector
                              ? { member_count: 2 }
                              : { members: [] }),
                          }
                        : undefined,
                    });
                  }}
                >
                  <option value="">{w("单设备", "Single device")}</option>
                  <option value="raid1">RAID 1</option>
                  <option value="lvm">LVM</option>
                </select>
              </label>
            )}
            {v.layout && (
              <label className="grid gap-1 text-sm">
                {w("本机卷名称", "Local volume name")}
                <Input
                  value={v.layout.name}
                  onChange={(e) =>
                    setVolume(i, {
                      layout: { ...v.layout!, name: e.target.value },
                    })
                  }
                />
              </label>
            )}
            {v.filesystem !== "nfs4" && (
              <div
                className="flex flex-wrap items-center gap-1"
                role="group"
                aria-label={w("设备选择方式", "Device selection")}
              >
                <Button
                  size="sm"
                  variant={!v.selector ? "secondary" : "ghost"}
                  aria-pressed={!v.selector}
                  onClick={() =>
                    setVolume(i, {
                      selector: undefined,
                      source: v.source,
                      layout: v.layout
                        ? {
                            ...v.layout,
                            member_count: undefined,
                            members: v.layout.members ?? [],
                          }
                        : undefined,
                    })
                  }
                >
                  {w("指定稳定设备", "Stable device")}
                </Button>
                <Button
                  size="sm"
                  variant={v.selector ? "secondary" : "ghost"}
                  aria-pressed={!!v.selector}
                  onClick={() =>
                    setVolume(i, {
                      selector: v.selector ?? { media: "nvme" },
                      layout: v.layout
                        ? {
                            ...v.layout,
                            members: undefined,
                            member_count: v.layout.member_count ?? 2,
                          }
                        : undefined,
                      source: "",
                      initializer_target_id: undefined,
                    })
                  }
                >
                  {w("按每台主机的介质和容量", "Media & capacity per server")}
                </Button>
              </div>
            )}
            {v.mode !== "create" &&
              v.source.startsWith("/dev/disk/by-id/dm-uuid-mpath-") && (
                <label className="grid gap-1 text-sm">
                  {w("最少在线路径", "Minimum running paths")}
                  <Input
                    type="number"
                    min={1}
                    max={32}
                    value={v.multipath_min_paths ?? ""}
                    onChange={(e) =>
                      setVolume(i, {
                        multipath_min_paths: e.target.value
                          ? Number(e.target.value)
                          : undefined,
                      })
                    }
                  />
                </label>
              )}
            <div className="grid gap-3 sm:grid-cols-[1fr_auto]">
              {v.selector ? (
                <div className="grid gap-2 sm:grid-cols-2">
                  <label className="grid gap-1 text-sm">
                    {w("本地磁盘介质", "Local disk media")}
                    <select
                      className={selectStyle}
                      value={v.selector.media}
                      onChange={(e) =>
                        setVolume(i, {
                          selector: {
                            ...v.selector!,
                            media: e.target.value as NonNullable<
                              typeof v.selector
                            >["media"],
                          },
                        })
                      }
                    >
                      <option value="nvme">PCIe NVMe</option>
                      <option value="ssd">SATA / SAS SSD</option>
                      <option value="hdd">HDD</option>
                    </select>
                  </label>
                  <label className="grid gap-1 text-sm">
                    {w(
                      "最小容量（GiB，可选）",
                      "Minimum capacity (GiB, optional)",
                    )}
                    <Input
                      type="number"
                      step="1"
                      min="1"
                      value={
                        v.selector.min_capacity_bytes != null
                          ? v.selector.min_capacity_bytes / 2 ** 30
                          : ""
                      }
                      onChange={(e) =>
                        setVolume(i, {
                          selector: {
                            ...v.selector!,
                            min_capacity_bytes: e.target.value
                              ? Number(e.target.value) * 2 ** 30
                              : undefined,
                          },
                        })
                      }
                    />
                  </label>
                  {v.layout?.kind === "lvm" && (
                    <label className="grid gap-1 text-sm">
                      {w("每台主机的成员盘数量", "Member disks per host")}
                      <Input
                        type="number"
                        min={2}
                        max={8}
                        value={v.layout.member_count ?? 2}
                        onChange={(e) =>
                          setVolume(i, {
                            layout: {
                              ...v.layout!,
                              member_count: Number(e.target.value),
                            },
                          })
                        }
                      />
                    </label>
                  )}
                </div>
              ) : v.layout ? (
                <ListField
                  label={w("成员的稳定设备路径", "Stable member device paths")}
                  value={v.layout.members}
                  example="/dev/disk/by-id/nvme-…"
                  onChange={(members) =>
                    setVolume(i, { layout: { ...v.layout!, members } })
                  }
                />
              ) : (
                <label className="grid gap-1 text-sm">
                  {v.filesystem === "nfs4"
                    ? w("服务器及导出路径", "Server and export")
                    : w(
                        "稳定设备路径或卷 UUID",
                        "Stable device path or volume UUID",
                      )}
                  <Input
                    value={v.source}
                    className="font-mono"
                    list={
                      sources.length === 1 && v.filesystem !== "nfs4"
                        ? "stable-disks-" + i
                        : undefined
                    }
                    placeholder={
                      v.filesystem === "nfs4"
                        ? "storage.example:/export"
                        : "/dev/disk/by-id/…"
                    }
                    onChange={(e) =>
                      setVolume(i, {
                        source: e.target.value,
                        ...(e.target.value.startsWith(
                          "/dev/disk/by-id/dm-uuid-mpath-",
                        )
                          ? {}
                          : { multipath_min_paths: undefined }),
                      })
                    }
                  />
                  {sources.length === 1 && v.filesystem !== "nfs4" && (
                    <datalist id={"stable-disks-" + i}>
                      {sources[0].discovered_volumes
                        ?.filter(
                          (d) =>
                            d.source &&
                            (v.mode !== "create" ||
                              (!d.filesystem &&
                                d.source.startsWith("/dev/disk/by-id/"))),
                        )
                        .map((d) => (
                          <option key={d.source} value={d.source}>
                            {d.media.toUpperCase()} ·{" "}
                            {(d.capacity_bytes / 2 ** 30).toFixed(1)} GiB
                          </option>
                        ))}
                    </datalist>
                  )}
                </label>
              )}
              <label className="grid gap-1 text-sm">
                {w("文件系统", "Filesystem")}
                <select
                  className={selectStyle}
                  value={v.filesystem}
                  onChange={(e) =>
                    setVolume(i, {
                      filesystem: e.target.value as typeof v.filesystem,
                      ...(e.target.value === "nfs4" || v.filesystem === "nfs4"
                        ? {
                            source: "",
                            selector: undefined,
                            layout: undefined,
                            multipath_min_paths: undefined,
                            initializer_target_id: undefined,
                          }
                        : {}),
                    })
                  }
                >
                  {[
                    "ext4",
                    "xfs",
                    ...(v.mode === "create" ? [] : ["nfs4"]),
                  ].map((f) => (
                    <option key={f}>{f}</option>
                  ))}
                </select>
              </label>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="grid gap-1 text-sm">
                {w("挂载点", "Mount point")}
                <Input
                  value={v.mount_point}
                  placeholder="/data"
                  onChange={(e) =>
                    setVolume(i, { mount_point: e.target.value })
                  }
                />
              </label>
              <ListField
                label={w("挂载选项", "Mount options")}
                value={v.options}
                onChange={(options) => setVolume(i, { options })}
              />
            </div>
            {v.selector && (
              <p className="text-xs text-muted-foreground">
                {sources.filter((t) => t.discovered_volumes != null).length} /{" "}
                {sources.length}{" "}
                {w(
                  "台已有完整本地盘发现。未发现或匹配多块时，在单机例外里指定稳定设备。",
                  "servers with complete local disk discovery. Set a server override for missing or ambiguous matches.",
                )}
              </p>
            )}
            {v.mode === "create" && !v.selector && !v.layout && (
              <label className="grid gap-1 text-sm">
                {w(
                  "共享卷的唯一初始化主机",
                  "Single initializer for shared volume",
                )}
                <select
                  className={selectStyle}
                  value={v.initializer_target_id ?? ""}
                  onChange={(e) =>
                    setVolume(i, {
                      initializer_target_id: e.target.value || undefined,
                    })
                  }
                >
                  <option value="">
                    {w("各主机的独立本地卷", "Separate local volumes per host")}
                  </option>
                  {targets
                    .filter((t) => group.target_ids.includes(t.target_id))
                    .map((t) => (
                      <option key={t.target_id} value={t.target_id}>
                        {t.display_name}
                      </option>
                    ))}
                </select>
              </label>
            )}
          </div>
        ))}
      </section>
    );
  return (
    <div className="space-y-5">
      <section className="space-y-3">
        <SectionTitle name={w("开机设置", "Boot settings")} />
        <label className="grid max-w-lg gap-1 text-sm">
          {w("开机脚本", "Startup script")}
          <select
            className={selectStyle}
            value={post.startup_mode ?? ""}
            onChange={(e) =>
              patch({
                post: {
                  ...post,
                  startup_mode: (e.target.value ||
                    undefined) as typeof post.startup_mode,
                  startup_script: ["systemd", "rc_local"].includes(
                    e.target.value,
                  )
                    ? post.startup_script
                    : undefined,
                },
              })
            }
          >
            <option value="">
              {w("沿用当前设置", "Keep current settings")}
            </option>
            <option value="systemd">systemd</option>
            <option value="rc_local">rc.local</option>
            <option value="disabled">
              {w(
                "移除本工作台安装的启动脚本",
                "Remove the workbench startup script",
              )}
            </option>
          </select>
        </label>
        {(post.startup_mode === "systemd" ||
          post.startup_mode === "rc_local") && (
          <label className="grid gap-1 text-sm">
            {w("启动时执行的 shell 命令", "Shell commands at boot")}
            <textarea
              className="min-h-24 rounded-md border bg-background p-2 font-mono text-sm"
              spellCheck={false}
              value={post.startup_script ?? ""}
              onChange={(e) =>
                patch({ post: { ...post, startup_script: e.target.value } })
              }
            />
          </label>
        )}
        {extraModules || post.modules?.length ? (
          <ListField
            label={w("开机加载的 Linux 模块", "Linux modules to load at boot")}
            value={post.modules}
            example="nvidia_peermem"
            onChange={(modules) => patch({ post: { ...post, modules } })}
          />
        ) : (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => setExtraModules(true)}
          >
            <Plus />
            {w("指定开机加载模块", "Add a boot module")}
          </Button>
        )}
      </section>
      <div className="grid gap-4 sm:grid-cols-2">
        <ListField
          label={w("NTP 时间源", "NTP servers")}
          value={post.ntp_servers}
          onChange={(ntp_servers) => patch({ post: { ...post, ntp_servers } })}
        />
        <ListField
          label={w("DNS 服务器", "DNS servers")}
          value={post.dns_servers}
          onChange={(dns_servers) => patch({ post: { ...post, dns_servers } })}
        />
        <label className="grid gap-1 text-sm">
          {w("系统时区", "Timezone")}
          <Input
            value={post.timezone ?? ""}
            onChange={(e) =>
              patch({
                post: { ...post, timezone: e.target.value || undefined },
              })
            }
            placeholder={w("沿用当前值", "Keep current value")}
          />
        </label>
      </div>
      <section className="space-y-2">
        <SectionTitle name="sysctl" />
        {Object.entries(post.sysctls ?? {}).map(([k, v]) => (
          <div
            key={k}
            className="grid items-center gap-2 sm:grid-cols-[1fr_1fr_auto]"
          >
            <code className="break-all text-xs">{k}</code>
            <Input
              aria-label={k}
              value={v}
              onChange={(e) =>
                patch({
                  post: {
                    ...post,
                    sysctls: { ...post.sysctls, [k]: e.target.value },
                  },
                })
              }
            />
            <Remove
              label={w("移除参数", "Remove parameter") + " " + k}
              onClick={() => {
                const rows = { ...post.sysctls };
                delete rows[k];
                patch({ post: { ...post, sysctls: rows } });
              }}
            />
          </div>
        ))}
        <div className="grid gap-2 sm:grid-cols-[1fr_1fr_auto]">
          <Input
            aria-label={w("sysctl 参数名", "sysctl parameter name")}
            value={newKey}
            placeholder={w("参数名", "Parameter")}
            onChange={(e) => setNewKey(e.target.value)}
          />
          <Input
            aria-label={w("sysctl 值", "sysctl value")}
            value={newValue}
            placeholder={w("目标值", "Target value")}
            onChange={(e) => setNewValue(e.target.value)}
          />
          <Button
            variant="outline"
            disabled={
              !newKey.trim() ||
              !newValue.trim() ||
              Object.hasOwn(post.sysctls ?? {}, newKey.trim())
            }
            onClick={() => {
              patch({
                post: {
                  ...post,
                  sysctls: {
                    ...post.sysctls,
                    [newKey.trim()]: newValue.trim(),
                  },
                },
              });
              setNewKey("");
              setNewValue("");
            }}
          >
            <Plus />
            {w("添加参数", "Add parameter")}
          </Button>
        </div>
      </section>
      <section className="space-y-3">
        <SectionTitle name={w("系统服务", "System services")}>
          <Button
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
        </SectionTitle>
        {group.services.map((s, i) => {
          const set = (p: Partial<typeof s>) =>
            patch({
              services: group.services.map((r, j) =>
                j === i ? { ...r, ...p } : r,
              ),
            });
          return (
            <div key={i} className="flex flex-wrap items-center gap-3">
              <Input
                className="min-w-24 flex-1 font-mono"
                aria-label={w("服务单元名", "Service unit name")}
                value={s.name}
                placeholder="example.service"
                onChange={(e) => set({ name: e.target.value })}
              />
              {(["active", "enabled"] as const).map((k) => (
                <label key={k} className="flex items-center gap-1.5 text-sm">
                  <input
                    type="checkbox"
                    checked={s[k]}
                    onChange={(e) => set({ [k]: e.target.checked })}
                  />
                  {k === "active"
                    ? w("运行", "Active")
                    : w("开机启用", "At boot")}
                </label>
              ))}
              {s.active && (
                <select
                  aria-label={w("功能回读", "Functional readback")}
                  className={selectStyle}
                  value={s.health_check ?? ""}
                  onChange={(e) =>
                    set({
                      health_check: (e.target.value ||
                        undefined) as typeof s.health_check,
                    })
                  }
                >
                  <option value="">
                    {w("核对服务状态", "Service state only")}
                  </option>
                  <option value="dcgm">
                    {w("DCGM GPU 枚举", "DCGM GPU discovery")}
                  </option>
                  <option value="containerd">
                    {w("containerd 服务连接", "containerd server connection")}
                  </option>
                </select>
              )}
              <Remove
                label={w("移除服务", "Remove service")}
                onClick={() =>
                  patch({ services: group.services.filter((_, j) => i !== j) })
                }
              />
            </div>
          );
        })}
      </section>
    </div>
  );
}
