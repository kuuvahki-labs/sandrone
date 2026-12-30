import CloudDownloadOutlinedIcon from "@mui/icons-material/CloudDownloadOutlined";
import CloudOutlinedIcon from "@mui/icons-material/CloudOutlined";
import DescriptionOutlinedIcon from "@mui/icons-material/DescriptionOutlined";
import DnsOutlinedIcon from "@mui/icons-material/DnsOutlined";
import LinkIcon from "@mui/icons-material/Link";
import RocketLaunchOutlinedIcon from "@mui/icons-material/RocketLaunchOutlined";
import SvgIcon, { type SvgIconProps } from "@mui/material/SvgIcon";

import { ClientLogoIcon } from "./client-logo-icon";

export function CollectionMergeIcon(props: SvgIconProps) {
  return (
    <SvgIcon {...props} viewBox="0 0 24 24">
      <circle cx="5.5" cy="6.5" fill="none" r="2.2" stroke="currentColor" strokeWidth="1.9" />
      <circle cx="5.5" cy="17.5" fill="none" r="2.2" stroke="currentColor" strokeWidth="1.9" />
      <circle cx="18.5" cy="12" fill="none" r="2.3" stroke="currentColor" strokeWidth="1.9" />
      <path
        d="M7.7 6.5c4.3 0 4.3 5.5 8.5 5.5M7.7 17.5c4.3 0 4.3-5.5 8.5-5.5"
        fill="none"
        stroke="currentColor"
        strokeLinecap="round"
        strokeLinejoin="round"
        strokeWidth="1.9"
      />
    </SvgIcon>
  );
}

export function JavaScriptBadgeIcon(props: SvgIconProps) {
  return (
    <SvgIcon {...props} viewBox="0 0 24 24">
      <rect fill="none" height="19" rx="4.2" stroke="currentColor" strokeWidth="1.75" width="19" x="2.5" y="2.5" />
      <path
        d="M11.6 15.8c0 1.38-.8 2.02-1.98 2.02-1.05 0-1.67-.54-1.98-1.2l1.08-.65c.2.38.4.69.85.69.43 0 .71-.17.71-.84v-4.55h1.32v4.53zm3.22 2.02c-1.23 0-2.03-.59-2.42-1.36l1.08-.62c.28.46.66.8 1.31.8.55 0 .9-.27.9-.66 0-.45-.36-.62-.98-.89l-.34-.15c-.97-.41-1.62-.94-1.62-2.04 0-1.01.77-1.79 1.98-1.79.86 0 1.48.3 1.92 1.08l-1.05.68c-.23-.42-.48-.59-.87-.59-.39 0-.64.25-.64.59 0 .41.25.57.83.82l.34.15c1.15.49 1.8 1 1.8 2.13 0 1.22-.96 1.85-2.24 1.85z"
        fill="currentColor"
      />
    </SvgIcon>
  );
}

export function ResourceName({
  slug,
  title,
  truncate = false,
}: {
  slug?: string;
  title: string;
  truncate?: boolean;
}) {
  return (
    <span className="inline-flex max-w-full min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
      <span className={truncate ? "min-w-0 truncate" : "min-w-0 break-words [overflow-wrap:anywhere]"}>
        {title}
      </span>
      {slug ? (
        <code className="max-w-full truncate font-mono text-xs font-normal text-text-secondary">
          {slug}
        </code>
      ) : null}
    </span>
  );
}

export function SubscriptionKindIcon({
  fontSize = "small",
  kind,
}: {
  fontSize?: "small" | "medium";
  kind?: string;
}) {
  switch (kind) {
    case "collection":
      return <CollectionMergeIcon aria-hidden className="shrink-0" color="primary" fontSize={fontSize} />;
    case "local":
      return <DnsOutlinedIcon aria-hidden className="shrink-0" color="action" fontSize={fontSize} />;
    default:
      return <CloudDownloadOutlinedIcon aria-hidden className="shrink-0" color="action" fontSize={fontSize} />;
  }
}

export function ResourceKindIcon({
  fontSize = "small",
  kind,
  resourceType,
}: {
  fontSize?: "small" | "medium";
  kind: "file" | "subscription";
  resourceType?: string;
}) {
  if (kind === "subscription") {
    return <SubscriptionKindIcon fontSize={fontSize} kind={resourceType} />;
  }
  const logoSize = fontSize === "small" ? 20 : 24;
  switch (resourceType) {
    case "mihomo":
      return <ClientLogoIcon client="mihomo" size={logoSize} />;
    case "sing-box":
      return <ClientLogoIcon client="sing-box" size={logoSize} />;
    case "shadowrocket":
      return <RocketLaunchOutlinedIcon aria-hidden className="shrink-0" color="action" fontSize={fontSize} />;
    case "script":
      return <JavaScriptBadgeIcon aria-hidden className="shrink-0" color="action" fontSize={fontSize} />;
    case "remote":
      return <CloudOutlinedIcon aria-hidden className="shrink-0" color="action" fontSize={fontSize} />;
    default:
      return <DescriptionOutlinedIcon aria-hidden className="shrink-0" color="action" fontSize={fontSize} />;
  }
}

export function ShareTargetIcon({
  active,
  targetFormat,
  targetKind,
  targetType,
}: {
  active: boolean;
  targetFormat?: string;
  targetKind?: "file" | "subscription";
  targetType?: string;
}) {
  const { icon, variant } = resolveShareBaseIcon({ targetFormat, targetKind, targetType });
  return (
    <span
      aria-hidden
      className={`relative inline-flex size-6 items-center justify-center ${active ? "" : "opacity-70"}`.trim()}
      data-share-icon={variant}
    >
      {icon}
      <span
        className="absolute -right-1 -bottom-[3px] flex size-3.5 items-center justify-center rounded-full bg-background-paper"
        style={{
          boxShadow: "0 0 0 1.5px var(--mui-palette-background-paper)",
          color: active ? "var(--mui-palette-primary-main)" : "var(--mui-palette-text-disabled)",
        }}
      >
        <LinkIcon aria-hidden sx={{ fontSize: 11, transform: "rotate(-45deg)" }} />
      </span>
    </span>
  );
}

function resolveShareBaseIcon({
  targetFormat,
  targetKind,
  targetType,
}: {
  targetFormat?: string;
  targetKind?: "file" | "subscription";
  targetType?: string;
}) {
  if (targetKind === "subscription") {
    if (targetFormat === "mihomo-proxies") {
      return { icon: <ClientLogoIcon client="mihomo" size={22} />, variant: "mihomo" };
    }
    if (targetFormat === "sing-box-outbounds") {
      return { icon: <ClientLogoIcon client="sing-box" size={22} />, variant: "sing-box" };
    }
    if (targetFormat === "shadowrocket-proxies") {
      return { icon: <RocketLaunchOutlinedIcon aria-hidden color="action" sx={{ fontSize: 22 }} />, variant: "shadowrocket" };
    }
    if (targetType === "collection") {
      return { icon: <CollectionMergeIcon aria-hidden color="primary" sx={{ fontSize: 22 }} />, variant: "collection" };
    }
    if (targetType === "local") {
      return { icon: <DnsOutlinedIcon aria-hidden color="action" sx={{ fontSize: 22 }} />, variant: "local" };
    }
    return { icon: <CloudDownloadOutlinedIcon aria-hidden color="action" sx={{ fontSize: 22 }} />, variant: "remote-subscription" };
  }

  if (targetType === "sing-box") {
    return { icon: <ClientLogoIcon client="sing-box" size={22} />, variant: "sing-box" };
  }
  if (targetType === "mihomo") {
    return { icon: <ClientLogoIcon client="mihomo" size={22} />, variant: "mihomo" };
  }
  if (targetType === "shadowrocket") {
    return { icon: <RocketLaunchOutlinedIcon aria-hidden color="action" sx={{ fontSize: 22 }} />, variant: "shadowrocket" };
  }
  if (targetType === "script") {
    return { icon: <JavaScriptBadgeIcon aria-hidden color="action" sx={{ fontSize: 22 }} />, variant: "script" };
  }
  if (targetType === "remote") {
    return { icon: <CloudOutlinedIcon aria-hidden color="action" sx={{ fontSize: 22 }} />, variant: "remote-file" };
  }
  return { icon: <DescriptionOutlinedIcon aria-hidden color="action" sx={{ fontSize: 22 }} />, variant: "static-file" };
}
