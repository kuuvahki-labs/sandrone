import TextField from "@mui/material/TextField";

import { formatLinkArgs } from "~/features/shares/model/parse-link-args";
import { useI18n } from "~/shared/i18n/context";

export function ShareLinkArgsField({ defaultValue = {} }: { defaultValue?: Record<string, string> }) {
  const { t } = useI18n();
  const text = formatLinkArgs(defaultValue);
  return (
    <TextField
      fullWidth
      multiline
      minRows={2}
      name="link_args"
      defaultValue={text}
      label={t("share.field.linkArgs")}
      helperText={t(text.startsWith("[\n") ? "share.field.linkArgsPairs" : "share.field.linkArgsHelper")}
      placeholder="enabled=1"
    />
  );
}
