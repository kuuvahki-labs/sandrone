import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { ProcessorBuilder } from "~/features/subscriptions/components/processor-builder";
import {
  probeCacheTTLSeconds,
  probeDefaults,
  remoteSubscriptionDefinition,
  scriptFiles,
  selectMuiOption,
} from "~/features/subscriptions/test-data";
import { UICapabilityProvider } from "~/shared/capabilities/context";
import { parametersFromValues } from "~/shared/parameters/model";
import type { ProcessorDetail, ResourceOption } from "~/shared/resources/types";

function renderProcessorBuilder({
  defaultValue = [],
  onDirty,
	probeEnabled = true,
  scriptFiles: availableScriptFiles = [],
  scriptTimeoutMS,
}: {
  defaultValue?: ProcessorDetail[];
  onDirty?: () => void;
	probeEnabled?: boolean;
  scriptFiles?: ResourceOption[];
  scriptTimeoutMS?: number;
} = {}) {
  const { container } = render(
    <UICapabilityProvider value={{
      capabilities: [{ key: "probe.enabled", enabled: probeEnabled }],
      loaded: true,
      hasFeature: (key) => key === "probe.enabled" && probeEnabled,
      getFeature: (key) => key === "probe.enabled" ? { key, enabled: probeEnabled } : undefined,
    }}>
      <ProcessorBuilder
        defaultValue={defaultValue}
        onDirty={onDirty}
        probeCacheTTLSeconds={probeCacheTTLSeconds}
        probeDefaults={probeDefaults}
        scriptFiles={availableScriptFiles}
        scriptTimeoutMS={scriptTimeoutMS}
      />
    </UICapabilityProvider>,
  );
  const processorsInput = container.querySelector<HTMLInputElement>(
    'input[name="processors"][type="hidden"]',
  );
  if (!processorsInput) {
    throw new Error("ProcessorBuilder did not render its processors input");
  }
  return {
    processorsInput,
    serializedProcessors: () => JSON.parse(processorsInput.value) as ProcessorDetail[],
  };
}

describe("ProcessorBuilder", () => {
	it("hides the probe processor option when probe is unavailable", async () => {
		const user = userEvent.setup();
		renderProcessorBuilder({ probeEnabled: false });

		await user.click(screen.getByRole("combobox", { name: "类型" }));
		expect(screen.queryByRole("option", { name: "测活" })).not.toBeInTheDocument();
	});

  it("keeps an empty processor chain empty", () => {
    const { serializedProcessors } = renderProcessorBuilder();

    expect(screen.queryByRole("group", { name: "处理器 快捷设置" })).not.toBeInTheDocument();
    expect(screen.queryByText("未配置处理器。")).not.toBeInTheDocument();
    expect(serializedProcessors()).toEqual([]);
  });

  it("toggles each processor independently while preserving its configuration and order", async () => {
    const user = userEvent.setup();
    const onDirty = vi.fn();
    const { serializedProcessors } = renderProcessorBuilder({
      defaultValue: [
        { name: "Paused rename", type: "rename", stage: "nodes", enabled: false, params: parametersFromValues({ mode: "prefix", value: "paused-" }) },
        { name: "Active sort", type: "sort", stage: "nodes", params: parametersFromValues({ by: "+name" }) },
      ],
      onDirty,
    });

    const paused = screen.getByRole("group", { name: "处理器 Paused rename" });
    const active = screen.getByRole("group", { name: "处理器 Active sort" });
    const pausedToggle = within(paused).getByRole("button", { name: "启用 Paused rename" });
    const activeToggle = within(active).getByRole("button", { name: "启用 Active sort" });
    expect(pausedToggle).toHaveAttribute("aria-pressed", "false");
    expect(activeToggle).toHaveAttribute("aria-pressed", "true");

    await user.click(pausedToggle);
    await user.click(activeToggle);

    expect(serializedProcessors()).toEqual([
      { name: "Paused rename", type: "rename", stage: "nodes", params: parametersFromValues({ mode: "prefix", value: "paused-" }) },
      { name: "Active sort", type: "sort", stage: "nodes", enabled: false, params: parametersFromValues({ by: "+name" }) },
    ]);
    expect(onDirty).toHaveBeenCalledTimes(2);
  });

  it("offers secondary processor actions from the compact menu", async () => {
    const user = userEvent.setup();
    const { serializedProcessors } = renderProcessorBuilder({
      defaultValue: [
        { name: "First", type: "filter", stage: "nodes", params: parametersFromValues({ action: "keep", field: "name", match: "regex", pattern: "first" }) },
        { name: "Second", type: "sort", stage: "nodes", params: parametersFromValues({ by: "+name" }) },
      ],
    });

    const first = screen.getByRole("group", { name: "处理器 First" });
    await user.click(within(first).getByRole("button", { name: "更多处理器操作：First" }));
    expect(screen.getByRole("menuitem", { name: "上移处理器" })).toHaveAttribute("aria-disabled", "true");
    await user.click(screen.getByRole("menuitem", { name: "下移处理器" }));

    expect(serializedProcessors().map((processor) => processor.name)).toEqual(["Second", "First"]);
  });

  it("defaults dedup to names and offers random digits", async () => {
    const user = userEvent.setup();
    const { serializedProcessors } = renderProcessorBuilder();

    await selectMuiOption(user, screen.getByRole("combobox", { name: "类型" }), "去重");
    await user.click(screen.getByRole("button", { name: "添加处理器" }));

    const dedupGroup = screen.getByRole("group", { name: "处理器 去重" });
    const strategy = within(dedupGroup).getByRole("combobox", { name: "去重策略" });
    expect(strategy).toHaveTextContent("名称");
    expect(serializedProcessors()).toEqual([{
      type: "dedup",
      stage: "nodes",
      params: parametersFromValues({ strategy: "name" }),
    }]);

    await selectMuiOption(user, strategy, "添加随机数字");

    expect(serializedProcessors()).toEqual([{
      type: "dedup",
      stage: "nodes",
      params: parametersFromValues({ strategy: "random_suffix" }),
    }]);
  });

  it("does not append quick settings to persisted processors", async () => {
    const user = userEvent.setup();
    const { serializedProcessors } = renderProcessorBuilder({
      defaultValue: [
        ...(remoteSubscriptionDefinition.processors ?? []),
        {
          type: "probe",
          stage: "nodes",
          params: parametersFromValues({
            method: "url_test",
            core: "sing-box",
            url: "https://www.gstatic.com/generate_204",
            expected_status: "204",
            timeout_ms: 5000,
            attempts: 2,
            concurrency: 3,
            cache_ttl_seconds: 300,
            annotate: true,
            sort: "duration",
            fail_mode: "drop",
          }),
        },
      ],
    });

    const renameGroup = screen.getByRole("group", { name: "处理器 入口重命名" });
    await user.click(within(renameGroup).getByRole("button", { name: "编辑名称" }));
    const nameInput = within(renameGroup).getByRole("textbox", { name: "名称" });
    expect(nameInput).toHaveValue("入口重命名");

    const probeGroup = screen.getByRole("group", { name: "处理器 测活" });
    expect(within(probeGroup).getByRole("combobox", { name: "方式" })).toHaveTextContent("url_test");
    expect(within(probeGroup).getAllByRole("combobox")).toHaveLength(5);
    expect(within(probeGroup).queryByRole("combobox", { name: "核心" })).not.toBeInTheDocument();
    expect(within(probeGroup).getByRole("combobox", { name: "URL" })).toHaveValue("https://www.gstatic.com/generate_204");
    expect(within(probeGroup).getByRole("textbox", { name: "期望状态" })).toHaveValue("204");
    expect(within(probeGroup).getByRole("spinbutton", { name: "超时（秒）" })).toHaveValue(5);
    expect(within(probeGroup).getByRole("spinbutton", { name: "尝试次数" })).toHaveValue(2);
    expect(within(probeGroup).getByRole("spinbutton", { name: "并发数" })).toHaveValue(3);
    expect(within(probeGroup).getByRole("spinbutton", { name: "测活结果缓存（秒）" })).toHaveValue(300);
    expect(within(probeGroup).getByRole("combobox", { name: "绑定默认物理网卡" })).toHaveTextContent("继承全局设置（当前：禁用）");
    expect(within(probeGroup).getByRole("checkbox", { name: "写入测活元数据" })).toBeChecked();
    expect(within(probeGroup).getByRole("combobox", { name: "排序" })).toHaveTextContent("按耗时");
    expect(within(probeGroup).getByRole("combobox", { name: "失败处理" })).toHaveTextContent("丢弃");

    expect(serializedProcessors()).toEqual([
      {
        name: "入口重命名",
        type: "rename",
        stage: "nodes",
        params: parametersFromValues({ mode: "prefix", value: "source-" }),
      },
      {
        type: "probe",
        stage: "nodes",
        params: parametersFromValues({
          method: "url_test",
          core: "sing-box",
          url: "https://www.gstatic.com/generate_204",
          expected_status: "204",
          timeout_ms: 5000,
          attempts: 2,
          concurrency: 3,
          cache_ttl_seconds: 300,
          annotate: true,
          sort: "duration",
          fail_mode: "drop",
        }),
      },
    ]);
  });

  it("keeps legacy probe behavior defaults when persisted fields are missing", () => {
    const { serializedProcessors } = renderProcessorBuilder({
      defaultValue: [{ type: "probe", stage: "nodes", params: parametersFromValues({}) }],
    });

    const probeGroup = screen.getByRole("group", { name: "处理器 测活" });
    expect(within(probeGroup).getByRole("checkbox", { name: "写入测活元数据" })).not.toBeChecked();
    expect(within(probeGroup).getByRole("combobox", { name: "排序" })).toHaveTextContent("保持原顺序");
    expect(within(probeGroup).getByRole("combobox", { name: "失败处理" })).toHaveTextContent("保留");
    expect(serializedProcessors()[0]).not.toHaveProperty("params");
  });

  it("preserves the persisted position of quick settings", () => {
    const { serializedProcessors } = renderProcessorBuilder({
      defaultValue: [
        { type: "rename", stage: "nodes", params: parametersFromValues({ mode: "prefix", value: "source-" }) },
        { type: "quick_settings", stage: "nodes", params: parametersFromValues({ udp: "enabled" }) },
        { type: "sort", stage: "nodes", params: parametersFromValues({ by: "+name" }) },
      ],
    });

    expect(serializedProcessors()).toEqual([
      { type: "rename", stage: "nodes", params: parametersFromValues({ mode: "prefix", value: "source-" }) },
      { type: "quick_settings", stage: "nodes", params: parametersFromValues({ udp: "enabled" }) },
      { type: "sort", stage: "nodes", params: parametersFromValues({ by: "+name" }) },
    ]);
  });

  it("adds a probe with inherited connection settings and behavior defaults", async () => {
    const user = userEvent.setup();
    const { serializedProcessors } = renderProcessorBuilder();

    await user.click(screen.getByRole("combobox", { name: "类型" }));
    await user.click(screen.getByRole("option", { name: "测活" }));
    await user.click(screen.getByRole("button", { name: "添加处理器" }));

    const probeGroup = screen.getByRole("group", { name: "处理器 测活" });
    expect(within(probeGroup).getByRole("combobox", { name: "方式" })).toHaveTextContent("继承全局设置（当前：url_test）");
    expect(within(probeGroup).getAllByRole("combobox")).toHaveLength(5);
    expect(within(probeGroup).queryByRole("combobox", { name: "核心" })).not.toBeInTheDocument();
    expect(within(probeGroup).getByRole("checkbox", { name: "写入测活元数据" })).toBeChecked();
    expect(within(probeGroup).getByRole("combobox", { name: "失败处理" })).toHaveTextContent("丢弃");
    expect(within(probeGroup).queryByRole("textbox", { name: "NTP 服务器" })).not.toBeInTheDocument();
    const probeURL = within(probeGroup).getByRole("combobox", { name: "URL" });
    expect(probeURL).toHaveValue("");
    expect(probeURL).toHaveAttribute("placeholder", "https://cp.cloudflare.com");
    expect(within(probeGroup).getByRole("textbox", { name: "期望状态" })).toHaveValue("");
    expect(within(probeGroup).getByRole("textbox", { name: "期望状态" })).toHaveAttribute("placeholder", "200-299");
    expect(within(probeGroup).getByRole("spinbutton", { name: "连接超时（秒）" })).toHaveValue(null);
    expect(within(probeGroup).getByRole("spinbutton", { name: "超时（秒）" })).toHaveValue(null);
    expect(within(probeGroup).getByRole("spinbutton", { name: "超时（秒）" })).toHaveAttribute("placeholder", "5");
    expect(within(probeGroup).getByRole("combobox", { name: "绑定默认物理网卡" })).toHaveTextContent("继承全局设置（当前：禁用）");
    expect(within(probeGroup).getByRole("spinbutton", { name: "尝试次数" })).toHaveValue(null);
    expect(within(probeGroup).getByRole("spinbutton", { name: "尝试次数" })).toHaveAttribute("placeholder", "1");
    expect(within(probeGroup).getByRole("spinbutton", { name: "并发数" })).toHaveValue(null);
    expect(within(probeGroup).getByRole("spinbutton", { name: "并发数" })).toHaveAttribute("placeholder", "10");
    expect(within(probeGroup).getByRole("spinbutton", { name: "测活结果缓存（秒）" })).toHaveValue(null);
    expect(within(probeGroup).getByRole("spinbutton", { name: "测活结果缓存（秒）" })).toHaveAttribute("placeholder", "0");
    expect(within(probeGroup).getByRole("combobox", { name: "排序" })).toHaveTextContent("按耗时");

    expect(serializedProcessors()).toEqual([
      {
        type: "probe",
        stage: "nodes",
        params: parametersFromValues({
          annotate: true,
          fail_mode: "drop",
          sort: "duration",
        }),
      },
    ]);
  });

  it("starts without quick settings and appends visual processors in order", async () => {
    const user = userEvent.setup();
    const onDirty = vi.fn();
    const { serializedProcessors } = renderProcessorBuilder({ onDirty });

    const newType = screen.getByRole("combobox", { name: "类型" });
    expect(newType).toHaveTextContent("脚本");
    const addProcessor = screen.getByRole("button", { name: "添加处理器" });
    expect(addProcessor).toHaveTextContent("添加");
    await user.click(newType);
    const listbox = await screen.findByRole("listbox");
    const options = within(listbox).getAllByRole("option");
    expect(options[0]).toHaveTextContent("过滤");
    expect(within(listbox).queryByRole("option", { name: "排除匹配节点" })).not.toBeInTheDocument();
    expect(within(listbox).queryByRole("option", { name: "按类型过滤" })).not.toBeInTheDocument();
    expect(within(listbox).queryByRole("option", { name: "清理名称" })).not.toBeInTheDocument();
    await user.click(options[0]);

    expect(screen.queryByRole("group", { name: "处理器 快捷设置" })).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "第 1 个处理器类型" })).not.toBeInTheDocument();
    expect(serializedProcessors()).toEqual([]);

    await user.click(addProcessor);
    expect(onDirty).toHaveBeenCalled();
    expect(screen.queryByRole("combobox", { name: "第 1 个处理器阶段" })).not.toBeInTheDocument();
    expect(screen.queryByRole("combobox", { name: "第 2 个处理器类型" })).not.toBeInTheDocument();
    const filterGroup = screen.getByRole("group", { name: "处理器 过滤" });
    expect(within(filterGroup).getByText("处理器 1")).toBeInTheDocument();
    await user.click(within(filterGroup).getByRole("button", { name: "编辑名称" }));
    const filterName = within(filterGroup).getByRole("textbox", { name: "名称" });
    expect(filterName).toHaveValue("");
    fireEvent.change(filterName, { target: { value: "按 server 过滤" } });
    expect(within(filterGroup).getByRole("combobox", { name: "过滤动作" })).toHaveTextContent("排除");
    const patternInput = within(filterGroup).getByRole("textbox", { name: "正则表达式" });
    expect(patternInput).toHaveAttribute("placeholder", "流量|到期");
    expect(patternInput).toHaveValue("");
    expect(serializedProcessors()[0]?.params).not.toHaveProperty("pattern");
    await user.click(within(filterGroup).getByRole("combobox", { name: "匹配字段" }));
    const fieldListbox = await screen.findByRole("listbox");
    expect(within(fieldListbox).getByRole("option", { name: "name" })).toBeInTheDocument();
    expect(within(fieldListbox).getByRole("option", { name: "type" })).toBeInTheDocument();
    await user.click(within(fieldListbox).getByRole("option", { name: "server" }));
    expect(screen.queryByRole("option", { name: "source_format" })).not.toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "tags" })).not.toBeInTheDocument();
    expect(within(filterGroup).getByRole("combobox", { name: "匹配方式" })).toHaveTextContent("正则");
    fireEvent.change(within(filterGroup).getByRole("textbox", { name: "正则表达式" }), {
      target: { value: "example\\.com" },
    });

    expect(serializedProcessors()).toEqual([
      { name: "按 server 过滤", type: "filter", stage: "nodes", params: parametersFromValues({ action: "drop", field: "server", match: "regex", pattern: "example\\.com" }) },
    ]);

    await selectMuiOption(user, newType, "名称处理");
    await user.click(addProcessor);
    const renameGroup = screen.getByRole("group", { name: "处理器 名称处理" });
    expect(within(renameGroup).getByRole("checkbox", { name: "去除首尾空白" })).toBeChecked();
    expect(within(renameGroup).getByRole("combobox", { name: "重命名方式" })).toHaveTextContent("不重命名");
    expect(within(renameGroup).queryByRole("combobox", { name: /名称操作/ })).not.toBeInTheDocument();

    expect(serializedProcessors()).toEqual([
      { name: "按 server 过滤", type: "filter", stage: "nodes", params: parametersFromValues({ action: "drop", field: "server", match: "regex", pattern: "example\\.com" }) },
      { type: "rename", stage: "nodes", params: parametersFromValues({ trim: true }) },
    ]);

    await selectMuiOption(user, newType, "快捷设置");
    await user.click(addProcessor);
    const quickSettingsGroup = screen.getByRole("group", { name: "处理器 快捷设置" });
    expect(within(quickSettingsGroup).getByText("处理器 3")).toBeInTheDocument();
    expect(serializedProcessors()).toEqual([
      { name: "按 server 过滤", type: "filter", stage: "nodes", params: parametersFromValues({ action: "drop", field: "server", match: "regex", pattern: "example\\.com" }) },
      { type: "rename", stage: "nodes", params: parametersFromValues({ trim: true }) },
      { type: "quick_settings", stage: "nodes" },
    ]);
  });

  it("edits file scripts while preserving custom parameters in the chain", async () => {
    const user = userEvent.setup();
    const { serializedProcessors } = renderProcessorBuilder({
      defaultValue: [
        {
          type: "script",
          stage: "nodes",
          params: parametersFromValues({
            engine: "js",
            args: parametersFromValues({ flag: true, in: "zh" }),
            id: "legacy-script",
            path: "rename.js",
            content: "return input;",
            timeout_ms: 5000,
          }),
        },
        {
          type: "custom",
          stage: "nodes",
          params: parametersFromValues({ enabled: true, threshold: 2 }),
        },
      ],
      scriptFiles: scriptFiles.map((file) => file.name === "rename.js" ? { ...file, title: "Rename Nodes" } : file),
      scriptTimeoutMS: 3500,
    });

    const scriptGroup = screen.getByRole("group", { name: "处理器 脚本" });
    expect(within(scriptGroup).queryByRole("combobox", { name: "第 2 个处理器类型" })).not.toBeInTheDocument();
    expect(within(scriptGroup).getByRole("group", { name: "来源" })).toBeInTheDocument();
    expect(within(scriptGroup).getByRole("button", { name: "内联" })).toHaveAttribute("aria-pressed", "true");
    const contentInput = within(scriptGroup).getByRole("textbox", { name: "代码" });
    expect(contentInput).toHaveValue("return input;");
    const contentEditor = contentInput.closest("[data-highlighted-textarea]");
    expect(contentEditor).toHaveAttribute("data-highlighted-textarea", "javascript");
    expect(contentEditor?.querySelector('[data-line-number="1"]')).toHaveTextContent("1");
    expect(contentInput.closest(".md\\:col-span-2")).toBeInTheDocument();
    expect(within(scriptGroup).queryByRole("textbox", { name: "脚本路径" })).not.toBeInTheDocument();
    const argsInput = within(scriptGroup).getByRole("textbox", { name: "参数" });
    expect(argsInput).toHaveValue("flag=true\nin=zh");
    expect(within(scriptGroup).getByRole("spinbutton", { name: "执行超时（秒）" })).toHaveValue(5);
    expect(within(scriptGroup).getByRole("spinbutton", { name: "执行超时（秒）" })).toHaveAttribute("placeholder", "3.5");
    expect(within(scriptGroup).queryByRole("textbox", { name: "脚本 ID" })).not.toBeInTheDocument();

    await user.click(within(scriptGroup).getByRole("button", { name: "文件" }));
    expect(within(scriptGroup).queryByRole("textbox", { name: "代码" })).not.toBeInTheDocument();
    const scriptFileSelect = within(scriptGroup).getByRole("combobox", { name: "文件" });
    expect(scriptFileSelect).toHaveTextContent("Rename Nodes");
    expect(scriptFileSelect).toHaveTextContent("rename.js");
    expect(within(scriptGroup).queryByRole("textbox", { name: "脚本路径" })).not.toBeInTheDocument();
    await user.click(scriptFileSelect);
    const listbox = await screen.findByRole("listbox");
    expect(within(listbox).getByRole("option", { name: "Rename Nodes (rename.js)" })).toBeInTheDocument();
    expect(within(listbox).queryByRole("option", { name: "default.yaml" })).not.toBeInTheDocument();
    await user.click(within(listbox).getByRole("option", { name: "other.js" }));
    fireEvent.change(argsInput, { target: { value: "in=zh\nflag=true\nthreshold=2" } });

    expect(serializedProcessors()).toEqual([
      {
        type: "script",
        stage: "nodes",
        params: parametersFromValues({
          engine: "js",
          args: parametersFromValues({ in: "zh", flag: true, threshold: 2 }),
          id: "legacy-script",
          timeout_ms: 5000,
          source: { type: "file", name: "other.js" },
        }),
      },
      { type: "custom", stage: "nodes", params: parametersFromValues({ enabled: true, threshold: 2 }) },
    ]);
  });
});
