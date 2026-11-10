import { AddressSpace } from "./AddressSpace";
import { Placements } from "./Placements";
import "./workspace-i18n";
import "./relation-i18n";
import "./endpoint-i18n";
import { useEffect, useRef } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { GitBranch, ArrowUpRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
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
import { ErrorNotice, DateValue } from "../admin/common";
import { useCatalogScope } from "./catalog-api";
import { CatalogRows } from "./CatalogTables";
import { CIName, AssetPicker, RelationshipTime } from "./RelationshipControls";
import { Connections } from "./Connections";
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
      <Tabs
        value={
          ["components", "connections", "placements", "address-space"].includes(
            params.get("view") || "",
          )
            ? params.get("view")!
            : "components"
        }
        onValueChange={(v) => update("view", v)}
      >
        <TabsList
          variant="line"
          className="max-w-full justify-start overflow-x-auto [&_[data-slot=tabs-trigger]]:flex-none"
        >
          <TabsTrigger value="components">{t("cmw.components")}</TabsTrigger>
          <TabsTrigger value="connections">{t("cmw.connections")}</TabsTrigger>
          <TabsTrigger value="placements">{t("cmw.placements")}</TabsTrigger>
          <TabsTrigger value="address-space">{t("ipam.title")}</TabsTrigger>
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
        <TabsContent value="connections" className="space-y-5">
          <AssetPicker
            value={asset}
            onChange={(id) => update("asset_id", id)}
          />
          {asset ? (
            <Connections key={asset} assetId={asset} />
          ) : (
            <p className="text-sm text-muted-foreground">
              {t("cmw.chooseFirst")}
            </p>
          )}
        </TabsContent>
        <TabsContent value="placements" className="space-y-5">
          <AssetPicker
            value={params.get("rack_id") || ""}
            assetType="rack"
            onChange={(id) => update("rack_id", id)}
          />
          {params.get("rack_id") ? (
            <Placements
              key={params.get("rack_id")!}
              assetId={params.get("rack_id")!}
              rack
            />
          ) : (
            <p className="text-sm text-muted-foreground">
              {t("place.chooseRack")}
            </p>
          )}
        </TabsContent>
        <TabsContent value="address-space" className="pt-4">
          <AddressSpace />
        </TabsContent>
      </Tabs>
    </div>
  );
}
