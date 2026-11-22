import { useMutation } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";

type Words = (zh: string, en: string) => string;
type Import = components["schemas"]["KickoffImport"];
type Candidate = components["schemas"]["KickoffCandidate"];

export function RecognitionKnowledge({ job, w }: { job: Import; w: Words }) {
  const knowledge = job.engineering_summary?.recognition_knowledge as
    | {
        status: string;
        documents: number;
        datasets?: string[];
        knowledge_version?: string;
        context_limited?: number;
        truncated?: boolean;
        official_references?: {
          title: string;
          url: string;
          accessed_at: string;
        }[];
      }
    | undefined;
  const links = job.engineering_summary?.recognition_connections as
    | {
        candidates: number;
        source_complete: number;
        conflicting: number;
        repeated_source_pairs: number;
        source_ports_with_multiple_peers: number;
        source_ports_with_multiple_peers_in_scope?: number;
        source_ports_with_peers_across_scopes?: number;
        same_source_endpoint: number;
      }
    | undefined;
  if (!knowledge) return null;
  const status: Record<string, string> = {
    used: w("已使用知识", "Knowledge used"),
    degraded: w("使用原识别路径", "Using baseline recognition"),
    context_limit: w(
      "上下文不足，使用原识别路径",
      "Context limit, using baseline recognition",
    ),
    no_match: w("没有命中审核文档", "No approved document matched"),
    disabled: w("尚未启用", "Not enabled"),
    not_requested: w("本批无需检索", "No retrieval needed"),
  };
  return (
    <div className="mt-3 flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md bg-muted/50 px-3 py-2 text-xs">
      <span className="font-medium">
        {w("RAGFlow 知识", "RAGFlow knowledge")}
      </span>
      <Badge variant="secondary">
        {status[knowledge.status] ?? knowledge.status}
      </Badge>
      {!!job.equipment_profiles?.length && (
        <span>{job.equipment_profiles.join(" · ")}</span>
      )}
      {knowledge.documents > 0 && (
        <span>
          {w(
            `${knowledge.documents} 份命中文档`,
            `${knowledge.documents} matching documents`,
          )}
        </span>
      )}
      {knowledge.datasets?.length ? (
        <details className="max-w-full">
          <summary className="cursor-pointer text-muted-foreground">
            {w(
              `${knowledge.datasets.length} 个 Dataset`,
              `${knowledge.datasets.length} datasets`,
            )}
          </summary>
          <div className="mt-1 space-y-0.5 break-all text-muted-foreground">
            {knowledge.knowledge_version && (
              <p>{knowledge.knowledge_version}</p>
            )}
            {knowledge.datasets.map((id) => (
              <p className="font-mono" key={id}>
                {id}
              </p>
            ))}
          </div>
        </details>
      ) : null}
      {links && links.candidates > 0 && (
        <details className="w-full">
          <summary className="cursor-pointer text-muted-foreground">
            {w(
              `${links.candidates} 条端接候选 · ${links.source_complete} 条已读出双端`,
              `${links.candidates} connection candidates · ${links.source_complete} with both endpoints read`,
            )}
          </summary>
          <p className="mt-1 text-muted-foreground">
            {w(
              `${links.conflicting} 条已报冲突，${links.repeated_source_pairs} 条来源重复，${links.source_ports_with_multiple_peers} 个来源端口有多个对端，${links.same_source_endpoint} 条两端同名同槽同口`,
              `${links.conflicting} reported conflicts, ${links.repeated_source_pairs} repeated source pairs, ${links.source_ports_with_multiple_peers} ports with multiple source peers, ${links.same_source_endpoint} same-source endpoints`,
            )}
          </p>
          {links.source_ports_with_multiple_peers_in_scope !== undefined &&
            links.source_ports_with_multiple_peers > 0 && (
              <p className="mt-1 text-muted-foreground">
                {w(
                  `同一规划范围 ${links.source_ports_with_multiple_peers_in_scope} 个 · 跨范围 ${links.source_ports_with_peers_across_scopes ?? 0} 个`,
                  `${links.source_ports_with_multiple_peers_in_scope} within a planning scope · ${links.source_ports_with_peers_across_scopes ?? 0} across scopes`,
                )}
              </p>
            )}
        </details>
      )}
      {!!knowledge.official_references?.length && (
        <details className="w-full">
          <summary className="cursor-pointer text-muted-foreground">
            {w("可补查的官方资料", "Official references to review")}
          </summary>
          <ul className="mt-1 space-y-1">
            {knowledge.official_references.map((reference) => (
              <li key={reference.url}>
                <a
                  href={reference.url}
                  target="_blank"
                  rel="noreferrer"
                  className="font-medium text-primary underline underline-offset-2"
                >
                  {reference.title}
                </a>
                <span className="ml-2 text-muted-foreground">
                  {reference.accessed_at.slice(0, 10)}
                </span>
              </li>
            ))}
          </ul>
        </details>
      )}
      {knowledge.truncated && (
        <span className="text-muted-foreground">
          {w("知识片段按预算摘录", "Knowledge excerpts were shortened")}
        </span>
      )}
      {!!knowledge.context_limited && knowledge.status === "used" && (
        <span className="text-muted-foreground">
          {w("部分分析已降级", "Some analyses used the baseline")}
        </span>
      )}
    </div>
  );
}

export function RecognitionReference({
  candidate,
  w,
  inspect,
}: {
  candidate: Candidate;
  w: Words;
  inspect: (candidate: Candidate) => void;
}) {
  const references = candidate.content.attributes.region_knowledge as
    | {
        reference_id: string;
        title: string;
        chunk_id: string;
        knowledge_version: string;
        source_url?: string;
      }[]
    | undefined;
  const engineering = candidate.content.attributes.engineering as
    Record<string, unknown> | undefined;
  const difference = engineering?.["device.profile_difference"] as
    | {
        source_profile: string;
        selected_profiles: string[];
      }
    | undefined;
  const validation = String(engineering?.["connection.validation"] ?? "");
  const descriptions: Record<string, string> = {
    same_endpoint: w(
      "两端落在同一个设备、槽位和端口。请核对端点。",
      "Both sides identify the same device, slot and port. Check the endpoints.",
    ),
    multiple_peers: w(
      "同一物理端口出现多个对端。请比对下方来源。",
      "A physical port has more than one peer. Compare the source records below.",
    ),
    different_cable_details: w(
      "同一对端点的线缆信息不一致。请确认正确的记录。",
      "The same endpoints have inconsistent cable details. Confirm which record applies.",
    ),
  };
  const differentSides = (["a", "b"] as const).filter(
    (side) => engineering?.[`endpoint_${side}.identity_conflict`] === true,
  );
  const relatedRecords = [
    ...(typeof engineering?.["connection.duplicate_of"] === "string"
      ? [engineering["connection.duplicate_of"]]
      : []),
    ...((engineering?.["connection.repeated_sources"] as
      string[] | undefined) ?? []),
    ...((engineering?.["connection.conflict_members"] as
      string[] | undefined) ?? []),
  ];
  const related = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.GET("/kickoff/candidates/{candidateId}", {
          params: { path: { candidateId: id } },
        }),
      ),
    onSuccess: inspect,
  });
  const duplicate = engineering?.["connection.duplicate_of"] != null;
  if (
    !references?.length &&
    !difference &&
    !descriptions[validation] &&
    !differentSides.length &&
    !relatedRecords.length
  )
    return null;
  return (
    <div className="space-y-3">
      {(difference ||
        descriptions[validation] ||
        differentSides.length > 0 ||
        relatedRecords.length > 0) && (
        <div className="space-y-2 rounded-lg border px-4 py-3 text-sm">
          {difference && (
            <p>
              {w("原表 GPU 型号", "Source GPU model")}{" "}
              <strong>{difference.source_profile.toUpperCase()}</strong>
              {" · "}
              {w("本次所选", "Selected profiles")}{" "}
              {difference.selected_profiles.join(" / ").toUpperCase()}
            </p>
          )}
          {descriptions[validation] && <p>{descriptions[validation]}</p>}
          {differentSides.length > 0 && (
            <p>
              {w(
                `${differentSides.join(" / ").toUpperCase()} 端的设备名称、资产编号、SN 或 GUID 指向不同设备。`,
                `The device name, asset number, serial or GUID on side ${differentSides.join(" / ").toUpperCase()} identifies different devices.`,
              )}
            </p>
          )}
          {duplicate && (
            <p>
              {w(
                "这条记录与主端接记录重复，原表证据保留。",
                "This row repeats the main connection. Its source evidence is retained.",
              )}
            </p>
          )}
          {relatedRecords.length > 0 && (
            <div className="flex flex-wrap gap-1">
              {relatedRecords.map((id, index) => (
                <Button
                  key={id}
                  variant="outline"
                  size="sm"
                  disabled={related.isPending}
                  onClick={() => related.mutate(id)}
                >
                  {duplicate
                    ? w("查看主记录", "View main record")
                    : w(`来源 ${index + 1}`, `Source ${index + 1}`)}
                </Button>
              ))}
            </div>
          )}
          {related.isError && (
            <p className="text-destructive">
              {w("无法读取关联记录", "Could not load the related record")}
            </p>
          )}
        </div>
      )}
      {!!references?.length && (
        <details className="rounded-lg border">
          <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
            {w("表区解释引用", "Table interpretation references")} ·{" "}
            {references.length}
          </summary>
          <ul className="divide-y border-t">
            {references.map((ref) => (
              <li key={ref.reference_id} className="space-y-1 px-4 py-3">
                <p className="text-sm font-medium">
                  {ref.source_url ? (
                    <a
                      href={ref.source_url}
                      target="_blank"
                      rel="noreferrer"
                      className="underline underline-offset-2"
                    >
                      {ref.title}
                    </a>
                  ) : (
                    ref.title
                  )}
                </p>
                <p className="break-all font-mono text-xs text-muted-foreground">
                  {ref.knowledge_version} · {ref.chunk_id}
                </p>
              </li>
            ))}
          </ul>
        </details>
      )}
    </div>
  );
}
