import "./i18n";
import { useDeferredValue, useState } from "react";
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
import { Link, useSearchParams } from "@/routing";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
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
import {
  supportsNetworkBoot,
  TargetKind,
  TargetFilters,
  type InstallationKind,
} from "./TargetKind";
import { isBootMAC, normalizeBootMAC } from "./PxeBoot";

type S = components["schemas"];
type Scope = { project_id: string; deployment_id?: string };
type Profile = S["ProvisionProfileOption"];
type BootField = "boot_mac" | "target_disk" | "profile_revision_id";
type DeviceInputs = Record<string, Partial<Record<BootField, string>>>;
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
  if (!model) return "targetModelRequired";
  if (!profile) return "targetProfilePending";
  const compatible = profile.model_revision_ids.includes(model);
  if (
    asset.asset_type === "storage_appliance" &&
    (!compatible || !supportsNetworkBoot(profile?.boot_method))
  )
    return "storageManaged";
  return compatible ? undefined : "selectCompatible";
}

type BatchSelection = (release: string, ids: string[]) => void;
type CommittedInput = { import_id?: string; generation_id?: string };

export function ProvisionReleasePreparation({
  committedInput,
  initialTargets,
  onBatch,
}: {
  committedInput?: CommittedInput;
  initialTargets?: string[];
  onBatch?: BatchSelection;
} = {}) {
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
      onBatch={onBatch}
      key={project + ":" + (deployment ?? "")}
      query={{ project_id: project, deployment_id: deployment }}
      permissions={permissions}
      initialTargets={initialTargets}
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
  initialTargets,
  onBatch,
}: {
  query: Scope;
  permissions: string[];
  cacheKey: unknown[];
  committedInput?: CommittedInput;
  initialTargets?: string[];
  onBatch?: BatchSelection;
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
          else {
            preparation.device_ids.push(...item.device_ids);
            preparation.device_overrides.push(...item.device_overrides);
          }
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
      onBatch={onBatch}
      initialTargets={initialTargets}
      key={inputSnapshot.data?.cmdb_revision_id}
      committedRevision={
        inputSnapshot.data?.cmdb_revision_id ??
        state.planning_handoff?.cmdb_revision_id
      }
      query={query}
      permissions={permissions}
      cacheKey={cacheKey}
      scenario={state}
      saved={saved.data}
      profiles={workspace.data.profiles}
      manifest={workspace.data.latest_manifest}
      bootService={workspace.data.boot_service}
    />
  );
}

function InputForm({
  initialTargets,
  onBatch,
  query,
  permissions,
  cacheKey,
  scenario,
  saved,
  profiles,
  manifest,
  bootService,
  committedRevision,
}: {
  initialTargets?: string[];
  onBatch?: BatchSelection;
  query: Scope;
  permissions: string[];
  cacheKey: unknown[];
  scenario: S["KickoffScenario"];
  saved?: S["KickoffProvisionPreparation"] | null;
  profiles: Profile[];
  manifest?: S["ProvisionManifest"] | null;
  bootService?: S["ProvisionBootService"];
  committedRevision?: string;
}) {
  const { t, i18n } = useTranslation();
  const tr = (key: string) => t("provisionUI." + key);
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient();
  const [edited, setEdited] = useState<{
    revision: string;
    profile: string;
    network: string;
    ids: string[];
    overrides: DeviceInputs;
  }>();
  const [editing, setEditing] = useState<{ id: string; label: string }>();
  const [params] = useSearchParams();
  const requestedProfile = profiles.find(
    (p) => p.revision_id === params.get("profile"),
  )?.revision_id;
  const savedInputs: DeviceInputs = {};
  for (const item of saved?.device_overrides ?? []) {
    if (
      (item.field_path === "boot_mac" ||
        item.field_path === "target_disk" ||
        item.field_path === "profile_revision_id") &&
      typeof item.value === "string"
    ) {
      const fields = (savedInputs[item.asset_id] ??= {});
      fields[item.field_path] = item.value;
    }
  }
  const [initialScope, setInitialScope] = useState(initialTargets);
  const current = edited || {
    revision: committedRevision ?? scenario.cmdb_revision_id ?? "",
    profile: requestedProfile ?? saved?.project_profile_revision_id ?? "",
    network: saved?.network_dependency_release_ids[0] ?? "",
    ids:
      initialScope ??
      (!committedRevision || committedRevision === scenario.cmdb_revision_id
        ? (saved?.device_ids ?? [])
        : []),
    overrides: savedInputs,
  };
  const [assetCursor, setAssetCursor] = useState<string>();
  const [search, setSearch] = useState("");
  const term = useDeferredValue(search.trim());
  const [kind, setKind] = useState<InstallationKind | "">("");
  const [bulkProfile, setBulkProfile] = useState("");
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
    queryKey: [
      ...cacheKey,
      "targets",
      current.revision,
      assetCursor,
      term,
      kind,
    ],
    enabled: !!current.revision,
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/revisions/{revisionId}/assets", {
          signal,
          params: {
            path: { revisionId: current.revision },
            query: {
              limit: 50,
              cursor: assetCursor,
              provision_targets: true,
              target_kind: kind || undefined,
              target_search: term || undefined,
            },
          },
        })
        .then(unwrap),
  });
  const devices = (assets.data?.items ?? [])
    .filter((asset) => deviceTypes.has(asset.asset_type))
    .map((asset) => {
      const profile =
        profiles.find(
          (p) =>
            p.revision_id ===
            current.overrides[asset.asset_id]?.profile_revision_id,
        ) ?? chosen;
      return { asset, profile, reason: targetEligibility(asset, profile) };
    });
  const siteBootGroups = new Map<string, Record<string, string>>();
  const chosenIDs = new Set(current.ids);
  for (const { asset } of devices) {
    const facts = asset.source_details?.engineering;
    if (
      chosenIDs.has(asset.asset_id) &&
      facts?.["provision.boot_group"] &&
      facts["provision.boot_network"]
    ) {
      siteBootGroups.set(facts["provision.boot_group"], facts);
    }
  }
  const matches = devices
    .filter(({ reason }) => !reason)
    .map(({ asset }) => asset);
  const usesProductionBoot =
    chosen?.production_network_boot ||
    Object.values(current.overrides).some((o) =>
      profiles.some(
        (p) =>
          p.revision_id === o.profile_revision_id && p.production_network_boot,
      ),
    );
  const network = useInfiniteQuery({
    queryKey: [...cacheKey, "network-inputs"],
    enabled: canEdit && !!usesProductionBoot,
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
      if (
        edited ||
        initialScope ||
        (requestedProfile &&
          requestedProfile !== saved?.project_profile_revision_id) ||
        scenario.state === "not_started"
      ) {
        const existing = new Set(saved?.device_ids ?? []);
        const desired = new Set(current.ids);
        const add = current.ids.filter((id) => !existing.has(id));
        const remove = [...existing].filter((id) => !desired.has(id));
        const overrides: S["KickoffOverride"][] = [];
        for (const id of current.ids) {
          for (const field of [
            "boot_mac",
            "target_disk",
            "profile_revision_id",
          ] as const) {
            const before = savedInputs[id]?.[field] ?? "";
            const raw = current.overrides[id]?.[field] ?? "";
            const after =
              field === "boot_mac" ? normalizeBootMAC(raw) : raw.trim();
            if (before !== after)
              overrides.push({
                asset_id: id,
                field_path: field,
                value: after || null,
                reason: "Operator confirmed installation input",
                evidence_refs: [],
              });
          }
        }
        const targetPages = Math.max(
          Math.ceil(add.length / 200),
          Math.ceil(remove.length / 200),
        );
        const firstOverridePage = Math.max(0, targetPages - 1);
        const size = Math.max(
          1,
          targetPages,
          firstOverridePage + Math.ceil(overrides.length / 200),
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
                    device_overrides:
                      i < firstOverridePage
                        ? []
                        : overrides.slice(
                            (i - firstOverridePage) * 200,
                            (i + 1 - firstOverridePage) * 200,
                          ),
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
      setInitialScope(undefined);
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
  const targetRelease =
    published &&
    scenario.cmdb_revision_id === current.revision &&
    saved?.device_ids.includes(editing?.id ?? "")
      ? published
      : undefined;
  const networkPaths = useInfiniteQuery({
    queryKey: [
      ...cacheKey,
      "target-connections",
      current.revision,
      editing?.id,
      targetRelease,
    ],
    enabled: !!current.revision && !!editing?.id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) => {
      const selection = {
        asset_id: editing!.id,
        section: "connections" as const,
        limit: 50,
        cursor: pageParam,
      };
      if (targetRelease) {
        const page = unwrap(
          await api.GET("/cmdb/projects/{projectId}/provision-input", {
            signal,
            params: {
              path: { projectId: query.project_id },
              query: {
                ...selection,
                cmdb_revision_id: current.revision,
                kickoff_release_id: targetRelease,
                deployment_id: query.deployment_id,
              },
            },
          }),
        );
        if (page.section !== "connections")
          throw Error(
            w("端接响应类型不匹配", "Unexpected connection response"),
          );
        return page;
      }
      const page = unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          signal,
          params: { path: { revisionId: current.revision }, query: selection },
        }),
      );
      if (page.section !== "connections")
        throw Error(w("端接响应类型不匹配", "Unexpected connection response"));
      return page;
    },
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const installationPaths = (networkPaths.data?.pages ?? [])
    .flatMap((page) => page.items)
    .flatMap((link) => {
      if (link.fact_state !== "planned" || !editing) return [];
      const localA = link.owner_asset_a_id === editing.id;
      const purposes = localA
        ? link.endpoint_a_purposes
        : link.endpoint_b_purposes;
      const oob = purposes?.some((purpose) =>
        ["oob", "bmc", "out_of_band", "out_of_band_management"].includes(
          purpose,
        ),
      );
      const inband = purposes?.some((purpose) =>
        [
          "management",
          "inband",
          "in_band_management",
          "storage_inband",
        ].includes(purpose),
      );
      if (!oob && !inband) return [];
      return [
        {
          id: link.connection_id,
          plannedBond: link.planning_bond_owner_id === editing.id,
          label: oob
            ? w("规划带外", "Planned OOB")
            : w("规划带内", "Planned in-band"),
          local: localA
            ? (link.endpoint_a_name ?? link.endpoint_a_id)
            : (link.endpoint_b_name ?? link.endpoint_b_id),
          peer: localA
            ? (link.asset_b_name ?? link.owner_asset_b_id)
            : (link.asset_a_name ?? link.owner_asset_a_id),
          port: localA
            ? (link.endpoint_b_name ?? link.endpoint_b_id)
            : (link.endpoint_a_name ?? link.endpoint_a_id),
        },
      ];
    });
  const busy = check.isPending || publish.isPending;
  const isNetworkBoot = supportsNetworkBoot(chosen?.boot_method);
  const plannedMACs = current.ids
    .map((id) => normalizeBootMAC(current.overrides[id]?.boot_mac ?? ""))
    .filter(Boolean);
  const invalidMACs = plannedMACs.filter((mac) => !isBootMAC(mac)).length;
  const inputGaps = [
    !current.revision && w("缺工程快照", "Engineering snapshot missing"),
    !chosen && w("缺适用装机配置", "Compatible installation profile missing"),
    !current.ids.length &&
      w("未选择装机目标", "Installation targets not selected"),
    usesProductionBoot &&
      !current.network &&
      w("缺生产网络发布", "Production network release missing"),
    invalidMACs > 0 &&
      w(
        `${invalidMACs} 条启动 MAC 格式无效`,
        `${invalidMACs} boot MACs are invalid`,
      ),
  ].filter(Boolean);
  const canCheck =
    canEdit &&
    !!current.revision &&
    !!chosen &&
    current.ids.length > 0 &&
    invalidMACs === 0 &&
    (!usesProductionBoot || !!current.network);
  const canStartBatch =
    permissions.includes("provision.execute") &&
    ((manifest?.release_id === published && !!manifest?.confirmed_at) ||
      (permissions.includes("provision.approve") &&
        (manifest?.release_id === published ||
          permissions.includes("provision.plan.write"))));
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
  function editBootField(id: string, field: BootField, value: string) {
    edit({
      overrides: {
        ...current.overrides,
        [id]: { ...current.overrides[id], [field]: value },
      },
    });
  }
  function locateInput(id: string, label: string) {
    setEditing({ id, label });
    requestAnimationFrame(() => {
      document.getElementById("provision-install-inputs")?.scrollIntoView({
        block: "nearest",
      });
    });
  }

  return (
    <section className="flex flex-col gap-4">
      {published &&
        !edited &&
        !initialScope &&
        !(
          requestedProfile &&
          requestedProfile !== saved?.project_profile_revision_id
        ) && (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4">
            <div className="flex items-center gap-2 text-sm font-medium">
              <ClipboardCheck className="size-5 text-primary" />
              {tr("published")}
            </div>
            <Button asChild>
              <Link
                onClick={() => {
                  if (canStartBatch) onBatch?.(published, current.ids);
                }}
                to={
                  "/provision/pxe?" +
                  new URLSearchParams({
                    ...(query.deployment_id
                      ? { deployment_id: query.deployment_id }
                      : {}),
                    release_id: published,
                    [canStartBatch ? "new" : "prepare"]: "1",
                  })
                }
              >
                {canStartBatch
                  ? w("创建装机批次", "Create installation batch")
                  : tr("openPreparation")}
                <ArrowRight />
              </Link>
            </Button>
          </div>
        )}
      <>
        {canEdit &&
          (profiles.length === 0 ? (
            <p className="rounded-xl border bg-card p-4 text-sm text-muted-foreground">
              {tr("noProfile")}
            </p>
          ) : (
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
                    edit({
                      profile,
                      network: "",
                      ids: scenario.planning_handoff ? current.ids : [],
                    })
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
                        {p.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {!!siteBootGroups.size && (
                  <div className="space-y-2 sm:col-span-2">
                    <h3 className="text-sm font-medium">
                      {w(
                        "选中设备的启动条件",
                        "Boot conditions for selected devices",
                      )}
                    </h3>
                    <ul className="divide-y rounded-lg border text-sm">
                      {[...siteBootGroups].map(([group, facts]) => {
                        const services = [
                          ["DHCP", "dhcp"],
                          ["DNS", "dns"],
                          ["NTP", "ntp"],
                          [w("镜像源", "Image origin"), "image_origin"],
                        ];
                        const missing = services
                          .filter(([, key]) => !facts["provision." + key])
                          .map(([label]) => label);
                        return (
                          <li key={group} className="p-3">
                            <span className="font-medium">{group}</span> ·{" "}
                            {facts["provision.boot_network"]}
                            {missing.length > 0 && (
                              <p className="text-muted-foreground">
                                {w("现场需确认", "Confirm at the site")} ·{" "}
                                {missing.join(" / ")}
                              </p>
                            )}
                          </li>
                        );
                      })}
                    </ul>
                  </div>
                )}
                {chosen && (
                  <p className="text-xs text-muted-foreground">
                    {chosen.architecture} · {chosen.boot_method}
                  </p>
                )}
              </div>
              {usesProductionBoot && (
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
              {chosen && (
                <div className="space-y-1 border-t pt-3 text-sm sm:col-span-2">
                  <p>
                    {w(
                      "发布所需：稳定设备身份、适用型号、固定镜像及配置、适用目标盘。",
                      "Required to publish: stable device identity, compatible model, pinned image and profile, and the applicable target disk.",
                    )}
                  </p>
                  {isNetworkBoot && (
                    <>
                      <p className="text-muted-foreground">
                        {current.ids.length
                          ? w(
                              `已填写启动 MAC ${plannedMACs.length} / ${current.ids.length} 台。其余在建批时优先复用已验证的历史值，再补缺少的地址。`,
                              `Boot MAC entered for ${plannedMACs.length} of ${current.ids.length} selected devices. Batch creation reuses verified history and asks for the remaining addresses.`,
                            )
                          : w(
                              "选中设备后可补录已核实的启动网口 MAC。",
                              "Select targets to enter a confirmed boot-port MAC.",
                            )}
                      </p>
                      <p className="text-muted-foreground">
                        {bootService?.configured
                          ? w(
                              "HTTP 引导已配置，现场 DHCP 和网络启动在 PXE 批次核对。",
                              "HTTP boot is configured. Verify site DHCP and device boot from the PXE batch.",
                            )
                          : w(
                              "HTTP 引导未就绪，需在现场配置工件目录、缓存和可达地址。",
                              "HTTP boot is not ready. Configure the site's artifact directory, cache, and reachable origin.",
                            )}{" "}
                        {w(
                          "仅通过 BMC 远程启动时需要准备带外。",
                          "BMC access is needed when using remote BMC boot.",
                        )}
                      </p>
                    </>
                  )}
                </div>
              )}
            </div>
          ))}
        {assets.isEnabled && (
          <div className="order-first overflow-hidden rounded-xl border bg-card">
            <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
              <div>
                <h3 className="text-sm font-semibold">
                  {w("装机目标", "Installation targets")} ·{" "}
                  {scenario.planning_handoff?.target_count ??
                    current.ids.length}
                </h3>
              </div>
              {current.ids.length > 0 && (
                <Badge variant="secondary">
                  {t("provisionUI.selected", { count: current.ids.length })}
                </Badge>
              )}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-2">
              <TargetFilters
                search={search}
                kind={kind}
                onSearch={(v) => {
                  setSearch(v);
                  setAssetCursor(undefined);
                }}
                onKind={(v) => {
                  setKind(v);
                  setAssetCursor(undefined);
                }}
              />
              {canEdit && profiles.length > 0 && (
                <div className="flex items-center gap-2">
                  <select
                    className="h-8 rounded border bg-background px-2 text-sm"
                    aria-label={w("组装机配置", "Group profile")}
                    value={bulkProfile}
                    onChange={(e) => setBulkProfile(e.target.value)}
                  >
                    <option value="">
                      {w("选择装机配置", "Choose a profile")}
                    </option>
                    {profiles.map((p) => (
                      <option key={p.revision_id} value={p.revision_id}>
                        {p.name}
                      </option>
                    ))}
                  </select>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={
                      busy ||
                      !bulkProfile ||
                      !devices.some(
                        (d) =>
                          !targetEligibility(
                            d.asset,
                            profiles.find((p) => p.revision_id === bulkProfile),
                          ),
                      )
                    }
                    onClick={() => {
                      const cfg = profiles.find(
                        (p) => p.revision_id === bulkProfile,
                      )!;
                      const compatible = devices.filter(
                        (d) => !targetEligibility(d.asset, cfg),
                      );
                      const overrides = { ...current.overrides };
                      for (const { asset } of compatible)
                        overrides[asset.asset_id] = {
                          ...overrides[asset.asset_id],
                          profile_revision_id: cfg.revision_id,
                        };
                      edit({
                        profile: current.profile || cfg.revision_id,
                        ids: [
                          ...new Set([
                            ...current.ids,
                            ...compatible.map((d) => d.asset.asset_id),
                          ]),
                        ],
                        overrides,
                      });
                    }}
                  >
                    {w(
                      "应用至本页兼容设备",
                      "Apply to compatible devices on this page",
                    )}
                  </Button>
                </div>
              )}
            </div>
            {editing && current.ids.includes(editing.id) && (
              <div
                id="provision-install-inputs"
                className="grid gap-3 border-b bg-muted/25 p-4 sm:grid-cols-2"
              >
                <div className="flex items-center justify-between gap-2 sm:col-span-2">
                  <h4 className="text-sm font-semibold">{editing.label}</h4>
                  <Button
                    variant="ghost"
                    size="sm"
                    type="button"
                    onClick={() => setEditing(undefined)}
                  >
                    {w("收起", "Close")}
                  </Button>
                </div>
                <div className="space-y-2 border-b pb-3 text-sm sm:col-span-2">
                  <ErrorNotice error={networkPaths.error} />
                  {networkPaths.isPending ? (
                    <p className="text-muted-foreground">
                      {w("读取规划接线…", "Loading planned connections…")}
                    </p>
                  ) : !installationPaths.length &&
                    !networkPaths.hasNextPage &&
                    !networkPaths.error ? (
                    <p className="text-muted-foreground">
                      {w(
                        "本快照暂无规划带内或带外接线",
                        "No planned in-band or out-of-band connections in this snapshot",
                      )}
                    </p>
                  ) : null}
                  {installationPaths.map((link) => (
                    <div
                      key={link.id}
                      className="grid gap-1 sm:grid-cols-[8rem_minmax(0,1fr)]"
                    >
                      <span className="text-muted-foreground">
                        {link.label}
                        {link.plannedBond && " · Bond"}
                      </span>
                      <span className="break-words font-mono text-xs">
                        {link.local} → {link.peer && link.peer + " / "}
                        {link.port}
                      </span>
                    </div>
                  ))}
                  {networkPaths.hasNextPage && (
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={networkPaths.isFetchingNextPage}
                      onClick={() => void networkPaths.fetchNextPage()}
                    >
                      {w("加载更多端接", "Load more connections")}
                    </Button>
                  )}
                </div>
                {isNetworkBoot && (
                  <div className="space-y-1">
                    <Label htmlFor="provision-boot-mac">
                      {w("实际启动网口 MAC", "Actual boot-port MAC")}
                    </Label>
                    <Input
                      id="provision-boot-mac"
                      className="font-mono"
                      disabled={busy}
                      value={current.overrides[editing.id]?.boot_mac ?? ""}
                      aria-invalid={
                        !!current.overrides[editing.id]?.boot_mac &&
                        !isBootMAC(
                          normalizeBootMAC(
                            current.overrides[editing.id]?.boot_mac ?? "",
                          ),
                        )
                      }
                      onChange={(event) =>
                        editBootField(
                          editing.id,
                          "boot_mac",
                          event.target.value,
                        )
                      }
                    />
                  </div>
                )}
                <div className="space-y-1">
                  <Label htmlFor="provision-target-disk">
                    {w("适用目标盘", "Applicable target disk")}
                  </Label>
                  <Input
                    id="provision-target-disk"
                    className="font-mono"
                    disabled={busy}
                    placeholder={w(
                      "沿用已选装机配置",
                      "Use the selected profile’s disk",
                    )}
                    value={current.overrides[editing.id]?.target_disk ?? ""}
                    onChange={(event) =>
                      editBootField(
                        editing.id,
                        "target_disk",
                        event.target.value,
                      )
                    }
                  />
                </div>
              </div>
            )}
            <ErrorNotice error={assets.error} retry={() => assets.refetch()} />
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
                          (matches.some((a) => current.ids.includes(a.asset_id))
                            ? "indeterminate"
                            : false)
                        }
                        aria-label={tr("selectPage")}
                        disabled={!canEdit || busy || !matches.length}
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
                  {devices.map(({ asset: a, reason, profile }) => (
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
                            !canEdit ||
                            !chosen ||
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
                        {a.asset_type === "compute_tray" &&
                          a.parent_asset_id && (
                            <Button
                              variant="link"
                              size="sm"
                              className="block h-auto p-0"
                              onClick={() => {
                                setSearch(a.parent_asset_id!);
                                setAssetCursor(undefined);
                              }}
                            >
                              {w("同柜托盘", "Trays in this rack")}
                            </Button>
                          )}
                        {a.source_details?.rack_name && (
                          <span className="block text-xs text-muted-foreground">
                            {a.source_details?.rack_name}
                          </span>
                        )}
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
                          <Button asChild variant="link" className="h-auto p-0">
                            <Link
                              to={`/provision/hardware/${a.asset_id}?tab=inventory`}
                            >
                              {tr("storageManagementLink")}
                            </Link>
                          </Button>
                        ) : (
                          <>
                            {reason ? tr(reason) : profile?.name}
                            <div className="text-xs">
                              {[
                                profile?.architecture,
                                current.overrides[a.asset_id]?.boot_mac,
                                current.overrides[a.asset_id]?.target_disk ||
                                  profile?.target_disk,
                              ]
                                .filter(Boolean)
                                .join(" · ")}
                            </div>
                            {canEdit &&
                              !reason &&
                              current.ids.includes(a.asset_id) && (
                                <Button
                                  variant="link"
                                  type="button"
                                  size="sm"
                                  className="ml-2 h-auto p-0"
                                  onClick={() =>
                                    locateInput(a.asset_id, a.display_name)
                                  }
                                >
                                  {w("启动参数", "Boot inputs")}
                                </Button>
                              )}
                          </>
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                  {!devices.length && (
                    <TableRow>
                      <TableCell colSpan={5} className="text-muted-foreground">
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
                    onClick={() => setAssetCursor(assets.data!.next_cursor!)}
                  >
                    {t("provisionUI.nextPage")}
                  </Button>
                )}
              </div>
            )}
          </div>
        )}
        {canEdit && profiles.length > 0 && (
          <div className="flex flex-wrap items-center justify-between gap-3">
            <p className="text-sm text-muted-foreground">
              {inputGaps.length > 0
                ? w(
                    `发布前先补 ${inputGaps.length} 项 · `,
                    `${inputGaps.length} prerequisites · `,
                  ) + inputGaps.join(" · ")
                : edited
                  ? tr("modification")
                  : ""}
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
              {edited
                ? w("保存并检查装机输入", "Save and check installation inputs")
                : tr("checkInput")}
            </Button>
          </div>
        )}
      </>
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
            <ul
              aria-label={w("发布缺项", "Items blocking publication")}
              className="mt-3 space-y-2 text-sm text-muted-foreground"
            >
              <li className="font-medium text-foreground">
                {w(
                  `${readiness.data.blocking_count} 项需处理`,
                  `${readiness.data.blocking_count} items to resolve`,
                )}
              </li>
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
                  const name =
                    devices.find(
                      ({ asset }) => asset.asset_id === item.entity_ref,
                    )?.asset.display_name ??
                    (current.ids.includes(item.entity_ref)
                      ? item.entity_ref
                      : undefined);
                  const bootField =
                    item.field_path === "target_disk" ||
                    item.field_path === "boot_mac";
                  const focusFields: Record<string, string> = {
                    project_profile_revision_id: "provision-input-profile",
                    model_revision_id: "provision-input-profile",
                    network_dependency_release_ids: "provision-network-release",
                    boot_network: "provision-network-release",
                  };
                  const focusId = focusFields[item.field_path];
                  const bootMessages: Record<string, string> = {
                    PROVISION_BOOT_PATH_NOT_IN_RELEASE: w(
                      "所选网络输入未覆盖本设备的启动端接",
                      "The selected network input does not cover this target’s boot link",
                    ),
                    PROVISION_BOOT_PORT_NOT_DELIVERED: w(
                      "启动链路的交换机端口尚未交付",
                      "The switch port on this target’s boot link has not been delivered",
                    ),
                    PROVISION_TARGET_DISK_REQUIRED: w(
                      "缺少适用目标盘",
                      "Applicable target disk is missing",
                    ),
                    PROVISION_BOOT_MAC_DUPLICATE: w(
                      "启动 MAC 被多个目标使用",
                      "Boot MAC is assigned to multiple targets",
                    ),
                    PROVISION_BOOT_ARTIFACT_REQUIRED: w(
                      "所选配置缺镜像、引导脚本或 SHA-256 摘要",
                      "Selected profile is missing an image, boot script, or SHA-256 digest",
                    ),
                  };
                  return (
                    <li key={item.result_id}>
                      {name ? name + " · " : ""}
                      {bootMessages[item.rule_id] ??
                        (keys[item.rule_id]
                          ? tr(keys[item.rule_id])
                          : item.message)}
                      {canEdit &&
                        bootField &&
                        current.ids.includes(item.entity_ref) && (
                          <Button
                            variant="link"
                            type="button"
                            size="sm"
                            className="ml-2 h-auto p-0"
                            onClick={() =>
                              locateInput(
                                item.entity_ref,
                                name ?? item.entity_ref,
                              )
                            }
                          >
                            {w("补齐此设备", "Complete this device")}
                          </Button>
                        )}
                      {canEdit && focusId && (
                        <Button
                          variant="link"
                          type="button"
                          size="sm"
                          className="ml-2 h-auto p-0"
                          onClick={() =>
                            document.getElementById(focusId)?.focus()
                          }
                        >
                          {w("修改所选配置", "Edit selection")}
                        </Button>
                      )}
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
