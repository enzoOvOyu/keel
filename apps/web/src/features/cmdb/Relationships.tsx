import "./relation-i18n";
import "./workspace-i18n";
import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery, useInfiniteQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import {
  Search,
  GitBranch,
  ChevronDown,
  ArrowUpRight,
  Loader2,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Popover,
  PopoverTrigger,
  PopoverContent,
} from "@keel/ui/components/popover";
import {
  Command,
  CommandInput,
  CommandList,
  CommandItem,
  CommandEmpty,
} from "@keel/ui/components/command";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { Field, ErrorNotice, DateValue } from "../admin/common";
import { useCatalogScope } from "./catalog-api";
import { CatalogRows } from "./CatalogTables";
import { useAsset } from "./api";

export function CIName({ id, asset = false }: { id: string; asset?: boolean }) {
  const scope = useCatalogScope();
  const { t } = useTranslation();
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "ci-label", id],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/ci/{ciId}", { params: { path: { ciId: id } } }),
      ).data,
  });
  if (query.isPending) return <Skeleton className="h-4 w-32" />;
  if (query.isError)
    return (
      <Button
        variant="link"
        className="p-0 text-destructive"
        onClick={() => void query.refetch()}
      >
        {t("cmw.unknownIdentity")}
      </Button>
    );
  return asset ? (
    <Link
      className="block min-w-40 max-w-64 whitespace-normal font-medium hover:text-primary"
      to={"/cmdb/assets/" + id}
    >
      {query.data.display_name}
    </Link>
  ) : (
    <span className="block min-w-48 max-w-64 whitespace-normal break-words font-medium">
      {query.data.display_name}
    </span>
  );
}
export function AssetPicker({
  value,
  onChange,
}: {
  value: string;
  onChange: (id: string) => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [debounced, setDebounced] = useState("");
  const current = useAsset(value || undefined);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(search), 250);
    return () => clearTimeout(timer);
  }, [search]);
  const query = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "relationship-assets", debounced],
    initialPageParam: undefined as string | undefined,
    enabled: open && !!scope[1],
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          params: {
            query: {
              project_id: scope[1]!,
              q: debounced || undefined,
              cursor: pageParam,
              limit: 25,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-label={t("cmw.choose")}
          aria-expanded={open}
          disabled={!scope[1]}
          className="w-full justify-between sm:w-80"
        >
          <span className="truncate">
            {current.data?.display_name ||
              (value
                ? current.isError
                  ? t("cmw.unknownIdentity")
                  : t("cmw.choose")
                : t("cmw.choose"))}
          </span>
          <ChevronDown className="size-4 shrink-0" />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-[min(24rem,calc(100vw-2rem))] p-0"
      >
        <Command shouldFilter={false}>
          <CommandInput
            value={search}
            onValueChange={setSearch}
            placeholder={t("cmw.search")}
          />
          <CommandList>
            <ErrorNotice
              error={query.error}
              retry={() => void query.refetch()}
            />
            {query.isPending ? (
              <div className="p-3">
                <Skeleton className="h-16" />
              </div>
            ) : (
              <>
                <CommandEmpty>{t("cmw.noAssets")}</CommandEmpty>
                {query.data?.pages
                  .flatMap((p) => p.items)
                  .map((asset) => (
                    <CommandItem
                      key={asset.ci_id}
                      value={asset.ci_id}
                      onSelect={() => {
                        onChange(asset.ci_id);
                        setOpen(false);
                      }}
                    >
                      <span className="min-w-0 truncate">
                        {asset.display_name}
                      </span>
                      <span className="ml-auto text-xs text-muted-foreground">
                        {t("cm." + asset.asset_type, {
                          defaultValue: asset.asset_type,
                        })}
                      </span>
                    </CommandItem>
                  ))}
              </>
            )}
          </CommandList>
          {query.hasNextPage && (
            <Button
              variant="ghost"
              disabled={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
            >
              {t("cm.next")}
            </Button>
          )}
        </Command>
      </PopoverContent>
    </Popover>
  );
}
export function Relationships() {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const [params, setParams] = useSearchParams();
  const asset = params.get("asset_id") || "";
  const fact = params.get("fact_state") || "";
  const priorScope = useRef<string | undefined>(undefined);
  const scopeKey = scope.join(":");
  useEffect(() => {
    if (!scope[0] || !scope[1]) return;
    if (priorScope.current !== undefined && priorScope.current !== scopeKey)
      setParams(new URLSearchParams(), { replace: true });
    priorScope.current = scopeKey;
  }, [scopeKey, scope, setParams]);
  const allowed = ["", "planned", "expected", "observed", "verified"];
  const valid = allowed.includes(fact);
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "relations", params.toString()],
    enabled: !!asset && !!scope[1] && valid,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/ci/{ciId}/relationships", {
          params: {
            path: { ciId: asset },
            query: {
              fact_state: (fact || undefined) as
                "planned" | "expected" | "observed" | "verified" | undefined,
              valid_at: params.get("valid_at") || undefined,
              known_at: params.get("known_at") || undefined,
              cursor: params.get("cursor") || undefined,
              limit: 25,
            },
          },
        }),
      ),
  });
  const update = (name: string, value: string) =>
    setParams((p) => {
      const next = new URLSearchParams(p);
      if (value) next.set(name, value);
      else next.delete(name);
      if (name !== "cursor") next.delete("cursor");
      return next;
    });
  return (
    <div className="space-y-6">
      <PageHeader
        title={t("cmw.relationships")}
        description={t("cmw.relationIntro")}
        action={
          asset ? (
            <Button asChild variant="outline">
              <Link to={"/cmdb/assets/" + asset}>
                {t("cmw.detail")}
                <ArrowUpRight />
              </Link>
            </Button>
          ) : undefined
        }
      />
      <Tabs defaultValue="components">
        <TabsList variant="line">
          <TabsTrigger value="components">{t("cmw.components")}</TabsTrigger>
          <TabsTrigger value="connections" disabled title={t("cmw.later")}>
            {t("cmw.connections")}
          </TabsTrigger>
          <TabsTrigger value="placements" disabled title={t("cmw.later")}>
            {t("cmw.placements")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="components" className="space-y-5 pt-4">
          <div className="flex flex-wrap items-center gap-3">
            <AssetPicker
              value={asset}
              onChange={(id) => update("asset_id", id)}
            />
            <Select
              value={fact || "all"}
              onValueChange={(v) => update("fact_state", v === "all" ? "" : v)}
            >
              <SelectTrigger className="w-44" aria-label={t("cm.fact")}>
                <SelectValue placeholder={t("cmw.allFacts")} />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{t("cmw.allFacts")}</SelectItem>
                {["planned", "expected", "observed", "verified"].map((v) => (
                  <SelectItem key={v} value={v}>
                    {t(v === "observed" ? "cm.observedFact" : "cm." + v)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <RelationshipTime
            key={[params.get("valid_at"), params.get("known_at")].join("|")}
            valid={params.get("valid_at") || ""}
            known={params.get("known_at") || ""}
            busy={query.isFetching}
            onSubmit={(valid, known) =>
              setParams((p) => {
                const next = new URLSearchParams(p);
                for (const [key, value] of [
                  ["valid_at", valid],
                  ["known_at", known],
                ])
                  if (value) next.set(key, value);
                  else next.delete(key);
                next.delete("cursor");
                return next;
              })
            }
          />
          {!scope[1] ? (
            <p className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
              {t("cm.needProject")}
            </p>
          ) : !asset ? (
            <div className="rounded-lg border border-dashed p-8">
              <GitBranch className="mb-3 size-5 text-muted-foreground" />
              <h2 className="font-medium">{t("cmw.chooseFirst")}</h2>
              <p className="mt-2 text-sm text-muted-foreground">
                {t("cmw.chooseHelp")}
              </p>
            </div>
          ) : (
            <>
              <ErrorNotice
                error={query.error}
                retry={() => void query.refetch()}
              />
              {!valid ? (
                <p role="alert" className="text-sm text-destructive">
                  {t("p1.formError")}
                </p>
              ) : query.isPending ? (
                <Skeleton className="h-40" />
              ) : query.data?.items.length ? (
                <CatalogRows
                  items={query.data.items}
                  columns={[
                    {
                      id: "component",
                      header: t("rel.from"),
                      cell: ({ row }) => (
                        <CIName id={row.original.from_ci_id} />
                      ),
                    },
                    {
                      id: "parent",
                      header: t("rel.to"),
                      cell: ({ row }) => (
                        <CIName
                          id={row.original.to_ci_id}
                          asset={row.original.to_ci_id === asset}
                        />
                      ),
                    },
                    {
                      id: "type",
                      header: t("rel.type"),
                      cell: ({ row }) =>
                        t("rel." + row.original.relationship_type),
                    },
                    {
                      id: "fact",
                      header: t("cm.fact"),
                      cell: ({ row }) => (
                        <Badge variant="outline">
                          {t(
                            row.original.fact_state === "observed"
                              ? "cm.observedFact"
                              : "cm." + row.original.fact_state,
                          )}
                        </Badge>
                      ),
                    },
                    {
                      id: "valid",
                      header: t("cmw.interval"),
                      cell: ({ row }) => (
                        <div className="min-w-40 text-xs">
                          <DateValue value={row.original.valid_from} />
                          <p className="mt-1 text-muted-foreground">
                            {row.original.valid_to ? (
                              <DateValue value={row.original.valid_to} />
                            ) : (
                              t("cmw.ongoing")
                            )}
                          </p>
                        </div>
                      ),
                    },
                    {
                      id: "recorded",
                      header: t("cmw.recorded"),
                      cell: ({ row }) => (
                        <div className="min-w-40 text-xs">
                          <DateValue value={row.original.recorded_from} />
                          <p className="mt-1 text-muted-foreground">
                            {row.original.recorded_to ? (
                              <DateValue value={row.original.recorded_to} />
                            ) : (
                              t("cmw.ongoing")
                            )}
                          </p>
                        </div>
                      ),
                    },
                    {
                      id: "source",
                      header: t("cmw.source"),
                      cell: ({ row }) => (
                        <div className="min-w-48 max-w-64 whitespace-normal break-all text-xs">
                          <p>{row.original.provenance[0]?.source_system}</p>
                          <p className="mt-1 text-muted-foreground">
                            {row.original.provenance[0]?.evidence_ref}
                          </p>
                        </div>
                      ),
                    },
                  ]}
                />
              ) : (
                !query.isError && (
                  <p className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
                    {t("cmw.empty")}
                  </p>
                )
              )}
              <div className="flex gap-2">
                {params.has("cursor") && (
                  <Button
                    variant="outline"
                    onClick={() => update("cursor", "")}
                  >
                    {t("cm.first")}
                  </Button>
                )}
                {query.data?.has_more && (
                  <Button
                    variant="outline"
                    onClick={() =>
                      update("cursor", query.data?.next_cursor || "")
                    }
                  >
                    {t("cm.next")}
                  </Button>
                )}
              </div>
            </>
          )}
        </TabsContent>
      </Tabs>
    </div>
  );
}
function RelationshipTime({
  valid,
  known,
  onSubmit,
  busy,
}: {
  valid: string;
  known: string;
  onSubmit: (valid: string, known: string) => void;
  busy: boolean;
}) {
  const { t } = useTranslation();
  const local = (value: string) => {
    if (!value || !Number.isFinite(Date.parse(value))) return "";
    const date = new Date(value);
    return new Date(date.getTime() - date.getTimezoneOffset() * 60000)
      .toISOString()
      .slice(0, 16);
  };
  const form = useForm({
    defaultValues: { valid: local(valid), known: local(known) },
  });
  return (
    <form
      className="space-y-3 rounded-lg border bg-surface p-4"
      onSubmit={form.handleSubmit((v) =>
        onSubmit(
          v.valid ? new Date(v.valid).toISOString() : "",
          v.known ? new Date(v.known).toISOString() : "",
        ),
      )}
    >
      <div className="flex flex-wrap items-end gap-3">
        <Field label={t("hw.validAt")}>
          <Input type="datetime-local" {...form.register("valid")} />
        </Field>
        <Field label={t("hw.knownAt")}>
          <Input type="datetime-local" {...form.register("known")} />
        </Field>
        <Button disabled={busy}>
          {busy ? <Loader2 className="animate-spin" /> : <Search />}
          {t("cmw.query")}
        </Button>
        {(valid || known) && (
          <Button
            type="button"
            variant="ghost"
            onClick={() => onSubmit("", "")}
          >
            {t("cmw.current")}
          </Button>
        )}
      </div>
      <p className="text-xs text-muted-foreground">{t("hw.timeHelp")}</p>
    </form>
  );
}
