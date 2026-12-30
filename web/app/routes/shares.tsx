import { useMemo, useState } from "react";

import { LoadingScreen } from "~/core/components/loading-screen";
import { useSandrone } from "~/core/provider/context";
import { filesFromResourceList } from "~/features/files/model/codec";
import { ConvertLinkDialog } from "~/features/shares/components/convert-link-dialog";
import { createShareActions } from "~/features/shares/data/create-share-actions";
import { useSharesResource } from "~/features/shares/data/use-shares-resource";
import { shareFromResponse } from "~/features/shares/model/codec";
import type { ShareItem } from "~/features/shares/model/types";
import { SharesPage } from "~/features/shares/pages/shares-page";
import { subscriptionsFromResourceList } from "~/features/subscriptions/model/codec";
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
  const enrichedItems = useMemo(
    () => enrichSharesFromResourceCache(
      shares.items,
      app.client.cachedResourceList?.("files")?.value,
      app.client.cachedResourceList?.("subscriptions")?.value,
    ),
    [app.client, shares.items],
  );

  if (shares.loading && !shares.loaded) return <LoadingScreen />;

  return (
    <>
      <SharesPage
        items={enrichedItems}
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

function enrichSharesFromResourceCache(
  items: ShareItem[],
  cachedFiles: unknown,
  cachedSubscriptions: unknown,
): ShareItem[] {
  if (!items.some((item) => !item.targetType) || (!cachedFiles && !cachedSubscriptions)) {
    return items;
  }
  const fileTypes = cachedFiles
    ? new Map(
      filesFromResourceList(cachedFiles).map((file) => [
        file.name,
        (!file.kind || file.kind === "static") && file.sourceType === "remote" ? "remote" : file.kind || "static",
      ]),
    )
    : undefined;
  const subscriptionTypes = cachedSubscriptions
    ? new Map(subscriptionsFromResourceList(cachedSubscriptions).map((sub) => [sub.name, sub.kind]))
    : undefined;
  return items.map((item) => {
    if (item.targetType) {
      return item;
    }
    const targetType = item.targetKind === "file"
      ? fileTypes?.get(item.targetName)
      : item.targetKind === "subscription"
        ? subscriptionTypes?.get(item.targetName)
        : undefined;
    return targetType ? { ...item, targetType } : item;
  });
}
