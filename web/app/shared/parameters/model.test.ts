import { describe, expect, it } from "vitest";

import { decodeParameters, formatParameters, type Parameter, parameterValues, parseParameters } from "./model";

describe("parameter declarations", () => {
  it("round-trips order, comments, switches and strings", () => {
    const entries: Parameter<string>[] = [
      { key: 'ab"cd', value: " first\nsecond ", enabled: false, comment: "説明\n  aligned" },
      { key: "line\nbreak", value: "https://example.com/#part=a", enabled: true },
      { key: "#flag", value: "", enabled: true, comment: "" },
      { key: "has=separator", value: '"quoted"', enabled: true },
      { key: "!disabled", value: "true", enabled: true },
    ];
    expect(parseParameters(formatParameters(entries, "string"), "string")).toEqual(entries);
    expect(parameterValues(entries)).not.toHaveProperty('ab"cd');
  });
  it("preserves JSON types and strings that resemble JSON", () => {
    const values = [true, false, null, 0, 2.5, "true", "123", "null", "[1]", { nested: [false, "x"] }, ["x", 1], ""];
    const entries = values.map((value, index) => ({ key: `v${index}`, value, enabled: true }));
    expect(parseParameters(formatParameters(entries), "json")).toEqual(entries);
  });
  it("associates notes and disabled declarations independently", () => {
    expect(parseParameters("# Used at home\nprofile=home\n# Temporary\n! chain=0", "string")).toEqual([
      { key: "profile", value: "home", enabled: true, comment: "Used at home" },
      { key: "chain", value: "0", enabled: false, comment: "Temporary" },
    ]);
    expect(parseParameters("url=https://example.com/#fragment", "string")[0].value).toBe("https://example.com/#fragment");
    expect(parseParameters("value= padded ", "string")[0].value).toBe(" padded ");
  });
  it("rejects duplicates, orphan comments, incomplete JSON and old map shapes", () => {
    expect(() => parseParameters("x=1\n! x=2")).toThrow("Duplicate");
    expect(() => parseParameters("# lost note")).toThrow("comment");
    expect(() => parseParameters('x={"incomplete":')).toThrow("Line 1");
    expect(() => decodeParameters({ x: 1 })).toThrow("array");
    expect(() => decodeParameters([{ key: "x", value: 0 }])).toThrow();
    expect(() => decodeParameters([{ key: "x", enabled: true }])).toThrow();
    expect(() => decodeParameters([{ key: "x", value: false, enabled: true }], "string")).toThrow("strings");
  });
});
