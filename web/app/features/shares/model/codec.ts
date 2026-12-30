import { decodeParameters, type Parameter } from "~/shared/parameters/model";
import { arrayField, asRecord, stringField } from "~/shared/resources/model-fields";

import type { ShareItem } from "./types";

export function shareFromResponse(response: unknown, publicBaseUrl = ""): ShareItem {
  const item = asRecord(asRecord(response).share);
  if (!stringField(item.id) || !stringField(item.public_filename)) {
    throw new Error("Invalid share response");
  }
  const mapped = shareItemFromRecord(item, publicBaseUrl);
  if (!mapped) throw new Error("Invalid share response");
  return mapped;
}

export function sharesFromShareList(list: unknown, publicBaseUrl = ""): ShareItem[] {
  return arrayField(asRecord(list).shares)
    .map((value) => shareItemFromRecord(asRecord(value), publicBaseUrl))
    .filter((item): item is ShareItem => item !== null);
}

export function decodeShareArgs(response: unknown) {
  const share = asRecord(asRecord(response).share);
  if (!stringField(share.id)) throw new Error("Invalid share detail response");
  return decodeParameters(share.args === undefined ? [] : share.args, "string") as Parameter<string>[];
}

export function decodeShareSettings(response: unknown, id: string) {
  const share = asRecord(asRecord(response).share);
  if (share.id !== id) throw new Error("Invalid share detail response");
  const updatedAt = stringField(share.updated_at);
  return { args: decodeShareArgs(response), ...(updatedAt && { updatedAt }) };
}

function shareItemFromRecord(item: Record<string, unknown>, publicBaseUrl: string): ShareItem | null {
  const base = publicBaseUrl.trim().replace(/\/+$/, "");
  const id = stringField(item.id);
  const targetName = stringField(item.target_name);
  const targetKind = shareTargetKindFromAPI(item.target_kind);
  if (!id || !targetKind) return null;
  const targetType = stringField(item.target_type) || undefined;
  const targetFormat = stringField(item.target_format) || undefined;
  const validFrom = stringField(item.valid_from) || undefined;
  const validUntil = stringField(item.valid_until) || undefined;
  const ageRecipient = stringField(item.age_recipient) || undefined;
  const createdAt = stringField(item.created_at) || undefined;
  const updatedAt = stringField(item.updated_at) || undefined;
  const publicFilename = stringField(item.public_filename);
  const formatFilenames = stringMapField(item.format_filenames);
  const filenameSegment = publicFilename ? `/${encodeURIComponent(publicFilename)}` : "";
  const rawUrl = `${base}/s/${encodeURIComponent(id)}${filenameSegment}`.replace(/^\/s/, "/s");
  const publicUrl = targetKind === "subscription" && targetFormat
    ? `${rawUrl}?format=${encodeURIComponent(targetFormat)}`
    : rawUrl;
  return {
    id,
    title: stringField(item.name) || id,
    name: stringField(item.name),
    targetKind,
    ...(targetType ? { targetType } : {}),
    targetName,
    targetFormat,
    validFrom,
    validUntil,
    ageRecipient,
    args: decodeParameters(item.args === undefined ? [] : item.args, "string") as Parameter<string>[],
    createdAt,
    updatedAt,
    status: shareStatus(validFrom, validUntil),
    publicUrl,
    formatFilenames,
  };
}

function shareTargetKindFromAPI(value: unknown): ShareItem["targetKind"] | undefined {
  const kind = stringField(value);
  if (kind === "file" || kind === "subscription") {
    return kind;
  }
  return undefined;
}

function shareStatus(
  validFrom?: string,
  validUntil?: string,
): ShareItem["status"] {
  const now = Date.now();
  const from = validFrom ? Date.parse(validFrom) : Number.NaN;
  const until = validUntil ? Date.parse(validUntil) : Number.NaN;
  if (Number.isFinite(from) && now < from) return "upcoming";
  if (Number.isFinite(until) && now >= until) return "expired";
  return "valid";
}

function stringMapField(value: unknown): Record<string, string> {
  return Object.fromEntries(Object.entries(asRecord(value))
    .filter((entry): entry is [string, string] => typeof entry[1] === "string"));
}
