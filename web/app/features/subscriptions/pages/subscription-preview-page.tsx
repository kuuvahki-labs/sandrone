import { type ReactNode, useDeferredValue, useId, useMemo, useState } from "react";
import InfoOutlinedIcon from "@mui/icons-material/InfoOutlined";
import KeyboardArrowDownIcon from "@mui/icons-material/KeyboardArrowDown";
import KeyboardArrowUpIcon from "@mui/icons-material/KeyboardArrowUp";
import OpenInNewIcon from "@mui/icons-material/OpenInNew";
import RefreshIcon from "@mui/icons-material/Refresh";
import SearchIcon from "@mui/icons-material/Search";
import ShareOutlinedIcon from "@mui/icons-material/ShareOutlined";
import Button from "@mui/material/Button";
import ButtonBase from "@mui/material/ButtonBase";
import Card from "@mui/material/Card";
import CardActionArea from "@mui/material/CardActionArea";
import CardContent from "@mui/material/CardContent";
import Chip from "@mui/material/Chip";
import Collapse from "@mui/material/Collapse";
import IconButton from "@mui/material/IconButton";
import InputAdornment from "@mui/material/InputAdornment";
import List from "@mui/material/List";
import ListItem from "@mui/material/ListItem";
import Paper from "@mui/material/Paper";
import TextField from "@mui/material/TextField";
import ToggleButton from "@mui/material/ToggleButton";
import ToggleButtonGroup from "@mui/material/ToggleButtonGroup";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";

import { NodeInfoDialog } from "~/features/subscriptions/components/node-tools-dialog";
import type {
  NodeIPInfo,
  NodeURIResult,
  SubscriptionItem,
  SubscriptionPreview,
  SubscriptionPreviewInput,
  SubscriptionPreviewNode,
  SubscriptionPreviewNodeDiff,
  SubscriptionPreviewProbe,
  SubscriptionPreviewStatus,
} from "~/features/subscriptions/model/types";
import { type Translator, useI18n } from "~/shared/i18n/context";
import { PreviewPendingStatus } from "~/shared/preview/preview-pending-status";
import { resourceSecondaryName } from "~/shared/resources/labels";
import { groupPreviewWarnings } from "~/shared/resources/warning-groups";
import { CollapsibleWarningPanel } from "~/shared/resources/warning-panel";
import { useVisiblePreviewWarnings } from "~/shared/resources/warning-preferences";
import { CodeBlock } from "~/shared/ui/code-editor";
import { Metric, MetricGroup, PageHeader } from "~/shared/ui/page";
import { ResourceName, SubscriptionKindIcon } from "~/shared/ui/resource-icons";

type PreviewFilter = SubscriptionPreviewStatus | "final";
type PreviewDetailMode = "diff" | "meta";
type StatusColor = "success" | "warning" | "error" | "info";

const maxSummaryChanges = 3;
const previewDateTimeFormatters = new Map<string, Intl.DateTimeFormat>();

export interface SubscriptionPreviewPageProps {
  backLabel: string;
  elapsedSeconds?: number;
  failed?: boolean;
  item: SubscriptionItem;
  pending?: boolean;
  preview?: SubscriptionPreview;
  sourceItems?: SubscriptionItem[];
  onBack: () => void;
  onCopyURI: (uri: string) => Promise<boolean>;
  onLookupNodeIP: (node: SubscriptionPreviewNode) => Promise<NodeIPInfo>;
  onOpenSource?: (item: SubscriptionItem) => void;
  onRefresh: () => void;
  onRenderNodeURI: (node: SubscriptionPreviewNode) => Promise<NodeURIResult>;
  onShare: () => void;
}

export function SubscriptionPreviewPage({ backLabel, elapsedSeconds = 0, failed = false, pending = false, preview, sourceItems, onBack, onCopyURI, onLookupNodeIP, onOpenSource, onRefresh, onRenderNodeURI, onShare }: SubscriptionPreviewPageProps) {
  const { t } = useI18n();
  const [filter, setFilter] = useState<PreviewFilter>("final");
  const [selectedInputIndex, setSelectedInputIndex] = useState<number | null>(null);
  const [query, setQuery] = useState("");
  const [nodeInfo, setNodeInfo] = useState<SubscriptionPreviewNode | null>(null);
  const deferredQuery = useDeferredValue(query);
  const previewNodes = preview?.nodes;
  const previewInputs = preview?.inputs;
  const activeInputIndex = useMemo(() => {
    if (selectedInputIndex === null || !previewInputs?.some((input) => input.index === selectedInputIndex)) {
      return null;
    }
    return selectedInputIndex;
  }, [previewInputs, selectedInputIndex]);
  const sourceByName = useMemo(() => {
    const map = new Map<string, SubscriptionItem>();
    for (const candidate of sourceItems ?? []) {
      map.set(candidate.name, candidate);
    }
    return map;
  }, [sourceItems]);
  const inputLabels = useMemo(() => {
    const map = new Map<number, string>();
    for (const input of previewInputs ?? []) {
      map.set(input.index, previewInputTitle(input, sourceByName));
    }
    return map;
  }, [previewInputs, sourceByName]);
  const scopedNodes = useMemo(() => {
    const all = previewNodes ?? [];
    return activeInputIndex === null ? all : all.filter((node) => node.inputIndex === activeInputIndex);
  }, [activeInputIndex, previewNodes]);
  const visibleWarnings = useVisiblePreviewWarnings(preview?.warnings);
  const visibleNodes = useMemo(() => {
    const normalizedQuery = deferredQuery.trim().toLowerCase();
    return scopedNodes.filter((node) => {
      if (filter === "final" ? !node.after : node.status !== filter) return false;
      const sourceLabel = node.inputIndex !== undefined ? inputLabels.get(node.inputIndex) : undefined;
      return !normalizedQuery || previewNodeSearchText(node, filter === "final", sourceLabel).includes(normalizedQuery);
    });
  }, [deferredQuery, filter, inputLabels, scopedNodes]);
  const warningGroupCount = preview ? groupPreviewWarnings(visibleWarnings).length : undefined;
  const activeSourceLabel = activeInputIndex !== null ? inputLabels.get(activeInputIndex) : undefined;
  const filterOptions = preview ? previewFilters(preview, scopedNodes, activeInputIndex !== null, t) : [];

  return (
    <section className="grid gap-6">
      <PageHeader
        backAction={{ label: backLabel, onSelect: onBack }}
        label=""
        primaryAction={{ accessibleLabel: t("subscriptions.preview.refresh"), disabled: pending, icon: <RefreshIcon aria-hidden fontSize="small" />, label: t("actions.refresh"), onSelect: onRefresh }}
        secondaryActions={[{ accessibleLabel: t("subscriptions.actions.share"), icon: <ShareOutlinedIcon aria-hidden fontSize="small" />, label: t("actions.share"), onSelect: onShare }]}
        sticky
        title={t("subscriptions.preview.title")}
      />

      <MetricGroup label={t("subscriptions.preview.summary")}>
        <Metric
          label={t("subscriptions.preview.metricChange")}
          value={preview ? `${preview.beforeCount} → ${preview.afterCount}` : undefined}
        />
        <Metric label={t("subscriptions.preview.metricRemoved")} value={preview?.statusCounts.removed} />
        <Metric label={t("subscriptions.preview.metricWarnings")} value={warningGroupCount} />
      </MetricGroup>

      {pending ? <PreviewPendingStatus elapsedSeconds={elapsedSeconds} /> : null}

      {failed && !preview ? (
        <Card component="article" variant="outlined">
          <CardContent>
            <div className="grid gap-2">
              <Typography component="h3" variant="h6">
                {t("subscriptions.preview.errorTitle")}
              </Typography>
              <Typography color="text.secondary">{t("subscriptions.preview.errorDescription")}</Typography>
            </div>
          </CardContent>
        </Card>
      ) : null}

      {preview ? (
        <>
          {(preview.inputs?.length || visibleWarnings.length) ? (
            <div className="grid gap-3">
              {preview.inputs?.length ? (
                <CollapsibleSourcePanel
                  inputs={preview.inputs}
                  selectedIndex={activeInputIndex}
                  sourceByName={sourceByName}
                  onOpenSource={onOpenSource}
                  onSelect={(index) => setSelectedInputIndex((current) => current === index ? null : index)}
                />
              ) : null}
              {visibleWarnings.length ? (
                <CollapsibleWarningPanel label={t("subscriptions.preview.warnings")} warnings={visibleWarnings} />
              ) : null}
            </div>
          ) : null}

          <div className="grid gap-3">
            <TextField
              fullWidth
              label={t("actions.search")}
              type="search"
              value={query}
              slotProps={{
                input: {
                  startAdornment: (
                    <InputAdornment position="start">
                      <SearchIcon aria-hidden fontSize="small" />
                    </InputAdornment>
                  ),
                  endAdornment: activeSourceLabel ? (
                    <InputAdornment position="end">
                      <Chip
                        deleteIcon={undefined}
                        label={activeSourceLabel}
                        size="small"
                        variant="outlined"
                        onDelete={() => setSelectedInputIndex(null)}
                        slotProps={{
                          root: { "aria-label": `${t("actions.clear")}：${activeSourceLabel}` },
                        }}
                      />
                    </InputAdornment>
                  ) : undefined,
                },
                htmlInput: { "aria-label": t("subscriptions.preview.search") },
              }}
              onChange={(event) => setQuery(event.target.value)}
            />
            <div aria-label={t("subscriptions.preview.filter")} className="grid grid-cols-5 gap-1">
              {filterOptions.map((option) => (
                <Button
                  key={option.value}
                  aria-label={t("subscriptions.preview.filterAction", { count: option.count, status: option.label })}
                  color={filterColor(option.value)}
                  size="small"
                  sx={{ minWidth: 0, px: { xs: 0.5, sm: 1 }, whiteSpace: "nowrap" }}
                  type="button"
                  variant={filter === option.value ? "contained" : "outlined"}
                  onClick={() => setFilter(option.value)}
                >
                  {option.shortLabel} {option.count}
                </Button>
              ))}
            </div>
          </div>

          <List aria-label={t("subscriptions.preview.nodeList")} className="grid gap-3 p-0">
            {visibleNodes.length ? visibleNodes.map((diff) => (
              <PreviewNodeCard
                diff={diff}
                key={diff.runtimeId}
                sourceLabel={diff.inputIndex !== undefined ? inputLabels.get(diff.inputIndex) : undefined}
                onOpenNodeInfo={setNodeInfo}
              />
            )) : (
              <ListItem className="block" disablePadding>
                <Card component="article" variant="outlined">
                  <CardContent>
                    <Typography component="h2" variant="h6">
                      {t("subscriptions.preview.empty")}
                    </Typography>
                  </CardContent>
                </Card>
              </ListItem>
            )}
          </List>
        </>
      ) : null}
      {nodeInfo ? (
        <NodeInfoDialog
          node={nodeInfo}
          onClose={() => setNodeInfo(null)}
          onCopyURI={onCopyURI}
          onLookupIP={onLookupNodeIP}
          onRenderURI={onRenderNodeURI}
        />
      ) : null}
    </section>
  );
}

function previewInputTitle(
  input: SubscriptionPreviewInput,
  sourceByName: ReadonlyMap<string, SubscriptionItem>,
): string {
  const matched = input.refName ? sourceByName.get(input.refName) : undefined;
  if (matched) {
    return matched.title;
  }
  return input.name || input.refName || `#${input.index + 1}`;
}

function summarizeSourceInputs(inputs: SubscriptionPreviewInput[], t: Translator): string {
  let validCount = 0;
  let failedCount = 0;
  for (const input of inputs) {
    if (input.status === "error") {
      failedCount += 1;
    } else if (input.afterCount > 0) {
      validCount += 1;
    }
  }
  const parts = [
    t("subscriptions.preview.sourcesSummary", { total: inputs.length, valid: validCount }),
  ];
  if (failedCount > 0) {
    parts.push(t("subscriptions.preview.sourcesFailed", { count: failedCount }));
  }
  return parts.join("，");
}

function sourceErrorReason(input: SubscriptionPreviewInput): { summary: string; tooltip: string } | undefined {
  if (input.status !== "error" || !input.error) {
    return undefined;
  }
  const message = input.error.message.trim();
  const code = input.error.code.trim();
  const summary = message || code;
  if (!summary) {
    return undefined;
  }
  const tooltip = code && message && code !== message ? `${code}: ${message}` : summary;
  return { summary, tooltip };
}

function CollapsibleSourcePanel({
  inputs,
  selectedIndex,
  sourceByName,
  onOpenSource,
  onSelect,
}: {
  inputs: SubscriptionPreviewInput[];
  selectedIndex: number | null;
  sourceByName: ReadonlyMap<string, SubscriptionItem>;
  onOpenSource?: (item: SubscriptionItem) => void;
  onSelect: (index: number) => void;
}) {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();
  const label = t("subscriptions.preview.sources");
  const summary = summarizeSourceInputs(inputs, t);

  return (
    <Card aria-label={label} className="min-w-0 overflow-hidden" component="section" variant="outlined">
      <ButtonBase
        aria-controls={detailsId}
        aria-expanded={expanded}
        aria-label={t(expanded ? "warnings.collapsePanel" : "warnings.expandPanel", { label })}
        className="block w-full p-4 text-left"
        type="button"
        onClick={() => setExpanded((value) => !value)}
      >
        <span className="grid min-w-0 w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-3">
          <span className="grid min-w-0 gap-1">
            <Typography component="h3" variant="h6">
              {label}
            </Typography>
            <Typography color="text.secondary" component="span" variant="body2">
              {summary}
            </Typography>
          </span>
          <span className="text-text-secondary">
            {expanded ? <KeyboardArrowUpIcon aria-hidden fontSize="small" /> : <KeyboardArrowDownIcon aria-hidden fontSize="small" />}
          </span>
        </span>
      </ButtonBase>
      <Collapse id={detailsId} in={expanded} timeout="auto" unmountOnExit>
        <div className="grid min-w-0 grid-cols-1 gap-2 border-t border-divider p-4 sm:grid-cols-2">
          {inputs.map((input) => {
            const matched = input.refName ? sourceByName.get(input.refName) : undefined;
            const title = previewInputTitle(input, sourceByName);
            const slug = matched ? resourceSecondaryName(matched) : undefined;
            const selected = selectedIndex === input.index;
            const isError = input.status === "error";
            const isEmpty = !isError && input.afterCount === 0;
            const dotClass = isError ? "bg-error" : isEmpty ? "bg-warning" : "bg-success";
            const countColor = isError ? "error.main" : isEmpty ? "warning.main" : "text.secondary";
            const errorReason = sourceErrorReason(input);
            const editLabel = `${t("actions.edit")}：${title}`;

            return (
              <Paper
                className="flex min-w-0 items-center"
                key={input.index}
                sx={{
                  bgcolor: selected ? "action.selected" : undefined,
                  borderColor: selected ? "primary.main" : undefined,
                }}
                variant="outlined"
              >
                <ButtonBase
                  aria-label={t("actions.filterBy", { label: title })}
                  aria-pressed={selected}
                  className="flex min-w-0 flex-1 items-center justify-between gap-3 px-3 py-2 text-left"
                  sx={{
                    "&:focus-visible": { outline: "2px solid", outlineColor: "primary.main", outlineOffset: -2 },
                  }}
                  type="button"
                  onClick={() => onSelect(input.index)}
                >
                  <span className="grid min-w-0 gap-0.5">
                    <span className="flex min-w-0 items-center gap-2">
                      <span aria-hidden className={`size-2 shrink-0 rounded-full ${dotClass}`} />
                      {matched ? <SubscriptionKindIcon fontSize="small" kind={matched.kind} /> : null}
                      <Typography className="min-w-0 truncate font-medium" component="span" variant="body2">
                        <ResourceName slug={slug} title={title} truncate />
                      </Typography>
                    </span>
                    {errorReason ? (
                      <Tooltip placement="top" title={errorReason.tooltip}>
                        <Typography className="truncate pl-4" color="text.secondary" component="span" variant="caption">
                          {errorReason.summary}
                        </Typography>
                      </Tooltip>
                    ) : null}
                  </span>
                  <Typography className="shrink-0 tabular-nums" color={countColor} component="span" variant="body2">
                    {isError ? t("subscriptions.preview.sourceFailed") : `${input.afterCount} / ${input.beforeCount}`}
                  </Typography>
                </ButtonBase>
                {matched && onOpenSource ? (
                  <Tooltip title={editLabel}>
                    <IconButton
                      aria-label={editLabel}
                      className="mr-1 shrink-0"
                      size="small"
                      type="button"
                      onClick={() => onOpenSource(matched)}
                    >
                      <OpenInNewIcon aria-hidden fontSize="inherit" />
                    </IconButton>
                  </Tooltip>
                ) : null}
              </Paper>
            );
          })}
        </div>
      </Collapse>
    </Card>
  );
}

function diffProbeObservation(diff: SubscriptionPreviewNodeDiff): SubscriptionPreviewProbe | undefined {
  return diff.probe ?? diff.after?.probe;
}

function previewNodeSearchText(diff: SubscriptionPreviewNodeDiff, finalOnly = false, sourceLabel?: string): string {
  const values: unknown[] = [
    ...(finalOnly ? [] : [diff.before?.name, diff.before?.type, diff.before?.server, diff.before?.endpoint]),
    diff.after?.name,
    diff.after?.type,
    diff.after?.server,
    diff.after?.endpoint,
    sourceLabel,
    ...Object.values(diff.targetNames ?? {}),
  ];
  return values.filter((value) => value !== undefined && value !== null).join(" ").toLowerCase();
}

function PreviewNodeCard({
  diff,
  sourceLabel,
  onOpenNodeInfo,
}: {
  diff: SubscriptionPreviewNodeDiff;
  sourceLabel?: string;
  onOpenNodeInfo: (node: SubscriptionPreviewNode) => void;
}) {
  const { locale, t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  const [detailMode, setDetailMode] = useState<PreviewDetailMode>("diff");
  const detailsId = useId();
  const node = previewNodeForSummary(diff);
  const nodeName = node?.name || t("subscriptions.preview.unnamedNode");
  const probeSummary = previewProbePresentation(diffProbeObservation(diff), locale, t);
  const detailLabel = probeSummary
    ? t("subscriptions.preview.detailWithNameAndProbe", { name: nodeName, probe: probeSummary.accessibleLabel })
    : t("subscriptions.preview.detailWithName", { name: nodeName });

  return (
    <ListItem className="block min-w-0" disablePadding>
      <Card className="min-w-0" component="article" variant="outlined">
        <CardActionArea
          aria-controls={detailsId}
          aria-expanded={expanded}
          aria-label={detailLabel}
          className="block text-left"
          onClick={() => setExpanded((value) => !value)}
        >
          <CardContent className="min-w-0 [&:last-child]:pb-4">
            <PreviewNodeSummary diff={diff} sourceLabel={sourceLabel}>
              {probeSummary ? <PreviewProbeSummary summary={probeSummary} /> : null}
              <span aria-hidden className="flex size-8 items-center justify-center">
                {expanded ? <KeyboardArrowUpIcon fontSize="small" /> : <KeyboardArrowDownIcon fontSize="small" />}
              </span>
            </PreviewNodeSummary>
          </CardContent>
        </CardActionArea>
        <Collapse id={detailsId} in={expanded} timeout="auto" unmountOnExit>
          <PreviewNodeDetails
            detailMode={detailMode}
            diff={diff}
            nodeName={nodeName}
            onOpenNodeInfo={onOpenNodeInfo}
            onSetDetailMode={setDetailMode}
          />
        </Collapse>
      </Card>
    </ListItem>
  );
}

function PreviewNodeDetails({
  detailMode,
  diff,
  nodeName,
  onOpenNodeInfo,
  onSetDetailMode,
}: {
  detailMode: PreviewDetailMode;
  diff: SubscriptionPreviewNodeDiff;
  nodeName: string;
  onOpenNodeInfo: (node: SubscriptionPreviewNode) => void;
  onSetDetailMode: (mode: PreviewDetailMode) => void;
}) {
  const { t } = useI18n();
  const detailValue = detailMode === "meta" ? formatNodeMetadataDiff(diff) : formatNodeDiff(diff);
  const hasMetadata = Boolean(nodeMetadataPayload(diff));
  const detailModeControl = (
    <ToggleButtonGroup
      aria-label={t("subscriptions.preview.detailDisplay")}
      exclusive
      size="small"
      value={detailMode}
      onChange={(_, value: PreviewDetailMode | null) => {
        if (value) {
          onSetDetailMode(value);
        }
      }}
    >
      <ToggleButton aria-label={t("subscriptions.preview.diff")} value="diff">{t("subscriptions.preview.diff")}</ToggleButton>
      {hasMetadata ? <ToggleButton aria-label={t("subscriptions.preview.meta")} value="meta">{t("subscriptions.preview.meta")}</ToggleButton> : null}
    </ToggleButtonGroup>
  );
  const detailToolbar = (
    <>
      {detailModeControl}
      {diff.after ? (
        <Tooltip title={t("subscriptions.nodeTools.open")}>
          <IconButton aria-label={t("subscriptions.nodeTools.openNamed", { name: nodeName })} size="small" onClick={() => onOpenNodeInfo(diff.after!)}>
            <InfoOutlinedIcon aria-hidden fontSize="small" />
          </IconButton>
        </Tooltip>
      ) : null}
    </>
  );

  return (
    <CardContent className="min-w-0 border-t border-divider pt-3">
      <CodeBlock label={t("subscriptions.preview.detailLabel")} language="json-diff" showLanguage={false} toolbar={detailToolbar} value={detailValue} />
    </CardContent>
  );
}

interface PreviewProbePresentation {
  accessibleLabel: string;
  alive: boolean;
  label: string;
  tooltip: string;
}

function PreviewProbeSummary({ summary }: { summary: PreviewProbePresentation }) {
  return (
    <Tooltip describeChild placement="top" title={summary.tooltip}>
      <span
        aria-label={summary.accessibleLabel}
        className="mt-0.5 inline-flex items-center gap-1.5 self-start whitespace-nowrap rounded-full border border-divider px-2 py-0.5"
      >
        <span aria-hidden className={`size-2 shrink-0 rounded-full ${summary.alive ? "bg-success" : "bg-error"}`} />
        <Typography className="tabular-nums" color={summary.alive ? "text.secondary" : "error.main"} component="span" variant="body2">
          {summary.label}
        </Typography>
      </span>
    </Tooltip>
  );
}

function previewProbePresentation(probe: SubscriptionPreviewProbe | undefined, locale: string, t: Translator): PreviewProbePresentation | undefined {
  if (!probe) {
    return undefined;
  }
  const label = probe.alive
    ? probe.durationMs !== undefined
      ? t("subscriptions.preview.probeDuration", { duration: probe.durationMs })
      : t("subscriptions.preview.probeAvailable")
    : t("subscriptions.preview.probeFailed");
  const accessibleLabel = probe.alive && probe.durationMs !== undefined
    ? t("subscriptions.preview.probeDurationAccessible", { duration: probe.durationMs })
    : t("subscriptions.preview.probeStatusAccessible", { status: label });
  const details = [accessibleLabel];
  if (probe.method) {
    details.push(t("subscriptions.preview.probeMethod", { method: probe.method }));
  }
  if (probe.checkedAt) {
    details.push(t("subscriptions.preview.probeCheckedAt", { checkedAt: formatPreviewCheckedAt(probe.checkedAt, locale) }));
  }
  if (!probe.alive && probe.errorCode) {
    details.push(t("subscriptions.preview.probeErrorCode", { errorCode: probe.errorCode }));
  }
  return { accessibleLabel, alive: probe.alive, label, tooltip: details.join(", ") };
}

function formatPreviewCheckedAt(value: string, locale: string): string {
  const timestamp = Date.parse(value);
  if (!Number.isFinite(timestamp)) {
    return value;
  }
  let formatter = previewDateTimeFormatters.get(locale);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "medium" });
    previewDateTimeFormatters.set(locale, formatter);
  }
  return formatter.format(timestamp);
}

function PreviewNodeSummary({ diff, sourceLabel, children }: { diff: SubscriptionPreviewNodeDiff; sourceLabel?: string; children: ReactNode }) {
  const { t } = useI18n();
  const node = previewNodeForSummary(diff);
  const changes = diff.status === "modified" ? nodeFieldChanges(diff) : [];
  const visibleChanges = changes.slice(0, maxSummaryChanges);
  const remainingChanges = changes.length - visibleChanges.length;

  return (
    <div className="grid min-w-0 grid-cols-1 gap-2">
      <div className="grid min-w-0 grid-cols-1 gap-1">
        <div className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto_auto] items-start gap-3">
          <Typography className="min-w-0 break-words font-medium [overflow-wrap:anywhere]" component="p" variant="subtitle1">
            {node?.name || t("subscriptions.preview.unnamedNode")}
          </Typography>
          {children}
        </div>
        <Typography className="flex flex-wrap items-center gap-x-2.5 break-words [overflow-wrap:anywhere]" color="text.secondary" variant="body2">
          <span>{node?.type ?? "-"}</span>
          {" "}
          <span>{node?.endpoint ?? "-"}</span>
          {sourceLabel ? (
            <>
              {" "}
              <span>{sourceLabel}</span>
            </>
          ) : null}
        </Typography>
      </div>
      {visibleChanges.length ? (
        <div aria-label={t("subscriptions.preview.nodeChangeSummary")} className="grid min-w-0 gap-1">
          {visibleChanges.map((change) => (
            <div className="grid min-w-0 grid-cols-[auto_minmax(0,1fr)] gap-2" key={change.field}>
              <Typography className="font-mono" color="text.secondary" component="span" variant="body2">
                {change.field}
              </Typography>
              <Typography className="break-words [overflow-wrap:anywhere]" component="span" variant="body2">
                {formatFieldChange(change, t)}
              </Typography>
            </div>
          ))}
          {remainingChanges > 0 ? (
            <Typography color="text.secondary" variant="body2">
              {t("subscriptions.preview.remainingChanges", { count: remainingChanges })}
            </Typography>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

function previewFilters(
  preview: SubscriptionPreview,
  scopedNodes: SubscriptionPreviewNodeDiff[],
  hasSourceFilter: boolean,
  t: Translator,
): Array<{ value: PreviewFilter; label: string; shortLabel: string; count: number }> {
  const counts = hasSourceFilter ? countScopedNodes(scopedNodes) : {
    final: preview.afterCount,
    modified: preview.statusCounts.modified,
    removed: preview.statusCounts.removed,
    added: preview.statusCounts.added,
    unchanged: preview.statusCounts.unchanged,
  };
  return [
    { value: "final", label: t("subscriptions.preview.statusFinal"), shortLabel: t("subscriptions.preview.statusFinalShort"), count: counts.final },
    { value: "modified", label: t("subscriptions.preview.statusModified"), shortLabel: t("subscriptions.preview.statusModifiedShort"), count: counts.modified },
    { value: "removed", label: t("subscriptions.preview.statusRemoved"), shortLabel: t("subscriptions.preview.statusRemovedShort"), count: counts.removed },
    { value: "added", label: t("subscriptions.preview.statusAdded"), shortLabel: t("subscriptions.preview.statusAddedShort"), count: counts.added },
    { value: "unchanged", label: t("subscriptions.preview.statusUnchanged"), shortLabel: t("subscriptions.preview.statusUnchangedShort"), count: counts.unchanged },
  ];
}

function countScopedNodes(nodes: SubscriptionPreviewNodeDiff[]) {
  const counts = {
    final: 0,
    modified: 0,
    removed: 0,
    added: 0,
    unchanged: 0,
  };
  for (const diff of nodes) {
    if (diff.after) {
      counts.final += 1;
    }
    counts[diff.status] += 1;
  }
  return counts;
}

function filterColor(status: PreviewFilter) {
  return status === "final" ? "primary" : statusColor(status);
}

function statusColor(status: SubscriptionPreviewStatus): StatusColor {
  switch (status) {
    case "added":
      return "success";
    case "modified":
      return "warning";
    case "removed":
      return "error";
    case "unchanged":
      return "info";
  }
}

function formatNodeDiff(diff: SubscriptionPreviewNodeDiff): string {
  const before = nodeDiffPayload(diff.before);
  const after = nodeDiffPayload(diff.after);

  if (diff.status === "added") {
    return prefixedLines(after, "+");
  }
  if (diff.status === "removed") {
    return prefixedLines(before, "-");
  }

  return fullJsonDiff(before, after);
}

function previewNodeForSummary(diff: SubscriptionPreviewNodeDiff): SubscriptionPreviewNode | undefined {
  return diff.after ?? diff.before;
}

interface NodeFieldChange {
  after: unknown;
  before: unknown;
  field: string;
}

function nodeFieldChanges(diff: SubscriptionPreviewNodeDiff): NodeFieldChange[] {
  const before = nodeDiffPayload(diff.before) ?? {};
  const after = nodeDiffPayload(diff.after) ?? {};
  const fields = Array.from(new Set([...Object.keys(before), ...Object.keys(after)])).sort(compareNodeField);
  return fields
    .filter((field) => !stableEqual(before[field], after[field]))
    .map((field) => ({ after: after[field], before: before[field], field }));
}

function compareNodeField(left: string, right: string): number {
  const leftRank = left === "name" ? 0 : 1;
  const rightRank = right === "name" ? 0 : 1;
  return leftRank - rightRank || left.localeCompare(right);
}

function stableEqual(left: unknown, right: unknown): boolean {
  return JSON.stringify(stableValue(left)) === JSON.stringify(stableValue(right));
}

function fieldDiffLines(change: NodeFieldChange): string[] {
  const lines: string[] = [];
  if (change.before !== undefined) {
    lines.push(`- ${formatFieldEntry(change.field, change.before)}`);
  }
  if (change.after !== undefined) {
    lines.push(`+ ${formatFieldEntry(change.field, change.after)}`);
  }
  return lines;
}

function formatFieldEntry(field: string, value: unknown): string {
  return `${JSON.stringify(field)}: ${formatJsonValue(value)}`;
}

function formatJsonValue(value: unknown): string {
  return JSON.stringify(stableValue(value)) ?? String(value);
}

function formatFieldChange(change: NodeFieldChange, t?: Translator): string {
  if (change.before === undefined) {
    return t ? t("subscriptions.preview.changeAdded") : "added";
  }
  if (change.after === undefined) {
    return t ? t("subscriptions.preview.changeRemoved") : "removed";
  }
  if (isStructuredValue(change.before) || isStructuredValue(change.after)) {
    return t ? t("subscriptions.preview.changeUpdated") : "updated";
  }
  return `${formatSummaryValue(change.before)} -> ${formatSummaryValue(change.after)}`;
}

function formatSummaryValue(value: unknown): string {
  if (value === null) {
    return "null";
  }
  const text = typeof value === "string" ? value : String(value);
  return text.length > 72 ? `${text.slice(0, 69)}...` : text;
}

function isStructuredValue(value: unknown): boolean {
  return Boolean(value) && typeof value === "object";
}

function prefixedLines(value: unknown, prefix: "+" | "-"): string {
  return stableStringify(value).split("\n").map((line) => `${prefix} ${line}`).join("\n");
}

function fullJsonDiff(before: Record<string, unknown> | undefined, after: Record<string, unknown> | undefined): string {
  if (!before && !after) {
    return stableStringify({});
  }
  if (!before) {
    return prefixedLines(after, "+");
  }
  if (!after) {
    return prefixedLines(before, "-");
  }
  const beforeText = stableStringify(before, { nameFirst: true });
  const afterText = stableStringify(after, { nameFirst: true });
  if (beforeText === afterText) {
    return afterText;
  }
  return lineDiff(beforeText.split("\n"), afterText.split("\n")).join("\n");
}

type LineDiffStep = {
  line: string;
  type: "added" | "removed" | "unchanged";
};

function lineDiff(before: string[], after: string[]): string[] {
  const lengths = Array.from({ length: before.length + 1 }, () => Array(after.length + 1).fill(0) as number[]);
  for (let i = before.length - 1; i >= 0; i--) {
    for (let j = after.length - 1; j >= 0; j--) {
      lengths[i][j] = before[i] === after[j] ? lengths[i + 1][j + 1] + 1 : Math.max(lengths[i + 1][j], lengths[i][j + 1]);
    }
  }
  const steps: LineDiffStep[] = [];
  let i = 0;
  let j = 0;
  while (i < before.length || j < after.length) {
    if (i < before.length && j < after.length && before[i] === after[j]) {
      steps.push({ type: "unchanged", line: before[i] });
      i++;
      j++;
    } else if (i < before.length && (j >= after.length || lengths[i + 1][j] >= lengths[i][j + 1])) {
      steps.push({ type: "removed", line: before[i] });
      i++;
    } else if (j < after.length) {
      steps.push({ type: "added", line: after[j] });
      j++;
    }
  }
  return steps.map((step) => step.type === "unchanged" ? step.line : `${step.type === "added" ? "+" : "-"} ${step.line}`);
}

function nodeDiffPayload(node?: SubscriptionPreviewNode): Record<string, unknown> | undefined {
  if (!node) {
    return undefined;
  }
  return stableObject({
    ...nodeRawWithoutMeta(node),
    name: node.name,
    type: node.type,
    server: node.server,
    port: node.port,
    endpoint: node.endpoint,
  });
}

function nodeRawWithoutMeta(node: SubscriptionPreviewNode): Record<string, unknown> {
  return Object.fromEntries(Object.entries(node.raw ?? {}).filter(([key]) => key !== "meta"));
}

function nodeMetadataPayload(diff: SubscriptionPreviewNodeDiff): Record<string, unknown> | undefined {
  const before = nodeMetadata(diff.before);
  const after = nodeMetadata(diff.after);
  if (!before && !after) {
    return undefined;
  }
  return stableObject({
    before,
    after,
  });
}

function nodeMetadata(node?: SubscriptionPreviewNode): Record<string, unknown> | undefined {
  const meta = node?.raw?.meta;
  if (!isRecord(meta) || Object.keys(meta).length === 0) {
    return undefined;
  }
  return stableObject(meta);
}

function formatNodeMetadataDiff(diff: SubscriptionPreviewNodeDiff): string {
  const before = nodeMetadata(diff.before);
  const after = nodeMetadata(diff.after);
  if (before && !after) {
    return prefixedLines(before, "-");
  }
  if (!before && after) {
    return prefixedLines(after, "+");
  }
  if (!before && !after) {
    return stableStringify({});
  }
  if (stableEqual(before, after)) {
    return stableStringify(after ?? before);
  }
  const fields = Array.from(new Set([...Object.keys(before ?? {}), ...Object.keys(after ?? {})])).sort();
  const lines = fields
    .filter((field) => !stableEqual(before?.[field], after?.[field]))
    .flatMap((field) => fieldDiffLines({ before: before?.[field], after: after?.[field], field }));
  return lines.join("\n") || stableStringify(after ?? before);
}

function stableStringify(value: unknown, options: { nameFirst?: boolean } = {}): string {
  return JSON.stringify(stableValue(value, options.nameFirst), null, 2);
}

function stableValue(value: unknown, nameFirst = false): unknown {
  if (Array.isArray(value)) {
    return value.map((item) => stableValue(item));
  }
  if (isRecord(value)) {
    return stableObject(value, nameFirst);
  }
  return value;
}

function stableObject(value: Record<string, unknown>, nameFirst = false): Record<string, unknown> {
  return Object.keys(value).sort((left, right) => {
    if (nameFirst && (left === "name" || right === "name")) {
      return left === right ? 0 : left === "name" ? -1 : 1;
    }
    return left.localeCompare(right);
  }).reduce<Record<string, unknown>>((result, key) => {
    const item = value[key];
    if (item !== undefined) {
      result[key] = stableValue(item);
    }
    return result;
  }, {});
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}
