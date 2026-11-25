import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Textarea } from "@keel/ui/components/textarea";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Link, useLocation, useParams, useSearchParams } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { fabricDestination } from "../fabric/navigation";
import {
  deliveryCheckName,
  DeliverySourceLink,
  useStartDelivery,
} from "./delivery-api";
import { useTranslation } from "react-i18next";
import { useEngineeringCopy } from "./EngineeringCopy";
import { formatValue, RecordHeader } from "./Results";
import {
  headingValue,
  Identifier,
  lifecyclePath,
  newRequestKey,
  QueryMessage,
  runPath,
  StatusBadge,
  Surface,
  useCopy,
  useLabel,
  useValidationScope,
  writeHeaders,
} from "./shared";

type Schema = components["schemas"];
type Finding = Schema["LifecycleFinding"];
type Side = Schema["LifecycleSide"];
type Action = Schema["LifecycleDispositionAction"];
type Reference = Schema["LifecycleReference"];
type Disposition = Schema["LifecycleDispositionCreate"];
type Run = Schema["LifecycleRun"];

const referenceKinds = [
  "fabric_changeset",
  "fabric_delivery",
  "provision_operation",
  "provision_baseline",
  "flows_execution",
] as const satisfies readonly Reference["kind"][];
const uuid = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i;

function dispositionActions(
  finding: Finding,
  allowAcceptRisk: boolean,
): Action[] {
  const state = finding.disposition;
  if (
    state === "resolved" ||
    state === "false_positive" ||
    state === "accepted_risk"
  ) {
    return ["reopened"];
  }
  const actions: Action[] = [
    "acknowledged",
    "confirmed_issue",
    "false_positive",
    "remediation_required",
    "remediation_linked",
  ];
  if (allowAcceptRisk) actions.push("accepted_risk");
  if (
    state === "confirmed_issue" ||
    state === "remediation_required" ||
    state === "remediation_linked"
  ) {
    actions.push("fixed_pending_recheck");
  }
  if (state === "fixed_pending_recheck") actions.push("resolved", "reopened");
  return actions.filter((action) => action !== state);
}

export function ReferenceLink({ reference }: { reference: Reference }) {
  const label = useLabel();
  const path = {
    fabric_changeset: (id: string) =>
      fabricDestination(
        "configuration",
        new URLSearchParams({ changeset: id }),
      ),
    fabric_delivery: () => undefined,
    provision_operation: (id: string) => "/provision/hardware/operations/" + id,
    provision_baseline: () => undefined,
    flows_execution: (id: string) => "/flows/executions/" + id,
  }[reference.kind](reference.id);
  return (
    <span className="inline-flex max-w-full flex-wrap items-center gap-2">
      {path ? (
        <Link
          to={path}
          className="inline-flex items-center gap-1 font-medium text-primary hover:underline"
        >
          {label("sources", reference.kind)}{" "}
          <ArrowUpRight aria-hidden className="size-3.5" />
        </Link>
      ) : (
        <span>{label("sources", reference.kind)}</span>
      )}
      <Identifier value={reference.id} />
    </span>
  );
}

type TopologyTarget = "connection" | "endpoint" | "cable" | "lldpPort";
type TopologyLink = (target: TopologyTarget, id: string) => string;

function pinnedSide(
  side: Side,
  baselines: Schema["LifecycleDeliveryBaselines"],
) {
  const candidates = [
    baselines.planning,
    ...(baselines.fabric_history ??
      (baselines.fabric ? [baselines.fabric] : [])),
    ...(baselines.provision_history ??
      (baselines.provision ? [baselines.provision] : [])),
  ].filter((source) => !!source);
  const exact = candidates.find((source) =>
    side.evidence.some(
      (item) => item.id === source.id && item.kind === source.kind,
    ),
  );
  if (exact) return exact;
  const revisions = candidates.filter(
    (source) =>
      !!source.revision_id &&
      side.evidence.some((item) => item.source_revision === source.revision_id),
  );
  return revisions.length === 1 ? revisions[0] : undefined;
}

function topologyLink(
  source: Schema["LifecycleSource"] | undefined,
  baseline: Schema["LifecycleBaseline"] | undefined,
  returnTo: string,
): TopologyLink | undefined {
  if (!source?.revision_id) return undefined;
  const params = new URLSearchParams({
    revision: source.revision_id,
    return_to: returnTo,
  });
  if (source.kind === "fabric_delivery" && source.id) {
    params.set("stage", "network_implementation");
    params.set("fabric_delivery_id", source.id);
  } else if (source.kind === "provision_delivery" && source.id) {
    params.set("stage", "installed");
    params.set("provision_delivery_id", source.id);
  } else if (
    source.kind === "kickoff_release" ||
    baseline?.layer === "planned"
  ) {
    params.set("stage", "planning");
    if (source.kind === "kickoff_release" && source.release_id)
      params.set("release", source.release_id);
  } else {
    // 没有生产者交付的观察版本不能切换成规划层或最新快照。
    return undefined;
  }
  return (target, id) => {
    const query = new URLSearchParams(params);
    const trace = target === "lldpPort";
    query.set("mode", trace ? "physical" : "inventory");
    query.set(target === "endpoint" || trace ? "port" : target, id);
    return "/topology/" + (trace ? "trace" : "cabling") + "?" + query;
  };
}

function TopologyEvidenceLink({
  path,
  target,
}: {
  path: string;
  target: TopologyTarget;
}) {
  const t = useCopy();
  return (
    <Link
      to={path}
      className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
    >
      {t(
        {
          connection: "openTopologyCabling",
          endpoint: "openTopologyEndpoint",
          cable: "openTopologyCable",
          lldpPort: "traceTopologyPort",
        }[target],
      )}
      <ArrowUpRight aria-hidden className="size-3.5" />
    </Link>
  );
}

function EndpointIdentity({
  id,
  target,
  link,
}: {
  id: string;
  target: TopologyTarget;
  link?: TopologyLink;
}) {
  return (
    <span className="flex flex-wrap items-center gap-x-3">
      <Identifier value={id} />
      {link && <TopologyEvidenceLink path={link(target, id)} target={target} />}
    </span>
  );
}

function EngineeringValue({
  value,
  rule,
  link,
}: {
  value: Schema["LifecycleValue"];
  rule: Finding["rule"];
  link?: TopologyLink;
}) {
  const t = useCopy();
  const label = useLabel();
  const { ids = [], items = [] } = value;
  if (rule.key === "placement.location" && ids[0]) {
    return (
      <dl className="grid gap-2 rounded-md border bg-muted/25 p-3">
        <div>
          <dt className="text-xs text-muted-foreground">{t("rack")}</dt>
          <dd>
            <Identifier value={ids[0]} />
          </dd>
        </div>
        {items.map((item) => {
          const [key, content] = item.split("=", 2);
          return (
            <div className="flex flex-wrap gap-2" key={item}>
              <dt className="text-muted-foreground">
                {label("placement", key)}
              </dt>
              <dd className="font-mono">{content ?? "—"}</dd>
            </div>
          );
        })}
      </dl>
    );
  }
  if (
    (rule.key === "connectivity.endpoints" ||
      rule.key === "connectivity.lldp") &&
    ids.length >= 2
  ) {
    const lldp = rule.key === "connectivity.lldp";
    const target = lldp ? "lldpPort" : "endpoint";
    return (
      <dl className="grid gap-2 rounded-md border bg-muted/25 p-3">
        <div>
          <dt className="text-xs text-muted-foreground">
            {t(lldp ? "localPort" : "leftEndpoint")}
          </dt>
          <dd>
            <EndpointIdentity id={ids[0]} target={target} link={link} />
          </dd>
        </div>
        <div>
          <dt className="text-xs text-muted-foreground">
            {t(lldp ? "remotePort" : "rightEndpoint")}
          </dt>
          <dd>
            <EndpointIdentity id={ids[1]} target={target} link={link} />
          </dd>
        </div>
        {ids[2] && (
          <div>
            <dt className="text-xs text-muted-foreground">{t("cableId")}</dt>
            <dd>
              <EndpointIdentity id={ids[2]} target="cable" link={link} />
            </dd>
          </div>
        )}
        {value.text && (
          <div className="flex flex-wrap gap-2">
            <dt className="text-muted-foreground">{t("connectionType")}</dt>
            <dd>{value.text}</dd>
          </div>
        )}
      </dl>
    );
  }
  if (
    (rule.domain === "hardware" ||
      rule.domain === "gpu" ||
      rule.domain === "connectivity") &&
    (items.length || ids.length)
  ) {
    return (
      <div className="grid gap-2 rounded-md border bg-muted/25 p-3">
        <span className="break-words font-mono">
          {formatValue({ ...value, items: undefined, ids: undefined })}
        </span>
        <ul className="grid gap-1.5 border-l-2 border-primary/25 pl-3">
          {items.map((item, index) => (
            <li className="break-words text-xs" key={index}>
              {item}
            </li>
          ))}
          {ids.map((id) => (
            <li key={id}>
              <Identifier value={id} />
            </li>
          ))}
        </ul>
      </div>
    );
  }
  return <span className="break-words font-mono">{formatValue(value)}</span>;
}

function SideDetails({
  name,
  side,
  rule,
  source,
  link,
}: {
  name: string;
  side: Side;
  rule: Finding["rule"];
  source?: Schema["LifecycleSource"];
  link?: TopologyLink;
}) {
  const t = useCopy();
  const label = useLabel();
  const showNormalized =
    side.normalized &&
    (!side.value ||
      JSON.stringify(side.value) !== JSON.stringify(side.normalized));
  const connection =
    rule.key === "connectivity.endpoints"
      ? side.evidence.find(
          (item) => item.system === "cmdb" && item.kind === "connection",
        )?.id
      : undefined;
  return (
    <Surface title={name}>
      <div className="space-y-4 p-4 text-sm">
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge value={side.state} />
          {source && (
            <span className="text-xs text-muted-foreground">
              {source.label}
            </span>
          )}
          {(source?.revision_id || source?.release_id) && (
            <Identifier value={(source.revision_id ?? source.release_id)!} />
          )}
        </div>
        {connection && link && (
          <TopologyEvidenceLink
            path={link("connection", connection)}
            target="connection"
          />
        )}
        <dl className="grid gap-3">
          {(
            [
              [t("raw"), side.value],
              [t("normalized"), showNormalized ? side.normalized : undefined],
            ] as const
          )
            .filter(([, value]) => !!value)
            .map(([title, value]) => (
              <div key={title}>
                <dt className="text-xs text-muted-foreground">{title}</dt>
                <dd className="mt-1">
                  <EngineeringValue
                    rule={rule}
                    value={value!}
                    link={title === t("raw") ? link : undefined}
                  />
                </dd>
              </div>
            ))}
        </dl>
        <div className="space-y-2 border-t pt-3">
          <h3 className="font-medium">{t("evidence")}</h3>
          {side.evidence.length === 0 ? (
            <p className="text-muted-foreground">{t("noEvidence")}</p>
          ) : (
            <div className="divide-y">
              {side.evidence.map((item, index) => (
                <dl
                  className="grid gap-1.5 py-2 text-xs first:pt-0 last:pb-0"
                  key={index}
                >
                  <div className="flex flex-wrap items-center gap-2">
                    <dt className="sr-only">{t("source")}</dt>
                    <dd className="font-medium">
                      {label("sources", item.system)} ·{" "}
                      {label("sources", item.kind)}
                    </dd>
                    {item.provider && (
                      <dd className="text-muted-foreground">{item.provider}</dd>
                    )}
                  </div>
                  {(
                    [
                      [t("id"), item.id],
                      [t("revision"), item.source_revision],
                      [t("original"), item.evidence_ref],
                      [t("hash"), item.hash],
                    ] as const
                  )
                    .filter(([, value]) => !!value)
                    .map(([field, value]) => (
                      <div
                        className="flex min-w-0 flex-wrap items-start gap-x-2"
                        key={field}
                      >
                        <dt className="text-muted-foreground">{field}</dt>
                        <dd className="min-w-0 max-w-full break-all">
                          <Identifier value={value!} />
                        </dd>
                      </div>
                    ))}
                  {(
                    [
                      [t("observedAt"), item.observed_at],
                      [t("receivedAt"), item.received_at],
                    ] as const
                  )
                    .filter(([, value]) => !!value)
                    .map(([field, value]) => (
                      <div className="flex flex-wrap gap-x-2" key={field}>
                        <dt className="text-muted-foreground">{field}</dt>
                        <dd>
                          <DateValue value={value} />
                        </dd>
                      </div>
                    ))}
                </dl>
              ))}
            </div>
          )}
        </div>
      </div>
    </Surface>
  );
}

function DispositionForm({ finding, run }: { finding: Finding; run?: Run }) {
  const scope = useValidationScope();
  const label = useLabel();
  const t = useCopy();
  const client = useQueryClient();
  const [action, setAction] = useState<Action>();
  const [reason, setReason] = useState("");
  const [expires, setExpires] = useState("");
  const [kind, setKind] = useState<Reference["kind"]>();
  const [reference, setReference] = useState("");
  const [recheck, setRecheck] = useState("");
  const request = useRef({ key: "", fingerprint: "" });
  const queryKey = [...scope.key, "finding", finding.id];
  const compare = action === "resolved";
  const risk = action === "accepted_risk";
  const links = action === "remediation_linked";
  const recheckRuns = useQuery({
    queryKey: [...scope.key, "recheck-options", finding.run_id],
    enabled: compare,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons", {
          signal,
          params: { query: { limit: 200 } },
        }),
      ),
    select: (result) =>
      result.items.filter(
        (item) =>
          item.previous_run_id === finding.run_id &&
          (item.state === "complete" || item.state === "partial") &&
          (!item.delivery_check_key ||
            item.delivery_check_key === finding.delivery_check_key),
      ),
  });
  const ownerRecords = useQuery({
    queryKey: [...scope.key, "reference-options", kind],
    enabled: links && !!kind && kind !== "flows_execution",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/sources", {
          signal,
          params: {
            query: { kind: kind as Schema["LifecycleSourceKind"], limit: 50 },
          },
        }),
      ),
  });
  const flows = useQuery({
    queryKey: [...scope.key, "reference-options", "flows-executions"],
    enabled: links && kind === "flows_execution",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions", {
          signal,
          params: { query: { limit: 50 } },
        }),
      ),
  });
  const start = useStartDelivery();
  const mutation = useMutation({
    mutationFn: async (body: Disposition) => {
      const fingerprint = JSON.stringify([finding.revision, body]);
      if (fingerprint !== request.current.fingerprint) {
        request.current = { fingerprint, key: newRequestKey() };
      }
      return unwrap(
        await api.POST(
          "/validation/lifecycle/findings/{finding_id}/dispositions",
          {
            params: {
              path: { finding_id: finding.id },
              header: {
                ...writeHeaders(request.current.key),
                "If-Match": String(finding.revision),
              },
            },
            body,
          },
        ),
      );
    },
    onSuccess: (updated) => {
      client.setQueryData(queryKey, updated);
      void client.invalidateQueries({ queryKey: scope.key });
      setAction(undefined);
      setReason("");
    },
  });
  const actions = dispositionActions(
    finding,
    scope.permissions.includes("validation.signoff"),
  );
  const invalid =
    !action ||
    !actions.includes(action) ||
    !reason.trim() ||
    (risk && !Number.isFinite(Date.parse(expires))) ||
    (links && (!kind || !uuid.test(reference.trim()))) ||
    (compare && !recheckRuns.data?.some((item) => item.id === recheck));
  const external = kind === "flows_execution";
  const references = external
    ? (flows.data?.items ?? []).map((item) => ({
        id: item.keel_execution_id,
        text: item.task_key,
        when: item.created_at,
      }))
    : (ownerRecords.data?.items ?? []).flatMap((item) =>
        item.id
          ? [
              {
                id: item.id,
                text:
                  item.label === item.id
                    ? label("sources", item.kind)
                    : item.label,
                when: item.captured_at,
              },
            ]
          : [],
      );
  return (
    <Surface title={t("disposition")}>
      <form
        className="space-y-3 p-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (invalid) return;
          mutation.mutate({
            action,
            reason: reason.trim(),
            ...(risk ? { expires_at: new Date(expires).toISOString() } : {}),
            ...(links && kind
              ? { reference: { kind, id: reference.trim() } }
              : {}),
            ...(compare ? { recheck_run_id: recheck.trim() } : {}),
          });
        }}
      >
        <div className="grid gap-1.5">
          <Label htmlFor="disposition-action">{t("decision")}</Label>
          <Select
            value={action ?? ""}
            onValueChange={(value) => setAction(value as Action)}
          >
            <SelectTrigger id="disposition-action">
              <SelectValue placeholder={t("chooseAction")} />
            </SelectTrigger>
            <SelectContent>
              {actions.map((value) => (
                <SelectItem key={value} value={value}>
                  {label("states", value)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor="disposition-reason">{t("reason")}</Label>
          <Textarea
            id="disposition-reason"
            rows={3}
            required
            maxLength={3000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </div>
        {risk && (
          <div className="grid gap-1.5">
            <Label htmlFor="disposition-risk">{t("riskUntil")}</Label>
            <Input
              id="disposition-risk"
              type="datetime-local"
              required
              value={expires}
              onChange={(e) => setExpires(e.target.value)}
            />
          </div>
        )}
        {links && (
          <div className="grid gap-2">
            <Label htmlFor="disposition-kind">{t("remediationKind")}</Label>
            <Select
              value={kind}
              onValueChange={(value) => {
                setReference("");
                setKind(value as Reference["kind"]);
              }}
            >
              <SelectTrigger id="disposition-kind">
                <SelectValue placeholder={t("chooseReference")} />
              </SelectTrigger>
              <SelectContent>
                {referenceKinds.map((value) => (
                  <SelectItem key={value} value={value}>
                    {label("sources", value)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {kind && (
              <>
                <QueryMessage
                  pending={external ? flows.isPending : ownerRecords.isPending}
                  error={external ? flows.error : ownerRecords.error}
                />
                {references.length > 0 ? (
                  <Select value={reference} onValueChange={setReference}>
                    <SelectTrigger aria-label={t("deliveryChooseOwnerRecord")}>
                      <SelectValue
                        placeholder={t("deliveryChooseOwnerRecord")}
                      />
                    </SelectTrigger>
                    <SelectContent>
                      {references.map((item) => (
                        <SelectItem key={item.id} value={item.id}>
                          {item.text} · <DateValue value={item.when} /> ·{" "}
                          {headingValue(item.id)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                ) : (
                  (external ? flows.data : ownerRecords.data) && (
                    <p className="text-sm text-muted-foreground">
                      {t("deliveryNoOwnerRecords")}
                    </p>
                  )
                )}
              </>
            )}
          </div>
        )}
        {compare && (
          <div className="grid gap-1.5">
            <Label htmlFor="disposition-recheck">{t("recheckRun")}</Label>
            <QueryMessage
              pending={recheckRuns.isPending}
              error={recheckRuns.error || start.error}
            />
            {recheckRuns.data?.length ? (
              <Select value={recheck} onValueChange={setRecheck}>
                <SelectTrigger id="disposition-recheck">
                  <SelectValue placeholder={t("deliveryChooseRecheck")} />
                </SelectTrigger>
                <SelectContent>
                  {recheckRuns.data.map((item) => (
                    <SelectItem key={item.id} value={item.id}>
                      <DateValue value={item.completed_at ?? item.created_at} />{" "}
                      · {headingValue(item.id)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : (
              recheckRuns.data && (
                <div className="space-y-2">
                  <p className="text-sm text-muted-foreground">
                    {t("deliveryNoRecheck")}
                  </p>
                  {run?.delivery_scope &&
                    scope.permissions.includes("validation.run") && (
                      <Button
                        type="button"
                        variant="outline"
                        disabled={start.isPending}
                        onClick={() =>
                          start.mutate({
                            workspace: run.delivery_workspace,
                            scope: {
                              type: run.delivery_scope!.type,
                              id: run.delivery_scope!.id,
                            },
                            phase: run.delivery_phase,
                            previous_run_id: finding.run_id,
                            check_key: finding.delivery_check_key,
                          })
                        }
                      >
                        {t("deliveryRecheckItem")}
                      </Button>
                    )}
                </div>
              )
            )}
          </div>
        )}
        {mutation.isError && (
          <ErrorNotice
            error={mutation.error}
            retry={() => void client.invalidateQueries({ queryKey })}
          />
        )}
        <Button type="submit" disabled={invalid || mutation.isPending}>
          {t("saveDisposition")}
        </Button>
      </form>
    </Surface>
  );
}

export function FindingDetail() {
  const engineering = useEngineeringCopy();
  const { findingId } = useParams();
  const { t: translate } = useTranslation();
  const scope = useValidationScope();
  const label = useLabel();
  const t = useCopy();
  const { pathname, search } = useLocation();
  const [params] = useSearchParams();
  const query = useQuery({
    queryKey: [...scope.key, "finding", findingId],
    enabled: !!findingId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/findings/{finding_id}", {
          params: { path: { finding_id: findingId! } },
          signal,
        }),
      ),
  });
  const finding = query.data;
  const run = useQuery({
    queryKey: [...scope.key, "run", finding?.run_id],
    enabled: !!finding?.run_id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}", {
          params: { path: { run_id: finding!.run_id } },
          signal,
        }),
      ),
  });
  if (!finding)
    return (
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
    );
  const canLinkTopology =
    finding.domain === "connectivity" &&
    scope.permissions.includes("topology.read") &&
    scope.permissions.includes("cmdb.assets.read");
  const topologyReturnTo = "/projects/" + scope.project + pathname + search;
  const from = params.get("from");
  const originRun = params.get("origin_run");
  const back = new URLSearchParams(params);
  back.delete("from");
  back.delete("origin_run");
  const engineeringOrigin =
    from === "facilities" || from === "network" || from === "baseline"
      ? from
      : undefined;
  const returnTo = engineeringOrigin
    ? "/validation/" + engineeringOrigin
    : from === "delivery"
      ? lifecyclePath
      : from === "delivery_run" && originRun === finding.run_id
        ? runPath(originRun)
        : from === "remediation" || from === "findings"
          ? lifecyclePath + "/" + from
          : runPath(finding.run_id);
  const deliveryCheck = run.data?.delivery_checks?.find(
    (item) => item.key === finding.delivery_check_key,
  );
  const sources = run.data?.delivery_baselines;
  const leftSource = sources
    ? pinnedSide(finding.left, sources)
    : run.data?.left_source;
  const rightSource = sources
    ? pinnedSide(finding.right, sources)
    : run.data?.right_source;
  const fields = [
    ["findingId", finding.id],
    ["id", finding.subject.asset_id],
    ["componentId", finding.subject.component_id],
    ["relationshipId", finding.subject.relationship_id],
    ["interfaceId", finding.subject.interface_id],
  ] as const;
  const section =
    (
      {
        inventory: "compareInventory",
        hardware: "compareTree",
        gpu: "compareTree",
        placement: "comparePlacement",
        connectivity: "compareConnection",
        software: "compareVersion",
      } as Partial<Record<Finding["domain"], string>>
    )[finding.domain] ?? "compareValues";
  return (
    <div className="space-y-4">
      <RecordHeader
        title={finding.subject.label}
        back={{
          to: returnTo + (back.size ? "?" + back : ""),
          label: engineeringOrigin
            ? engineering(engineeringOrigin)
            : t(
                from === "delivery"
                  ? "deliveryWorkbench"
                  : from === "remediation"
                    ? "remediation"
                    : from === "findings"
                      ? "findings"
                      : "runDetail",
              ),
        }}
        description={
          <div className="flex flex-wrap items-center gap-2">
            <span>
              {deliveryCheck
                ? deliveryCheckName(deliveryCheck, translate)
                : label("domains", finding.domain)}
            </span>
            <StatusBadge value={finding.outcome} group="findings" />
            {finding.blocking ? (
              <StatusBadge value="blocked" />
            ) : (
              <StatusBadge value={finding.severity} group="severity" />
            )}
            <StatusBadge value={finding.disposition} />
          </div>
        }
        action={
          deliveryCheck ? (
            <DeliverySourceLink
              action={deliveryCheck.action}
              assetId={finding.subject.asset_id}
            />
          ) : (
            finding.subject.asset_id && (
              <Button asChild variant="outline">
                <Link to={"/cmdb/assets/" + finding.subject.asset_id}>
                  {t("assetDetails")} <ArrowUpRight aria-hidden />
                </Link>
              </Button>
            )
          )
        }
      />
      {finding.explanation && (
        <p className="whitespace-pre-wrap break-words border-l-2 border-primary/40 bg-muted/15 px-3 py-2.5 text-sm">
          {finding.explanation}
        </p>
      )}
      <div className="grid items-start gap-4 xl:grid-cols-[minmax(0,1fr)_21rem]">
        <div className="flex min-w-0 flex-col gap-4">
          <section aria-label={t(section)} className="space-y-2">
            <h2 className="text-base font-semibold">{t(section)}</h2>
            <div className="grid items-start gap-3 md:grid-cols-2">
              <SideDetails
                name={t("left")}
                side={finding.left}
                rule={finding.rule}
                source={leftSource}
                link={
                  canLinkTopology
                    ? topologyLink(
                        leftSource,
                        run.data?.request.left_baseline,
                        topologyReturnTo,
                      )
                    : undefined
                }
              />
              <SideDetails
                name={t("right")}
                side={finding.right}
                rule={finding.rule}
                source={rightSource}
                link={
                  canLinkTopology
                    ? topologyLink(
                        rightSource,
                        run.data?.request.right_baseline,
                        topologyReturnTo,
                      )
                    : undefined
                }
              />
            </div>
          </section>
          <Surface title={t("rule")}>
            <div className="space-y-3 p-4 text-sm">
              <div className="grid gap-2 text-xs text-muted-foreground md:grid-cols-2">
                <span>
                  <code>
                    {finding.rule.key} / {finding.rule.version}
                  </code>
                </span>
                <span>
                  {t("detectedAt")} · <DateValue value={finding.detected_at} />
                </span>
                {finding.blocking && (
                  <span>
                    {t("severity")} · {label("severity", finding.severity)}
                  </span>
                )}
                <span>
                  {t("comparator")} ·{" "}
                  {label("comparators", finding.rule.comparator)}
                </span>
                {finding.rule.tolerance !== undefined && (
                  <span>
                    {t("tolerance")} · {finding.rule.tolerance}
                  </span>
                )}
                {finding.rule.authority_policy && (
                  <span>
                    {t("authority")} · {finding.rule.authority_policy}
                  </span>
                )}
                {finding.rule.freshness_policy && (
                  <span>
                    {t("freshness")} · {finding.rule.freshness_policy}
                  </span>
                )}
                {finding.rule.explanation !== finding.explanation && (
                  <p className="md:col-span-2">{finding.rule.explanation}</p>
                )}
              </div>
              {fields.some(([, value]) => value) && (
                <dl className="flex flex-wrap gap-x-4 gap-y-2 border-t pt-3 text-xs">
                  {fields
                    .filter(([, value]) => value)
                    .map(([key, value]) => (
                      <div key={key} className="min-w-0 break-all">
                        <dt className="text-muted-foreground">{t(key)}</dt>
                        <dd>
                          <Identifier value={value!} />
                        </dd>
                      </div>
                    ))}
                </dl>
              )}
            </div>
          </Surface>
        </div>
        <aside className="min-w-0 space-y-4 xl:sticky xl:top-4">
          {finding.outcome !== "matched" &&
            finding.outcome !== "not_applicable" &&
            scope.permissions.includes("validation.disposition") && (
              <DispositionForm
                finding={finding}
                run={run.data}
                key={finding.id + "/" + finding.revision}
              />
            )}
          {finding.reference && (
            <Surface title={t("linkedObject")}>
              <div className="p-4 text-sm">
                <ReferenceLink reference={finding.reference} />
              </div>
            </Surface>
          )}
          {finding.history?.length ? (
            <section className="space-y-1 border-t pt-3">
              <h2 className="text-base font-semibold">
                {t("dispositionHistory")}
              </h2>
              <ol className="space-y-0 divide-y px-4 text-sm">
                {finding.history.map((record) => (
                  <li key={record.id} className="space-y-1.5 py-3">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span>{label("states", record.previous_state)}</span>
                      <ArrowRight aria-hidden className="size-3.5" />
                      <StatusBadge value={record.action} />
                    </div>
                    <p className="whitespace-pre-wrap break-words">
                      {record.reason}
                    </p>
                    <p className="text-xs text-muted-foreground">
                      <span title={record.actor_id}>
                        {headingValue(record.actor_id)}
                      </span>{" "}
                      · <DateValue value={record.created_at} />
                    </p>
                    {record.expires_at && (
                      <p className="text-xs text-muted-foreground">
                        {t("riskUntil")} ·{" "}
                        <DateValue value={record.expires_at} />
                      </p>
                    )}
                    {record.reference && (
                      <ReferenceLink reference={record.reference} />
                    )}
                    {record.recheck_run_id && (
                      <Link
                        to={runPath(record.recheck_run_id)}
                        className="block text-xs text-primary hover:underline"
                      >
                        {t("recheckRun")} ·{" "}
                        {headingValue(record.recheck_run_id)}
                      </Link>
                    )}
                  </li>
                ))}
              </ol>
            </section>
          ) : null}
        </aside>
      </div>
    </div>
  );
}
