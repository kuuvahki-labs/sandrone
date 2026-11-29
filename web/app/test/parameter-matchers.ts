import { expect } from "vitest";

import type { Parameter } from "~/shared/parameters/model";

/** Partial declaration assertions preserve the intent of field-level contract checks. */
export function parametersContaining(entries: Parameter[]): unknown {
  return expect.arrayContaining(entries.map((entry) => expect.objectContaining({
    ...entry,
    value: partialValue(entry.value),
  })));
}

function partialValue(value: unknown): unknown {
  if (value && typeof value === "object" && "asymmetricMatch" in value && typeof value.asymmetricMatch === "function") return value;
  if (Array.isArray(value)) {
    if (value.every((entry: unknown) => entry && typeof entry === "object" && "key" in entry && "enabled" in entry && "value" in entry)) return parametersContaining(value as Parameter[]);
    return value.map(partialValue);
  }
  if (value && typeof value === "object") return expect.objectContaining(Object.fromEntries(Object.entries(value).map(([key, entry]) => [key, partialValue(entry)])));
  return value;
}
