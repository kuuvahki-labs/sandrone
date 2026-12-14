import { useState } from "react";
import DownloadOutlinedIcon from "@mui/icons-material/DownloadOutlined";
import LinkOutlinedIcon from "@mui/icons-material/LinkOutlined";
import RestoreOutlinedIcon from "@mui/icons-material/RestoreOutlined";
import UploadFileOutlinedIcon from "@mui/icons-material/UploadFileOutlined";
import Alert from "@mui/material/Alert";
import Button from "@mui/material/Button";
import Chip from "@mui/material/Chip";
import Dialog from "@mui/material/Dialog";
import DialogActions from "@mui/material/DialogActions";
import DialogContent from "@mui/material/DialogContent";
import DialogContentText from "@mui/material/DialogContentText";
import DialogTitle from "@mui/material/DialogTitle";
import Divider from "@mui/material/Divider";
import TextField from "@mui/material/TextField";
import Typography from "@mui/material/Typography";

import { useI18n } from "~/shared/i18n/context";

interface DataSettingsSectionProps {
  onCopyBackupLink: () => Promise<string | undefined>;
  onDownloadBackup?: () => Promise<void>;
  onRestoreBackup?: (source: Blob | URL) => Promise<void>;
}

export function DataSettingsSection({
  onCopyBackupLink,
  onDownloadBackup,
  onRestoreBackup,
}: DataSettingsSectionProps) {
  const { t } = useI18n();
  const [selectedBackup, setSelectedBackup] = useState<File | null>(null);
  const [link, setLink] = useState("");
  const [manualCopy, setManualCopy] = useState<string>();
  const [backupOperation, setBackupOperation] = useState<"copy" | "download" | "restore" | null>(null);
  const [confirmRestore, setConfirmRestore] = useState(false);
  const [restoreError, setRestoreError] = useState("");
  const url = link ? URL.parse(link) : null;
  const source = url && ["http:", "https:"].includes(url.protocol) && !url.username && !url.password &&
    !url.search && url.pathname === "/v1/backup/redeem" && url.hash ? url : null;

  async function copyBackupLink() {
    setBackupOperation("copy");
    try {
      setManualCopy(await onCopyBackupLink());
    } finally {
      setBackupOperation(null);
    }
  }

  async function downloadBackup() {
    if (!onDownloadBackup || backupOperation !== null) {
      return;
    }
    setBackupOperation("download");
    try {
      await onDownloadBackup();
    } finally {
      setBackupOperation(null);
    }
  }

  function selectBackup(file: File | undefined) {
    if (!file || backupOperation !== null) {
      return;
    }
    setLink("");
    setSelectedBackup(file);
    setRestoreError("");
    setConfirmRestore(false);
  }

  async function restoreBackup() {
    const backup = selectedBackup ?? source;
    if (!onRestoreBackup || !backup || backupOperation !== null) {
      return;
    }
    setBackupOperation("restore");
    setRestoreError("");
    try {
      await onRestoreBackup(backup);
      setLink("");
      setSelectedBackup(null);
      setConfirmRestore(false);
    } catch (error) {
      setRestoreError(error instanceof Error ? error.message : t("settings.data.restoreFailed"));
    } finally {
      setBackupOperation(null);
    }
  }

  const backupPending = backupOperation !== null;

  return (
    <>
      <article className="grid items-center gap-3 p-5 sm:grid-cols-[9rem_minmax(0,1fr)] sm:gap-6 sm:p-6">
        <Typography component="h2" variant="h6">{t("settings.data.export")}</Typography>
        <div className="grid min-w-0 gap-3">
          <div className="flex flex-wrap gap-3">
            <Button
              disabled={backupPending}
              startIcon={<LinkOutlinedIcon aria-hidden />}
              variant="contained"
              onClick={() => void copyBackupLink()}
            >
              {t("settings.data.copyLink")}
            </Button>
            <Button
              disabled={backupPending || !onDownloadBackup}
              startIcon={<DownloadOutlinedIcon aria-hidden />}
              variant="outlined"
              onClick={() => void downloadBackup()}
            >
              {t(backupOperation === "download" ? "settings.data.downloading" : "settings.data.download")}
            </Button>
          </div>
          {manualCopy ? (
            <TextField
              label={t("settings.data.manualCopy")}
              value={manualCopy}
              size="small"
              slotProps={{ input: { readOnly: true } }}
              onFocus={(event) => event.target.select()}
            />
          ) : null}
        </div>
      </article>
      <Divider />
      <article className="grid items-center gap-3 p-5 sm:grid-cols-[9rem_minmax(0,1fr)] sm:gap-6 sm:p-6">
        <Typography component="h2" variant="h6">{t("settings.data.restore")}</Typography>
        <div className="flex min-w-0 flex-wrap items-center gap-3">
          {selectedBackup ? (
            <Chip
              className="max-w-full"
              label={selectedBackup.name}
              disabled={backupPending}
              onDelete={() => setSelectedBackup(null)}
            />
          ) : (
            <TextField
              className="w-full sm:max-w-md sm:flex-1"
              disabled={backupPending}
              label={t("settings.data.link")}
              size="small"
              autoComplete="off"
              value={link}
              error={!!link && !source}
              helperText={link && !source ? t("settings.data.invalidLink") : undefined}
              onChange={(event) => setLink(event.target.value.trim())}
            />
          )}
          {!link && !selectedBackup ? (
            <Typography color="text.secondary" variant="body2">{t("settings.data.or")}</Typography>
          ) : null}
          <Button
            component="label"
            disabled={backupPending}
            startIcon={<UploadFileOutlinedIcon aria-hidden />}
            variant="outlined"
            sx={{ display: link || selectedBackup ? "none" : "inline-flex" }}
          >
            {t("settings.data.select")}
            <input
              accept=".zip,application/zip"
              aria-label={t("settings.data.selectFile")}
              className="sr-only"
              disabled={backupPending}
              type="file"
              onChange={(event) => {
                selectBackup(event.currentTarget.files?.[0]);
                event.currentTarget.value = "";
              }}
            />
          </Button>
          {selectedBackup || link ? (
            <Button
              disabled={backupPending || !(selectedBackup || source) || !onRestoreBackup}
              startIcon={<RestoreOutlinedIcon aria-hidden />}
              variant="contained"
              onClick={() => {
                setRestoreError("");
                setConfirmRestore(true);
              }}
            >
              {t("settings.data.confirmAction")}
            </Button>
          ) : null}
        </div>
      </article>
      <Dialog
        open={confirmRestore}
        aria-labelledby="restore-backup-title"
        onClose={() => {
          if (backupOperation !== "restore") {
            setConfirmRestore(false);
          }
        }}
      >
        <DialogTitle className="break-words" id="restore-backup-title">
          {source ? t("settings.data.confirmSource", { origin: source.origin }) : t("settings.data.confirmTitle")}
        </DialogTitle>
        <DialogContent>
          <DialogContentText>{t("settings.data.confirmBody")}</DialogContentText>
          {restoreError ? <Alert className="mt-3" severity="error">{restoreError}</Alert> : null}
        </DialogContent>
        <DialogActions>
          <Button disabled={backupOperation === "restore"} type="button" onClick={() => setConfirmRestore(false)}>
            {t("actions.cancel")}
          </Button>
          <Button
            color="error"
            disabled={backupOperation === "restore"}
            type="button"
            variant="contained"
            onClick={() => void restoreBackup()}
          >
            {t(backupOperation === "restore" ? "settings.data.restoring" : "settings.data.confirmAction")}
          </Button>
        </DialogActions>
      </Dialog>
    </>
  );
}
