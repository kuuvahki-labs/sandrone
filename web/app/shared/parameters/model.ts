export interface Parameter<T = unknown> {
  key: string;
  value: T;
  enabled: boolean;
  comment?: string;
}

export type ParameterValueKind = "string" | "json";

export function decodeParameters(value: unknown, valueKind: ParameterValueKind = "json"): Parameter[] {
  if (!Array.isArray(value)) throw new Error("Parameters must be an array");
  const keys = new Set<string>();
  return value.map((entry: unknown) => {
    if (!entry || typeof entry !== "object" || Array.isArray(entry)) throw new Error("Invalid parameter");
    const record = entry as Record<string, unknown>;
    if (Object.keys(record).some((key) => !["key", "value", "enabled", "comment"].includes(key))) throw new Error("Unknown parameter field");
    if (typeof record.key !== "string" || !record.key || record.key.trim() !== record.key) throw new Error("Parameter names must be non-empty without surrounding whitespace");
    if (keys.has(record.key)) throw new Error(`Duplicate parameter: ${record.key}`);
    keys.add(record.key);
    if (!Object.hasOwn(record, "value") || typeof record.enabled !== "boolean" || (record.comment !== undefined && typeof record.comment !== "string")) throw new Error("Parameters require a value, boolean enabled and optional string comment");
    if (valueKind === "string" && typeof record.value !== "string") throw new Error("Parameter values must be strings");
    if (!isJSONValue(record.value)) throw new Error("Parameter values must be JSON values");
    return { key: record.key, value: record.value, enabled: record.enabled, ...(record.comment !== undefined ? { comment: record.comment as string } : {}) };
  });
}

export function parameterValues(entries: readonly Parameter[] | undefined, includeDisabled = false): Record<string, unknown> {
  return Object.fromEntries((entries ?? []).filter((entry) => includeDisabled || entry.enabled).map((entry) => [entry.key, entry.value]));
}

/** Constructs declarations from application-owned values; wire input is decoded strictly. */
export function parametersFromValues<T>(values: Record<string, T>): Parameter<T>[] {
  return Object.entries(values).map(([key, value]) => ({ key, value, enabled: true }));
}

export function mergeParameterValues(entries: readonly Parameter[] | undefined, values: Record<string, unknown>): Parameter[] {
  const remaining = new Map(Object.entries(values).filter(([, value]) => value !== undefined));
  const next: Parameter[] = [];
  for (const entry of entries ?? []) {
    if (!remaining.has(entry.key)) continue;
    next.push({ ...entry, value: remaining.get(entry.key) });
    remaining.delete(entry.key);
  }
  next.push(...Array.from(remaining, ([key, value]) => ({ key, value, enabled: true })));
  return next;
}

export function parseParameters(text: string, valueKind: ParameterValueKind = "json"): Parameter[] {
  const entries: Parameter[] = [];
  let comments: string[] = [];
  for (const [index, raw] of text.split(/\r?\n/).entries()) {
    const line = raw.trimStart();
    if (!line.trim()) continue;
    if (line.startsWith("#")) {
      comments.push(line.slice(1).replace(/^ /, ""));
      continue;
    }
    try {
      const enabled = !line.startsWith("!");
      const declaration = enabled ? line : line.slice(1).trimStart();
      const separator = assignmentSeparator(declaration);
      if (separator < 0) throw new Error("Expected key=value");
      const rawKey = declaration.slice(0, separator).trim();
      const key = rawKey.startsWith('"') ? JSON.parse(rawKey) : rawKey;
      const value = parseParameterValue(declaration.slice(separator + 1), valueKind);
      entries.push({ key, value, enabled, ...(comments.length ? { comment: comments.join("\n") } : {}) });
      comments = [];
      decodeParameters(entries, valueKind);
    } catch (error) {
      throw new Error(`Line ${index + 1}: ${error instanceof Error ? error.message : "Invalid parameter"}`, { cause: error });
    }
  }
  if (comments.length) throw new Error("A comment must precede a parameter");
  return entries;
}

export function formatParameters(entries: readonly Parameter[], valueKind: ParameterValueKind = "json"): string {
  decodeParameters(entries, valueKind);
  return entries.map((entry) => {
    const comment = entry.comment === undefined ? "" : entry.comment.split("\n").map((line) => `# ${line}`).join("\n") + "\n";
    const key = /^[^=\r\n\s#!"][^=\r\n"]*$/.test(entry.key) ? entry.key : JSON.stringify(entry.key);
    return `${comment}${entry.enabled ? "" : "! "}${key}=${formatParameterValue(entry.value, valueKind)}`;
  }).join("\n");
}

export function parseParameterValue(text: string, valueKind: ParameterValueKind): unknown {
  const trimmed = text.trim();
  if (trimmed.startsWith('"')) {
    const value: unknown = JSON.parse(trimmed);
    if (typeof value !== "string") throw new Error("Expected a string");
    return value;
  }
  if (valueKind === "string") return text;
  if (/^(?:true|false|null|-?\d|[[{])/.test(trimmed)) return JSON.parse(trimmed) as unknown;
  return trimmed;
}

export function formatParameterValue(value: unknown, valueKind: ParameterValueKind): string {
  if (typeof value !== "string") return JSON.stringify(value);
  if (value.includes("\n") || value.includes("\r") || value.trim() !== value || value.startsWith('"') || (valueKind === "json" && /^(?:true|false|null|-?\d|[[{])/.test(value))) return JSON.stringify(value);
  return value;
}

function assignmentSeparator(text: string): number {
  let quoted = false;
  let escaped = false;
  for (let index = 0; index < text.length; index += 1) {
    const char = text[index];
    if (escaped) { escaped = false; continue; }
    if (quoted && char === "\\") { escaped = true; continue; }
    if (char === '"') quoted = !quoted;
    if (char === "=" && !quoted) return index;
  }
  return -1;
}

function isJSONValue(value: unknown): boolean {
  if (value === null || typeof value === "string" || typeof value === "boolean") return true;
  if (typeof value === "number") return Number.isFinite(value);
  if (Array.isArray(value)) return value.every(isJSONValue);
  return typeof value === "object" && Object.values(value).every(isJSONValue);
}
