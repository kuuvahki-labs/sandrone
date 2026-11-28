import type { Translator } from "~/shared/i18n/context";

const jsonPairsHeader = /^\s*\[\s*(?:\r?\n|\[\s*"|\]\s*$)/;

export function formatLinkArgs(args: Record<string, string>): string {
  const entries = Object.entries(args);
  const text = entries.map(([key, value]) => `${key}=${value}`).join("\n");
  if (jsonPairsHeader.test(text) || entries.some(([key, value]) => /[=\r\n]/.test(key) || /[\r\n]/.test(value))) {
    return JSON.stringify(entries, null, 2);
  }
  return text;
}

export function parseLinkArgs(text: string, t: Translator): Record<string, string> {
  const args = new Map<string, string>();
  function add(key: string, value: string, line: number) {
    key = key.trim();
    if (!key) throw new Error(t("share.field.linkArgsInvalid", { line }));
    if (args.has(key)) throw new Error(t("share.field.linkArgsDuplicate", { line, key }));
    args.set(key, value);
  }
  if (jsonPairsHeader.test(text)) {
    let entries: unknown;
    try {
      entries = JSON.parse(text);
    } catch {
      throw new Error(t("share.field.linkArgsPairs"));
    }
    if (!Array.isArray(entries)) throw new Error(t("share.field.linkArgsPairs"));
    for (const [index, pair] of entries.entries()) {
      if (!Array.isArray(pair) || pair.length !== 2 || pair.some((value) => typeof value !== "string")) {
        throw new Error(t("share.field.linkArgsPairs"));
      }
      add(pair[0], pair[1], index + 1);
    }
  } else {
    for (const [index, line] of text.split(/\r?\n/).entries()) {
      if (!line.trim()) continue;
      const separator = line.indexOf("=");
      if (separator < 0) throw new Error(t("share.field.linkArgsInvalid", { line: index + 1 }));
      add(line.slice(0, separator), line.slice(separator + 1), index + 1);
    }
  }
  return Object.fromEntries(args);
}
