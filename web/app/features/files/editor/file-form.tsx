import { type ReactNode, useCallback, useEffect, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import TextField from "@mui/material/TextField";

import { FileConfigEditor } from "~/features/files/config/components/editor";
import { WorkbenchGroupSection } from "~/features/files/config/components/editor-shared";
import type { LoadSubscriptionPreview } from "~/features/files/config/components/node-source";
import type { LoadRuleSetCatalog } from "~/features/files/config/components/rule-set-catalog-dialog";
import type { ConfigNamingLocale } from "~/features/files/config/model/naming";
import type { FileDriverDefinition } from "~/features/files/drivers/core/file-driver";
import { fileDriver } from "~/features/files/drivers/registry";
import type { FileConfigDetail, FileSourceDetail } from "~/features/files/model/types";
import { FileProcessorBuilder, type FileProcessorBuilderHandle } from "~/features/files/processors/processor-builder";
import { useI18n } from "~/shared/i18n/context";
import type { Parameter } from "~/shared/parameters/model";
import { ParameterEditor } from "~/shared/parameters/parameter-editor";
import type { ProcessorDetail, RemoteInputDefaults, ResourceOption } from "~/shared/resources/types";

import { requireFileDriverUI } from "./file-driver-ui-registry";
import { FileTypeSummary } from "./file-type-summary";
import { RawFileConfigEditor } from "./raw-config-editor";
import { FileSourceEditor } from "./source-editor";

export interface FileFormFieldsProps {
  defaultName: string;
  configDefault?: FileConfigDetail;
  argsDefault?: Parameter[];
  kindOptions?: string[];
  onKindChange?: (kind: string) => void;
  onNameChange?: (name: string) => void;
  description?: string;
  displayName?: string;
  driver: Readonly<FileDriverDefinition>;
  loadSubscriptionPreview?: LoadSubscriptionPreview;
  loadRuleSetCatalog?: LoadRuleSetCatalog;
  mode: "create" | "edit";
  onDirty?: () => void;
  onValidityChange?: (valid: boolean) => void;
  processorsDefault?: ProcessorDetail[];
  remoteDefaults?: RemoteInputDefaults;
  scriptFiles?: ResourceOption[];
  scriptTimeoutMS?: number;
  sourceDefault?: FileSourceDetail;
  sourceEditorKey?: string;
  subscriptions?: ResourceOption[];
}

export function FileFormFields({ argsDefault, kindOptions, onKindChange, onNameChange, configDefault, defaultName, description = "", displayName = "", driver, loadRuleSetCatalog, loadSubscriptionPreview, mode, onDirty, onValidityChange, processorsDefault, remoteDefaults, scriptFiles, scriptTimeoutMS, sourceDefault, sourceEditorKey, subscriptions = [] }: FileFormFieldsProps) {
  const { locale, t } = useI18n();
  const [fileArgs, setFileArgs] = useState<Parameter[]>(argsDefault ?? []);
  const initialConfigDraft = driver.configuration.mode === "structured"
    ? driver.configuration.adapter.decode(configDefault, locale)
    : undefined;
  const [stableNamingLocale] = useState(() => (
    driver.configuration.mode === "structured"
      ? driver.configuration.adapter.templates.resolveNamingLocale(
        initialConfigDraft
          ? driver.configuration.adapter.toNativeDraft(initialConfigDraft)
          : undefined,
        locale,
      )
      : locale
  ));
  const [configValid, setConfigValid] = useState(!(
    mode === "create"
    && driver.configuration.mode === "structured"
    && driver.configuration.requiresValidOnCreate
  ));
  const [sourceValid, setSourceValid] = useState(true);
  const [processorsValid, setProcessorsValid] = useState(true);
  const [baseResetRevision, setBaseResetRevision] = useState(0);
  const [currentSettings, setCurrentSettings] = useState<unknown>(configDefault?.settings);
  const [usedPresetIDs, setUsedPresetIDs] = useState(() => driver.processors.presets
    .filter((preset) => preset.configurationUse?.matches(configDefault?.settings)).map((preset) => preset.id));
  const seenPresetIDs = useRef(new Set(usedPresetIDs));
  const processorBuilderRef = useRef<FileProcessorBuilderHandle>(null);
  const [processorActionsContainer, setProcessorActionsContainer] = useState<HTMLSpanElement | null>(null);
  const [initialProcessors] = useState(() => mode === "create"
    ? driver.processors.defaults(t, { namingLocale: stableNamingLocale })
    : processorsDefault ?? []);
  const [currentProcessors, setCurrentProcessors] = useState(initialProcessors);
  const handleProcessorsChange = useCallback((value: ProcessorDetail[]) => {
    setCurrentProcessors((current) => JSON.stringify(current) === JSON.stringify(value) ? current : value);
  }, []);
  const handleSettingsChange = useCallback((settings: unknown) => {
    setCurrentSettings((current: unknown) => JSON.stringify(current) === JSON.stringify(settings) ? current : settings);
    const used = driver.processors.presets.filter((preset) => preset.configurationUse?.matches(settings)).map((preset) => preset.id);
    setUsedPresetIDs((current) => JSON.stringify(current) === JSON.stringify(used) ? current : used);
    const additions = used.filter((id) => !seenPresetIDs.current.has(id));
    additions.forEach((id) => seenPresetIDs.current.add(id));
    if (additions.length) processorBuilderRef.current?.prependPresets(additions);
  }, [driver]);
  const missingProcessorPresets = driver.processors.presets.filter((preset) => (
    usedPresetIDs.includes(preset.id) && !currentProcessors.some((processor) => (
      processor.enabled !== false && processor.stage === "file" && preset.recognize(processor)
    ))
  ));
  const processorConfigurationNotices = currentProcessors.flatMap((processor) => {
    if (processor.enabled === false || processor.stage !== "file") return [];
    const preset = driver.processors.presets.find((candidate) => candidate.recognize(processor));
    return preset?.configurationNotices?.(processor, currentSettings) ?? [];
  });
  const isConfig = driver.configuration.mode !== "none";
  const defaultBase = driver.source.defaultBase(stableNamingLocale);
  const baseSourceDefault = baseResetRevision > 0
    ? { type: "inline" as const, content: emptyBaseContent(driver.source.syntax) }
    : mode === "create" ? { type: "inline" as const, content: defaultBase } : sourceDefault;

  useEffect(() => {
    onValidityChange?.((!isConfig || configValid && sourceValid) && processorsValid);
  }, [configValid, isConfig, onValidityChange, processorsValid, sourceValid]);

  return (
    <div className="grid gap-4">
      <WorkbenchGroupSection collapsible={false} id="file-basic-settings" label={t("files.form.basic")}>
        <div className="grid gap-4 md:grid-cols-2">
          <TextField disabled={mode === "edit"} fullWidth required={mode === "create"} defaultValue={defaultName} label={t("labels.name")} name="name" onChange={(event) => onNameChange?.(event.target.value)} />
          <TextField fullWidth defaultValue={displayName} label={t("files.form.displayName")} name="display_name" />
          <TextField fullWidth multiline className="md:col-span-2" defaultValue={description} label={t("files.form.description")} minRows={2} name="description" />
          <FileTypeSummary
            icon={driver.presentation.icon}
            label={t(driver.presentation.labelKey)}
            title={t("files.form.fileType")}
            value={driver.kind}
            options={kindOptions?.map((kind) => ({ value: kind, label: t(fileDriver(kind)!.presentation.labelKey) }))}
            onChange={onKindChange ? (kind) => { onDirty?.(); onKindChange(kind); } : undefined}
          />
          {kindOptions ? <input name="kind" type="hidden" value={driver.kind} /> : null}
        </div>
      </WorkbenchGroupSection>
      {isConfig ? (
        <section aria-label={t("files.form.config")} className="grid min-w-0 gap-3">
          <FileKindConfigWorkbench
            baseEditor={(
              <FileSourceEditor
                contentLabel={t("files.form.content")}
                defaultValue={baseSourceDefault}
                inlineFallback={defaultBase}
                key={`${sourceEditorKey ?? "file"}-${driver.kind}-base-${baseResetRevision}`}
                language={driver.source.syntax}
                onDirty={onDirty}
                onValidityChange={setSourceValid}
                placeholder={driver.source.basePlaceholder}
                preserveImplicit={driver.source.strategy === "optional-base"}
                remoteDefaults={remoteDefaults}
                remoteURLPlaceholder={driver.source.remoteURLPlaceholder}
                validateSource={driver.source.validate}
              />
            )}
            configDefault={configDefault}
            createNamingLocale={stableNamingLocale}
            key={driver.kind}
            loadSubscriptionPreview={loadSubscriptionPreview}
            loadRuleSetCatalog={loadRuleSetCatalog}
            mode={mode}
            onClearBase={() => setBaseResetRevision((current) => current + 1)}
            driver={driver}
            subscriptions={subscriptions}
            onDirty={onDirty}
            onValidityChange={setConfigValid}
            onSettingsChange={handleSettingsChange}
          />
        </section>
      ) : (
        <WorkbenchGroupSection collapsible={false} id="file-content-source" label={t("files.form.contentSource")}>
          <FileSourceEditor defaultValue={sourceDefault} key={sourceEditorKey} language={driver.source.syntax} onDirty={onDirty} remoteDefaults={remoteDefaults} />
          <div hidden={driver.kind !== "script"}>
            <input name="args" type="hidden" value={JSON.stringify(fileArgs)} />
            <ParameterEditor label={t("files.defaultArgs")} value={fileArgs} valueKind="json" onChange={(args) => { onDirty?.(); setFileArgs(args); }} />
          </div>
        </WorkbenchGroupSection>
      )}
      <WorkbenchGroupSection keepMounted count={currentProcessors.length} defaultExpanded headerActionsBeforeToggle headerActions={<span ref={setProcessorActionsContainer} />} id="file-processors" label={t("files.form.processors")}>
        {missingProcessorPresets.map((preset) => <Alert key={preset.id} severity="warning">{t(preset.configurationUse!.missingNoticeKey)}</Alert>)}
        {processorConfigurationNotices.map((notice, index) => <Alert key={`${notice.messageKey}-${index}`} severity="warning">{t(notice.messageKey, notice.params)}</Alert>)}
        <FileProcessorBuilder actionsContainer={processorActionsContainer} ref={processorBuilderRef} onValueChange={handleProcessorsChange} defaultValue={initialProcessors} key={driver.configuration.mode === "none" ? "raw" : driver.kind} kind={driver.kind} onDirty={onDirty} onValidityChange={setProcessorsValid} remoteDefaults={remoteDefaults} scriptFiles={scriptFiles} scriptTimeoutMS={scriptTimeoutMS} />
      </WorkbenchGroupSection>
    </div>
  );
}

export function FileKindConfigWorkbench({
  baseEditor,
  configDefault,
  createNamingLocale,
  loadRuleSetCatalog,
  loadSubscriptionPreview,
  mode,
  onClearBase,
  onDirty,
  onValidityChange,
  onSettingsChange,
  driver,
  subscriptions,
}: {
  baseEditor: ReactNode;
  configDefault?: FileConfigDetail;
  createNamingLocale: ConfigNamingLocale;
  loadSubscriptionPreview?: LoadSubscriptionPreview;
  loadRuleSetCatalog?: LoadRuleSetCatalog;
  mode: "create" | "edit";
  onClearBase: () => void;
  onDirty?: () => void;
  onValidityChange?: (valid: boolean) => void;
  onSettingsChange?: (settings: unknown) => void;
  driver: Readonly<FileDriverDefinition>;
  subscriptions: ResourceOption[];
}) {
  if (driver.configuration.mode !== "structured") {
    return (
      <RawFileConfigEditor
        baseEditor={baseEditor}
        configDefault={configDefault}
        onValidityChange={onValidityChange}
        subscriptions={subscriptions}
      />
    );
  }
  const allowSubscriptions = driver.targetRendererFormat !== undefined;
  return (
    <FileConfigEditor
      adapter={driver.configuration.adapter}
      allowSubscriptions={allowSubscriptions}
      baseEditor={baseEditor}
      createNamingLocale={createNamingLocale}
      defaultValue={driver.configuration.adapter.decode(configDefault, createNamingLocale)}
      loadSubscriptionPreview={loadSubscriptionPreview}
      loadRuleSetCatalog={loadRuleSetCatalog}
      mode={mode}
      onClearBase={onClearBase}
      subscriptions={allowSubscriptions ? subscriptions : []}
      ui={requireFileDriverUI(driver.kind)}
      onDirty={onDirty}
      onValidityChange={onValidityChange}
      onSettingsChange={onSettingsChange}
    />
  );
}

function emptyBaseContent(syntax: Readonly<FileDriverDefinition>["source"]["syntax"]): string {
  return syntax === "json" ? "{}" : "";
}
