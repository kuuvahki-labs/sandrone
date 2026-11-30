import { type SyntheticEvent, useRef, useState } from "react";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import DialogActions from "@mui/material/DialogActions";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";

import type { CopyShareResult } from "~/features/shares/data/create-share-actions";
import type { ShareItem, ShareTarget } from "~/features/shares/model/types";
import { useI18n } from "~/shared/i18n/context";
import { AppDialog } from "~/shared/ui/dialogs";
import { QrCodePanel } from "~/shared/ui/qr-code";
import { hasSelectionWithin, selectContents } from "~/shared/ui/text-transfer";

import { ShareFields } from "./share-fields";
import { ShareLinkOptions } from "./share-link-options";
import { useShareDialogAction } from "./use-share-dialog-action";

interface ShareDialogProps {
  target: ShareTarget;
  onClose: () => void;
  onCopy: (item: ShareItem) => Promise<CopyShareResult>;
  onSubmit: (form: FormData) => Promise<ShareItem | null>;
  onToggle: (id: string, key: string, enabled: boolean) => Promise<Pick<ShareItem, "args" | "updatedAt">>;
}

export function ShareDialog({ target, onClose, onCopy, onSubmit, onToggle }: ShareDialogProps) {
  const { t } = useI18n();
  const { busy: submitting, error, run } = useShareDialogAction();
  const [result, setResult] = useState<ShareItem | null>(null);
  const publicUrlElement = useRef<HTMLElement | null>(null);

  async function handleSubmit(event: SyntheticEvent<HTMLFormElement, SubmitEvent>) {
    event.preventDefault();
    await run(async () => {
      const created = await onSubmit(new FormData(event.currentTarget));
      if (created) setResult(created);
    });
  }

  if (result) {
    return (
      <AppDialog disableClose={submitting} title={t("messages.shareCreated")} onClose={onClose}>
        <ShareLinkOptions args={result.args} disabled={submitting} onChange={(key, enabled) => {
          void run(async () => {
            const settings = await onToggle(result.id, key, enabled);
            setResult({ ...result, ...settings });
          });
        }} />
        {error && <Alert severity="error">{error}</Alert>}
        <Typography
          className="block cursor-text break-words select-text"
          component="code"
          ref={publicUrlElement}
          onClick={(event) => {
            if (!hasSelectionWithin(event.currentTarget)) {
              selectContents(event.currentTarget);
            }
          }}
        >
          {result.publicUrl}
        </Typography>
        <div className="mt-5 grid gap-3">
          <QrCodePanel label={t("shares.qrcode.label", { name: result.title })} value={result.publicUrl} />
        </div>
        <DialogActions className="px-0 pb-0">
          <Button disabled={submitting} type="button" onClick={onClose}>{t("share.result.done")}</Button>
          <Button type="button" variant="contained" onClick={async () => {
            if (!(await onCopy(result)).copied) selectContents(publicUrlElement.current);
          }}>
            {t("shares.actions.copy")}
          </Button>
        </DialogActions>
      </AppDialog>
    );
  }

  return (
    <AppDialog disableClose={submitting} title={t("share.create.title")} onClose={onClose}>
      <Stack component="form" spacing={2} onSubmit={(event) => { void handleSubmit(event); }}>
        <ShareFields target={target} disabled={submitting} />
        {error ? (
          <Alert severity="error">{error}</Alert>
        ) : null}
        <DialogActions className="px-0 pb-0">
          <Button disabled={submitting} type="button" onClick={onClose}>{t("actions.cancel")}</Button>
          <Button aria-label={t("share.create.save")} disabled={submitting} type="submit" variant="contained">
            {submitting ? t("share.create.saving") : t("actions.save")}
          </Button>
        </DialogActions>
      </Stack>
    </AppDialog>
  );
}
