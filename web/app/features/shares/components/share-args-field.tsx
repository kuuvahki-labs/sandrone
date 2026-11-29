import { useI18n } from "~/shared/i18n/context";
import type { Parameter } from "~/shared/parameters/model";
import { ParameterEditor } from "~/shared/parameters/parameter-editor";

export function ShareArgsField({ defaultValue = [] }: { defaultValue?: Parameter<string>[] }) {
  const { t } = useI18n();
  return <ParameterEditor defaultValue={defaultValue} label={t("share.field.args")} name="args" valueKind="string" />;
}
