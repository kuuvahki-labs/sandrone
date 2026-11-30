import { useState } from "react";

import { LoadingScreen } from "~/core/components/loading-screen";
import { useSandrone } from "~/core/provider/context";
import { ConvertLinkDialog } from "~/features/shares/components/convert-link-dialog";
import { createShareActions } from "~/features/shares/data/create-share-actions";
import { useSharesResource } from "~/features/shares/data/use-shares-resource";
import { shareFromResponse } from "~/features/shares/model/codec";
import { SharesPage } from "~/features/shares/pages/shares-page";
import { useI18n } from "~/shared/i18n/context";

export default function SharesRoute() {
  const app = useSandrone();
  const { t } = useI18n();
  const [convertLinkOpen, setConvertLinkOpen] = useState(false);
  const shares = useSharesResource({
    client: app.client,
    publicBaseUrl: app.publicBaseUrl,
    showNotice: app.showNotice,
    t,
  });
  const shareActions = createShareActions({
    client: app.client,
    publicBaseUrl: app.publicBaseUrl,
    showNotice: app.showNotice,
    t,
  });

  if (shares.loading && !shares.loaded) return <LoadingScreen />;

  return (
    <>
      <SharesPage
        items={shares.items}
        editor={{
          load: async (id) => {
            const item = shareFromResponse(await app.client.getShare(id), app.publicBaseUrl);
            shares.updateItems((items) => items.map((current) => current.id === id ? item : current));
            return item;
          },
          save: async (id, update) => {
            const updated = shareFromResponse(await app.client.updateShare(id, update), app.publicBaseUrl);
            shares.updateItems((items) => items.map((item) => item.id === id ? updated : item));
            return updated;
          },
        }}
        loaded={shares.loaded}
        onCopy={shareActions.copyShare}
        onCopyUrl={shareActions.copyShareUrl}
        onDelete={(item) => app.requestDelete({ kind: "shares", name: item.id, label: t("shares.resourceLabel"), onDeleted: shares.reload })}
        onGenerateConvertLink={() => setConvertLinkOpen(true)}
      />
      {convertLinkOpen ? (
        <ConvertLinkDialog
          client={app.client}
          publicBaseUrl={app.publicBaseUrl}
          onClose={() => setConvertLinkOpen(false)}
          onCopyUrl={shareActions.copyShareUrl}
        />
      ) : null}
    </>
  );
}
