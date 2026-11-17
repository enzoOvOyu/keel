export type InputRow = { entry: Record<string, unknown>; defaultText: string };
export function buildInputDefinitions(rows: InputRow[]) {
  const ids = new Set<string>();
  return rows.map(({ entry, defaultText }) => {
    const id = String(entry.id || "");
    if (!/^[_a-zA-Z][_a-zA-Z0-9]*$/.test(id) || ids.has(id))
      throw new Error("INPUT_ID");
    ids.add(id);
    const result = { ...entry };
    const type = String(entry.type);
    if (
      !["STRING", "INT", "FLOAT", "BOOLEAN", "JSON", "ARRAY", "FILE"].includes(
        type,
      )
    )
      return result;
    if (type === "ARRAY" && !result.itemType) result.itemType = "STRING";
    if (!defaultText) {
      delete result.defaults;
      return result;
    }
    if (["STRING", "FILE"].includes(type)) result.defaults = defaultText;
    else {
      const value: unknown = JSON.parse(defaultText);
      if (
        type === "INT" &&
        (typeof value !== "number" || !Number.isSafeInteger(value))
      )
        throw new Error("INPUT_INT");
      if (
        type === "FLOAT" &&
        (typeof value !== "number" || !Number.isFinite(value))
      )
        throw new Error("INPUT_FLOAT");
      if (type === "BOOLEAN" && typeof value !== "boolean")
        throw new Error("INPUT_BOOL");
      if (type === "ARRAY" && !Array.isArray(value))
        throw new Error("INPUT_ARRAY");
      result.defaults = value;
    }
    return result;
  });
}
