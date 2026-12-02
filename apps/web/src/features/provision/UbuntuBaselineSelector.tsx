import { useDeferredValue, useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Search, Trash2 } from "lucide-react";
import { ErrorNotice } from "../admin/common";
import { PageControls, selectStyle } from "./WorkbenchControls";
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
  selected,
  choose,
  title,
  w,
}: {
  batch: string;
  cacheKey: unknown[];
  architecture: string;
  suite: Suite;
  kind: Kind;
  selected?: Package;
  title: string;
  choose: (item: Candidate) => void;
  w: Words;
}) {
  const [q, setQ] = useState("");
  const [page, setPage] = useState(0);
  const search = useDeferredValue(q.trim());
  const id = useId();
  const searchRequired = kind === "package" && !search;
  const list = useQuery({
    queryKey: [
      ...cacheKey,
      "ubuntu-packages",
      batch,
      architecture,
      suite,
      kind,
      search,
      page,
    ],
    enabled: !searchRequired,
    staleTime: 60_000,
    retry: false,
    queryFn: ({ signal }) =>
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
              offset: page * 25,
            },
          },
        })
        .then(unwrap),
  });
  const options = list.data?.items ?? [];
  return (
    <section className="min-w-0 space-y-2">
      <label htmlFor={id} className="text-sm font-semibold">
        {title}
      </label>
      <div className="relative">
        <Search className="pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground" />
        <Input
          type="search"
          className="ps-8"
          aria-label={w("搜索", "Search") + " " + title}
          placeholder={w("搜索包名", "Search package name")}
          value={q}
          onChange={(e) => {
            setQ(e.target.value);
            setPage(0);
          }}
        />
      </div>
      {!searchRequired && (
        <>
          <select
            id={id}
            className={selectStyle + " w-full"}
            value={selected?.source_sha256 ?? ""}
            onChange={(e) => {
              const item = options.find((o) => o.sha256 === e.target.value);
              if (item) choose(item);
            }}
          >
            <option value="">
              {list.isPending
                ? w("读取官方索引…", "Loading official index…")
                : w("选择已同步的包", "Select a synced package")}
            </option>
            {selected?.source_sha256 &&
              !options.some((o) => o.sha256 === selected.source_sha256) && (
                <option value={selected.source_sha256}>
                  {selected.name} · {selected.version}
                </option>
              )}
            {options.map((p) => (
              <option key={p.sha256} value={p.sha256}>
                {p.name} · {p.version}
              </option>
            ))}
          </select>
          <ErrorNotice error={list.error} retry={() => list.refetch()} />
          {list.data?.total === 0 && (
            <p className="text-xs text-muted-foreground">
              {w(
                "本地 Ubuntu 官方源没有匹配项。",
                "No match in the local Ubuntu archive.",
              )}
            </p>
          )}
          <PageControls
            page={page}
            size={25}
            total={list.data?.total ?? 0}
            change={setPage}
            w={w}
          />
        </>
      )}
    </section>
  );
}
export function UbuntuBaselineSelector({
  batch,
  cacheKey,
  group,
  sources,
  components,
  patch,
  w,
}: {
  batch: string;
  cacheKey: unknown[];
  group: Group;
  sources: Source[];
  components: Record<string, string>;
  patch: (g: Partial<Group>) => void;
  w: Words;
}) {
  const [selectedSuite, setSuite] = useState<Suite | "">("");
  const [component, setComponent] = useState("");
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
    if (kind === "package" && component) selected.component = component;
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
  const picker = (kind: Kind, title: string) =>
    arch &&
    suite && (
      <PackagePicker
        key={[kind, suite, arch].join("/")}
        batch={batch}
        cacheKey={cacheKey}
        architecture={arch}
        suite={suite}
        kind={kind}
        title={title}
        choose={(p) => choose(kind, p)}
        selected={
          kind === "package"
            ? undefined
            : group.packages.find(
                (p) => isKind(p, kind) && !p.name.startsWith("linux-headers-"),
              )
        }
        w={w}
      />
    );
  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold">
            {w("Ubuntu 本地软件源", "Local Ubuntu archive")}
          </h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {[images.join(" / "), rawArches.join(" / ")]
              .filter(Boolean)
              .join(" · ") ||
              w("未登记镜像或架构", "Image or architecture not registered")}
          </p>
        </div>
        {!unsupported && !conflict && arch && (
          <label className="grid gap-1 text-xs text-muted-foreground">
            {w("目标 Ubuntu 版本", "Target Ubuntu release")}
            <select
              className={selectStyle}
              value={suite}
              disabled={!!fixed}
              onChange={(e) => setSuite(e.target.value as Suite | "")}
            >
              <option value="">{w("选择版本", "Select release")}</option>
              {Object.entries(distros).map(([id, label]) => (
                <option key={id} value={id}>
                  {label}
                </option>
              ))}
            </select>
          </label>
        )}
      </div>
      {unsupported || conflict || !arch ? (
        <p className="text-sm text-muted-foreground">
          {unsupported
            ? w(
                "此镜像与当前 Ubuntu 软件源不兼容。",
                "This image is incompatible with the available Ubuntu archive.",
              )
            : conflict || arches.size > 1
              ? w(
                  "镜像架构或发行版不同，请拆分实施组或更换已选软件包。",
                  "Split this group by image or replace packages pinned to another release.",
                )
              : !sources.length
                ? w(
                    "此实施组还没有目标服务器。",
                    "This group has no target servers.",
                  )
                : missingArch
                  ? w(
                      "有目标尚未登记镜像架构。",
                      "Some targets have no image architecture.",
                    )
                  : w(
                      "当前本地软件源未提供此架构",
                      "The local archive does not publish packages for",
                    ) +
                    " · " +
                    rawArches.join(" / ")}
        </p>
      ) : (
        suite && (
          <div className="space-y-4">
            <div className="grid items-start gap-4 sm:grid-cols-2">
              {picker(
                "kernel",
                w("内核与配套 Headers", "Kernel & matching headers"),
              )}
              {(group.kind === "gpuServer" || group.kind === "computeTray") &&
                picker("driver", w("NVIDIA 驱动", "NVIDIA driver"))}
            </div>
            <div className="grid items-start gap-4 border-t pt-4 sm:grid-cols-2">
              {picker(
                "package",
                w("追加软件包", "Additional software package"),
              )}
              <label className="grid gap-2 text-sm">
                {w("软件用途", "Package function")}
                <select
                  className={selectStyle}
                  value={component}
                  onChange={(e) => setComponent(e.target.value)}
                >
                  <option value="">{w("通用软件", "General software")}</option>
                  {Object.entries(components).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          </div>
        )
      )}
      {group.packages.length > 0 && (
        <ul className="divide-y rounded-md border px-3">
          {group.packages.map((p, i) => (
            <li key={i} className="flex items-center gap-3 py-2 text-sm">
              <div className="min-w-0 flex-1 break-all">
                <strong className="font-mono text-xs">{p.name}</strong> ·{" "}
                {p.version}
                <span className="ms-2 text-xs text-muted-foreground">
                  {p.source_sha256
                    ? [p.source_suite, p.architecture]
                        .filter(Boolean)
                        .join(" · ")
                    : w(
                        "历史版本，待关联官方包",
                        "Historical selection · archive package unassigned",
                      )}
                </span>
              </div>
              <Button
                size="icon-sm"
                variant="ghost"
                aria-label={w("移除", "Remove") + " " + p.name}
                onClick={() => remove(p)}
              >
                <Trash2 />
              </Button>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
