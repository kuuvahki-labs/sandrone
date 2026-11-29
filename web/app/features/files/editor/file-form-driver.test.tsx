import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { FileConfigEditor } from "~/features/files/config/components/editor";
import type { FileDriverDefinition } from "~/features/files/drivers/core/file-driver";
import { requireFileDriver } from "~/features/files/drivers/registry";
import { requireFileDriverUI } from "~/features/files/editor/file-driver-ui-registry";
import { createTranslator, I18nProvider, useI18n } from "~/shared/i18n/context";
import { parametersFromValues } from "~/shared/parameters/model";
import type { ProcessorDetail } from "~/shared/resources/types";
import { parametersContaining } from "~/test/parameter-matchers";

import { FileFormFields, FileKindConfigWorkbench } from "./file-form";
import { RawFileConfigEditor } from "./raw-config-editor";
import { FileSourceEditor } from "./source-editor";

afterEach(() => {
  localStorage.removeItem("sandrone.locale");
  vi.restoreAllMocks();
});

describe("file form drivers", () => {
  it.each([["en-US", "Proxy"], ["zh-CN", "🚀 节点选择"]] as const)("stores the %s new-file default only in the outbound adapter", (locale, target) => {
    localStorage.setItem("sandrone.locale", locale);
    render(<FileFormFields defaultName="client.json" driver={requireFileDriver("sing-box")} mode="create" />);
    expect(currentProcessors()[0]).toMatchObject({ params: parametersContaining(parametersFromValues({ args: parametersFromValues({ default_outbound: target }) })) });
    const base = JSON.parse(String(currentSource().content));
    expect(base.route).not.toHaveProperty("final");
    expect(currentConfig()).toMatchObject({ settings: { groups: expect.arrayContaining([expect.objectContaining({ tag: target })]) } });
  });

  it("keeps new-file naming and processor parameters stable when the interface language changes", async () => {
    localStorage.setItem("sandrone.locale", "zh-CN");
    const user = userEvent.setup();
    render(<I18nProvider>
      <SwitchLanguageButton />
      <FileFormFields defaultName="client.json" driver={requireFileDriver("sing-box")} mode="create" />
    </I18nProvider>);
    const processors = currentProcessors();
    const config = currentConfig();
    const source = currentSource();
    await user.click(screen.getByRole("button", { name: "Switch interface language" }));
    expect(screen.getByRole("group", { name: "Basic information" })).toBeInTheDocument();
    expect(currentProcessors()).toEqual(processors);
    expect(currentConfig()).toEqual(config);
    expect(currentSource()).toEqual(source);
  });

  it("warns after renaming the default group and clears the notice when its parameter is corrected", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const driver = requireFileDriver("sing-box");
    const onValidityChange = vi.fn();
    const processor = driver.processors.defaults(createTranslator("en-US"), { namingLocale: "en-US" })[0];
    render(<FileFormFields defaultName="client.json" driver={driver} mode="edit"
      configDefault={{ settingsPresent: true, settings: { groups: [{ type: "selector", tag: "Proxy", outbounds: ["direct"] }], rule_sets: [], rules: [] } }}
      sourceDefault={{ type: "inline", content: '{"route":{"final":"direct"}}' }}
      processorsDefault={[processor]} onValidityChange={onValidityChange} />);
    await user.click(screen.getByRole("button", { name: "Expand proxy group Proxy" }));
    fireEvent.change(screen.getByDisplayValue("Proxy"), { target: { value: "Manual" } });
    expect(await screen.findByText(/Default outbound “Proxy” was not found/)).toBeInTheDocument();
    await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(true));
    const card = screen.getByRole("group", { name: /Outbound configuration adaptation/ });
    fireEvent.change(within(card).getByRole("textbox", { name: "Arguments" }), { target: { value: "default_outbound=Manual" } });
    await waitFor(() => expect(screen.queryByText(/Default outbound “Proxy” was not found/)).not.toBeInTheDocument());
    fireEvent.change(within(card).getByRole("spinbutton", { name: "Execution timeout (seconds)" }), { target: { value: "10" } });
    expect(currentProcessors()).toHaveLength(1);
    expect(currentProcessors()[0]).toMatchObject({ params: parametersContaining(parametersFromValues({ timeout_ms: 10000, args: parametersFromValues({ default_outbound: "Manual" }) })) });
    expect(JSON.parse(String(currentSource().content)).route.final).toBe("direct");
  });

  it("adds the filter processor once at the front and allows deletion without blocking save", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const onValidityChange = vi.fn();
    const custom: ProcessorDetail = { type: "script", stage: "file", name: "Custom", params: parametersFromValues({
      source: { type: "inline", content: "function main(input) { return input; }" },
    }) };
    render(<FileFormFields
      defaultName="client.json"
      driver={requireFileDriver("sing-box")}
      mode="edit"
      sourceDefault={{ type: "inline", content: "{}" }}
      configDefault={{ settingsPresent: true, settings: {
        groups: [{ type: "selector", tag: "Proxy", outbounds: ["direct"] }], rule_sets: [], rules: [],
      } }}
      processorsDefault={[custom]}
      onValidityChange={onValidityChange}
    />);

    await user.click(screen.getByRole("button", { name: "Expand proxy group Proxy" }));
    await user.click(screen.getByRole("combobox", { name: "Member source" }));
    await user.click(await screen.findByRole("option", { name: "Regex filter" }));
    const include = screen.getByRole("textbox", { name: "Include regex" });
    expect(include).toHaveValue(".*");
    const preset = requireFileDriver("sing-box").processors.presets.find((entry) => entry.id === "outbound-adapter")!;
    await waitFor(() => expect(currentProcessors()).toHaveLength(2));
    expect(screen.getByRole("group", { name: "File processing" })
      .querySelector('[data-slot="count-badge"]')).toHaveTextContent("2");
    expect(preset.recognize(currentProcessors()[0] as ProcessorDetail)).toBe(true);
    expect(currentProcessors()[1]).toEqual(custom);
    fireEvent.change(include, { target: { value: "(?i)HK|香港" } });
    expect(currentProcessors()).toHaveLength(2);

    const processorGroup = screen.getByRole("group", { name: /Outbound configuration adaptation/ });
    await user.click(within(processorGroup).getByRole("button", { name: "Delete processor" }));
    await waitFor(() => expect(currentProcessors()).toEqual([custom]));
    expect(screen.getByRole("group", { name: "File processing" })
      .querySelector('[data-slot="count-badge"]')).toHaveTextContent("1");
    expect(screen.getByText(/Regex groups need the enabled/)).toBeInTheDocument();
    await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(true));
    fireEvent.change(include, { target: { value: "JP" } });
    expect(currentProcessors()).toEqual([custom]);
    expect(currentConfig()).toMatchObject({ settings: { groups: [{
      type: "selector", tag: "Proxy", outbounds: ["$nodes"], filter: "JP",
    }] } });
  });

  it("reopens regex definitions without adding a missing processor and warns for disabled processors", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const config = { settingsPresent: true, settings: {
      groups: [{ type: "selector", tag: "Proxy", outbounds: ["$nodes"], filter: "(?i)HK", "exclude-filter": "Home" }],
      rule_sets: [], rules: [],
    } };
    const props = { defaultName: "client.json", driver: requireFileDriver("sing-box"), mode: "edit" as const,
      sourceDefault: { type: "inline", content: "{}" }, configDefault: config };
    const { unmount } = render(<FileFormFields {...props} />);
    await waitFor(() => expect(screen.getByText(/Regex groups need the enabled/)).toBeInTheDocument());
    expect(currentProcessors()).toEqual([]);
    expect(currentConfig()).toEqual({ settings: config.settings });
    unmount();

    const preset = props.driver.processors.presets.find((entry) => entry.id === "outbound-adapter")!;
    const processor = { ...preset.build((key) => key), enabled: false };
    render(<FileFormFields {...props} processorsDefault={[processor]} />);
    expect(screen.getByText(/Regex groups need the enabled/)).toBeInTheDocument();
    expect(currentProcessors()).toHaveLength(1);
    expect((currentProcessors()[0] as ProcessorDetail).enabled).toBe(false);
  });

  it("uses the current raw settings for processor addition and missing notices", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    render(<FileFormFields
      defaultName="client.json"
      driver={requireFileDriver("sing-box")}
      mode="edit"
      configDefault={{ settingsPresent: true, settings: { future: true } }}
    />);
    const raw = screen.getByRole("textbox", { name: /settings JSON/i });
    const settings = { groups: [{ type: "selector", tag: "Proxy", outbounds: ["$nodes"], filter: "HK" }], rule_sets: [], rules: [] };
    fireEvent.change(raw, { target: { value: JSON.stringify(settings) } });
    await waitFor(() => expect(currentProcessors()).toHaveLength(1));
    const user = userEvent.setup();
    await user.click(within(screen.getByRole("group", { name: /Outbound configuration adaptation/ })).getByRole("button", { name: "Delete processor" }));
    await waitFor(() => expect(screen.getByText(/Regex groups need the enabled/)).toBeInTheDocument());
    fireEvent.change(raw, { target: { value: JSON.stringify({ ...settings, groups: [] }) } });
    await waitFor(() => expect(screen.queryByText(/Regex groups need the enabled/)).not.toBeInTheDocument());
    fireEvent.change(raw, { target: { value: JSON.stringify(settings) } });
    expect(currentProcessors()).toEqual([]);
    expect(screen.getByText(/Regex groups need the enabled/)).toBeInTheDocument();
  });

  it("does not expose subscriptions for Shadowrocket config", () => {
    render(
      <FileKindConfigWorkbench
        baseEditor={<div />}
        configDefault={{ settingsPresent: true, settings: {} }}
        createNamingLocale="en-US"
        mode="edit"
        onClearBase={() => undefined}
        driver={requireFileDriver("shadowrocket")}
        subscriptions={[{ name: "provider", title: "Provider" }]}
      />,
    );

    expect(screen.queryByRole("combobox", { name: "订阅" })).not.toBeInTheDocument();
    expect(currentConfig()).toMatchObject({
      settings: { groups: expect.any(Array), rule_sets: [], rules: expect.any(Array) },
    });
  });

  it("shows a subscription display title while serializing its canonical name", async () => {
    const user = userEvent.setup();
    const { container } = render(
      <RawFileConfigEditor
        baseEditor={<div />}
        configDefault={{ subscriptions: ["provider"], settingsPresent: false }}
        subscriptions={[{ name: "provider", title: "Provider Main" }]}
      />,
    );

    const picker = screen.getByRole("combobox", { name: "订阅" });
    await user.click(picker);
    expect(await screen.findByRole("option", { name: "Provider Main (provider)" })).toBeInTheDocument();
    expect(JSON.parse(container.querySelector<HTMLInputElement>('input[name="config"]')?.value ?? "null")).toEqual({
      subscriptions: ["provider"],
    });
  });

  it("round-trips raw settings until replacement is explicitly confirmed", async () => {
    const user = userEvent.setup();
    vi.spyOn(window, "confirm").mockReturnValue(false);
    render(<FileConfigEditor
      adapter={structuredAdapter("mihomo")}
      baseEditor={<div />}
      defaultValue={{ subscriptions: ["provider"], settingsMode: "raw", rawSettings: { future_nested: { keep: true } } }}
      mode="edit"
      onClearBase={() => undefined}
      subscriptions={[]}
      ui={requireFileDriverUI("mihomo")}
    />);

    expect(screen.getByRole("textbox", { name: /settings JSON/i })).toHaveValue(JSON.stringify({ future_nested: { keep: true } }, null, 2));
    expect(currentConfig()).toEqual({ subscriptions: ["provider"], settings: { future_nested: { keep: true } } });

    await user.click(screen.getByRole("button", { name: /structured settings|结构化 settings/i }));
    expect(window.confirm).toHaveBeenCalledOnce();
    expect(screen.getByRole("textbox", { name: /settings JSON/i })).toBeInTheDocument();
    expect(currentConfig()).toEqual({ subscriptions: ["provider"], settings: { future_nested: { keep: true } } });
  });

  it("aggregates sing-box source validity into form validity", async () => {
    const onValidityChange = vi.fn();
    render(<FileFormFields
      defaultName="client.json"
      driver={requireFileDriver("sing-box")}
      mode="edit"
      onValidityChange={onValidityChange}
      sourceDefault={{ type: "inline", content: "{}" }}
    />);

    await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(true));
    const baseContent = within(screen.getByRole("group", { name: "基础配置内容" }))
      .getByRole("textbox", { name: "内容" });

    fireEvent.change(baseContent, { target: { value: "[]" } });
    await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(false));

    fireEvent.change(baseContent, { target: { value: "{}" } });
    await waitFor(() => expect(onValidityChange).toHaveBeenLastCalledWith(true));
  });

  it("uses the existing config naming locale when an edited remote source becomes inline", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    render(<FileFormFields
      configDefault={{
        settingsPresent: true,
        settings: {
          groups: [{ type: "selector", tag: "🚀 节点选择", outbounds: ["direct"] }],
          rule_sets: [],
          rules: [],
        },
      }}
      defaultName="client.json"
      driver={requireFileDriver("sing-box")}
      mode="edit"
      sourceDefault={{ type: "remote", remote: { url: "https://example.com/config.json" } }}
    />);

    await user.click(screen.getByRole("button", { name: "Local" }));

    const source = currentSource();
    const base = JSON.parse(String(source.content)) as {
      dns: { servers: Array<{ detour?: string }> };
      route: { final?: string };
    };
    expect(base.dns.servers[2]?.detour).toBe("🚀 节点选择");
    expect(base.route).not.toHaveProperty("final");
  });

  it("clears the base and template settings while preserving the subscription and processors", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const onDirty = vi.fn();
    render(<FileFormFields
      configDefault={{
        subscriptions: ["provider"],
        settingsPresent: true,
        settings: {
          groups: [{ name: "Proxy", type: "select", proxies: ["$nodes", "DIRECT"] }],
          rule_sets: [{ name: "private", type: "inline", behavior: "classical", payload: ["DOMAIN-SUFFIX,local"] }],
          rules: ["RULE-SET,private,DIRECT", "MATCH,Proxy"],
        },
      }}
      defaultName="client.yaml"
      driver={requireFileDriver("mihomo")}
      mode="edit"
      onDirty={onDirty}
      processorsDefault={[{
        name: "Remote converter",
        type: "script",
        stage: "file",
        params: parametersFromValues({
          source: {
            type: "remote",
            remote: { url: "https://example.com/convert.js" },
          },
        }),
      }]}
      sourceDefault={{ type: "remote", remote: { url: "https://example.com/base.yaml" } }}
      subscriptions={[{ name: "provider", title: "Provider" }]}
    />);
    const processorsBefore = currentProcessors();

    onDirty.mockClear();
    await user.click(screen.getByRole("button", { name: "Clear configuration" }));

    const dialog = screen.getByRole("dialog", { name: "Clear configuration?" });
    expect(currentSource()).toEqual({
      type: "remote",
      remote: { url: "https://example.com/base.yaml" },
    });
    expect(currentConfig()).toMatchObject({ subscriptions: ["provider"] });
    expect(onDirty).not.toHaveBeenCalled();

    await user.click(within(dialog).getByRole("button", { name: "Clear configuration" }));

    await waitFor(() => {
      expect(currentSource()).toEqual({ type: "inline", content: "" });
      expect(currentConfig()).toEqual({
        subscriptions: ["provider"],
        settings: { groups: [], rule_sets: [], rules: [] },
      });
    });
    for (const section of ["Adaptive groups", "Proxy groups", "Rule sets", "Rules"]) {
      expect(screen.getByRole("button", { name: section })).toHaveAttribute("aria-expanded", "false");
    }
    expect(currentProcessors()).toEqual(processorsBefore);
    expect(onDirty).toHaveBeenCalled();
  });

  it("lets a new config keep only its selected subscription before a file processor generates it", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    render(<FileFormFields
      defaultName="client.yaml"
      driver={requireFileDriver("mihomo")}
      mode="create"
      subscriptions={[{ name: "provider", title: "Provider" }]}
    />);

    await user.click(screen.getByRole("combobox", { name: "Subscription" }));
    await user.click(await screen.findByRole("option", { name: "Provider (provider)" }));
    await user.click(screen.getByRole("button", { name: "Clear configuration" }));

    expect(screen.queryByRole("dialog", { name: "Clear configuration?" }))
      .not.toBeInTheDocument();
    await waitFor(() => {
      expect(currentSource()).toEqual({ type: "inline", content: "" });
      expect(currentConfig()).toEqual({
        subscriptions: ["provider"],
        settings: { groups: [], rule_sets: [], rules: [] },
      });
    });
  });

});

describe("FileSourceEditor", () => {
  it("serializes remote metadata and removes it when switching to inline content", async () => {
    const user = userEvent.setup();
    render(
      <FileSourceEditor
        defaultValue={{
          type: "remote",
          remote: {
            url: "https://example.com/config.yaml",
            user_agent: "Sandrone Tests",
            proxy: "http://127.0.0.1:7890",
            timeout_ms: 2500,
            cache_ttl_seconds: 45,
          },
        }}
      />,
    );

    expect(currentSource()).toEqual({
      type: "remote",
      remote: {
        url: "https://example.com/config.yaml",
        user_agent: "Sandrone Tests",
        proxy: "http://127.0.0.1:7890",
        timeout_ms: 2500,
        cache_ttl_seconds: 45,
      },
    });
    expect(screen.getByRole("spinbutton", { name: "超时（秒）" })).toHaveValue(2.5);

    fireEvent.change(screen.getByRole("spinbutton", { name: "超时（秒）" }), { target: { value: "0" } });
    fireEvent.change(screen.getByRole("spinbutton", { name: "远程请求缓存（秒）" }), { target: { value: "0" } });
    expect(currentSource()).toEqual({
      type: "remote",
      remote: {
        url: "https://example.com/config.yaml",
        user_agent: "Sandrone Tests",
        proxy: "http://127.0.0.1:7890",
      },
    });

    await user.click(screen.getByRole("button", { name: "本地" }));
    fireEvent.change(screen.getByRole("textbox", { name: "内容" }), { target: { value: "port: 7890" } });

    expect(currentSource()).toEqual({ type: "inline", content: "port: 7890" });
  });

  it("shows inherited remote defaults as placeholders without serializing them", async () => {
    const user = userEvent.setup();
    render(
      <FileSourceEditor
        defaultValue={{ type: "remote", remote: { url: "https://example.com/config.yaml" } }}
        remoteDefaults={{
          cacheTTLSeconds: 300,
          proxy: "http://127.0.0.1:7890",
          timeoutMS: 15000,
          userAgent: "Sandrone Global",
        }}
      />,
    );

    expect(screen.getByRole("textbox", { name: "User-Agent" })).toHaveAttribute("placeholder", "Sandrone Global");
    expect(screen.getByRole("textbox", { name: "代理" })).toHaveAttribute("placeholder", "http://127.0.0.1:7890");
    expect(screen.getByRole("spinbutton", { name: "超时（秒）" })).toHaveAttribute("placeholder", "15");
    expect(screen.getByRole("spinbutton", { name: "远程请求缓存（秒）" })).toHaveAttribute("placeholder", "300");
    expect(currentSource()).toEqual({
      type: "remote",
      remote: { url: "https://example.com/config.yaml" },
    });

    await user.click(screen.getByRole("button", { name: "本地" }));
  });

  it("shows the driver base for an implicit source while preserving the empty source object", () => {
    render(
      <FileSourceEditor
        defaultValue={{}}
        inlineFallback="mixed-port: 7890"
        preserveImplicit
      />,
    );

    expect(screen.getByRole("textbox", { name: "内容" })).toHaveValue("mixed-port: 7890");
    expect(currentSource()).toEqual({});
  });

  it("keeps explicit empty remote content when switching to inline", async () => {
    const user = userEvent.setup();
    render(
      <FileSourceEditor
        defaultValue={{
          type: "remote",
          content: "",
          remote: { url: "https://example.com/empty.yaml" },
        }}
        inlineFallback="default: true\n"
      />,
    );

    await user.click(screen.getByRole("button", { name: "本地" }));

    expect(screen.getByRole("textbox", { name: "内容" })).toHaveValue("");
    expect(currentSource()).toEqual({ type: "inline", content: "" });
  });
});

describe("raw-only file kind workbench", () => {
  it("edits a third kind through the generic raw settings path without a structured adapter", () => {
    const onValidityChange = vi.fn();
    render(
      <FileKindConfigWorkbench
        baseEditor={<div>future base</div>}
        configDefault={{ subscriptions: ["provider"], settingsPresent: true, settings: { future: true } }}
        createNamingLocale="en-US"
        mode="edit"
        onClearBase={() => undefined}
        driver={rawOnlyDriver}
        subscriptions={[{ name: "provider", title: "provider" }]}
        onValidityChange={onValidityChange}
      />,
    );

    const settings = screen.getByRole("textbox", { name: /raw settings|原始 settings/i });
    expect(settings).toHaveValue(JSON.stringify({ future: true }, null, 2));
    expect(currentConfig()).toEqual({ subscriptions: ["provider"], settings: { future: true } });

    fireEvent.change(settings, { target: { value: "{invalid" } });
    expect(onValidityChange).toHaveBeenLastCalledWith(false);
    fireEvent.change(settings, { target: { value: "{\"future\":false}" } });
    expect(currentConfig()).toEqual({ subscriptions: ["provider"], settings: { future: false } });
    expect(onValidityChange).toHaveBeenLastCalledWith(true);
  });

  it("preserves an omitted settings member until the raw editor changes it", () => {
    render(
      <FileKindConfigWorkbench
        baseEditor={<div />}
        configDefault={{ subscriptions: ["provider"], settingsPresent: false }}
        createNamingLocale="en-US"
        mode="edit"
        onClearBase={() => undefined}
        driver={rawOnlyDriver}
        subscriptions={[{ name: "provider", title: "provider" }]}
      />,
    );

    expect(currentConfig()).toEqual({ subscriptions: ["provider"] });
    fireEvent.change(screen.getByRole("textbox", { name: /raw settings|原始 settings/i }), {
      target: { value: "{\"future\":true}" },
    });
    expect(currentConfig()).toEqual({ subscriptions: ["provider"], settings: { future: true } });
  });
});

const rawOnlyDriver: FileDriverDefinition = {
  kind: "future-client",
  presentation: { labelKey: "files.kind.static", icon: "file" },
  configuration: { mode: "raw" },
  createPresets: [{ kind: "future-client", source: "future-client", sourceType: "inline", order: 100, initialName: "future.json" }],
  source: {
    defaultBase: () => "{}",
    basePlaceholder: "{}",
    remoteURLPlaceholder: "https://example.com/future.json",
    syntax: "json",
    strategy: "optional-base",
    validate: () => null,
  },
  processors: {
    defaults: () => [],
    mergeModes: ["json_overlay", "json_override"],
    presets: [],
    validate: () => [],
  },
};

function currentConfig(): Record<string, unknown> {
  const input = document.querySelector<HTMLInputElement>('input[name="config"]');
  if (!input) throw new Error("expected config input");
  return JSON.parse(input.value) as Record<string, unknown>;
}

function currentSource(): Record<string, unknown> {
  const input = document.querySelector<HTMLInputElement>('input[name="source"]');
  if (!input) throw new Error("expected serialized source input");
  return JSON.parse(input.value) as Record<string, unknown>;
}

function currentProcessors(): unknown[] {
  const input = document.querySelector<HTMLInputElement>('input[name="processors"]');
  if (!input) throw new Error("expected serialized processors input");
  return JSON.parse(input.value) as unknown[];
}

function structuredAdapter(kind: string) {
  const configuration = requireFileDriver(kind).configuration;
  if (configuration.mode !== "structured") throw new Error(`expected structured driver: ${kind}`);
  return configuration.adapter;
}

function SwitchLanguageButton() {
  const { setLocaleMode } = useI18n();
  return <button type="button" onClick={() => setLocaleMode("en-US")}>Switch interface language</button>;
}
