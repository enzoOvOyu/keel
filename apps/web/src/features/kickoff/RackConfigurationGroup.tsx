import { useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { publicationLabel } from "../cmdb/catalog-version";
import { newPlanningID } from "./interactive-api";

type S = components["schemas"];
type Target = S["CmdbBulkModelBindingCreate"]["items"][number];
type Receipt = { model: string; height: number } | { error: string };

export function RackConfigurationGroup({
  items,
  initialItem,
  close,
  updated,
  refresh,
  refreshing,
}: {
  items: S["KickoffRuleResult"][];
  initialItem?: string;
  close: () => void;
  updated: () => void;
  refresh?: () => void;
  refreshing: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const project = scope.data?.project_id;
  const deployment = scope.data?.deployment_id || undefined;
  const canWrite = scope.data?.permissions.includes("cmdb.assets.update");
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<string[]>([]);
  const [revision, setRevision] = useState("");
  const [detail, setDetail] = useState(initialItem);
  const [receipts, setReceipts] = useState<Record<string, Receipt>>({});
  const attempts = useRef(new Map<string, string>());
  const racks = useQuery({
    queryKey: ["cmdb", "rack-configuration-assets", project, deployment],
    enabled: !!project,
    queryFn: async () => {
      const assets = new Map<string, S["CmdbAsset"]>();
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/assets", {
            params: {
              query: {
                project_id: project!,
                deployment_id: deployment,
                asset_type: "rack",
                limit: 200,
                cursor,
              },
            },
          }),
        );
        for (const asset of page.items) assets.set(asset.asset_id, asset);
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return assets;
    },
  });
  const catalog = useQuery({
    queryKey: ["cmdb", "rack-configuration-catalog", project, deployment],
    enabled: !!project && !!canWrite,
    queryFn: async () => {
      const options = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/catalog", {
            params: {
              query: {
                model_type: "rack",
                state: "published",
                limit: 200,
                cursor,
              },
            },
          }),
        );
        for (const entry of page.items) {
          const rev = entry.revision;
          const height = rev?.specification.infrastructure?.rack_height_u;
          if (rev?.state === "published" && height != null)
            options.push({
              id: rev.model_revision_id,
              revision: rev,
              name: entry.model.model_name,
              height,
            });
        }
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return options.sort(
        (a, b) => a.height - b.height || a.name.localeCompare(b.name),
      );
    },
  });
  const rows = items
    .map((item) => {
      const id = item.entity_ref;
      const asset = racks.data?.get(id);
      const receipt = receipts[id];
      const saved = receipt && "model" in receipt ? receipt : undefined;
      const existing = catalog.data?.find(
        (option) => option.id === asset?.model_revision_id,
      );
      return {
        id,
        asset,
        receipt,
        saved,
        name:
          asset?.display_name || item.preparation_context?.display_name || id,
        model: saved?.model ?? asset?.model_name,
        height: saved?.height ?? existing?.height,
        snapshotPending:
          !!asset?.model_revision_id &&
          asset.model_revision_id !==
            item.preparation_context?.model_revision_id,
        ready: !!asset && !asset.model_revision_id && !saved,
      };
    })
    .sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }));
  const visible = rows.filter((row) =>
    [row.name, row.model].some((value) =>
      value?.toLowerCase().includes(search.trim().toLowerCase()),
    ),
  );
  const eligible = visible.filter((row) => row.ready);
  const selectedRows = eligible.filter((row) => selected.includes(row.id));
  const current = rows.find((row) => row.id === detail);
  const boundRack = current?.asset?.model_revision_id ? current.id : undefined;
  const geometry = useQuery({
    queryKey: [
      "cmdb",
      "rack-configuration-geometry",
      project,
      deployment,
      boundRack,
    ],
    enabled: !!boundRack,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/racks/{rackId}/geometry", {
          params: { path: { rackId: boundRack! } },
        }),
      ).data,
  });
  const choice = catalog.data?.find((option) => option.id === revision);
  const savedCount = rows.filter((row) => row.saved).length;
  const needsSnapshot = rows.some((row) => row.snapshotPending);
  const failedCount = rows.filter(
    (row) => row.receipt && "error" in row.receipt,
  ).length;
  const save = useMutation({
    mutationFn: async ({
      option,
      targets,
    }: {
      option: NonNullable<typeof choice>;
      targets: Target[];
    }) => {
      let changed = false;
      try {
        for (let start = 0; start < targets.length; start += 200) {
          const batch = targets.slice(start, start + 200);
          const body = { model_revision_id: option.id, items: batch };
          const identity = JSON.stringify(body);
          const requestKey = attempts.current.get(identity) ?? newPlanningID();
          attempts.current.set(identity, requestKey);
          const result = unwrap(
            await api.POST("/cmdb/assets/model-bindings/bulk", {
              params: {
                header: { ...csrfHeaders(), "Idempotency-Key": requestKey },
              },
              body,
            }),
          );
          attempts.current.delete(identity);
          const success = new Set(
            result.items
              .filter((row) => row.status === "succeeded")
              .map((row) => row.item_id),
          );
          const next = Object.fromEntries(
            result.items.map((row) => [
              row.item_id,
              success.has(row.item_id)
                ? { model: option.name, height: option.height }
                : {
                    error:
                      row.message ||
                      row.error_code ||
                      w("保存失败", "Save failed"),
                  },
            ]),
          );
          setReceipts((previous) => ({ ...previous, ...next }));
          setSelected((previous) => previous.filter((id) => !success.has(id)));
          changed ||= success.size > 0;
        }
      } finally {
        if (changed) updated();
        else void racks.refetch();
      }
    },
  });

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) close();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-5xl">
        <SheetHeader>
          <SheetTitle>
            {w(
              "选择机柜配置与 U 容量",
              "Choose rack configuration and U capacity",
            )}
          </SheetTitle>
          <SheetDescription>
            {w(
              `${rows.length} 个机柜 · 按已确认容量或精确型号整组选择`,
              `${rows.length} racks · Select a model by confirmed capacity or exact enclosure`,
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-4 px-4 pb-4">
          <ErrorNotice error={racks.error || catalog.error || save.error} />
          {canWrite && (
            <Button variant="outline" size="sm" asChild>
              <Link to="/cmdb/models">
                {w(
                  "在型号库维护规格",
                  "Edit specifications in the model catalog",
                )}
              </Link>
            </Button>
          )}
          <div className="flex flex-wrap items-end gap-3">
            <label className="grid flex-1 gap-1 text-sm">
              {w("筛选机柜", "Filter racks")}
              <Input
                value={search}
                disabled={save.isPending}
                onChange={(event) => {
                  setSearch(event.target.value);
                  setSelected([]);
                }}
                placeholder={w("机柜名称或型号", "Rack name or model")}
              />
            </label>
            {canWrite && (
              <>
                <div className="grid gap-1 text-sm">
                  {w("批量机柜配置", "Batch rack configuration")}
                  <Select
                    value={revision}
                    disabled={save.isPending || catalog.isPending}
                    onValueChange={setRevision}
                  >
                    <SelectTrigger
                      aria-label={w("批量机柜配置", "Batch rack configuration")}
                    >
                      <SelectValue
                        placeholder={w(
                          "选择已发布配置",
                          "Choose published configuration",
                        )}
                      />
                    </SelectTrigger>
                    <SelectContent>
                      {catalog.data?.map((option) => (
                        <SelectItem key={option.id} value={option.id}>
                          {option.height}U · {option.name} ·{" "}
                          {publicationLabel(option.revision, i18n.language)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                <Button
                  disabled={
                    !choice ||
                    !selectedRows.length ||
                    save.isPending ||
                    racks.isFetching
                  }
                  onClick={() => {
                    if (choice)
                      save.mutate({
                        option: choice,
                        targets: selectedRows.map((row) => ({
                          asset_id: row.id,
                          revision: row.asset!.revision,
                        })),
                      });
                  }}
                >
                  {save.isPending
                    ? w("正在保存…", "Saving…")
                    : w(
                        `保存选中 ${selectedRows.length} 个机柜`,
                        `Save ${selectedRows.length} selected racks`,
                      )}
                </Button>
              </>
            )}
          </div>
          <p role="status" className="text-sm text-muted-foreground">
            {w(
              `已选 ${selectedRows.length} · 已保存 ${savedCount} · 失败 ${failedCount}`,
              `Selected ${selectedRows.length} · Saved ${savedCount} · Failed ${failedCount}`,
            )}
          </p>
          {refreshing && (
            <p role="status" className="text-sm text-muted-foreground">
              {w(
                "正在更新 Topology 工程快照…",
                "Updating the Topology engineering snapshot…",
              )}
            </p>
          )}
          {refresh && needsSnapshot && !refreshing && (
            <Button
              variant="outline"
              size="sm"
              onClick={refresh}
              disabled={save.isPending}
            >
              {w(
                "将已保存型号同步到 Topology",
                "Sync saved configurations to Topology",
              )}
            </Button>
          )}
          {canWrite && catalog.data?.length === 0 && (
            <p className="text-sm">
              {w(
                "型号库暂无带 U 容量的已发布机柜配置。",
                "No published rack configurations with U capacity are available.",
              )}
            </p>
          )}
          {!canWrite && (
            <p className="text-sm">
              {w(
                "补录需要资产修改权限。",
                "Asset update permission is required.",
              )}
            </p>
          )}
          <div className="max-h-[55vh] overflow-auto rounded-lg border">
            <table className="w-full text-left text-sm">
              <thead className="sticky top-0 bg-background">
                <tr className="border-b">
                  {canWrite && (
                    <th className="p-2">
                      <Checkbox
                        aria-label={w(
                          "选择筛选结果中未绑定的机柜",
                          "Select unbound filtered racks",
                        )}
                        checked={
                          eligible.length > 0 &&
                          selectedRows.length === eligible.length
                            ? true
                            : selectedRows.length
                              ? "indeterminate"
                              : false
                        }
                        disabled={save.isPending || !eligible.length}
                        onCheckedChange={(check) =>
                          setSelected(check ? eligible.map((r) => r.id) : [])
                        }
                      />
                    </th>
                  )}
                  <th className="p-2">{w("机柜", "Rack")}</th>
                  <th className="p-2">{w("当前型号", "Current model")}</th>
                  <th className="p-2">{w("U 容量", "U capacity")}</th>
                  <th className="p-2">{w("状态", "Status")}</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((row) => (
                  <tr key={row.id} className="border-b last:border-0">
                    {canWrite && (
                      <td className="p-2">
                        <Checkbox
                          aria-label={row.name}
                          disabled={save.isPending || !row.ready}
                          checked={row.ready && selected.includes(row.id)}
                          onCheckedChange={(check) =>
                            setSelected((old) =>
                              check
                                ? [...old, row.id]
                                : old.filter((id) => id !== row.id),
                            )
                          }
                        />
                      </td>
                    )}
                    <td className="p-2">
                      <button
                        type="button"
                        className="text-left text-primary underline-offset-4 hover:underline"
                        aria-expanded={detail === row.id}
                        onClick={() =>
                          setDetail(detail === row.id ? undefined : row.id)
                        }
                      >
                        {row.name}
                      </button>
                    </td>
                    <td className="p-2">{row.model || "—"}</td>
                    <td className="p-2">
                      {row.height == null ? "—" : `${row.height}U`}
                    </td>
                    <td className="p-2">
                      {row.receipt && "error" in row.receipt ? (
                        <span role="alert" className="text-destructive">
                          {row.receipt.error}
                        </span>
                      ) : row.saved ? (
                        w("已保存", "Saved")
                      ) : row.ready ? (
                        w("待选择配置", "Configuration needed")
                      ) : row.asset?.model_revision_id ? (
                        row.height == null ? (
                          w("已绑定 · 核对容量", "Bound · review capacity")
                        ) : (
                          w("已绑定", "Bound")
                        )
                      ) : racks.isPending ? (
                        w("正在读取", "Loading")
                      ) : (
                        w("机柜不可用", "Rack unavailable")
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {!visible.length && (
              <p className="p-4 text-sm">
                {w("没有匹配的机柜", "No matching racks")}
              </p>
            )}
          </div>
          {current && (
            <section
              aria-label={w("机柜详情", "Rack details")}
              className="space-y-2 rounded-lg border p-4 text-sm"
            >
              <h3 className="font-medium">{current.name}</h3>
              {current.asset?.model_revision_id && (
                <div className="space-y-1 text-muted-foreground">
                  <p>
                    {current.model || "—"} ·{" "}
                    {geometry.data?.rack_height_u == null
                      ? geometry.isPending
                        ? w("正在读取 U 容量", "Loading U capacity")
                        : w("U 容量待核对", "U capacity needs review")
                      : `${geometry.data.rack_height_u}U`}
                  </p>
                  <p className="break-all">
                    {w("绑定版本", "Bound revision")} ·{" "}
                    {current.asset.model_revision_id}
                  </p>
                  <ErrorNotice error={geometry.error} />
                </div>
              )}
              <Button variant="outline" size="sm" asChild>
                <Link to={`/cmdb/assets/${current.id}`}>
                  {w("核对机柜与绑定版本", "Review the rack and bound version")}
                </Link>
              </Button>
            </section>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
