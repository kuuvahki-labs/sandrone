import { createRef } from "react";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import legacyTailscaleExternalScript from "~/features/files/drivers/sing-box/legacy/sing-box-tailscale-external.js?raw";
import { singBoxProcessorPreset } from "~/features/files/drivers/sing-box/processor-presets";
import { parametersFromValues } from "~/shared/parameters/model";
import { processorParameterValues } from "~/shared/processors/model";
import type { ProcessorDetail } from "~/shared/resources/types";
import { parametersContaining } from "~/test/parameter-matchers";

import { FileMergeParamsEditor } from "./merge-params-editor";
import { FileProcessorBuilder, type FileProcessorBuilderHandle } from "./processor-builder";

const typedRuleSourceKinds = ["mihomo", "sing-box", "shadowrocket"] as const;

describe("FileProcessorBuilder", () => {
  it("uses the shared dependency planner when configuration adds a preset", () => {
    const ref = createRef<FileProcessorBuilderHandle>();
    const custom: ProcessorDetail = { name: "Custom", type: "script", stage: "file", params: parametersFromValues({
      source: { type: "inline", content: "function main(input) { return input; }" },
    }) };
    render(<FileProcessorBuilder ref={ref} kind="sing-box" defaultValue={[custom]} />);
    act(() => ref.current!.prependPresets(["quic-fallback"]));
    expect(currentProcessors()).toHaveLength(2);
    expect(processorParameterValues(currentProcessors()[0])?.args).toMatchObject({ preset_id: "quic-fallback" });
    expect(currentProcessors()[1]).toEqual(custom);
    act(() => ref.current!.prependPresets(["quic-fallback"]));
    expect(currentProcessors()).toHaveLength(2);
  });

  it("preserves a legacy managed script until the user reselects its preset", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const legacy: ProcessorDetail = {
      name: "My Tailscale coexistence",
      type: "script",
      stage: "file",
      params: parametersFromValues({
        source: { type: "inline", content: legacyTailscaleExternalScript },
        timeout_ms: 5000,
      }),
    };
    render(<FileProcessorBuilder kind="sing-box" defaultValue={[legacy]} />);

    expect(currentProcessors()).toEqual([legacy]);
    await selectMuiOption(user, screen.getByRole("combobox", { name: "Type" }), "Tailscale coexistence");
    await user.click(screen.getByRole("button", { name: "Add processor" }));

    expect(currentProcessors().map((processor) => processor.name)).toEqual(["Tailscale coexistence"]);
    expect(currentProcessors()[0]).toMatchObject({ params: parametersContaining(parametersFromValues({ args: parametersFromValues({ preset_id: "tailscale-external" }) })) });
    expect((processorParameterValues(currentProcessors()[0])?.source as { content: string }).content).not.toBe(legacyTailscaleExternalScript);
    expect(screen.getByRole("alert")).toHaveTextContent("Updated presets: Tailscale coexistence");
  });

  it("serializes script and merge processors through the hidden form contract", () => {
    render(
      <FileProcessorBuilder
        kind="mihomo"
        remoteDefaults={{ cacheTTLSeconds: 120, proxy: "http://proxy.test", timeoutMS: 15000, userAgent: "Sandrone Global" }}
        defaultValue={[
          { name: "Remote script", type: "script", stage: "file", params: parametersFromValues({ source: { type: "remote", remote: { url: "https://example.com/process.js", cache_ttl_seconds: 300 } }, timeout_ms: 2000 }) },
          { type: "merge", stage: "file", params: parametersFromValues({ mode: "yaml_override", content: "dns:\n  enable: true" }) },
        ]}
      />,
    );

    expect(currentProcessors()).toEqual([
      { name: "Remote script", type: "script", stage: "file", params: parametersFromValues({ source: { type: "remote", remote: { url: "https://example.com/process.js", cache_ttl_seconds: 300 } }, timeout_ms: 2000 }) },
      { type: "merge", stage: "file", params: parametersFromValues({ mode: "yaml_override", content: "dns:\n  enable: true" }) },
    ]);

    const remoteScript = screen.getByRole("group", { name: "处理器 Remote script" });
    expect(within(remoteScript).getByRole("textbox", { name: "User-Agent" })).toHaveAttribute("placeholder", "Sandrone Global");
    expect(within(remoteScript).getByRole("textbox", { name: "代理" })).toHaveAttribute("placeholder", "http://proxy.test");
    expect(within(remoteScript).getByRole("spinbutton", { name: "拉取超时（秒）" })).toHaveAttribute("placeholder", "15");
    fireEvent.change(within(remoteScript).getByRole("spinbutton", { name: "远程请求缓存（秒）" }), {
      target: { value: "0" },
    });
    expect(currentProcessors()[0]).toMatchObject({
      params: parametersContaining(parametersFromValues({ source: { remote: { url: "https://example.com/process.js" } } })),
    });
    expect((processorParameterValues(currentProcessors()[0])?.source as { remote?: Record<string, unknown> }).remote).not.toHaveProperty("cache_ttl_seconds");
    fireEvent.change(within(remoteScript).getByRole("spinbutton", { name: "远程请求缓存（秒）" }), {
      target: { value: "450" },
    });
    expect(currentProcessors()[0]).toMatchObject({
      params: parametersContaining(parametersFromValues({ source: { remote: { cache_ttl_seconds: 450 } } })),
    });
  });

  it.each(typedRuleSourceKinds)("offers the rule source mirror preset for %s", async (kind) => {
    const user = userEvent.setup();
    render(<FileProcessorBuilder kind={kind} />);

    await user.click(screen.getByRole("combobox", { name: "类型" }));
    expect(screen.getByRole("option", { name: "GitHub 加速" })).toBeInTheDocument();
  });

  it("does not offer the rule source mirror shortcut for static files", async () => {
    const user = userEvent.setup();
    render(<FileProcessorBuilder kind="static" />);

    await user.click(screen.getByRole("combobox", { name: "类型" }));
    expect(screen.queryByRole("option", { name: "GitHub 加速" })).not.toBeInTheDocument();
  });

  it("appends one editable parameterized script and suppresses a duplicate", async () => {
    const user = userEvent.setup();
    const existing: ProcessorDetail = {
      name: "Existing",
      type: "script",
      stage: "file",
      params: parametersFromValues({ source: { type: "inline", content: "function main(input) { return input; }" } }),
    };
    render(<FileProcessorBuilder kind="mihomo" defaultValue={[existing]} />);

    await selectMuiOption(
      user,
      screen.getByRole("combobox", { name: "类型" }),
      "GitHub 加速",
    );
    await user.click(screen.getByRole("button", { name: "添加处理器" }));

    const added = currentProcessors();
    expect(added).toHaveLength(2);
    expect(added[0]).toEqual(existing);
    expect(added[1]).toMatchObject({
      name: "GitHub 加速",
      type: "script",
      stage: "file",
      params: parametersContaining(parametersFromValues({
        source: { type: "inline" },
        args: parametersFromValues({
          preset_id: "github-rule-source-mirror",
          replacements: expect.any(Array),
        }),
      })),
    });
    expect(screen.getAllByRole("textbox", { name: "代码" })).toHaveLength(2);

    await user.click(screen.getByRole("button", { name: "添加处理器" }));
    expect(currentProcessors()).toHaveLength(2);

  });

  it("preserves a legacy saved name while using its marker to suppress duplicates", async () => {
    const user = userEvent.setup();
    const legacy: ProcessorDetail = {
      name: "GitHub Rule Source Rewrite",
      type: "script",
      stage: "file",
      params: parametersFromValues({
        source: {
          type: "inline",
          content: "// sandrone:file-preset=github-rule-source-rewrite\nfunction main(input) { return input; }",
        },
      }),
    };
    render(<FileProcessorBuilder kind="mihomo" defaultValue={[legacy]} />);

    expect(currentProcessors()).toEqual([legacy]);
    await selectMuiOption(user, screen.getByRole("combobox", { name: "类型" }), "GitHub 加速");
    await user.click(screen.getByRole("button", { name: "添加处理器" }));
    expect(currentProcessors()).toEqual([legacy]);
  });

  it("keeps the active editor stable when reselecting a dependency-free preset", async () => {
    localStorage.setItem("sandrone.locale", "en-US");
    const user = userEvent.setup();
    const before: ProcessorDetail = {
      name: "Before",
      type: "script",
      stage: "file",
      params: parametersFromValues({ source: { type: "inline", content: "// before" } }),
    };
    const after: ProcessorDetail = {
      name: "After",
      type: "script",
      stage: "file",
      params: parametersFromValues({ source: { type: "inline", content: "// after" } }),
    };
    render(
      <FileProcessorBuilder
        kind="sing-box"
        defaultValue={[
          before,
          singBoxProcessorPreset("quic-fallback", "Force QUIC fallback"),
          after,
        ]}
      />,
    );

    await user.click(screen.getAllByRole("button", { name: "Edit name" })[0]);
    expect(screen.getByRole("textbox", { name: "Name" })).toHaveValue("Before");

    await user.click(screen.getByRole("combobox", { name: "Type" }));
    expect(screen.getByRole("option", { name: "Force QUIC fallback" })).toBeInTheDocument();
    await user.click(screen.getByRole("option", { name: "Force QUIC fallback" }));
    await user.click(screen.getByRole("button", { name: "Add processor" }));

    expect(currentProcessors().map((processor) => processor.name)).toEqual([
      "Before",
      "Force QUIC fallback",
      "After",
    ]);
    expect(screen.getByRole("textbox", { name: "Name" })).toHaveValue("Before");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("preserves unsupported processors in their original order and allows toggling them", async () => {
    const user = userEvent.setup();
    const processors: ProcessorDetail[] = [
      { name: "Future", type: "future", stage: "file", enabled: false, params: parametersFromValues({ nested: { keep: true }, empty: [] }), future: { version: 2 } },
      { name: "Explicitly active", type: "future-active", stage: "file", enabled: true, future: { version: 3 } },
      { type: "script", stage: "file", params: parametersFromValues({ source: { type: "inline", content: "function main(input) { return input; }" } }) },
    ];

    render(<FileProcessorBuilder kind="mihomo" defaultValue={processors} />);

    expect(currentProcessors()).toEqual(processors);

    const future = screen.getByRole("group", { name: "处理器 Future" });
    const enabledButton = within(future).getByRole("button", { name: "启用 Future" });
    expect(enabledButton).toHaveAttribute("aria-pressed", "false");
    await user.click(enabledButton);
    expect(enabledButton).toHaveAttribute("aria-pressed", "true");
    expect(currentProcessors()).toEqual([
      { name: "Future", type: "future", stage: "file", params: parametersFromValues({ nested: { keep: true }, empty: [] }), future: { version: 2 } },
      processors[1],
      processors[2],
    ]);
  });

  it("starts a Shadowrocket merge processor in ini_override mode", async () => {
    const user = userEvent.setup();
    render(<FileProcessorBuilder kind="shadowrocket" />);

    await selectMuiOption(user, screen.getByRole("combobox", { name: "类型" }), "合并");
    await user.click(screen.getByRole("button", { name: "添加处理器" }));

    expect(currentProcessors()).toEqual([{
      type: "merge",
      stage: "file",
      params: parametersFromValues({ mode: "ini_override", content: "" }),
    }]);
  });
});

describe("script argument declarations", () => {
  it("keeps a disabled argument collection and its comment when emptied and another typed field changes", () => {
    const args = { key: "args", value: parametersFromValues({ profile: "home" }), enabled: false, comment: "Pause the whole collection" };
    render(<FileProcessorBuilder kind="sing-box" defaultValue={[{
      type: "script", stage: "file", params: [
        { key: "source", value: { type: "inline", content: "function main(input) { return input; }" }, enabled: true },
        args,
      ],
    }]} />);
    fireEvent.change(screen.getByRole("textbox", { name: /^参数$/ }), { target: { value: "" } });
    expect(currentProcessors()[0].params?.find((entry) => entry.key === "args")).toEqual({ ...args, value: [] });
    fireEvent.change(screen.getByRole("textbox", { name: "代码" }), { target: { value: "function main(input) { return {...input}; }" } });
    expect(currentProcessors()[0].params?.find((entry) => entry.key === "args")).toEqual({ ...args, value: [] });
  });
});

describe("FileMergeParamsEditor", () => {
  it("keeps yaml_override syntax help keyboard focusable", async () => {
    const user = userEvent.setup();
    render(
      <FileMergeParamsEditor
        kind="mihomo"
        params={{ mode: "yaml_override", content: "rules+:\n  - MATCH,DIRECT" }}
        onChange={vi.fn()}
      />,
    );

    await user.tab();
    expect(screen.getByRole("combobox", { name: "合并模式" })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole("button", { name: "覆写语法说明" })).toHaveFocus();
  });

  it("lets sing-box merge processors switch between JSON override modes", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(
      <FileMergeParamsEditor
        kind="sing-box"
        params={{ mode: "json_override", content: "{\"route\":{}}" }}
        onChange={onChange}
      />,
    );

    const mode = screen.getByRole("combobox", { name: "合并模式" });
    expect(mode).toHaveTextContent("JSON 可组合覆写");
    await user.click(mode);
    await user.click(screen.getByRole("option", { name: "JSON 覆盖" }));
    expect(onChange).toHaveBeenCalledWith({ mode: "json_overlay" });
  });

  it("offers only INI override with INI highlighting for Shadowrocket", () => {
    const onChange = vi.fn();
    const { container } = render(
      <FileMergeParamsEditor
        kind="shadowrocket"
        params={{ mode: "ini_override", content: "[Rule+]\nFINAL,DIRECT" }}
        onChange={onChange}
      />,
    );

    const mode = screen.getByRole("combobox", { name: "合并模式" });
    expect(mode).toHaveTextContent("INI 覆写");
    expect(screen.queryByText("YAML 覆盖")).not.toBeInTheDocument();
    expect(screen.getByRole("textbox", { name: "内容" })).toHaveAttribute("placeholder", expect.stringContaining("[General]"));
    expect(container.querySelector('[data-highlighted-textarea="ini"]')).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "覆写语法说明" })).toHaveAttribute("aria-label", "覆写语法说明");
  });
});

function currentProcessors(): ProcessorDetail[] {
  const input = document.querySelector<HTMLInputElement>('input[name="processors"]');
  if (!input) throw new Error("expected serialized processors input");
  return JSON.parse(input.value) as ProcessorDetail[];
}

async function selectMuiOption(
  user: ReturnType<typeof userEvent.setup>,
  combobox: HTMLElement,
  optionName: string,
) {
  await user.click(combobox);
  const listbox = await screen.findByRole("listbox");
  await user.click(within(listbox).getByRole("option", { name: optionName }));
}
