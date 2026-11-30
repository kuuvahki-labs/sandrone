import { useState } from "react";
import Button from "@mui/material/Button";
import FormControl from "@mui/material/FormControl";
import FormHelperText from "@mui/material/FormHelperText";
import InputLabel from "@mui/material/InputLabel";
import NativeSelect from "@mui/material/NativeSelect";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";

import { datetimeLocalValue } from "~/features/shares/model/share-datetime";
import { shareCopyFormats } from "~/features/shares/model/share-formats";
import type { ShareItem, ShareTarget } from "~/features/shares/model/types";
import { useI18n } from "~/shared/i18n/context";

import { ShareArgsField } from "./share-args-field";

export function ShareFields({ target, initial, disabled = false }: { target: ShareTarget; initial?: ShareItem; disabled?: boolean }) {
  const { t } = useI18n();
  const [durationPreset, setDurationPreset] = useState<"1d" | "7d" | "long" | "custom">(initial?.validUntil ? "custom" : "long");
  const [validUntil, setValidUntil] = useState(initial?.validUntil ? datetimeLocalValue(new Date(initial.validUntil)) : "");

  function applyDurationPreset(preset: "1d" | "7d" | "long") {
    setDurationPreset(preset);
    if (preset === "long") {
      setValidUntil("");
      return;
    }
    const days = preset === "1d" ? 1 : 7;
    setValidUntil(datetimeLocalValue(new Date(Date.now() + days * 24 * 60 * 60 * 1000)));
  }

  return (
    <>
      <TextField disabled={disabled} label={t("labels.name")} name="name" placeholder="mobile" defaultValue={initial?.name ?? initial?.title ?? target.name} />
      <input name="target_kind" type="hidden" value={target.kind} />
      <input name="target" type="hidden" value={target.name} />
      <TextField disabled label={t("labels.target")} defaultValue={target.name} slotProps={{ htmlInput: { "aria-label": t("share.field.target") } }} />
      {target.kind === "subscription" ? (
        <FormControl disabled={disabled} fullWidth>
          <InputLabel htmlFor="share-target-format">{t("share.field.targetFormat")}</InputLabel>
          <NativeSelect
            id="share-target-format"
            inputProps={{ "aria-describedby": "share-target-format-helper", "aria-label": t("share.field.targetFormat") }}
            name="target_format"
            defaultValue={initial?.targetFormat || "base64"}
          >
            {initial?.targetFormat && !shareCopyFormats.some(({ value }) => value === initial.targetFormat) && <option value={initial.targetFormat}>{initial.targetFormat}</option>}
            {shareCopyFormats.map((entry) => <option key={entry.value} value={entry.value}>{entry.label}</option>)}
          </NativeSelect>
          <FormHelperText id="share-target-format-helper">{t("share.field.targetFormatHelper")}</FormHelperText>
        </FormControl>
      ) : null}
      <ShareArgsField defaultValue={initial?.args} disabled={disabled} />
      <TextField disabled={disabled} fullWidth label={t("share.ageRecipient")} name="age_recipient" placeholder="age1..." defaultValue={initial?.ageRecipient ?? ""} />
      <div className="grid gap-2">
        <Typography component="div" variant="subtitle2">{t("share.duration.label")}</Typography>
        <div aria-label={t("share.duration.customAria")} className="grid grid-cols-3 gap-2">
          <Button
            disabled={disabled}
            aria-pressed={durationPreset === "1d"}
            type="button"
            variant={durationPreset === "1d" ? "contained" : "outlined"}
            onClick={() => applyDurationPreset("1d")}
          >
            {t("share.duration.oneDay")}
          </Button>
          <Button
            disabled={disabled}
            aria-pressed={durationPreset === "7d"}
            type="button"
            variant={durationPreset === "7d" ? "contained" : "outlined"}
            onClick={() => applyDurationPreset("7d")}
          >
            {t("share.duration.sevenDays")}
          </Button>
          <Button
            disabled={disabled}
            aria-pressed={durationPreset === "long"}
            type="button"
            variant={durationPreset === "long" ? "contained" : "outlined"}
            onClick={() => applyDurationPreset("long")}
          >
            {t("share.duration.long")}
          </Button>
        </div>
      </div>
      <TextField disabled={disabled} defaultValue={initial?.validFrom ? datetimeLocalValue(new Date(initial.validFrom)) : ""} label={t("share.validFrom")} name="valid_from" type="datetime-local" slotProps={{ inputLabel: { shrink: true } }} />
      <TextField
        disabled={disabled}
        label={t("share.validUntil")}
        name="valid_until"
        type="datetime-local"
        value={validUntil}
        slotProps={{ inputLabel: { shrink: true } }}
        onChange={(event) => {
          setDurationPreset(event.target.value ? "custom" : "long");
          setValidUntil(event.target.value);
        }}
      />
    </>
  );
}
