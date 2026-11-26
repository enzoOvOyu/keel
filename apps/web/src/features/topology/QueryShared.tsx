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
import {
  EndpointPurposes,
  PlannedConnectionFacts,
} from "./PlannedConnectionFacts";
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
  const unit = t("topo.unit_" + (coverage.unit ?? "connection"));
  return (
    <span className="text-xs text-muted-foreground">
      {coverage.visible ?? coverage.included} / {coverage.total} {unit} ·{" "}
      {t("topo.excludedTotal")} {coverage.excluded}
      {coverage.partial ? " · " + t("topo.currentWindow") : ""}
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
  const { t } = useTranslation();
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
        {asset?.display_name ?? t("topo.missing")}
      </Button>
      {port ? (
        <Button
          variant="link"
          className="block h-auto max-w-64 truncate p-0 font-mono text-xs text-muted-foreground"
          onClick={() => set({ selected: port.port_id, selected_kind: "port" })}
        >
          {port.name}
        </Button>
      ) : (
        <div className="font-mono text-xs text-muted-foreground">—</div>
      )}
      <EndpointPurposes connection={member.connection} side={side} />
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
              return_to: window.location.pathname + window.location.search,
              owner: asset?.asset_id ?? null,
              port: port?.port_id ?? null,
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
            <TableHead>{t("topo.connectionState")}</TableHead>
            <TableHead />
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((m) => (
            <TableRow key={m.connection.connection_id}>
              <TableCell>
                <Button
                  variant="link"
                  className="h-auto max-w-56 justify-start whitespace-normal p-0 text-left text-xs"
                  title={m.connection.connection_id}
                  onClick={() =>
                    set({
                      selected: m.connection.connection_id,
                      selected_kind: "connection",
                    })
                  }
                >
                  {m.cable?.part_number ||
                    m.connection.connection_id.slice(0, 8) + "…"}
                </Button>
                <div className="font-mono text-xs text-muted-foreground">
                  {m.connection.cable_id
                    ? m.connection.cable_id.slice(0, 8) + "…"
                    : t("topo.noCableRegistered")}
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
                  {t("topo." + m.connection.fact_state)}
                </Badge>
                <div className="mt-1 text-xs">
                  {t(
                    m.integrity === "complete"
                      ? "topo.completeEndpoints"
                      : "topo.incompleteEndpoints",
                  )}
                  {m.cable?.media_type && m.cable.media_type !== "unknown"
                    ? ` · ${m.cable.media_type}`
                    : ""}
                </div>
                <PlannedConnectionFacts member={m} />
              </TableCell>
              <TableCell>
                {showTrace && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={!m.endpoint_a && !m.endpoint_b}
                    onClick={() =>
                      set({
                        view: "trace",
                        root: null,
                        network: null,
                        member_root: null,
                        mode: "physical",
                        port: (m.endpoint_a ?? m.endpoint_b)!.port_id,
                        owner: (m.endpoint_a ?? m.endpoint_b)!.owner_asset_id,
                        q: null,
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
