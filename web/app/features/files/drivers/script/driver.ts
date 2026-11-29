import type { FileDriverDefinition } from "~/features/files/drivers/core/file-driver";
import { staticFileDriverDefinition } from "~/features/files/drivers/static/driver";

export const scriptFileDriverDefinition: FileDriverDefinition = {
  ...staticFileDriverDefinition,
  kind: "script",
  presentation: { labelKey: "files.kind.script", icon: "script" },
  createPresets: [],
  source: { ...staticFileDriverDefinition.source, syntax: "javascript", remoteURLPlaceholder: "https://example.com/script.js" },
};
