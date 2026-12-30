import { Fragment, type ReactNode, useId, useState } from "react";
import MoreVertIcon from "@mui/icons-material/MoreVert";
import ButtonBase from "@mui/material/ButtonBase";
import IconButton from "@mui/material/IconButton";
import ListItem from "@mui/material/ListItem";
import ListItemIcon from "@mui/material/ListItemIcon";
import Menu from "@mui/material/Menu";
import MenuItem from "@mui/material/MenuItem";
import Paper from "@mui/material/Paper";
import SpeedDial from "@mui/material/SpeedDial";
import SpeedDialAction from "@mui/material/SpeedDialAction";
import SpeedDialIcon from "@mui/material/SpeedDialIcon";
import Tooltip from "@mui/material/Tooltip";
import Typography from "@mui/material/Typography";

import { type Translator, useI18n } from "~/shared/i18n/context";

export interface DestinationListAction {
  accessibleLabel?: string;
  disabled?: boolean;
  disabledReason?: string;
  icon?: ReactNode;
  label: string;
  onSelect: () => void;
  tone?: "default" | "danger";
}

export type StatusDotTone = "success" | "warning" | "info" | "error";

const statusDotToneClass: Record<StatusDotTone, string> = {
  error: "bg-error",
  info: "bg-info",
  success: "bg-success",
  warning: "bg-warning",
};

export function StatusDotPill({
  label,
  tone,
}: {
  label: string;
  tone: StatusDotTone;
}) {
  return (
    <span
      className="inline-flex max-w-full items-center gap-1.5 whitespace-nowrap rounded-full border border-divider px-2 py-0.5"
      title={label}
    >
      <span aria-hidden className={`size-2 shrink-0 rounded-full ${statusDotToneClass[tone]}`} />
      <Typography className="truncate" color="text.secondary" component="span" variant="caption">
        {label}
      </Typography>
    </span>
  );
}

export function firstLineSummary(value?: string): string {
  const lines = (value ?? "")
    .split(/\r?\n/u)
    .map((line) => line.replace(/\s+/gu, " ").trim())
    .filter(Boolean);
  if (lines.length === 0) {
    return "";
  }
  const [first] = lines;
  if (lines.length === 1 || first.endsWith("…") || first.endsWith("...")) {
    return first;
  }
  return `${first}…`;
}

export function renderListMeta(parts: ReadonlyArray<string | undefined | false | null>): ReactNode {
  const filtered = parts.filter((part): part is string => Boolean(part));
  if (filtered.length === 0) {
    return undefined;
  }
  if (filtered.length === 1) {
    return <span className="block min-w-0 truncate">{filtered[0]}</span>;
  }
  return (
    <span className="flex min-w-0 items-center gap-3 overflow-hidden">
      {filtered.map((part, index) => (
        <Fragment key={`${index}:${part}`}>
          {index > 0 ? " " : null}
          <span className={index === filtered.length - 1 ? "min-w-0 truncate" : "shrink-0"}>
            {part}
          </span>
        </Fragment>
      ))}
    </span>
  );
}

export function formatListMetaTitle(parts: ReadonlyArray<string | undefined | false | null>): string | undefined {
  const filtered = parts.filter((part): part is string => Boolean(part));
  return filtered.length ? filtered.join("  ") : undefined;
}

export function formatProcessorCount(count: number | undefined, t: Translator): string | undefined {
  if (!count || count <= 0) {
    return undefined;
  }
  return count === 1
    ? t("resourceList.meta.processorOne")
    : t("resourceList.meta.processors", { count });
}

export function formatShortDate(value?: string): string | undefined {
  if (!value) {
    return undefined;
  }
  const timestamp = Date.parse(value);
  if (!Number.isFinite(timestamp)) {
    return undefined;
  }
  const date = new Date(timestamp);
  const year = date.getUTCFullYear();
  const month = String(date.getUTCMonth() + 1).padStart(2, "0");
  const day = String(date.getUTCDate()).padStart(2, "0");
  return `${year}-${month}-${day}`;
}

export function ActionMenu({ actions, buttonSize, label }: { actions: DestinationListAction[]; buttonSize?: "small" | "medium" | "large"; label: string }) {
  const { t } = useI18n();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const menuId = useId();
  if (actions.length === 0) {
    return null;
  }
  return (
    <>
      <Tooltip title={t("actions.more")}>
        <IconButton
          aria-label={label}
          aria-controls={anchor ? menuId : undefined}
          aria-haspopup="menu"
          aria-expanded={anchor ? "true" : undefined}
          size={buttonSize}
          type="button"
          onClick={(event) => setAnchor(event.currentTarget)}
        >
          <MoreVertIcon aria-hidden fontSize={buttonSize === "small" ? "small" : "medium"} />
        </IconButton>
      </Tooltip>
      <Menu
        id={menuId}
        anchorEl={anchor}
        open={Boolean(anchor)}
        slotProps={{ list: { disabledItemsFocusable: true } }}
        onClose={() => setAnchor(null)}
      >
        {actions.map((action) => {
          const key = action.accessibleLabel ?? action.label;
          const item = (
            <MenuItem
              aria-description={action.disabledReason}
              aria-disabled={action.disabled || undefined}
              aria-label={action.accessibleLabel}
              disabled={action.disabled && !action.disabledReason}
              key={key}
              sx={{
                ...(action.tone === "danger" ? { color: "error.main" } : {}),
                ...(action.disabled ? { color: "text.disabled", cursor: "default" } : {}),
              }}
              onClick={(event) => {
                if (action.disabled) {
                  event.preventDefault();
                  return;
                }
                setAnchor(null);
                action.onSelect();
              }}
            >
              {action.icon}
              {action.label}
            </MenuItem>
          );
          return action.disabledReason ? (
            <Tooltip describeChild key={key} placement="left" title={action.disabledReason}>
              {item}
            </Tooltip>
          ) : item;
        })}
      </Menu>
    </>
  );
}

export function DestinationListItem({
  actions,
  actionTitle,
  aside,
  badges,
  details,
  icon,
  meta,
  onPrimaryAction,
  primaryLabel,
  quickActions,
  slug,
  subtitle,
  subtitleTitle,
  title,
  trailingMeta,
}: {
  actions?: DestinationListAction[];
  actionTitle?: string;
  aside?: ReactNode;
  badges?: ReactNode;
  details?: ReactNode;
  icon: ReactNode;
  meta?: ReactNode;
  onPrimaryAction: () => void;
  primaryLabel: string;
  quickActions?: DestinationListAction[];
  slug?: string;
  subtitle?: ReactNode;
  subtitleTitle?: string;
  title: string;
  trailingMeta?: ReactNode;
}) {
  const { t } = useI18n();
  const effectiveActionTitle = actionTitle || title;
  const hasSubtitle = subtitle !== undefined && subtitle !== null && subtitle !== "";
  const hasTrailingControls = Boolean(trailingMeta || quickActions?.length || actions?.length);

  return (
    <ListItem disablePadding className="destination-list-item">
      <Paper
        variant="outlined"
        className="w-full overflow-hidden"
        sx={{
          transition: "background-color 150ms, border-color 150ms",
          "&:hover": { bgcolor: "action.hover" },
        }}
      >
        <div className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center min-[820px]:flex min-[820px]:items-center min-[820px]:gap-3 min-[820px]:pr-2">
          <ButtonBase
            focusRipple
            aria-label={t("resourceList.primaryAction", { action: primaryLabel, title: effectiveActionTitle })}
            className="col-start-1 row-start-1 flex min-h-16 min-w-0 flex-1 items-center self-stretch px-3.5 py-2.5 text-left focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary"
            type="button"
            onClick={onPrimaryAction}
          >
            <ListItemIcon className="mr-3.5 min-w-0 shrink-0">{icon}</ListItemIcon>
            <div className="grid min-w-0 flex-1 gap-1">
              <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                <span className="inline-flex max-w-full min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
                  <Typography className="min-w-0 break-words font-medium" component="h3" variant="subtitle1">
                    {title}
                  </Typography>
                  {slug ? (
                    <Typography
                      className="max-w-full truncate font-mono"
                      color="text.secondary"
                      component="code"
                      variant="caption"
                    >
                      {slug}
                    </Typography>
                  ) : null}
                </span>
                {badges}
              </div>
              {hasSubtitle ? (
                <Typography
                  className="min-w-0 truncate"
                  color="text.secondary"
                  component="div"
                  title={subtitleTitle ?? (typeof subtitle === "string" ? subtitle : undefined)}
                  variant="body2"
                >
                  {subtitle}
                </Typography>
              ) : null}
              {meta ? (
                <div className="flex min-w-0 max-w-full flex-wrap items-center gap-2 overflow-hidden">
                  {meta}
                </div>
              ) : null}
            </div>
          </ButtonBase>
          {aside ? (
            <div className="col-span-full row-start-2 min-w-0 px-3.5 pt-0 pb-3 min-[820px]:max-w-[42%] min-[820px]:shrink min-[820px]:p-0">
              {aside}
            </div>
          ) : null}
          {hasTrailingControls ? (
            <div className="col-start-2 row-start-1 flex shrink-0 items-center gap-1 pr-1.5 min-[820px]:p-0">
              {trailingMeta ? (
                <Typography
                  className="hidden whitespace-nowrap min-[820px]:inline"
                  color="text.disabled"
                  component="span"
                  variant="caption"
                >
                  {trailingMeta}
                </Typography>
              ) : null}
              {quickActions?.length ? (
                <div className="hidden items-center gap-0.5 min-[820px]:flex">
                  {quickActions.map((action) => {
                    const ariaLabel = action.accessibleLabel
                      ?? t("resourceList.primaryAction", { action: action.label, title: effectiveActionTitle });
                    const button = (
                      <IconButton
                        aria-description={action.disabledReason}
                        aria-disabled={action.disabled || undefined}
                        aria-label={ariaLabel}
                        disabled={action.disabled && !action.disabledReason}
                        key={ariaLabel}
                        size="small"
                        sx={{
                          ...(action.tone === "danger" ? { color: "error.main" } : {}),
                          ...(action.disabled ? { color: "text.disabled", cursor: "default" } : {}),
                        }}
                        type="button"
                        onClick={(event) => {
                          if (action.disabled) {
                            event.preventDefault();
                            return;
                          }
                          action.onSelect();
                        }}
                      >
                        {action.icon}
                      </IconButton>
                    );
                    return (
                      <Tooltip
                        describeChild={Boolean(action.disabledReason)}
                        key={ariaLabel}
                        title={action.disabledReason ?? action.label}
                      >
                        {button}
                      </Tooltip>
                    );
                  })}
                </div>
              ) : null}
              <ActionMenu
                actions={actions ?? []}
                label={t("resourceList.moreActions", { title: effectiveActionTitle })}
              />
            </div>
          ) : null}
        </div>
        {details ? <div className="px-3.5 pb-3">{details}</div> : null}
      </Paper>
    </ListItem>
  );
}

export interface CreateSpeedDialAction {
  ariaLabel?: string;
  icon: ReactNode;
  label: string;
  onSelect: () => void;
}

export function CreateSpeedDial({ actions, ariaLabel }: { actions: CreateSpeedDialAction[]; ariaLabel: string }) {
  const [open, setOpen] = useState(false);
  if (actions.length === 0) {
    return null;
  }

  return (
    <SpeedDial
      ariaLabel={ariaLabel}
      className="fixed right-4 bottom-[88px] z-[1050] sm:right-6 md:bottom-6"
      direction="up"
      icon={<SpeedDialIcon />}
      open={open}
      onClose={(_event, reason) => {
        if (reason === "toggle" || reason === "escapeKeyDown") {
          setOpen(false);
        }
      }}
      onOpen={(_event, reason) => {
        if (reason === "toggle") {
          setOpen(true);
        }
      }}
    >
      {open ? actions.map((action) => (
        <SpeedDialAction
          icon={action.icon}
          key={action.label}
          slotProps={{
            fab: { "aria-label": action.ariaLabel ?? action.label },
            tooltip: { title: action.label },
          }}
          onClick={() => {
            setOpen(false);
            action.onSelect();
          }}
        />
      )) : null}
    </SpeedDial>
  );
}
