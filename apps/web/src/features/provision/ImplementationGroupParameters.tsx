import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import type { S, Target, Words } from "./ExecutionShared";

type Group = S["ProvisionImplementationGroup"];
type Source = S["ProvisionImplementationTargetInput"];

const components = {
  gpu_driver: "GPU Driver",
  cuda_toolkit: "CUDA Toolkit",
  nccl: "NCCL",
  dcgm: "DCGM",
  container_runtime: "Container runtime",
  container_toolkit: "NVIDIA Container Toolkit",
  doca: "DOCA",
  ofed: "OFED / RDMA",
  ucx: "UCX",
  mpi: "MPI",
  nvme_cli: "NVMe CLI",
  multipath_tools: "Multipath",
  nfs_client: "NFS Client",
  chrony: "Chrony",
  lldpd: "LLDP",
};
type Component = keyof typeof components;
const aliases: Partial<Record<Component, string[]>> = {
  gpu_driver: ["nvidia-driver"],
  cuda_toolkit: ["cuda-toolkit"],
  nccl: ["libnccl2"],
  dcgm: ["datacenter-gpu-manager"],
  container_runtime: ["containerd", "containerd.io"],
  container_toolkit: ["nvidia-container-toolkit"],
  doca: ["doca-runtime", "doca-ofed"],
  ofed: ["mlnx-ofed", "mlnx-ofed-kernel-dkms"],
  ucx: ["libucx0"],
  mpi: ["openmpi-bin"],
  nvme_cli: ["nvme-cli"],
  multipath_tools: ["multipath-tools"],
  nfs_client: ["nfs-common"],
  chrony: ["chrony"],
  lldpd: ["lldpd"],
};

const roleComponents: Partial<Record<Group["kind"], Component[]>> = {
  gpuServer: [
    "gpu_driver",
    "cuda_toolkit",
    "nccl",
    "dcgm",
    "container_runtime",
    "container_toolkit",
    "doca",
    "ofed",
    "ucx",
    "mpi",
  ],
  computeTray: [
    "gpu_driver",
    "cuda_toolkit",
    "nccl",
    "dcgm",
    "container_runtime",
    "container_toolkit",
    "doca",
    "ofed",
    "ucx",
    "mpi",
  ],
  managementServer: ["chrony", "lldpd", "container_runtime"],
  storageServer: [
    "nvme_cli",
    "multipath_tools",
    "nfs_client",
    "chrony",
    "ofed",
  ],
  cpuServer: ["chrony", "nfs_client", "container_runtime"],
};

const family = (cidr: string) => (cidr.includes(":") ? "ipv6" : "ipv4");
const networkKey = (n: Source["networks"][number]) =>
  n.purpose + "/" + n.group + "/" + n.technology;

export function ImplementationGroupParameters({
  group,
  sources,
  targets,
  patch,
  w,
}: {
  group: Group;
  sources: Source[];
  targets: Target[];
  patch: (update: Partial<Group>) => void;
  w: Words;
}) {
  const [network, setNetwork] = useState("");
  const [capture, setCapture] = useState(false);
  const [batchText, setBatchText] = useState("");
  const [batchError, setBatchError] = useState("");
  const sameGroup = sources.filter((source) =>
    group.target_ids.includes(source.target_id),
  );
  const targetLabels = new Map(
    targets.map((t) => [t.target_id, t.display_name]),
  );
  const software = roleComponents[group.kind] ?? ["chrony"];
  const byNetwork = new Map<
    string,
    {
      devices: Set<string>;
      ports: Set<string>;
      label: string;
      technology: string;
    }
  >();
  const missing = sameGroup.flatMap((source) =>
    source.networks.flatMap((port) => {
      const key = networkKey(port);
      const entry = byNetwork.get(key) ?? {
        devices: new Set(),
        ports: new Set(),
        label: port.group || port.purpose,
        technology: port.technology,
      };
      entry.devices.add(source.target_id);
      entry.ports.add(source.target_id + "/" + port.connection_id);
      byNetwork.set(key, entry);
      if (!port.allow_address || port.published_cidrs.length) return [];
      return [{ key, target: source.target_id, port }];
    }),
  );
  const current = byNetwork.has(network)
    ? network
    : byNetwork.keys().next().value;
  const eligible = missing.filter((row) => row.key === current);
  const setAddress = (target: string, connection: string, cidr: string) => {
    const index = group.addresses.findIndex(
      (a) => a.target_id === target && a.connection_id === connection,
    );
    if (!cidr.trim()) {
      patch({ addresses: group.addresses.filter((_, i) => i !== index) });
      return;
    }
    patch({
      addresses:
        index < 0
          ? [
              ...group.addresses,
              { target_id: target, connection_id: connection, cidr },
            ]
          : group.addresses.map((a, i) => (i === index ? { ...a, cidr } : a)),
    });
  };
  const applyAddresses = () => {
    const rows = batchText.trim().split(/\n/);
    const inputs = rows.map((line) =>
      line.split(/[\t,]/).map((value) => value.trim()),
    );
    const values = new Map<string, Group["addresses"][number]>();
    for (const [
      device,
      port,
      cidr,
      gateway,
      table,
      priority,
      source,
    ] of inputs) {
      const matches = eligible.filter(
        (row) =>
          targetLabels.get(row.target) === device &&
          (row.port.rail === port || row.port.port_name === port),
      );
      if (matches.length !== 1 || !cidr) {
        setBatchError(
          w(
            "无法唯一匹配设备及 Rail 或接口：",
            "Device and Rail or port do not uniquely match: ",
          ) +
            device +
            " / " +
            port,
        );
        return;
      }
      const item = matches[0]!;
      const route_table = table ? Number(table) : undefined;
      const rule_priority = priority ? Number(priority) : undefined;
      if (
        (table && !Number.isInteger(route_table)) ||
        (priority && !Number.isInteger(rule_priority))
      ) {
        setBatchError(
          w(
            "路由表和优先级须为整数",
            "Routing table and priority must be integers",
          ),
        );
        return;
      }
      const key =
        item.target + "/" + item.port.connection_id + "/" + family(cidr);
      if (values.has(key)) {
        setBatchError(
          w("同一接口和地址族出现重复行", "Duplicate port and address family"),
        );
        return;
      }
      values.set(key, {
        target_id: item.target,
        connection_id: item.port.connection_id,
        cidr,
        gateway: gateway || undefined,
        route_table,
        rule_priority,
        source_cidr: source || undefined,
      });
    }
    patch({
      addresses: [
        ...group.addresses.filter(
          (a) =>
            !values.has(
              a.target_id + "/" + a.connection_id + "/" + family(a.cidr),
            ),
        ),
        ...values.values(),
      ],
    });
    setBatchText("");
    setBatchError("");
    setCapture(false);
  };
  return (
    <div className="space-y-4">
      <section className="space-y-2 border-t pt-3">
        <h2 className="font-semibold">
          {w("系统与软件实施要求", "Software requirements")}
        </h2>
        {["os", "kernel"].map((name) => {
          const values = [
            ...new Set(
              sameGroup.flatMap((src) =>
                src.versions[name] ? [src.versions[name]] : [],
              ),
            ),
          ];
          return (
            !!values.length && (
              <p key={name} className="text-sm">
                {name === "os" ? w("系统", "OS") : w("内核", "Kernel")} ·{" "}
                {values.join(" / ")}
              </p>
            )
          );
        })}
        {software.map((component) => {
          const matches = (name: string) =>
            (aliases[component] ?? []).some(
              (prefix) => name === prefix || name.startsWith(prefix + "-"),
            );
          const inherited = sameGroup.map((src) => ({
            version:
              src.versions[component] ??
              (component === "cuda_toolkit" ? src.versions.cuda : undefined),
            packages: src.settings.filter(
              (s) =>
                (s.kind === "driver_package" ||
                  s.kind === "software_package") &&
                matches(s.name),
            ),
          }));
          const versions = [
            ...new Set(
              inherited.flatMap((row) => (row.version ? [row.version] : [])),
            ),
          ];
          const packages = [
            ...new Set(
              inherited.flatMap((row) =>
                row.packages.map((item) => item.name + "=" + item.value),
              ),
            ),
          ];
          const complete =
            inherited.length > 0 &&
            inherited.every((row) => row.packages.length > 0);
          const index = group.packages.findIndex(
            (p) => p.component === component,
          );
          const entry = group.packages[index];
          return (
            <div
              key={component}
              className="grid gap-2 border-b px-1 py-2 md:grid-cols-[minmax(8rem,1fr)_minmax(0,2fr)]"
            >
              <strong className="text-sm">{components[component]}</strong>
              <div className="space-y-1 text-sm">
                {versions.length > 0 && (
                  <p>
                    {w("版本要求", "Version requirement")} ·{" "}
                    {versions.join(" / ")}
                  </p>
                )}
                {packages.length > 0 && (
                  <p>
                    {w("已确认安装包", "Approved packages")} ·{" "}
                    {packages.join(" / ")}
                  </p>
                )}
                {!complete &&
                  (entry ? (
                    <div className="flex flex-wrap gap-2">
                      <Input
                        required
                        className="w-52"
                        aria-label={
                          components[component] + " " + w("包名", "package")
                        }
                        placeholder={w("批准的软件包名", "Approved package")}
                        value={entry.name}
                        onChange={(e) =>
                          patch({
                            packages: group.packages.map((p, i) =>
                              i === index ? { ...p, name: e.target.value } : p,
                            ),
                          })
                        }
                      />
                      <Input
                        required
                        className="w-40"
                        aria-label={
                          components[component] +
                          " " +
                          w("安装版本", "install version")
                        }
                        placeholder={w("精确安装版本", "Exact install version")}
                        value={entry.version}
                        onChange={(e) =>
                          patch({
                            packages: group.packages.map((p, i) =>
                              i === index
                                ? { ...p, version: e.target.value }
                                : p,
                            ),
                          })
                        }
                      />
                      <Button
                        type="button"
                        variant="ghost"
                        onClick={() =>
                          patch({
                            packages: group.packages.filter(
                              (_, i) => i !== index,
                            ),
                          })
                        }
                      >
                        {w("移除", "Remove")}
                      </Button>
                    </div>
                  ) : (
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      onClick={() =>
                        patch({
                          packages: [
                            ...group.packages,
                            { component, name: "", version: "" },
                          ],
                        })
                      }
                    >
                      {w("设定安装包", "Set install package")}
                    </Button>
                  ))}
              </div>
            </div>
          );
        })}
      </section>
      <section className="space-y-2 border-t pt-3">
        <h2 className="font-semibold">
          {w("主机网络实施要求", "Host network requirements")}
        </h2>
        <div className="flex flex-wrap gap-2">
          {[...byNetwork].map(([key, item]) => (
            <Button
              type="button"
              key={key}
              variant={key === current ? "secondary" : "outline"}
              onClick={() => {
                setNetwork(key);
                setCapture(false);
              }}
            >
              {(
                {
                  compute: w("计算网", "Compute"),
                  management: w("带内管理", "In-band management"),
                  storage: w("存储前端", "Storage front end"),
                  storage_backend: w("存储私有后端", "Private storage back end"),
                } as Record<string, string>
              )[key.split("/")[0]!] ?? item.label}{" "}
              · {item.technology || w("技术待确认", "Technology pending")} ·{" "}
              {item.ports.size} {w("接口目标", "interface targets")}
            </Button>
          ))}
        </div>
        {current && (
          <div className="space-y-2 text-sm">
            {sameGroup
              .flatMap((src) =>
                src.settings
                  .filter((s) => s.kind === "host_network")
                  .flatMap((setting) => {
                    const port = src.networks.find(
                      (n) =>
                        n.connection_id === setting.name &&
                        networkKey(n) === current,
                    );
                    if (!port) return [];
                    try {
                      const policy = JSON.parse(setting.value).policy;
                      const fields = [
                        policy.mtu && "MTU " + policy.mtu,
                        policy.bond_name && "Bond " + policy.bond_name,
                        policy.bond_mode,
                        policy.vlan_id && "VLAN " + policy.vlan_id,
                      ];
                      return [fields.filter(Boolean).join(" · ")];
                    } catch {
                      return [];
                    }
                  }),
              )
              .filter(Boolean)
              .filter((label, i, all) => all.indexOf(label) === i)
              .map((label) => (
                <p key={label}>
                  {w("已确认", "Approved")} · {label}
                </p>
              ))}
            {eligible.length > 0 && (
              <>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setCapture(!capture)}
                >
                  {w("填写待分配地址", "Assign addresses")} · {eligible.length}
                </Button>
                {capture && (
                  <div className="space-y-3">
                    <label className="block">
                      {w(
                        "批量粘贴：设备名、接口或 Rail、IP/CIDR、网关、路由表、优先级、源 CIDR",
                        "Paste rows: device, port or Rail, IP/CIDR, gateway, table, priority, source CIDR",
                      )}
                      <textarea
                        rows={3}
                        className="mt-1 block w-full rounded-md border bg-background p-2 font-mono text-xs"
                        value={batchText}
                        onChange={(e) => setBatchText(e.target.value)}
                      />
                    </label>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={!batchText.trim()}
                      onClick={applyAddresses}
                    >
                      {w("填入地址", "Apply addresses")}
                    </Button>
                    {batchError && <p role="alert">{batchError}</p>}
                    <div className="max-h-64 overflow-auto">
                      {eligible.slice(0, 50).map((row) => (
                        <label
                          key={row.target + row.port.connection_id}
                          className="flex items-center justify-between gap-2 border-b py-1"
                        >
                          {[
                            targetLabels.get(row.target),
                            row.port.plane,
                            row.port.rail || row.port.port_name,
                          ]
                            .filter(Boolean)
                            .join(" · ")}
                          <Input
                            className="w-36"
                            placeholder="IP/CIDR"
                            value={
                              group.addresses.find(
                                (a) =>
                                  a.target_id === row.target &&
                                  a.connection_id === row.port.connection_id,
                              )?.cidr ?? ""
                            }
                            onChange={(e) =>
                              setAddress(
                                row.target,
                                row.port.connection_id,
                                e.target.value,
                              )
                            }
                          />
                        </label>
                      ))}
                    </div>
                  </div>
                )}
              </>
            )}
          </div>
        )}
      </section>
    </div>
  );
}
