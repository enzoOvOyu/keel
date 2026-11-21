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
      }
    | undefined;
  const links = job.engineering_summary?.recognition_connections as
    | {
        candidates: number;
        validated: number;
        needs_review: number;
        conflicting: number;
        repeated_source_pairs: number;
        source_ports_with_multiple_peers: number;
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
              `${links.candidates} 条候选端接 · ${links.validated} 条通过校验 · ${links.needs_review} 条待核查`,
              `${links.candidates} connection candidates · ${links.validated} validated · ${links.needs_review} to review`,
            )}
          </summary>
          <p className="mt-1 text-muted-foreground">
            {w(
              `${links.conflicting} 条已报冲突，${links.repeated_source_pairs} 条来源重复，${links.source_ports_with_multiple_peers} 个来源端口有多个对端，${links.same_source_endpoint} 条两端同名同槽同口`,
              `${links.conflicting} reported conflicts, ${links.repeated_source_pairs} repeated source pairs, ${links.source_ports_with_multiple_peers} ports with multiple source peers, ${links.same_source_endpoint} same-source endpoints`,
            )}
          </p>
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
}: {
  candidate: Candidate;
  w: Words;
}) {
  const references = candidate.content.attributes.region_knowledge as
    | {
        reference_id: string;
        title: string;
        chunk_id: string;
        knowledge_version: string;
      }[]
    | undefined;
  if (!references?.length) return null;
  return (
    <details className="rounded-lg border">
      <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
        {w("表区解释引用", "Table interpretation references")} ·{" "}
        {references.length}
      </summary>
      <ul className="divide-y border-t">
        {references.map((ref) => (
          <li key={ref.reference_id} className="space-y-1 px-4 py-3">
            <p className="text-sm font-medium">{ref.title}</p>
            <p className="break-all font-mono text-xs text-muted-foreground">
              {ref.knowledge_version} · {ref.chunk_id}
            </p>
          </li>
        ))}
      </ul>
    </details>
  );
}
