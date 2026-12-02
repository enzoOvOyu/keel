import { useAlignmentLinks } from "./AlignmentNetworkPlan";
import { settingLabel } from "./AlignmentModel";
import { targetKind } from "./TargetKind";
import type { Target, Words } from "./ExecutionShared";

export function AlignmentPlan({
  target,
  w,
  cacheKey,
}: {
  target: Target;
  w: Words;
  cacheKey: unknown[];
}) {
  const links = useAlignmentLinks(target, cacheKey);
  const ports = new Map<string, Set<string>>();
  for (const link of links.data ?? []) {
    const label = [link.local_port_name, link.plane, link.rail]
      .filter(Boolean)
      .join(" · ");
    if (!label) continue;
    for (const id of [link.connection_id, link.local_port_id, link.bond_id]) {
      if (!id) continue;
      const members = ports.get(id) ?? new Set<string>();
      members.add(label);
      ports.set(id, members);
    }
  }
  const kind = targetKind(
    target.asset_type,
    target.device_role,
    target.baseline?.expected_gpu_count,
  );
  const gpu = kind === "gpuServer" || kind === "computeTray";
  const versions = target.desired_software ?? {};
  const fields: Record<string, string> = {
    os: w("操作系统", "Operating system"),
    kernel: w("内核", "Kernel"),
    bios: "BIOS",
    gpu_driver: w("GPU 驱动", "GPU driver"),
    cuda: "CUDA",
    cuda_toolkit: "CUDA Toolkit",
    nccl: "NCCL",
    ofed: "OFED",
    doca: "DOCA",
    container_runtime: w("容器运行时", "Container runtime"),
    container_toolkit: "NVIDIA Container Toolkit",
    dcgm: "DCGM",
    ucx: "UCX",
    mpi: "MPI",
    nvme_cli: "NVMe CLI",
    multipath_tools: "Multipath",
    nfs_client: "NFS client",
    chrony: "Chrony",
    lldpd: "LLDP",
    iproute2: "iproute2",
  };
  const keys = new Set([
    ...(kind === "storageAppliance" ? [] : ["os", "kernel", "bios"]),
    ...(gpu
      ? [
          "gpu_driver",
          "cuda",
          "cuda_toolkit",
          "nccl",
          "dcgm",
          "container_runtime",
          "container_toolkit",
        ]
      : []),
    ...(kind === "storageServer" ? ["nvme_cli", "multipath_tools"] : []),
    ...(kind === "managementServer" ? ["chrony", "iproute2"] : []),
    ...Object.keys(versions),
  ]);
  const sections = new Map<string, [string, string][]>();
  const add = (group: string, key: string, value?: string) => {
    if (value)
      sections.set(group, [...(sections.get(group) ?? []), [key, value]]);
  };
  const install = w("装机与型号", "Installation and model");
  add(install, w("型号", "Model"), target.model_name);
  add(install, w("装机配置", "Installation profile"), target.profile_name);
  add(install, w("系统盘", "System disk"), target.target_disk);
  add(install, w("启动网络", "Boot network"), target.boot_network);
  if (kind === "computeTray")
    add(install, w("柜内托盘", "Rack tray"), target.assembly_template_path);
  if (target.baseline?.expected_gpu_count != null)
    add(
      install,
      w("规划 GPU 数", "Planned GPU count"),
      String(target.baseline.expected_gpu_count),
    );
  const versionGroup = w("基线版本", "Version baseline");
  for (const key of keys)
    add(
      versionGroup,
      fields[key] ?? key,
      versions[key] ?? w("未指定", "Unspecified"),
    );
  for (const setting of target.approved_settings ?? []) {
    const group = setting.kind.startsWith("host_")
      ? w("主机网络", "Host networking")
      : w("系统与软件实施项", "System and software changes");
    const [label, goal] = settingLabel(setting, w);
    add(
      group,
      ports.has(setting.name)
        ? [...ports.get(setting.name)!].join(" / ") + " · " + label
        : label,
      goal,
    );
  }
  return (
    <div className="space-y-4">
      {[...sections].map(([group, items]) => (
        <section key={group}>
          <h3 className="mb-2 text-sm font-semibold">{group}</h3>
          <dl className="grid gap-x-5 gap-y-2 border-t pt-2 sm:grid-cols-2">
            {items.map(([label, value], i) => (
              <div key={label + i} className="min-w-0">
                <dt className="text-xs text-muted-foreground">{label}</dt>
                <dd className="break-words text-sm">{value}</dd>
              </div>
            ))}
          </dl>
        </section>
      ))}
    </div>
  );
}
