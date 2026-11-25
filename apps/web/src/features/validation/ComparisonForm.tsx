import { useRef, useState } from "react";
import { useInfiniteQuery, useMutation, useQuery } from "@tanstack/react-query";
import { ArrowLeft, ArrowRight, Check, Play } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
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
import { Textarea } from "@keel/ui/components/textarea";
import { cn } from "@keel/ui/lib/utils";
import { Link, useNavigate, useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { DateValue, ErrorNotice } from "../admin/common";
import {
  CoverageMatrix,
  CoverageStrip,
  SourceDetails,
  useProfileList,
} from "./Results";
import {
  headingValue,
  lifecyclePath,
  newRequestKey,
  PageHeading,
  QueryMessage,
  runPath,
  Surface,
  useCopy,
  useLabel,
  useValidationScope,
  writeHeaders,
} from "./shared";

type Schema = components["schemas"];
type Baseline = Schema["LifecycleBaseline"];
type Request = Schema["LifecycleCreate"];
type Kind = Baseline["kind"];
type Type = Request["comparison_type"];
type Domain = Schema["LifecycleDomain"];

const typeSources: Record<
  Type,
  { left: Kind[]; right: Kind[]; linked?: boolean }
> = {
  planned_observed: {
    left: ["kickoff_release"],
    right: ["cmdb_revision", "fabric_delivery", "provision_delivery"],
  },
  expected_observed: {
    left: ["cmdb_revision", "kickoff_release"],
    right: ["cmdb_revision", "fabric_delivery", "provision_delivery"],
  },
  desired_operational: {
    left: ["fabric_changeset"],
    right: ["fabric_changeset"],
    linked: true,
  },
  baseline_installed: {
    left: ["provision_baseline"],
    right: ["provision_baseline"],
    linked: true,
  },
  before_after: {
    left: ["provision_operation"],
    right: ["provision_operation"],
    linked: true,
  },
  revision_as_of: {
    left: ["cmdb_revision", "as_of"],
    right: ["cmdb_revision", "as_of"],
  },
  cross_stage: {
    left: ["kickoff_release"],
    right: ["fabric_delivery", "provision_delivery", "cmdb_revision"],
  },
};

function defaultBaselines(type: Type): [Baseline, Baseline] {
  const source = typeSources[type];
  const layers: Partial<Record<Type, [Baseline["layer"], Baseline["layer"]]>> =
    {
      planned_observed: ["planned", "observed"],
      expected_observed: ["expected", "observed"],
      desired_operational: ["desired", "operational"],
      baseline_installed: ["target", "installed"],
      before_after: ["before", "after"],
      cross_stage: ["planned", "observed"],
    };
  const [left, right] = layers[type] ?? [];
  return [
    { kind: source.left[0], layer: left },
    { kind: source.right[0], layer: right },
  ];
}

const assetTypes = [
  "server",
  "switch",
  "rack",
  "compute_tray",
  "switch_tray",
  "power_shelf",
  "rack_scale_system",
  "storage_appliance",
  "pdu",
  "ups",
] as const;
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/i;
const splitIDs = (value: string) =>
  Array.from(
    new Set(
      value
        .trim()
        .split(/[\s,，]+/)
        .filter(Boolean),
    ),
  );
const validIDs = (ids: string[]) =>
  ids.length <= 1000 && ids.every((id) => uuid.test(id));
const baselineReady = (side: Baseline) =>
  side.kind === "as_of" ? !!side.valid_at && !!side.known_at : !!side.id;

export function ComparisonForm() {
  const scope = useValidationScope();
  const [params] = useSearchParams();
  const previousId = params.get("previous_run_id");
  const previous = useQuery({
    queryKey: [...scope.key, "run", previousId],
    enabled: !!previousId && scope.permissions.includes("validation.run"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}", {
          params: { path: { run_id: previousId! } },
          signal,
        }),
      ),
  });
  const t = useCopy();
  if (!scope.permissions.includes("validation.run"))
    return (
      <div role="alert" className="text-sm">
        {t("runDenied")}
      </div>
    );
  if (previousId && !previous.data)
    return (
      <QueryMessage
        pending={previous.isPending}
        error={previous.error}
        retry={() => void previous.refetch()}
      />
    );
  return (
    <ComparisonSteps
      key={previous.data?.id ?? "new"}
      previous={previous.data}
    />
  );
}

function ComparisonSteps({ previous }: { previous?: Schema["LifecycleRun"] }) {
  const scope = useValidationScope();
  const t = useCopy();
  const label = useLabel();
  const { t: i18n } = useTranslation();
  const steps = i18n("validation.steps", { returnObjects: true }) as string[];
  const navigate = useNavigate();
  const profiles = useProfileList();
  const initial = previous?.request;
  const [step, setStep] = useState(0);
  const [type, setType] = useState<Type>(
    initial?.comparison_type ?? "planned_observed",
  );
  const [profileId, setProfileId] = useState(initial?.profile_revision_id);
  const [domains, setDomains] = useState<Domain[] | undefined>(
    initial?.domains,
  );
  const [left, setLeft] = useState<Baseline>(
    initial?.left_baseline ?? defaultBaselines(type)[0],
  );
  const [right, setRight] = useState<Baseline>(
    initial?.right_baseline ?? defaultBaselines(type)[1],
  );
  const [assetsText, setAssetsText] = useState(
    initial?.scope.asset_ids?.join("\n") ?? "",
  );
  const [componentsText, setComponentsText] = useState(
    initial?.scope.component_ids?.join("\n") ?? "",
  );
  const [types, setTypes] = useState<string[]>(
    initial?.scope.asset_types ?? [],
  );
  const [rackId, setRackId] = useState(initial?.scope.rack_id ?? "");
  const key = useRef<{ body: string; id: string }>(undefined);

  const availableProfiles = (profiles.data?.items ?? []).filter(
    (item) => item.comparison_type === type,
  );
  const profile =
    availableProfiles.find((item) => item.revision_id === profileId) ??
    availableProfiles[0];
  const selectedDomains = domains ?? profile?.domains ?? [];
  const compatibleDomains = selectedDomains.filter((item) =>
    profile?.domains.includes(item),
  );
  const domainsValid =
    compatibleDomains.length > 0 &&
    compatibleDomains.length === selectedDomains.length;
  const selectedScope: Request["scope"] = {};
  const assetIDs = splitIDs(assetsText);
  const componentIDs = splitIDs(componentsText);
  if (assetIDs.length) selectedScope.asset_ids = assetIDs;
  if (componentIDs.length) selectedScope.component_ids = componentIDs;
  if (types.length) selectedScope.asset_types = types;
  if (rackId.trim()) selectedScope.rack_id = rackId.trim();
  const scopeReady =
    validIDs(assetIDs) &&
    validIDs(componentIDs) &&
    (!selectedScope.rack_id || uuid.test(selectedScope.rack_id));
  const pairedRight = typeSources[type].linked
    ? { ...right, id: left.id }
    : right;
  const input: Request = {
    comparison_type: type,
    scope: selectedScope,
    left_baseline: left,
    right_baseline: pairedRight,
    domains: compatibleDomains,
    profile_revision_id: profile?.revision_id,
  };

  const preflight = useMutation({
    mutationFn: async (body: Request) =>
      unwrap(
        await api.POST("/validation/lifecycle/comparisons/preflight", {
          params: { header: csrfHeaders() },
          body,
        }),
      ),
  });
  const save = useMutation({
    mutationFn: async (body: Request) => {
      const encoded = JSON.stringify(body);
      if (key.current?.body !== encoded)
        key.current = { body: encoded, id: newRequestKey() };
      const header = writeHeaders(key.current.id);
      if (previous) {
        return unwrap(
          await api.POST(
            "/validation/lifecycle/comparisons/{run_id}/recompare",
            {
              params: { path: { run_id: previous.id }, header },
              body,
            },
          ),
        );
      }
      return unwrap(
        await api.POST("/validation/lifecycle/comparisons", {
          params: { header },
          body,
        }),
      );
    },
    onSuccess: (run) => navigate(runPath(run.id)),
  });

  function chooseType(next: Type) {
    if (next === type) return;
    setType(next);
    setProfileId(undefined);
    setDomains(undefined);
    const [nextLeft, nextRight] = defaultBaselines(next);
    setLeft(nextLeft);
    setRight(nextRight);
  }
  function advance() {
    if (step === 3) preflight.mutate(input);
    if (step === 5) save.mutate(input);
    else setStep((current) => current + 1);
  }
  const nextAllowed = [
    scopeReady,
    !!profile,
    baselineReady(left) && baselineReady(pairedRight),
    domainsValid,
    preflight.data?.can_run ?? false,
    preflight.data?.can_run ?? false,
  ][step];
  return (
    <div className="space-y-5">
      <PageHeading
        title={t(previous ? "recompare" : "newRun")}
        description={
          previous && (
            <Link
              className="text-primary hover:underline"
              to={runPath(previous.id)}
            >
              {t("previousRun")} · {headingValue(previous.id)}
            </Link>
          )
        }
      />
      <Surface>
        <ol
          className="grid grid-cols-2 gap-2 border-b px-4 py-4 sm:grid-cols-3 lg:grid-cols-6"
          aria-label={t("comparisonSteps")}
        >
          {steps.map((name, index) => (
            <li
              key={name}
              aria-current={step === index ? "step" : undefined}
              className={cn(
                "flex min-w-0 items-center gap-2 rounded-md border px-2.5 py-2 text-xs",
                step === index
                  ? "border-primary/25 bg-primary/5 font-semibold text-primary"
                  : "border-transparent text-muted-foreground",
              )}
            >
              <span className="flex size-5 shrink-0 items-center justify-center rounded-full bg-muted text-xs tabular-nums">
                {index < step ? <Check size={13} aria-hidden /> : index + 1}
              </span>
              <span className="break-words">{name}</span>
            </li>
          ))}
        </ol>
        <section
          className="min-h-60 space-y-4 px-4 py-5 sm:px-6"
          aria-label={steps[step]}
        >
          {step === 0 && (
            <div className="max-w-3xl space-y-4">
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="lifecycle-assets">{t("chooseAssets")}</Label>
                  <Textarea
                    id="lifecycle-assets"
                    rows={3}
                    value={assetsText}
                    onChange={(event) => setAssetsText(event.target.value)}
                    placeholder={t("chooseAssetsHint")}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="lifecycle-components">
                    {t("chooseComponents")}
                  </Label>
                  <Textarea
                    id="lifecycle-components"
                    rows={3}
                    value={componentsText}
                    onChange={(event) => setComponentsText(event.target.value)}
                    placeholder={t("chooseComponentsHint")}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="lifecycle-rack">{t("rack")}</Label>
                  <Input
                    id="lifecycle-rack"
                    value={rackId}
                    onChange={(event) => setRackId(event.target.value)}
                    placeholder={t("optionalId")}
                  />
                </div>
              </div>
              <fieldset>
                <legend className="mb-2 text-sm font-medium">
                  {t("assetTypes")}
                </legend>
                <div className="flex flex-wrap gap-3">
                  {assetTypes.map((assetType) => (
                    <label
                      key={assetType}
                      className="flex min-h-8 items-center gap-2 rounded-md border px-2.5 text-sm"
                    >
                      <Checkbox
                        checked={types.includes(assetType)}
                        onCheckedChange={(checked) =>
                          setTypes((items) =>
                            checked
                              ? [...items, assetType]
                              : items.filter((item) => item !== assetType),
                          )
                        }
                      />
                      {label("asset", assetType)}
                    </label>
                  ))}
                </div>
              </fieldset>
              <p className="text-sm text-muted-foreground">
                {Object.keys(selectedScope).length
                  ? t("objectScope", {
                      assets: assetIDs.length,
                      components: componentIDs.length,
                    })
                  : t("allAssets")}
              </p>
              {!scopeReady && (
                <p className="text-sm text-destructive" role="alert">
                  {t("invalidIds")}
                </p>
              )}
            </div>
          )}
          {step === 1 && (
            <>
              <QueryMessage
                pending={profiles.isPending}
                error={profiles.error}
                retry={() => void profiles.refetch()}
              />
              <div
                className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3"
                role="group"
                aria-label={t("type")}
              >
                {(Object.keys(typeSources) as Type[]).map((item) => (
                  <Button
                    key={item}
                    variant="outline"
                    aria-pressed={type === item}
                    className={cn(
                      "h-auto min-h-12 justify-start whitespace-normal px-3 py-2 text-left",
                      type === item &&
                        "border-primary/35 bg-primary/5 text-primary",
                    )}
                    onClick={() => chooseType(item)}
                  >
                    {label("types", item)}
                  </Button>
                ))}
              </div>
              {profile && (
                <div className="grid max-w-lg gap-2">
                  <Label htmlFor="lifecycle-profile">{t("profile")}</Label>
                  <Select
                    value={profile.revision_id}
                    onValueChange={(id) => {
                      setProfileId(id);
                      setDomains(undefined);
                    }}
                  >
                    <SelectTrigger id="lifecycle-profile" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {availableProfiles.map((item) => (
                        <SelectItem
                          key={item.revision_id}
                          value={item.revision_id}
                        >
                          {item.label} · {item.rule_set_revision}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              )}
              {profiles.data && !profile && (
                <p className="text-sm text-warning">{t("noProfiles")}</p>
              )}
            </>
          )}
          {step === 2 && (
            <div className="grid gap-4 lg:grid-cols-2">
              <BaselineChoice
                side="left"
                baseline={left}
                kinds={typeSources[type].left}
                onChange={setLeft}
              />
              {typeSources[type].linked ? (
                <Surface title={t("right")}>
                  <div className="grid gap-3 p-4 text-sm">
                    <p className="text-muted-foreground">{t("pairedSource")}</p>
                    <div>
                      <Badge variant="outline">
                        {label("sources", right.kind)}
                      </Badge>
                    </div>
                    {left.id && (
                      <code className="break-all text-xs">{left.id}</code>
                    )}
                    {type === "desired_operational" ? (
                      <Select
                        value={right.layer ?? "operational"}
                        onValueChange={(layer: "applied" | "operational") =>
                          setRight({ ...right, layer })
                        }
                      >
                        <SelectTrigger
                          aria-label={t("right")}
                          className="w-full"
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="operational">
                            {label("sources", "operational")}
                          </SelectItem>
                          <SelectItem value="applied">
                            {label("sources", "applied")}
                          </SelectItem>
                        </SelectContent>
                      </Select>
                    ) : (
                      <span>{label("sources", right.layer)}</span>
                    )}
                  </div>
                </Surface>
              ) : (
                <BaselineChoice
                  side="right"
                  baseline={right}
                  kinds={typeSources[type].right}
                  onChange={setRight}
                />
              )}
            </div>
          )}
          {step === 3 && (
            <fieldset>
              <legend className="mb-3 text-sm font-medium">
                {t("domains")}
              </legend>
              <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
                {profile?.domains.map((domain) => (
                  <label
                    key={domain}
                    className="flex min-h-12 items-center gap-3 rounded-lg border px-3 text-sm"
                  >
                    <Checkbox
                      checked={compatibleDomains.includes(domain)}
                      onCheckedChange={(checked) => {
                        const next = checked
                          ? [...compatibleDomains, domain]
                          : compatibleDomains.filter((item) => item !== domain);
                        setDomains(next);
                      }}
                    />
                    {label("domains", domain)}
                  </label>
                ))}
              </div>
            </fieldset>
          )}
          {(step === 4 || step === 5) && (
            <>
              <QueryMessage
                pending={preflight.isPending}
                error={preflight.error}
                retry={() => preflight.mutate(input)}
              />
              {preflight.data && (
                <div className="space-y-4">
                  <CoverageStrip coverage={preflight.data.coverage} />
                  {preflight.data.issues.length > 0 && (
                    <Surface title={t("blockers")}>
                      <ul className="list-disc space-y-2 px-8 py-4 text-sm text-warning">
                        {preflight.data.issues.map((issue, index) => (
                          <li key={index}>{issue}</li>
                        ))}
                      </ul>
                    </Surface>
                  )}
                  {step === 4 ? (
                    <CoverageMatrix domains={preflight.data.domains} />
                  ) : (
                    <>
                      <div className="grid gap-4 lg:grid-cols-2">
                        <SourceDetails
                          title={t("left")}
                          source={preflight.data.left_source}
                        />
                        <SourceDetails
                          title={t("right")}
                          source={preflight.data.right_source}
                        />
                      </div>
                      <div className="flex flex-wrap gap-2 text-sm">
                        <Badge variant="outline">{label("types", type)}</Badge>
                        <Badge variant="outline">
                          {t("ruleSet")} · {preflight.data.rule_set_revision}
                        </Badge>
                        {preflight.data.rule_count !== undefined && (
                          <Badge variant="outline">
                            {t("ruleCount")} · {preflight.data.rule_count}
                          </Badge>
                        )}
                      </div>
                    </>
                  )}
                </div>
              )}
            </>
          )}
          <ErrorNotice error={save.error} />
        </section>
        <footer className="flex items-center justify-between gap-3 border-t px-4 py-3 sm:px-6">
          {step === 0 ? (
            <Button asChild variant="ghost">
              <Link to={lifecyclePath}>{t("overview")}</Link>
            </Button>
          ) : (
            <Button
              variant="outline"
              disabled={save.isPending}
              onClick={() => setStep((current) => current - 1)}
            >
              <ArrowLeft />
              {t("back")}
            </Button>
          )}
          <Button
            disabled={!nextAllowed || save.isPending || preflight.isPending}
            onClick={advance}
          >
            {step === 5 ? <Play /> : <ArrowRight />}
            {t(
              step === 5
                ? "run"
                : step === 3
                  ? "preflight"
                  : step === 4
                    ? "review"
                    : "next",
            )}
          </Button>
        </footer>
      </Surface>
    </div>
  );
}

function localTime(value?: string) {
  if (!value) return "";
  const date = new Date(value);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
    .toISOString()
    .slice(0, 16);
}

function BaselineChoice({
  side,
  baseline,
  kinds,
  onChange,
}: {
  side: "left" | "right";
  baseline: Baseline;
  kinds: Kind[];
  onChange: (baseline: Baseline) => void;
}) {
  const scope = useValidationScope();
  const t = useCopy();
  const label = useLabel();
  const sources = useInfiniteQuery({
    queryKey: [...scope.key, "sources", baseline.kind],
    enabled: baseline.kind !== "as_of",
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/sources", {
          params: {
            query: { kind: baseline.kind, cursor: pageParam, limit: 30 },
          },
          signal,
        }),
      ),
    getNextPageParam: (page) => (page.has_more ? page.next_cursor : undefined),
  });
  const items = sources.data?.pages.flatMap((page) => page.items) ?? [];
  const selected = items.find((item) => item.id === baseline.id);
  return (
    <Surface title={t(side)}>
      <div className="space-y-3 p-4">
        {kinds.length > 1 && (
          <div className="grid gap-2">
            <Label htmlFor={`lifecycle-${side}-kind`}>{t("source")}</Label>
            <Select
              value={baseline.kind}
              onValueChange={(kind: Kind) =>
                onChange({ kind, layer: baseline.layer })
              }
            >
              <SelectTrigger id={`lifecycle-${side}-kind`} className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {kinds.map((kind) => (
                  <SelectItem key={kind} value={kind}>
                    {label("sources", kind)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        )}
        {baseline.kind === "as_of" ? (
          <div className="grid gap-3 sm:grid-cols-2">
            {(["valid_at", "known_at"] as const).map((field) => (
              <div className="grid gap-1.5" key={field}>
                <Label htmlFor={`lifecycle-${side}-${field}`}>
                  {t(field === "valid_at" ? "validAt" : "knownAt")}
                </Label>
                <Input
                  id={`lifecycle-${side}-${field}`}
                  type="datetime-local"
                  value={localTime(baseline[field])}
                  onChange={(event) => {
                    const value = event.target.value;
                    onChange({
                      ...baseline,
                      [field]: value
                        ? new Date(value).toISOString()
                        : undefined,
                    });
                  }}
                />
              </div>
            ))}
          </div>
        ) : (
          <>
            <QueryMessage
              pending={sources.isPending}
              error={sources.error}
              retry={() => void sources.refetch()}
            />
            {sources.data && items.length === 0 && !baseline.id && (
              <p className="text-sm text-muted-foreground">
                {t("noBaselines")}
              </p>
            )}
            {(items.length > 0 || baseline.id) && (
              <div className="grid gap-2">
                <Label htmlFor={`lifecycle-${side}-baseline`}>
                  {t("selectBaseline")}
                </Label>
                <Select
                  value={baseline.id}
                  onValueChange={(id) => onChange({ ...baseline, id })}
                >
                  <SelectTrigger
                    id={`lifecycle-${side}-baseline`}
                    className="w-full min-w-0"
                  >
                    <SelectValue placeholder={t("selectBaseline")} />
                  </SelectTrigger>
                  <SelectContent>
                    {baseline.id && !selected && (
                      <SelectItem value={baseline.id}>
                        {headingValue(baseline.id)}
                      </SelectItem>
                    )}
                    {items.flatMap((item) =>
                      item.id
                        ? [
                            <SelectItem value={item.id} key={item.id}>
                              {uuid.test(item.label)
                                ? label("sources", item.kind)
                                : item.label}
                              {" · "}
                              <DateValue
                                value={item.captured_at ?? item.known_at}
                              />
                              {" · "}
                              {headingValue(item.id)}
                            </SelectItem>,
                          ]
                        : [],
                    )}
                  </SelectContent>
                </Select>
              </div>
            )}
            {sources.hasNextPage && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => void sources.fetchNextPage()}
                disabled={sources.isFetchingNextPage}
              >
                {t("nextPage")}
              </Button>
            )}
          </>
        )}
      </div>
    </Surface>
  );
}
