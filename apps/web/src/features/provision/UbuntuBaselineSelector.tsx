import { useDeferredValue, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Trash2 } from "lucide-react";
import { ErrorNotice } from "../admin/common";
import { selectStyle } from "./WorkbenchControls";
import type { S, Words } from "./ExecutionShared";

type Group = S["ProvisionImplementationGroup"];
type Source = S["ProvisionImplementationTargetInput"];
type Package = Group["packages"][number];
type Kind = "kernel" | "driver" | "package";
type Candidate = S["ProvisionUbuntuPackage"];
const distros = {
  noble: "Ubuntu 24.04 LTS · Noble",
  resolute: "Ubuntu 26.04 LTS · Resolute",
};
type Suite = keyof typeof distros;
function suiteOf(label: string): Suite | undefined {
  if (/\bnoble\b|\b24\.04\b/i.test(label)) return "noble";
  if (/\bresolute\b|\b26\.04\b/i.test(label)) return "resolute";
}
export const debianArch = (value: string | undefined) =>
  ({ x86_64: "amd64", aarch64: "arm64", amd64: "amd64", arm64: "arm64" })[
    (value ?? "").toLowerCase()
  ];
function isKind(pkg: Package, kind: Kind) {
  if (kind === "kernel") return /^(linux-image-|linux-headers-)/.test(pkg.name);
  if (kind === "driver")
    return (
      pkg.component === "gpu_driver" || pkg.name.startsWith("nvidia-driver-")
    );
  return false;
}
function PackagePicker({
  batch,
  cacheKey,
  architecture,
  suite,
  kind,
  initial,
  required,
  blackwell,
  choose,
  w,
}: {
  batch: string;
  cacheKey: unknown[];
  architecture: string;
  suite: Suite;
  kind: Kind;
  initial: string;
  required?: string;
  blackwell: boolean;
  choose: (item: Candidate) => void;
  w: Words;
}) {
  const [q, setQ] = useState(initial);
  const search = useDeferredValue(q.trim());
  const enabled = kind !== "package" || !!search;
  const list = useInfiniteQuery({
    queryKey: [
      ...cacheKey,
      "os-catalog",
      batch,
      architecture,
      suite,
      kind,
      search,
    ],
    enabled,
    initialPageParam: 0,
    staleTime: 60_000,
    retry: false,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/provision/batches/{batch_id}/ubuntu-packages", {
          signal,
          params: {
            path: { batch_id: batch },
            query: {
              kind,
              architecture,
              suite,
              q: search || undefined,
              limit: 25,
              offset: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (last, _pages, offset) =>
      offset + last.items.length < last.total
        ? offset + last.items.length
        : undefined,
  });
  const all = list.data?.pages.flatMap((page) => page.items) ?? [];
  const rows = all.filter(
    (p) =>
      (kind !== "package" ||
        !/^(?:linux-image-|linux-headers-|nvidia-driver-)/.test(p.name)) &&
      (kind !== "driver" ||
        ((!blackwell || p.name.endsWith("-open")) &&
          (!required || versionFits(p.version, required)))) &&
      (kind !== "kernel" ||
        (!!p.headers_sha256 && (!required || p.kernel_release === required))),
  );
  return (
    <div className="space-y-2 border-s-2 border-primary/40 ps-3">
      <Input
        type="search"
        aria-label={w("搜索软件目录", "Search package catalog")}
        placeholder={w(
          "搜索包名或版本，例如 rdma-core",
          "Search name or version, e.g. rdma-core",
        )}
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      <ErrorNotice error={list.error} retry={() => list.refetch()} />
      {enabled &&
        !list.error &&
        (list.isPending ? (
          <p role="status">{w("正在读取软件目录…", "Loading packages…")}</p>
        ) : (
          !rows.length && (
            <p role="status">
              {w(
                "当前发行版和架构没有匹配的候选。",
                "No matching candidate for this release and architecture.",
              )}
            </p>
          )
        ))}
      <div className="max-h-60 overflow-y-auto divide-y">
        {rows.map((p) => (
          <button
            type="button"
            key={p.sha256}
            className="block w-full px-2 py-2 text-left text-sm hover:bg-muted focus-visible:outline-ring"
            onClick={() => choose(p)}
          >
            <strong>{p.name}</strong> · {p.version}
          </button>
        ))}
      </div>
      {list.hasNextPage && (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          disabled={list.isFetchingNextPage}
          onClick={() => list.fetchNextPage()}
        >
          {w("更多结果", "More results")}
        </Button>
      )}
    </div>
  );
}
function versionFits(version: string, requirement: string) {
  const upstream = version.split(":").pop()!.split("-")[0];
  if (!requirement.includes(".."))
    return upstream === requirement || version === requirement;
  const [low, high] = requirement.split("..");
  return (
    (!low || upstream.localeCompare(low, "en", { numeric: true }) >= 0) &&
    (!high || upstream.localeCompare(high, "en", { numeric: true }) <= 0)
  );
}
export function UbuntuBaselineSelector({
  batch,
  cacheKey,
  group,
  sources,
  models,
  patch,
  w,
}: {
  batch: string;
  cacheKey: unknown[];
  group: Group;
  sources: Source[];
  models: string[];
  patch: (g: Partial<Group>) => void;
  w: Words;
}) {
  const [selectedSuite, setSuite] = useState<Suite | "">("");
  const [opened, setOpened] = useState<Kind>();
  const images = [
    ...new Set(sources.map((s) => s.image_os || "").filter(Boolean)),
  ];
  const rawArches = [
    ...new Set(
      sources
        .map((s) => s.architecture?.trim())
        .filter((a): a is string => !!a),
    ),
  ];
  const missingArch = sources.some((s) => !s.architecture?.trim());
  const arches = new Set(rawArches.map((a) => debianArch(a) ?? a));
  const arch =
    !missingArch && arches.size === 1 ? debianArch(rawArches[0]) : undefined;
  const imageSuites = [
    ...new Set(images.map(suiteOf).filter((s): s is Suite => !!s)),
  ];
  const packageSuites = [
    ...new Set(
      group.packages
        .map(
          (p) => p.source_suite && suiteOf(p.source_suite.replaceAll("-", " ")),
        )
        .filter((s): s is Suite => !!s),
    ),
  ];
  const fixed = imageSuites[0] ?? packageSuites[0];
  const suite = fixed || selectedSuite;
  const unsupported = images.some(
    (s) =>
      /centos|debian|red\s*hat|rhel|rocky|almalinux|suse|fedora/i.test(s) ||
      (/ubuntu.*\d+\.\d+/i.test(s) && !suiteOf(s)),
  );
  const conflict =
    imageSuites.length > 1 || packageSuites.some((s) => fixed !== s);
  const choose = (kind: Kind, p: Candidate) => {
    const kept = group.packages.filter(
      (pkg) =>
        !isKind(pkg, kind) &&
        pkg.name !== p.name &&
        pkg.name !== p.headers_name,
    );
    const selected: Package = {
      name: p.name,
      version: p.version,
      source_sha256: p.sha256,
      source_suite: p.suite,
      architecture: p.architecture,
    };
    if (kind === "driver") selected.component = "gpu_driver";
    if (kind === "package") {
      const components: Record<string, string> = {
        libnccl2: "nccl",
        libucx0: "ucx",
        "nfs-common": "nfs_client",
        "nvme-cli": "nvme_cli",
        "openmpi-bin": "mpi",
        chrony: "chrony",
        lldpd: "lldpd",
        "multipath-tools": "multipath_tools",
      };
      if (components[p.name]) selected.component = components[p.name];
    }
    kept.push(selected);
    if (
      kind === "kernel" &&
      p.headers_name &&
      p.headers_version &&
      p.headers_sha256
    )
      kept.push({
        name: p.headers_name,
        version: p.headers_version,
        source_sha256: p.headers_sha256,
        source_suite: p.suite,
        architecture: p.architecture,
      });
    patch({
      packages: kept,
      ...(kind === "kernel"
        ? { os: { ...group.os, kernel_release: p.kernel_release } }
        : {}),
    });
  };
  const remove = (p: Package) => {
    const kernel = isKind(p, "kernel");
    patch({
      packages: group.packages.filter((pkg) =>
        kernel ? !isKind(pkg, "kernel") : pkg !== p,
      ),
      ...(kernel ? { os: { ...group.os, kernel_release: undefined } } : {}),
    });
  };
  const gpu = ["gpuServer", "computeTray"].includes(group.kind);
  const blackwell = models.some((m) => /GB[23]00|B[23]00/i.test(m));
  const drivers = [
    ...new Set(sources.map((s) => s.versions.gpu_driver).filter(Boolean)),
  ];
  const kernels = [
    ...new Set(
      sources.map((s) => s.runtime_requirements?.kernel).filter(Boolean),
    ),
  ] as string[];
  const driver = group.packages.find((p) => isKind(p, "driver"));
  const requiredDriver = drivers.length === 1 ? drivers[0] : undefined;
  const exact = !!requiredDriver && /^\d+(?:\.\d+)+$/.test(requiredDriver);
  const match = useQuery({
    queryKey: [...cacheKey, "driver-match", batch, suite, arch, requiredDriver],
    enabled: !!(gpu && suite && arch && exact && !conflict && !unsupported),
    queryFn: ({ signal }) =>
      api
        .GET("/provision/batches/{batch_id}/ubuntu-packages", {
          signal,
          params: {
            path: { batch_id: batch },
            query: {
              kind: "driver",
              architecture: arch!,
              suite: suite as Suite,
              q: requiredDriver,
              limit: 100,
            },
          },
        })
        .then(unwrap),
  });
  const preferredName =
    "nvidia-driver-" +
    requiredDriver?.split(".")[0] +
    (blackwell ? "-open" : "");
  const preferred = match.data?.items.find(
    (p) => p.name === preferredName && versionFits(p.version, requiredDriver!),
  );
  const locked = unsupported || conflict || !arch || !suite;
  const action = (kind: Kind, label: string) => (
    <Button
      size="sm"
      variant="outline"
      type="button"
      disabled={
        locked ||
        (kind === "driver" && drivers.length > 1) ||
        (kind === "kernel" && kernels.length > 1)
      }
      aria-expanded={opened === kind}
      onClick={() => setOpened(opened === kind ? undefined : kind)}
    >
      {label}
    </Button>
  );
  const picker = (kind: Kind) =>
    opened === kind &&
    suite &&
    arch && (
      <PackagePicker
        key={[kind, suite, arch].join("/")}
        {...{ batch, cacheKey, architecture: arch, suite, kind, blackwell, w }}
        required={
          kind === "driver"
            ? requiredDriver
            : kind === "kernel"
              ? kernels[0]
              : undefined
        }
        initial={
          kind === "driver" && exact
            ? requiredDriver!
            : kind === "kernel"
              ? (kernels[0] ?? "")
              : ""
        }
        choose={(p) => {
          choose(kind, p);
          setOpened(undefined);
        }}
      />
    );
  const inherited = [
    ...new Set(
      sources.flatMap((t) =>
        t.settings
          .filter(
            (s) => s.kind === "software_package" || s.kind === "driver_package",
          )
          .map((s) => s.name + "=" + s.value),
      ),
    ),
  ];
  return (
    <section className="space-y-4">
      <header className="space-y-1">
        <h3 className="font-semibold">
          {w("本组安装清单", "Group installation list")}
        </h3>
        <p className="text-sm text-muted-foreground">
          {[images.join(" / "), rawArches.join(" / ")]
            .filter(Boolean)
            .join(" · ")}
        </p>
      </header>
      {!fixed && arch && !unsupported && (
        <label className="grid gap-1 text-sm">
          {w(
            "确认软件源对应的 Ubuntu 发行版",
            "Confirm the Ubuntu release for package selection",
          )}
          <select
            className={selectStyle}
            value={suite}
            onChange={(e) => setSuite(e.target.value as Suite)}
          >
            <option value="">
              {w(
                "选择发行版后可搜索软件包",
                "Choose a release to search packages",
              )}
            </option>
            {Object.entries(distros).map(([v, n]) => (
              <option key={v} value={v}>
                {n}
              </option>
            ))}
          </select>
        </label>
      )}
      {(unsupported || conflict || !arch) && (
        <p role="status">
          {w(
            "请核对本组镜像发行版和处理器架构。",
            "Check the image release and architecture of this group.",
          )}
        </p>
      )}
      <div className="space-y-2 border-t pt-3">
        <div className="flex items-center justify-between gap-2">
          <div>
            <strong>{w("目标内核", "Boot kernel")}</strong>
            <p className="text-sm">
              {group.os?.kernel_release ||
                [
                  w("沿用镜像内核", "Keep image kernel"),
                  ...new Set(
                    sources.map((t) => t.versions.kernel).filter(Boolean),
                  ),
                ].join(" · ")}
            </p>
            {kernels.length > 0 && (
              <small>
                {w("工程要求", "Project requirement")} · {kernels.join(" / ")}
              </small>
            )}
          </div>
          {action("kernel", w("选择内核", "Choose kernel"))}
        </div>
        {picker("kernel")}
      </div>
      {gpu && (
        <div className="space-y-2 border-t pt-3">
          <div className="flex items-center justify-between gap-2">
            <div>
              <strong>NVIDIA {w("驱动", "driver")}</strong>
              <p className="text-sm">
                {driver
                  ? driver.name + " · " + driver.version
                  : preferred
                    ? preferred.name + " · " + preferred.version
                    : requiredDriver
                      ? w("尚未选择安装包", "No package selected")
                      : w("沿用当前驱动", "Keep current driver")}
              </p>
              {drivers.length > 0 && (
                <small>
                  {w("交接目标", "Handoff target")} ·{" "}
                  {drivers.length === 1
                    ? drivers[0]
                    : sources
                        .filter((t) => t.versions.gpu_driver)
                        .map(
                          (t) =>
                            (t.label ?? t.target_id) +
                            " · " +
                            t.versions.gpu_driver,
                        )
                        .join("；")}
                </small>
              )}
            </div>
            <div className="flex gap-2">
              {!driver && preferred && (
                <Button size="sm" onClick={() => choose("driver", preferred)}>
                  {w("确认匹配驱动", "Confirm matched driver")}
                </Button>
              )}
              {action("driver", w("选择驱动", "Choose driver"))}
            </div>
          </div>
          <ErrorNotice error={match.error} retry={() => match.refetch()} />
          {drivers.length > 1 && (
            <small>
              {w(
                "请按服务器设置驱动，或拆分实施组。",
                "Choose per-server drivers or split the group.",
              )}
            </small>
          )}
          {picker("driver")}
        </div>
      )}
      <div className="space-y-2 border-t pt-3">
        {action("package", w("添加软件包", "Add software package"))}
        {picker("package")}
      </div>
      <ul className="divide-y">
        {group.packages.map((p) => (
          <li
            key={p.name}
            className="flex items-center justify-between gap-2 py-1.5 text-sm"
          >
            <span>
              {p.name} · {p.version}
            </span>
            <Button
              aria-label={w("移除 ", "Remove ") + p.name}
              size="icon-sm"
              variant="ghost"
              onClick={() => remove(p)}
            >
              <Trash2 />
            </Button>
          </li>
        ))}
        {inherited
          .filter(
            (s) => !group.packages.some((p) => p.name + "=" + p.version === s),
          )
          .map((s) => (
            <li className="py-1.5 text-sm" key={s}>
              {s} · {w("按目标继承", "Inherited per target")}
            </li>
          ))}
      </ul>
    </section>
  );
}
