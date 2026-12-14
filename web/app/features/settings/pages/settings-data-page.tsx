import Card from "@mui/material/Card";
import Divider from "@mui/material/Divider";

import { CacheSettingsSection } from "~/features/settings/sections/cache-settings-section";
import { DataSettingsSection } from "~/features/settings/sections/data-settings-section";
import { useI18n } from "~/shared/i18n/context";
import { PageHeader } from "~/shared/ui/page";

interface SettingsDataPageProps {
  cacheClearing: boolean;
  onBack: () => void;
  onClearCache: () => Promise<void>;
  onCopyBackupLink: () => Promise<string | undefined>;
  onDownloadBackup: () => Promise<void>;
  onRestoreBackup: (source: Blob | URL) => Promise<void>;
}

export function SettingsDataPage({
  cacheClearing,
  onBack,
  onClearCache,
  onCopyBackupLink,
  onDownloadBackup,
  onRestoreBackup,
}: SettingsDataPageProps) {
  const { t } = useI18n();

  return (
    <section className="grid gap-6">
      <PageHeader
        backAction={{ label: t("actions.back"), onSelect: onBack }}
        label=""
        title={t("settings.data.title")}
      />
      <Card variant="outlined">
        <DataSettingsSection
          onCopyBackupLink={onCopyBackupLink}
          onDownloadBackup={onDownloadBackup}
          onRestoreBackup={onRestoreBackup}
        />
        <Divider />
        <CacheSettingsSection clearing={cacheClearing} onClear={onClearCache} />
      </Card>
    </section>
  );
}
