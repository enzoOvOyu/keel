import "./i18n";
import "./workspace-i18n";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Search, Warehouse } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "@/routing";
import { api, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import { DateValue, ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { CatalogRows } from "./CatalogTables";

export function SpareInventory() {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [params, setParams] = useSearchParams();
  const scope = useEngineering();
  const project = scope.data?.project_id;
  const deployment = scope.data?.deployment_id ?? undefined;
  const canRead = scope.data?.permissions.includes("cmdb.assets.read");
  const search = params.get("q") ?? "";
  const query = useInfiniteQuery({
    queryKey: [
      "cmdb",
      project,
      deployment,
      scope.data?.permissions,
      "spares",
      search,
    ],
    enabled: !!project && !!canRead,
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          signal,
          params: {
            query: {
              project_id: project!,
              deployment_id: deployment,
              assignment_role: "spare",
              q: search || undefined,
              cursor: pageParam,
              limit: 50,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const assets = query.data?.pages.flatMap((page) => page.items) ?? [];
  const detail = (id: string) =>
    `/cmdb/assets/${id}${deployment ? "?deployment_id=" + deployment : ""}`;

  return (
    <div className="space-y-5">
      <header className="flex items-center gap-3">
        <div className="rounded-lg border bg-card p-2.5 text-primary">
          <Warehouse className="size-5" />
        </div>
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t("cmw.spares")}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "当前项目确认留作备件的资产。",
              "Assets confirmed as spares for this project.",
            )}
          </p>
        </div>
      </header>
      {scope.isPending ? (
        <Skeleton className="h-40 rounded-xl" />
      ) : scope.error ? (
        <ErrorNotice error={scope.error} />
      ) : !canRead ? (
        <p role="alert" className="rounded-xl border bg-card p-5 text-sm">
          {w(
            "当前账号无权查看项目备件。",
            "You do not have access to project spares.",
          )}
        </p>
      ) : (
        <section className="space-y-3 rounded-xl border bg-card p-4">
          <form
            className="flex max-w-lg items-center gap-2"
            onSubmit={(event) => {
              event.preventDefault();
              const value = String(
                new FormData(event.currentTarget).get("q") ?? "",
              ).trim();
              const next = new URLSearchParams(params);
              if (value) next.set("q", value);
              else next.delete("q");
              setParams(next);
            }}
          >
            <Input
              key={search}
              name="q"
              defaultValue={search}
              aria-label={w("搜索备件", "Search spares")}
              placeholder={w(
                "名称、型号、序列号或 CI ID",
                "Name, model, serial number or CI ID",
              )}
            />
            <Button
              type="submit"
              variant="outline"
              size="icon"
              aria-label={w("搜索", "Search")}
            >
              <Search />
            </Button>
          </form>
          <ErrorNotice error={query.error} retry={() => void query.refetch()} />
          {query.isPending ? (
            <Skeleton className="h-28" />
          ) : assets.length ? (
            <CatalogRows
              items={assets}
              columns={[
                {
                  id: "identity",
                  header: w("备件", "Spare"),
                  cell: ({ row }) => (
                    <Link
                      className="font-medium text-primary hover:underline"
                      to={detail(row.original.ci_id)}
                    >
                      {row.original.display_name}
                    </Link>
                  ),
                },
                {
                  id: "model",
                  header: w("型号", "Model"),
                  cell: ({ row }) => row.original.model_name || "—",
                },
                {
                  id: "quantity",
                  header: w("数量", "Quantity"),
                  cell: ({ row }) =>
                    row.original.source_details?.engineering?.[
                      "planning.stock_quantity"
                    ] ?? 1,
                },
                {
                  id: "serial",
                  header: w("序列号", "Serial number"),
                  cell: ({ row }) => row.original.primary_serial || "—",
                },
                {
                  id: "lifecycle",
                  header: w("资产状态", "Asset status"),
                  cell: ({ row }) => (
                    <Badge variant="outline">
                      {t("cm." + row.original.lifecycle_state, {
                        defaultValue: row.original.lifecycle_state,
                      })}
                    </Badge>
                  ),
                },
                {
                  id: "updated",
                  header: w("更新时间", "Updated"),
                  cell: ({ row }) =>
                    row.original.updated_at ? (
                      <DateValue value={row.original.updated_at} />
                    ) : (
                      "—"
                    ),
                },
              ]}
            />
          ) : !query.error ? (
            <div className="flex min-h-40 flex-col items-center justify-center rounded-lg border border-dashed px-5 text-center">
              <Warehouse className="mb-2 size-6 text-muted-foreground" />
              <p className="text-sm font-medium">
                {search
                  ? w("没有匹配的备件", "No matching spares")
                  : w("项目暂无备件", "No project spares")}
              </p>
              {!search && (
                <p className="mt-1 text-sm text-muted-foreground">
                  {w(
                    "在 Kickoff 的「网络实施准备」确认备件后会显示在这里。",
                    "Spares appear here after confirmation in Kickoff network preparation.",
                  )}
                </p>
              )}
            </div>
          ) : null}
          {query.hasNextPage && (
            <Button
              variant="outline"
              size="sm"
              disabled={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
            >
              {w("加载更多", "Load more")}
            </Button>
          )}
        </section>
      )}
    </div>
  );
}
