import "./i18n";
import { useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowRight, ClipboardCheck } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link } from "@/routing";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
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
import { newPlanningID } from "../kickoff/interactive-api";
import { useEngineering } from "../project/context";
import { supportsNetworkBoot, TargetKind } from "./TargetKind";

type S = components["schemas"];
type Scope = { project_id: string; deployment_id?: string };
type Profile = S["ProvisionProfileOption"];
const path = { scenarioKey: "provisioning" } as const;
const deviceTypes = new Set([
  "server",
  "compute_tray",
  "management_server",
  "storage",
  "storage_appliance",
]);

function targetEligibility(asset: S["CmdbAsset"], profile?: Profile) {
  const model =
    asset.model_revision_id ?? asset.provision_compatible_model_revision_id;
  const compatible = !!model && profile?.model_revision_ids.includes(model);
  if (
    asset.asset_type === "storage_appliance" &&
    (!compatible || !supportsNetworkBoot(profile?.boot_method))
  )
    return "storageManaged";
  if (!model) return "targetModelRequired";
  return compatible ? undefined : "selectCompatible";
}

type CommittedInput = { import_id?: string; generation_id?: string };

export function ProvisionReleasePreparation({
  committedInput,
}: { committedInput?: CommittedInput } = {}) {
  const context = useEngineering();
  const { session } = useSession();
  const { t } = useTranslation();
  if (context.isPending) return <Skeleton className="h-48" />;
  if (context.error)
    return (
      <ErrorNotice error={context.error} retry={() => context.refetch()} />
    );
  const project = context.data?.project_id;
  const permissions = context.data?.permissions;
  if (
    !project ||
    !permissions?.includes("provision.read") ||
    !permissions.includes("kickoff.scenario.read")
  )
    return <p role="alert">{t("provisionUI.denied")}</p>;
  const deployment = context.data?.deployment_id || undefined;
  const key = [
    "provision",
    session?.user.user_id,
    project,
    deployment,
    permissions.join("|"),
  ];
  return (
    <ScopedPreparation
      key={project + ":" + (deployment ?? "")}
      query={{ project_id: project, deployment_id: deployment }}
      permissions={permissions}
      committedInput={committedInput}
      cacheKey={key}
    />
  );
}

function ScopedPreparation({
  query,
  permissions,
  cacheKey,
  committedInput,
}: {
  query: Scope;
  permissions: string[];
  cacheKey: unknown[];
  committedInput?: CommittedInput;
}) {
  const { t } = useTranslation();
  const scenario = useQuery({
    queryKey: [...cacheKey, "scenario"],
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}", {
          signal,
          params: { path, query },
        })
        .then(unwrap),
  });
  const inputSnapshot = useQuery({
    queryKey: [...cacheKey, "committed-input", committedInput],
    enabled:
      !!committedInput && permissions.includes("kickoff.scenario.prepare"),
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST("/kickoff/scenario-input", {
          signal,
          params: { query, header: csrfHeaders() },
          body: committedInput ?? {},
        }),
      ),
  });
  const state = scenario.data;
  const saved = useQuery({
    queryKey: [...cacheKey, "draft", state?.scenario_revision_id],
    enabled: !!state && state.state !== "not_started",
    queryFn: async ({ signal }) => {
      let cursor: string | undefined;
      let preparation: S["KickoffProvisionPreparation"] | undefined;
      do {
        const page = unwrap(
          await api.GET("/kickoff/scenarios/{scenarioKey}/preparation", {
            signal,
            params: {
              path,
              query: {
                ...query,
                scenario_revision_id: state!.scenario_revision_id,
                cursor,
                limit: 200,
              },
            },
          }),
        );
        for (const item of page.items) {
          if (item.scenario_key !== "provisioning") continue;
          if (!preparation)
            preparation = { ...item, device_ids: [...item.device_ids] };
          else preparation.device_ids.push(...item.device_ids);
        }
        cursor = page.next_cursor ?? undefined;
      } while (cursor);
      return preparation || null;
    },
  });
  const workspace = useQuery({
    queryKey: [...cacheKey, "workspace", undefined],
    queryFn: ({ signal }) =>
      api.GET("/provision/workspace", { signal }).then(unwrap),
  });
  if (inputSnapshot.error)
    return (
      <ErrorNotice
        error={inputSnapshot.error}
        retry={() => inputSnapshot.refetch()}
      />
    );
  if (inputSnapshot.isEnabled && inputSnapshot.isPending)
    return <Skeleton className="h-56" />;
  if (scenario.error || saved.error || workspace.error)
    return (
      <ErrorNotice
        error={scenario.error || saved.error || workspace.error}
        retry={() => {
          if (scenario.error) void scenario.refetch();
          if (saved.error) void saved.refetch();
          if (workspace.error) void workspace.refetch();
        }}
      />
    );
  if (!state || !workspace.data || (saved.isEnabled && saved.isPending))
    return <Skeleton className="h-56" />;
  if (
    !permissions.includes("kickoff.scenario.prepare") &&
    !state.current_release_id
  )
    return <p role="alert">{t("provisionUI.denied")}</p>;
  return (
    <InputForm
      key={inputSnapshot.data?.cmdb_revision_id}
      committedRevision={inputSnapshot.data?.cmdb_revision_id}
      query={query}
      permissions={permissions}
      cacheKey={cacheKey}
      scenario={state}
      saved={saved.data}
      profiles={workspace.data.profiles}
    />
  );
}

function InputForm({
  query,
  permissions,
  cacheKey,
  scenario,
  saved,
  profiles,
  committedRevision,
}: {
  query: Scope;
  permissions: string[];
  cacheKey: unknown[];
  scenario: S["KickoffScenario"];
  saved?: S["KickoffProvisionPreparation"] | null;
  profiles: Profile[];
  committedRevision?: string;
}) {
  const { t } = useTranslation();
  const tr = (key: string) => t("provisionUI." + key);
  const cache = useQueryClient();
  const [edited, setEdited] = useState<{
    revision: string;
    profile: string;
    network: string;
    ids: string[];
  }>();
  const current = edited || {
    revision: committedRevision ?? scenario.cmdb_revision_id ?? "",
    profile: saved?.project_profile_revision_id ?? "",
    network: saved?.network_dependency_release_ids[0] ?? "",
    ids:
      !committedRevision || committedRevision === scenario.cmdb_revision_id
        ? (saved?.device_ids ?? [])
        : [],
  };
  const [assetCursor, setAssetCursor] = useState<string>();
  const chosen = profiles.find((x) => x.revision_id === current.profile);
  const canEdit = permissions.includes("kickoff.scenario.prepare");
  const canPublish = permissions.includes("kickoff.release.publish");

  const snapshots = useInfiniteQuery({
    queryKey: [...cacheKey, "snapshots"],
    enabled: canEdit && profiles.length > 0,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/revisions", {
          signal,
          params: { query: { ...query, limit: 30, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const snapshotList =
    snapshots.data?.pages.flatMap((page) => page.items) ?? [];
  const chosenSnapshot = useQuery({
    queryKey: [...cacheKey, "snapshot", current.revision],
    enabled:
      !!current.revision &&
      !snapshotList.some(
        (s) => s.cmdb_revision.revision_id === current.revision,
      ),
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/revisions/{revisionId}", {
          signal,
          params: { path: { revisionId: current.revision } },
        })
        .then(unwrap),
  });
  const assets = useQuery({
    queryKey: [...cacheKey, "targets", current.revision, assetCursor],
    enabled: canEdit && !!current.revision && !!chosen,
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/revisions/{revisionId}/assets", {
          signal,
          params: {
            path: { revisionId: current.revision },
            query: { limit: 50, cursor: assetCursor, provision_targets: true },
          },
        })
        .then(unwrap),
  });
  const devices = (assets.data?.items ?? [])
    .filter((asset) => deviceTypes.has(asset.asset_type))
    .map((asset) => ({ asset, reason: targetEligibility(asset, chosen) }));
  const matches = devices
    .filter(({ reason }) => !reason)
    .map(({ asset }) => asset);
  const network = useInfiniteQuery({
    queryKey: [...cacheKey, "network-inputs"],
    enabled: canEdit && !!chosen?.production_network_boot,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          params: {
            path: { scenarioKey: "fabric" },
            query: { ...query, limit: 25, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor ?? undefined,
  });
  const networkList =
    network.data?.pages.flatMap((page) =>
      page.items.filter((x) => x.release_type === "network_input"),
    ) ?? [];
  const readiness = useQuery({
    queryKey: [...cacheKey, "readiness", scenario.readiness_id],
    enabled:
      !!scenario.readiness_id &&
      (!committedRevision || scenario.cmdb_revision_id === committedRevision),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/readiness", {
          signal,
          params: {
            path,
            query: {
              ...query,
              scenario_revision_id: scenario.scenario_revision_id,
            },
          },
        })
        .then(unwrap),
  });
  const readinessId = readiness.data?.readiness_id;
  const findings = useInfiniteQuery({
    queryKey: [...cacheKey, "findings", readinessId],
    enabled: !!readinessId && !edited && !!readiness.data?.blocking_count,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/readiness/results", {
          signal,
          params: {
            path,
            query: {
              ...query,
              readiness_id: readinessId!,
              limit: 50,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor ?? undefined,
  });
  const invalidate = () =>
    Promise.all(
      ["scenario", "draft", "releases", "workspace"].map((key) =>
        cache.invalidateQueries({ queryKey: [...cacheKey, key] }),
      ),
    );

  const check = useMutation({
    mutationFn: async () => {
      let state = scenario;
      if (edited || scenario.state === "not_started") {
        const existing = new Set(saved?.device_ids ?? []);
        const desired = new Set(current.ids);
        const add = current.ids.filter((id) => !existing.has(id));
        const remove = [...existing].filter((id) => !desired.has(id));
        const size = Math.max(
          1,
          Math.ceil(add.length / 200),
          Math.ceil(remove.length / 200),
        );
        try {
          for (let i = 0; i < size; i++) {
            state = unwrap(
              await api.PATCH("/kickoff/scenarios/{scenarioKey}", {
                params: {
                  path,
                  query,
                  header: {
                    ...csrfHeaders(),
                    "Idempotency-Key": newPlanningID(),
                  },
                },
                body: {
                  expected_revision: state.revision,
                  remove_asset_ids: remove.slice(i * 200, (i + 1) * 200),
                  preparation: {
                    scenario_key: "provisioning",
                    device_ids: add.slice(i * 200, (i + 1) * 200),
                    project_profile_revision_id: current.profile,
                    network_dependency_release_ids: current.network
                      ? [current.network]
                      : [],
                    group_bindings: [],
                    device_overrides: [],
                  },
                },
              }),
            );
          }
        } catch (error) {
          await invalidate();
          throw error;
        }
      }
      try {
        return unwrap(
          await api.POST("/kickoff/scenarios/{scenarioKey}/validate", {
            params: {
              path,
              query,
              header: { ...csrfHeaders(), "Idempotency-Key": newPlanningID() },
            },
            body: {
              expected_revision: state.revision,
              cmdb_revision_id: current.revision,
            },
          }),
        );
      } catch (error) {
        await invalidate();
        throw error;
      }
    },
    onSuccess: async (result) => {
      cache.setQueryData(
        [...cacheKey, "readiness", result.readiness_id],
        result,
      );
      await invalidate();
      setEdited(undefined);
    },
  });
  const publish = useMutation({
    mutationFn: async (result: S["KickoffReadiness"]) =>
      unwrap(
        await api.POST("/kickoff/scenarios/{scenarioKey}/releases", {
          params: {
            path,
            query,
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": "provision-input:" + result.readiness_id,
            },
          },
          body: {
            expected_revision: scenario.revision,
            readiness_id: result.readiness_id,
            scenario_revision_id: result.scenario_revision_id,
            cmdb_revision_id: result.cmdb_revision_id,
            ip_plan_revision_id: null,
            acknowledged_warning_ids: [],
            reason: "Provision installation input reviewed",
          },
        }),
      ),
    onSuccess: invalidate,
  });
  const published =
    publish.data?.release_type === "provision_input"
      ? publish.data.release_id
      : scenario.current_release_id;
  const busy = check.isPending || publish.isPending;
  const canCheck =
    canEdit &&
    !!current.revision &&
    !!chosen &&
    current.ids.length > 0 &&
    (!chosen.production_network_boot || !!current.network);
  const edit = (delta: Partial<typeof current>) => {
    setEdited({ ...current, ...delta });
    publish.reset();
    check.reset();
  };
  const allPage =
    matches.length > 0 &&
    matches.every(({ asset_id }) => current.ids.includes(asset_id));
  function setAssets(ids: string[], checked: boolean) {
    const set = new Set(current.ids);
    for (const id of ids) {
      if (checked) set.add(id);
      else set.delete(id);
    }
    edit({ ids: [...set] });
  }

  return (
    <section className="space-y-4">
      {published && !edited && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4">
          <div className="flex items-center gap-2 text-sm font-medium">
            <ClipboardCheck className="size-5 text-primary" />
            {tr("published")}
          </div>
          <Button variant="outline" asChild>
            <Link to={"/provision/pxe?prepare=1&release_id=" + published}>
              {tr("openPreparation")}
              <ArrowRight />
            </Link>
          </Button>
        </div>
      )}
      {canEdit &&
        (!profiles.length ? (
          <p className="rounded-xl border bg-card p-4 text-sm text-muted-foreground">
            {tr("noProfile")}
          </p>
        ) : (
          <>
            <div className="grid gap-4 rounded-xl border bg-card p-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="provision-input-revision">
                  {tr("revision")}
                </Label>
                <Select
                  value={current.revision}
                  onValueChange={(revision) => {
                    setAssetCursor(undefined);
                    edit({ revision, ids: [] });
                  }}
                  disabled={busy || snapshots.isPending || !!committedRevision}
                >
                  <SelectTrigger
                    id="provision-input-revision"
                    className="w-full"
                  >
                    <SelectValue placeholder={tr("selectRevision")} />
                  </SelectTrigger>
                  <SelectContent>
                    {snapshotList.map(({ cmdb_revision: r, asset_count }) => (
                      <SelectItem key={r.revision_id} value={r.revision_id}>
                        {t("provisionUI.snapshotLabel", { number: r.revision })}{" "}
                        <DateValue value={r.created_at} /> ·{" "}
                        {t("provisionUI.devices", { count: asset_count })}
                      </SelectItem>
                    ))}
                    {chosenSnapshot.data &&
                      !snapshotList.some(
                        (x) => x.cmdb_revision.revision_id === current.revision,
                      ) && (
                        <SelectItem value={current.revision}>
                          {t("provisionUI.snapshotLabel", {
                            number:
                              chosenSnapshot.data.data.cmdb_revision.revision,
                          })}{" "}
                          <DateValue
                            value={
                              chosenSnapshot.data.data.cmdb_revision.created_at
                            }
                          />
                        </SelectItem>
                      )}
                  </SelectContent>
                </Select>
                {!snapshots.isPending && !snapshotList.length && (
                  <p className="text-xs text-muted-foreground">
                    {tr("noSnapshots")}
                  </p>
                )}
                {snapshots.hasNextPage && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => snapshots.fetchNextPage()}
                    disabled={snapshots.isFetchingNextPage}
                  >
                    {tr("next")}
                  </Button>
                )}
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="provision-input-profile">{tr("profile")}</Label>
                <Select
                  value={current.profile}
                  onValueChange={(profile) =>
                    edit({ profile, network: "", ids: [] })
                  }
                  disabled={busy}
                >
                  <SelectTrigger
                    id="provision-input-profile"
                    className="w-full"
                  >
                    <SelectValue placeholder={tr("selectProfile")} />
                  </SelectTrigger>
                  <SelectContent>
                    {profiles.map((p) => (
                      <SelectItem value={p.revision_id} key={p.revision_id}>
                        {p.name}{" "}
                        <span className="text-xs text-muted-foreground">
                          {p.revision_id.slice(0, 8)}
                        </span>
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {chosen && (
                  <p className="text-xs text-muted-foreground">
                    {chosen.architecture} · {chosen.boot_method}
                  </p>
                )}
              </div>
              {chosen?.production_network_boot && (
                <div className="space-y-1.5">
                  <Label htmlFor="provision-network-release">
                    {tr("networkRelease")}
                  </Label>
                  <Select
                    value={current.network}
                    onValueChange={(value) => edit({ network: value })}
                    disabled={busy || network.isPending}
                  >
                    <SelectTrigger
                      id="provision-network-release"
                      className="w-full"
                    >
                      <SelectValue placeholder={tr("choose")} />
                    </SelectTrigger>
                    <SelectContent>
                      {networkList.map((r) => (
                        <SelectItem value={r.release_id} key={r.release_id}>
                          <DateValue value={r.created_at} /> ·{" "}
                          {r.release_id.slice(0, 8)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {!network.isPending && !networkList.length && (
                    <p className="text-xs text-muted-foreground">
                      {tr("noNetworkRelease")}
                    </p>
                  )}
                  {network.hasNextPage && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => network.fetchNextPage()}
                      disabled={network.isFetchingNextPage}
                    >
                      {tr("next")}
                    </Button>
                  )}
                </div>
              )}
              <div className="sm:col-span-2">
                <ErrorNotice
                  error={
                    snapshots.error || chosenSnapshot.error || network.error
                  }
                />
              </div>
            </div>
            {assets.isEnabled && (
              <div className="overflow-hidden rounded-xl border bg-card">
                <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
                  <div>
                    <h3 className="text-sm font-semibold">
                      {tr("selectTargets")}
                    </h3>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {tr("targetHint")}
                    </p>
                  </div>
                  <Badge variant="secondary">
                    {t("provisionUI.selected", { count: current.ids.length })}
                  </Badge>
                </div>
                <ErrorNotice
                  error={assets.error}
                  retry={() => assets.refetch()}
                />
                {assets.isPending ? (
                  <Skeleton className="m-4 h-28" />
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead className="w-12">
                          <Checkbox
                            checked={
                              allPage ||
                              (matches.some((a) =>
                                current.ids.includes(a.asset_id),
                              )
                                ? "indeterminate"
                                : false)
                            }
                            aria-label={tr("selectPage")}
                            disabled={busy || !matches.length}
                            onCheckedChange={(on) =>
                              setAssets(
                                matches.map((x) => x.asset_id),
                                on === true,
                              )
                            }
                          />
                        </TableHead>
                        <TableHead>{tr("asset")}</TableHead>
                        <TableHead>{tr("targetKind")}</TableHead>
                        <TableHead>{tr("model")}</TableHead>
                        <TableHead>{tr("targetEligibility")}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {devices.map(({ asset: a, reason }) => (
                        <TableRow
                          key={a.asset_id}
                          data-state={
                            current.ids.includes(a.asset_id)
                              ? "selected"
                              : undefined
                          }
                        >
                          <TableCell>
                            <Checkbox
                              aria-label={a.display_name}
                              disabled={
                                busy ||
                                (!!reason && !current.ids.includes(a.asset_id))
                              }
                              checked={current.ids.includes(a.asset_id)}
                              onCheckedChange={(on) =>
                                setAssets([a.asset_id], on === true)
                              }
                            />
                          </TableCell>
                          <TableCell className="font-medium">
                            {a.display_name}
                          </TableCell>
                          <TableCell>
                            <TargetKind
                              assetType={a.asset_type}
                              role={a.device_role}
                              expectedGPUCount={a.provision_expected_gpu_count}
                              assemblyPath={a.assembly_template_path}
                            />
                          </TableCell>
                          <TableCell>
                            {a.model_name ||
                              (a.provision_compatible_model_revision_id
                                ? tr("modelFromAssembly")
                                : tr("none"))}
                          </TableCell>
                          <TableCell className="text-muted-foreground">
                            {reason === "storageManaged" &&
                            permissions.includes("provision.oob.read") ? (
                              <Button
                                asChild
                                variant="link"
                                className="h-auto p-0"
                              >
                                <Link
                                  to={`/provision/hardware/${a.asset_id}?tab=inventory`}
                                >
                                  {tr("storageManagementLink")}
                                </Link>
                              </Button>
                            ) : (
                              tr(reason ?? "compatibleTarget")
                            )}
                          </TableCell>
                        </TableRow>
                      ))}
                      {!devices.length && (
                        <TableRow>
                          <TableCell
                            colSpan={5}
                            className="text-muted-foreground"
                          >
                            {tr("noTargets")}
                          </TableCell>
                        </TableRow>
                      )}
                    </TableBody>
                  </Table>
                )}
                {(assetCursor || assets.data?.next_cursor) && (
                  <div className="flex gap-2 border-t px-4 py-3">
                    {assetCursor && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setAssetCursor(undefined)}
                      >
                        {t("provisionUI.firstPage")}
                      </Button>
                    )}
                    {assets.data?.next_cursor && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          setAssetCursor(assets.data!.next_cursor!)
                        }
                      >
                        {t("provisionUI.nextPage")}
                      </Button>
                    )}
                  </div>
                )}
              </div>
            )}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <p className="text-sm text-muted-foreground">
                {edited ? tr("modification") : ""}
              </p>
              <Button
                variant={
                  readiness.data?.state === "ready" && !edited
                    ? "outline"
                    : "default"
                }
                disabled={!canCheck || busy}
                onClick={() => check.mutate()}
              >
                <ClipboardCheck />
                {tr("checkInput")}
              </Button>
            </div>
          </>
        ))}
      <ErrorNotice
        error={
          check.error || publish.error || readiness.error || findings.error
        }
      />
      {!edited && readiness.data && !published && (
        <div aria-live="polite" className="rounded-xl border bg-card p-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h3 className="font-semibold">
              {tr(
                readiness.data.state === "ready"
                  ? "inputReady"
                  : "inputBlocked",
              )}
            </h3>
            {readiness.data.state === "ready" &&
              (canPublish ? (
                <Button
                  disabled={busy}
                  onClick={() => publish.mutate(readiness.data!)}
                >
                  {tr("publish")} <ArrowRight />
                </Button>
              ) : (
                <p className="text-sm text-muted-foreground">
                  {tr("publishingPermission")}
                </p>
              ))}
          </div>
          {readiness.data.state === "blocked" && (
            <ul className="mt-3 space-y-2 text-sm text-muted-foreground">
              {findings.data?.pages
                .flatMap((page) => page.items)
                .map((item) => {
                  const keys: Record<string, string> = {
                    PROVISION_PROFILE_REQUIRED: "profileRequired",
                    PROVISION_PROFILE_UNAVAILABLE: "profileUnavailable",
                    PROVISION_TARGETS_REQUIRED: "targetsRequired",
                    PROVISION_TARGET_NOT_IN_REVISION: "targetUnavailable",
                    PROVISION_MODEL_PROFILE_MISMATCH: "modelMismatch",
                    PROVISION_NETWORK_RELEASE_UNAVAILABLE: "networkUnavailable",
                    PROVISION_NETWORK_RELEASE_REQUIRED: "networkRequired",
                  };
                  return (
                    <li key={item.result_id}>
                      {keys[item.rule_id]
                        ? tr(keys[item.rule_id])
                        : item.message}
                    </li>
                  );
                })}
            </ul>
          )}
          {findings.hasNextPage && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => findings.fetchNextPage()}
              disabled={findings.isFetchingNextPage}
            >
              {tr("next")}
            </Button>
          )}
        </div>
      )}
    </section>
  );
}
