import LinearProgress from "@mui/material/LinearProgress";
import Typography from "@mui/material/Typography";

import type { SubscriptionTraffic, SubscriptionTrafficItem } from "~/features/subscriptions/model/types";

export function SubscriptionTrafficSummary({ traffic }: { traffic: SubscriptionTraffic }) {
  const item = traffic.traffic;
  if (!item) {
    return null;
  }
  return <SubscriptionTrafficCard item={item} />;
}

function SubscriptionTrafficCard({ item }: { item: SubscriptionTrafficItem }) {
  const summaryText = trafficSummaryText(item);
  const progress = item.totalBytes && item.totalBytes !== 0 ? clampPercent((item.usedBytes / item.totalBytes) * 100) : undefined;
  return (
    <div className="grid w-full max-w-full min-w-0 gap-1 min-[820px]:w-56">
      {item.planName ? (
        <Typography className="truncate font-medium" color="text.primary" component="span" title={item.planName} variant="caption">
          {item.planName}
        </Typography>
      ) : null}
      {progress !== undefined ? (
        <LinearProgress
          aria-label={summaryText}
          sx={{ height: 4, borderRadius: 2 }}
          value={progress}
          variant="determinate"
        />
      ) : null}
      <Typography className="truncate tabular-nums" color="text.secondary" title={summaryText} variant="caption">
        {summaryText}
      </Typography>
    </div>
  );
}

function trafficSummaryText(item: SubscriptionTrafficItem): string {
  const parts = [
    `↑ ${formatBytes(item.uploadBytes)}`,
    `↓ ${formatBytes(item.downloadBytes)}`,
  ];
  if (item.totalBytes !== undefined) {
    parts.push(`TOT ${formatBytes(item.totalBytes)}`);
  }
  if (item.remainingDays !== undefined) {
    parts.push(formatRemainingDays(item.remainingDays));
  }
  return parts.join(" ");
}

function formatRemainingDays(days: number): string {
  const years = Math.floor(days / 365);
  const remainingDays = days % 365;
  if (years <= 0) {
    return `${days}D`;
  }
  return remainingDays > 0 ? `${years}Y ${remainingDays}D` : `${years}Y`;
}

function formatBytes(value: number): string {
  const sign = value < 0 ? "-" : "";
  let current = Math.abs(value);
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  let unitIndex = 0;
  while (current >= 1024 && unitIndex < units.length - 1) {
    current /= 1024;
    unitIndex += 1;
  }
  const formatted = Number.isInteger(current) ? String(current) : current.toFixed(2).replace(/\.0+$/, "").replace(/(\.\d*[1-9])0+$/, "$1");
  return `${sign}${formatted} ${units[unitIndex]}`;
}

function clampPercent(value: number): number {
  if (!Number.isFinite(value)) {
    return 0;
  }
  return Math.min(100, Math.max(0, value));
}
