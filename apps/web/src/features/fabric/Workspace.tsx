import { PreparationReviewButton } from "./Preparation";
import {
  DeviceWorkbench,
  emptyDeviceFilters,
  type DeviceFilters,
} from "./DeviceWorkbench";
import { Delivery } from "./Delivery";
import { Configuration } from "./Configuration";
import { ZTP } from "./ZTP";
import { ImplementationTasks } from "./Implementation";
import "./i18n";
import { useState, useEffect } from "react";
import {
  fabricSection,
  fabricDestination,
  type FabricSection,
} from "./navigation";
import {
  useQuery,
  useMutation,
  useQueryClient,
  useInfiniteQuery,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  Network,
  ArrowRight,
  Layers3,
  RefreshCw,
  Check,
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
import { ErrorNotice, DateValue } from "../admin/common";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectItem,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Label } from "@keel/ui/components/label";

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
  const { t } = useTranslation();
  const can = useFabricCan();
  const { session } = useSession();
  const project = projectFromURL()!;
  const [params] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  const section = fabricSection(location.pathname, params);
  useEffect(() => {
    const destination = fabricDestination(section, params);
    if (location.pathname + location.search !== destination)
      navigate(destination, { replace: true });
  }, [section, params, location.pathname, location.search, navigate]);
  const deployment = params.get("deployment_id") || undefined;
  const [inputOpen, setInputOpen] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);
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
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
            <Network className="size-4" />
            Fabric
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t("fabricUI." + section)}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("fabricUI.subtitle")}
          </p>
        </div>
        <div className="flex gap-2">
          {workspace.data && (
            <>
              {section === "devices" && (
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
          {can("fabric.blueprint.write") && (
            <Button
              variant={workspace.data ? "outline" : "default"}
              onClick={() => setInputOpen(true)}
            >
              <Layers3 className="size-4" />
              {t(workspace.data ? "fabricUI.changeInput" : "fabricUI.input")}
            </Button>
          )}
        </div>
      </header>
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
          {can("fabric.blueprint.write") && (
            <Button className="mt-6" onClick={() => setInputOpen(true)}>
              {t("fabricUI.chooseInput")}
              <ArrowRight className="size-4" />
            </Button>
          )}
        </div>
      )}
      <Sheet open={inputOpen} onOpenChange={setInputOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>{t("fabricUI.confirmInput")}</SheetTitle>
            <SheetDescription>
              {t("fabricUI.confirmInputHint")}
            </SheetDescription>
          </SheetHeader>
          <div className="px-6 pb-6">
            <InputAcceptance
              current={workspace.data}
              queryKey={key}
              done={() => {
                setInputOpen(false);
                setSelected([]);
              }}
            />
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
function InputAcceptance({
  current,
  queryKey,
  done,
}: {
  current?: Workspace;
  queryKey: unknown[];
  done: () => void;
}) {
  const { t } = useTranslation();
  const canPublish = useFabricCan()("kickoff.release.publish");
  const cache = useQueryClient();
  const project = projectFromURL()!;
  const [params] = useSearchParams();
  const deployment = params.get("deployment_id") || undefined;
  const [revision, setRevision] = useState("");
  const [release, setRelease] = useState("");
  const releases = useInfiniteQuery({
    queryKey: [...queryKey, "network-releases"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          params: {
            path: { scenarioKey: "fabric" },
            query: {
              project_id: project,
              deployment_id: deployment,
              limit: 50,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const snapshots = useInfiniteQuery({
    enabled: canPublish,
    queryKey: [...queryKey, "snapshots"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/revisions", {
          signal,
          params: {
            query: {
              project_id: project,
              deployment_id: deployment,
              limit: 50,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const options =
    releases.data?.pages
      .flatMap((p) => p.items)
      .filter(
        (r): r is S["network_input"] => r.release_type === "network_input",
      ) || [];
  const accept = useMutation({
    mutationFn: async () => {
      let chosen = options.find((r) => r.release_id === release);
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
              cmdb_revision_id: revision,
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
              cmdb_revision_id: revision,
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
      <div className="space-y-2">
        <Label>{t("fabricUI.input")}</Label>
        <Select
          value={release || "snapshot"}
          onValueChange={(v) => {
            setRelease(v === "snapshot" ? "" : v);
            setRevision("");
          }}
        >
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem disabled={!canPublish} value="snapshot">
              {t("fabricUI.chooseInput")}
            </SelectItem>
            {options.map((r) => (
              <SelectItem value={r.release_id} key={r.release_id}>
                {new Date(r.created_at).toLocaleString()} ·{" "}
                {r.cmdb_revision_id.slice(0, 8)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {releases.hasNextPage && (
          <Button
            variant="ghost"
            disabled={releases.isFetchingNextPage}
            onClick={() => releases.fetchNextPage()}
          >
            {t("fabricUI.next")}
          </Button>
        )}
      </div>
      {!release && canPublish && (
        <div className="space-y-3">
          <Label>{t("fabricUI.snapshot")}</Label>
          {snapshots.isPending ? (
            <Skeleton className="h-32" />
          ) : (
            <div className="max-h-96 space-y-2 overflow-auto">
              {snapshots.data?.pages
                .flatMap((p) => p.items)
                .map((s) => (
                  <button
                    type="button"
                    key={s.cmdb_revision.revision_id}
                    onClick={() => setRevision(s.cmdb_revision.revision_id)}
                    className={`flex w-full items-center justify-between rounded-lg border p-3 text-left text-sm transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${revision === s.cmdb_revision.revision_id ? "border-primary bg-primary/5" : ""}`}
                  >
                    <span>
                      <DateValue value={s.cmdb_revision.created_at} />
                      <span className="mt-1 block font-mono text-xs text-muted-foreground">
                        {s.cmdb_revision.revision_id.slice(0, 8)}
                      </span>
                    </span>
                    {revision === s.cmdb_revision.revision_id ? (
                      <Check className="size-4 text-primary" />
                    ) : (
                      <Layers3 className="size-4 text-muted-foreground" />
                    )}
                  </button>
                ))}
              {snapshots.data?.pages.every((p) => p.items.length === 0) && (
                <p className="py-6 text-sm text-muted-foreground">
                  {t("fabricUI.noSnapshots")}
                </p>
              )}
            </div>
          )}
          {snapshots.hasNextPage && (
            <Button
              variant="outline"
              disabled={snapshots.isFetchingNextPage}
              onClick={() => snapshots.fetchNextPage()}
            >
              {t("fabricUI.next")}
            </Button>
          )}
        </div>
      )}
      {!canPublish && !release && (
        <p className="text-sm text-muted-foreground">
          {t("fabricUI.publishedInputOnly")}
        </p>
      )}
      {snapshots.error && <ErrorNotice error={snapshots.error} />}{" "}
      {releases.error && <ErrorNotice error={releases.error} />}{" "}
      {accept.error && <ErrorNotice error={accept.error} />}
      <Button
        className="w-full"
        disabled={accept.isPending || (!release && (!revision || !canPublish))}
        onClick={() => accept.mutate()}
      >
        {accept.isPending ? (
          <Loader2 className="size-4 animate-spin" />
        ) : (
          <ArrowRight className="size-4" />
        )}
        {t(release ? "fabricUI.confirmInput" : "fabricUI.publish")}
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
  const [cursors, setCursors] = useState<(string | undefined)[]>([undefined]);
  const cursor = cursors[cursors.length - 1];
  const [deviceFilters, setDeviceFilters] =
    useState<DeviceFilters>(emptyDeviceFilters);
  const devices = useQuery({
    queryKey: [
      ...queryKey,
      workspace.revision,
      "devices",
      deviceFilters,
      cursor,
    ],
    refetchInterval: section === "devices" ? 10000 : false,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: {
            query: {
              ...deviceFilters,
              stage: deviceFilters.stage || undefined,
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
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-card px-4 py-3">
        <div className="flex items-center gap-3 text-sm">
          <span className="rounded-md bg-primary/10 p-2 text-primary">
            <Layers3 className="size-4" />
          </span>
          <span>
            {t("fabricUI.fixed")}
            <span className="ml-2 font-mono text-xs text-muted-foreground">
              {workspace.cmdb_revision_id.slice(0, 8)}
            </span>
          </span>
          <Badge variant="outline">{t("fabricUI.planningInput")}</Badge>
          <span className="text-xs text-muted-foreground">
            Plan r{plan.data?.revision || 0}
          </span>
        </div>
        <div className="flex items-center gap-4 text-sm">
          {data?.total !== undefined && (
            <span>
              <strong className="tabular-nums">{data.total}</strong>{" "}
              <span className="text-muted-foreground">
                {t("fabricUI.count")}
              </span>
            </span>
          )}
          <Link
            to={fabricDestination("architecture", params)}
            className="inline-flex items-center gap-1 text-primary hover:underline"
          >
            {t("fabricUI.viewTopology")}
            <ArrowRight className="size-3" />
          </Link>
        </div>
      </div>
      {section === "configuration" && (
        <div className="mt-4 space-y-4">
          <Delivery
            workspace={workspace}
            planRevision={plan.data?.revision || 0}
            selected={selected}
            queryKey={queryKey}
          />

          <Configuration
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
            queryKey={queryKey}
          />
        </div>
      )}
      {section === "devices" && (
        <DeviceWorkbench
          workspace={workspace}
          plan={plan.data}
          data={data}
          loading={devices.isPending}
          error={devices.error}
          retry={() => {
            if (cursors.length > 1) setCursors([undefined]);
            else void devices.refetch();
          }}
          filters={deviceFilters}
          filter={(v) => {
            setDeviceFilters(v);
            setCursors([undefined]);
          }}
          selected={selected}
          select={selectWithNames}
          previous={() => setCursors((v) => v.slice(0, -1))}
          next={() => setCursors((v) => [...v, data?.next_cursor || undefined])}
          canPrevious={cursors.length > 1}
          busy={devices.isFetching}
          queryKey={queryKey}
        />
      )}
      {section === "devices" && (
        <details
          className="rounded-xl border bg-card"
          open={params.get("task") ? true : undefined}
        >
          <summary className="cursor-pointer p-4 text-sm font-medium">
            {t("fabricUI.implementationActions")}
          </summary>
          <div className="p-4 pt-0">
            <ImplementationTasks
              planRevision={plan.data?.revision || 0}
              workspace={workspace}
              selected={selected}
              devices={namedDevices}
              queryKey={queryKey}
            ></ImplementationTasks>
          </div>
        </details>
      )}
      {section === "plan" && (
        <div className="space-y-4">
          <div className="rounded-xl border bg-card p-4 text-sm">
            <h2 className="font-semibold">{t("fabricUI.inheritedPlan")}</h2>
            <p className="mt-2 text-muted-foreground">
              {t("fabricUI.inheritedPlanHint")}
            </p>
            <p className="mt-3">
              {t("fabricUI.ipPlanVersion")}：
              {workspace.ip_plan_revision_id ? (
                <span className="font-mono text-xs">
                  {workspace.ip_plan_revision_id}
                </span>
              ) : (
                t("fabricUI.ipPlanNotBound")
              )}
            </p>
          </div>
          <DeviceWorkbench
            planning
            workspace={workspace}
            plan={plan.data}
            data={data}
            loading={devices.isPending}
            error={devices.error}
            retry={() => {
              if (cursors.length > 1) setCursors([undefined]);
              else void devices.refetch();
            }}
            filters={deviceFilters}
            filter={(v) => {
              setDeviceFilters(v);
              setCursors([undefined]);
            }}
            selected={selected}
            select={selectWithNames}
            previous={() => setCursors((v) => v.slice(0, -1))}
            next={() =>
              setCursors((v) => [...v, data?.next_cursor || undefined])
            }
            canPrevious={cursors.length > 1}
            busy={devices.isFetching}
            queryKey={queryKey}
          />
        </div>
      )}
    </div>
  );
}
