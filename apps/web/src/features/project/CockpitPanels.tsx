import { useTranslation } from "react-i18next";
import { ArrowUpRight, Clock3, GitFork, Workflow } from "lucide-react";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link } from "@/routing";
import { ErrorNotice, DateValue } from "../admin/common";
import type { useCockpit } from "./cockpit-data";

type Snapshot = ReturnType<typeof useCockpit>;
type Words = (zh: string, en: string) => string;
type Batch = components["schemas"]["ScriptBatchSummary"];

export function ActionRow({
  href,
  label,
  detail,
}: {
  href: string;
  label: string;
  detail?: string;
}) {
  return (
    <Link to={href} className="dashboard-action-row">
      <span className="min-w-0 break-words">
        {label}
        {detail && (
          <span className="mt-1 block text-xs text-muted-foreground">
            {detail}
          </span>
        )}
      </span>
      <ArrowUpRight className="size-3.5 shrink-0 text-muted-foreground" />
    </Link>
  );
}

export function EngineeringOutputs({
  data,
  planningTopology,
  actualTopology,
  installedTopology,
  delivery,
  w,
}: {
  data: Snapshot;
  planningTopology?: string;
  actualTopology?: string;
  installedTopology?: string;
  delivery?: components["schemas"]["FabricDelivery"];
  w: Words;
}) {
  const { t } = useTranslation();
  const {
    inventory,
    network,
    overview,
    can,
    planning,
    topologyContext,
    deliveries,
  } = data;
  const items =
    inventory.data?.type_counts.filter((item) => item.count > 0) ?? [];
  const progress = network.data;
  return (
    <section className="dashboard-panel">
      <h2 className="dashboard-panel-title">
        <GitFork />
        {w("工程成果", "Engineering outputs")}
      </h2>
      <div className="dashboard-output-grid">
        {can("cmdb.assets.read") && (
          <div className="dashboard-output-cell">
            <ActionRow
              href="/cmdb/overview"
              label={w("工程资产", "Engineering inventory")}
            />
            <ErrorNotice error={inventory.error} />
            {inventory.data ? (
              <>
                <p className="dashboard-count">
                  {inventory.data.total_assets.toLocaleString()}{" "}
                  <small>{w("项登记资产", "registered assets")}</small>
                </p>
                {items.length > 0 && (
                  <>
                    <div className="dashboard-segments" aria-hidden="true">
                      {items.map((item, i) => (
                        <span
                          key={item.asset_type}
                          style={{
                            flexGrow: item.count,
                            background: `var(--chart-${(i % 6) + 1})`,
                          }}
                        />
                      ))}
                    </div>
                    <div className="dashboard-asset-legend">
                      {items.map((item, i) => (
                        <Link
                          key={item.asset_type}
                          to={`/cmdb/assets?asset_type=${encodeURIComponent(item.asset_type)}`}
                        >
                          <span
                            aria-hidden="true"
                            style={{
                              background: `var(--chart-${(i % 6) + 1})`,
                            }}
                          />
                          {t("cm." + item.asset_type, {
                            defaultValue:
                              item.asset_type === "cable"
                                ? w("线缆", "Cable")
                                : item.asset_type,
                          })}
                          <strong>{item.count.toLocaleString()}</strong>
                        </Link>
                      ))}
                    </div>
                  </>
                )}
              </>
            ) : (
              inventory.isPending && <Skeleton className="my-3 h-10 w-32" />
            )}
          </div>
        )}
        {(can("topology.read") || can("fabric.read") || progress) && (
          <div className="dashboard-output-cell">
            {can("topology.read") && (
              <div>
                <h3 className="py-2 text-sm font-medium">
                  {w("拓扑快照", "Topology snapshots")}
                </h3>
                {planningTopology && (
                  <ActionRow
                    href={planningTopology}
                    label={w("查看规划拓扑", "Open planning topology")}
                    detail={
                      topologyContext.data &&
                      w(
                        `工程快照 v${topologyContext.data.cmdb_revision.revision}`,
                        `Engineering snapshot v${topologyContext.data.cmdb_revision.revision}`,
                      )
                    }
                  />
                )}
                {actualTopology && (
                  <ActionRow
                    href={actualTopology}
                    label={w("查看实际网络拓扑", "Open implemented network")}
                    detail={
                      delivery &&
                      w(
                        `工程快照 v${delivery.cmdb_revision.revision} · ${delivery.asset_ids.length} 台设备`,
                        `Engineering snapshot v${delivery.cmdb_revision.revision} · ${delivery.asset_ids.length} devices`,
                      )
                    }
                  />
                )}
                {installedTopology && (
                  <ActionRow
                    href={installedTopology}
                    label={w("查看装机拓扑", "Open installed topology")}
                  />
                )}
                {!planningTopology && !actualTopology && !installedTopology && (
                  <p className="py-2 text-sm text-muted-foreground">
                    {planning.error || topologyContext.error || deliveries.error
                      ? w("快照读取失败", "Could not load snapshots")
                      : planning.isFetching ||
                          topologyContext.isFetching ||
                          deliveries.isFetching
                        ? w("正在读取快照", "Loading snapshots")
                        : !can("kickoff.scenario.read") && !can("fabric.read")
                          ? w(
                              "当前权限无法读取交付快照",
                              "Delivery snapshots are outside your access",
                            )
                          : w(
                              "暂无可用的工程快照",
                              "No engineering snapshot available",
                            )}
                  </p>
                )}
              </div>
            )}
            {(progress || can("fabric.read")) && (
              <div className="mt-3 border-t pt-2">
                {can("fabric.read") ? (
                  <ActionRow
                    href="/fabric/devices"
                    label={w("网络设备实施", "Network device implementation")}
                  />
                ) : (
                  <h3 className="py-2 text-sm font-medium">
                    {w("网络设备实施", "Network device implementation")}
                  </h3>
                )}
                {progress?.total === 0 ? (
                  <p className="py-2 text-sm text-muted-foreground">
                    {w("尚无网络设备", "No network devices yet")}
                  </p>
                ) : progress ? (
                  <dl className="mt-2 grid grid-cols-3 gap-2 text-xs text-muted-foreground">
                    {(
                      [
                        [w("规划中", "Planning"), progress.planning],
                        [
                          w("实施中", "Implementing"),
                          progress.network_implementing,
                        ],
                        [
                          w("实施完成", "Implemented"),
                          progress.network_complete,
                        ],
                      ] as const
                    ).map(([label, count]) => (
                      <div key={label}>
                        <dt>{label}</dt>
                        <dd className="mt-1 text-lg font-semibold tabular-nums text-foreground">
                          {count.toLocaleString()}
                        </dd>
                      </div>
                    ))}
                  </dl>
                ) : network.error ? (
                  <ErrorNotice error={network.error} />
                ) : (
                  can("cmdb.assets.read") && (
                    <Skeleton className="my-3 h-8 w-full" />
                  )
                )}
              </div>
            )}
          </div>
        )}
      </div>
      {overview.isPending && <Skeleton className="mt-4 h-14" />}
      {overview.isSuccess &&
        !can("cmdb.assets.read") &&
        !can("topology.read") &&
        !can("fabric.read") && (
          <p className="text-sm text-muted-foreground">
            {w(
              "当前范围暂无可查看的成果",
              "No outputs available in this scope",
            )}
          </p>
        )}
    </section>
  );
}

function batchStatus(task: Batch, w: Words) {
  const status = task.runtime?.status || task.dispatch_state;
  return {
    accepted: w("等待派发", "Awaiting dispatch"),
    dispatched: w("已派发", "Dispatched"),
    pending: w("排队中", "Queued"),
    running: w("执行中", "Running"),
    success: w("执行成功", "Succeeded"),
    failed: w("执行失败", "Failed"),
    warning: w("有异常", "Warning"),
    cancelled: w("已取消", "Cancelled"),
    unknown: w("状态待确认", "Status unconfirmed"),
  }[status];
}

export function EngineeringBatches({
  query,
  w,
}: {
  query: Snapshot["batches"];
  w: Words;
}) {
  return (
    <section className="dashboard-panel">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="dashboard-panel-title">
          <Workflow />
          {w("工程任务", "Engineering tasks")}
        </h2>
        <Button asChild variant="ghost" size="sm">
          <Link to="/flows/jobs">
            {w("全部任务", "All tasks")}
            <ArrowUpRight />
          </Link>
        </Button>
      </div>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending && <Skeleton className="mt-3 h-12" />}
      {query.data?.items.length === 0 && (
        <p className="mt-4 text-sm text-muted-foreground">
          {w("暂无工程任务", "No engineering tasks yet")}
        </p>
      )}
      {!!query.data?.items.length && (
        <ul className="mt-3 divide-y">
          {query.data.items.map((task) => (
            <li key={task.batch_id}>
              <Link
                className="dashboard-action-row py-3"
                to={`/flows/jobs/${task.batch_id}`}
              >
                <span className="min-w-0">
                  <span className="block truncate font-medium">
                    {task.name}
                  </span>
                  <span className="mt-1 block text-xs text-muted-foreground">
                    {
                      {
                        flows: "Flows",
                        fabric: "Fabric",
                        provision: "Provision",
                      }[task.caller_module]
                    }{" "}
                    ·{" "}
                    {w(
                      `${task.target_count} 个目标`,
                      `${task.target_count} targets`,
                    )}
                    {task.runtime &&
                      w(
                        ` · ${task.runtime.completed_count} 已完成`,
                        ` · ${task.runtime.completed_count} completed`,
                      )}
                    {!!task.runtime?.failed_count &&
                      w(
                        ` · ${task.runtime.failed_count} 失败`,
                        ` · ${task.runtime.failed_count} failed`,
                      )}
                  </span>
                </span>
                <Badge variant="outline" className="ml-auto">
                  {batchStatus(task, w)}
                </Badge>
                <ArrowUpRight className="size-3.5 shrink-0 text-muted-foreground" />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

export function EngineeringActivity({
  overview,
  w,
}: {
  overview: Snapshot["overview"];
  w: Words;
}) {
  const labels: Record<string, string> = {
    "cmdb.revision.capture": w("保存工程快照", "Engineering snapshot captured"),
    "kickoff.planning_select": w(
      "确认工程规划方案",
      "Engineering proposal selected",
    ),
    "kickoff.planning_generate": w(
      "生成工程规划",
      "Engineering plan generated",
    ),
    "kickoff.import.create": w("导入工程资料", "Engineering sources imported"),
    "kickoff.commit": w("提交工程事实入库", "Engineering facts committed"),
    "fabric.delivery.complete": w(
      "登记网络实施交付",
      "Network delivery recorded",
    ),
  };
  const events = overview.data?.recent_activity
    .filter((event) => labels[event.action])
    .slice(0, 4);
  return (
    <section className="dashboard-panel">
      <h2 className="dashboard-panel-title">
        <Clock3 />
        {w("工程动态", "Engineering activity")}
      </h2>
      {overview.isPending && <Skeleton className="mt-4 h-12" />}
      {overview.error && (
        <p className="mt-3 text-sm text-muted-foreground">
          {w("工程动态暂不可用", "Activity unavailable")}
        </p>
      )}
      {events?.length === 0 && (
        <p className="mt-3 text-sm text-muted-foreground">
          {w("近期暂无工程里程碑", "No recent engineering milestones")}
        </p>
      )}
      {!!events?.length && (
        <ol className="dashboard-timeline">
          {events.map((event) => (
            <li key={event.event_id}>
              <p className="text-sm font-medium">{labels[event.action]}</p>
              <p className="mt-1 text-xs text-muted-foreground">
                {event.actor_name && <>{event.actor_name} · </>}
                <DateValue value={event.occurred_at} />
              </p>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
