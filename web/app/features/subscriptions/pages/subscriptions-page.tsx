import { useMemo, useState } from "react";
import CloudDownloadOutlinedIcon from "@mui/icons-material/CloudDownloadOutlined";
import ContentCopyOutlinedIcon from "@mui/icons-material/ContentCopyOutlined";
import DeleteOutlinedIcon from "@mui/icons-material/DeleteOutlined";
import DnsOutlinedIcon from "@mui/icons-material/DnsOutlined";
import DownloadOutlinedIcon from "@mui/icons-material/DownloadOutlined";
import OpenInNewIcon from "@mui/icons-material/OpenInNew";
import SearchIcon from "@mui/icons-material/Search";
import ShareOutlinedIcon from "@mui/icons-material/ShareOutlined";
import VisibilityOutlinedIcon from "@mui/icons-material/VisibilityOutlined";
import InputAdornment from "@mui/material/InputAdornment";
import List from "@mui/material/List";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";

import { SubscriptionTrafficSummary } from "~/features/subscriptions/components/subscription-traffic-summary";
import { subscriptionSummary } from "~/features/subscriptions/model/summary";
import type { SubscriptionItem, SubscriptionKind, SubscriptionTraffic } from "~/features/subscriptions/model/types";
import { type Translator, useI18n } from "~/shared/i18n/context";
import { resourceOptionText, resourceSecondaryName } from "~/shared/resources/labels";
import { EmptyState } from "~/shared/ui/feedback";
import { Metric, MetricGroup, PageHeader } from "~/shared/ui/page";
import { CollectionMergeIcon } from "~/shared/ui/resource-icons";
import {
  CreateSpeedDial,
  type CreateSpeedDialAction,
  type DestinationListAction,
  DestinationListItem,
  firstLineSummary,
  formatListMetaTitle,
  formatProcessorCount,
  formatShortDate,
  renderListMeta,
} from "~/shared/ui/resource-list";

export interface SubscriptionsPageProps {
  createActions: CreateSpeedDialAction[];
  getTrafficKey?: (item: SubscriptionItem) => string;
  items: SubscriptionItem[];
  loaded?: boolean;
  trafficByKey?: Record<string, SubscriptionTraffic | null>;
  onCopy: (item: SubscriptionItem) => void;
  onDelete: (item: SubscriptionItem) => void;
  onEdit: (item: SubscriptionItem) => void;
  onExport: (item: SubscriptionItem) => void;
  onPreview: (item: SubscriptionItem) => void;
  onShare: (item: SubscriptionItem) => void;
}

export function SubscriptionsPage({
  createActions,
  getTrafficKey = defaultTrafficKey,
  items,
  loaded = true,
  trafficByKey,
  onCopy,
  onDelete,
  onEdit,
  onExport,
  onPreview,
  onShare,
}: SubscriptionsPageProps) {
  const { t } = useI18n();
  const [kindFilter, setKindFilter] = useState<SubscriptionListFilter>("all");
  const [query, setQuery] = useState("");
  const [queryFocused, setQueryFocused] = useState(false);
  const summary = subscriptionSummary(items);
  const sourceNameByRef = useMemo(
    () => new Map(items.map((item) => [item.name, item.displayName || item.title || item.name])),
    [items],
  );
  const filtered = useMemo(() => {
    const normalized = query.trim().toLowerCase();
    return items.filter((item) => {
      if (kindFilter !== "all" && item.kind !== kindFilter) return false;
      if (!normalized) return true;
      const sourceNames = (item.sourceRefs ?? []).flatMap((ref) => [ref, sourceNameByRef.get(ref) ?? ""]);
      return [
        item.title,
        item.name,
        item.format,
        item.description,
        item.warning,
        subscriptionKindLabel(item.kind, t),
        ...sourceNames,
      ].some((value) => String(value ?? "").toLowerCase().includes(normalized));
    });
  }, [items, kindFilter, query, sourceNameByRef, t]);

  return (
    <section className="grid gap-6">
      <PageHeader
        label=""
        title={t("subscriptions.title")}
        metrics={(
          <MetricGroup label={t("subscriptions.summary")}>
            <Metric
              actionLabel={t("actions.showAll")}
              label={t("subscriptions.metric.total")}
              selected={kindFilter === "all"}
              value={loaded ? summary.total : undefined}
              onSelect={() => setKindFilter("all")}
            />
            <Metric
              actionLabel={t("actions.filterBy", { label: t("subscriptions.metric.collection") })}
              label={t("subscriptions.metric.collection")}
              selected={kindFilter === "collection"}
              value={loaded ? summary.collections : undefined}
              onSelect={() => setKindFilter((current) => current === "collection" ? "all" : "collection")}
            />
            <Metric
              actionLabel={t("actions.filterBy", { label: t("subscriptions.metric.remote") })}
              label={t("subscriptions.metric.remote")}
              selected={kindFilter === "remote"}
              value={loaded ? summary.remote : undefined}
              onSelect={() => setKindFilter((current) => current === "remote" ? "all" : "remote")}
            />
            <Metric
              actionLabel={t("actions.filterBy", { label: t("subscriptions.metric.local") })}
              label={t("subscriptions.metric.local")}
              selected={kindFilter === "local"}
              value={loaded ? summary.local : undefined}
              onSelect={() => setKindFilter((current) => current === "local" ? "all" : "local")}
            />
          </MetricGroup>
        )}
      />

      <div className="flex flex-col gap-3">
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
            htmlInput: { "aria-label": t("subscriptions.search") },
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

      {filtered.length ? (
        <List aria-label={t("subscriptions.list")} className="grid gap-3 p-0">
          {filtered.map((item) => {
            const trafficKey = getTrafficKey(item);
            const traffic = trafficByKey?.[trafficKey] ?? null;
            const hasTraffic = Boolean(traffic?.traffic);
            const metaParts = subscriptionMetaParts(item, t);
            return (
              <DestinationListItem
                actions={subscriptionActions(item, traffic, { onCopy, onDelete, onExport, onPreview, onShare }, t)}
                actionTitle={resourceOptionText(item)}
                aside={hasTraffic && traffic ? <SubscriptionTrafficSummary traffic={traffic} /> : undefined}
                icon={subscriptionIcon(item.kind)}
                key={`${item.kind}:${item.name}`}
                meta={item.warning ? (
                  <Typography className="break-words" color="warning.main" component="span" variant="body2">
                    {item.warning}
                  </Typography>
                ) : undefined}
                primaryLabel={t("actions.edit")}
                quickActions={subscriptionQuickActions(item, traffic, { onPreview, onShare }, t)}
                slug={resourceSecondaryName(item)}
                subtitle={renderListMeta(metaParts)}
                subtitleTitle={formatListMetaTitle(metaParts)}
                title={item.title}
                trailingMeta={!hasTraffic ? formatShortDate(item.updatedAt) : undefined}
                onPrimaryAction={() => onEdit(item)}
              />
            );
          })}
        </List>
      ) : loaded ? (
        <EmptyState title={items.length ? t("filters.empty") : t("subscriptions.empty")} />
      ) : null}
      <CreateSpeedDial actions={createActions} ariaLabel={t("subscriptions.create")} />
    </section>
  );
}

type SubscriptionListFilter = "all" | SubscriptionKind;

function defaultTrafficKey(item: SubscriptionItem): string {
  return `${item.kind}:${item.name}`;
}

function subscriptionMetaParts(
  item: SubscriptionItem,
  t: Translator,
): Array<string | undefined> {
  const processors = formatProcessorCount(item.processorCount, t);
  const description = firstLineSummary(item.description);
  if (item.kind === "collection") {
    return [
      collectionSourcesSummary(item, t),
      processors,
      description,
    ];
  }
  return [
    processors,
    description,
  ];
}

function collectionSourcesSummary(
  item: SubscriptionItem,
  t: Translator,
): string | undefined {
  const count = Math.max(item.inputCount ?? 0, (item.sourceRefs ?? []).length);
  if (count > 0) {
    return t("subscriptions.meta.collectionSourceCount", { count });
  }
  return undefined;
}

function subscriptionQuickActions(
  item: SubscriptionItem,
  traffic: SubscriptionTraffic | null,
  handlers: {
    onPreview: (item: SubscriptionItem) => void;
    onShare: (item: SubscriptionItem) => void;
  },
  t: Translator,
): DestinationListAction[] {
  const appUrl = subscriptionAppUrl(traffic);
  return [
    ...(appUrl ? [{
      icon: <OpenInNewIcon aria-hidden fontSize="small" />,
      label: t("subscriptions.traffic.portal"),
      onSelect: () => window.open(appUrl, "_blank", "noopener,noreferrer"),
    }] satisfies DestinationListAction[] : []),
    {
      icon: <VisibilityOutlinedIcon aria-hidden fontSize="small" />,
      label: t("common.preview"),
      onSelect: () => handlers.onPreview(item),
    },
    {
      icon: <ShareOutlinedIcon aria-hidden fontSize="small" />,
      label: t("actions.share"),
      onSelect: () => handlers.onShare(item),
    },
  ];
}

function subscriptionActions(
  item: SubscriptionItem,
  traffic: SubscriptionTraffic | null,
  handlers: {
    onCopy: (item: SubscriptionItem) => void;
    onDelete: (item: SubscriptionItem) => void;
    onExport: (item: SubscriptionItem) => void;
    onPreview: (item: SubscriptionItem) => void;
    onShare: (item: SubscriptionItem) => void;
  },
  t: Translator,
): DestinationListAction[] {
  const appUrl = subscriptionAppUrl(traffic);
  return [
    {
      accessibleLabel: t("subscriptions.actions.preview"),
      icon: <VisibilityOutlinedIcon aria-hidden fontSize="small" />,
      label: t("common.preview"),
      onSelect: () => handlers.onPreview(item),
    },
    ...(appUrl ? [{
      icon: <OpenInNewIcon aria-hidden fontSize="small" />,
      label: t("subscriptions.traffic.portal"),
      onSelect: () => window.open(appUrl, "_blank", "noopener,noreferrer"),
    }] satisfies DestinationListAction[] : []),
    {
      accessibleLabel: t("subscriptions.actions.share"),
      icon: <ShareOutlinedIcon aria-hidden fontSize="small" />,
      label: t("nav.shares"),
      onSelect: () => handlers.onShare(item),
    },
    {
      accessibleLabel: `${t("actions.copy")}：${resourceOptionText(item)}`,
      icon: <ContentCopyOutlinedIcon aria-hidden fontSize="small" />,
      label: t("actions.copy"),
      onSelect: () => handlers.onCopy(item),
    },
    {
      accessibleLabel: `${t("actions.export")}：${resourceOptionText(item)}`,
      icon: <DownloadOutlinedIcon aria-hidden fontSize="small" />,
      label: t("actions.export"),
      onSelect: () => handlers.onExport(item),
    },
    {
      icon: <DeleteOutlinedIcon aria-hidden fontSize="small" />,
      label: t("actions.delete"),
      onSelect: () => handlers.onDelete(item),
      tone: "danger",
    },
  ];
}

function subscriptionAppUrl(traffic: SubscriptionTraffic | null): string {
  return traffic?.traffic?.appUrl ?? "";
}

function subscriptionIcon(kind: SubscriptionKind) {
  switch (kind) {
    case "remote":
      return <CloudDownloadOutlinedIcon aria-hidden color="action" />;
    case "local":
      return <DnsOutlinedIcon aria-hidden color="action" />;
    case "collection":
      return <CollectionMergeIcon aria-hidden color="primary" />;
  }
}

function subscriptionKindLabel(kind: SubscriptionKind, t: Translator): string {
  switch (kind) {
    case "remote":
      return t("model.subscription.remoteShort");
    case "local":
      return t("model.subscription.localShort");
    case "collection":
      return t("model.subscription.collectionShort");
  }
}
