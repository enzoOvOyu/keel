import { Delivery } from "./Delivery";
import { Configuration } from "./Configuration";
import { ZTP } from "./ZTP";
import { PlanTools } from "./PlanTools";
import { ImplementationTasks } from "./Implementation";
import { DeliveryBadge } from "../cmdb/DeliveryProgress";
import "./i18n";
import { useState } from "react";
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
  Plus,
  Sparkles,
  RefreshCw,
  Server,
  X,
  Check,
  Loader2,
  GitBranch,
} from "lucide-react";
import { api, unwrap, APIError, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, projectFromURL, useSearchParams } from "@/routing";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
import { ErrorNotice, CopyValue, DateValue } from "../admin/common";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import {
  Table,
  TableHeader,
  TableHead,
  TableRow,
  TableBody,
  TableCell,
} from "@keel/ui/components/table";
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
type Plane = S["FabricPlane"];
type Plan = S["FabricPlan"];
const purposes: Plane["purpose"][] = [
  "compute",
  "storage",
  "inband_management",
  "out_of_band_management",
  "provisioning",
  "tenant_access",
  "service",
  "monitoring",
  "cluster_interconnect",
  "other",
];
const technologies: Plane["technology"][] = [
  "ethernet",
  "infiniband",
  "nvlink",
  "proprietary",
  "other",
];
function Pick({
  value,
  onChange,
  values,
  label,
  disabled = false,
}: {
  value: string;
  onChange: (v: string) => void;
  values: readonly string[];
  label: string;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <Select
      disabled={disabled}
      value={value || undefined}
      onValueChange={onChange}
    >
      <SelectTrigger className="w-full" aria-label={label}>
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectContent>
        {values.map((v) => (
          <SelectItem key={v} value={v}>
            {t(`fabricUI.option.${v}`, { defaultValue: v })}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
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
  const [params, setParams] = useSearchParams();
  const deployment = params.get("deployment_id") || undefined;
  const [inputOpen, setInputOpen] = useState(false);
  const [aiOpen, setAIOpen] = useState(false);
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
  return (
    <div className="space-y-5">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
            <Network className="size-4" />
            Fabric
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t("fabricUI.title")}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("fabricUI.subtitle")}
          </p>
        </div>
        <div className="flex gap-2">
          {workspace.data && (
            <>
              <Button variant="outline" onClick={() => setAIOpen(true)}>
                <Sparkles className="size-4" />
                {t("fabricUI.ai")}
              </Button>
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
          selected={selected}
          select={setSelected}
          queryKey={key}
          params={params}
          setParams={setParams}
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
      {workspace.data && (
        <Sheet open={aiOpen} onOpenChange={setAIOpen}>
          <SheetContent className="overflow-y-auto sm:max-w-xl">
            <SheetHeader>
              <SheetTitle>
                <span className="flex items-center gap-2">
                  <Sparkles className="size-4 text-primary" />
                  {t("fabricUI.ai")}
                </span>
              </SheetTitle>
              <SheetDescription>{t("fabricUI.aiHint")}</SheetDescription>
            </SheetHeader>
            <div className="px-6 pb-6">
              <Assistant
                key={workspace.data.revision}
                workspace={workspace.data}
                selected={selected}
                queryKey={key}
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
  workspace,
  selected,
  select,
  queryKey,
  params,
  setParams,
}: {
  workspace: Workspace;
  selected: string[];
  select: (ids: string[]) => void;
  queryKey: unknown[];
  params: URLSearchParams;
  setParams: ReturnType<typeof useSearchParams>[1];
}) {
  const { t } = useTranslation();
  const [cursors, setCursors] = useState<(string | undefined)[]>([undefined]);
  const cursor = cursors[cursors.length - 1];
  const [draft, setDraft] = useState<Plan | null>(null);
  const can = useFabricCan();
  const devices = useQuery({
    queryKey: [
      ...queryKey,
      workspace.revision,
      "devices",
      workspace.kickoff_release_id,
      workspace.cmdb_revision_id,
      cursor,
    ],
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/projects/{projectId}/fabric-input", {
          signal,
          params: {
            path: { projectId: workspace.project_id },
            query: {
              deployment_id: workspace.deployment_id || undefined,
              kickoff_release_id: workspace.kickoff_release_id,
              cmdb_revision_id: workspace.cmdb_revision_id,
              ip_plan_revision_id: workspace.ip_plan_revision_id || undefined,
              section: "devices",
              limit: 50,
              cursor,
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
  const data = devices.data?.section === "devices" ? devices.data : undefined;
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
  const progress = useQuery({
    queryKey: [...queryKey, "device-progress", data?.items.map((a) => a.ci_id)],
    enabled: !!data?.items.length,
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/projects/{projectId}/delivery-progress", {
          signal,
          querySerializer: { array: { style: "form", explode: false } },
          params: {
            path: { projectId: workspace.project_id },
            query: {
              deployment_id: workspace.deployment_id || undefined,
              asset_ids: data?.items.map((a) => a.ci_id),
            },
          },
        })
        .then(unwrap),
    refetchInterval: 10000,
    retry: false,
  });
  const displayed = draft || plan.data;
  const save = useMutation({
    mutationFn: async () => {
      if (!displayed) throw new Error("No plan");
      return unwrap(
        await api.PUT("/fabric/plan", {
          body: {
            expected_revision: plan.data?.revision || 0,
            workspace_revision: workspace.revision,
            planes: displayed.planes,
            devices: displayed.devices,
            groups: displayed.groups,
            port_intents: displayed.port_intents,
            change_note: displayed.change_note,
          },
        }),
      );
    },
    onSuccess: async () => {
      setDraft(null);
      await plan.refetch();
      toast.success(t("fabricUI.saved"));
    },
  });
  const edit = (patch: Partial<Plan>) => {
    if (displayed) setDraft({ ...displayed, ...patch });
  };
  const [plane, setPlane] = useState("");
  const [role, setRole] = useState("");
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
            to={`/topology/fabric?cmdb_revision_id=${workspace.cmdb_revision_id}&kickoff_release_id=${workspace.kickoff_release_id}`}
            className="inline-flex items-center gap-1 text-primary hover:underline"
          >
            {t("fabricUI.viewTopology")}
            <ArrowRight className="size-3" />
          </Link>
        </div>
      </div>
      <Tabs
        value={
          ["plan", "ztp", "configuration"].includes(params.get("tab") || "")
            ? params.get("tab")!
            : "devices"
        }
        onValueChange={(tab) =>
          setParams(
            (p) => {
              p.set("tab", tab);
              return p;
            },
            { replace: true },
          )
        }
      >
        <TabsList>
          <TabsTrigger value="devices">{t("fabricUI.devices")}</TabsTrigger>
          <TabsTrigger value="plan">
            {t("fabricUI.plan")}
            {draft && (
              <span className="ml-2 size-1.5 rounded-full bg-primary" />
            )}
          </TabsTrigger>
          <TabsTrigger value="ztp">ZTP / Onboarding</TabsTrigger>
          <TabsTrigger value="configuration">
            {t("fabricUI.configuration")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="configuration" className="mt-4 space-y-4">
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
        </TabsContent>
        <TabsContent value="ztp" className="mt-4">
          <ZTP
            workspace={workspace}
            selected={selected}
            devices={namedDevices}
            queryKey={queryKey}
          />
        </TabsContent>
        <TabsContent value="devices" className="mt-4 space-y-3">
          <ImplementationTasks
            planRevision={plan.data?.revision || 0}
            workspace={workspace}
            selected={selected}
            devices={namedDevices}
            queryKey={queryKey}
          />
          <ErrorNotice
            error={progress.error}
            retry={() => progress.refetch()}
          />

          <div className="flex items-center justify-between text-sm">
            <span className="text-muted-foreground">
              {t("fabricUI.selected")}{" "}
              <strong className="text-foreground tabular-nums">
                {selected.length}
              </strong>
            </span>
            {can("fabric.blueprint.write") && selected.length > 0 && (
              <Button
                variant="outline"
                onClick={() =>
                  setParams(
                    (p) => {
                      p.set("tab", "plan");
                      return p;
                    },
                    { replace: true },
                  )
                }
              >
                <Plus className="size-4" />
                {t("fabricUI.assign")}
              </Button>
            )}
          </div>
          {devices.error ? (
            <ErrorNotice
              error={devices.error}
              retry={() => devices.refetch()}
            />
          ) : devices.isPending ? (
            <Skeleton className="h-80" />
          ) : (
            <div className="overflow-hidden rounded-xl border bg-card">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-10">
                      <Checkbox
                        aria-label={t("fabricUI.selectPage")}
                        checked={
                          !!data?.items.length &&
                          data.items.every((a) => selected.includes(a.ci_id))
                        }
                        onCheckedChange={(checked) =>
                          selectWithNames(
                            checked
                              ? [
                                  ...new Set([
                                    ...selected,
                                    ...(data?.items.map((a) => a.ci_id) || []),
                                  ]),
                                ]
                              : selected.filter(
                                  (id) =>
                                    !data?.items.some((a) => a.ci_id === id),
                                ),
                          )
                        }
                      />
                    </TableHead>
                    <TableHead>{t("fabricUI.device")}</TableHead>
                    <TableHead>{t("fabricUI.type")}</TableHead>
                    <TableHead>{t("fabricUI.registered")}</TableHead>
                    <TableHead>{t("fabricUI.model")}</TableHead>
                    <TableHead>{t("fabricUI.state")}</TableHead>
                    <TableHead />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {data?.items.map((a) => (
                    <TableRow
                      key={a.ci_id}
                      data-state={
                        selected.includes(a.ci_id) ? "selected" : undefined
                      }
                      className="hover:bg-muted/50"
                    >
                      <TableCell>
                        <Checkbox
                          aria-label={`${t("fabricUI.select")} ${a.display_name}`}
                          checked={selected.includes(a.ci_id)}
                          onCheckedChange={(checked) =>
                            selectWithNames(
                              checked
                                ? [...new Set([...selected, a.ci_id])]
                                : selected.filter((id) => id !== a.ci_id),
                            )
                          }
                        />
                      </TableCell>
                      <TableCell>
                        <div className="flex items-center gap-2">
                          <Server className="size-4 shrink-0 text-muted-foreground" />
                          <div className="min-w-0">
                            <Link
                              to={`/cmdb/assets/${a.ci_id}`}
                              className="font-medium hover:text-primary"
                            >
                              {a.display_name}
                            </Link>
                            <div className="mt-1 text-xs text-muted-foreground">
                              <CopyValue value={a.ci_id} />
                            </div>
                          </div>
                        </div>
                      </TableCell>
                      <TableCell>{a.asset_type}</TableCell>
                      <TableCell>
                        {a.device_role || t("fabricUI.none")}
                      </TableCell>
                      <TableCell>
                        {a.model_revision_id ? (
                          <span className="font-mono text-xs">
                            {t("fabricUI.modelBound")}
                          </span>
                        ) : (
                          <span className="text-muted-foreground">
                            {t("fabricUI.noMatch")}
                          </span>
                        )}
                      </TableCell>
                      <TableCell>
                        <DeliveryBadge
                          progress={progress.data?.items?.find(
                            (p) => p.asset_id === a.ci_id,
                          )}
                        />
                        <span className="mt-1 block text-xs text-muted-foreground">
                          {t(`fabricUI.${a.fact_state}Fact`)}
                        </span>
                      </TableCell>
                      <TableCell>
                        <Link
                          to={`/cmdb/assets/${a.ci_id}`}
                          aria-label={`${t("fabricUI.viewAsset")} ${a.display_name}`}
                          className="inline-flex rounded p-2 text-muted-foreground hover:bg-accent hover:text-primary"
                        >
                          <ArrowRight className="size-4" />
                        </Link>
                      </TableCell>
                    </TableRow>
                  ))}
                  {!data?.items.length && (
                    <TableRow>
                      <TableCell
                        colSpan={7}
                        className="h-40 text-center text-muted-foreground"
                      >
                        {t("fabricUI.noDevices")}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </div>
          )}
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={cursors.length === 1 || devices.isFetching}
              onClick={() => setCursors((v) => v.slice(0, -1))}
            >
              {t("fabricUI.previous")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={!data?.has_more || devices.isFetching}
              onClick={() =>
                setCursors((v) => [...v, data?.next_cursor || undefined])
              }
            >
              {t("fabricUI.next")}
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">
            {t("fabricUI.pendingExecution")}
          </p>
        </TabsContent>
        <TabsContent value="plan" className="mt-4 space-y-5">
          {displayed && (
            <PlanTools
              workspace={workspace}
              plan={displayed}
              queryKey={queryKey}
              devices={namedDevices}
              edit={edit}
              reload={() => {
                setDraft(null);
                plan.refetch();
              }}
            />
          )}
          {plan.isPending && <Skeleton className="h-60" />}
          {plan.error && (
            <ErrorNotice error={plan.error} retry={() => plan.refetch()} />
          )}{" "}
          {displayed && (
            <>
              <div className="flex items-center justify-between">
                <div>
                  <h2 className="font-semibold">{t("fabricUI.networkPlan")}</h2>
                  <p className="mt-1 text-sm text-muted-foreground">
                    {t("fabricUI.planHint")}
                  </p>
                </div>
                {can("fabric.blueprint.write") && (
                  <Button
                    variant="outline"
                    onClick={() =>
                      edit({
                        planes: [
                          ...displayed.planes,
                          {
                            plane_id: crypto.randomUUID(),
                            name: "",
                            purpose: "compute",
                            technology: "ethernet",
                          },
                        ],
                      })
                    }
                  >
                    <Plus className="size-4" />
                    {t("fabricUI.addPlane")}
                  </Button>
                )}
              </div>
              {displayed.workspace_revision !== workspace.revision && (
                <p
                  role="status"
                  className="rounded-lg border border-warning/30 bg-warning/5 p-3 text-sm"
                >
                  {t("fabricUI.planStale")}
                </p>
              )}
              <div className="space-y-3">
                {displayed.planes.map((p, index) => (
                  <div
                    className="grid items-end gap-3 rounded-xl border bg-card p-4 md:grid-cols-[1.2fr_1fr_1fr_auto]"
                    key={p.plane_id}
                  >
                    <div className="space-y-2">
                      <Label htmlFor={`plane-${index}`}>
                        {t("fabricUI.planeName")}
                      </Label>
                      <Input
                        id={`plane-${index}`}
                        disabled={!can("fabric.blueprint.write")}
                        value={p.name}
                        onChange={(e) =>
                          edit({
                            planes: displayed.planes.map((v) =>
                              v.plane_id === p.plane_id
                                ? { ...v, name: e.target.value }
                                : v,
                            ),
                          })
                        }
                      />
                    </div>
                    <div className="space-y-2">
                      <Label>{t("fabricUI.purpose")}</Label>
                      <Pick
                        disabled={!can("fabric.blueprint.write")}
                        label={t("fabricUI.purpose")}
                        value={p.purpose}
                        values={purposes}
                        onChange={(purpose) =>
                          edit({
                            planes: displayed.planes.map((v) =>
                              v.plane_id === p.plane_id
                                ? { ...v, purpose: purpose as Plane["purpose"] }
                                : v,
                            ),
                          })
                        }
                      />
                    </div>
                    <div className="space-y-2">
                      <Label>{t("fabricUI.technology")}</Label>
                      <Pick
                        disabled={!can("fabric.blueprint.write")}
                        label={t("fabricUI.technology")}
                        value={p.technology}
                        values={technologies}
                        onChange={(technology) =>
                          edit({
                            planes: displayed.planes.map((v) =>
                              v.plane_id === p.plane_id
                                ? {
                                    ...v,
                                    technology:
                                      technology as Plane["technology"],
                                  }
                                : v,
                            ),
                          })
                        }
                      />
                    </div>
                    <Button
                      variant="ghost"
                      size="icon"
                      disabled={!can("fabric.blueprint.write")}
                      aria-label={t("fabricUI.remove")}
                      onClick={() =>
                        edit({
                          planes: displayed.planes.filter(
                            (v) => v.plane_id !== p.plane_id,
                          ),
                          devices: displayed.devices.filter(
                            (v) => v.plane_id !== p.plane_id,
                          ),
                        })
                      }
                    >
                      <X className="size-4" />
                    </Button>
                  </div>
                ))}
                {!displayed.planes.length && (
                  <p className="rounded-xl border border-dashed p-8 text-center text-sm text-muted-foreground">
                    {t("fabricUI.noPlan")}
                  </p>
                )}
              </div>
              {can("fabric.blueprint.write") && displayed.planes.length > 0 && (
                <div className="flex flex-wrap items-end gap-3 rounded-xl border bg-muted/20 p-4">
                  <div className="min-w-44 flex-1 space-y-2">
                    <Label>{t("fabricUI.choosePlane")}</Label>
                    <Select value={plane || undefined} onValueChange={setPlane}>
                      <SelectTrigger>
                        <SelectValue placeholder={t("fabricUI.choosePlane")} />
                      </SelectTrigger>
                      <SelectContent>
                        {displayed.planes.map((p) => (
                          <SelectItem key={p.plane_id} value={p.plane_id}>
                            {p.name || t("fabricUI.planeName")}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="min-w-52 flex-1 space-y-2">
                    <Label>{t("fabricUI.role")}</Label>
                    <Input
                      value={role}
                      onChange={(e) => setRole(e.target.value)}
                      placeholder={t("fabricUI.rolePlaceholder")}
                    />
                  </div>
                  <Button
                    variant="outline"
                    disabled={!plane || !role.trim() || !selected.length}
                    onClick={() => {
                      const rest = displayed.devices.filter(
                        (v) =>
                          !(
                            selected.includes(v.asset_id) &&
                            v.plane_id === plane
                          ),
                      );
                      edit({
                        devices: [
                          ...rest,
                          ...selected.map((asset_id) => ({
                            asset_id,
                            plane_id: plane,
                            role: role.trim(),
                            tier: null,
                          })),
                        ],
                      });
                    }}
                  >
                    <Plus className="size-4" />
                    {t("fabricUI.assign")} · {selected.length}
                  </Button>
                </div>
              )}
              <div className="text-sm text-muted-foreground">
                {t("fabricUI.assigned")}{" "}
                <strong className="text-foreground">
                  {displayed.devices.length}
                </strong>
              </div>
              {displayed.devices.length > 0 && (
                <div className="max-h-72 overflow-auto rounded-lg border bg-card">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t("fabricUI.device")}</TableHead>
                        <TableHead>{t("fabricUI.planeName")}</TableHead>
                        <TableHead>{t("fabricUI.role")}</TableHead>
                        <TableHead />
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {displayed.devices.map((d) => (
                        <TableRow key={d.asset_id + d.plane_id}>
                          <TableCell>
                            <Link
                              className="hover:text-primary"
                              to={`/cmdb/assets/${d.asset_id}`}
                            >
                              {data?.items.find((a) => a.ci_id === d.asset_id)
                                ?.display_name || d.asset_id}
                            </Link>
                          </TableCell>
                          <TableCell>
                            {
                              displayed.planes.find(
                                (p) => p.plane_id === d.plane_id,
                              )?.name
                            }
                          </TableCell>
                          <TableCell>{d.role}</TableCell>
                          <TableCell>
                            <Button
                              variant="ghost"
                              size="icon"
                              aria-label={t("fabricUI.remove")}
                              disabled={!can("fabric.blueprint.write")}
                              onClick={() =>
                                edit({
                                  devices: displayed.devices.filter(
                                    (v) => v !== d,
                                  ),
                                })
                              }
                            >
                              <X className="size-4" />
                            </Button>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              )}
              {can("fabric.blueprint.write") && (
                <div className="flex items-end gap-3">
                  <div className="flex-1 space-y-2">
                    <Label htmlFor="change-note">
                      {t("fabricUI.changeNote")}
                    </Label>
                    <Input
                      id="change-note"
                      value={displayed.change_note}
                      placeholder={t("fabricUI.notePlaceholder")}
                      onChange={(e) => edit({ change_note: e.target.value })}
                    />
                  </div>
                  <Button
                    disabled={
                      !draft ||
                      save.isPending ||
                      !displayed.change_note.trim() ||
                      displayed.planes.some((p) => !p.name.trim())
                    }
                    onClick={() => save.mutate()}
                  >
                    {save.isPending ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : (
                      <Check className="size-4" />
                    )}
                    {t("fabricUI.savePlan")}
                  </Button>
                </div>
              )}
              {save.error && <ErrorNotice error={save.error} />}
            </>
          )}
        </TabsContent>
      </Tabs>
    </div>
  );
}
function Assistant({
  workspace,
  selected,
  queryKey,
}: {
  workspace: Workspace;
  selected: string[];
  queryKey: unknown[];
}) {
  const { t } = useTranslation();
  const can = useFabricCan();
  const [mode, setMode] = useState<"planning" | "diagnostics">(
    can("fabric.blueprint.write") ? "planning" : "diagnostics",
  );
  const [prompt, setPrompt] = useState("");
  const [execution, setExecution] = useState("");
  const executions = useQuery({
    queryKey: [...queryKey, "executions"],
    enabled: mode === "diagnostics" && can("autojobs.execution.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/auto-jobs/executions", {
          signal,
          params: { query: { domain: "fabric", limit: 50 } },
        })
        .then(unwrap),
    retry: false,
  });
  const run = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/assistant", {
          body: {
            mode,
            prompt,
            asset_ids: selected.slice(0, 200),
            execution_id: mode === "diagnostics" ? execution : null,
          },
        })
        .then(unwrap),
  });
  return (
    <div className="space-y-4">
      <Tabs
        value={mode}
        onValueChange={(v) => {
          setMode(v as typeof mode);
          run.reset();
        }}
      >
        <TabsList>
          {can("fabric.blueprint.write") && (
            <TabsTrigger value="planning">{t("fabricUI.ai")}</TabsTrigger>
          )}
          <TabsTrigger value="diagnostics">
            {t("fabricUI.failureAnalysis")}
          </TabsTrigger>
        </TabsList>
      </Tabs>
      <p className="text-xs text-muted-foreground">
        {t("fabricUI.snapshot")} {workspace.cmdb_revision_id.slice(0, 8)} ·{" "}
        {t("fabricUI.selected")} {Math.min(selected.length, 200)} /{" "}
        {selected.length}
      </p>
      {mode === "diagnostics" && (
        <Select value={execution || undefined} onValueChange={setExecution}>
          <SelectTrigger>
            <SelectValue placeholder={t("fabricUI.noExecution")} />
          </SelectTrigger>
          <SelectContent>
            {executions.data?.items.map((e) => (
              <SelectItem key={e.keel_execution_id} value={e.keel_execution_id}>
                {e.task_key} · {e.status} ·{" "}
                {new Date(e.created_at).toLocaleString()}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
      <div className="space-y-2">
        <Label htmlFor="fabric-ai-question">{t("fabricUI.question")}</Label>
        <Textarea
          id="fabric-ai-question"
          value={prompt}
          maxLength={12000}
          onChange={(e) => setPrompt(e.target.value)}
          placeholder={t("fabricUI.questionPlaceholder")}
          className="min-h-28"
        />
      </div>
      <Button
        className="w-full"
        disabled={
          run.isPending ||
          !prompt.trim() ||
          (mode === "diagnostics" && !execution)
        }
        onClick={() => run.mutate()}
      >
        {run.isPending ? (
          <Loader2 className="size-4 animate-spin" />
        ) : (
          <Sparkles className="size-4" />
        )}
        {t(mode === "planning" ? "fabricUI.startAI" : "fabricUI.analysis")}
      </Button>
      {run.error && <ErrorNotice error={run.error} />}{" "}
      {executions.error && <ErrorNotice error={executions.error} />}
      {run.data && (
        <div className="space-y-5 border-t pt-5">
          <p className="whitespace-pre-wrap text-sm leading-6">
            {run.data.summary}
          </p>
          {run.data.recommendations.map((r, index) => (
            <section key={index} className="space-y-2">
              <h3 className="font-medium">{r.title}</h3>
              <p className="whitespace-pre-wrap text-sm leading-6 text-muted-foreground">
                {r.explanation}
              </p>
            </section>
          ))}
          {run.data.missing_information.length > 0 && (
            <section className="rounded-lg border bg-muted/30 p-3">
              <h3 className="mb-2 text-sm font-medium">
                {t("fabricUI.missing")}
              </h3>
              <ul className="list-disc space-y-2 pl-4 text-sm text-muted-foreground">
                {run.data.missing_information.map((v, i) => (
                  <li key={i}>{v}</li>
                ))}
              </ul>
            </section>
          )}
          {run.data.references.length > 0 && (
            <section>
              <h3 className="mb-2 text-xs font-medium text-muted-foreground">
                {t("fabricUI.references")}
              </h3>
              <div className="space-y-2">
                {run.data.references.map((ref) => (
                  <div
                    key={ref.chunk_id}
                    className="rounded-md border p-2 text-xs"
                  >
                    {ref.title}
                    {ref.section && (
                      <span className="ml-1 text-muted-foreground">
                        · {ref.section}
                      </span>
                    )}
                  </div>
                ))}
              </div>
            </section>
          )}
        </div>
      )}
    </div>
  );
}
