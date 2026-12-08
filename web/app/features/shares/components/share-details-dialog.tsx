import { type SyntheticEvent, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import DialogActions from "@mui/material/DialogActions";
import LinearProgress from "@mui/material/LinearProgress";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";

import type { CopyShareResult } from "~/features/shares/data/create-share-actions";
import { datetimeLocalValue } from "~/features/shares/model/share-datetime";
import type { ShareItem } from "~/features/shares/model/types";
import type { ShareUpdateRequest } from "~/shared/api/client";
import { useI18n } from "~/shared/i18n/context";
import { decodeParameters, type Parameter } from "~/shared/parameters/model";
import { AppDialog } from "~/shared/ui/dialogs";
import { QrCodePanel } from "~/shared/ui/qr-code";
import { hasSelectionWithin, selectContents } from "~/shared/ui/text-transfer";

import { ShareFields } from "./share-fields";
import { useShareDialogAction } from "./use-share-dialog-action";

export interface ShareEditor {
  load: (id: string) => Promise<ShareItem>;
  save: (id: string, update: ShareUpdateRequest) => Promise<ShareItem>;
}

export function ShareDetailsDialog({ item, editor, onClose, onCopy }: {
  item: ShareItem;
  editor?: ShareEditor;
  onClose: () => void;
  onCopy: (item: ShareItem) => Promise<CopyShareResult>;
}) {
  const { t } = useI18n();
  const publicUrlElement = useRef<HTMLElement | null>(null);
  const [original, setOriginal] = useState<ShareItem | null>(null);
  const { busy, error, run } = useShareDialogAction();
  const current = original ?? item;

  async function editShare() {
    if (!editor) return;
    await run(async () => { setOriginal(await editor.load(item.id)); });
  }

  async function saveShare(event: SyntheticEvent<HTMLFormElement, SubmitEvent>) {
    event.preventDefault();
    if (!editor || !original) return;
    const form = new FormData(event.currentTarget);
    await run(async () => {
      const update: ShareUpdateRequest = {
        name: String(form.get("name")).trim(),
        target_format: original.targetKind === "subscription" ? String(form.get("target_format")) : "",
        age_recipient: String(form.get("age_recipient")).trim(),
        args: decodeParameters(JSON.parse(String(form.get("args"))), "string") as Parameter<string>[],
      };
      for (const [field, previous] of [["valid_from", original.validFrom], ["valid_until", original.validUntil]] as const) {
        const value = String(form.get(field));
        // Preserve timestamp precision when the minute-based field is unchanged.
        if (value !== (previous ? datetimeLocalValue(new Date(previous)) : "")) {
          update[field] = value ? new Date(value).toISOString() : "";
        }
      }
      setOriginal(await editor.save(item.id, update));
    });
  }

  async function copyLink() {
    if (!(await onCopy(current)).copied) selectContents(publicUrlElement.current);
  }

  return (
    <AppDialog disableClose={busy} title={t("shares.details.title")} onClose={onClose}>
      <Stack component="form" spacing={2} onSubmit={(event) => { void saveShare(event); }}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Typography className="min-w-0 break-all" component="code" variant="body2" aria-label={t("shares.details.id")}>{current.id}</Typography>
          <Chip label={t(`shares.status.${current.status}`)} color={current.status === "valid" ? "success" : current.status === "expired" ? "error" : "warning"} size="small" variant="outlined" />
        </div>
        {busy && !original && <LinearProgress />}
        {error && <Alert severity="error">{error}</Alert>}
        <ShareFields
          key={original ? "edit" : item.updatedAt}
          target={{ kind: current.targetKind!, name: current.targetName }}
          initial={current}
          disabled={busy || !original}
        />
        <Typography
          className="block cursor-text break-words select-text"
          component="code"
          ref={publicUrlElement}
          variant="body2"
          aria-label={t("shares.details.publicUrl")}
          onClick={(event) => {
            if (!hasSelectionWithin(event.currentTarget)) selectContents(event.currentTarget);
          }}
        >
          {current.publicUrl}
        </Typography>
        <QrCodePanel label={t("shares.qrcode.label", { name: current.title })} value={current.publicUrl} />
        <DialogActions className="px-0 pb-0">
          <Button disabled={busy} type="button" onClick={onClose}>{t(original ? "actions.cancel" : "actions.close")}</Button>
          <Button disabled={busy} type="button" onClick={() => { void copyLink(); }}>{t("shares.actions.copy")}</Button>
          {original ? (
            <Button disabled={busy} type="submit" variant="contained">{t("actions.save")}</Button>
          ) : editor && (
            <Button disabled={busy} type="button" variant="contained" onClick={() => { void editShare(); }}>{t("actions.edit")}</Button>
          )}
        </DialogActions>
      </Stack>
    </AppDialog>
  );
}
