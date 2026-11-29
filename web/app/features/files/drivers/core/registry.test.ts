import { describe, expect, it } from "vitest";

import { parametersFromValues } from "~/shared/parameters/model";
import { processorParameterValues } from "~/shared/processors/model";

import type {
  FileDriverDefinition,
  StructuredFileConfigurationAdapter,
} from "./file-driver";
import type { FileProcessorPreset } from "./processor-presets";
import { createFileDriverRegistry } from "./registry";

describe("file driver core registry", () => {
  it("orders creation choices and resolves them to the correct driver", () => {
    const late = rawOnlyDriver("late-client", "late-client", 30);
    const early = rawOnlyDriver("early-client", "early-client", 10);
    const registry = createFileDriverRegistry([late, early]);

    expect(registry.drivers.map((driver) => driver.kind)).toEqual(["early-client", "late-client"]);
    expect(registry.createPresets.map((preset) => preset.source)).toEqual(["early-client", "late-client"]);
    expect(registry.get("early-client")?.kind).toBe("early-client");
    expect(registry.resolveCreatePreset("late-client")?.kind).toBe("late-client");
  });

  it("registers a raw-only future driver without requiring UI or a structured adapter", () => {
    const registry = createFileDriverRegistry([rawOnlyDriver()]);

    expect(registry.get("future-client")).toMatchObject({
      kind: "future-client",
      configuration: { mode: "raw" },
    });
    expect(registry.resolveCreatePreset("future-client")).toEqual({
      kind: "future-client",
      source: "future-client",
      sourceType: "inline",
      order: 100,
      initialName: "future.json",
    });
  });

  it("keeps the shared registry's editor options stable across edits", () => {
    const definition = structuredDriver();
    if (definition.configuration.mode !== "structured") throw new Error("expected structured fixture");
    const registry = createFileDriverRegistry([definition]);
    const driver = registry.get("future-client");
    if (driver?.configuration.mode !== "structured") throw new Error("expected structured registration");
    const replacement = { label: "Auto", value: "auto" };

    Reflect.set(definition.configuration.adapter.groups.typeOptions, "0", replacement);
    Reflect.set(driver.configuration.adapter.groups.typeOptions, "0", replacement);

    expect(registry.get("future-client")).toMatchObject({
      configuration: { adapter: { groups: { typeOptions: [{ label: "Select", value: "select" }] } } },
    });
  });

  it("rejects an empty kind", () => {
    expect(() => createFileDriverRegistry([rawOnlyDriver("", "empty")]))
      .toThrow(/file kind.*empty/);
  });

  it("rejects duplicate kind and create-source registrations", () => {
    const driver = rawOnlyDriver();

    expect(() => createFileDriverRegistry([driver, driver]))
      .toThrow(/duplicate file kind/);
    expect(() => createFileDriverRegistry([
      driver,
      rawOnlyDriver("another-client", "future-client"),
    ])).toThrow(/duplicate file create source/);
  });

  it("rejects a structured driver without its required adapter", () => {
    const malformed = {
      ...rawOnlyDriver(),
      configuration: { mode: "structured" },
    } as unknown as FileDriverDefinition;

    expect(() => createFileDriverRegistry([malformed]))
      .toThrow(/requires a configuration adapter/);
  });

  it("rejects a creation preset owned by a different driver", () => {
    const malformed: FileDriverDefinition = {
      ...rawOnlyDriver(),
      createPresets: [{
        ...rawOnlyDriver().createPresets[0],
        kind: "another-client",
      }],
    };

    expect(() => createFileDriverRegistry([malformed]))
      .toThrow(/creation preset.*must match its driver kind/);
  });

  it("rejects a structured adapter owned by a different driver", () => {
    const malformed: FileDriverDefinition = {
      ...structuredDriver(),
      configuration: {
        mode: "structured",
        adapter: structuredAdapterFixture("another-client"),
      },
    };

    expect(() => createFileDriverRegistry([malformed]))
      .toThrow(/configuration adapter kind must match/);
  });

  it("rejects empty and duplicate processor preset IDs during registry construction", () => {
    expect(() => registryWithPresets([processorPreset("")]))
      .toThrow(/preset id.*empty/);
    expect(() => registryWithPresets([
      processorPreset("duplicate"),
      processorPreset("duplicate"),
    ])).toThrow(/duplicate file processor preset id/);
  });

  it("rejects missing processor preset dependency and conflict IDs during registry construction", () => {
    expect(() => registryWithPresets([
      processorPreset("dependent", { dependencies: ["missing"] }),
    ])).toThrow(/unknown dependency: missing/);
    expect(() => registryWithPresets([
      processorPreset("exclusive", { conflicts: ["missing"] }),
    ])).toThrow(/unknown conflict: missing/);
  });

  it("rejects processor preset dependency cycles during registry construction", () => {
    expect(() => registryWithPresets([
      processorPreset("first", { dependencies: ["second"] }),
      processorPreset("second", { dependencies: ["first"] }),
    ])).toThrow(/dependency cycle/);
  });

  it("rejects processor preset self-dependencies during registry construction", () => {
    expect(() => registryWithPresets([
      processorPreset("self", { dependencies: ["self"] }),
    ])).toThrow(/must not depend on itself/);
  });
});

function rawOnlyDriver(
  kind = "future-client",
  source = kind,
  order = 100,
): FileDriverDefinition {
  return {
    kind,
    presentation: {
      labelKey: "files.kind.static",
      icon: "file",
    },
    configuration: { mode: "raw" },
    createPresets: [{
      kind,
      source,
      sourceType: "inline",
      order,
      initialName: "future.json",
    }],
    source: {
      defaultBase: () => "{}",
      basePlaceholder: "{}",
      remoteURLPlaceholder: "https://example.com/future.json",
      syntax: "json",
      strategy: "optional-base",
      validate: () => null,
    },
    processors: {
      defaults: () => [],
      mergeModes: ["json_overlay", "json_override"],
      presets: [],
      validate: () => [],
    },
  };
}

function structuredDriver(kind = "future-client"): FileDriverDefinition {
  const raw = rawOnlyDriver(kind);
  return {
    ...raw,
    configuration: {
      mode: "structured",
      adapter: structuredAdapterFixture(kind),
    },
    processors: {
      ...raw.processors,
      presets: [processorPreset("base")],
    },
  };
}

function registryWithPresets(presets: readonly FileProcessorPreset[]) {
  const driver = rawOnlyDriver();
  return createFileDriverRegistry([{
    ...driver,
    processors: { ...driver.processors, presets },
  }]);
}

function processorPreset(
  id: string,
  edges: {
    dependencies?: readonly string[];
    conflicts?: readonly string[];
  } = {},
): FileProcessorPreset {
  return {
    id,
    category: "network",
    labelKey: "files.kind.static",
    defaultOn: false,
    dependencies: edges.dependencies ?? [],
    conflicts: edges.conflicts ?? [],
    build: () => ({ type: "merge", params: parametersFromValues({ content: id }) }),
    recognize: (processor) => processor.type === "merge" && processorParameterValues(processor)?.content === id,
  };
}

function structuredAdapterFixture(kind: string): StructuredFileConfigurationAdapter {
  return {
    adaptive: {
      typeOptions: [{ label: "Select", value: "select" }],
    },
    groups: {
      typeOptions: [{ label: "Select", value: "select" }],
    },
    kind,
    preview: {},
    references: {
      groupBuiltins: ["DIRECT"],
      rulePolicyBuiltins: ["DIRECT", "REJECT"],
    },
    relations: {},
    ruleSets: {
      formatOptions: [{ label: "YAML", value: "yaml" }],
    },
    rules: {},
    templates: {},
  } as unknown as StructuredFileConfigurationAdapter;
}
