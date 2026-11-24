import { useRef, useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ChevronDown, Settings2 } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@keel/ui/components/collapsible";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice } from "../admin/common";
import { PlanTargetEditor } from "./PlanTargetEditor";
import { PlanAdviceDetails, PlanReview } from "./PlanReview";
import {
  planningProfile,
  configurationFields,
  planDomainNames,
  roleName,
  type W,
} from "./planPresentation";

type S = components["schemas"];
type Domain = S["FabricPlanDecision"]["domain"];
type Finding = S["FabricPlanFinding"];
type Assignment = S["FabricPlanAssignment"];

const profileKey = (id: string, revision: number) => `${id}:${revision}`;

export function PlanResult({
  workspace,
  candidate,
  plan,
  queryKey,
  w,
  can,
  choose,
  updateAssignment,
  review,
  reviewPending,
  reviewError,
  retryReview,
  onAddressSaved,
}: {
  workspace: S["FabricWorkspace"];
  candidate: S["FabricPlanCandidate"] | null;
  plan?: S["FabricPlan"];
  queryKey: unknown[];
  w: W;
  can: boolean;
  choose: (key: string, value: string) => void;
  updateAssignment: (value: Assignment) => void;
  review?: S["FabricImplementationReview"];
  reviewPending: boolean;
  reviewError: unknown;
  retryReview: () => void;
  onAddressSaved: () => void;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const [params, setParams] = useSearchParams();
  const active = candidate?.plan || plan;
  const impl = active?.implementation;
  const parametersHeading = useRef<HTMLHeadingElement>(null);
  const previousFocus = useRef<HTMLElement | null>(null);
  const [editing, setEditing] = useState<{
    key: string;
    assetId?: string;
  } | null>(null);
  const [findingFocus, setFindingFocus] = useState<{
    domain: Domain;
    assets: Set<string>;
  } | null>(null);

  const decisions = new Map(
    candidate?.decisions.map((d) => [d.decision_key, d]),
  );
  const assignments = new Map(
    impl?.assignments.map((a) => [a.decision_key, a]),
  );
  const profiles = new Map(
    (candidate?.decisions || []).flatMap((d) =>
      d.options.map((p) => [profileKey(p.profile_id, p.revision), p] as const),
    ),
  );
  const refs = new Map(
    (impl?.assignments || []).map((a) => [
      profileKey(a.profile_id, a.profile_revision),
      a,
    ]),
  );
  const profileQueries = useQueries({
    queries: [...refs]
      .filter(([key]) => !profiles.has(key))
      .map(([, a]) => ({
        queryKey: [
          ...queryKey,
          "fixed-plan-profile",
          a.profile_id,
          a.profile_revision,
        ],
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          api
            .GET("/fabric/configuration/profiles/{profile_id}", {
              signal,
              params: {
                path: { profile_id: a.profile_id },
                query: { revision: a.profile_revision },
              },
            })
            .then(unwrap),
        retry: false,
      })),
  });
  for (const query of profileQueries) {
    if (query.data)
      profiles.set(
        profileKey(query.data.profile_id, query.data.revision),
        query.data,
      );
  }
  if (!active || !impl) return null;

  const profileOf = (a: Assignment) =>
    profiles.get(profileKey(a.profile_id, a.profile_revision));
  const relatedAdvice = (finding: Finding) => {
    const affected = new Set(finding.asset_ids);
    return impl.advice.filter((advice) => {
      const owner =
        decisions.get(advice.decision_key) ||
        assignments.get(advice.decision_key);
      return (
        advice.finding_codes?.includes(finding.code) &&
        owner &&
        (!finding.domain || owner.domain === finding.domain) &&
        owner.asset_ids.some((id) => affected.has(id))
      );
    });
  };
  const openDomain = (domain?: Domain) =>
    setParams(
      (p) => {
        if (domain) p.set("plan_domain", domain);
        else p.delete("plan_domain");
        p.delete("plan_check");
        return p;
      },
      { replace: true },
    );
  const edit = (key: string, assetId?: string) => {
    previousFocus.current =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    setEditing({ key, assetId });
  };
  const parameterAction = (domain: Domain, finding: Finding) => {
    if (!can || !impl.domains.includes(domain)) return undefined;
    const ids = new Set(finding.asset_ids);
    const applicable = impl.assignments.filter(
      (a) => a.domain === domain && a.asset_ids.some((id) => ids.has(id)),
    );
    const unresolved = [...decisions.values()].some(
      (d) =>
        d.domain === domain &&
        d.applicability !== "not_applicable" &&
        !assignments.has(d.decision_key) &&
        d.options.length > 0 &&
        d.asset_ids.some((id) => ids.has(id)),
    );
    if (!unresolved && !applicable.some(profileOf)) return undefined;
    return {
      label: t(
        unresolved
          ? "chooseProfile"
          : domain === "routing"
            ? "editRouting"
            : domain === "port"
              ? "editPorts"
              : "settings",
      ),
      run: () => {
        if (applicable.length === 1 && !unresolved) {
          const a = applicable[0];
          edit(
            a.decision_key,
            a.asset_ids.find((id) => ids.has(id)),
          );
          return;
        }
        setFindingFocus({ domain, assets: ids });
        openDomain(domain);
        parametersHeading.current?.focus();
      },
    };
  };
  const editingAssignment = editing ? assignments.get(editing.key) : undefined;
  const editingProfile = editingAssignment
    ? profileOf(editingAssignment)
    : undefined;

  return (
    <div className="space-y-4">
      <PlanReview
        implementation={impl}
        workspace={workspace}
        queryKey={queryKey}
        review={review}
        pending={reviewPending}
        error={reviewError}
        retry={retryReview}
        w={w}
        can={can}
        isDraft={!!candidate}
        parameterAction={parameterAction}
        relatedAdvice={relatedAdvice}
        onAddressSaved={onAddressSaved}
      />
      <ErrorNotice error={profileQueries.find((q) => q.error)?.error} />
      <section
        className="overflow-hidden rounded-xl border bg-card"
        aria-labelledby="fabric-plan-parameters"
      >
        <h3
          id="fabric-plan-parameters"
          ref={parametersHeading}
          tabIndex={-1}
          className="border-b px-4 py-3 text-sm font-semibold sm:px-5"
        >
          {t("parameters")}
        </h3>
        <div className="divide-y">
          {impl.domains.map((domain) => {
            const open = params.get("plan_domain") === domain;
            const narrowed =
              findingFocus?.domain === domain ? findingFocus.assets : undefined;
            const includes = (ids: string[]) =>
              !narrowed || ids.some((id) => narrowed.has(id));
            const allAssigned = impl.assignments.filter(
              (a) => a.domain === domain,
            );
            const applicable =
              impl.domain_scopes?.[domain] || impl.target_asset_ids;
            const domainAssignments = allAssigned.filter((a) =>
              includes(a.asset_ids),
            );
            const unassigned = [...decisions.values()].filter(
              (d) =>
                d.domain === domain &&
                d.applicability !== "not_applicable" &&
                !assignments.has(d.decision_key) &&
                includes(d.asset_ids),
            );
            const findableSettings = allAssigned.map((a) => {
              const profile = profileOf(a);
              return profile
                ? configurationFields(planningProfile(profile, a), w)
                : [];
            });
            const shared =
              findableSettings[0]
                ?.filter((field) =>
                  findableSettings.every((fields) =>
                    fields.some(
                      (other) =>
                        other.label === field.label &&
                        other.value === field.value,
                    ),
                  ),
                )
                .slice(0, 2) || [];
            const summary =
              allAssigned.length > 0 &&
              allAssigned.every((a) => a.hostname_from_device_name)
                ? t("namesAsHostnames")
                : allAssigned.length > 0 &&
                    allAssigned.every(
                      (a) =>
                        a.port_selection_source === "confirmed_connections",
                    )
                  ? t("confirmedPorts")
                  : shared
                      .map(({ label, value }) => `${label} ${value}`)
                      .join(" · ");

            return (
              <Collapsible open={open} key={domain}>
                <CollapsibleTrigger asChild>
                  <Button
                    variant="ghost"
                    className="grid min-h-12 w-full grid-cols-[minmax(0,1fr)_auto] items-center justify-items-start gap-x-3 rounded-none px-4 text-left whitespace-normal data-[state=open]:bg-muted/25 focus-visible:ring-inset sm:grid-cols-[minmax(11rem,1fr)_minmax(0,1.4fr)_auto] sm:px-5"
                    onClick={() => {
                      setFindingFocus(null);
                      openDomain(open ? undefined : domain);
                    }}
                  >
                    <span>{w(...planDomainNames[domain])}</span>
                    <span
                      className="hidden min-w-0 max-w-full truncate text-xs font-normal text-muted-foreground sm:inline"
                      title={summary}
                    >
                      {summary}
                    </span>
                    <span className="flex items-center gap-2 justify-self-end text-xs font-normal text-muted-foreground tabular-nums">
                      {applicable.length
                        ? t("applicableDevices", { count: applicable.length })
                        : t("parametersNotApplicable")}
                      <ChevronDown
                        className={`size-4 transition-transform ${open ? "rotate-180" : ""}`}
                        aria-hidden="true"
                      />
                    </span>
                  </Button>
                </CollapsibleTrigger>
                <CollapsibleContent className="border-t">
                  {narrowed && (
                    <div className="flex justify-end bg-primary/5 px-4 py-1 sm:px-5">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setFindingFocus(null)}
                      >
                        {t("clearGroup")}
                      </Button>
                    </div>
                  )}
                  <div className="divide-y">
                    {domainAssignments.map((a) => {
                      const source = profileOf(a);
                      const decision = decisions.get(a.decision_key);
                      const legacyGroups = decision
                        ? []
                        : impl.network_context?.groups.filter((g) =>
                            g.asset_ids.some((id) => a.asset_ids.includes(id)),
                          ) || [];
                      const title = assignmentLabel(decision, legacyGroups, w);
                      const effective = source
                        ? planningProfile(source, a)
                        : undefined;
                      const values = effective
                        ? configurationFields(effective, w)
                        : [];
                      const advisory = impl.advice.filter(
                        (item) =>
                          item.decision_key === a.decision_key &&
                          !item.finding_codes?.length,
                      );
                      const settings = [
                        ...(a.hostname_from_device_name
                          ? [t("namesAsHostnames")]
                          : []),
                        ...(a.port_selection_source === "confirmed_connections"
                          ? [t("confirmedPorts")]
                          : []),
                        ...(a.device_targets?.length
                          ? [
                              t("deviceParameters", {
                                count: a.device_targets.length,
                              }),
                            ]
                          : []),
                      ];
                      return (
                        <article
                          key={a.decision_key}
                          className="space-y-2.5 px-4 py-3 sm:px-5"
                        >
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1 text-sm">
                              <p className="font-medium">
                                {title || t("groupParameters")}
                              </p>
                              <p className="text-xs text-muted-foreground tabular-nums">
                                {t("devices", { count: a.asset_ids.length })}
                              </p>
                            </div>
                            {can && source && (
                              <Button
                                variant="outline"
                                size="sm"
                                onClick={() =>
                                  edit(
                                    a.decision_key,
                                    a.asset_ids.find((id) => narrowed?.has(id)),
                                  )
                                }
                              >
                                <Settings2
                                  className="size-3.5"
                                  aria-hidden="true"
                                />
                                {t("settings")}
                              </Button>
                            )}
                          </div>
                          {settings.length > 0 && (
                            <p className="text-xs leading-relaxed text-muted-foreground">
                              {settings.join(" · ")}
                            </p>
                          )}
                          <ParameterFields fields={values.slice(0, 4)} />
                          {source && !settings.length && !values.length && (
                            <p className="text-sm text-warning">
                              {t("noParameters")}
                            </p>
                          )}
                          <details className="text-xs text-muted-foreground">
                            <summary className="w-fit cursor-pointer rounded focus-visible:outline-ring">
                              {t(
                                values.length > 4
                                  ? "moreParameters"
                                  : "profileSource",
                              )}
                            </summary>
                            <div className="mt-2 flex flex-wrap items-center gap-2">
                              {can &&
                              candidate &&
                              (decision?.options.length || 0) > 1 ? (
                                <ProfileSelector
                                  decision={decision!}
                                  selected={profileKey(
                                    a.profile_id,
                                    a.profile_revision,
                                  )}
                                  onChoose={choose}
                                />
                              ) : (
                                <span>
                                  {source?.name || a.profile_name} · r
                                  {a.profile_revision}
                                </span>
                              )}
                            </div>
                            <div className="mt-2">
                              <ParameterFields fields={values.slice(4)} />
                            </div>
                          </details>
                          <PlanAdviceDetails
                            advice={advisory}
                            references={impl.references}
                          />
                        </article>
                      );
                    })}
                    {unassigned.map((decision) => (
                      <article
                        key={decision.decision_key}
                        className="space-y-2.5 px-4 py-3 sm:px-5"
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1 text-sm">
                            <p className="font-medium">
                              {assignmentLabel(decision, [], w) ||
                                t("groupParameters")}
                            </p>
                            <p className="text-xs text-muted-foreground tabular-nums">
                              {t("devices", {
                                count: decision.asset_ids.length,
                              })}
                            </p>
                          </div>
                          {decision.options.length ? (
                            <ProfileSelector
                              decision={decision}
                              disabled={!can}
                              onChoose={choose}
                            />
                          ) : (
                            <p className="text-xs text-warning">
                              {t("noProfile")}
                            </p>
                          )}
                        </div>
                        <PlanAdviceDetails
                          advice={impl.advice.filter(
                            (item) =>
                              item.decision_key === decision.decision_key &&
                              !item.finding_codes?.length,
                          )}
                          references={impl.references}
                        />
                      </article>
                    ))}
                    {!domainAssignments.length && !unassigned.length && (
                      <p className="px-4 py-3 text-sm text-muted-foreground sm:px-5">
                        {t(
                          applicable.length
                            ? "pendingProfile"
                            : "parametersNotApplicable",
                        )}
                      </p>
                    )}
                  </div>
                </CollapsibleContent>
              </Collapsible>
            );
          })}
        </div>
      </section>
      <Sheet
        open={!!editingAssignment && !!editingProfile}
        onOpenChange={(value) => {
          if (!value) setEditing(null);
        }}
      >
        <SheetContent
          className="w-full gap-0 sm:max-w-3xl"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (previousFocus.current?.isConnected)
              previousFocus.current.focus();
            else parametersHeading.current?.focus();
          }}
        >
          <SheetHeader className="border-b px-5 py-4 pr-11">
            <SheetTitle>
              {editingAssignment
                ? w(...planDomainNames[editingAssignment.domain])
                : ""}
            </SheetTitle>
            <SheetDescription>
              {t("devices", {
                count: editingAssignment?.asset_ids.length || 0,
              })}
            </SheetDescription>
          </SheetHeader>
          {editingAssignment && editingProfile && (
            <PlanTargetEditor
              key={editingAssignment.decision_key}
              assignment={editingAssignment}
              initialAsset={editing?.assetId}
              profile={editingProfile}
              plan={active}
              queryKey={[...queryKey, workspace.revision]}
              w={w}
              onSave={(value) => {
                updateAssignment(value);
                setEditing(null);
              }}
            />
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}

function assignmentLabel(
  decision: S["FabricPlanDecision"] | undefined,
  legacyGroups: S["FabricPlanNetworkGroup"][],
  w: W,
) {
  const unique = (items: (string | null | undefined)[]) =>
    [...new Set(items.filter(Boolean))].join(" / ");
  const model =
    decision?.model_name || unique(legacyGroups.map((g) => g.model_name));
  const plane = unique(
    decision?.plane_names || legacyGroups.map((g) => g.plane_name),
  );
  const role = decision?.role || unique(legacyGroups.flatMap((g) => g.roles));
  return [plane, role ? roleName(role, w) : undefined, model]
    .filter(Boolean)
    .join(" · ");
}

function ProfileSelector({
  decision,
  disabled,
  selected,
  onChoose,
}: {
  decision: S["FabricPlanDecision"];
  disabled?: boolean;
  selected?: string;
  onChoose: (key: string, value: string) => void;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  return (
    <Select
      value={selected || ""}
      disabled={disabled}
      onValueChange={(v) => onChoose(decision.decision_key, v)}
    >
      <SelectTrigger
        className="w-full max-w-sm sm:w-64"
        aria-label={t("chooseProfile")}
      >
        <SelectValue placeholder={t("chooseProfile")} />
      </SelectTrigger>
      <SelectContent>
        {decision.options.map((p) => (
          <SelectItem
            key={profileKey(p.profile_id, p.revision)}
            value={profileKey(p.profile_id, p.revision)}
          >
            {p.name} · r{p.revision}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function ParameterFields({
  fields,
}: {
  fields: { label: string; value: string }[];
}) {
  if (!fields.length) return null;
  return (
    <dl className="flex flex-wrap gap-x-5 gap-y-2 text-xs">
      {fields.map(({ label, value }, index) => (
        <div
          key={`${label}:${index}`}
          className="flex min-w-0 flex-wrap items-baseline gap-x-1.5"
        >
          <dt className="text-muted-foreground">{label}</dt>
          <dd className="font-medium break-words">{value}</dd>
        </div>
      ))}
    </dl>
  );
}
