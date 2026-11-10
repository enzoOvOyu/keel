import "./realization-i18n";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useForm, useWatch } from "react-hook-form";
import {
  useQuery,
  useMutation,
  useQueryClient,
  useInfiniteQuery,
} from "@tanstack/react-query";
import { Link2, Unlink, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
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
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice, Field, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useAsset, useCommandHeaders } from "./api";
import { CatalogRows } from "./CatalogTables";
type Expected = components["schemas"]["CmdbComponentExpectationStatus"];
type Realization = components["schemas"]["CmdbComponentRealization"];

export function ComponentExpectations({ assetId }: { assetId: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [times, setTimes] = useState<{ valid_at?: string; known_at?: string }>(
    {},
  );
  const [cursor, setCursor] = useState<string>();
  const [linkCursor, setLinkCursor] = useState<string>();
  const [action, setAction] = useState<{
    expected?: Expected;
    link?: Realization;
  }>();
  const form = useForm({ defaultValues: { valid_at: "", known_at: "" } });
  const canEdit =
    engineering.data?.permissions.includes("cmdb.assets.update") &&
    !times.valid_at &&
    !times.known_at;
  const expected = useQuery({
    queryKey: ["cmdb", ...scope, "expectations", assetId, times, cursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/component-expectations", {
          params: { path: { assetId }, query: { ...times, cursor, limit: 25 } },
        }),
      ),
  });
  const links = useQuery({
    queryKey: ["cmdb", ...scope, "realizations", assetId, times, linkCursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/component-realizations", {
          params: {
            path: { assetId },
            query: { ...times, cursor: linkCursor, limit: 25 },
          },
        }),
      ),
  });
  return (
    <section className="space-y-4 border-b pb-6">
      <div>
        <h2 className="flex items-center gap-2 font-semibold">
          <Link2 className="size-4 text-muted-foreground" />
          {t("real.title")}
        </h2>
        <p className="mt-1 max-w-3xl text-sm text-muted-foreground">
          {t("real.help")}
        </p>
      </div>
      <details className="rounded-lg border p-3">
        <summary className="cursor-pointer text-sm font-medium">
          {t("real.history")}
        </summary>
        <form
          className="mt-3 flex flex-wrap items-end gap-3"
          onSubmit={form.handleSubmit((v) => {
            setTimes({
              valid_at: v.valid_at
                ? new Date(v.valid_at).toISOString()
                : undefined,
              known_at: v.known_at
                ? new Date(v.known_at).toISOString()
                : undefined,
            });
            setCursor(undefined);
            setLinkCursor(undefined);
          })}
        >
          <Field label={t("hw.validAt")}>
            <Input type="datetime-local" {...form.register("valid_at")} />
          </Field>
          <Field label={t("hw.knownAt")}>
            <Input type="datetime-local" {...form.register("known_at")} />
          </Field>
          <Button variant="outline">{t("hw.search")}</Button>
          <Button
            type="button"
            variant="ghost"
            onClick={() => {
              form.reset();
              setTimes({});
              setCursor(undefined);
              setLinkCursor(undefined);
            }}
          >
            {t("real.current")}
          </Button>
        </form>
      </details>
      <ErrorNotice
        error={expected.error}
        retry={() => void expected.refetch()}
      />
      {expected.isPending ? (
        <Skeleton className="h-24" />
      ) : expected.data?.items.length ? (
        <CatalogRows
          items={expected.data.items}
          columns={[
            {
              accessorKey: "template_path",
              header: t("real.template"),
              cell: ({ row }) => (
                <div className="min-w-48">
                  <span className="font-medium">
                    {row.original.component_type.toUpperCase()}
                  </span>
                  <p className="max-w-64 whitespace-normal break-all text-xs text-muted-foreground">
                    {row.original.template_path}
                  </p>
                </div>
              ),
            },
            { accessorKey: "quantity", header: t("real.expected") },
            { accessorKey: "realized_count", header: t("real.linked") },
            {
              accessorKey: "unlinked_count",
              header: t("real.unlinked"),
              cell: ({ row }) => (
                <Badge variant="outline">{row.original.unlinked_count}</Badge>
              ),
            },
            {
              id: "action",
              header: t("real.action"),
              cell: ({ row }) => (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!canEdit || row.original.unlinked_count === 0}
                  title={!canEdit ? t("real.readonly") : undefined}
                  onClick={() => setAction({ expected: row.original })}
                >
                  <Link2 />
                  {t("real.connect")}
                </Button>
              ),
            },
          ]}
        />
      ) : (
        !expected.isError && (
          <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
            {t("real.empty")}
          </p>
        )
      )}
      <div className="flex gap-2">
        {cursor && (
          <Button variant="ghost" onClick={() => setCursor(undefined)}>
            {t("cm.first")}
          </Button>
        )}
        {expected.data?.has_more && (
          <Button
            variant="outline"
            onClick={() => setCursor(expected.data?.next_cursor || undefined)}
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      <ErrorNotice error={links.error} retry={() => void links.refetch()} />
      {!!links.data?.items.length && (
        <>
          <h3 className="text-sm font-medium">{t("real.links")}</h3>
          <CatalogRows
            items={links.data.items}
            columns={[
              {
                id: "component",
                header: t("cm.name"),
                cell: ({ row }) => (
                  <span className="block min-w-48 max-w-72 whitespace-normal break-all font-medium">
                    {row.original.component_display_name ||
                      t("real.unavailable")}
                  </span>
                ),
              },
              {
                accessorKey: "valid_from",
                header: t("real.since"),
                cell: ({ row }) => (
                  <DateValue value={row.original.valid_from} />
                ),
              },
              {
                id: "evidence",
                header: t("hw.evidence"),
                cell: ({ row }) => (
                  <span className="block min-w-48 max-w-64 whitespace-normal break-all text-xs">
                    {row.original.provenance[0]?.evidence_ref}
                  </span>
                ),
              },
              {
                id: "action",
                header: t("real.action"),
                cell: ({ row }) => (
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={!canEdit}
                    title={!canEdit ? t("real.readonly") : undefined}
                    onClick={() => setAction({ link: row.original })}
                  >
                    <Unlink />
                    {t("real.disconnect")}
                  </Button>
                ),
              },
            ]}
          />
        </>
      )}
      <div className="flex gap-2">
        {linkCursor && (
          <Button variant="ghost" onClick={() => setLinkCursor(undefined)}>
            {t("cm.first")}
          </Button>
        )}
        {links.data?.has_more && (
          <Button
            variant="outline"
            onClick={() => setLinkCursor(links.data?.next_cursor || undefined)}
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      <Sheet
        open={!!action}
        onOpenChange={(open) => {
          if (!open) setAction(undefined);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {t(action?.link ? "real.disconnect" : "real.connect")}
            </SheetTitle>
            <SheetDescription>
              {t(action?.link ? "real.closeHelp" : "real.connectHelp")}
            </SheetDescription>
          </SheetHeader>
          {action && (
            <RealizationForm
              assetId={assetId}
              {...action}
              done={() => {
                setAction(undefined);
                void cache.invalidateQueries({ queryKey: ["cmdb"] });
              }}
            />
          )}
        </SheetContent>
      </Sheet>
    </section>
  );
}
function RealizationForm({
  assetId,
  expected,
  link,
  done,
}: {
  assetId: string;
  expected?: Expected;
  link?: Realization;
  done: () => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const asset = useAsset(assetId);
  const headers = useCommandHeaders();
  const form = useForm({
    defaultValues: { component_id: "", reason: "", evidence_ref: "" },
  });
  const selectedComponent = useWatch({
    control: form.control,
    name: "component_id",
  });
  const choices = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "realization-choices", assetId],
    enabled: !!expected,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/components", {
          params: {
            path: { assetId },
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const mutation = useMutation({
    mutationFn: async (v: {
      component_id: string;
      reason: string;
      evidence_ref: string;
    }) => {
      const body = link
        ? { reason: v.reason, evidence_ref: v.evidence_ref }
        : { ...v, expectation_id: expected!.expectation_id };
      const h = {
        ...headers({ body, revision: asset.data?.revision }),
        "If-Match": String(asset.data!.revision),
      };
      if (link)
        return unwrap(
          await api.POST(
            "/cmdb/assets/{assetId}/component-realizations/{realizationId}/close",
            {
              params: {
                path: { assetId, realizationId: link.realization_id },
                header: h,
              },
              body: { reason: v.reason, evidence_ref: v.evidence_ref },
            },
          ),
        );
      return unwrap(
        await api.POST("/cmdb/assets/{assetId}/component-realizations", {
          params: { path: { assetId }, header: h },
          body: { ...v, expectation_id: expected!.expectation_id },
        }),
      );
    },
    onSuccess: () => {
      toast.success(t("real.saved"));
      done();
    },
  });
  const items =
    choices.data?.pages
      .flatMap((p) => p.items)
      .filter(
        (c) =>
          c.component_type === expected?.component_type &&
          (!expected.component_model_revision_id ||
            c.model_revision_id === expected.component_model_revision_id),
      ) || [];
  return (
    <form
      className="space-y-4 p-6"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <ErrorNotice error={asset.error} retry={() => void asset.refetch()} />
      {expected && (
        <>
          <div className="rounded-lg border bg-muted/30 p-3 text-sm">
            <p className="font-medium">
              {expected.component_type.toUpperCase()} · {expected.template_path}
            </p>
            <p className="mt-1 text-muted-foreground">
              {t("real.remaining", { count: expected.unlinked_count })}
            </p>
          </div>
          <ErrorNotice
            error={choices.error}
            retry={() => void choices.refetch()}
          />
          <Field
            label={t("real.hardware")}
            error={!!form.formState.errors.component_id}
          >
            <Select
              value={selectedComponent}
              onValueChange={(v) =>
                form.setValue("component_id", v, { shouldValidate: true })
              }
            >
              <SelectTrigger aria-label={t("real.hardware")}>
                <SelectValue placeholder={t("real.select")} />
              </SelectTrigger>
              <SelectContent>
                {items.map((item) => (
                  <SelectItem key={item.ci_id} value={item.ci_id}>
                    {item.display_name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <input
              type="hidden"
              {...form.register("component_id", { required: !!expected })}
            />
          </Field>
          {!choices.isPending && !items.length && (
            <p className="text-sm text-muted-foreground">{t("real.noMatch")}</p>
          )}
          {choices.hasNextPage && (
            <Button
              type="button"
              variant="outline"
              disabled={choices.isFetchingNextPage}
              onClick={() => void choices.fetchNextPage()}
            >
              {t("cm.next")}
            </Button>
          )}
        </>
      )}
      <Field label={t("real.reason")} error={!!form.formState.errors.reason}>
        <Input
          {...form.register("reason", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <Field
        label={t("hw.evidence")}
        error={!!form.formState.errors.evidence_ref}
      >
        <Input
          {...form.register("evidence_ref", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <ErrorNotice error={mutation.error} />
      {mutation.isError && (
        <Button
          type="button"
          variant="ghost"
          onClick={() => void asset.refetch()}
        >
          {t("real.refresh")}
        </Button>
      )}
      <Button disabled={mutation.isPending || !asset.data}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t(link ? "real.disconnect" : "real.connect")}
      </Button>
    </form>
  );
}
