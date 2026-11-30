import { useRef, useState } from "react";
import AddIcon from "@mui/icons-material/Add";
import DeleteOutlinedIcon from "@mui/icons-material/DeleteOutlined";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Checkbox from "@mui/material/Checkbox";
import FormControlLabel from "@mui/material/FormControlLabel";
import IconButton from "@mui/material/IconButton";
import TextField from "@mui/material/TextField";
import ToggleButton from "@mui/material/ToggleButton";
import ToggleButtonGroup from "@mui/material/ToggleButtonGroup";

import { useI18n } from "~/shared/i18n/context";

import { decodeParameters, formatParameters, formatParameterValue, type Parameter, type ParameterValueKind, parseParameters, parseParameterValue } from "./model";

export interface ParameterEditorProps {
  value?: Parameter[];
  defaultValue?: Parameter[];
  valueKind: ParameterValueKind;
  label: string;
  name?: string;
  onChange?: (entries: Parameter[]) => void;
  disabled?: boolean;
  className?: string;
}

export function ParameterEditor({ value, defaultValue = [], valueKind, label, name, onChange, disabled = false, className }: ParameterEditorProps) {
  const { t } = useI18n();
  const [local, setLocal] = useState(() => defaultValue);
  const entries = value ?? local;
  const [mode, setMode] = useState<"text" | "form">("text");
  const [draft, setDraft] = useState(() => formatParameters(entries, valueKind));
  const [error, setError] = useState("");
  const [published, setPublished] = useState(entries);
  const validity = useRef<HTMLInputElement | null>(null);
  const [valueDrafts, setValueDrafts] = useState<Record<number, string>>({});
  let text = draft;
  if (entries !== published && !error) {
    text = formatParameters(entries, valueKind);
    setPublished(entries);
    setLocal(entries);
    setDraft(text);
    setValueDrafts({});
  }

  function publish(next: Parameter[]) {
    setPublished(next);
    setLocal(next);
    onChange?.(next);
  }

  function invalid(message: string) {
    setError(message);
    validity.current?.setCustomValidity(message);
  }

  function valid() {
    setError("");
    validity.current?.setCustomValidity("");
  }

  function updateText(next: string) {
    setDraft(next);
    try {
      const parsed = parseParameters(next, valueKind);
      valid();
      publish(parsed);
    } catch (cause) {
      invalid(cause instanceof Error ? cause.message : t("parameters.invalid"));
    }
  }

  function updateForm(next: Parameter[], drafts = valueDrafts) {
    // Invalid names and half-written JSON remain editable without publishing stale values.
    setLocal(next);
    try {
      const parsed = next.map((entry, index) => drafts[index] === undefined ? entry : { ...entry, value: valueKind === "string" ? drafts[index] : parseParameterValue(drafts[index], valueKind) });
      decodeParameters(parsed, valueKind);
      valid();
      publish(parsed);
      setDraft(formatParameters(parsed, valueKind));
    } catch (cause) {
      invalid(cause instanceof Error ? cause.message : t("parameters.invalid"));
    }
  }

  const formEntries = error && mode === "form" ? local : entries;
  return (
    <div className={`grid min-w-0 gap-3 ${className ?? ""}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span>{label}</span>
        <ToggleButtonGroup exclusive size="small" aria-label={t("parameters.editorMode", { label })} value={mode} disabled={disabled} onChange={(_, next: "text" | "form" | null) => {
          if (!next || next === mode || error) return;
          if (next === "text") setDraft(formatParameters(entries, valueKind));
          else setLocal(entries);
          setValueDrafts({});
          setMode(next);
        }}>
          <ToggleButton value="text">{t("parameters.text")}</ToggleButton>
          <ToggleButton value="form">{t("parameters.form")}</ToggleButton>
        </ToggleButtonGroup>
      </div>
      {name ? <input type="hidden" name={name} value={JSON.stringify(entries)} /> : null}
      <input aria-hidden tabIndex={-1} className="pointer-events-none absolute h-px w-px opacity-0" ref={validity} onInvalid={(event) => { event.preventDefault(); }} value="" onChange={() => undefined} />
      {mode === "text" ? (
        <TextField fullWidth multiline minRows={3} maxRows={10} label={label} disabled={disabled} value={text} helperText={t("parameters.textHelp")} onChange={(event) => updateText(event.target.value)} />
      ) : (
        <div className="grid gap-3">
          {formEntries.map((entry, index) => (
            <div className="grid min-w-0 gap-3 rounded border border-current/15 p-3" key={index}>
              <div className="grid min-w-0 items-start gap-3 sm:grid-cols-2">
                <TextField fullWidth size="small" label={t("parameters.key")} disabled={disabled} value={entry.key} onChange={(event) => updateForm(formEntries.map((item, i) => i === index ? { ...item, key: event.target.value } : item))} />
                <TextField fullWidth multiline maxRows={10} size="small" label={t("parameters.value")} helperText={valueKind === "json" && index === 0 ? t("parameters.jsonValueHelp") : undefined} disabled={disabled} value={valueDrafts[index] ?? (valueKind === "string" ? String(entry.value) : formatParameterValue(entry.value, valueKind))} onChange={(event) => {
                  const next = event.target.value;
                  const drafts = { ...valueDrafts, [index]: next };
                  setValueDrafts(drafts);
                  try {
                    const parsed = valueKind === "string" ? next : parseParameterValue(next, valueKind);
                    updateForm(formEntries.map((item, i) => i === index ? { ...item, value: parsed } : item), drafts);
                  } catch (cause) { invalid(cause instanceof Error ? cause.message : t("parameters.invalid")); }
                }} />
              </div>
              <TextField fullWidth multiline size="small" label={t("parameters.comment")} disabled={disabled} value={entry.comment ?? ""} onChange={(event) => updateForm(formEntries.map((item, i) => i === index ? { ...item, comment: event.target.value } : item))} />
              <div className="flex items-center justify-between">
                <FormControlLabel label={t("parameters.enabled")} control={<Checkbox checked={entry.enabled} disabled={disabled} onChange={(event) => updateForm(formEntries.map((item, i) => i === index ? { ...item, enabled: event.target.checked } : item))} />} />
                <IconButton aria-label={t("parameters.remove", { key: entry.key || index + 1 })} disabled={disabled} onClick={() => { const remainingDrafts = Object.fromEntries(Object.entries(valueDrafts).filter(([key]) => Number(key) !== index).map(([key, value]) => [Number(key) > index ? Number(key) - 1 : Number(key), value])); setValueDrafts(remainingDrafts); updateForm(formEntries.filter((_, i) => i !== index), remainingDrafts); }}><DeleteOutlinedIcon /></IconButton>
              </div>
            </div>
          ))}
          <Button startIcon={<AddIcon />} disabled={disabled} onClick={() => updateForm([...formEntries, { key: "", value: "", enabled: true }])}>{t("parameters.add")}</Button>
        </div>
      )}
      {error ? <Alert severity="error">{error}</Alert> : null}
    </div>
  );
}
