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
type Decision = S["FabricPlanDecision"];
type ParameterRow = {
  assignment?: Assignment;
  decision?: Decision;
  domain: Domain;
  ids: string[];
};

const profileKey = (id: string, revision: number) => `${id}:${revision}`;
const domainOrder = Object.keys(planDomainNames) as Domain[];

export function PlanResult({
  workspace,
  scope,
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
  scope?: S["FabricPlanScope"];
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
  const { t, i18n } = useTranslation("translation", {
    keyPrefix: "fabricPlan",
  });
  const [params] = useSearchParams();
  const active = candidate?.plan || plan;
  const impl = active?.implementation;
  const parametersHeading = useRef<HTMLHeadingElement>(null);
  const previousFocus = useRef<HTMLElement | null>(null);
  const [editing, setEditing] = useState<{
    key: string;
    assetId?: string;
  } | null>(() => {
    if (!can) return null;
    const assetId = params.get("edit_target");
    const domain = params.get("edit_domain");
    const match =
      assetId &&
      impl?.assignments.find(
        (assignment) =>
          assignment.domain === domain &&
          assignment.asset_ids.includes(assetId),
      );
    return match
      ? { key: match.decision_key, assetId: assetId ?? undefined }
      : null;
  });
  const [openRole, setOpenRole] = useState<string | null>(null);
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
        parametersHeading.current?.focus();
      },
    };
  };
  const editingAssignment = editing ? assignments.get(editing.key) : undefined;
  const editingProfile = editingAssignment
    ? profileOf(editingAssignment)
    : undefined;

  const reviewGroups = (review || impl.implementation_review)?.network_groups;
  const isGroupMatch = (ids: string[], group: { ids: Set<string> }) =>
    ids.some((id) => group.ids.has(id));
  const sourceGroups =
    reviewGroups?.map((g) => ({
      key: g.group_key,
      role: g.role || "",
      ids: new Set(g.asset_ids),
    })) ||
    (impl.network_context?.groups || []).map((g) => ({
      key: g.group_ref,
      role: g.roles.join(" / "),
      ids: new Set(g.asset_ids),
    }));
  const selectedGroup = sourceGroups.find(
    (group) => group.key === params.get("plan_group"),
  );
  const combinedRows: ParameterRow[] = [
    ...impl.assignments.map((a) => ({
      assignment: a,
      decision: decisions.get(a.decision_key),
      domain: a.domain,
      ids: a.asset_ids,
    })),
    ...[...decisions.values()]
      .filter(
        (d) =>
          d.applicability !== "not_applicable" &&
          !assignments.has(d.decision_key),
      )
      .map((d) => ({ decision: d, domain: d.domain, ids: d.asset_ids })),
  ];
  const roles = new Map<
    string,
    { title: string; ids: Set<string>; rows: ParameterRow[] }
  >();
  for (const row of combinedRows) {
    if (
      findingFocus &&
      (row.domain !== findingFocus.domain ||
        !row.ids.some((id) => findingFocus.assets.has(id)))
    )
      continue;
    if (!findingFocus && selectedGroup && !isGroupMatch(row.ids, selectedGroup))
      continue;
    const belonging = sourceGroups.filter((group) =>
      isGroupMatch(row.ids, group),
    );
    const role =
      row.decision?.role ||
      [...new Set(belonging.map((g) => g.role).filter(Boolean))]
        .sort()
        .join(" / ");
    const group = roles.get(role) || {
      title: role ? roleName(role, w) : t("roleUnknown"),
      ids: new Set(),
      rows: [],
    };
    for (const id of row.ids) group.ids.add(id);
    group.rows.push(row);
    roles.set(role, group);
  }

  return (
    <div className="space-y-4">
      <PlanReview
        implementation={impl}
        scope={scope}
        workspace={workspace}
        queryKey={queryKey}
        review={review}
        pending={reviewPending}
        error={reviewError}
        retry={retryReview}
        w={w}
        can={can}
        parameterAction={parameterAction}
        relatedAdvice={relatedAdvice}
        onAddressSaved={onAddressSaved}
      />
      <ErrorNotice error={profileQueries.find((q) => q.error)?.error} />
      <section
        className="overflow-hidden rounded-xl border bg-card"
        aria-labelledby="fabric-plan-parameters"
      >
        <div className="flex items-center justify-between gap-2 border-b px-4 py-3 sm:px-5">
          <h3
            id="fabric-plan-parameters"
            ref={parametersHeading}
            tabIndex={-1}
            className="text-sm font-semibold"
          >
            {t("parameters")}
          </h3>
          {findingFocus && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setFindingFocus(null)}
            >
              {t("clearGroup")}
            </Button>
          )}
        </div>
        <div className="divide-y">
          {[...roles].map(([role, section]) => {
            const open = !!findingFocus || openRole === role;
            return (
              <Collapsible open={open} key={role}>
                <CollapsibleTrigger asChild>
                  <Button
                    variant="ghost"
                    className="flex min-h-12 w-full justify-between gap-2 rounded-none px-4 text-left whitespace-normal data-[state=open]:bg-muted/25 focus-visible:ring-inset sm:px-5"
                    onClick={() => {
                      setFindingFocus(null);
                      setOpenRole(open ? null : role);
                    }}
                  >
                    <span className="min-w-0 break-words">{section.title}</span>
                    <span className="flex items-center gap-2 text-xs font-normal text-muted-foreground tabular-nums">
                      {t("devices", { count: section.ids.size })}
                      <ChevronDown
                        className={`size-4 transition-transform ${open ? "rotate-180" : ""}`}
                        aria-hidden="true"
                      />
                    </span>
                  </Button>
                </CollapsibleTrigger>
                <CollapsibleContent className="divide-y border-t">
                  {[...section.rows]
                    .sort(
                      (a, b) =>
                        domainOrder.indexOf(a.domain) -
                        domainOrder.indexOf(b.domain),
                    )
                    .map((row) => {
                      const a = row.assignment;
                      const decision = row.decision;
                      const key = a?.decision_key || decision!.decision_key;
                      const source = a ? profileOf(a) : undefined;
                      const effective = source
                        ? planningProfile(source, a)
                        : undefined;
                      const values = effective
                        ? configurationFields(effective, w)
                        : [];
                      const advisory = impl.advice.filter(
                        (item) =>
                          item.decision_key === key &&
                          !item.finding_codes?.length,
                      );
                      const switchports =
                        a?.device_targets
                          ?.flatMap(
                            (target) => target.configuration?.ports || [],
                          )
                          .filter((port) => !!port.switchport).length || 0;
                      const settings = [
                        ...(a?.hostname_from_device_name
                          ? [t("namesAsHostnames")]
                          : []),
                        ...(a?.port_selection_source === "confirmed_connections"
                          ? [t("confirmedPorts")]
                          : []),
                        ...(a?.device_targets?.length
                          ? [
                              t("deviceParameters", {
                                count: a.device_targets.length,
                              }),
                            ]
                          : []),
                        ...(switchports
                          ? [t("layer2PortCount", { count: switchports })]
                          : []),
                      ];
                      const narrowed =
                        findingFocus?.assets || selectedGroup?.ids;
                      const name = [
                        w(...planDomainNames[row.domain]),
                        decision?.model_name,
                      ]
                        .filter(Boolean)
                        .join(" · ");
                      return (
                        <article
                          key={key}
                          className="space-y-2.5 px-4 py-3 sm:px-5"
                        >
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                              <p className="text-sm font-medium">{name}</p>
                              {row.ids.length !== section.ids.size && (
                                <span className="text-xs text-muted-foreground tabular-nums">
                                  {t("devices", { count: row.ids.length })}
                                </span>
                              )}
                            </div>
                            {a ? (
                              can &&
                              source && (
                                <Button
                                  variant="outline"
                                  size="sm"
                                  onClick={() =>
                                    edit(
                                      key,
                                      row.ids.find((id) => narrowed?.has(id)),
                                    )
                                  }
                                >
                                  <Settings2
                                    className="size-3.5"
                                    aria-hidden="true"
                                  />
                                  {t("settings")}
                                </Button>
                              )
                            ) : decision && decision.options.length > 0 ? (
                              <ProfileSelector
                                decision={decision}
                                disabled={!can}
                                onChoose={choose}
                              />
                            ) : (
                              <p className="max-w-sm text-xs text-warning">
                                {decision?.requirements[0] &&
                                !i18n.language.startsWith("en")
                                  ? decision.requirements[0]
                                  : t("noProfile")}
                              </p>
                            )}
                          </div>
                          {!!settings.length && (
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
                          {a && (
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
                                decision &&
                                decision.options.length > 1 ? (
                                  <ProfileSelector
                                    decision={decision}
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
                          )}
                          <PlanAdviceDetails
                            advice={advisory}
                            references={impl.references}
                          />
                        </article>
                      );
                    })}
                </CollapsibleContent>
              </Collapsible>
            );
          })}
          {!roles.size && (
            <p className="px-4 py-3 text-sm text-muted-foreground sm:px-5">
              {t("pendingProfile")}
            </p>
          )}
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
              plannedBonds={
                (review || impl.implementation_review)?.planned_bonds
              }
              plan={active}
              workspace={workspace}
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

function ProfileSelector({
  decision,
  disabled,
  selected,
  onChoose,
}: {
  decision: Decision;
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
