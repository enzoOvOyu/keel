import type { components } from "@keel/api-client/schema";

type Revision = components["schemas"]["CmdbModelRevision"];
type Version = Pick<Revision, "publication_number" | "revision_label">;

export function publicationLabel(revision: Version, language: string) {
  const number = revision.publication_number;
  return number == null
    ? revision.revision_label
    : language.startsWith("zh")
      ? `第 ${number} 版`
      : `Version ${number}`;
}

export function revisionChoiceOrder(a: Revision, b: Revision) {
  return (
    a.variant_id.localeCompare(b.variant_id) ||
    (b.publication_number ?? 0) - (a.publication_number ?? 0) ||
    b.created_at.localeCompare(a.created_at)
  );
}
