import "./i18n";
import { useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  Boxes,
  ClipboardCheck,
  Cpu,
  HardDriveDownload,
  Link2,
  ListChecks,
  PackageCheck,
  Server,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Link,
  Navigate,
  projectFromURL,
  useLocation,
  useSearchParams,
} from "@/routing";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { DateValue, ErrorNotice } from "../admin/common";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
import {
  ExecutionWorkspace,
  useProvisionBatches,
  useProvisionDeliveries,
} from "./Execution";

type S = components["schemas"];
type Release = Extract<
  S["KickoffRelease"],
  { release_type: "provision_input" }
>;
type Manifest = S["ProvisionManifest"];
type Target = S["ProvisionPreflightTarget"];
type ProjectScope = {
  project: string;
  deployment?: string;
  permissions: string[];
};

export function ProvisionWorkspace() {
  const context = useEngineering();
  const { t } = useTranslation();
  const project = projectFromURL();
  const [params] = useSearchParams();
  if (context.isPending) return <Skeleton className="h-64" />;
  if (context.error)
    return (
      <ErrorNotice error={context.error} retry={() => context.refetch()} />
    );
  if (!project || !context.data?.permissions.includes("provision.read"))
    return <p role="alert">{t("provisionUI.denied")}</p>;
  const deployment = params.get("deployment_id") || undefined;
  return (
    <ProjectWorkspace
      key={project + ":" + (deployment ?? "")}
      project={project}
      deployment={deployment}
      permissions={context.data.permissions}
    />
  );
}

function ProjectWorkspace(scope: ProjectScope) {
  const { pathname } = useLocation();
  const { session } = useSession();
  const [params, setParams] = useSearchParams();
  const page = pathname.split("/")[2];
  const key = [
    "provision",
    session?.user.user_id,
    scope.project,
    scope.deployment,
    scope.permissions.join("|"),
  ];
  const query = { project_id: scope.project, deployment_id: scope.deployment };
  const activePage = page === "overview" || page === "preflight";
  const releases = useInfiniteQuery({
    queryKey: [...key, "releases"],
    enabled: activePage && scope.permissions.includes("kickoff.scenario.read"),
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          params: {
            path: { scenarioKey: "provisioning" },
            query: { ...query, limit: 25, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const available: Release[] = (
    releases.data?.pages.flatMap((p) => p.items) ?? []
  ).filter(
    (source): source is Release => source.release_type === "provision_input",
  );
  const explicit = params.get("release_id");
  const scenario = useQuery({
    queryKey: [...key, "scenario"],
    enabled: activePage && scope.permissions.includes("kickoff.scenario.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}", {
          signal,
          params: { path: { scenarioKey: "provisioning" }, query },
        })
        .then(unwrap),
  });
  const releaseId = explicit || scenario.data?.current_release_id;
  const singleRelease = useQuery({
    queryKey: [...key, "release", releaseId],
    enabled:
      activePage &&
      !!releaseId &&
      !available.some((r) => r.release_id === releaseId),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/releases/{releaseId}", {
          signal,
          params: { path: { releaseId: releaseId! } },
        })
        .then(unwrap),
  });
  const fallback =
    singleRelease.data?.release_type === "provision_input" &&
    singleRelease.data.project_id === scope.project &&
    (singleRelease.data.deployment_id ?? undefined) === scope.deployment &&
    !available.some(
      (item) => item.release_id === singleRelease.data?.release_id,
    )
      ? singleRelease.data
      : undefined;
  const latestAvailable = [...available].sort((a, b) =>
    b.created_at.localeCompare(a.created_at),
  )[0];
  const release = releaseId
    ? (available.find((x) => x.release_id === releaseId) ?? fallback)
    : latestAvailable;
  const workspace = useQuery({
    queryKey: [...key, "workspace", release?.release_id],
    enabled: activePage,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/workspace", {
          signal,
          params: { query: { release_id: release?.release_id } },
        })
        .then(unwrap),
  });
  const mode = useQuery({
    queryKey: [...key, "kickoff-mode"],
    enabled:
      activePage &&
      !release &&
      scope.permissions.includes("kickoff.scenario.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/mode", {
          signal,
          params: { header: { "X-Project-ID": scope.project } },
        })
        .then(unwrap),
  });
  const batches = useProvisionBatches(key, page === "overview");
  const deliveries = useProvisionDeliveries(key, page === "overview");
  const kickoffLink =
    mode.data?.mode === "interactive_engineering"
      ? "/kickoff/interactive/scenarios?scenario=provisioning"
      : mode.data?.mode === "source_import"
        ? "/kickoff/scenarios?scenario=provisioning"
        : "/kickoff";
  if (!page) return <Navigate to="/provision/overview" replace />;
  if (page === "pxe" || page === "os-gpu" || page === "handover")
    return (
      <ExecutionWorkspace
        key={page}
        surface={page}
        scope={scope}
        cacheKey={key}
      />
    );
  const error =
    workspace.error || releases.error || singleRelease.error || scenario.error;
  if (error)
    return (
      <ErrorNotice
        error={error}
        retry={() => {
          if (workspace.error) void workspace.refetch();
          if (releases.error) void releases.refetch();
          if (singleRelease.error) void singleRelease.refetch();
          if (scenario.error) void scenario.refetch();
        }}
      />
    );
  if (
    workspace.isPending ||
    (releases.isEnabled && releases.isPending) ||
    (scenario.isEnabled && scenario.isPending) ||
    (singleRelease.isEnabled && singleRelease.isPending)
  ) {
    return <Skeleton className="h-72" />;
  }
  if (page === "overview")
    return (
      <Overview
        release={release}
        manifest={workspace.data?.latest_manifest}
        kickoffLink={kickoffLink}
        batch={batches.data?.pages[0]?.items[0]}
        delivery={deliveries.data?.pages[0]?.items[0]}
      />
    );
  return (
    <Preparation
      scope={scope}
      cacheKey={key}
      release={release}
      releases={fallback ? [...available, fallback] : available}
      manifest={workspace.data?.selected_manifest}
      moreReleases={
        releases.hasNextPage ? () => void releases.fetchNextPage() : undefined
      }
      gettingReleases={releases.isFetchingNextPage}
      kickoffLink={kickoffLink}
      selectRelease={(id) =>
        setParams((previous) => {
          const next = new URLSearchParams(previous);
          next.set("release_id", id);
          return next;
        })
      }
    />
  );
}

function Heading({ title }: { title: string }) {
  return <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>;
}
function Overview({
  release,
  manifest,
  kickoffLink,
  batch,
  delivery,
}: {
  release?: Release;
  manifest?: Manifest | null;
  kickoffLink: string;
  batch?: S["ProvisionBatch"];
  delivery?: S["ProvisionDelivery"];
}) {
  const { t } = useTranslation();
  const p = (key: string) => t("provisionUI." + key);
  const stages = [
    ["preflight", ClipboardCheck],
    ["pxe", ListChecks],
    ["os-gpu", Cpu],
    ["handover", PackageCheck],
  ] as const;
  const readLink = manifest
    ? "/provision/preflight?release_id=" + manifest.release_id
    : "/provision/preflight";
  return (
    <main className="mx-auto max-w-7xl space-y-6">
      <Heading title={p("overview")} />
      <section className="relative overflow-hidden rounded-xl border bg-gradient-to-br from-primary/12 via-card to-card p-6 md:p-8">
        <Boxes
          aria-hidden
          className="pointer-events-none absolute -right-4 -top-6 hidden size-60 text-primary/8 md:block"
          strokeWidth={0.75}
        />
        <div className="relative max-w-2xl">
          <div className="mb-5 inline-flex rounded-lg border border-primary/15 bg-primary/10 p-2.5 text-primary">
            <HardDriveDownload className="size-5" />
          </div>
          <h2 className="text-xl font-semibold">
            {manifest?.confirmed_at
              ? p("prepared")
              : manifest
                ? p("frozen")
                : release
                  ? p("publishedInput")
                  : p("awaitingPlan")}
          </h2>
          <p className="mb-5 mt-2 text-sm text-muted-foreground">
            {p(release || manifest ? "firstAction" : "inputMissingText")}
          </p>
          <Button asChild>
            <Link to={release || manifest ? readLink : kickoffLink}>
              {p(release || manifest ? "openPreparation" : "openKickoff")}{" "}
              <ArrowRight />
            </Link>
          </Button>
        </div>
      </section>
      <section className="rounded-xl border bg-card">
        <h2 className="px-5 py-4 text-sm font-semibold">{p("progress")}</h2>
        <ol className="grid divide-y border-t sm:grid-cols-2 sm:divide-y-0 xl:grid-cols-4">
          {stages.map(([page, Icon]) => (
            <li
              key={page}
              className="border-border/70 xl:border-r xl:last:border-r-0"
            >
              <Link
                className="flex gap-3 rounded-sm px-5 py-4 outline-none transition-colors hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                to={"/provision/" + page}
              >
                <Icon
                  className={
                    page === "preflight"
                      ? "size-5 shrink-0 text-primary"
                      : "size-5 shrink-0 text-muted-foreground"
                  }
                />
                <div>
                  <div className="text-sm font-medium">{p(page)}</div>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {page === "preflight"
                      ? p(
                          manifest?.confirmed_at
                            ? "prepared"
                            : manifest
                              ? "frozen"
                              : release
                                ? "publishedInput"
                                : "awaitingPlan",
                        )
                      : page === "handover"
                        ? delivery
                          ? t("provisionUI.devices", {
                              count: delivery.asset_ids.length,
                            })
                          : p("noDelivery")
                        : batch
                          ? t("provisionUI.devices", {
                              count: batch.target_count,
                            })
                          : p("noBatch")}
                  </p>
                </div>
              </Link>
            </li>
          ))}
        </ol>
      </section>
      {manifest && (
        <section className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card px-5 py-4">
          <div>
            <h2 className="text-sm font-semibold">{p("recentManifest")}</h2>
            <div className="mt-1 text-sm text-muted-foreground">
              {t("provisionUI.devices", { count: manifest.target_count })}{" "}
              <span aria-hidden>·</span>{" "}
              <DateValue value={manifest.frozen_at} />
            </div>
          </div>
          <Button asChild variant="outline">
            <Link to={readLink}>
              <Link2 />
              {p("openManifest")}
            </Link>
          </Button>
        </section>
      )}
    </main>
  );
}

function Preparation({
  scope,
  cacheKey,
  release,
  releases,
  manifest,
  kickoffLink,
  selectRelease,
  moreReleases,
  gettingReleases,
}: {
  scope: ProjectScope;
  cacheKey: unknown[];
  release?: Release;
  releases: Release[];
  manifest?: Manifest | null;
  kickoffLink: string;
  selectRelease: (id: string) => void;
  moreReleases?: () => void;
  gettingReleases: boolean;
}) {
  const { t } = useTranslation();
  const p = (key: string) => t("provisionUI." + key);
  const cache = useQueryClient();
  const [detail, setDetail] = useState<Target>();
  const [confirmOpen, setConfirmOpen] = useState(false);
  const targetQuery = useInfiniteQuery({
    queryKey: [
      ...cacheKey,
      "preflight",
      release?.release_id,
      release?.cmdb_revision_id,
    ],
    enabled: !!release,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/provision/preflight", {
          signal,
          params: {
            query: {
              release_id: release!.release_id,
              cmdb_revision_id: release!.cmdb_revision_id,
              cursor: pageParam,
              limit: 50,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const refresh = () =>
    cache.invalidateQueries({ queryKey: [...cacheKey, "workspace"] });
  const freeze = useMutation({
    mutationFn: async (chosen: Release) =>
      unwrap(
        await api.POST("/provision/manifests", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": "provision-manifest:" + chosen.release_id,
            },
          },
          body: {
            release_id: chosen.release_id,
            cmdb_revision_id: chosen.cmdb_revision_id,
          },
        }),
      ),
    onSuccess: refresh,
  });
  const confirm = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/provision/manifests/{manifest_id}/confirm", {
          params: { path: { manifest_id: id }, header: csrfHeaders() },
        }),
      ),
    onSuccess: async () => {
      setConfirmOpen(false);
      await refresh();
    },
  });
  const pending = freeze.isPending || confirm.isPending;
  return (
    <main className="mx-auto max-w-7xl space-y-5">
      <Heading title={p("preflight")} />
      {!release && !releases.length ? (
        <section className="rounded-xl border bg-card p-7">
          <Server className="mb-3 size-6 text-primary" />
          <h2 className="font-semibold">{p("inputMissing")}</h2>
          <p className="mb-4 mt-1.5 max-w-xl text-sm text-muted-foreground">
            {p("inputMissingText")}
          </p>
          {scope.permissions.includes("kickoff.scenario.read") && (
            <Button asChild>
              <Link to={kickoffLink}>
                {p("openKickoff")} <ArrowRight />
              </Link>
            </Button>
          )}
        </section>
      ) : (
        <>
          <div className="flex flex-wrap items-end justify-between gap-3 rounded-xl border bg-card p-4">
            <div className="flex flex-wrap items-end gap-2">
              <div className="space-y-1.5">
                <Label htmlFor="provision-release">{p("release")}</Label>
                <Select
                  value={release?.release_id ?? ""}
                  onValueChange={(id) => {
                    setDetail(undefined);
                    freeze.reset();
                    confirm.reset();
                    selectRelease(id);
                  }}
                  disabled={pending}
                >
                  <SelectTrigger id="provision-release" className="min-w-56">
                    <SelectValue placeholder={p("choose")} />
                  </SelectTrigger>
                  <SelectContent>
                    {releases.map((r) => (
                      <SelectItem value={r.release_id} key={r.release_id}>
                        <DateValue value={r.created_at} /> ·{" "}
                        {t("provisionUI.devices", {
                          count: r.payload.targets.length,
                        })}{" "}
                        · {r.release_id.slice(0, 8)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              {moreReleases && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={moreReleases}
                  disabled={gettingReleases}
                >
                  {p("next")}
                </Button>
              )}
            </div>
            {release && (
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="secondary">
                  {p(
                    manifest?.confirmed_at
                      ? "prepared"
                      : manifest
                        ? "frozen"
                        : "publishedInput",
                  )}
                </Badge>
                {manifest &&
                  !manifest.confirmed_at &&
                  scope.permissions.includes("provision.approve") && (
                    <Button
                      onClick={() => setConfirmOpen(true)}
                      disabled={pending}
                    >
                      {p("confirm")}
                    </Button>
                  )}
                {!manifest &&
                  scope.permissions.includes("provision.plan.write") && (
                    <Button
                      onClick={() => freeze.mutate(release)}
                      disabled={pending || !targetQuery.data}
                    >
                      {p("freeze")}
                    </Button>
                  )}
              </div>
            )}
          </div>
          <ErrorNotice error={freeze.error} />
          {release &&
            (targetQuery.isPending ? (
              <Skeleton className="h-64" />
            ) : targetQuery.error ? (
              <ErrorNotice
                error={targetQuery.error}
                retry={() => targetQuery.refetch()}
              />
            ) : (
              <section className="overflow-hidden rounded-xl border bg-card">
                <div className="flex flex-wrap items-start justify-between gap-3 border-b px-5 py-4">
                  <div>
                    <h2 className="font-semibold">
                      {p("workScope")}{" "}
                      <span className="ml-2 text-xs font-medium text-muted-foreground">
                        {t("provisionUI.devices", {
                          count: targetQuery.data!.pages[0].target_count,
                        })}
                      </span>
                    </h2>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {p("hardwarePending")}
                    </p>
                  </div>
                  <div
                    className="text-xs text-muted-foreground"
                    title={release.cmdb_revision_id}
                  >
                    {p("revision")}{" "}
                    <span className="font-mono">
                      {release.cmdb_revision_id.slice(0, 8)}
                    </span>
                  </div>
                </div>
                <Table>
                  <TableHeader>
                    <TableRow>
                      {["asset", "model", "boot", "architecture", "disk"].map(
                        (k) => (
                          <TableHead key={k}>{p(k)}</TableHead>
                        ),
                      )}
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {targetQuery
                      .data!.pages.flatMap((batch) => batch.items)
                      .map((asset) => (
                        <TableRow key={asset.asset_id}>
                          <TableCell>
                            <Button
                              variant="link"
                              className="h-auto p-0 text-left"
                              onClick={() => setDetail(asset)}
                            >
                              {asset.display_name}
                            </Button>
                          </TableCell>
                          <TableCell>{asset.model_name || p("none")}</TableCell>
                          <TableCell>{asset.boot_method}</TableCell>
                          <TableCell>{asset.architecture}</TableCell>
                          <TableCell className="text-muted-foreground">
                            {asset.target_disk || p("none")}
                          </TableCell>
                        </TableRow>
                      ))}
                  </TableBody>
                </Table>
                {targetQuery.hasNextPage && (
                  <div className="border-t px-5 py-3">
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={targetQuery.isFetchingNextPage}
                      onClick={() => targetQuery.fetchNextPage()}
                    >
                      {p("next")}
                    </Button>
                  </div>
                )}
              </section>
            ))}
        </>
      )}
      <Dialog
        open={confirmOpen}
        onOpenChange={(open) => {
          if (!confirm.isPending) setConfirmOpen(open);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{p("confirm")}</DialogTitle>
            <DialogDescription>{p("confirmText")}</DialogDescription>
          </DialogHeader>
          <ErrorNotice error={confirm.error} />
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setConfirmOpen(false)}
              disabled={confirm.isPending}
            >
              {p("cancel")}
            </Button>
            <Button
              onClick={() => manifest && confirm.mutate(manifest.manifest_id)}
              disabled={confirm.isPending || !manifest}
            >
              {p("confirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <TargetDetails target={detail} close={() => setDetail(undefined)} />
    </main>
  );
}

function TargetDetails({
  target,
  close,
}: {
  target?: Target;
  close: () => void;
}) {
  const { t } = useTranslation();
  const p = (key: string) => t("provisionUI." + key);
  return (
    <Sheet
      open={!!target}
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-lg">
        {target && (
          <>
            <SheetHeader>
              <SheetTitle>{target.display_name}</SheetTitle>
              <SheetDescription>{p("hardwarePending")}</SheetDescription>
            </SheetHeader>
            <div className="space-y-5 p-4 pt-0">
              <dl className="grid grid-cols-2 gap-4">
                {Object.entries({
                  model: target.model_name,
                  serial: target.serial_number,
                  hostname: target.hostname,
                  architecture: target.architecture,
                  boot: target.boot_method,
                  network: target.boot_network,
                  disk: target.target_disk,
                }).map(([key, value]) => (
                  <div key={key}>
                    <dt className="text-xs text-muted-foreground">{p(key)}</dt>
                    <dd className="mt-0.5 break-words text-sm">
                      {value || p("none")}
                    </dd>
                  </div>
                ))}
              </dl>
              <div className="border-t pt-4 text-sm">
                <div className="text-xs text-muted-foreground">
                  {p("plannedImage")}
                </div>
                <code className="mt-1 block break-all text-xs">
                  {target.image_digest}
                </code>
              </div>
              {target.baseline && (
                <div className="border-t pt-4 text-sm">
                  <h3 className="mb-3 font-semibold">{p("baseline")}</h3>
                  <dl className="grid grid-cols-2 gap-2">
                    {Object.entries(target.baseline).map(([name, value]) => (
                      <div key={name}>
                        <dt className="text-xs text-muted-foreground">
                          {name}
                        </dt>
                        <dd>{value}</dd>
                      </div>
                    ))}
                  </dl>
                </div>
              )}
              <Button asChild variant="outline">
                <Link to={"/cmdb/assets/" + target.asset_id}>
                  {p("facts")} <ArrowRight />
                </Link>
              </Button>
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  );
}
