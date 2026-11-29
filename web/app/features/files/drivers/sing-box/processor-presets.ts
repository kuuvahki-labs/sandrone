import { isRecord } from "~/features/files/config/model/editor-model";
import { configAnchorName, type ConfigNamingLocale } from "~/features/files/config/model/naming";
import type {
  FileProcessorPreset,
  FileProcessorPresetCategory,
} from "~/features/files/drivers/core/processor-presets";
import legacySingBoxOutboundAdapterScript from "~/features/files/drivers/sing-box/legacy/sing-box-outbound-adapter-reject-empty.js?raw";
import legacySingBoxTailscaleExternalScript from "~/features/files/drivers/sing-box/legacy/sing-box-tailscale-external.js?raw";
import { githubRuleSourceMirrorPreset } from "~/features/files/processors/github-rule-source-mirror-preset";
import {
  orderedRuleProcessorPreset,
  type OrderedRuleProcessorPresetOptions,
  recognizeOrderedRuleProcessorPreset,
} from "~/features/files/processors/ordered-rule-preset";
import singBoxFakeIPCompatScript from "~/features/files/processors/scripts/sing-box-fakeip-compat.js?raw";
import singBoxFakeIPRuleSetGeodataScript from "~/features/files/processors/scripts/sing-box-fakeip-ruleset-geodata.js?raw";
import singBoxOutboundAdapterScript from "~/features/files/processors/scripts/sing-box-outbound-adapter.js?raw";
import singBoxTailscaleExternalScript from "~/features/files/processors/scripts/sing-box-tailscale-external.js?raw";
import type { Translator } from "~/shared/i18n/context";
import { mergeParameterValues, parameterValues } from "~/shared/parameters/model";
import { parametersFromValues } from "~/shared/parameters/model";
import { processorParameterValues } from "~/shared/processors/model";
import type { ProcessorDetail } from "~/shared/resources/types";

export type SingBoxProcessorPresetID =
  | "outbound-adapter"
  | "quic-fallback"
  | "tailscale-external"
  | "fakeip-compat"
  | "fakeip-ruleset-geodata";
type SingBoxOrderedRuleProcessorPresetID = "quic-fallback";
type SingBoxScriptProcessorPresetID =
  | "tailscale-external"
  | "fakeip-compat"
  | "fakeip-ruleset-geodata";

const MANAGED_SCRIPTS: Readonly<Record<SingBoxScriptProcessorPresetID, string>> = {
  "tailscale-external": singBoxTailscaleExternalScript,
  "fakeip-compat": singBoxFakeIPCompatScript,
  "fakeip-ruleset-geodata": singBoxFakeIPRuleSetGeodataScript,
};

const FAKEIP_COMPAT_DOMAIN = [
  "time-ios.apple.com",
  "ntp.ntsc.ac.cn",
  "mesu.apple.com",
  "swscan.apple.com",
  "swquery.apple.com",
  "swdownload.apple.com",
  "swcdn.apple.com",
  "swdist.apple.com",
  "music.163.com",
  "y.qq.com",
  "streamoc.music.tc.qq.com",
  "mobileoc.music.tc.qq.com",
  "isure.stream.qqmusic.qq.com",
  "dl.stream.qqmusic.qq.com",
  "aqqmusic.tc.qq.com",
  "amobile.music.tc.qq.com",
  "songsearch.kugou.com",
  "trackercdn.kugou.com",
  "music.migu.cn",
  "ps.res.netease.com",
];

const FAKEIP_COMPAT_DOMAIN_SUFFIX = [
  "cmbchina.com",
  "cmbimg.com",
  "sandai.net",
  "n0808.com",
  "uu.163.com",
  "oray.com",
  "orayimg.com",
];

const FAKEIP_COMPAT_DOMAIN_REGEX = [
  "^time\\.[^.]+\\.gov$",
  "^time\\.[^.]+\\.edu\\.cn$",
  "^time\\.[^.]+\\.apple\\.com$",
  ...Array.from({ length: 7 }, (_, index) => `^time${index + 1}\\.[^.]+\\.com$`),
  ...Array.from({ length: 7 }, (_, index) => `^ntp${index + 1}\\.[^.]+\\.com$`),
  "^[^.]+\\.time\\.edu\\.cn$",
  "^[^.]+\\.ntp\\.org\\.cn$",
  "^[^.]+\\.music\\.163\\.com$",
  "^[^.]+\\.y\\.qq\\.com$",
  "^[^.]+\\.kuwo\\.cn$",
  "^[^.]+\\.music\\.migu\\.cn$",
  "^[^.]+\\.mcdn\\.bilivideo\\.cn$",
];

const ORDERED_RULE_PRESETS: Record<
  SingBoxOrderedRuleProcessorPresetID,
  OrderedRuleProcessorPresetOptions
> = {
  "quic-fallback": {
    id: "quic-fallback",
    kind: "sing-box",
    rules: [{ protocol: "quic", action: "reject" }],
  },
};

export function singBoxProcessorPreset(id: SingBoxProcessorPresetID, name: string): ProcessorDetail {
  if (id === "outbound-adapter") return outboundAdapterProcessor(name);
  if (isOrderedRulePresetID(id)) return orderedRuleProcessorPreset(ORDERED_RULE_PRESETS[id], name);
  return managedScriptProcessor(id, name);
}

export const singBoxProcessorPresets: readonly FileProcessorPreset[] = [
  {
    id: "outbound-adapter",
    configurationUse: {
      matches: (settings) => isRecord(settings) && Array.isArray(settings.groups)
        && settings.groups.some((group) => isRecord(group) && (Object.hasOwn(group, "filter") || Object.hasOwn(group, "exclude-filter"))),
      missingNoticeKey: "files.config.outboundAdapterProcessorMissing",
    },
    category: "network",
    labelKey: "processors.filePreset.singBox.outboundAdapter.label",
    defaultOn: true,
    dependencies: [],
    conflicts: [],
    build: (t) => outboundAdapterProcessor(t("processors.filePreset.singBox.outboundAdapter.label")),
    recognize: (processor) => {
      if (processor.type !== "script" || !isRecord(processorParameterValues(processor))) return false;
      const source = processorParameterValues(processor).source;
      return isExactRecord(source, ["content", "type"])
        && source.type === "inline"
        && (source.content === singBoxOutboundAdapterScript
          || source.content === legacySingBoxOutboundAdapterScript);
    },
    isCurrent: (processor) => processor.type === "script"
      && isRecord(processorParameterValues(processor))
      && inlineSourceContent(processorParameterValues(processor).source) === singBoxOutboundAdapterScript,
    refresh: (processor) => ({
      ...processor,
      enabled: true,
      type: "script",
      stage: "file",
      params: mergeParameterValues(processor.params, {
        ...parameterValues(processor.params, true),
        source: { type: "inline", content: singBoxOutboundAdapterScript },
      }),
    }),
    configurationNotices: (processor, settings) => {
      const args = processorParameterValues(processor)?.args;
      const target = isRecord(args) ? args.default_outbound : undefined;
      if (typeof target !== "string" || !target.trim() || !isRecord(settings)) return [];
      const groups = Array.isArray(settings.groups) ? settings.groups : [];
      if (groups.some((group) => isRecord(group) && group.tag === target)) return [];
      return [{ messageKey: "files.config.defaultOutboundReferenceMissing", params: { target } }];
    },
  },
  githubRuleSourceMirrorPreset,
  orderedRuleDescriptor(
    ORDERED_RULE_PRESETS["quic-fallback"],
    "network",
    "processors.filePreset.singBox.quicFallback.label",
  ),
  managedScriptDescriptor("tailscale-external", "tailscale", "processors.filePreset.singBox.tailscaleExternal.label"),
  managedScriptDescriptor(
    "fakeip-compat",
    "network",
    "processors.filePreset.singBox.fakeIPCompat.label",
    [],
    ["fakeip-ruleset-geodata"],
    true,
  ),
  managedScriptDescriptor(
    "fakeip-ruleset-geodata",
    "network",
    "processors.filePreset.singBox.fakeIPRuleSetGeodata.label",
    [],
    ["fakeip-compat"],
    true,
  ),
];

export function defaultSingBoxProcessors(t: Translator, { namingLocale }: { namingLocale: ConfigNamingLocale }): ProcessorDetail[] {
  return singBoxProcessorPresets
    .filter((preset) => preset.defaultOn)
    .map((preset) => {
      const processor = preset.build(t);
      return preset.id === "outbound-adapter"
        ? { ...processor, params: parametersFromValues({ ...processorParameterValues(processor), args: parametersFromValues({ default_outbound: configAnchorName(namingLocale) }) }) }
        : processor;
    });
}

function outboundAdapterProcessor(name: string): ProcessorDetail {
  return {
    name,
    type: "script",
    stage: "file",
    params: parametersFromValues({ source: { type: "inline", content: singBoxOutboundAdapterScript } }),
  };
}

function orderedRuleDescriptor(
  options: OrderedRuleProcessorPresetOptions,
  category: FileProcessorPresetCategory,
  labelKey: FileProcessorPreset["labelKey"],
  dependencies: readonly SingBoxProcessorPresetID[] = [],
  conflicts: readonly SingBoxProcessorPresetID[] = [],
): FileProcessorPreset {
  return {
    id: options.id,
    category,
    labelKey,
    defaultOn: false,
    dependencies,
    conflicts,
    build: (t) => orderedRuleProcessorPreset(options, t(labelKey)),
    recognize: (processor) => recognizeOrderedRuleProcessorPreset(processor, options),
  };
}

function managedScriptProcessor(id: SingBoxScriptProcessorPresetID, name: string): ProcessorDetail {
  return {
    name,
    type: "script",
    stage: "file",
    params: parametersFromValues({
      source: {
        type: "inline",
        content: MANAGED_SCRIPTS[id],
      },
      args: parametersFromValues(managedScriptDefaultArgs(id)),
    }),
  };
}

function managedScriptDescriptor(
  id: SingBoxScriptProcessorPresetID,
  category: FileProcessorPresetCategory,
  labelKey: FileProcessorPreset["labelKey"],
  dependencies: readonly SingBoxProcessorPresetID[] = [],
  conflicts: readonly SingBoxProcessorPresetID[] = [],
  replaceConflictsInPlace = false,
): FileProcessorPreset {
  return {
    id,
    category,
    labelKey,
    defaultOn: false,
    dependencies,
    conflicts,
    replaceConflictsInPlace,
    build: (t) => managedScriptProcessor(id, t(labelKey)),
    recognize: (processor) => recognizeManagedScriptProcessor(id, processor),
    isCurrent: (processor) => isCurrentManagedScriptProcessor(id, processor),
  };
}

function managedScriptDefaultArgs(id: SingBoxScriptProcessorPresetID): Record<string, unknown> {
  switch (id) {
    case "fakeip-compat": return {
      preset_id: id,
      domain: [...FAKEIP_COMPAT_DOMAIN],
      domain_suffix: [...FAKEIP_COMPAT_DOMAIN_SUFFIX],
      domain_regex: [...FAKEIP_COMPAT_DOMAIN_REGEX],
      server: "",
    };
    case "fakeip-ruleset-geodata": return { preset_id: id, server: "" };
    default: return { preset_id: id };
  }
}

function recognizeManagedScriptProcessor(
  id: SingBoxScriptProcessorPresetID,
  processor: Pick<ProcessorDetail, "type" | "params">,
): boolean {
  if (processor.type !== "script" || !isRecord(processorParameterValues(processor))) return false;
  const source = inlineSourceContent(processorParameterValues(processor).source);
  if (source === null) return false;
  if (source === MANAGED_SCRIPTS[id]) return validManagedScriptArgs(id, processorParameterValues(processor).args);
  return isLegacyTailscaleSource(id, source) && validLegacyTailscaleArgs(id, processorParameterValues(processor).args);
}

function isCurrentManagedScriptProcessor(
  id: SingBoxScriptProcessorPresetID,
  processor: Pick<ProcessorDetail, "type" | "params">,
): boolean {
  return processor.type === "script"
    && isRecord(processorParameterValues(processor))
    && inlineSourceContent(processorParameterValues(processor).source) === MANAGED_SCRIPTS[id]
    && isRecord(processorParameterValues(processor).args)
    && (processorParameterValues(processor).args as Record<string, unknown>).preset_id === id;
}

function validManagedScriptArgs(id: SingBoxScriptProcessorPresetID, value: unknown): boolean {
  if (!isRecord(value) || value.preset_id !== id) return false;
  switch (id) {
    case "fakeip-compat": return isExactRecord(value, ["domain", "domain_regex", "domain_suffix", "preset_id", "server"])
      && isStringArray(value.domain)
      && isStringArray(value.domain_suffix)
      && isStringArray(value.domain_regex)
      && typeof value.server === "string";
    case "fakeip-ruleset-geodata": return isExactRecord(value, ["preset_id", "server"])
      && typeof value.server === "string";
    default: return isExactRecord(value, ["preset_id"]);
  }
}

function validLegacyTailscaleArgs(id: SingBoxScriptProcessorPresetID, value: unknown): boolean {
  return id === "tailscale-external" && (value === undefined || isExactRecord(value, []));
}

function inlineSourceContent(value: unknown): string | null {
  return isExactRecord(value, ["content", "type"])
    && value.type === "inline"
    && typeof value.content === "string"
    ? value.content
    : null;
}

function isLegacyTailscaleSource(id: SingBoxScriptProcessorPresetID, source: string): boolean {
  return id === "tailscale-external" && source === legacySingBoxTailscaleExternalScript;
}

function isStringArray(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item) => typeof item === "string");
}

function isExactRecord(
  value: unknown,
  expectedKeys: readonly string[],
): value is Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return false;
  const keys = Object.keys(value).sort();
  return keys.length === expectedKeys.length
    && keys.every((key, index) => key === expectedKeys[index]);
}

function isOrderedRulePresetID(
  id: SingBoxProcessorPresetID,
): id is SingBoxOrderedRuleProcessorPresetID {
  return id === "quic-fallback";
}
