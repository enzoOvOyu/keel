import { useMutation } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import type { components } from "@keel/api-client/schema";
import { ChevronRight } from "lucide-react";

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
        provider_received?: number;
        refinements_applied?: number;
        context_limited?: number;
        truncated?: boolean;
        official_references?: {
          title: string;
          url: string;
          accessed_at: string;
        }[];
      }
    | undefined;
  if (!knowledge) return null;
  const status: Record<string, string> = {
    used: w("知识片段已提供给模型", "Knowledge excerpts sent to the model"),
    degraded: w(
      "知识辅助不可用，已使用基础识别",
      "Knowledge unavailable, baseline recognition used",
    ),
    context_limit: w(
      "知识片段超出上下文限制",
      "Knowledge exceeded the context limit",
    ),
    no_match: w("未命中审核文档", "No approved documents matched"),
    disabled: w("未启用", "Disabled"),
    not_requested: w("本次未发起检索", "No retrieval requested"),
  };
  return (
    <details className="group/knowledge rounded-lg border bg-card text-sm">
      <summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-2 gap-y-1 rounded-lg px-4 py-2.5 hover:bg-muted/35 focus-visible:outline-ring [&::-webkit-details-marker]:hidden">
        <ChevronRight className="size-4 text-muted-foreground group-open/knowledge:rotate-90" />
        <span className="font-medium">
          {w("知识辅助", "Knowledge assistance")}
        </span>
        <span className="text-xs text-muted-foreground">
          {status[knowledge.status] ?? w("状态未登记", "Status unavailable")}
        </span>
      </summary>
      <div className="space-y-3 border-t px-4 py-3 text-xs">
        <dl className="flex flex-wrap gap-x-6 gap-y-1">
          {(
            [
              [w("命中文档", "Matched documents"), knowledge.documents],
              [
                w("带知识的模型调用", "Model calls with knowledge"),
                knowledge.provider_received,
              ],
              [
                w("采纳知识修正", "Knowledge refinements applied"),
                knowledge.refinements_applied,
              ],
              [
                w("触及上下文限制", "Requests at the context limit"),
                knowledge.context_limited,
              ],
            ] as const
          ).map(([label, n]) =>
            n !== undefined ? (
              <div key={label} className="flex items-baseline gap-1.5">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="font-medium tabular-nums">
                  {n.toLocaleString()}
                </dd>
              </div>
            ) : null,
          )}
        </dl>
        {!!knowledge.datasets?.length && (
          <details>
            <summary className="cursor-pointer text-muted-foreground">
              {w("知识集与版本", "Datasets and version")}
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
        )}
        {!!knowledge.official_references?.length && (
          <details>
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
          <p className="text-muted-foreground">
            {w(
              "部分知识片段按上下文额度摘录。",
              "Some knowledge excerpts were shortened to fit the context.",
            )}
          </p>
        )}
      </div>
    </details>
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
