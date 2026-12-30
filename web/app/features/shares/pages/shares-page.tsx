import { useMemo, useState } from "react";
import ContentCopyIcon from "@mui/icons-material/ContentCopy";
import DeleteOutlinedIcon from "@mui/icons-material/DeleteOutlined";
import SearchIcon from "@mui/icons-material/Search";
import TransformOutlinedIcon from "@mui/icons-material/TransformOutlined";
import Chip from "@mui/material/Chip";
import InputAdornment from "@mui/material/InputAdornment";
import List from "@mui/material/List";
import TextField from "@mui/material/TextField";

import { ManualCopyDialog } from "~/features/shares/components/manual-copy-dialog";
import { ShareDetailsDialog, type ShareEditor } from "~/features/shares/components/share-details-dialog";
import type { CopyShareResult } from "~/features/shares/data/create-share-actions";
import { type ShareCopyFormat, shareCopyFormats } from "~/features/shares/model/share-formats";
import type { ShareItem } from "~/features/shares/model/types";
import { type Translator, useI18n } from "~/shared/i18n/context";
import { EmptyState } from "~/shared/ui/feedback";
import { Metric, MetricGroup, PageHeader } from "~/shared/ui/page";
import { ShareTargetIcon } from "~/shared/ui/resource-icons";
import {
  type DestinationListAction,
  DestinationListItem,
  formatListMetaTitle,
  formatShortDate,
  renderListMeta,
  StatusDotPill,
  type StatusDotTone,
} from "~/shared/ui/resource-list";

export interface SharesPageProps {
  items: ShareItem[];
  editor?: ShareEditor;
  loaded?: boolean;
  onCopy: (item: ShareItem, format?: ShareCopyFormat) => Promise<CopyShareResult>;
  onCopyUrl: (url: string) => Promise<CopyShareResult>;
  onDelete: (item: ShareItem) => void;
  onGenerateConvertLink: () => void;
}

export function SharesPage({ items, editor, loaded = true, onCopy, onCopyUrl, onDelete, onGenerateConvertLink }: SharesPageProps) {
  const { t } = useI18n();
  const [manualCopyUrl, setManualCopyUrl] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [queryFocused, setQueryFocused] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const selectedShare = items.find((item) => item.id === selectedId);
  const [statusFilter, setStatusFilter] = useState<ShareStatusFilter>("all");
  const [targetFilter, setTargetFilter] = useState<ShareTargetFilter>("all");
  const validCount = items.filter((item) => item.status === "valid").length;
  const unavailableCount = items.length - validCount;
  const subscriptionCount = items.filter((item) => item.targetKind === "subscription").length;
  const fileCount = items.filter((item) => item.targetKind === "file").length;
  const filteredItems = useMemo(() => {
    const normalized = query.trim().toLowerCase();
    return items.filter((item) => {
      if (!shareMatchesStatusFilter(item, statusFilter)) return false;
      if (targetFilter !== "all" && item.targetKind !== targetFilter) return false;
      if (!normalized) return true;
      return [
        item.title,
        item.id,
        item.targetName,
        item.targetFormat,
        item.publicUrl,
        shareStatusLabel(item.status, t),
        item.targetKind ? t(`shares.details.targetKind.${item.targetKind}`) : "",
      ].some((value) => String(value ?? "").toLowerCase().includes(normalized));
    });
  }, [items, query, statusFilter, t, targetFilter]);
  return (
    <section className="grid gap-6">
      <PageHeader
        label=""
        secondaryActions={[{
          accessibleLabel: t("shares.convert.action"),
          icon: <TransformOutlinedIcon aria-hidden fontSize="small" />,
          label: t("shares.convert.action"),
          mobileIconOnly: true,
          mobileVisible: true,
          onSelect: onGenerateConvertLink,
        }]}
        title={t("shares.title")}
        metrics={(
          <MetricGroup label={t("shares.summary")}>
            <Metric
              actionLabel={t("actions.filterBy", { label: t("shares.metric.valid") })}
              label={t("shares.metric.valid")}
              selected={statusFilter === "valid"}
              value={loaded ? validCount : undefined}
              onSelect={() => setStatusFilter((current) => current === "valid" ? "all" : "valid")}
            />
            <Metric
              actionLabel={t("actions.filterBy", { label: t("nav.subscriptions") })}
              label={t("nav.subscriptions")}
              selected={targetFilter === "subscription"}
              value={loaded ? subscriptionCount : undefined}
              onSelect={() => setTargetFilter((current) => current === "subscription" ? "all" : "subscription")}
            />
            <Metric
              actionLabel={t("actions.filterBy", { label: t("nav.files") })}
              label={t("nav.files")}
              selected={targetFilter === "file"}
              value={loaded ? fileCount : undefined}
              onSelect={() => setTargetFilter((current) => current === "file" ? "all" : "file")}
            />
            <Metric
              actionLabel={t("actions.filterBy", { label: t("shares.metric.unavailable") })}
              label={t("shares.metric.unavailable")}
              selected={statusFilter === "unavailable"}
              value={loaded ? unavailableCount : undefined}
              onSelect={() => setStatusFilter((current) => current === "unavailable" ? "all" : "unavailable")}
            />
          </MetricGroup>
        )}
      />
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
            },
            htmlInput: { "aria-label": t("shares.search") },
            inputLabel: {
              shrink: queryFocused || Boolean(query),
              sx: {
                "&:not(.MuiInputLabel-shrink)": {
                  transform: "translate(48px, 16px) scale(1)",
                },
              },
            },
          }}
          onBlur={() => setQueryFocused(false)}
          onChange={(event) => setQuery(event.target.value)}
          onFocus={() => setQueryFocused(true)}
        />
      </div>
      {filteredItems.length ? (
        <List aria-label={t("shares.list")} className="grid gap-3 p-0">
          {filteredItems.map((item) => {
            const metaParts = shareMetaParts(item, t);
            return (
              <DestinationListItem
                actions={shareActions(item, {
                  onCopy: async (format) => {
                    const copy = await onCopy(item, format);
                    if (!copy.copied) setManualCopyUrl(copy.url);
                  },
                  onDelete: () => onDelete(item),
                }, t)}
                badges={(
                  <>
                    <StatusDotPill label={shareStatusLabel(item.status, t)} tone={shareStatusTone(item.status)} />
                    {item.ageRecipient ? <Chip label="age X25519" size="small" variant="outlined" /> : null}
                  </>
                )}
                icon={(
                  <ShareTargetIcon
                    active={item.status === "valid"}
                    targetFormat={item.targetFormat}
                    targetKind={item.targetKind}
                    targetType={item.targetType}
                  />
                )}
                key={item.id}
                primaryLabel={t("shares.actions.viewDetails")}
                subtitle={renderListMeta(metaParts)}
                subtitleTitle={formatListMetaTitle(metaParts)}
                title={item.title}
                onPrimaryAction={() => setSelectedId(item.id)}
              />
            );
          })}
        </List>
      ) : loaded ? (
        <EmptyState title={items.length ? t("filters.empty") : t("shares.empty")} />
      ) : null}
      {selectedShare ? (
        <ShareDetailsDialog
          key={selectedShare.id}
          editor={editor}
          item={selectedShare}
          onClose={() => setSelectedId(null)}
          onCopy={onCopy}
        />
      ) : null}
      {manualCopyUrl ? (
        <ManualCopyDialog
          url={manualCopyUrl}
          onClose={() => setManualCopyUrl(null)}
          onRetry={() => onCopyUrl(manualCopyUrl)}
        />
      ) : null}
    </section>
  );
}

type ShareStatusFilter = "all" | "unavailable" | "valid";
type ShareTargetFilter = "all" | NonNullable<ShareItem["targetKind"]>;

function shareMatchesStatusFilter(item: ShareItem, filter: ShareStatusFilter): boolean {
  if (filter === "all") return true;
  if (filter === "valid") return item.status === "valid";
  return item.status === "upcoming" || item.status === "expired";
}

function shareMetaParts(item: ShareItem, t: Translator): Array<string | undefined> {
  return [
    shareTargetSummary(item),
    item.targetKind === "subscription" && item.targetFormat
      ? t("shares.meta.format", { format: item.targetFormat })
      : undefined,
    shareValiditySummary(item, t),
  ];
}

function shareTargetSummary(item: ShareItem): string | undefined {
  if (item.targetName && item.targetName !== item.title) {
    return `→ ${item.targetName}`;
  }
  return undefined;
}

function shareValiditySummary(item: ShareItem, t: Translator): string | undefined {
  if (!item.validFrom && !item.validUntil) {
    return t("shares.meta.permanent");
  }
  if (item.validUntil) {
    const untilTimestamp = Date.parse(item.validUntil);
    if (item.status === "valid" && Number.isFinite(untilTimestamp)) {
      const remainingMs = untilTimestamp - Date.now();
      if (remainingMs > 0) {
        return t("shares.meta.remainingDays", { count: Math.ceil(remainingMs / 86_400_000) });
      }
    }
    const shortUntil = formatShortDate(item.validUntil);
    if (shortUntil) {
      return t("shares.meta.untilDate", { date: shortUntil });
    }
  }
  const shortFrom = formatShortDate(item.validFrom);
  return shortFrom ? t("shares.meta.fromDate", { date: shortFrom }) : undefined;
}

function shareActions(
  item: ShareItem,
  handlers: {
    onCopy: (format: ShareCopyFormat) => Promise<void>;
    onDelete: () => void;
  },
  t: Translator,
): DestinationListAction[] {
  const copyActions: DestinationListAction[] = item.targetKind === "subscription"
    ? shareCopyFormats.map((entry) => ({
        icon: <ContentCopyIcon aria-hidden fontSize="small" />,
        label: t(entry.copyActionKey),
        onSelect: () => { void handlers.onCopy(entry.value); },
      }))
    : [];
  return [
    ...copyActions,
    {
      icon: <DeleteOutlinedIcon aria-hidden fontSize="small" />,
      label: t("actions.delete"),
      onSelect: handlers.onDelete,
      tone: "danger",
    },
  ];
}

function shareStatusLabel(status: ShareItem["status"], t: Translator): string {
  return t(`shares.status.${status}`);
}

function shareStatusTone(status: ShareItem["status"]): StatusDotTone {
  switch (status) {
    case "valid":
      return "success";
    case "upcoming":
      return "info";
    case "expired":
      return "warning";
  }
}
