import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type {
  SubscriptionPreview,
  SubscriptionPreviewWarning,
} from "~/features/subscriptions/model/types";
import {
  allStatusSubscriptionPreview,
  createAction,
  noop,
  subscriptionPreview,
  subscriptions,
  subscriptionTraffic,
} from "~/features/subscriptions/test-data";
import { WarningPreferencesProvider } from "~/shared/resources/warning-preferences";

import { SubscriptionPreviewPage } from "./subscription-preview-page";
import { SubscriptionsPage } from "./subscriptions-page";

const previewPageActions = {
  backLabel: "返回编辑",
  onBack: noop,
  onCopyURI: async () => true,
  onLookupNodeIP: async () => ({ ip: "198.18.0.1", ipVersion: 4 as const, public: false, server: "proxy.example.com" }),
  onRefresh: noop,
  onRenderNodeURI: async () => ({ uri: "ss://fixture", warnings: [] }),
  onShare: noop,
};

describe("SubscriptionPreviewPage", () => {
  it("offers node information only for final nodes", async () => {
    const user = userEvent.setup();
    const result = {
      uri: "ss://fixture-node",
      warnings: [{ code: "render_lossy_field", field: "udp", message: "field omitted", node: "source-keep" }],
    };
    const onRenderNodeURI = vi.fn().mockResolvedValue(result);
    render(
      <SubscriptionPreviewPage
        {...previewPageActions}
        item={subscriptions[0]}
        preview={subscriptionPreview}
        onRenderNodeURI={onRenderNodeURI}
      />,
    );

    const nodeDetails = screen.getByRole("button", { name: "source-keep 节点详情" });
    expect(nodeDetails).toHaveAttribute("aria-expanded", "false");
    await user.click(nodeDetails);
    expect(nodeDetails).toHaveAttribute("aria-expanded", "true");
    await user.click(screen.getByRole("button", { name: "查看节点信息：source-keep" }));

    expect(within(screen.getByRole("dialog", { name: "节点信息" })).getByText("source-keep")).toBeInTheDocument();
    await vi.waitFor(() => {
      expect(within(screen.getByRole("dialog", { name: "节点信息" })).getByText("ss://fixture-node")).toBeInTheDocument();
    }, { timeout: 5_000 });
    expect(onRenderNodeURI).toHaveBeenCalledWith(subscriptionPreview.nodes[0].after);
    await user.click(within(screen.getByRole("dialog", { name: "节点信息" })).getByRole("button", { name: "关闭" }));

    await user.click(screen.getByRole("button", { name: "筛选已移除，共 1 个" }));
    await user.click(screen.getByRole("button", { name: "drop 节点详情" }));
    expect(screen.queryByRole("button", { name: "查看节点信息：drop" })).not.toBeInTheDocument();
  });

  it("searches preview nodes and composes with the status filter", async () => {
    const user = userEvent.setup();
    render(<SubscriptionPreviewPage {...previewPageActions} item={subscriptions[0]} preview={subscriptionPreview} />);

    const searchbox = screen.getByRole("searchbox", { name: "搜索预览节点" });
    await user.click(screen.getByRole("button", { name: "筛选已移除，共 1 个" }));
    await user.type(searchbox, "EXAMPLE.ORG:8389");
    expect(screen.getByText("drop")).toBeInTheDocument();
    expect(screen.queryByText("source-keep")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "筛选已修改，共 1 个" }));
    expect(screen.getByRole("heading", { name: "没有匹配节点" })).toBeInTheDocument();

    await user.clear(searchbox);
    expect(screen.getByText("source-keep")).toBeInTheDocument();
    expect(screen.queryByText("drop")).not.toBeInTheDocument();
  });

  it("shows the grouped warning count in the summary and warning list", async () => {
    const user = userEvent.setup();
    const repeatedWarnings: SubscriptionPreview = {
      ...subscriptionPreview,
      warnings: [{
        code: "parse_unknown_field",
        field: "uri.query.mode",
        message: "field preserved in NodeIR Raw",
        node: "node-a",
        source: "uri-list",
      }, {
        code: "parse_unknown_field",
        field: "uri.query.mode",
        message: "field preserved in NodeIR Raw",
        node: "node-b",
        source: "uri-list",
      }],
    };

    render(<SubscriptionPreviewPage {...previewPageActions} item={subscriptions[0]} preview={repeatedWarnings} />);

    const summary = screen.getByLabelText("预览统计");
    expect(Array.from(summary.querySelectorAll("strong"), (node) => node.textContent)).toEqual(["2 → 1", "1", "1"]);
    const warningRegion = screen.getByRole("region", { name: "预览警告" });
    expect(within(warningRegion).getByText("1 组警告，2 条记录")).toBeInTheDocument();
    expect(within(warningRegion).queryByText("2 个节点或位置受到影响")).not.toBeInTheDocument();

    await user.click(within(warningRegion).getByRole("button", { name: "展开预览警告" }));

    expect(within(warningRegion).getByText("2 个节点或位置受到影响")).toBeInTheDocument();
  });

  it("hides globally ignored warning classes from the summary and panel", () => {
    const preview: SubscriptionPreview = {
      ...subscriptionPreview,
      warnings: [{
        code: "parse_unknown_field",
        field: "uri.query.mode",
        message: "field preserved in NodeIR Raw",
        node: "node-a",
        source: "uri-list",
      }],
    };

    render(
      <WarningPreferencesProvider ignoredWarnings={[{
        code: "parse_unknown_field",
        field: "uri.query.mode",
        source: "uri-list",
      }]}>
        <SubscriptionPreviewPage {...previewPageActions} item={subscriptions[0]} preview={preview} />
      </WarningPreferencesProvider>,
    );

    const summary = screen.getByLabelText("预览统计");
    expect(Array.from(summary.querySelectorAll("strong"), (node) => node.textContent)).toEqual(["2 → 1", "1", "0"]);
    expect(screen.queryByRole("region", { name: "预览警告" })).not.toBeInTheDocument();
  });

  it("renders source preview cards with filters and expandable details", async () => {
    const user = userEvent.setup();
    const previewWithWarning = {
      ...subscriptionPreview,
      warnings: [{
        code: "quick_settings_warning",
        message: "left unchanged",
        node: "keep",
        node_index: 7,
        node_context: {
          format: "mihomo",
          name: "keep",
          raw: { name: "keep", type: "ss", server: "example.com", port: 8388 },
        },
      }, {
        code: "probe_tcp_failed",
        message: "probe result reported probe_tcp_failed",
        node_index: 2,
        node_context: {
          name: "probe-dead",
          type: "vless",
          server: "dead.example.com",
          port: 443,
        },
      } as SubscriptionPreviewWarning],
    };
    render(<SubscriptionPreviewPage {...previewPageActions} item={subscriptions[0]} preview={previewWithWarning} />);

    expect(screen.getByRole("heading", { name: "节点预览" })).toBeInTheDocument();
    const summary = screen.getByLabelText("预览统计");
    expect(Array.from(summary.querySelectorAll("strong"), (node) => node.textContent)).toEqual(["2 → 1", "1", "2"]);
    expect(within(summary).getAllByText(/节点数|移除|警告/).map((node) => node.textContent)).toEqual(["节点数", "移除", "警告"]);
    const filters = screen.getByLabelText("节点状态筛选");
    expect(within(filters).getAllByRole("button").map((button) => button.textContent)).toEqual(["最终 1", "修改 1", "移除 1", "新增 0", "未变 0"]);
    expect(within(filters).getByRole("button", { name: "筛选最终节点，共 1 个" })).toBeInTheDocument();
    expect(screen.getByText("source-keep")).toBeInTheDocument();
    expect(screen.getByText("name")).toBeInTheDocument();
    expect(screen.getByText("keep -> source-keep")).toBeInTheDocument();
    expect(screen.getAllByText((_, element) => element?.tagName.toLowerCase() === "p" && element?.textContent === "ss example.com:8388")).toHaveLength(1);
    const warningRegion = screen.getByRole("region", { name: "预览警告" });
    expect(within(warningRegion).getByText("警告")).toBeInTheDocument();
    expect(within(warningRegion).getByText("2 组警告，2 条记录")).toBeInTheDocument();
    expect(within(warningRegion).queryByText("quick_settings_warning: left unchanged")).not.toBeInTheDocument();

    await user.click(within(warningRegion).getByRole("button", { name: "展开预览警告" }));

    expect(within(warningRegion).getByText("keep")).toBeInTheDocument();
    expect(within(warningRegion).getByText("quick_settings_warning: left unchanged")).toBeInTheDocument();
    expect(within(warningRegion).getByText("节点测活失败")).toBeInTheDocument();
    await user.click(within(warningRegion).getByRole("button", { name: /展开 节点测活失败 的 1 条同类警告/ }));
    expect(within(warningRegion).getByText("probe-dead")).toBeInTheDocument();
    expect(within(warningRegion).getByText("probe_tcp_failed: probe result reported probe_tcp_failed")).toBeInTheDocument();
    expect(within(warningRegion).queryByRole("region", { name: "警告详情" })).not.toBeInTheDocument();
    await user.click(within(warningRegion).getByRole("button", { name: /keep/ }));
    const warningJson = within(warningRegion).getByRole("region", { name: "警告详情" });
    expect(warningJson).toHaveTextContent('"node": "keep"');
    expect(warningJson).toHaveTextContent('"node_index": 7');
    expect(warningJson).toHaveTextContent('"node_context"');
    await user.click(screen.getByRole("button", { name: "筛选已移除，共 1 个" }));

    expect(screen.queryByText("source-keep")).not.toBeInTheDocument();
    expect(screen.queryByText("移除节点")).not.toBeInTheDocument();
    expect(screen.getByText("drop")).toBeInTheDocument();
    const removedDetailsButton = screen.getByRole("button", { name: "drop 节点详情" });
    await user.click(removedDetailsButton);

    expect(removedDetailsButton).toHaveAttribute("aria-expanded", "true");
    const detailBlock = screen.getByRole("region", { name: "节点详情" });
    expect(detailBlock).not.toHaveTextContent("json-diff");
    expect(detailBlock).toHaveTextContent('- "name": "drop"');
    expect(detailBlock.querySelector('[data-diff-line="removed"]')).toBeInTheDocument();
    const diffModeButton = within(detailBlock).getByRole("button", { name: "差异" });
    const diffCopyButton = within(detailBlock).getByRole("button", { name: "复制节点详情" });
    expect(diffModeButton).toHaveAttribute("aria-pressed", "true");
    expect(Boolean(diffModeButton.compareDocumentPosition(diffCopyButton) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(detailBlock).toHaveTextContent('"name": "drop"');
    await user.click(removedDetailsButton);
    expect(removedDetailsButton).toHaveAttribute("aria-expanded", "false");
    await user.click(screen.getByRole("button", { name: "筛选已修改，共 1 个" }));
    await user.click(screen.getByRole("button", { name: "source-keep 节点详情" }));

    const modifiedDetailBlock = screen.getByRole("region", { name: "节点详情" });
    expect(within(modifiedDetailBlock).getByRole("button", { name: "差异" })).toHaveAttribute("aria-pressed", "true");
    expect(modifiedDetailBlock).toHaveTextContent('- "name": "keep"');
    expect(modifiedDetailBlock).toHaveTextContent('+ "name": "source-keep"');
    expect(modifiedDetailBlock).toHaveTextContent(`+ "password": "${"a".repeat(160)}"`);
  });
  it("shows node metadata in a separate preview detail tab", async () => {
    const user = userEvent.setup();
    const previewWithMetadata: SubscriptionPreview = {
      ...subscriptionPreview,
      beforeCount: 1,
      afterCount: 1,
      statusCounts: { added: 0, modified: 0, removed: 0, unchanged: 1 },
      warnings: [],
      nodes: [{
        runtimeId: "runtime-probe",
        status: "unchanged",
        before: {
          name: "node-a",
          type: "ss",
          server: "before.example.com",
          port: 8388,
          endpoint: "before.example.com:8388",
          raw: { meta: { source: "fixture" } },
        },
        after: {
          name: "node-a",
          type: "ss",
          server: "example.com",
          port: 8388,
          endpoint: "example.com:8388",
          raw: {
            meta: {
              "probe.alive": "true",
              "probe.duration_ms": "11",
              "probe.method": "tcp_connect",
            },
          },
        },
      }],
    };

    render(<SubscriptionPreviewPage {...previewPageActions} item={subscriptions[0]} preview={previewWithMetadata} />);

    await user.click(screen.getByRole("button", { name: "node-a 节点详情" }));

    const detailBlock = screen.getByRole("region", { name: "节点详情" });
    expect(within(detailBlock).getByRole("button", { name: "差异" })).toHaveAttribute("aria-pressed", "true");
    expect(detailBlock).not.toHaveTextContent("json-diff");
    expect(detailBlock).toHaveTextContent('- "server": "before.example.com"');
    expect(detailBlock).toHaveTextContent('+ "server": "example.com"');
    expect(detailBlock).toHaveTextContent('"type": "ss"');
    expect(detailBlock.querySelector('[data-diff-line="removed"]')).toBeInTheDocument();
    expect(detailBlock.querySelector('[data-diff-line="added"]')).toBeInTheDocument();
    expect(detailBlock).not.toHaveTextContent('"meta"');
    expect(detailBlock).not.toHaveTextContent('"probe.duration_ms"');
    const metadataButton = within(detailBlock).getByRole("button", { name: "元数据" });
    expect(metadataButton).toBeInTheDocument();

    await user.click(metadataButton);

    expect(metadataButton).toHaveAttribute("aria-pressed", "true");
    expect(detailBlock).not.toHaveTextContent("json-diff");
    expect(detailBlock).toHaveTextContent('+ "probe.duration_ms": "11"');
    expect(detailBlock).toHaveTextContent('- "source": "fixture"');
    expect(detailBlock).not.toHaveTextContent('"after"');
    expect(detailBlock).not.toHaveTextContent('"before"');
    expect(detailBlock).not.toHaveTextContent('"server": "example.com"');

    await user.click(screen.getByRole("button", { name: "node-a 节点详情" }));
    await vi.waitFor(() => expect(screen.queryByRole("region", { name: "节点详情" })).not.toBeInTheDocument());
    await user.click(screen.getByRole("button", { name: "node-a 节点详情" }));
    const reopenedDetails = screen.getByRole("region", { name: "节点详情" });
    expect(within(reopenedDetails).getByRole("button", { name: "元数据" })).toHaveAttribute("aria-pressed", "true");
    expect(reopenedDetails).toHaveTextContent('+ "probe.duration_ms": "11"');
  });
  it("shows current probe summaries without reusing removed-node metadata", async () => {
    const user = userEvent.setup();
    const previewWithProbeSummaries: SubscriptionPreview = {
      ...subscriptionPreview,
      beforeCount: 5,
      afterCount: 4,
      statusCounts: { added: 0, modified: 0, removed: 1, unchanged: 4 },
      warnings: [],
      nodes: [
        {
          runtimeId: "runtime-duration",
          status: "unchanged",
          after: {
            name: "duration-node",
            type: "ss",
            endpoint: "duration.example.com:8388",
            probe: {
              alive: true,
              durationMs: 42,
              method: "url_test",
              checkedAt: "2026-08-12T01:02:03Z",
            },
          },
        },
        {
          runtimeId: "runtime-available",
          status: "unchanged",
          after: {
            name: "available-node",
            type: "vmess",
            endpoint: "available.example.com:443",
            probe: { alive: true },
          },
        },
        {
          runtimeId: "runtime-failed",
          status: "unchanged",
          after: {
            name: "failed-node",
            type: "vless",
            endpoint: "failed.example.com:443",
            probe: { alive: false, errorCode: "probe_tcp_failed" },
          },
        },
        {
          runtimeId: "runtime-missing",
          status: "unchanged",
          after: {
            name: "missing-node",
            type: "trojan",
            endpoint: "missing.example.com:443",
          },
        },
        {
          runtimeId: "runtime-removed",
          status: "removed",
          before: {
            name: "removed-node",
            type: "ss",
            endpoint: "removed.example.com:8388",
            probe: { alive: true, durationMs: 99 },
          },
        },
      ],
    };

    render(<SubscriptionPreviewPage {...previewPageActions} item={subscriptions[0]} preview={previewWithProbeSummaries} />);

    expect(screen.getByText("42 ms")).toBeInTheDocument();
    expect(screen.getByText("可用")).toBeInTheDocument();
    expect(screen.getByText("失败")).toBeInTheDocument();
    expect(screen.queryByText("99 ms")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "duration-node 节点详情，测活耗时 42 毫秒" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "available-node 节点详情，测活状态：可用" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "failed-node 节点详情，测活状态：失败" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "missing-node 节点详情" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "removed-node 节点详情" })).not.toBeInTheDocument();

    await user.hover(screen.getByLabelText("测活耗时 42 毫秒"));
    expect(await screen.findByRole("tooltip")).toHaveTextContent("方式：url_test");
    expect(screen.getByRole("tooltip")).toHaveTextContent("测活时间：");
    await user.unhover(screen.getByLabelText("测活耗时 42 毫秒"));
    await user.hover(screen.getByLabelText("测活状态：失败"));
    expect(await screen.findByRole("tooltip")).toHaveTextContent("错误：probe_tcp_failed");
    await user.unhover(screen.getByLabelText("测活状态：失败"));
    await user.click(screen.getByRole("button", { name: "筛选已移除，共 1 个" }));
    expect(screen.getByRole("button", { name: "removed-node 节点详情" })).toBeInTheDocument();
    expect(screen.queryByText("99 ms")).not.toBeInTheDocument();
  });
  it("puts name changes first in modified node diffs", async () => {
    const user = userEvent.setup();
    render(<SubscriptionPreviewPage {...previewPageActions} item={subscriptions[0]} preview={allStatusSubscriptionPreview} />);

    await user.click(screen.getByRole("button", { name: "after-node 节点详情" }));

    const detailBlock = screen.getByRole("region", { name: "节点详情" });
    const text = (detailBlock.textContent ?? "").replace(/\s+/g, " ");
    expect(text.indexOf('- "name": "before-node"')).toBeGreaterThan(-1);
    expect(text.indexOf('- "name": "before-node"')).toBeLessThan(text.indexOf('- "endpoint": "before.example.com:8388"'));
    expect(detailBlock).toHaveTextContent('+ "name": "after-node"');
    expect(detailBlock).toHaveTextContent('"type": "ss"');
    expect(detailBlock.querySelector('[data-diff-line="removed"]')).toBeInTheDocument();
    expect(detailBlock.querySelector('[data-diff-line="added"]')).toBeInTheDocument();
    expect(Array.from(detailBlock.querySelectorAll('[data-diff-line="unchanged"]')).some((line) => line.textContent?.includes('"type"'))).toBe(true);
  });

  it("keeps persisted subscription actions available after preview failure", async () => {
    const user = userEvent.setup();
    const onShare = vi.fn();
    render(
      <SubscriptionPreviewPage
        {...previewPageActions}
        backLabel="返回订阅列表"
        failed
        item={subscriptions[0]}
        onShare={onShare}
      />,
    );

    expect(screen.getByRole("button", { name: "分享订阅" })).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "分享订阅" }));
    expect(onShare).toHaveBeenCalledTimes(1);
  });
});

describe("SubscriptionsPage", () => {
  it("searches display names, resource names, and status copy before editing", async () => {
    const user = userEvent.setup();
    const providerItem = { ...subscriptions[0], displayName: "机场主订阅", title: "机场主订阅" };
    const items = [
      providerItem,
      subscriptions[1],
      { kind: "local" as const, name: "local", title: "local", label: "本地订阅", status: "ready" as const, format: "uri-list" },
      subscriptions[2],
    ];
    const onEdit = vi.fn();
    const onCopy = vi.fn();
    const onExport = vi.fn();
    const onPreview = vi.fn();
    render(
      <SubscriptionsPage
        createActions={[
          createAction("远程", noop, "新建远程订阅"),
          createAction("本地", noop, "新建本地订阅"),
          createAction("组合", noop, "新建组合订阅"),
        ]}
        items={items}
        onCopy={onCopy}
        onDelete={noop}
        onEdit={onEdit}
        onExport={onExport}
        onPreview={onPreview}
        onShare={noop}
      />,
    );

    expect(screen.getByText("机场主订阅")).toBeInTheDocument();
    expect(screen.getByText("provider")).toBeInTheDocument();
    expect(screen.getByText("default")).toBeInTheDocument();

    const remoteFilter = screen.getByRole("button", { name: "按远程筛选" });
    expect(screen.getByRole("button", { name: "显示全部" })).toHaveAttribute("aria-pressed", "true");
    await user.click(remoteFilter);
    expect(remoteFilter).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByText("机场主订阅")).toBeInTheDocument();
    expect(screen.queryByText("local")).not.toBeInTheDocument();
    expect(screen.queryByText("default")).not.toBeInTheDocument();

    const searchbox = screen.getByRole("searchbox", { name: "搜索订阅" });
    fireEvent.change(searchbox, { target: { value: "机场" } });
    expect(screen.getByText("机场主订阅")).toBeInTheDocument();
    expect(screen.queryByText("default")).not.toBeInTheDocument();
    fireEvent.change(searchbox, { target: { value: "provider" } });
    expect(screen.getByText("机场主订阅")).toBeInTheDocument();
    expect(screen.queryByText("default")).not.toBeInTheDocument();
    fireEvent.change(searchbox, { target: { value: "暂时不可用" } });
    expect(screen.getByText("warn")).toBeInTheDocument();
    expect(screen.queryByText("default")).not.toBeInTheDocument();
    fireEvent.change(searchbox, { target: { value: "" } });
    await user.click(remoteFilter);
    expect(screen.getByRole("button", { name: "显示全部" })).toHaveAttribute("aria-pressed", "true");

    await user.click(screen.getByRole("button", { name: "编辑：default" }));
    await user.click(screen.getByRole("button", { name: "default 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "预览订阅" }));
    await user.click(screen.getByRole("button", { name: "default 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "复制：default" }));
    await user.click(screen.getByRole("button", { name: "default 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "导出：default" }));
    expect(onEdit).toHaveBeenCalledWith(items[3]);
    expect(onPreview).toHaveBeenCalledWith(items[3]);
    expect(onCopy).toHaveBeenCalledWith(items[3]);
    expect(onExport).toHaveBeenCalledWith(items[3]);
  });
  it("shows subscription traffic and opens the provider's service portal safely", async () => {
    const user = userEvent.setup();
    using open = vi.spyOn(window, "open").mockReturnValue(null);
    const trafficWithUsage = {
      ...subscriptionTraffic,
      traffic: {
        sourceName: "provider",
        sourceUrl: "https://example.test/sub",
        uploadBytes: 1024,
        downloadBytes: 2048,
        usedBytes: 3072,
        totalBytes: 10240,
        remainingBytes: 7168,
        expiresAt: "2026-07-01T00:00:00Z",
        remainingDays: 368,
        resetDay: 14,
        appUrl: "https://panel.example.test",
        planName: "VIP 1",
      },
    };
    render(
      <SubscriptionsPage
        createActions={[createAction("远程", noop, "新建远程订阅")]}
        getTrafficKey={(item) => `${item.kind}:${item.name}`}
        items={subscriptions}
        trafficByKey={{ "remote:provider": trafficWithUsage }}
        onCopy={noop}
        onDelete={noop}
        onEdit={noop}
        onExport={noop}
        onPreview={noop}
        onShare={noop}
      />,
    );

    const list = screen.getByRole("list", { name: "订阅列表" });
    expect(within(list).getByText("VIP 1")).toBeInTheDocument();
    const trafficSummary = "↑ 1 KiB ↓ 2 KiB TOT 10 KiB 1Y 3D";
    expect(within(list).getByText(trafficSummary)).toBeInTheDocument();
    const progress = within(list).getByRole("progressbar", { name: trafficSummary });
    expect(progress).toHaveAttribute("aria-valuenow", "30");
    expect(within(list).getByRole("button", { name: "provider 更多操作" })).toBeInTheDocument();
    await user.click(within(list).getByRole("button", { name: "provider 更多操作" }));
    await user.click(within(screen.getByRole("menu")).getByRole("menuitem", { name: "服务面板" }));
    expect(open).toHaveBeenCalledWith("https://panel.example.test", "_blank", "noopener,noreferrer");
  });

  it("renders collection upstream source names, processor counts, single-line descriptions, and desktop quick actions", async () => {
    const user = userEvent.setup();
    const onPreview = vi.fn();
    const onShare = vi.fn();
    const onEdit = vi.fn();
    const items = [
      { kind: "remote" as const, name: "provider-a", displayName: "主力专线", title: "主力专线", label: "远程", status: "ready" as const, format: "uri-list", processorCount: 2, description: "第一行\n第二行" },
      { kind: "remote" as const, name: "provider-b", displayName: "备用节点", title: "备用节点", label: "远程", status: "ready" as const, format: "mihomo" },
      { kind: "remote" as const, name: "hk", title: "hk", label: "远程", status: "ready" as const, format: "auto" },
      { kind: "remote" as const, name: "sg", title: "sg", label: "远程", status: "ready" as const, format: "auto" },
      {
        kind: "collection" as const,
        name: "all",
        displayName: "全量聚合",
        title: "全量聚合",
        label: "组合",
        status: "ready" as const,
        sourceRefs: ["provider-a", "provider-b", "hk", "sg"],
        processorCount: 1,
        description: "主力聚合",
      },
    ];

    render(
      <SubscriptionsPage
        createActions={[createAction("远程", noop, "新建远程订阅")]}
        items={items}
        onCopy={noop}
        onDelete={noop}
        onEdit={onEdit}
        onExport={noop}
        onPreview={onPreview}
        onShare={onShare}
      />,
    );

    expect(screen.getByText("provider-a").tagName.toLowerCase()).toBe("code");
    expect(screen.getByText("provider-a")).not.toHaveClass("bg-action-hover");
    expect(screen.getByText("2 个处理器")).toBeInTheDocument();
    expect(screen.getByText("第一行…")).toBeInTheDocument();
    expect(screen.queryByText(/uri-list/)).not.toBeInTheDocument();
    expect(screen.getByText("聚合 4 个源")).toBeInTheDocument();
    expect(screen.getByText("1 个处理器")).toBeInTheDocument();
    expect(screen.getByText("主力聚合")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "预览：全量聚合 (all)" }));
    await user.click(screen.getByRole("button", { name: "分享：全量聚合 (all)" }));
    expect(onPreview).toHaveBeenCalledWith(items[4]);
    expect(onShare).toHaveBeenCalledWith(items[4]);
    expect(onEdit).not.toHaveBeenCalled();
  });

  it("keeps collection sources collapsed by default above warnings and search, and filters by source when expanded", async () => {
    const user = userEvent.setup();
    const onOpenSource = vi.fn();
    const sourceItems = [
      { ...subscriptions[0], kind: "remote" as const, name: "healthy", title: "主力订阅" },
      { ...subscriptions[0], kind: "remote" as const, name: "zombie", title: "星辰机场" },
      { ...subscriptions[0], kind: "remote" as const, name: "broken", title: "极速备用" },
    ];
    const collectionPreview: SubscriptionPreview = {
      subscriptionName: "bundle",
      beforeCount: 3,
      afterCount: 1,
      statusCounts: { added: 0, modified: 0, removed: 2, unchanged: 1 },
      inputs: [
        {
          index: 0,
          name: "healthy",
          kind: "subscription",
          refName: "healthy",
          status: "ok",
          beforeCount: 2,
          afterCount: 1,
        },
        {
          index: 1,
          name: "zombie",
          kind: "subscription",
          refName: "zombie",
          status: "empty",
          beforeCount: 1,
          afterCount: 0,
        },
        {
          index: 2,
          name: "broken",
          kind: "subscription",
          refName: "broken",
          status: "error",
          beforeCount: 0,
          afterCount: 0,
          error: { code: "file_input_not_found", message: "remote returned status 404" },
        },
      ],
      nodes: [
        {
          runtimeId: "node-1",
          status: "unchanged",
          inputIndex: 0,
          probe: { alive: true, durationMs: 38, method: "url_test" },
          before: { name: "hk-alive", type: "ss", server: "hk.example.test", port: 8388, endpoint: "hk.example.test:8388" },
          after: { name: "hk-alive", type: "ss", server: "hk.example.test", port: 8388, endpoint: "hk.example.test:8388" },
        },
        {
          runtimeId: "node-2",
          status: "removed",
          inputIndex: 0,
          probe: { alive: false, method: "url_test", errorCode: "probe_tcp_failed" },
          before: { name: "hk-dead", type: "ss", server: "hk-dead.example.test", port: 8388, endpoint: "hk-dead.example.test:8388" },
        },
        {
          runtimeId: "node-3",
          status: "removed",
          inputIndex: 1,
          probe: { alive: false, method: "url_test", errorCode: "probe_timeout" },
          before: { name: "sg-dead", type: "trojan", server: "sg-dead.example.test", port: 443, endpoint: "sg-dead.example.test:443" },
        },
      ],
      warnings: [{
        code: "node_input_not_found",
        message: "node input \"broken\" not found; skipping",
        source: "broken",
      }],
    };

    render(
      <SubscriptionPreviewPage
        {...previewPageActions}
        item={{ ...subscriptions[0], kind: "collection", name: "bundle", title: "聚合订阅" }}
        preview={collectionPreview}
        sourceItems={sourceItems}
        onOpenSource={onOpenSource}
      />,
    );

    const summary = screen.getByLabelText("预览统计");
    expect(Array.from(summary.querySelectorAll("strong"), (node) => node.textContent)).toEqual(["3 → 1", "2", "1"]);
    const filters = screen.getByLabelText("节点状态筛选");
    expect(within(filters).getAllByRole("button").map((button) => button.textContent)).toEqual(["最终 1", "修改 0", "移除 2", "新增 0", "未变 1"]);

    const sourcesRegion = screen.getByRole("region", { name: "来源订阅" });
    const warningRegion = screen.getByRole("region", { name: "预览警告" });
    const searchbox = screen.getByRole("searchbox", { name: "搜索预览节点" });
    const nodeList = screen.getByRole("list", { name: "预览节点" });
    expect(summary.compareDocumentPosition(sourcesRegion) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(sourcesRegion.compareDocumentPosition(warningRegion) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(warningRegion.compareDocumentPosition(searchbox) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(filters.compareDocumentPosition(nodeList) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();

    expect(within(sourcesRegion).getByText("1 / 3 个有效，1 个已失效")).toBeInTheDocument();
    expect(within(sourcesRegion).queryByText("1 / 2")).not.toBeInTheDocument();

    await user.click(within(sourcesRegion).getByRole("button", { name: "展开来源订阅" }));
    expect(within(sourcesRegion).getByText("1 / 2")).toBeInTheDocument();
    expect(within(sourcesRegion).getByText("0 / 1")).toBeInTheDocument();
    expect(within(sourcesRegion).getByText("已失效")).toBeInTheDocument();
    expect(within(sourcesRegion).getByText("remote returned status 404")).toBeInTheDocument();
    expect(screen.getByText((_, element) => element?.tagName.toLowerCase() === "p" && element?.textContent === "ss hk.example.test:8388 主力订阅")).toBeInTheDocument();

    await user.click(within(sourcesRegion).getByRole("button", { name: "编辑：极速备用" }));
    expect(onOpenSource).toHaveBeenCalledWith(sourceItems[2]);

    await user.click(within(sourcesRegion).getByRole("button", { name: "按星辰机场筛选" }));
    await user.click(screen.getByRole("button", { name: "筛选已移除，共 1 个" }));
    expect(screen.getByText("sg-dead")).toBeInTheDocument();
    expect(screen.queryByText("hk-dead")).not.toBeInTheDocument();
    expect(screen.getByLabelText("测活状态：失败")).toBeInTheDocument();
  });
});
