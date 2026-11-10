import "./installation-i18n";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useForm, useWatch } from "react-hook-form";
import { Plus, Wrench, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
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
type Slot = components["schemas"]["CmdbPhysicalSlot"];
type Installation = components["schemas"]["CmdbComponentInstallation"];
type Action =
  | { mode: "slot" }
  | { mode: "install"; slot: Slot }
  | { mode: "remove"; installation: Installation };
export function Installations({ assetId }: { assetId: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const cache = useQueryClient();
  const engineering = useEngineering();
  const [action, setAction] = useState<Action>();
  const [cursor, setCursor] = useState<string>();
  const [historyCursor, setHistoryCursor] = useState<string>();
  const [times, setTimes] = useState<{ valid_at?: string; known_at?: string }>(
    {},
  );
  const form = useForm({ defaultValues: { valid_at: "", known_at: "" } });
  const canEdit = engineering.data?.permissions.includes("cmdb.assets.update");
  const slots = useQuery({
    queryKey: ["cmdb", ...scope, "slots", assetId, cursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/slots", {
          params: { path: { assetId }, query: { cursor, limit: 25 } },
        }),
      ),
  });
  const installations = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "installations",
      assetId,
      times,
      historyCursor,
    ],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/component-installations", {
          params: {
            path: { assetId },
            query: { ...times, cursor: historyCursor, limit: 25 },
          },
        }),
      ),
  });
  return (
    <section className="space-y-4 border-t pt-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 font-semibold">
            <Wrench className="size-4 text-muted-foreground" />
            {t("inst.title")}
          </h2>
          <p className="mt-1 max-w-3xl text-sm text-muted-foreground">
            {t("inst.help")}
          </p>
        </div>
        <Button
          variant="outline"
          disabled={!canEdit}
          title={!canEdit ? t("real.readonly") : undefined}
          onClick={() => setAction({ mode: "slot" })}
        >
          <Plus />
          {t("inst.slot")}
        </Button>
      </div>
      <ErrorNotice error={slots.error} retry={() => void slots.refetch()} />
      {slots.isPending ? (
        <Skeleton className="h-24" />
      ) : slots.data?.items.length ? (
        <CatalogRows
          items={slots.data.items}
          columns={[
            { accessorKey: "slot_name", header: t("inst.name") },
            { accessorKey: "slot_type", header: t("inst.type") },
            { accessorKey: "position", header: t("inst.position") },
            {
              id: "types",
              header: t("inst.supported"),
              cell: ({ row }) =>
                row.original.supported_component_types
                  .join(" · ")
                  .toUpperCase(),
            },
            {
              id: "action",
              header: t("real.action"),
              cell: ({ row }) => (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!canEdit}
                  onClick={() =>
                    setAction({ mode: "install", slot: row.original })
                  }
                >
                  {t("inst.install")}
                </Button>
              ),
            },
          ]}
        />
      ) : (
        !slots.isError && (
          <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
            {t("inst.empty")}
          </p>
        )
      )}
      <div className="flex gap-2">
        {cursor && (
          <Button variant="ghost" onClick={() => setCursor(undefined)}>
            {t("cm.first")}
          </Button>
        )}
        {slots.data?.has_more && (
          <Button
            variant="outline"
            onClick={() => setCursor(slots.data?.next_cursor || undefined)}
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      <h3 className="text-sm font-semibold">{t("inst.records")}</h3>
      <details className="rounded-lg border p-3">
        <summary className="cursor-pointer text-sm">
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
            setHistoryCursor(undefined);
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
              setHistoryCursor(undefined);
            }}
          >
            {t("real.current")}
          </Button>
        </form>
      </details>
      <ErrorNotice
        error={installations.error}
        retry={() => void installations.refetch()}
      />
      {installations.data?.items.length ? (
        <CatalogRows
          items={installations.data.items}
          columns={[
            { accessorKey: "slot_name", header: t("inst.name") },
            {
              accessorKey: "component_display_name",
              header: t("real.hardware"),
              cell: ({ row }) => (
                <span className="block min-w-48 max-w-64 whitespace-normal break-all">
                  {row.original.component_display_name}
                </span>
              ),
            },
            {
              id: "time",
              header: t("inst.since"),
              cell: ({ row }) => <DateValue value={row.original.valid_from} />,
            },
            {
              id: "evidence",
              header: t("hw.evidence"),
              cell: ({ row }) => (
                <span className="block min-w-40 max-w-64 whitespace-normal break-all text-xs">
                  {row.original.evidence_ref}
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
                  disabled={!canEdit || !!times.valid_at || !!times.known_at}
                  onClick={() =>
                    setAction({ mode: "remove", installation: row.original })
                  }
                >
                  {t("inst.remove")}
                </Button>
              ),
            },
          ]}
        />
      ) : (
        !installations.isPending &&
        !installations.isError && (
          <p className="text-sm text-muted-foreground">{t("inst.noInstall")}</p>
        )
      )}
      <div className="flex gap-2">
        {historyCursor && (
          <Button variant="ghost" onClick={() => setHistoryCursor(undefined)}>
            {t("cm.first")}
          </Button>
        )}
        {installations.data?.has_more && (
          <Button
            variant="outline"
            onClick={() =>
              setHistoryCursor(installations.data?.next_cursor || undefined)
            }
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      <Sheet
        open={!!action}
        onOpenChange={(v) => {
          if (!v) setAction(undefined);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {t(
                action?.mode === "slot"
                  ? "inst.slot"
                  : action?.mode === "remove"
                    ? "inst.remove"
                    : "inst.install",
              )}
            </SheetTitle>
            <SheetDescription>{t("inst.formHelp")}</SheetDescription>
          </SheetHeader>
          {action && (
            <InstallationForm
              assetId={assetId}
              action={action}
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
function InstallationForm({
  assetId,
  action,
  done,
}: {
  assetId: string;
  action: Action;
  done: () => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const asset = useAsset(assetId);
  const headers = useCommandHeaders();
  const form = useForm({
    defaultValues: {
      slot_name: "",
      slot_type: "",
      position: "",
      component_type: "gpu",
      parent_ci_id: "root",
      component_id: "",
      replacement: "",
      reason: "",
      evidence_ref: "",
    },
  });
  const values = useWatch({ control: form.control });
  const hardware = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "installation-hardware", assetId],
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
    enabled: action.mode !== "remove",
  });
  const current = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "installation-current", assetId],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/component-installations", {
          params: {
            path: { assetId },
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    enabled: action.mode === "install",
  });
  const items = hardware.data?.pages.flatMap((p) => p.items) || [];
  const occupant =
    action.mode === "install"
      ? current.data?.pages
          .flatMap((p) => p.items)
          .find((p) => p.slot_id === action.slot.ci_id)
      : undefined;
  const mutation = useMutation({
    mutationFn: async (
      v: Record<
        | "slot_name"
        | "slot_type"
        | "position"
        | "component_type"
        | "parent_ci_id"
        | "component_id"
        | "replacement"
        | "reason"
        | "evidence_ref",
        string
      >,
    ) => {
      const h = {
        ...headers({
          action,
          v,
          revision: asset.data?.revision,
          occupant: occupant?.component_id,
        }),
        "If-Match": String(asset.data!.revision),
      };
      if (action.mode === "slot")
        return unwrap(
          await api.POST("/cmdb/assets/{assetId}/slots", {
            params: { path: { assetId }, header: h },
            body: {
              slot_name: v.slot_name,
              slot_type: v.slot_type,
              position: v.position,
              parent_ci_id:
                v.parent_ci_id === "root" ? assetId : v.parent_ci_id,
              supported_component_types: v.component_type
                .split(",")
                .map((s) => s.trim()),
              evidence_ref: v.evidence_ref,
            },
          }),
        );
      if (action.mode === "remove")
        return unwrap(
          await api.POST(
            "/cmdb/assets/{assetId}/component-installations/{installationId}/close",
            {
              params: {
                path: {
                  assetId,
                  installationId: action.installation.installation_id,
                },
                header: h,
              },
              body: { reason: v.reason, evidence_ref: v.evidence_ref },
            },
          ),
        );
      return unwrap(
        await api.POST("/cmdb/assets/{assetId}/component-installations", {
          params: { path: { assetId }, header: h },
          body: {
            component_ci_id: v.component_id,
            slot_ci_id: action.slot.ci_id,
            fact_state: "observed",
            source_ref: v.evidence_ref,
            ...(occupant
              ? { replaces_component_ci_id: occupant.component_id }
              : {}),
          },
        }),
      );
    },
    onSuccess: () => {
      toast.success(t("inst.saved"));
      done();
    },
  });
  const selector = (
    name: "component_id" | "parent_ci_id",
    label: string,
    options: { id: string; name: string }[],
    required: boolean,
  ) => (
    <Field label={label} error={!!form.formState.errors[name]}>
      <Select
        value={values[name]}
        onValueChange={(v) => form.setValue(name, v, { shouldValidate: true })}
      >
        <SelectTrigger aria-label={label}>
          <SelectValue placeholder={t("real.select")} />
        </SelectTrigger>
        <SelectContent>
          {options.map((o) => (
            <SelectItem key={o.id} value={o.id}>
              {o.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <input type="hidden" {...form.register(name, { required })} />
    </Field>
  );
  return (
    <form
      className="space-y-4 p-6"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <ErrorNotice error={asset.error} />
      <ErrorNotice
        error={hardware.error}
        retry={() => void hardware.refetch()}
      />
      <ErrorNotice error={current.error} retry={() => void current.refetch()} />
      {action.mode === "slot" && (
        <>
          <Field label={t("inst.name")}>
            <Input {...form.register("slot_name", { required: true })} />
          </Field>
          <Field label={t("inst.type")}>
            <Input
              {...form.register("slot_type", { required: true })}
              placeholder="PCIe / SXM / DIMM"
            />
          </Field>
          <Field label={t("inst.position")}>
            <Input {...form.register("position")} />
          </Field>
          <Field label={t("inst.supported")}>
            <Select
              value={values.component_type}
              onValueChange={(v) => form.setValue("component_type", v)}
            >
              <SelectTrigger aria-label={t("inst.supported")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {[
                  "cpu",
                  "gpu",
                  "memory",
                  "nic",
                  "hca",
                  "dpu",
                  "nvswitch",
                  "pcie_switch",
                  "drive",
                  "storage_controller",
                  "psu",
                  "fan",
                  "optic",
                  "board",
                  "tray_module",
                  "other",
                ].map((kind) => (
                  <SelectItem key={kind} value={kind}>
                    {kind.toUpperCase()}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          {selector(
            "parent_ci_id",
            t("inst.parent"),
            [
              { id: "root", name: asset.data?.display_name || t("hw.host") },
              ...items.map((c) => ({ id: c.ci_id, name: c.display_name })),
            ],
            true,
          )}
        </>
      )}
      {action.mode === "install" && (
        <>
          <p className="rounded-lg border bg-muted/30 p-3 font-medium">
            {action.slot.slot_name}
          </p>
          {selector(
            "component_id",
            t("real.hardware"),
            items
              .filter(
                (c) =>
                  action.slot.supported_component_types.includes(
                    c.component_type,
                  ) && c.ci_id !== occupant?.component_id,
              )
              .map((c) => ({ id: c.ci_id, name: c.display_name })),
            true,
          )}
          {occupant && (
            <p className="rounded-lg border p-3 text-sm">
              {t("inst.replacing")}: {occupant.component_display_name}
            </p>
          )}
          {current.hasNextPage && (
            <Button
              type="button"
              variant="outline"
              onClick={() => void current.fetchNextPage()}
            >
              {t("inst.loadOccupants")}
            </Button>
          )}
        </>
      )}
      {hardware.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          onClick={() => void hardware.fetchNextPage()}
        >
          {t("cm.next")}
        </Button>
      )}
      {action.mode === "remove" && (
        <>
          <p className="text-sm">
            {action.installation.slot_name} ·{" "}
            {action.installation.component_display_name}
          </p>
          <Field label={t("real.reason")}>
            <Input {...form.register("reason", { required: true })} />
          </Field>
        </>
      )}
      <Field label={t("hw.evidence")}>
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
          onClick={() => {
            void asset.refetch();
            void current.refetch();
          }}
        >
          {t("real.refresh")}
        </Button>
      )}
      <Button
        disabled={
          mutation.isPending ||
          !asset.data ||
          (action.mode === "install" &&
            (current.isPending || current.isError || !!current.hasNextPage))
        }
      >
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t(
          action.mode === "slot"
            ? "inst.slot"
            : action.mode === "remove"
              ? "inst.remove"
              : "inst.confirm",
        )}
      </Button>
    </form>
  );
}
