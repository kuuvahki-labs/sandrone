import { useCallback, useId, useState } from "react";
import KeyboardArrowDownIcon from "@mui/icons-material/KeyboardArrowDown";
import KeyboardArrowUpIcon from "@mui/icons-material/KeyboardArrowUp";
import Button from "@mui/material/Button";
import ButtonBase from "@mui/material/ButtonBase";
import Collapse from "@mui/material/Collapse";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";

import { useI18n } from "~/shared/i18n/context";
import type { PreviewWarning } from "~/shared/resources/types";
import {
  groupPreviewWarnings,
  ignoredWarningFromPreview,
  type PreviewWarningGroup,
} from "~/shared/resources/warning-groups";
import { useWarningPreferences } from "~/shared/resources/warning-preferences";
import { CodeBlock } from "~/shared/ui/code-editor";

export function WarningList({ className, showSummary = true, warnings }: { className?: string; showSummary?: boolean; warnings: readonly PreviewWarning[] }) {
  const { t } = useI18n();
  const { onIgnore } = useWarningPreferences();
  const groups = groupPreviewWarnings(warnings);
  const ignoreWarning = useCallback((warning: PreviewWarning) => {
    if (!onIgnore) return;
    void Promise.resolve(onIgnore(ignoredWarningFromPreview(warning))).catch(() => undefined);
  }, [onIgnore]);

  return (
    <div className={["grid min-w-0 gap-2", className].filter(Boolean).join(" ")}>
      {showSummary ? (
        <Typography color="text.secondary" component="p" variant="body2">
          {t("warnings.summary", { groups: groups.length, warnings: warnings.length })}
        </Typography>
      ) : null}
      <List className="grid gap-2 p-0">
        {groups.map((group, index) => (
          group.kind === "diagnostic" && group.warnings.length === 1
            ? <WarningListItem key={index} warning={group.warning} onIgnore={onIgnore ? ignoreWarning : undefined} />
            : <WarningGroupListItem group={group} key={index} onIgnore={onIgnore ? ignoreWarning : undefined} />
        ))}
      </List>
    </div>
  );
}

function WarningGroupListItem({ group, onIgnore }: { group: PreviewWarningGroup; onIgnore?: (warning: PreviewWarning) => void }) {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();
  const isProbeFailure = group.kind === "probe-failure";
  const title = isProbeFailure
    ? t("warnings.probeFailure")
    : warningSubtitle(group.warning) || warningLocation(group.warning, t);
  const context = isProbeFailure ? [] : warningFingerprintContext(group.warning);
  const affectedCount = warningLocationCount(group.warnings);

  return (
    <ListItem className="block min-w-0" disablePadding>
      <Paper className="min-w-0 overflow-hidden" variant="outlined">
        <ButtonBase
          aria-controls={detailsId}
          aria-expanded={expanded}
          aria-label={t("warnings.groupWithTitle", { count: group.warnings.length, title })}
          className="block w-full p-3 text-left"
          type="button"
          onClick={() => setExpanded((value) => !value)}
        >
          <WarningSummary
            context={context}
            expanded={expanded}
            subtitle={t("warnings.affectedLocations", { count: affectedCount })}
            title={title}
          />
        </ButtonBase>
        <Collapse id={detailsId} in={expanded} timeout="auto" unmountOnExit>
          <div className="min-w-0 border-t border-divider p-3">
            {!isProbeFailure && onIgnore ? (
              <Button size="small" type="button" onClick={() => onIgnore(group.warning)}>
                {t("warnings.ignoreSimilar")}
              </Button>
            ) : null}
            <List aria-label={t("warnings.occurrenceList")} className="grid gap-2 p-0">
              {group.warnings.map((warning, index) => (
                <WarningOccurrenceItem key={index} onIgnore={isProbeFailure ? onIgnore : undefined} showDiagnostic={isProbeFailure} warning={warning} />
              ))}
            </List>
          </div>
        </Collapse>
      </Paper>
    </ListItem>
  );
}

function WarningListItem({ onIgnore, warning }: { onIgnore?: (warning: PreviewWarning) => void; warning: PreviewWarning }) {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();
  const location = warningLocation(warning, t);
  const title = warningSubtitle(warning) || location;
  const context = warningContext(warning);
  const detailTitle = [location, title].filter(Boolean).join(" ");

  return (
    <ListItem className="block min-w-0" disablePadding>
      <Paper className="min-w-0 overflow-hidden" variant="outlined">
        <ButtonBase
          aria-controls={detailsId}
          aria-expanded={expanded}
          aria-label={t("warnings.detailWithTitle", { title: detailTitle })}
          className="block w-full p-3 text-left"
          type="button"
          onClick={() => setExpanded((value) => !value)}
        >
          <WarningSummary context={context} expanded={expanded} title={title} />
        </ButtonBase>
        <Collapse id={detailsId} in={expanded} timeout="auto" unmountOnExit>
          <div className="grid min-w-0 gap-2 border-t border-divider p-3">
            {onIgnore ? (
              <Button className="justify-self-start" size="small" type="button" onClick={() => onIgnore(warning)}>
                {t("warnings.ignoreSimilar")}
              </Button>
            ) : null}
            <CodeBlock label={t("warnings.detailLabel")} language="json" value={stableStringify(warning)} />
          </div>
        </Collapse>
      </Paper>
    </ListItem>
  );
}

function WarningOccurrenceItem({ onIgnore, showDiagnostic, warning }: { onIgnore?: (warning: PreviewWarning) => void; showDiagnostic: boolean; warning: PreviewWarning }) {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();
  const location = warningLocation(warning, t);
  const context = warningOccurrenceContext(warning);

  return (
    <ListItem className="block min-w-0" disablePadding>
      <div className="min-w-0 overflow-hidden rounded border border-divider">
        <ButtonBase
          aria-controls={detailsId}
          aria-expanded={expanded}
          aria-label={t("warnings.detailWithTitle", { title: location })}
          className="block w-full p-3 text-left"
          type="button"
          onClick={() => setExpanded((value) => !value)}
        >
          <WarningSummary
            context={context}
            expanded={expanded}
            heading="h5"
            subtitle={showDiagnostic ? warningSubtitle(warning) : undefined}
            title={location}
          />
        </ButtonBase>
        <Collapse id={detailsId} in={expanded} timeout="auto" unmountOnExit>
          <div className="grid min-w-0 gap-2 border-t border-divider p-3">
            {onIgnore ? (
              <Button className="justify-self-start" size="small" type="button" onClick={() => onIgnore(warning)}>
                {t("warnings.ignoreSimilar")}
              </Button>
            ) : null}
            <CodeBlock label={t("warnings.detailLabel")} language="json" value={stableStringify(warning)} />
          </div>
        </Collapse>
      </div>
    </ListItem>
  );
}

function WarningSummary({
  context,
  expanded,
  heading = "h4",
  subtitle,
  title,
}: {
  context: [string, string][];
  expanded: boolean;
  heading?: "h4" | "h5";
  subtitle?: string;
  title: string;
}) {
  return (
    <span className="grid min-w-0 w-full grid-cols-[minmax(0,1fr)_auto] items-start gap-3">
      <span className="grid min-w-0 gap-1">
        <Typography className="break-words font-medium [overflow-wrap:anywhere]" component={heading} variant="subtitle1">
          {title}
        </Typography>
        {subtitle ? (
          <Typography color="text.secondary" component="span" variant="body2">
            {subtitle}
          </Typography>
        ) : null}
        {context.length ? (
          <Typography className="flex flex-wrap gap-x-3 gap-y-0.5 break-words [overflow-wrap:anywhere]" color="text.secondary" component="span" variant="caption">
            {context.map(([key, value], index) => (
              <span key={key}>
                {index ? " " : null}
                {key}: <span>{value}</span>
              </span>
            ))}
          </Typography>
        ) : null}
      </span>
      <span className="pt-1 text-text-secondary">
        {expanded ? <KeyboardArrowUpIcon aria-hidden fontSize="small" /> : <KeyboardArrowDownIcon aria-hidden fontSize="small" />}
      </span>
    </span>
  );
}

function warningLocation(warning: PreviewWarning, t: ReturnType<typeof useI18n>["t"]): string {
  const context = isRecord(warning.node_context) ? warning.node_context : undefined;
  const node = stringValue(warning.node) || stringValue(context?.name);
  if (node) {
    return node;
  }
  const source = stringValue(warning.source) || stringValue(warning.target) || stringValue(warning.field);
  if (source) {
    return source;
  }
  const line = numberValue(warning.line) ?? numberValue(context?.line);
  if (line !== undefined) {
    return t("warnings.lineTitle", { line });
  }
  return warning.code || t("warnings.unnamed");
}

function warningSubtitle(warning: PreviewWarning): string {
  if (warning.code && warning.message) {
    return `${warning.code}: ${warning.message}`;
  }
  return warning.code || warning.message || "";
}

function warningContext(warning: PreviewWarning): [string, string][] {
  return [
    ["node", stringValue(warning.node) || stringValue(isRecord(warning.node_context) ? warning.node_context.name : undefined)],
    ["source", stringValue(warning.source)],
    ["target", stringValue(warning.target)],
    ["field", stringValue(warning.field)],
  ].filter((entry): entry is [string, string] => Boolean(entry[1]));
}

function warningFingerprintContext(warning: PreviewWarning): [string, string][] {
  return [
    ["source", stringValue(warning.source)],
    ["target", stringValue(warning.target)],
    ["field", stringValue(warning.field)],
  ].filter((entry): entry is [string, string] => Boolean(entry[1]));
}

function warningOccurrenceContext(warning: PreviewWarning): [string, string][] {
  const nodeIndex = numberValue(warning.node_index);
  const line = numberValue(warning.line) ?? numberValue(isRecord(warning.node_context) ? warning.node_context.line : undefined);
  return [
    ["node_index", nodeIndex === undefined ? "" : String(nodeIndex)],
    ["line", line === undefined ? "" : String(line)],
  ].filter((entry): entry is [string, string] => Boolean(entry[1]));
}

function warningLocationCount(warnings: readonly PreviewWarning[]): number {
  const locations = new Set(warnings.map((warning, index) => {
    const nodeIndex = numberValue(warning.node_index);
    if (nodeIndex !== undefined) {
      return `node-index:${nodeIndex}`;
    }
    const context = isRecord(warning.node_context) ? warning.node_context : undefined;
    const node = stringValue(warning.node) || stringValue(context?.name);
    if (node) {
      return `node:${node}`;
    }
    const line = numberValue(warning.line) ?? numberValue(context?.line);
    if (line !== undefined) {
      return `line:${line}`;
    }
    return `occurrence:${index}`;
  }));
  return locations.size;
}

function stringValue(value: unknown): string {
  return typeof value === "string" ? value : "";
}

function numberValue(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value) ? value : undefined;
}

function stableStringify(value: unknown): string {
  return JSON.stringify(stableValue(value), null, 2);
}

function stableValue(value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.map(stableValue);
  }
  if (isRecord(value)) {
    return Object.keys(value).sort().reduce<Record<string, unknown>>((result, key) => {
      const item = value[key];
      if (item !== undefined) {
        result[key] = stableValue(item);
      }
      return result;
    }, {});
  }
  return value;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}
