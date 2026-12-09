import { BookOpen } from "lucide-react";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from "@keel/ui/components/sheet";

type S = components["schemas"];
type Words = (zh: string, en: string) => string;

export function ArchitectureSources({ evidence = [], sizing, layout, groups = [], recommendation, reference, w }: {
  recommendation?: S["KickoffArchitectureRecommendation"];
  evidence?: S["KickoffArchitectureEvidence"][];
  sizing?: S["KickoffComputeReferenceSizing"];
  layout?: S["KickoffComputeReferenceLayout"];
  groups?: S["KickoffInteractiveDeviceGroup"][];
  reference?: S["KickoffEngineeringReference"];
  w: Words;
}) {
  const sources = new Map<string, Map<string, S["KickoffArchitectureEvidence"]>>();
  for (const item of evidence) {
    const passages = sources.get(item.source_revision_id) ?? new Map();
    passages.set(item.original_chunk_id ?? JSON.stringify([item.section, item.page, item.excerpt]), item);
    sources.set(item.source_revision_id, passages);
  }
  const sections = [
    [w("柜内 NVLink 域", "In-rack NVLink domain"), sizing?.nvlink_domain?.source_pages],
    [w("柜间计算网与交换机定容", "Scale-out fabric and switch sizing"), sizing?.source_pages ?? (layout && [layout.page])],
    [w("南北向网络", "Southbound fabric"), sizing?.southbound?.source_pages],
  ] as const;
  if (!sources.size && !sizing && !layout && !reference) return null;
  return (
    <Sheet>
      <SheetTrigger asChild><Button type="button" variant="outline" size="sm"><BookOpen aria-hidden="true" />{w("方案来源", "Design sources")}</Button></SheetTrigger>
      <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
        <SheetHeader className="border-b"><SheetTitle>{w("方案来源", "Design sources")}</SheetTitle>
          <SheetDescription>{reference?.reference_id ?? (sizing ? `NVIDIA #${sizing.document_id}` : w("本期网络方案", "Project network design"))}</SheetDescription>
        </SheetHeader>
        <div className="space-y-5 px-4 pb-5 text-sm">
          {(sizing || layout) && <section>
            <h4 className="font-semibold">NVIDIA NCP #{sizing?.document_id ?? layout?.document_id} {sizing?.document_revision}</h4>
            <dl className="mt-2 space-y-1">{sections.map(([title, pages]) => pages?.length ? <div key={title} className="flex justify-between gap-3"><dt>{title}</dt><dd>{w("第", "pp.")} {pages.join(", ")} {w("页", "")}</dd></div> : null)}</dl>
          </section>}
          {recommendation && <section className="space-y-1 border-t pt-3"><h4 className="font-semibold">{w("本期选型依据", "Project rationale")}</h4><p>{w(recommendation.reason,recommendation.reason_en)}</p></section>}
          {Array.from(sources, ([revision, passages]) => <section key={revision} className="space-y-2 border-t pt-3">
            <h4 className="font-semibold">{Array.from(passages.values())[0].title}</h4>
            {Array.from(passages, ([key, item]) => <div key={key}>
              <p className="font-medium">{[item.section, item.page && w(`第 ${item.page} 页`, `p. ${item.page}`)].filter(Boolean).join(" · ")}</p>
              <p className="whitespace-pre-line text-muted-foreground">{item.excerpt}</p>
            </div>)}
          </section>)}
          {!sources.size && reference?.source_urls.map(url => <p className="break-words text-muted-foreground" key={url}>{url}</p>)}
          {groups.some(g => g.model_revision_id) && <section className="border-t pt-3">
            <h4 className="font-semibold">{w("本期定容使用的型号修订", "Model revisions used for sizing")}</h4>
            <dl className="mt-2 divide-y">{groups.filter(g => g.model_revision_id).map(g => <div className="py-1.5" key={g.group_key}><dt>{g.model_description || g.group_key} × {g.quantity}</dt><dd className="break-all font-mono text-xs text-muted-foreground">{g.model_revision_id}</dd></div>)}</dl>
          </section>}
        </div>
      </SheetContent>
    </Sheet>
  );
}
