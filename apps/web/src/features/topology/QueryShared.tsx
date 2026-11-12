import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { useSearchParams } from "@/routing";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { ErrorNotice } from "../admin/common";
import { Skeleton } from "@keel/ui/components/skeleton";
import { APIError } from "@keel/api-client/index";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import { Heading, Empty, type SetView } from "./shared";
import type { S } from "./query";
export function QueryState({
  query,
}: {
  query: { isPending: boolean; error: Error | null };
}) {
  const { t } = useTranslation();
  const status =
    query.error instanceof APIError ? query.error.status : undefined;
  const state =
    status === 409
      ? "snapshotUnavailable"
      : status === 403
        ? "scopeForbidden"
        : status === 404
          ? "objectUnavailable"
          : status === 422
            ? "queryUnsupported"
            : status === 504
              ? "queryTimeout"
              : null;
  return query.error ? (
    <div role="alert">
      {state && (
        <p className="mb-2 text-sm font-medium">{t("topo." + state)}</p>
      )}
      <ErrorNotice error={query.error} />
    </div>
  ) : query.isPending ? (
    <Skeleton className="h-64 w-full" />
  ) : null;
}
export function Counts({ coverage }: { coverage: S["TopologyCoverage"] }) {
  const { t } = useTranslation();
  const unit = {
    asset: "设备",
    connection: "连接",
    rack: "机柜",
    segment: "链路段",
    port: "端口",
    component: "组件",
    expectation: "预期组件",
    slot: "槽位",
    realization: "实现关系",
  }[coverage.unit ?? "connection"];
  return (
    <span className="text-xs text-muted-foreground">
      {coverage.visible ?? coverage.included} / {coverage.total} {unit} ·{" "}
      {t("topo.excludedTotal")} {coverage.excluded}
      {coverage.partial ? " · 当前窗口" : ""}
    </span>
  );
}
export function Pager({
  more,
  cursor,
  set,
  name = "cursor",
  extra,
}: {
  more: boolean;
  cursor: string | null;
  set: SetView;
  name?: string;
  extra?: Record<string, string | null>;
}) {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  if (!more && !params.get(name)) return null;
  return (
    <div className="flex justify-end gap-2 border-t p-3">
      <Button
        size="sm"
        variant="ghost"
        onClick={() => set({ [name]: null, ...extra })}
      >
        {t("topo.reset")}
      </Button>
      <Button
        size="sm"
        variant="outline"
        disabled={!more || !cursor}
        onClick={() => set({ [name]: cursor, ...extra })}
      >
        {t("topo.next")}
      </Button>
    </div>
  );
}
export function MemberEndpoint({
  member,
  side,
  set,
}: {
  member: S["TopologyConnectionMember"];
  side: "a" | "b";
  set: SetView;
}) {
  const asset = member[`asset_${side}`],
    port = member[`endpoint_${side}`],
    location = member[`location_${side}`];
  return (
    <div className="min-w-36">
      <Button
        variant="link"
        className="h-auto max-w-64 justify-start truncate p-0"
        disabled={!asset}
        onClick={() =>
          set({ selected: asset!.asset_id, selected_kind: "asset" })
        }
      >
        {asset?.display_name ?? "缺失端点 / missing endpoint"}
      </Button>
      <div className="font-mono text-xs text-muted-foreground">
        {port?.name ?? "—"}
      </div>
      {location?.rack_id && (
        <Button
          variant="ghost"
          size="sm"
          className="h-auto px-0 text-xs text-muted-foreground"
          onClick={() =>
            set({
              view: "racks",
              rack: location.rack_id,
              mode: "spatial",
              selected: asset?.asset_id ?? null,
              selected_kind: "asset",
              member_cursor: null,
              mapping_cursor: null,
              port_cursor: null,
            })
          }
        >
          {location.rack_name} · U{location.u_start ?? "?"}
          <ArrowUpRight className="size-3" />
        </Button>
      )}
    </div>
  );
}
export function MemberTable({
  items,
  set,
  showTrace = true,
}: {
  items: S["TopologyConnectionMember"][];
  set: SetView;
  showTrace?: boolean;
}) {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  return !items.length ? (
    <Empty />
  ) : (
    <div className="max-h-[480px] overflow-auto">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Connection / Cable</TableHead>
            <TableHead>A</TableHead>
            <TableHead>B</TableHead>
            <TableHead>连接状态</TableHead>
            <TableHead />
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((m) => (
            <TableRow key={m.connection.connection_id}>
              <TableCell>
                <Button
                  variant="link"
                  className="max-w-48 p-0 font-mono text-xs"
                  onClick={() =>
                    set({
                      selected: m.connection.connection_id,
                      selected_kind: "connection",
                    })
                  }
                >
                  {m.connection.connection_id.slice(0, 8)}…
                </Button>
                <div className="font-mono text-xs text-muted-foreground">
                  {m.cable ? m.cable.cable_id.slice(0, 8) + "…" : "未登记Cable"}
                </div>
              </TableCell>
              <TableCell>
                <MemberEndpoint member={m} side="a" set={set} />
              </TableCell>
              <TableCell>
                <MemberEndpoint member={m} side="b" set={set} />
              </TableCell>
              <TableCell>
                <Badge variant="outline">
                  {
                    {
                      planned: "规划",
                      expected: "预期",
                      observed: "已观测",
                      verified: "已核验",
                    }[m.connection.fact_state]
                  }
                </Badge>
                <div className="mt-1 text-xs">
                  {m.integrity === "complete" ? "端接完整" : "缺少端点"}
                  {m.cable?.media_type && m.cable.media_type !== "unknown"
                    ? ` · ${m.cable.media_type}`
                    : ""}
                </div>
              </TableCell>
              <TableCell>
                {showTrace && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={!m.endpoint_a}
                    onClick={() =>
                      set({
                        view: "trace",
                        root: params.get("member_root") ?? params.get("root"),
                        member_root: null,
                        mode: "physical",
                        port: m.endpoint_a!.port_id,
                        candidate: m.connection.connection_id,
                        selected: null,
                        member: null,
                        cursor: null,
                        member_cursor: null,
                        branch_cursor: null,
                      })
                    }
                  >
                    {t("topo.trace")}
                    <ArrowRight className="size-3" />
                  </Button>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
export function Members({
  data,
  set,
  title,
}: {
  data: S["TopologyConnections"];
  set: SetView;
  title?: string;
}) {
  const { t } = useTranslation();
  return (
    <div className="topo-surface">
      <Heading
        title={title ?? t("topo.members")}
        action={<Counts coverage={data.coverage} />}
      />
      <MemberTable items={data.items} set={set} />
      <Pager
        more={data.has_more}
        cursor={data.next_cursor}
        set={set}
        name="member_cursor"
      />
    </div>
  );
}
