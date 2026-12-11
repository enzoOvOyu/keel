import type { components } from "@keel/api-client/schema";
import { architecturePresentation } from "./architecture-presentation";
import type { NetworkWords } from "./network-demand";

type Architecture = components["schemas"]["KickoffComputeArchitectureChoice"];

type OpticalArchitecture = Architecture & {
  architecture_id: string;
  reference_sizing: NonNullable<Architecture["reference_sizing"]>;
};

export function ComputeOpticalAccess({ choices, active, selectedId, recommendedId, onSelect, w }: {
  choices: Architecture[];
  active?: Architecture;
  selectedId?: string;
  recommendedId?: string;
  onSelect: (id: string) => void;
  w: NetworkWords;
}) {
  const matched = choices.filter((choice): choice is OpticalArchitecture => !!choice.reference_sizing && !!choice.architecture_id);
  const paths = [...new Set(matched.map(choice => choice.reference_sizing.access_shuffle))];
  const selectedPath = active?.reference_sizing?.access_shuffle;
  const pathChoices = matched.filter(choice => choice.reference_sizing.access_shuffle === selectedPath);
  const otherChoices = choices.filter(choice => !choice.reference_sizing);
  const badge = (id: string) => id === recommendedId ? (id === selectedId ? w("推荐 · 已选用", "Recommended · Selected") : w("推荐", "Recommended")) : id === selectedId ? w("备选 · 已选用", "Alternative · Selected") : w("备选", "Alternative");

  function option(choice: Architecture) {
    const id = choice.architecture_id;
    if (!id) return null;
    const view = architecturePresentation(choice, w);
    return (
      <button key={id} type="button" aria-pressed={active?.architecture_id === id}
        className="w-full rounded-md border-l-2 border-transparent px-3 py-2 text-left hover:bg-muted aria-pressed:border-primary aria-pressed:bg-primary/10 focus-visible:outline-ring"
        onClick={() => onSelect(id)}>
        <span className="flex items-baseline justify-between gap-2">
          <span className="text-sm font-semibold">{view.title}</span>
          <span className="text-xs text-muted-foreground">{badge(id)}</span>
        </span>
        <span className="mt-1 block text-xs leading-relaxed text-muted-foreground">{view.detail}</span>
        {choice.hgx_ncp_sizing && <span className="block text-xs leading-relaxed">{view.explanation}</span>}
      </button>
    );
  }

  return <>
    {paths.length > 0 && <fieldset className="space-y-2">
      <legend className="mb-1 text-sm font-medium">{w("托盘到 Leaf 的配线", "Tray-to-leaf wiring")}</legend>
      <div className="flex flex-wrap gap-2">
        {paths.map(shuffle => {
          const candidates = matched.filter(choice => choice.reference_sizing.access_shuffle === shuffle);
          const target = candidates.find(choice => choice.architecture_id === active?.architecture_id)
            ?? candidates.find(choice => choice.architecture_id === selectedId)
            ?? candidates.find(choice => choice.architecture_id === recommendedId) ?? candidates[0];
          return <button key={String(shuffle)} type="button" aria-pressed={selectedPath === shuffle}
            className="flex-1 rounded-md border px-3 py-2 text-left hover:bg-muted aria-pressed:border-primary aria-pressed:bg-primary/10 focus-visible:outline-ring"
            onClick={() => onSelect(target.architecture_id)}>
            <span className="flex flex-wrap items-baseline justify-between gap-x-2">
              <span className="whitespace-nowrap text-sm font-semibold">{shuffle ? w("经 Shuffle 配线", "Via shuffle panel") : w("光纤直连", "Direct fiber")}</span>
              <span className="text-xs text-muted-foreground">{badge(target.architecture_id)}</span>
            </span>
            <span className="mt-1 block text-xs text-muted-foreground">{[...new Set(candidates.map(c => c.reference_sizing.implementation))].join(" / ")}</span>
          </button>;
        })}
      </div>
      {pathChoices.length > 1 && pathChoices.map(option)}
      {pathChoices.length === 1 && <p className="text-xs leading-relaxed text-muted-foreground">{architecturePresentation(pathChoices[0], w).detail}</p>}
    </fieldset>}
    {otherChoices.map(option)}
  </>;
}
