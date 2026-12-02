import "./ipam-i18n";
import { useState } from "react";
import { useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useForm, useWatch } from "react-hook-form";
import { Plus, Loader2, Network, ArrowLeft } from "lucide-react";
import { toast } from "sonner";
import type { components } from "@keel/api-client/schema";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { Field, ErrorNotice, DateValue, CopyValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useCommandHeaders } from "./api";
import { CatalogRows } from "./CatalogTables";
export function AddressSpace() {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [editing, setEditing] = useState<"domain" | "prefix">();
  const domain = params.get("address_domain_id") || "",
    cursor =
      params.get(domain ? "prefix_cursor" : "domain_cursor") || undefined;
  const canRead = engineering.data?.permissions.includes("cmdb.ipam.read"),
    canWrite = engineering.data?.permissions.includes("cmdb.ipam.manage");
  const domains = useQuery({
    queryKey: ["cmdb", ...scope, "address-domains", cursor],
    enabled: !!canRead && !!scope[1] && !domain,
    queryFn: async () =>
      unwrap(
        await api.GET("/ipam/address-domains", {
          params: { query: { project_id: scope[1]!, cursor } },
        }),
      ),
  });
  const selected = useQuery({
    queryKey: ["cmdb", ...scope, "address-domain", domain],
    enabled: !!canRead && !!domain,
    queryFn: async () =>
      unwrap(
        await api.GET("/ipam/address-domains/{domainId}", {
          params: { path: { domainId: domain } },
        }),
      ).data,
  });
  const prefixes = useQuery({
    queryKey: ["cmdb", ...scope, "prefixes", domain, cursor],
    enabled:
      !!canRead &&
      !!domain &&
      !!selected.data &&
      (!selected.data.project_id || selected.data.project_id === scope[1]),
    queryFn: async () =>
      unwrap(
        await api.GET("/ipam/prefixes", {
          params: { query: { address_domain_id: domain, cursor } },
        }),
      ),
  });
  const change = (key: string, value: string) =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (value) n.set(key, value);
      else n.delete(key);
      if (key === "address_domain_id") n.delete("prefix_cursor");
      return n;
    });
  const done = async () => {
    setEditing(undefined);
    await cache.invalidateQueries({ queryKey: ["cmdb"] });
  };
  if (!scope[1])
    return (
      <p className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
        {t("ipam.needProject")}
      </p>
    );
  if (engineering.isPending) return <Skeleton className="h-40" />;
  if (!canRead)
    return (
      <p className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
        {t("ipam.noRead")}
      </p>
    );
  if (
    domain &&
    selected.data?.project_id &&
    selected.data.project_id !== scope[1]
  )
    return (
      <div className="space-y-3">
        <p className="text-sm text-muted-foreground">
          {t("ipam.contextMismatch")}
        </p>
        <Button
          variant="outline"
          onClick={() => change("address_domain_id", "")}
        >
          {t("ipam.clear")}
        </Button>
      </div>
    );
  const listing = domain ? prefixes : domains;
  return (
    <section className="space-y-5" aria-label={t("ipam.title")}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="max-w-3xl space-y-2">
          {domain && (
            <Button
              variant="ghost"
              size="sm"
              className="-ml-3"
              onClick={() => change("address_domain_id", "")}
            >
              <ArrowLeft />
              {t("ipam.clear")}
            </Button>
          )}
          <p className="text-sm text-muted-foreground">{t("ipam.help")}</p>
        </div>
        <Button
          disabled={!canWrite || (!!domain && !selected.data)}
          onClick={() => setEditing(domain ? "prefix" : "domain")}
        >
          <Plus />
          {t(domain ? "ipam.newPrefix" : "ipam.newDomain")}
        </Button>
      </div>
      {!canWrite && (
        <p className="text-xs text-muted-foreground">{t("ipam.noWrite")}</p>
      )}
      {domain && (
        <>
          <ErrorNotice
            error={selected.error}
            retry={() => void selected.refetch()}
          />
          {selected.isPending ? (
            <Skeleton className="h-20" />
          ) : (
            selected.data && (
              <div className="rounded-lg border bg-card p-4">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-base font-semibold">
                    {selected.data.name}
                  </h2>
                  <Badge variant="outline">
                    {t("ipam." + selected.data.scope_type)}
                  </Badge>
                </div>
                <p className="mt-2 text-xs text-muted-foreground">
                  {t("ipam.vrfColumn")}:{" "}
                  {selected.data.vrf_name || t("ipam.unknown")}
                </p>
                {selected.data.description && (
                  <p className="mt-2 text-sm text-muted-foreground">
                    {selected.data.description}
                  </p>
                )}
              </div>
            )
          )}
        </>
      )}
      <ErrorNotice error={listing.error} retry={() => void listing.refetch()} />
      {(!domain && domains.isPending) ||
      (domain && selected.data && prefixes.isPending) ? (
        <Skeleton className="h-40" />
      ) : domain ? (
        prefixes.data?.items.length ? (
          <CatalogRows
            items={prefixes.data.items}
            columns={[
              {
                id: "prefix",
                header: t("ipam.prefixColumn"),
                cell: ({ row }) => (
                  <div className="flex min-w-44 items-center gap-1">
                    <span className="whitespace-nowrap font-mono text-xs">
                      {row.original.prefix}
                    </span>
                    <CopyValue value={row.original.prefix} />
                  </div>
                ),
              },
              {
                id: "family",
                header: t("ipam.family"),
                cell: ({ row }) => (
                  <Badge variant="outline">
                    {row.original.address_family === "ipv4" ? "IPv4" : "IPv6"}
                  </Badge>
                ),
              },
              {
                id: "gateway",
                header: t("ipam.gatewayColumn"),
                cell: ({ row }) =>
                  row.original.gateway_ip ? (
                    <div className="flex min-w-36 items-center gap-1">
                      <span className="whitespace-nowrap font-mono text-xs">
                        {row.original.gateway_ip}
                      </span>
                      <CopyValue value={row.original.gateway_ip} />
                    </div>
                  ) : (
                    <span className="text-muted-foreground">
                      {t("ipam.unknown")}
                    </span>
                  ),
              },
              {
                id: "time",
                header: t("ipam.effective"),
                cell: ({ row }) => (
                  <div className="min-w-36 text-xs">
                    <DateValue value={row.original.valid_from} />
                    {row.original.valid_from &&
                      new Date(row.original.valid_from) > new Date() && (
                        <p className="text-muted-foreground">
                          {t("ipam.future")}
                        </p>
                      )}
                  </div>
                ),
              },
              {
                id: "description",
                header: t("ipam.description"),
                cell: ({ row }) => (
                  <span className="block min-w-36 max-w-80 whitespace-normal break-words text-sm">
                    {row.original.description || "—"}
                  </span>
                ),
              },
            ]}
          />
        ) : (
          selected.data &&
          !prefixes.isError && <Empty text={t("ipam.emptyPrefixes")} />
        )
      ) : domains.data?.items.length ? (
        <CatalogRows
          items={domains.data.items}
          columns={[
            {
              id: "name",
              header: t("ipam.name"),
              cell: ({ row }) => (
                <div className="min-w-36 max-w-64 whitespace-normal">
                  <Button
                    variant="link"
                    className="h-auto whitespace-normal px-0 text-left"
                    onClick={() =>
                      change(
                        "address_domain_id",
                        row.original.address_domain_id,
                      )
                    }
                  >
                    {row.original.name}
                  </Button>
                  <p className="text-xs text-muted-foreground">
                    {t("ipam." + row.original.scope_type)}
                  </p>
                </div>
              ),
            },
            {
              id: "vrf",
              header: t("ipam.vrfColumn"),
              cell: ({ row }) => (
                <span className="text-sm">
                  {row.original.vrf_name || t("ipam.unknown")}
                </span>
              ),
            },
            {
              id: "description",
              header: t("ipam.description"),
              cell: ({ row }) => (
                <span className="block max-w-96 whitespace-normal text-sm">
                  {row.original.description || "—"}
                </span>
              ),
            },
            {
              id: "actions",
              header: t("p1.actions"),
              cell: ({ row }) => (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    change("address_domain_id", row.original.address_domain_id)
                  }
                >
                  {t("ipam.inspect")}
                </Button>
              ),
            },
          ]}
        />
      ) : (
        !domains.isError && <Empty text={t("ipam.emptyDomains")} />
      )}
      <div className="flex gap-2">
        {cursor && (
          <Button
            variant="outline"
            onClick={() =>
              change(domain ? "prefix_cursor" : "domain_cursor", "")
            }
          >
            {t("cm.first")}
          </Button>
        )}
        {listing.data?.has_more && (
          <Button
            variant="outline"
            onClick={() =>
              change(
                domain ? "prefix_cursor" : "domain_cursor",
                listing.data?.next_cursor || "",
              )
            }
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      <Sheet
        open={!!editing}
        onOpenChange={(v) => {
          if (!v) setEditing(undefined);
        }}
      >
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {t(editing === "prefix" ? "ipam.newPrefix" : "ipam.newDomain")}
            </SheetTitle>
            <SheetDescription>
              {t(editing === "prefix" ? "ipam.prefixHelp" : "ipam.domainHelp")}
            </SheetDescription>
          </SheetHeader>
          <div className="p-5">
            {editing === "domain" ? (
              <DomainForm done={done} />
            ) : (
              editing === "prefix" && (
                <PrefixForm domainId={domain} done={done} />
              )
            )}
          </div>
        </SheetContent>
      </Sheet>
    </section>
  );
}
function Empty({ text }: { text: string }) {
  return (
    <div className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
      <Network className="mb-3 size-5" />
      {text}
    </div>
  );
}
export function DomainForm({
  done,
}: {
  done: (domain: components["schemas"]["CmdbAddressDomain"]) => Promise<void>;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const headers = useCommandHeaders();
  const form = useForm({
    defaultValues: {
      name: "",
      scope: scope[2] ? "deployment" : "project",
      vrf: "",
      description: "",
    },
  });
  const values = useWatch({ control: form.control });
  const mutation = useMutation({
    mutationFn: async (v: {
      name: string;
      scope: string;
      vrf: string;
      description: string;
    }) => {
      const body = {
        name: v.name.trim(),
        scope_type: v.scope as "project" | "deployment",
        project_id: scope[1]!,
        ...(v.scope === "deployment" ? { deployment_id: scope[2]! } : {}),
        vrf_name: v.vrf.trim() || undefined,
        description: v.description,
      };
      return unwrap(
        await api.POST("/ipam/address-domains", {
          params: { header: headers(body) },
          body,
        }),
      );
    },
    onSuccess: async (response) => {
      toast.success(t("ipam.saved"));
      await done(response.data);
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <Field label={t("ipam.name")}>
        <Input
          {...form.register("name", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <Field label={t("ipam.scope")}>
        <Select
          value={values.scope}
          onValueChange={(v) => form.setValue("scope", v)}
        >
          <SelectTrigger aria-label={t("ipam.scope")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="project">{t("ipam.project")}</SelectItem>
            {scope[2] && (
              <SelectItem value="deployment">{t("ipam.deployment")}</SelectItem>
            )}
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("ipam.vrf")}>
        <Input {...form.register("vrf")} />
      </Field>
      <Field label={t("ipam.description")}>
        <Input {...form.register("description")} />
      </Field>
      <ErrorNotice error={mutation.error} />
      <Button disabled={mutation.isPending} type="submit">
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("ipam.save")}
      </Button>
    </form>
  );
}
export function PrefixForm({
  domainId,
  done,
}: {
  domainId: string;
  done: (prefix: components["schemas"]["CmdbPrefix"]) => Promise<void>;
}) {
  const { t } = useTranslation();
  const headers = useCommandHeaders();
  const form = useForm({
    defaultValues: { prefix: "", gateway: "", description: "", effective: "" },
  });
  const mutation = useMutation({
    mutationFn: async (v: {
      prefix: string;
      gateway: string;
      description: string;
      effective: string;
    }) => {
      const body = {
        address_domain_id: domainId,
        prefix: v.prefix.trim(),
        gateway_ip: v.gateway.trim() || undefined,
        description: v.description,
        valid_from: v.effective
          ? new Date(v.effective).toISOString()
          : undefined,
      };
      return unwrap(
        await api.POST("/ipam/prefixes", {
          params: { header: headers(body) },
          body,
        }),
      );
    },
    onSuccess: async (response) => {
      toast.success(t("ipam.saved"));
      await done(response.data);
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <Field label={t("ipam.prefix")}>
        <Input
          placeholder="10.20.0.0/24 · 2001:db8::/64"
          {...form.register("prefix", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <Field label={t("ipam.gateway")}>
        <Input {...form.register("gateway")} />
      </Field>
      <Field label={t("ipam.description")}>
        <Input {...form.register("description")} />
      </Field>
      <details>
        <summary className="cursor-pointer text-sm font-medium">
          {t("ipam.advanced")}
        </summary>
        <div className="mt-3">
          <Field label={t("ipam.effective")}>
            <Input type="datetime-local" {...form.register("effective")} />
          </Field>
        </div>
      </details>
      <ErrorNotice error={mutation.error} />
      <Button disabled={mutation.isPending} type="submit">
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("ipam.save")}
      </Button>
    </form>
  );
}
