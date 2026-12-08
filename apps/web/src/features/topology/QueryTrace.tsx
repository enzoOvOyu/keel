import type { ReactNode } from "react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Network, Cable, Play, X, GitBranch, ArrowUpRight } from "lucide-react";
import { Heading, Choice, type SetView } from "./shared";
import { QueryState, MemberEndpoint, Pager } from "./QueryShared";
import { useConnections, useTopologyTrace } from "./query";
import {
  EngineeringDevicePicker,
  useEngineeringCopy,
  connectionLabel,
  endpointLabel,
  type QuerySource,
  type ConnectionMember,
} from "./CablingTraceShared";
import "./cabling-trace.css";
export function QueryTrace({
  source,
  set,
  networkControl,
}: {
  source: QuerySource;
  set: SetView;
  networkControl?: ReactNode;
}) {
  const c = useEngineeringCopy(),
    p = source.params;
  const port = p.get("port") ?? "",
    logical = p.get("mode") === "logical";
  const trace = useTopologyTrace(
    source,
    {
      from_port_id: port,
      candidate_connection_id: p.get("candidate") || undefined,
      mode: "physical",
    },
    {
      cursor: p.get("member_cursor") || undefined,
      limit: 12,
      detail: "summary",
    },
    !logical,
  );
  const origin = trace.data?.origin;
  const owner = origin?.asset.asset_id ?? p.get("owner") ?? "";
  const ports = useConnections(
    source,
    {
      view: "ports",
      asset_id: owner || undefined,
      limit: 48,
      cursor: p.get("port_cursor") || undefined,
    },
    !!owner && !logical,
  );
  const draftPort = p.get("start_port") ?? port;
  const exactPort = useConnections(
    source,
    {
      view: "ports",
      asset_id: owner || undefined,
      port_id: draftPort || undefined,
      limit: 1,
    },
    !!owner &&
      !!draftPort &&
      !ports.isPending &&
      !ports.data?.ports?.some((v) => v.port_id === draftPort),
  );
  const portOptions = (ports.data?.ports ?? []).map((v) => ({
    id: v.port_id,
    label: v.name,
  }));
  const offPage =
    origin?.port.port_id === draftPort
      ? origin.port
      : exactPort.data?.ports?.[0];
  if (offPage && !portOptions.some((v) => v.id === offPage.port_id))
    portOptions.unshift({ id: offPage.port_id, label: offPage.name });
  const branches = useConnections(
    source,
    {
      asset_id: origin?.asset.asset_id,
      limit: 12,
      cursor: p.get("branch_cursor") || undefined,
    },
    !!origin && !logical,
  );
  const choose = (member: ConnectionMember, side: "a" | "b") =>
    set({
      port: member[`endpoint_${side}`]?.port_id ?? null,
      owner: member[`asset_${side}`]?.asset_id ?? null,
      candidate: member.connection.connection_id,
      mode: "physical",
      selected: null,
      selected_kind: null,
      start_port: null,
      member_cursor: null,
      branch_cursor: null,
      port_cursor: null,
    });
  const reason = trace.data?.reason;
  const reasons = {
    endpoint_boundary: c("到达设备端口", "Device port boundary"),
    missing_endpoint: c("缺少对端端口", "Remote endpoint missing"),
    select_connection: c(
      "此端口关联多条端接，请选择物理段",
      "Multiple terminations: select a physical segment",
    ),
    no_record: c(
      "端口已登记，尚无端接记录",
      "Registered port, no termination recorded",
    ),
    unsupported: c("暂无合格转发数据", "Qualified forwarding data unavailable"),
  };
  // A trace with alternatives is a choice, never an arbitrary first path.
  const selected =
    reason && reason !== "select_connection" ? trace.data?.items[0] : undefined;
  const passivePath =
    selected?.connection.planning_optical_assembly?.passive_path &&
    (trace.data?.items.length ?? 0) > 1
      ? trace.data?.items
      : undefined;
  const a = selected?.endpoint_b?.port_id === port ? "b" : "a",
    b = a === "a" ? "b" : "a";
  const openPort = (id: string | undefined, asset: string | undefined) => {
    if (id) set({ selected: id, selected_kind: "port", owner: asset ?? null });
  };
  const locateCabling = (member: ConnectionMember) =>
    set({
      view: "cabling",
      mode: "inventory",
      connection: member.connection.connection_id,
      q: null,
      owner: null,
      port: null,
      root: null,
      network: null,
      selected: null,
      member: null,
      return_to: window.location.pathname + window.location.search,
    });
  return (
    <div className="trace-workspace space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        {networkControl}
        <Choice
          label={c("追踪模式", "Trace mode")}
          value={logical ? "logical" : "physical"}
          options={[
            { id: "physical", label: "Physical Trace" },
            { id: "logical", label: "Logical Trace" },
          ]}
          onChange={(mode) =>
            set({ mode, selected: null, candidate: null, member_cursor: null })
          }
        />
        <EngineeringDevicePicker
          key={source.source.cmdb_revision_id}
          source={source}
          selected={owner}
          selectedName={origin?.asset.display_name}
          onSelect={(owner) =>
            set({
              owner,
              port: null,
              start_port: null,
              selected: null,
              candidate: null,
              member_cursor: null,
              branch_cursor: null,
              port_cursor: null,
            })
          }
        />
        <Choice
          label={c("起始端口", "Starting port")}
          value={
            portOptions.some((v) => v.id === draftPort) ? draftPort : "__choose"
          }
          options={[
            {
              id: "__choose",
              label: c("选择登记端口", "Select registered port"),
            },
            ...portOptions,
          ]}
          onChange={(id) => {
            if (id !== "__choose") set({ start_port: id });
          }}
        />
        {ports.data && (
          <Pager
            more={ports.data.has_more}
            cursor={ports.data.next_cursor}
            set={set}
            name="port_cursor"
          />
        )}
        <Button
          size="sm"
          disabled={!draftPort || logical}
          onClick={() =>
            set({
              port: draftPort,
              start_port: null,
              owner,
              candidate: null,
              selected: null,
              member_cursor: null,
              branch_cursor: null,
            })
          }
        >
          <Play className="size-3.5" />
          {c("开始追踪", "Start trace")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          onClick={() =>
            set({
              port: null,
              start_port: null,
              owner: null,
              candidate: null,
              selected: null,
              member_cursor: null,
              branch_cursor: null,
              port_cursor: null,
            })
          }
        >
          <X className="size-3.5" />
          {c("清空", "Clear")}
        </Button>
      </div>
      {logical ? (
        <div className="topo-surface p-10 text-center">
          <Network className="mx-auto mb-3 size-7 text-muted-foreground" />
          <h2 className="text-sm font-medium">
            {c(
              "逻辑追踪尚未接入转发证据",
              "Logical trace requires forwarding evidence",
            )}
          </h2>
          <p className="mt-2 text-xs text-muted-foreground">
            {c(
              "需要明确的 VRF、地址族、方向和时间范围；物理端接不替代转发路径。",
              "Scoped VRF, address family, direction and time are required; physical terminations do not establish a forwarding path.",
            )}
          </p>
        </div>
      ) : !port ? (
        <section className="topo-surface trace-empty">
          <Network className="size-8 text-primary/60" />
          <h2>{c("从一个登记端口开始", "Start at a registered port")}</h2>
          <p>
            {c(
              "选择设备与端口，查看真实物理段及设备关联端接。",
              "Choose a device and port to inspect its recorded physical segment and related terminations.",
            )}
          </p>
          {ports.error && <QueryState query={ports} />}
        </section>
      ) : (
        <>
          <QueryState query={trace} />
          {trace.data && (
            <section className="topo-surface overflow-hidden" data-trace-route>
              <Heading
                title={passivePath
                  ? c("无源光配线路径", "Passive optical path")
                  : c("Metro Route / 物理段", "Metro Route / physical segment")}
                action={
                  <div className="flex items-center gap-3">
                    <span className="text-xs text-muted-foreground">
                      {reasons[trace.data.reason]}
                    </span>
                    {selected ? (
                      <Badge variant="outline">
                        {c(
                          selected.connection.fact_state === "planned"
                            ? "规划端接"
                            : "实际端接",
                          selected.connection.fact_state === "planned"
                            ? "Planned termination"
                            : "Recorded termination",
                        )}
                      </Badge>
                    ) : null}
                  </div>
                }
              />
              {reason === "select_connection" ? (
                <div className="divide-y">
                  {trace.data.items.map((m) => (
                    <Button
                      key={m.connection.connection_id}
                      variant="ghost"
                      className="h-auto w-full justify-between whitespace-normal p-4 text-left"
                      onClick={() =>
                        choose(m, m.endpoint_a?.port_id === port ? "a" : "b")
                      }
                    >
                      <span>
                        <span className="block text-xs font-medium">
                          {endpointLabel(m, "a")} ↔ {endpointLabel(m, "b")}
                        </span>
                        <span className="mt-1 block text-xs text-muted-foreground">
                          {connectionLabel(m)} · {m.cable?.media_type ?? "—"}
                        </span>
                      </span>
                      <ArrowUpRight className="size-4" />
                    </Button>
                  ))}
                  <Pager
                    more={trace.data.has_more}
                    cursor={trace.data.next_cursor}
                    set={set}
                    name="member_cursor"
                  />
                </div>
              ) : passivePath ? (
                <ol className="divide-y">
                  {passivePath.map((member, index) => {
                    const length = member.connection.planning_optical_assembly?.standard_length_mm;
                    return (
                      <li key={member.connection.connection_id}
                        className="grid gap-3 px-4 py-3 text-xs lg:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)_auto] lg:items-center">
                        <MemberEndpoint member={member} side={a} set={set} />
                        <Button type="button" variant="outline" size="sm"
                          onClick={() => set({ selected: member.connection.connection_id, selected_kind: "connection" })}>
                          <Cable className="size-3.5" />
                          {c(`第 ${index + 1} 段`, `Span ${index + 1}`)}
                          {length != null && <span className="text-muted-foreground">{length / 1000} m</span>}
                        </Button>
                        <MemberEndpoint member={member} side={b} set={set} />
                        <Button type="button" variant="ghost" size="sm" onClick={() => locateCabling(member)}>
                          {c("定位布线记录", "Locate cabling record")}
                          <ArrowUpRight className="size-3.5" />
                        </Button>
                      </li>
                    );
                  })}
                </ol>
              ) : (
                <div className="trace-metro-scroll">
                  <div className={`trace-metro ${selected ? "" : "single"}`}>
                    {selected && (
                      <div
                        className={`trace-track ${selected.integrity === "incomplete" ? "incomplete" : ""}`}
                      />
                    )}
                    <button
                      className="trace-station"
                      onClick={() =>
                        openPort(
                          origin?.port.port_id ??
                            selected?.[`endpoint_${a}`]?.port_id,
                          origin?.asset.asset_id ??
                            selected?.[`asset_${a}`]?.asset_id,
                        )
                      }
                    >
                      <span className="trace-station-index">
                        01 / {c("起始端口", "Starting port")}
                      </span>
                      <span className="trace-dot">
                        <span />
                      </span>
                      <strong>
                        {origin?.port.name ??
                          selected?.[`endpoint_${a}`]?.name ??
                          "—"}
                      </strong>
                      <small>
                        {origin?.asset.display_name ??
                          selected?.[`asset_${a}`]?.display_name ??
                          "—"}
                      </small>
                    </button>
                    {selected && (
                      <>
                        <button
                          className="trace-station"
                          onClick={() =>
                            set({
                              selected: selected.connection.connection_id,
                              selected_kind: "connection",
                            })
                          }
                        >
                          <span className="trace-station-index">
                            02 / {c("物理端接", "Physical termination")}
                          </span>
                          <span className="trace-dot cable">
                            <Cable className="size-3" />
                          </span>
                          <strong>{connectionLabel(selected)}</strong>
                          <small>
                            {selected.cable?.media_type &&
                            selected.cable.media_type !== "unknown"
                              ? selected.cable.media_type
                              : c("介质未登记", "Media unregistered")}{" "}
                            ·{" "}
                            {selected.cable?.length_mm == null
                              ? c("长度未登记", "Length unregistered")
                              : `${selected.cable.length_mm / 1000} m`}
                          </small>
                        </button>
                        <button
                          className="trace-station"
                          disabled={!selected[`endpoint_${b}`]}
                          onClick={() =>
                            openPort(
                              selected[`endpoint_${b}`]?.port_id,
                              selected[`asset_${b}`]?.asset_id,
                            )
                          }
                        >
                          <span className="trace-station-index">
                            03 / {c("对端端口", "Remote port")}
                          </span>
                          <span
                            className={`trace-dot ${!selected[`endpoint_${b}`] ? "missing" : ""}`}
                          >
                            <span />
                          </span>
                          <strong>
                            {selected[`endpoint_${b}`]?.name ??
                              c("缺少端口", "Missing port")}
                          </strong>
                          <small>
                            {selected[`asset_${b}`]?.display_name ??
                              c("缺少设备", "Missing device")}
                          </small>
                        </button>
                      </>
                    )}
                  </div>
                  <p className="pb-5 text-center text-[11px] text-muted-foreground">
                    {selected
                      ? c(
                          "物理段终止于对端端口；不推导设备内部转发或下一跳。",
                          "This physical segment stops at its peer port; no internal forwarding or next hop is inferred.",
                        )
                      : reasons.no_record}
                  </p>
                </div>
              )}
              {selected && !passivePath && (
                <div className="trace-location-strip">
                  <div className="flex flex-wrap items-center gap-4">
                    <MemberEndpoint member={selected} side={a} set={set} />
                    <span className="text-xs text-muted-foreground">↔</span>
                    <MemberEndpoint member={selected} side={b} set={set} />
                  </div>
                  <Button size="sm" variant="outline" onClick={() => locateCabling(selected)}>
                    {c("定位布线记录", "Locate cabling record")}
                    <ArrowUpRight className="size-3.5" />
                  </Button>
                </div>
              )}
              <div className="trace-bottom-grid">
                <section className="min-w-0 border-r">
                  <Heading
                    title={c(
                      "Tree / 设备关联支路",
                      "Tree / device connections",
                    )}
                  />
                  <div className="border-b px-4 py-3 text-xs">
                    <strong>{origin?.asset.display_name ?? "—"}</strong>
                    <span className="ml-2 text-muted-foreground">
                      {branches.data?.coverage.total ?? "—"}{" "}
                      {c("条独立端接", "independent terminations")}
                    </span>
                  </div>
                  {origin && <QueryState query={branches} />}
                  <div className="trace-branches">
                    {branches.data?.items.map((m) => {
                      const side =
                          m.asset_a?.asset_id === origin?.asset.asset_id
                            ? "a"
                            : "b",
                        remote = side === "a" ? "b" : "a";
                      return (
                        <Button
                          key={m.connection.connection_id}
                          variant="ghost"
                          className={`trace-branch ${m.connection.connection_id === selected?.connection.connection_id ? "active" : ""}`}
                          disabled={!m[`endpoint_${side}`]}
                          onClick={() => choose(m, side)}
                        >
                          <GitBranch className="size-3.5 shrink-0" />
                          <span className="truncate font-mono text-xs">
                            {m[`endpoint_${side}`]?.name ?? "—"}
                          </span>
                          <span className="ml-auto max-w-32 truncate text-[10px] text-muted-foreground">
                            {m[`asset_${remote}`]?.display_name ??
                              c("缺少对端", "Missing peer")}
                          </span>
                        </Button>
                      );
                    })}
                    {branches.data && !branches.data.items.length && (
                      <p className="p-4 text-xs text-muted-foreground">
                        {c(
                          "此设备尚无登记端接",
                          "No terminations registered for this device",
                        )}
                      </p>
                    )}
                  </div>
                  {branches.data && (
                    <Pager
                      more={branches.data.has_more}
                      cursor={branches.data.next_cursor}
                      set={set}
                      name="branch_cursor"
                    />
                  )}
                </section>
                <section className="min-w-0">
                  <Heading
                    title={c("Table / 路径核对", "Table / segment review")}
                  />
                  {selected ? (
                    <TraceFacts member={selected} source={source} set={set} />
                  ) : (
                    <p className="p-6 text-sm text-muted-foreground">
                      {reason === "select_connection"
                        ? c(
                            "选择一条候选端接查看明细。",
                            "Choose a candidate termination to inspect its facts.",
                          )
                        : reasons.no_record}
                    </p>
                  )}
                </section>
              </div>
            </section>
          )}
        </>
      )}
    </div>
  );
}
function TraceFacts({
  member: m,
  source,
  set,
}: {
  member: ConnectionMember;
  source: QuerySource;
  set: SetView;
}) {
  const c = useEngineeringCopy();
  const { t } = useTranslation();
  const [evidenceOpen, setEvidenceOpen] = useState(false);
  const evidence = useConnections(
    source,
    { connection_id: m.connection.connection_id, detail: "full", limit: 1 },
    evidenceOpen,
  );
  const refs = evidence.data?.items[0]?.connection.provenance ?? [];
  const open = (id: string, kind: string) =>
    set({ selected: id, selected_kind: kind });
  const rows = [
    {
      title: c("物理双端", "Endpoints"),
      value: (
        <Button
          variant="link"
          className="h-auto p-0 text-xs"
          onClick={() => open(m.connection.connection_id, "connection")}
        >
          {connectionLabel(m)}
        </Button>
      ),
      status:
        m.integrity === "complete"
          ? c("两端已登记", "Both endpoints recorded")
          : c("缺少对端", "Incomplete endpoints"),
    },
    ...(["a", "b"] as const).map((side) => ({
      title: `${side.toUpperCase()} ${c("端口", "port")}`,
      value: (
        <Button
          variant="link"
          className="h-auto max-w-full justify-start whitespace-normal p-0 text-left text-xs"
          disabled={!m[`endpoint_${side}`]}
          onClick={() => open(m[`endpoint_${side}`]!.port_id, "port")}
        >
          {endpointLabel(m, side)}
        </Button>
      ),
      status: m[`endpoint_${side}`]
        ? c(
            "登记端口；不代表运行在线",
            "Registered port; no live status implied",
          )
        : c("未登记", "Unregistered"),
    })),
    {
      title: c("介质 / 长度", "Media / length"),
      value: `${m.cable?.media_type && m.cable.media_type !== "unknown" ? m.cable.media_type : c("未登记", "Unregistered")} / ${m.cable?.length_mm == null ? "—" : m.cable.length_mm / 1000 + " m"}`,
      status:
        m.connection.fact_state === "planned"
          ? c("规划值，非实测波动", "Planning values, not live measurements")
          : c("登记值", "Recorded values"),
    },
    {
      title: c("事实 / 核验", "Fact / verification"),
      value: t("topo." + m.connection.fact_state),
      status:
        m.connection.verification_state === "verified"
          ? c("已核验", "Verified")
          : m.connection.verification_state === "rejected"
            ? c("核验未通过", "Verification rejected")
            : c("尚未核验", "Unverified"),
    },
    {
      title: c("记录 / 有效时间", "Recorded / valid time"),
      value: (
        <time dateTime={m.connection.recorded_from}>
          {new Date(m.connection.recorded_from).toLocaleString()}
        </time>
      ),
      status: `${c("有效起始", "Valid from")} ${new Date(m.connection.valid_from).toLocaleString()}`,
    },
    {
      title: c("观测 / 时效", "Observation / freshness"),
      value: c("无运行观测投影", "No operational observation projection"),
      status: c(
        "登记时间不等于观测时间；不推断健康或时效",
        "Recorded time is not observed time; no health or freshness inferred",
      ),
    },
    {
      title: c("配置 / 转发", "Configuration / forwarding"),
      value: c("本次物理追踪不推导", "Not inferred by physical trace"),
      status: c(
        "不以线缆证明逻辑连通",
        "Cables do not establish logical reachability",
      ),
    },
  ];
  return (
    <>
      <div className="overflow-auto">
        <table className="trace-facts">
          <thead>
            <tr>
              <th>{c("检查对象", "Object")}</th>
              <th>{c("登记事实", "Recorded fact")}</th>
              <th>{c("判定", "Interpretation")}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr key={row.title}>
                <th>{row.title}</th>
                <td>{row.value}</td>
                <td>{row.status}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <details
        className="border-t p-4 text-xs"
        onToggle={(e) => setEvidenceOpen(e.currentTarget.open)}
      >
        <summary className="cursor-pointer text-muted-foreground">
          {c("查看原始证据引用", "Inspect evidence references")}
        </summary>
        {evidenceOpen && <QueryState query={evidence} />}
        <div className="mt-3 space-y-2">
          {refs.map((ref, i) => (
            <div key={i} className="break-all">
              <strong>{ref.source_system}</strong>
              <p className="font-mono text-muted-foreground">
                {ref.evidence_ref}
              </p>
              {ref.observed_at && (
                <time dateTime={ref.observed_at}>
                  {new Date(ref.observed_at).toLocaleString()}
                </time>
              )}
            </div>
          ))}
        </div>
      </details>
    </>
  );
}
