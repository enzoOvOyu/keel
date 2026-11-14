export type FileDraft = {
  path: string;
  revision: number;
  content: string;
  etag: string | null;
  updatedAt: number;
};
export const fileDraftKey = (path: string, revision: number) =>
  JSON.stringify([path, revision]);
export async function decodeFile(
  blob: Blob,
  path: string,
): Promise<string | null> {
  if (
    /\.(zip|gz|tgz|tar|iso|bin|exe|dll|so|pdf|png|jpe?g|gif|webp|woff2?|ttf|7z|xz|zst|rpm|deb|img)$/i.test(
      path,
    )
  )
    return null;
  const bytes = new Uint8Array(await blob.arrayBuffer());
  if (bytes.some((b) => b < 9 || (b > 13 && b < 32))) return null;
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return null;
  }
}
