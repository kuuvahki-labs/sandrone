import Checkbox from "@mui/material/Checkbox";
import FormControlLabel from "@mui/material/FormControlLabel";
import TextField from "@mui/material/TextField";

import {
  newProbeProcessorParams,
  probeMethodForDisplay,
  probeMethodPatch,
} from "~/features/subscriptions/model/probe-processor";
import type { ProbeDefaultsInput } from "~/shared/api/client";
import {
  millisecondsToSecondsInput,
  secondsInputToMilliseconds,
} from "~/shared/api/duration";
import { useUICapabilities } from "~/shared/capabilities/context";
import { type Translator, useI18n } from "~/shared/i18n/context";
import { parameterValues } from "~/shared/parameters/model";
import {
  ProcessorEditorList,
  type ProcessorParamsEditorProps,
} from "~/shared/processors/components/processor-editor-list";
import {
  defaultScriptParams,
  ScriptProcessorParamsEditor,
} from "~/shared/processors/components/script-processor-params-editor";
import {
  arrayValue,
  createProcessorDraftId,
  customProcessorName,
  linesToList,
  listToLines,
  listToText,
  numberInputValue,
  numberOrEmpty,
  type ProcessorDraft,
  processorEnabledProperty,
  processorIsEnabled,
  stringValue,
  textToList,
} from "~/shared/processors/model";
import type { ProcessorDetail, RemoteInputDefaults, ResourceOption } from "~/shared/resources/types";
import { SelectField } from "~/shared/ui/form-fields";
import { ProbeURLField } from "~/shared/ui/probe-url-field";

const fields = ["name", "type", "server"];
const fieldOptions = fields.map((field) => ({ value: field, label: field }));

export function ProcessorBuilder({ actionsContainer, defaultValue = [], onDirty, onValueChange, probeCacheTTLSeconds, probeDefaults, remoteDefaults = emptyRemoteDefaults, scriptFiles = [], scriptTimeoutMS }: { actionsContainer?: HTMLElement | null; defaultValue?: ProcessorDetail[]; onDirty?: () => void; onValueChange?: (value: ProcessorDetail[]) => void; probeCacheTTLSeconds: number; probeDefaults: ProbeDefaultsInput; remoteDefaults?: RemoteInputDefaults; scriptFiles?: ResourceOption[]; scriptTimeoutMS?: number }) {
  const { t } = useI18n();
  const { hasFeature } = useUICapabilities();
  const options = processorOptions(t, hasFeature("probe.enabled"));

  const renderParamsEditor = (props: ProcessorParamsEditorProps) => (
    <ProcessorParamsEditor {...props} probeCacheTTLSeconds={probeCacheTTLSeconds} probeDefaults={probeDefaults} remoteDefaults={remoteDefaults} scriptFiles={scriptFiles} scriptTimeoutMS={scriptTimeoutMS} />
  );

  return (
    <ProcessorEditorList
      actionsContainer={actionsContainer}
      createDraftId={createProcessorID}
      defaultParams={defaultParams}
      defaultType="script"
      defaultValue={defaultValue}
      draftProcessors={draftProcessors}
      paramsEditor={renderParamsEditor}
      processorOptions={options}
      serializeDraft={(draft) => serializeDraft(draft, t)}
      onDirty={onDirty}
      onValueChange={onValueChange}
    />
  );
}

function ProcessorParamsEditor({ draft, onChange, probeCacheTTLSeconds, probeDefaults, remoteDefaults, scriptFiles, scriptTimeoutMS }: ProcessorParamsEditorProps & { probeCacheTTLSeconds: number; probeDefaults: ProbeDefaultsInput; remoteDefaults: RemoteInputDefaults; scriptFiles: ResourceOption[]; scriptTimeoutMS?: number }) {
  const { t } = useI18n();
  const params = parameterValues(draft.params, true);
  switch (draft.type) {
    case "filter": {
      const match = stringValue(params.match) || "regex";
      return (
        <>
          <SelectField label={t("processors.filter.action")} options={filterActionOptions(t)} value={stringValue(params.action) || "keep"} onChange={(value) => onChange({ action: value })} />
          <SelectField label={t("processors.filter.field")} options={fieldOptions} value={stringValue(params.field) || "name"} onChange={(value) => onChange({ field: value })} />
          <SelectField label={t("processors.filter.match")} options={filterMatchOptions(t)} value={match} onChange={(value) => onChange({ match: value, pattern: undefined, values: undefined })} />
          {match === "in" ? (
            <TextField fullWidth label={t("processors.filter.value")} placeholder="ss, vmess" value={listToText(params.values)} onChange={(event) => onChange({ values: textToList(event.target.value) })} />
          ) : (
            <TextField fullWidth label={t("processors.filter.pattern")} placeholder={t("processors.filter.patternPlaceholder")} value={stringValue(params.pattern)} onChange={(event) => onChange({ pattern: event.target.value })} />
          )}
        </>
      );
    }
    case "dedup":
      return (
        <>
          <SelectField
            label={t("processors.dedup.strategy")}
            options={[
              { value: "name", label: t("labels.name") },
              { value: "random_suffix", label: t("processors.dedup.randomSuffix") },
              { value: "connection", label: t("processors.dedup.connection") },
              { value: "fields", label: t("processors.dedup.fields") },
            ]}
            value={stringValue(params.strategy) || "name"}
            onChange={(value) => onChange({ strategy: value, fields: value === "fields" ? arrayValue(params.fields) : undefined })}
          />
          {stringValue(params.strategy) === "fields" ? (
            <TextField fullWidth label={t("processors.field")} placeholder="server, port" value={listToText(params.fields)} onChange={(event) => onChange({ fields: textToList(event.target.value) })} />
          ) : null}
        </>
      );
    case "rename": {
      const mode = stringValue(params.mode);
      return (
        <>
          <FormControlLabel
            className="md:col-span-2"
            control={<Checkbox checked={params.trim === true} onChange={(event) => onChange({ trim: event.target.checked ? true : undefined })} />}
            label={t("processors.rename.stripWhitespace")}
          />
          <TextField fullWidth multiline className="md:col-span-2" label={t("processors.rename.removeFragments")} minRows={4} placeholder={t("processors.rename.removeFragmentsPlaceholder")} value={listToLines(params.strip)} onChange={(event) => onChange({ strip: linesToList(event.target.value) })} />
          <SelectField label={t("processors.rename.mode")} options={renameModeOptions(t)} value={mode} onChange={(value) => onChange({ mode: value, pattern: undefined, replacement: undefined, value: undefined })} />
          {mode === "replace" ? (
            <>
              <TextField fullWidth label={t("processors.rename.pattern")} value={stringValue(params.pattern)} onChange={(event) => onChange({ pattern: event.target.value })} />
              <TextField fullWidth label={t("processors.rename.replacement")} value={stringValue(params.replacement)} onChange={(event) => onChange({ replacement: event.target.value })} />
            </>
          ) : null}
          {mode === "prefix" || mode === "suffix" || mode === "template" ? (
            <TextField fullWidth label={t("processors.rename.content")} value={stringValue(params.value)} onChange={(event) => onChange({ value: event.target.value })} />
          ) : null}
        </>
      );
    }
    case "sort":
      return <TextField fullWidth label={t("processors.sort.field")} placeholder="+name, -server" value={stringValue(params.by) || "+name"} onChange={(event) => onChange({ by: event.target.value })} />;
    case "quick_settings":
      return (
        <>
          <SelectField label="UDP" options={quickValues(t)} value={stringValue(params.udp)} onChange={(value) => onChange({ udp: value || undefined })} />
          <SelectField label="TFO" options={quickValues(t)} value={stringValue(params.tfo)} onChange={(value) => onChange({ tfo: value || undefined })} />
		  <SelectField label={t("processors.quick.reuse")} options={quickValues(t)} value={stringValue(params.reuse)} onChange={(value) => onChange({ reuse: value || undefined })} />
          <SelectField label={t("processors.quick.allowInsecure")} options={quickValues(t)} value={stringValue(params.allow_insecure)} onChange={(value) => onChange({ allow_insecure: value || undefined })} />
          <SelectField label="VMess AEAD" options={quickValues(t)} value={stringValue(params.vmess_aead)} onChange={(value) => onChange({ vmess_aead: value || undefined })} />
        </>
      );
    case "probe": {
      const method = stringValue(params.method);
      const effectiveMethod = probeMethodForDisplay(params, probeDefaults);
      const showNTPServer = effectiveMethod === "udp_ntp";
      const showURLTarget = effectiveMethod === "url_test";
      return (
        <>
          <SelectField label={t("processors.probe.method")} options={probeMethodOptions(t, probeDefaults.method)} value={method} onChange={(value) => onChange(probeMethodPatch(value))} />
          {showNTPServer ? (
            <TextField fullWidth label={t("processors.probe.ntpServer")} placeholder={probeDefaults.ntp_server} value={stringValue(params.ntp_server)} onChange={(event) => onChange({ ntp_server: event.target.value })} />
          ) : null}
          {showURLTarget ? (
            <>
              <ProbeURLField label={t("processors.probe.url")} placeholder={probeDefaults.url} value={stringValue(params.url)} onChange={(url) => onChange({ url })} />
              <TextField fullWidth label={t("processors.probe.expectedStatus")} placeholder={probeDefaults.expected_status} value={stringValue(params.expected_status)} onChange={(event) => onChange({ expected_status: event.target.value })} />
            </>
          ) : null}
          <TextField fullWidth label={t("processors.probe.connectTimeoutMs")} placeholder={millisecondsToSecondsInput(probeDefaults.connect_timeout_ms || undefined)} slotProps={{ htmlInput: durationInputProps }} type="number" value={millisecondsToSecondsInput(params.connect_timeout_ms)} onChange={(event) => onChange({ connect_timeout_ms: secondsInputToMilliseconds(event.target.value) })} />
          <TextField fullWidth label={t("files.form.timeoutMs")} placeholder={millisecondsToSecondsInput(probeDefaults.timeout_ms)} slotProps={{ htmlInput: durationInputProps }} type="number" value={millisecondsToSecondsInput(params.timeout_ms)} onChange={(event) => onChange({ timeout_ms: secondsInputToMilliseconds(event.target.value) })} />
          <TextField fullWidth label={t("processors.probe.attempts")} placeholder={String(probeDefaults.attempts)} type="number" value={numberInputValue(params.attempts)} onChange={(event) => onChange({ attempts: event.target.value === "" ? undefined : numberOrEmpty(event.target.value) })} />
          <TextField fullWidth label={t("processors.probe.concurrency")} placeholder={String(probeDefaults.concurrency)} type="number" value={numberInputValue(params.concurrency)} onChange={(event) => onChange({ concurrency: event.target.value === "" ? undefined : numberOrEmpty(event.target.value) })} />
          <TextField fullWidth label={t("processors.probe.cacheTTLSeconds")} placeholder={String(probeCacheTTLSeconds)} type="number" value={numberInputValue(params.cache_ttl_seconds)} onChange={(event) => onChange({ cache_ttl_seconds: event.target.value === "" ? undefined : numberOrEmpty(event.target.value) })} />
          <SelectField
            label={t("processors.probe.autoDetectInterface")}
            options={probeAutoDetectInterfaceOptions(t, probeDefaults.auto_detect_interface === true)}
            value={params.auto_detect_interface === true ? "enabled" : params.auto_detect_interface === false ? "disabled" : ""}
            onChange={(value) => onChange({ auto_detect_interface: value === "enabled" ? true : value === "disabled" ? false : undefined })}
          />
          <SelectField label={t("processors.sort")} options={probeSortOptions(t)} value={stringValue(params.sort)} onChange={(value) => onChange({ sort: value })} />
          <SelectField
            label={t("processors.failMode")}
            options={[
              { value: "keep", label: t("processors.filter.keep") },
              { value: "drop", label: t("processors.failMode.drop") },
              { value: "error", label: t("processors.failMode.error") },
            ]}
            value={stringValue(params.fail_mode) || "keep"}
            onChange={(value) => onChange({ fail_mode: value })}
          />
          <FormControlLabel
            className="md:col-span-2"
            control={<Checkbox checked={params.annotate === true} onChange={(event) => onChange({ annotate: event.target.checked ? true : undefined })} />}
            label={t("processors.probe.annotate")}
          />
        </>
      );
    }
    case "script":
      return <ScriptProcessorParamsEditor defaultTimeoutMS={scriptTimeoutMS} params={params} remoteDefaults={remoteDefaults} scriptFiles={scriptFiles} onChange={onChange} />;
    default:
      return null;
  }
}

const emptyRemoteDefaults: RemoteInputDefaults = { cacheTTLSeconds: 0 };
const durationInputProps = { min: 0, step: "any" } as const;

function processorLabel(type: string, t: Translator): string {
  return processorOptions(t).find((option) => option.value === type)?.label ?? type;
}

function draftProcessors(processors: ProcessorDetail[]): ProcessorDraft[] {
  return processors.map(draftFromProcessor);
}

function draftFromProcessor(processor: ProcessorDetail, index: number): ProcessorDraft {
  const type = processor.type || "filter";
  return {
    enabled: processorIsEnabled(processor.enabled),
    id: createProcessorID(index),
    name: stringValue(processor.name),
    type,
    params: processor.params ?? [],
  };
}

function serializeDraft(draft: ProcessorDraft, t: Translator): ProcessorDetail {
  const params = draft.params;
  const name = customProcessorName(draft, (type) => processorLabel(type, t));
  return {
    ...(name ? { name } : {}),
    ...processorEnabledProperty(draft.enabled),
    type: draft.type,
    stage: defaultStage(),
    ...(params.length ? { params } : {}),
  };
}

function processorOptions(t: Translator, probeEnabled = true) {
  return [
    { value: "filter", label: t("processors.filter") },
    { value: "dedup", label: t("processors.dedup") },
    { value: "rename", label: t("processors.nameOperation") },
    { value: "sort", label: t("processors.sort") },
    { value: "quick_settings", label: t("processors.quickSettings") },
    ...(probeEnabled ? [{ value: "probe", label: t("processors.probe") }] : []),
    { value: "script", label: t("model.processor.script") },
  ];
}

function filterActionOptions(t: Translator) {
  return [
    { value: "keep", label: t("processors.filter.keep") },
    { value: "drop", label: t("processors.filter.drop") },
  ];
}

function filterMatchOptions(t: Translator) {
  return [
    { value: "regex", label: t("processors.filter.regex") },
    { value: "in", label: t("processors.filter.in") },
  ];
}

function renameModeOptions(t: Translator) {
  return [
    { value: "", label: t("processors.rename.none") },
    { value: "replace", label: t("processors.rename.replace") },
    { value: "prefix", label: t("processors.rename.prefix") },
    { value: "suffix", label: t("processors.rename.suffix") },
    { value: "template", label: t("processors.rename.template") },
  ];
}

function quickValues(t: Translator) {
  return [
    { value: "", label: t("processors.quick.default") },
    { value: "enabled", label: t("processors.quick.enabled") },
    { value: "disabled", label: t("processors.quick.disabled") },
  ];
}

function probeMethodOptions(t: Translator, defaultMethod: string) {
  return [
    { value: "", label: t("processors.probe.inherit", { value: defaultMethod }) },
    { value: "tcp_connect", label: "tcp_connect" },
    { value: "udp_ntp", label: "udp_ntp" },
    { value: "url_test", label: "url_test" },
  ];
}

function probeAutoDetectInterfaceOptions(t: Translator, defaultEnabled: boolean) {
  const defaultLabel = defaultEnabled ? t("processors.quick.enabled") : t("processors.quick.disabled");
  return [
    { value: "", label: t("processors.probe.inherit", { value: defaultLabel }) },
    { value: "enabled", label: t("processors.quick.enabled") },
    { value: "disabled", label: t("processors.quick.disabled") },
  ];
}

function probeSortOptions(t: Translator) {
  return [
    { value: "", label: t("processors.probe.sortDefault") },
    { value: "duration", label: t("processors.probe.sortDuration") },
  ];
}

function defaultStage(): string {
  return "nodes";
}

function defaultParams(type: string): Record<string, unknown> {
  switch (type) {
    case "filter":
      return { action: "drop", field: "name", match: "regex", pattern: "" };
    case "dedup":
      return { strategy: "name" };
    case "rename":
      return { trim: true };
    case "sort":
      return { by: "+name" };
    case "quick_settings":
      return {};
    case "probe":
      return {
        ...newProbeProcessorParams(),
      };
    case "script":
      return defaultScriptParams();
    default:
      return {};
  }
}

function createProcessorID(index = Date.now()): string {
  return createProcessorDraftId("processor", index);
}
