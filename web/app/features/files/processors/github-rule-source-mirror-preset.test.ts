import { runInNewContext } from "node:vm";

import { describe, expect, it } from "vitest";

import { createTranslator } from "~/shared/i18n/context";
import { parametersFromValues } from "~/shared/parameters/model";
import { formatParameters, parameterValues, parseParameters } from "~/shared/parameters/model";
import { processorParameterValues } from "~/shared/processors/model";
import type { ProcessorDetail } from "~/shared/resources/types";
import { parametersContaining } from "~/test/parameter-matchers";

import {
  GITHUB_RULE_SOURCE_MIRROR_PRESET_ID,
  GITHUB_RULE_SOURCE_MIRROR_REPLACEMENTS,
  githubRuleSourceMirrorPreset,
  githubRuleSourceMirrorProcessorPreset,
  recognizeGitHubRuleSourceMirrorProcessorPreset,
} from "./github-rule-source-mirror-preset";

describe("GitHub rule source mirror preset", () => {
  it("uses the localized shortcut label as the generated processor name", () => {
    expect(githubRuleSourceMirrorPreset.build(createTranslator("zh-CN")).name)
      .toBe("GitHub 加速");
    expect(githubRuleSourceMirrorPreset.build(createTranslator("en-US")).name)
      .toBe("GitHub acceleration");
  });

  it("serializes an editable parameterized inline file script", () => {
    const processor = githubRuleSourceMirrorProcessorPreset("GitHub 加速");
    const content = inlineScriptContent(processor);

    expect(processor).toMatchObject({
      name: "GitHub 加速",
      type: "script",
      stage: "file",
      params: parametersContaining(parametersFromValues({
        source: { type: "inline" },
        args: parametersFromValues({
          preset_id: GITHUB_RULE_SOURCE_MIRROR_PRESET_ID,
          replacements: GITHUB_RULE_SOURCE_MIRROR_REPLACEMENTS,
        }),
      })),
    });
    expect(content).toContain("// Parameters:");
    expect(content).toContain("// - preset_id:");
    expect(content).toContain("// - replacements:");
    expect(content).not.toContain("raw.githubusercontent.com");
    expect(content).not.toContain("cdn.jsdelivr.net");
  });

  it("round-trips its structured replacements through the editable args field", () => {
    const args = processorArgs();
    expect(parameterValues(parseParameters(formatParameters(parametersFromValues(args))))).toEqual(args);
  });

  it("rewrites every built-in Raw prefix in order and preserves unrelated content", () => {
    const unrelated = "https://raw.githubusercontent.com/example/rules/main/list.txt";
    const input = [
      "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/cn.mrs",
      "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geoip/cn.mrs?download=1",
      "https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/sing/geo/geosite/cn.srs",
      "https://raw.githubusercontent.com/blackmatrix7/ios_rule_script/master/rule/Shadowrocket/Apple/Apple.list",
      "https://raw.githubusercontent.com/iab0x00/ProxyRules/main/Rule/AI.txt",
      unrelated,
    ].join("\n");

    expect(runPreset(input)).toBe([
      "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@meta/geo/geosite/cn.mrs",
      "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@meta/geo/geoip/cn.mrs?download=1",
      "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@sing/geo/geosite/cn.srs",
      "https://cdn.jsdelivr.net/gh/blackmatrix7/ios_rule_script@master/rule/Shadowrocket/Apple/Apple.list",
      "https://cdn.jsdelivr.net/gh/iab0x00/ProxyRules@main/Rule/AI.txt",
      unrelated,
    ].join("\n"));

    expect(runPreset("a", { replacements: [["a", "ab"], ["ab", "done"]] })).toBe("done");
  });

  it("is idempotent and preserves the rest of the file envelope", () => {
    const input = {
      stage: "file",
      file: {
        name: "config.yaml",
        kind: "mihomo",
        content: "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@meta/geo/geosite/cn.mrs",
        meta: { owner: "user" },
        warnings: [{ code: "existing", message: "keep" }],
      },
      warnings: [{ code: "chain", message: "keep" }],
    };
    const expected = { ...structuredClone(input), args: processorArgs() };

    expect(runEnvelope(input)).toEqual(expected);
    expect(runEnvelope({ stage: "file", warnings: [] })).toEqual({
      stage: "file",
      warnings: [],
      args: processorArgs(),
    });
  });

  it("rejects missing, malformed, and request-overridden managed parameters", () => {
    expect(() => runEnvelope({ file: { content: "a" } }, { replacements: {} })).toThrow("requires ordered");
    expect(() => runEnvelope({ file: { content: "a" } }, { replacements: [["a", 1]] })).toThrow("requires ordered");
    expect(() => runEnvelopeWithArgs({ file: { content: "a" } }, { preset_id: GITHUB_RULE_SOURCE_MIRROR_PRESET_ID })).toThrow("replacements");
    expect(() => runEnvelope({
      file: { content: "a" },
      request: { args: { replacements: "[]" } },
    })).toThrow("cannot be overridden");
  });

  it("recognizes edited new parameters and legacy marker processors", () => {
    const processor = githubRuleSourceMirrorProcessorPreset("GitHub 加速");
    const source = processorParameterValues(processor)?.source as Record<string, unknown>;
    const args = processorParameterValues(processor)?.args as Record<string, unknown>;

    expect(recognizeGitHubRuleSourceMirrorProcessorPreset(processor)).toBe(true);
    expect(recognizeGitHubRuleSourceMirrorProcessorPreset({
      ...processor,
      params: parametersFromValues({ source, args: parametersFromValues({ ...args, replacements: [] }) }),
    })).toBe(true);
    expect(recognizeGitHubRuleSourceMirrorProcessorPreset({
      type: "script",
      params: parametersFromValues({
        source: {
          type: "inline",
          content: "// sandrone:file-preset=github-rule-source-rewrite\nfunction main(input) { return input; }",
        },
      }),
    })).toBe(true);
    expect(recognizeGitHubRuleSourceMirrorProcessorPreset({
      ...processor,
      params: parametersFromValues({ source: { ...source, content: "function main(input) { return input; }" }, args }),
    })).toBe(false);
    expect(recognizeGitHubRuleSourceMirrorProcessorPreset({
      ...processor,
      params: parametersFromValues({ source: { type: "file", name: "rewrite.js" }, args }),
    })).toBe(false);
    expect(recognizeGitHubRuleSourceMirrorProcessorPreset({ ...processor, type: "merge" })).toBe(false);
  });
});

function inlineScriptContent(processor: ProcessorDetail): string {
  const source = processorParameterValues(processor)?.source as Record<string, unknown> | undefined;
  if (typeof source?.content !== "string") throw new Error("expected inline script content");
  return source.content;
}

function processorArgs(): Record<string, unknown> {
  const processor = githubRuleSourceMirrorProcessorPreset("GitHub 加速");
  return structuredClone(processorParameterValues(processor)?.args as Record<string, unknown>);
}

function runPreset(content: string, argsPatch: Record<string, unknown> = {}): string {
  return runEnvelope({ file: { content } }, argsPatch).file.content;
}

function runEnvelope<T extends Record<string, unknown>>(input: T, argsPatch: Record<string, unknown> = {}): T & { args: Record<string, unknown> } {
  return runEnvelopeWithArgs(input, { ...processorArgs(), ...argsPatch });
}

function runEnvelopeWithArgs<T extends Record<string, unknown>>(input: T, args: Record<string, unknown>): T & { args: Record<string, unknown> } {
  const envelope = { ...input, args };
  const context: {
    api: { json: { parse: (value: string) => unknown } };
    input: typeof envelope;
    output?: typeof envelope;
  } = {
    api: { json: { parse: (value) => JSON.parse(value) as unknown } },
    input: envelope,
  };
  runInNewContext(
    `${inlineScriptContent(githubRuleSourceMirrorProcessorPreset("GitHub 加速"))}\nglobalThis.output = main(input, api);`,
    context,
  );
  if (!context.output) throw new Error("expected script output");
  return context.output;
}
