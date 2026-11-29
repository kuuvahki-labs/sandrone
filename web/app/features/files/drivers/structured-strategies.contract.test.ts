import { describe, expect, it } from "vitest";

import type {
  ConfigAdaptiveDialect,
} from "~/features/files/config/model/adaptive-groups";
import {
  adaptiveGroupHelpers,
  defaultAdaptiveGroupOptions,
} from "~/features/files/config/model/adaptive-groups";
import {
  configNodePreviewFromSubscription,
  type ConfigNodePreviewInput,
} from "~/features/files/config/model/node-source";
import { buildConfigRelationModel } from "~/features/files/config/model/relations";
import type { ConfigTemplateID } from "~/features/files/config/model/templates";

import { requireFileDriver } from "./registry";

const CONFIG_KINDS = ["mihomo", "sing-box", "shadowrocket"] as const;
const TEMPLATE_IDS = ["minimal", "standard", "full"] as const satisfies readonly ConfigTemplateID[];
const NAMING_LOCALES = ["en-US", "zh-CN"] as const;

describe("structured file driver orchestration strategies", () => {
  it.each(CONFIG_KINDS)("keeps every %s template tier recognizable in both naming locales", (kind) => {
    const adapter = structuredAdapter(kind);

    expect(adapter.templates.list().map((template) => template.id)).toEqual(TEMPLATE_IDS);
    for (const namingLocale of NAMING_LOCALES) {
      for (const templateID of TEMPLATE_IDS) {
        const config = adapter.templates.create(templateID, namingLocale);
        expect(adapter.templates.recognize(config)).toEqual({
          adaptive: false,
          match: templateID,
          namingLocale,
       });
        expect(buildConfigRelationModel(adapter.relations.project(
          config.groups ?? [],
          config.rule_sets ?? [],
          config.rules ?? [],
        )).issues).toEqual([]);
     }
   }
 });

  it("keeps Shadowrocket configuration independent from subscription node previews", () => {
    const adapter = structuredAdapter("shadowrocket");
    const preview: ConfigNodePreviewInput = {
      subscriptionName: "provider",
      nodes: [
        { runtimeId: "first", after: { name: "raw node", type: "http", endpoint: "one.example:2" }, targetNames: { shadowrocket: "Rendered Node" } },
      ],
      warnings: [],
   };

    const normalized = configNodePreviewFromSubscription(preview);
    const projected = adapter.preview.projectNodes(normalized);

    expect(projected).toEqual([]);
    expect(adapter.preview.relationNodeNames(projected, true)).toEqual([]);
    expect(adapter.preview.validate({ formMode: "edit", preview: normalized, projectedNodes: projected, selected: true }))
      .toEqual({ valid: true });
 });

  it.each([
    { name: "unique named node", names: ["Node 1"], selected: true, expectedValid: true },
    { name: "duplicate node tags", names: ["Node 1", "Node 1"], selected: true, expectedValid: false },
    { name: "unnamed node", names: ["Node 1", ""], selected: true, expectedValid: false },
    { name: "empty preview", names: [], selected: true, expectedValid: false },
    { name: "unselected subscription", names: ["Node 1"], selected: false, expectedValid: false },
  ])("uses conservative sing-box readiness for $name", ({ names, selected, expectedValid }) => {
    const adapter = structuredAdapter("sing-box");
    const preview = configNodePreviewFromSubscription({
      subscriptionName: "provider",
      nodes: names.map((name, index) => ({
        runtimeId: `runtime-${index}`,
        after: { name, type: "ss", endpoint: `node-${index}.example:8388` },
      })),
      warnings: [],
    });
    const projectedNodes = adapter.preview.projectNodes(preview);

    expect(adapter.preview.validate({
      formMode: "create",
      preview,
      projectedNodes,
      selected,
    }).valid).toBe(expectedValid);
  });

  it("lets a fourth driver compose adaptive recognition and generation from pure helpers", () => {
    const dialect = fakeAdaptiveDialect();
    const custom = {
      ...adaptiveGroupHelpers(dialect),
      recognizesCanonicalLayer: () => false,
    };
    expect(custom.defaultOptions()).toEqual(defaultAdaptiveGroupOptions(dialect));
    expect(custom.recognizeOptions([])).toBeNull();
    expect(custom.generate(["HK-01"], { type: "race" }).groups[0]).toMatchObject({ label: "Hong Kong", members: ["HK-01"] });
  });
});

function fakeAdaptiveDialect(): ConfigAdaptiveDialect {
  return {
    anchorProblem: () => null,
    canonicalName: () => undefined,
    defaultType: "race",
    groupFilter: (group) => group.filter,
    groupMembers: (group) => Array.isArray(group.members) ? group.members.map(String) : [],
    groupName: (group) => typeof group.label === "string" ? group.label : "",
    inboundReferences: () => ({}),
    materialize: (definition, _type, nodeNames) => ({ label: definition.name, members: [...nodeNames] }),
    replaceGroupMembers: (group, members) => ({ ...group, members: [...members] }),
    requiresNodePreview: true,
    typeOptions: [{ label: "race", value: "race" }],
 };
}

function structuredAdapter(kind: typeof CONFIG_KINDS[number]) {
  const driver = requireFileDriver(kind);
  if (driver.configuration.mode !== "structured") throw new Error(`${kind} must be structured`);
  return driver.configuration.adapter;
}
