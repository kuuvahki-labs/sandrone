import Checkbox from "@mui/material/Checkbox";
import FormControl from "@mui/material/FormControl";
import FormControlLabel from "@mui/material/FormControlLabel";
import FormGroup from "@mui/material/FormGroup";
import FormLabel from "@mui/material/FormLabel";

import { useI18n } from "~/shared/i18n/context";

export function ShareLinkOptions({ args, omitted, onChange }: {
  args?: Record<string, string>;
  omitted: readonly string[];
  onChange: (keys: string[]) => void;
}) {
  const { t } = useI18n();
  const entries = Object.entries(args ?? {});
  if (!entries.length) return null;
  return (
    <FormControl className="min-w-0" component="fieldset">
      <FormLabel component="legend">{t("shares.details.includeArgs")}</FormLabel>
      <FormGroup>
        {entries.map(([key, value]) => (
          <FormControlLabel
            key={key}
            control={<Checkbox checked={!omitted.includes(key)} onChange={(event) => {
              onChange(event.target.checked ? omitted.filter((entry) => entry !== key) : [...omitted, key]);
            }} />}
            label={<code className="break-all">{key}={value}</code>}
          />
        ))}
      </FormGroup>
    </FormControl>
  );
}
