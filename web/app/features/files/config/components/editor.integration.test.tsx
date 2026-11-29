import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { ConfigNodePreviewInput } from "~/features/files/config/model/node-source";
import { requireFileDriver } from "~/features/files/drivers/registry";
import { requireFileDriverUI } from "~/features/files/editor/file-driver-ui-registry";
import type {
  FileConfigDraft,
  FileDetail,
  FileItem,
  RuleSetCatalogResult,
} from "~/features/files/model/types";
import { FileEditPage } from "~/features/files/pages/file-edit-page";
import { parametersFromValues } from "~/shared/parameters/model";
import type { ResourceOption } from "~/shared/resources/types";

import { FileConfigEditor } from "./editor";

const subscriptions: ResourceOption[] = [
  { name: "provider", title: "provider" },
];

const item: FileItem = {
  name: "default.yaml",
  title: "default.yaml",
  kind: "mihomo",
};

const minimalConfig: FileConfigDraft = {
  subscriptions: ["provider"],
  group_preset: "minimal",
  ruleset_preset: "default",
  groups: [{
    name: "Proxy",
    type: "select",
    proxies: ["$nodes", "DIRECT"],
  }],
  rule_sets: [{
    name: "private",
    type: "inline",
    behavior: "classical",
    payload: ["DOMAIN-SUFFIX,local"],
  }],
  rules: ["RULE-SET,private,DIRECT", "MATCH,Proxy"],
};

const minimalDetail: FileDetail = {
  name: "default.yaml",
  kind: "mihomo",
  source: {},
  processors: [],
  config: {
    subscriptions: minimalConfig.subscriptions,
    settingsPresent: true,
    settings: {
      groups: minimalConfig.groups,
      rule_sets: minimalConfig.rule_sets,
      rules: minimalConfig.rules,
    },
  },
  rawSpec: { name: "default.yaml", kind: "mihomo" },
};

afterEach(() => {
  localStorage.removeItem("sandrone.locale");
  vi.restoreAllMocks();
});

describe("config file workbench integration", { timeout: 20_000 }, () => {
  it("shows why a new sing-box file cannot be saved before choosing a subscription", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const onValidityChange = vi.fn();
    renderEditor({
      adapter: structuredAdapter("sing-box"),
      defaultValue: undefined,
      loadSubscriptionPreview: vi.fn().mockResolvedValue(
        subscriptionPreview("provider", ["HK Node"]),
      ),
      mode: "create",
      onValidityChange,
    });

    expect(screen.getByRole("alert")).toHaveTextContent(
      "Select a subscription before saving a new sing-box file.",
    );
    await waitFor(() => {
      expect(onValidityChange).toHaveBeenLastCalledWith(false);
    });

    await user.click(screen.getByRole("combobox", { name: "Subscription" }));
    await user.click(await screen.findByRole("option", { name: "provider" }));
    expect(await screen.findByText("Loaded 1 nodes")).toBeInTheDocument();
    expect(screen.queryByText(
      "Select a subscription before saving a new sing-box file.",
    )).not.toBeInTheDocument();
    await waitFor(() => {
      expect(onValidityChange).toHaveBeenLastCalledWith(true);
    });
  });

  it("projects subscription preview nodes into a nested editor", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    renderEditor({
      loadSubscriptionPreview: vi.fn().mockResolvedValue(
        subscriptionPreview("provider", ["HK Node"]),
      ),
    });

    const template = screen.getByRole("group", {
      name: "Configuration template",
    });
    const baseContent = screen.getByRole("group", { name: "Base configuration content" });
    const nodeSource = screen.getByRole("group", { name: "Node source" });
    expect(screen.getByRole("heading", { name: "Configuration content" }))
      .toBeInTheDocument();
    expect(nodeSource.compareDocumentPosition(template))
      .toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(baseContent.compareDocumentPosition(template))
      .toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(await screen.findByText("Loaded 1 nodes")).toBeInTheDocument();

    await user.click(screen.getByRole("button", {
      name: "Expand proxy group Proxy",
    }));
    await user.click(screen.getByRole("combobox", { name: "Members 1" }));
    expect(await screen.findByRole("option", { name: /HK Node.*ss/ }))
      .toBeInTheDocument();
  });

  it("offers generated adaptive groups to proxy members and rule policies", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    renderEditor({
      defaultValue: {
        ...minimalConfig,
        groups: [
          ...(minimalConfig.groups ?? []),
          { name: "Custom", type: "select", proxies: ["DIRECT"] },
        ],
      },
      loadSubscriptionPreview: vi.fn().mockResolvedValue(
        subscriptionPreview("provider", ["HK-01"]),
      ),
    });

    expect(await screen.findByText("Loaded 1 nodes")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Generate adaptive groups" }));
    expect(screen.getByRole("button", { name: "Expand proxy group Hong Kong" }))
      .toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Expand proxy group Custom" }));
    await user.click(screen.getByRole("combobox", { name: "Members 1" }));
    const memberOption = await screen.findByRole("option", { name: /Hong Kong.*Proxy group/ });
    expect(memberOption).not.toHaveTextContent(/ss|node-1\.example:8388/);
    await user.keyboard("{Escape}");

    await user.click(screen.getByRole("button", { name: "Expand rule 1" }));
    const rule = screen.getByRole("group", { name: "Rule 1" });
    await user.click(within(rule).getByRole("combobox", { name: "Policy" }));
    const policyOption = await screen.findByRole("option", { name: /Hong Kong.*Proxy group/ });
    expect(policyOption).not.toHaveTextContent(/ss|node-1\.example:8388/);
  });

  it("collapses configuration collections with more than ten entries by default", () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const adapter = structuredAdapter("shadowrocket");

    renderEditor({
      adapter,
      defaultValue: adapter.templates.create("full"),
    });

    for (const section of ["Proxy groups", "Rule sets", "Rules"]) {
      expect(screen.getByRole("button", { name: section }))
        .toHaveAttribute("aria-expanded", "false");
    }
  });

  it("restores catalog state after a template round trip and reports adaptive changes", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const entry = {
      name: "geosite-cn",
      ruleKind: "domain",
      url: "https://raw.githubusercontent.com/example/catalog/main/geosite-cn.mrs",
    } as const;
    const catalog: RuleSetCatalogResult = { items: [entry] };
    const adapter = structuredAdapter("mihomo");
    const options = adapter.adaptive.defaultOptions();
    const generation = adapter.adaptive.generate(
      ["HK-01", "香港-02"],
      options,
    );
    const startingDraft = {
      ...adapter.adaptive.merge(minimalConfig, generation).config,
    };
    const onDirty = vi.fn();
    renderEditor({
      adapter,
      defaultValue: startingDraft,
      loadRuleSetCatalog: vi.fn().mockResolvedValue(catalog),
      onDirty,
    });

    await user.click(screen.getByRole("button", { name: "Add from catalog" }));
    const catalogDialog = await screen.findByRole("dialog", {
      name: "Rule set catalog",
    });
    await user.click(within(catalogDialog).getByRole("button", {
      name: "Add rule set “geosite-cn”",
    }));

    await waitFor(() => {
      expect(screen.queryByRole("dialog", { name: "Rule set catalog" }))
        .not.toBeInTheDocument();
    });
    expect(currentConfig().rule_sets).toContainEqual({
      name: "geosite-cn",
      type: "http",
      behavior: "domain",
      format: "mrs",
      interval: 86400,
      url: entry.url,
    });

    const startingGroups = structuredClone(currentConfig().groups);
    const startingRuleSets = structuredClone(currentConfig().rule_sets);
    await user.click(screen.getByRole("radio", { name: "Standard" }));
    const templateDialog = screen.getByRole("dialog", {
      name: "Replace current configuration?",
    });
    await user.click(within(templateDialog).getByRole("button", {
      name: "Replace current configuration",
    }));
    expect(screen.queryByRole("button", {
      name: "Expand proxy group Hong Kong",
    })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Undo" }));
    expect(currentConfig().groups).toEqual(startingGroups);
    expect(currentConfig().rule_sets).toEqual(startingRuleSets);

    onDirty.mockClear();
    await user.click(screen.getByRole("combobox", {
      name: "Proxy group type",
    }));
    await user.click(await screen.findByRole("option", {
      name: "load-balance",
    }));

    expect(onDirty).not.toHaveBeenCalled();
    expect(currentConfig().groups).toEqual(startingGroups);
  });

  it("updates hidden output and validity after a structured edit", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const onValidityChange = vi.fn();
    renderEditor({
      adapter: structuredAdapter("shadowrocket"),
      defaultValue: {
        groups: [{ name: "Proxy", type: "select", proxies: ["DIRECT"] }],
        rule_sets: [],
        rules: ["DOMAIN,example.com,Proxy"],
      },
      onValidityChange,
    });

    await waitFor(() => {
      expect(onValidityChange).toHaveBeenLastCalledWith(true);
    });
    const rulesSection = screen.getByRole("button", { name: "Rules" });
    expect(rulesSection).toHaveAttribute("aria-expanded", "true");

    await user.click(screen.getByRole("button", { name: "Expand rule 1" }));
    const rule = screen.getByRole("group", { name: "Rule 1" });
    fireEvent.change(within(rule).getByRole("textbox", {
      name: "Match value",
    }), {
      target: { value: "example.com,DIRECT" },
    });

    await waitFor(() => {
      expect(onValidityChange).toHaveBeenLastCalledWith(false);
    });
    expect(currentConfig().rules).toEqual([]);
  });

  it("keeps an invalid persisted file shareable at the edit-page boundary", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    render(
      <FileEditPage
        detail={{
          ...minimalDetail,
          config: {
            ...minimalDetail.config!,
            subscriptions: ["provider", "legacy-provider"],
          },
        }}
        item={item}
        onBack={vi.fn()}
        onPreview={vi.fn()}
        onSave={vi.fn()}
        onShare={vi.fn()}
        subscriptions={subscriptions}
      />,
    );

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Save file" })).toBeDisabled();
    });
    const share = screen.getByRole("button", { name: "Share file" });
    expect(share).toBeEnabled();
    expect(share).toHaveTextContent(/^Share$/);
  });

  it("updates file edit sharing across source and processor changes with a successful save", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const onSave = vi.fn(async () => undefined);
    render(
      <FileEditPage
        detail={{
          ...minimalDetail,
          source: {
            type: "remote",
            remote: { url: "https://example.com/base.yaml" },
          },
          processors: [
            {
              name: "Inline script",
              type: "script",
              stage: "file",
              params: parametersFromValues({
                source: {
                  type: "inline",
                  content: "function main(input) { return input; }",
                },
              }),
            },
          ],
        }}
        item={item}
        onBack={vi.fn()}
        onPreview={vi.fn()}
        onSave={onSave}
        onShare={vi.fn()}
        subscriptions={subscriptions}
      />,
    );

    const share = screen.getByRole("button", { name: "Share file" });
    const preview = screen.getByRole("button", { name: "Preview file" });
    expect(share).toBeEnabled();
    expect(preview).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "Local" }));
    expect(screen.getByRole("button", { name: "Share file" })).toHaveAttribute("aria-disabled", "true");
    const disabledPreview = screen.getByRole("button", { name: "Preview file" });
    expect(disabledPreview).toHaveAttribute("aria-disabled", "true");
    expect(disabledPreview).toHaveAccessibleDescription("Save changes before previewing the persisted version");

    await user.click(screen.getByRole("button", { name: "Save file" }));
    await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(screen.getByRole("button", { name: "Share file" })).toBeEnabled());
    expect(screen.getByRole("button", { name: "Preview file" })).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "Delete processor" }));
    expect(screen.getByRole("button", { name: "Share file" })).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByRole("button", { name: "Preview file" })).toHaveAttribute("aria-disabled", "true");
  });
});

function renderEditor(
  overrides: Partial<Parameters<typeof FileConfigEditor>[0]> = {},
) {
  const adapter = overrides.adapter ?? structuredAdapter("mihomo");
  const ui = overrides.ui ?? requireFileDriverUI(adapter.kind);
  return render(
    <FileConfigEditor
      baseEditor={<textarea aria-label="base config" defaultValue="" />}
      defaultValue={minimalConfig}
      mode="edit"
      onClearBase={() => undefined}
      subscriptions={subscriptions}
      {...overrides}
      adapter={adapter}
      ui={ui}
    />,
  );
}

function structuredAdapter(kind: string) {
  const configuration = requireFileDriver(kind).configuration;
  if (configuration.mode !== "structured") {
    throw new Error(`expected structured driver: ${kind}`);
  }
  return configuration.adapter;
}

interface SerializedConfigEnvelope {
  subscriptions?: string[];
  settings: {
    groups: Array<Record<string, unknown>>;
    rule_sets: Array<Record<string, unknown>>;
    rules: unknown[];
  };
}

function currentConfig(): SerializedConfigEnvelope["settings"] {
  const input = document.querySelector<HTMLInputElement>(
    'input[name="config"]',
  );
  if (!input) throw new Error("expected serialized config input");
  return (JSON.parse(input.value) as SerializedConfigEnvelope).settings;
}

function subscriptionPreview(
  subscriptionName: string,
  nodeNames: string[],
): ConfigNodePreviewInput {
  return {
    subscriptionName,
    nodes: nodeNames.map((name, index) => ({
      runtimeId: `node-${index + 1}`,
      after: {
        name,
        type: "ss",
        endpoint: `node-${index + 1}.example:8388`,
      },
    })),
    warnings: [],
  };
}
