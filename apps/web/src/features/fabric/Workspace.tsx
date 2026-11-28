import { DeviceImplementationDetail } from "./DeviceImplementationDetail";
import { WorkbenchNavigation } from "./WorkbenchNavigation";
import { TaskRecords } from "./TaskRecords";
import { NetworkPlan } from "./NetworkPlan";
import { PreparationReviewButton } from "./Preparation";
import {
  DeviceWorkbench,
  emptyDeviceFilters,
  type DeviceFilters,
} from "./DeviceWorkbench";
import { ConfigurationWorkbench as Configuration } from "./ConfigurationWorkbench";
import { ZTP } from "./ZTP";
import { ImplementationTasks } from "./Implementation";
import "./i18n";
import { useState, useEffect } from "react";
import {
  fabricSection,
  fabricDestination,
  fabricCanonicalLocation,
  type FabricSection,
} from "./navigation";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  Network,
  ArrowRight,
  Layers3,
  RefreshCw,
  Loader2,
  GitBranch,
} from "lucide-react";
import { api, unwrap, APIError, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Link,
  projectFromURL,
  useSearchParams,
  useLocation,
  useNavigate,
  Navigate,
} from "@/routing";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { useKickoffMode } from "../kickoff/mode";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";

type S = components["schemas"];
type Workspace = S["FabricWorkspace"];
function useFabricCan() {
  const context = useEngineering();
  return (permission: string) =>
    !!context.data?.permissions.includes(permission);
}
export function FabricWorkspace() {
  const [params] = useSearchParams();
  return (
    <ProjectWorkspace
      key={`${projectFromURL()}:${params.get("deployment_id") || ""}`}
    />
  );
}
function ProjectWorkspace() {
  const engineering = useEngineering();
  const kickoff = useKickoffMode();
  const { t } = useTranslation();
  const can = useFabricCan();
  const { session } = useSession();
  const project = projectFromURL()!;
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const section = fabricSection(location.pathname, params);
  useEffect(() => {
    const destination = fabricCanonicalLocation(location.pathname, params);
    if (location.pathname + location.search !== destination)
      navigate(destination, { replace: true });
  }, [section, params, location.pathname, location.search, navigate]);
  const deployment = params.get("deployment_id") || undefined;
  const preparationQuery = new URLSearchParams({ scenario: "fabric" });
  if (deployment) preparationQuery.set("deployment_id", deployment);
  const interactive = kickoff.query.data?.mode === "interactive_engineering";
  if (interactive) preparationQuery.set("step", "scenarios");
  const networkPreparation = `/kickoff/${interactive ? "interactive" : "scenarios"}?${preparationQuery}`;
  const preparedRevision = params.get("input_revision") || undefined;
  const closeInput = () => {
    const next = new URLSearchParams(params);
    next.delete("input_revision");
    setParams(next, { replace: true });
  };
  const selectionKey = `fabric-selection:${session?.user.user_id}:${project}:${deployment || ""}`;
  const [selected, setSelected] = useState<string[]>(() => {
    try {
      return JSON.parse(sessionStorage.getItem(selectionKey) || "[]");
    } catch {
      return [];
    }
  });
  useEffect(() => {
    sessionStorage.setItem(selectionKey, JSON.stringify(selected));
  }, [selectionKey, selected]);
  const key = [
    "fabric",
    session?.user.user_id,
    project,
    deployment,
    engineering.data?.permissions.join("|"),
  ];
  const workspace = useQuery({
    queryKey: [...key, "workspace"],
    queryFn: ({ signal }) =>
      api.GET("/fabric/workspace", { signal }).then(unwrap),
    retry: false,
    enabled: can("fabric.read"),
  });
  const error = workspace.error;
  if (!can("fabric.read")) return <p role="alert">{t("p1.notAllowed")}</p>;
  if (workspace.isPending) return <Skeleton className="h-96" />;
  const notAccepted =
    error instanceof APIError && error.code === "FABRIC_INPUT_NOT_ACCEPTED";
  if (error && !notAccepted)
    return <ErrorNotice error={error} retry={() => workspace.refetch()} />;
  if (
    section === "architecture" &&
    location.pathname === "/fabric/architecture" &&
    workspace.data
  ) {
    const query = new URLSearchParams();
    query.set("revision", workspace.data.cmdb_revision_id);
    if (deployment) query.set("deployment_id", deployment);
    query.set(
      "return_to",
      `/projects/${project}${fabricDestination("devices", params)}`,
    );
    return (
      <Navigate to={`/projects/${project}/topology/fabric?${query}`} replace />
    );
  }
  return (
    <div className="space-y-5">
      {!location.pathname.startsWith("/fabric/devices/") && (
        <header className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
              <Network className="size-4" />
              Fabric
            </div>
            <h1 className="text-2xl font-semibold tracking-tight">
              {t(
                "fabricUI." +
                  (section === "plan" || section === "configuration"
                    ? "workbench"
                    : section),
              )}
            </h1>
          </div>
          <div className="flex gap-2">
            {workspace.data && (
              <>
                {section === "devices" &&
                  !location.pathname.startsWith("/fabric/devices/") && (
                    <PreparationReviewButton
                      workspace={workspace.data}
                      queryKey={key}
                    />
                  )}
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t("fabricUI.reload")}
                  onClick={() => workspace.refetch()}
                >
                  <RefreshCw className="size-4" />
                </Button>
              </>
            )}
            {workspace.data &&
              can("fabric.blueprint.write") &&
              can("kickoff.import.read") && (
                <Button variant="outline" asChild>
                  <Link to={networkPreparation}>
                    <Layers3 className="size-4" />
                    {t("fabricUI.changeInput")}
                  </Link>
                </Button>
              )}
          </div>
        </header>
      )}
      {workspace.data ? (
        <Workbench
          key={`${project}:${workspace.data.revision}`}
          workspace={workspace.data}
          section={section}
          selected={selected}
          select={setSelected}
          queryKey={key}
          params={params}
        />
      ) : (
        <div className="flex min-h-80 flex-col items-center justify-center rounded-xl border bg-card px-8 text-center">
          <div className="mb-5 rounded-xl border bg-muted/40 p-4">
            <GitBranch className="size-7 text-primary" />
          </div>
          <h2 className="text-lg font-semibold">{t("fabricUI.empty")}</h2>
          <p className="mt-2 max-w-xl text-sm leading-6 text-muted-foreground">
            {t("fabricUI.emptyHint")}
          </p>
          {can("kickoff.import.read") && (
            <Button className="mt-6" asChild>
              <Link to={networkPreparation}>
                {t("fabricUI.networkPreparation")}
                <ArrowRight className="size-4" />
              </Link>
            </Button>
          )}
        </div>
      )}
      {preparedRevision && can("fabric.blueprint.write") && (
        <Sheet
          open
          onOpenChange={(open) => {
            if (!open) closeInput();
          }}
        >
          <SheetContent className="overflow-y-auto sm:max-w-xl">
            <SheetHeader>
              <SheetTitle>{t("fabricUI.confirmInput")}</SheetTitle>
              <SheetDescription>
                {t("fabricUI.confirmInputHint")}
              </SheetDescription>
            </SheetHeader>
            <div className="px-6 pb-6">
              <InputAcceptance
                key={preparedRevision}
                current={workspace.data}
                preparedRevision={preparedRevision}
                queryKey={key}
                done={() => {
                  closeInput();
                  setSelected([]);
                }}
              />
            </div>
          </SheetContent>
        </Sheet>
      )}
    </div>
  );
}
function InputAcceptance({
  current,
  preparedRevision,
  queryKey,
  done,
}: {
  current?: Workspace;
  preparedRevision: string;
  queryKey: unknown[];
  done: () => void;
}) {
  const { t } = useTranslation();
  const canPublish = useFabricCan()("kickoff.release.publish");
  const cache = useQueryClient();
  const project = projectFromURL()!;
  const [params] = useSearchParams();
  const deployment = params.get("deployment_id") || undefined;
  const release = useQuery({
    queryKey: [...queryKey, "network-release", preparedRevision],
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          params: {
            path: { scenarioKey: "fabric" },
            query: {
              project_id: project,
              deployment_id: deployment,
              cmdb_revision_id: preparedRevision,
              limit: 1,
            },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const matched = release.data?.items.find(
    (item): item is S["network_input"] =>
      item.release_type === "network_input" &&
      item.cmdb_revision_id === preparedRevision,
  );
  const accept = useMutation({
    mutationFn: async () => {
      let chosen = matched;
      if (!chosen) {
        const draft = unwrap(
          await api.GET("/kickoff/scenarios/{scenarioKey}", {
            params: {
              path: { scenarioKey: "fabric" },
              query: { project_id: project, deployment_id: deployment },
            },
          }),
        );
        const check = unwrap(
          await api.POST("/kickoff/scenarios/{scenarioKey}/validate", {
            params: {
              path: { scenarioKey: "fabric" },
              query: { project_id: project, deployment_id: deployment },
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": crypto.randomUUID(),
              },
            },
            body: {
              expected_revision: draft.revision,
              cmdb_revision_id: preparedRevision,
            },
          }),
        );
        const published = unwrap(
          await api.POST("/kickoff/scenarios/{scenarioKey}/releases", {
            params: {
              path: { scenarioKey: "fabric" },
              query: { project_id: project, deployment_id: deployment },
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": crypto.randomUUID(),
              },
            },
            body: {
              expected_revision: draft.revision,
              readiness_id: check.readiness_id,
              scenario_revision_id: check.scenario_revision_id,
              cmdb_revision_id: preparedRevision,
              ip_plan_revision_id: null,
              acknowledged_warning_ids: [],
              reason: "Accept confirmed engineering inputs for Fabric",
            },
          }),
        );
        if (published.release_type !== "network_input")
          throw new Error("Unexpected release type");
        chosen = published;
      }
      return unwrap(
        await api.PUT("/fabric/workspace", {
          body: {
            kickoff_release_id: chosen.release_id,
            cmdb_revision_id: chosen.cmdb_revision_id,
            ip_plan_revision_id: chosen.payload.ip_plan_revision_id,
            expected_revision: current?.revision || 0,
          },
        }),
      );
    },
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["fabric"] });
      toast.success(t("fabricUI.ready"));
      done();
    },
  });
  return (
    <div className="space-y-5">
      <div className="flex items-center gap-3 rounded-lg border bg-muted/30 p-4 text-sm font-medium">
        <Layers3 className="size-4 text-primary" />
        {t("fabricUI.preparedInput")}
      </div>
      {release.isSuccess && !canPublish && !matched && (
        <p className="text-sm text-muted-foreground">
          {t("fabricUI.publishedInputOnly")}
        </p>
      )}
      <ErrorNotice error={release.error} retry={() => void release.refetch()} />
      {accept.error && <ErrorNotice error={accept.error} />}
      <Button
        className="w-full"
        disabled={
          accept.isPending || !release.isSuccess || (!matched && !canPublish)
        }
        onClick={() => accept.mutate()}
      >
        {accept.isPending ? (
          <Loader2 className="size-4 animate-spin" />
        ) : (
          <ArrowRight className="size-4" />
        )}
        {t(matched ? "fabricUI.confirmInput" : "fabricUI.publish")}
      </Button>
    </div>
  );
}
function Workbench({
  section,
  workspace,
  selected,
  select,
  queryKey,
  params,
}: {
  section: FabricSection;
  workspace: Workspace;
  selected: string[];
  select: (ids: string[]) => void;
  queryKey: unknown[];
  params: URLSearchParams;
}) {
  const { t } = useTranslation();
  const location = useLocation();
  const detailId = location.pathname.startsWith("/fabric/devices/")
    ? decodeURIComponent(location.pathname.split("/")[3])
    : null;
  const [operationsOpen, setOperationsOpen] = useState(!!params.get("task"));
  const discoveryAsset = section === "plan" ? params.get("discover") : null;
  useEffect(() => {
    if (discoveryAsset)
      document
        .getElementById("fabric-discovery")
        ?.scrollIntoView({ block: "start" });
  }, [discoveryAsset]);
  const [, setParams] = useSearchParams();
  const stage = params.get("devices_stage");
  const order = params.get("devices_name_order");
  const deviceFilters: DeviceFilters = {
    ...emptyDeviceFilters,
    q: params.get("devices_q") || "",
    rack: params.get("devices_rack") || "",
    plane_id: params.get("devices_plane_id") || "",
    role: params.get("devices_role") || "",
    tier: params.get("devices_tier") || "",
    group_id: params.get("devices_group_id") || "",
    stage:
      stage === "planning" ||
      stage === "network_implementing" ||
      stage === "network_complete"
        ? stage
        : "",
    name_order: order === "asc" || order === "desc" ? order : "",
  };
  const filterKey = JSON.stringify(deviceFilters);
  const [pagination, setPagination] = useState<{
    scope: string;
    cursors: (string | undefined)[];
  }>({ scope: filterKey, cursors: [undefined] });
  const cursors =
    pagination.scope === filterKey ? pagination.cursors : [undefined];
  const cursor = cursors[cursors.length - 1];
  const setCursors = (
    update: (current: (string | undefined)[]) => (string | undefined)[],
  ) =>
    setPagination((previous) => ({
      scope: filterKey,
      cursors: update(
        previous.scope === filterKey ? previous.cursors : [undefined],
      ),
    }));
  const updateDeviceFilters = (filters: DeviceFilters) =>
    setParams((old) => {
      const next = new URLSearchParams(old);
      for (const [key, value] of Object.entries(filters)) {
        if (value) next.set(`devices_${key}`, value);
        else next.delete(`devices_${key}`);
      }
      return next;
    });
  const devices = useQuery({
    enabled:
      !detailId &&
      (section === "devices" ||
        section === "ztp" ||
        (section === "plan" && (operationsOpen || !!discoveryAsset))),
    queryKey: [
      ...queryKey,
      workspace.revision,
      "devices",
      discoveryAsset,
      deviceFilters,
      cursor,
    ],
    refetchInterval: section === "devices" ? 10000 : false,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: {
            query: discoveryAsset
              ? { asset_ids: discoveryAsset, limit: 1 }
              : {
                  ...deviceFilters,
                  stage: deviceFilters.stage || undefined,
                  name_order: deviceFilters.name_order || undefined,
                  cursor,
                  limit: 50,
                },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const plan = useQuery({
    queryKey: [...queryKey, "plan", workspace.revision],
    queryFn: ({ signal }) => api.GET("/fabric/plan", { signal }).then(unwrap),
    retry: false,
  });
  const data = devices.data;
  const [selectedRecords, setSelectedRecords] = useState<
    Record<string, components["schemas"]["CmdbAsset"]>
  >({});
  const namedDevices = [
    ...Object.values(selectedRecords).filter(
      (v) => !data?.items.some((x) => x.ci_id === v.ci_id),
    ),
    ...(data?.items || []),
  ];
  const selectWithNames = (ids: string[]) => {
    setSelectedRecords((previous) =>
      Object.fromEntries(
        ids.flatMap((id) => {
          const found = data?.items.find((d) => d.ci_id === id) || previous[id];
          return found ? [[id, found]] : [];
        }),
      ),
    );
    select(ids);
  };
  return (
    <div className="space-y-4">
      {!detailId && section !== "plan" && (
        <div className="flex flex-wrap items-center justify-between gap-3 text-xs text-muted-foreground">
          <span>
            {t("fabricUI.snapshot")} · {workspace.cmdb_revision_id.slice(0, 8)}{" "}
            · Plan r{plan.data?.revision || 0}
          </span>
        </div>
      )}
      {(section === "plan" || section === "configuration") && (
        <WorkbenchNavigation />
      )}
      {detailId &&
        (plan.isPending ? (
          <Skeleton className="h-96" />
        ) : plan.error ? (
          <ErrorNotice error={plan.error} retry={() => plan.refetch()} />
        ) : (
          <DeviceImplementationDetail
            key={detailId}
            id={detailId}
            workspace={workspace}
            plan={plan.data}
            queryKey={queryKey}
          />
        ))}
      {section === "tasks" && <TaskRecords queryKey={queryKey} />}
      {section === "configuration" && (
        <div className="mt-4 space-y-4">
          <Configuration
            plan={plan.data}
            planRevision={plan.data?.revision || 0}
            workspace={workspace}
            selected={selected}
            devices={namedDevices}
            queryKey={queryKey}
          />
        </div>
      )}
      {section === "ztp" && (
        <div className="mt-4">
          <ZTP
            workspace={workspace}
            selected={selected}
            devices={namedDevices}
            picker={{
              items: data?.items ?? [],
              query: deviceFilters.q ?? "",
              search: (q) => updateDeviceFilters({ ...deviceFilters, q }),
              select: selectWithNames,
              previous:
                cursors.length > 1
                  ? () => setCursors((v) => v.slice(0, -1))
                  : undefined,
              next: data?.next_cursor
                ? () => setCursors((v) => [...v, data.next_cursor || undefined])
                : undefined,
              busy: devices.isFetching,
              error: devices.error,
            }}
            queryKey={queryKey}
          />
        </div>
      )}
      {section === "devices" && !detailId && (
        <DeviceWorkbench
          workspace={workspace}
          plan={plan.data}
          data={data}
          loading={devices.isPending}
          error={devices.error}
          retry={() => {
            if (cursors.length > 1) setCursors(() => [undefined]);
            else void devices.refetch();
          }}
          filters={deviceFilters}
          filter={updateDeviceFilters}
          selected={selected}
          select={selectWithNames}
          previous={() => setCursors((v) => v.slice(0, -1))}
          next={() => setCursors((v) => [...v, data?.next_cursor || undefined])}
          canPrevious={cursors.length > 1}
          busy={devices.isFetching}
          queryKey={queryKey}
        />
      )}
      {section === "plan" &&
        (plan.isPending ? (
          <Skeleton className="h-64" />
        ) : plan.error ? (
          <ErrorNotice error={plan.error} retry={() => plan.refetch()} />
        ) : (
          <NetworkPlan
            key={`${workspace.revision}:${selected.join(",")}`}
            workspace={workspace}
            selected={selected}
            plan={plan.data}
            queryKey={queryKey}
          />
        ))}
      {((section === "devices" && params.get("task")) ||
        section === "plan") && (
        <details
          id="fabric-discovery"
          className="rounded-xl border bg-card"
          open={!!params.get("task") || !!discoveryAsset || operationsOpen}
          onToggle={(event) => {
            const open = event.currentTarget.open;
            setOperationsOpen(open);
            if (!open && discoveryAsset)
              setParams(
                (previous) => {
                  const next = new URLSearchParams(previous);
                  next.delete("discover");
                  return next;
                },
                { replace: true },
              );
          }}
        >
          <summary className="cursor-pointer p-4 text-sm font-medium">
            {t("fabricUI.discover")}
          </summary>
          <div className="p-4 pt-0">
            {(operationsOpen || params.get("task") || discoveryAsset) && (
              <ImplementationTasks
                key={discoveryAsset}
                compact
                planRevision={plan.data?.revision || 0}
                workspace={workspace}
                selected={discoveryAsset ? [discoveryAsset] : selected}
                devices={namedDevices}
                queryKey={queryKey}
              />
            )}
          </div>
        </details>
      )}
    </div>
  );
}
