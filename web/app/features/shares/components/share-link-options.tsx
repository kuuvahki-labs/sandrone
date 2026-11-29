import Checkbox from "@mui/material/Checkbox";
import FormControl from "@mui/material/FormControl";
import FormControlLabel from "@mui/material/FormControlLabel";
import FormGroup from "@mui/material/FormGroup";
import FormLabel from "@mui/material/FormLabel";
import Typography from "@mui/material/Typography";

import { useI18n } from "~/shared/i18n/context";
import type { Parameter } from "~/shared/parameters/model";

export function ShareLinkOptions({ args = [], disabled, onChange }: {
  args?: Parameter<string>[];
  disabled: boolean;
  onChange: (key: string, enabled: boolean) => void;
}) {
  const { t } = useI18n();
  if (!args.length) return null;
  return (
    <FormControl className="min-w-0" component="fieldset">
      <FormLabel component="legend">{t("shares.details.includeArgs")}</FormLabel>
      <FormGroup>
        {args.map(({ key, value, enabled, comment }) => (
          <FormControlLabel
            key={key}
            control={<Checkbox checked={enabled} disabled={disabled} onChange={(event) => onChange(key, event.target.checked)} />}
            label={<span><code className="break-all">{key}={value}</code>{comment && <Typography className="block break-words" component="span" color="text.secondary" variant="caption">{comment}</Typography>}</span>}
          />
        ))}
      </FormGroup>
    </FormControl>
  );
}
