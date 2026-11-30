import { useI18n } from "~/shared/i18n/context";
import type { Parameter } from "~/shared/parameters/model";
import { ParameterEditor } from "~/shared/parameters/parameter-editor";

export function ShareArgsField({ defaultValue = [], disabled = false }: { defaultValue?: Parameter<string>[]; disabled?: boolean }) {
  const { t } = useI18n();
  return <ParameterEditor defaultValue={defaultValue} disabled={disabled} label={t("share.field.args")} name="args" valueKind="string" />;
}
