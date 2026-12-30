import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { FileItem } from "~/features/files/model/types";
import { createAction, files, noop } from "~/features/files/test-data";

import { FilePreviewPage } from "./file-preview-page";
import { FilesPage } from "./files-page";

const pageActions = {
  backLabel: "返回编辑",
  fileName: "default.txt",
  onBack: vi.fn(),
  onRefresh: vi.fn(),
  onShare: vi.fn(),
};

describe("FilePreviewPage", () => {
  it("shows final bodies directly without adding tabs or alerts", () => {
    const cases = [
    ["JSON", "application/json", "{\"future\":true}", "future"],
    ["YAML", "application/yaml", "rules:\n  - allow\n", "allow"],
    ["plain text", "text/plain", "plain final output", "plain final output"],
    ["empty", "application/octet-stream", "", ""],
    ] as const;
    const view = render(
      <FilePreviewPage
        {...pageActions}
        preview={{ body: cases[0][2], contentType: cases[0][1], warnings: [] }}
      />,
    );

    for (const [, contentType, body, expected] of cases) {
      view.rerender(
        <FilePreviewPage
          {...pageActions}
          preview={{ body, contentType, warnings: [] }}
        />,
      );
      const code = screen.getByRole("region", { name: "最终文件内容" }).querySelector("code");
      if (body) {
        expect(code?.textContent).toContain(expected);
      } else {
        expect(code?.querySelector("[data-code-line-content]")?.textContent?.trim()).toBe("");
      }
    }
    expect(screen.queryByRole("tab")).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("uses JavaScript highlighting from either the filename or content type", () => {
    const view = render(
      <FilePreviewPage
        {...pageActions}
        fileName="rename.JS"
        preview={{ body: "const answer = 42;", contentType: "application/octet-stream", warnings: [] }}
      />,
    );

    expect(screen.getByText("javascript")).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "最终文件内容" })).toHaveTextContent("const answer = 42;");
    view.rerender(
      <FilePreviewPage
        {...pageActions}
        fileName="rename.txt"
        preview={{ body: "const answer = 42;", contentType: "text/javascript; charset=utf-8", warnings: [] }}
      />,
    );
    expect(screen.getByText("javascript")).toBeInTheDocument();
  });

  it("keeps JSON highlighting ahead of the JavaScript filename fallback", () => {
    render(
      <FilePreviewPage
        {...pageActions}
        fileName="config.js"
        preview={{ body: "{\"enabled\":true}", contentType: "application/json", warnings: [] }}
      />,
    );

    expect(screen.getByText("json")).toBeInTheDocument();
    expect(screen.queryByText("javascript")).not.toBeInTheDocument();
  });

  it("highlights Shadowrocket .conf previews as INI", () => {
    render(
      <FilePreviewPage
        {...pageActions}
        fileName="default.conf"
        preview={{ body: "[General]\nipv6 = false", contentType: "text/plain; charset=utf-8", warnings: [] }}
      />,
    );

    expect(screen.getByText("ini")).toBeInTheDocument();
    expect(screen.getByRole("region", { name: "最终文件内容" })).toHaveTextContent("[General]");
  });

  it("opens server warning details outside the final body and restores the details trigger", async () => {
    const user = userEvent.setup();
    render(
      <FilePreviewPage
        {...pageActions}
        preview={{
          body: "processor output",
          contentType: "text/plain",
          warnings: [{ code: "processor_warning", message: "processor kept output" }],
        }}
      />,
    );

    expect(screen.getByText("1 组警告，1 条记录")).toBeInTheDocument();
    expect(screen.queryByText(/processor kept output/)).not.toBeInTheDocument();
    expect(screen.getByRole("region", { name: "最终文件内容" })).toHaveTextContent("processor output");

    const body = screen.getByRole("region", { name: "最终文件内容" });
    const details = screen.getByRole("button", { name: "展开预览警告" });
    await user.click(details);

    const warnings = screen.getByRole("dialog", { name: "预览警告" });
    expect(within(warnings).getByText(/processor kept output/)).toBeInTheDocument();
    expect(body).not.toContainElement(warnings);
    await user.click(within(warnings).getByRole("button", { name: "关闭" }));
    await waitFor(() => expect(screen.getByRole("region", { name: "最终文件内容" })).toBe(body));
    expect(details).toHaveFocus();
  });

  it("keeps the visible content mounted without inserting a waiting card during refresh", () => {
    const preview = { body: "retained output", contentType: "text/plain", warnings: [] };
    const view = render(<FilePreviewPage {...pageActions} preview={preview} />);
    const body = screen.getByRole("region", { name: "最终文件内容" }).querySelector("pre")!;
    body.scrollTop = 120;

    view.rerender(<FilePreviewPage {...pageActions} elapsedSeconds={5} pending preview={preview} />);

    expect(screen.getByRole("button", { name: "刷新文件预览" })).toBeDisabled();
    expect(screen.queryByRole("heading", { name: /正在处理/ })).not.toBeInTheDocument();
    expect(screen.getByRole("region", { name: "最终文件内容" }).querySelector("pre")).toBe(body);
    expect(body.scrollTop).toBe(120);

    view.rerender(<FilePreviewPage {...pageActions} failed preview={preview} />);
    expect(body).toHaveTextContent("retained output");
    expect(screen.queryByRole("heading", { name: "生成失败" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "刷新文件预览" })).toBeEnabled();
  });

  it("copies the original output without line numbers or search decoration", async () => {
    const user = userEvent.setup();
    const copy = vi.spyOn(navigator.clipboard, "writeText");
    const body = "const answer = 42;\nconst second = answer;\n";
    render(<FilePreviewPage {...pageActions} preview={{ body, contentType: "text/javascript", warnings: [] }} />);

    await user.click(screen.getByRole("button", { name: "复制最终文件内容" }));

    expect(copy).toHaveBeenCalledWith(body);
    expect(screen.getByRole("button", { name: "已复制最终文件内容" })).toBeInTheDocument();
    copy.mockRestore();
  });

  it("formats JSON for reading and searching while preserving large numbers and the original copied body", async () => {
    const user = userEvent.setup();
    const copy = vi.spyOn(navigator.clipboard, "writeText");
    const body = '{"id":900719925474099312345,"nested":{"name":"target","alias":"target"}}';
    const displayed = [
      "{",
      '  "id": 900719925474099312345,',
      '  "nested": {',
      '    "name": "target",',
      '    "alias": "target"',
      "  }",
      "}",
    ].join("\n");
    render(<FilePreviewPage {...pageActions} fileName="config.json" preview={{ body, contentType: "application/json", warnings: [] }} />);
    const region = screen.getByRole("region", { name: "最终文件内容" });
    const renderedText = Array.from(region.querySelectorAll("[data-code-line-content]"), (line) => line.textContent).join("\n");
    expect(renderedText).toBe(displayed);

    await user.click(within(region).getByRole("button", { name: "查找最终文件内容" }));
    await user.type(within(region).getByRole("searchbox"), "target");

    expect(Array.from(region.querySelectorAll("mark"), (mark) => mark.textContent)).toEqual(["target", "target"]);
    expect(region.querySelector("[data-code-active-match]")).toHaveAttribute("data-code-match-start", String(displayed.indexOf("target")));
    await user.keyboard("{Enter}");
    expect(region.querySelector("[data-code-active-match]")).toHaveAttribute("data-code-match-start", String(displayed.lastIndexOf("target")));

    await user.click(within(region).getByRole("button", { name: "复制最终文件内容" }));
    expect(copy).toHaveBeenCalledWith(body);
    copy.mockRestore();
  });

  it("finds occurrences in the output and navigates them without changing the content", async () => {
    const user = userEvent.setup();
    const body = "const answer = 42;\nconst second = answer;\n";
    render(<FilePreviewPage {...pageActions} preview={{ body, contentType: "text/javascript", warnings: [] }} />);
    const region = screen.getByRole("region", { name: "最终文件内容" });

    await user.click(within(region).getByRole("button", { name: "查找最终文件内容" }));
    const searchbox = within(region).getByRole("searchbox");
    await user.type(searchbox, "answer");

    expect(region.querySelectorAll("mark")).toHaveLength(2);
    expect(region.querySelector("[data-code-active-match]")).toHaveAttribute("data-code-match-start", String(body.indexOf("answer")));
    await user.keyboard("{Enter}");
    expect(region.querySelector("[data-code-active-match]")).toHaveAttribute("data-code-match-start", String(body.lastIndexOf("answer")));
    await user.keyboard("{Shift>}{Enter}{/Shift}");
    expect(region.querySelector("[data-code-active-match]")).toHaveAttribute("data-code-match-start", String(body.indexOf("answer")));

    await user.keyboard("{Escape}");
    expect(within(region).queryByRole("searchbox")).not.toBeInTheDocument();
    expect(region.querySelectorAll("mark")).toHaveLength(0);
    expect(region.querySelector("pre")).toHaveFocus();
  });

  it("preserves the same content scroller when expanding and collapsing the preview", async () => {
    const user = userEvent.setup();
    render(<FilePreviewPage {...pageActions} preview={{ body: "first\nsecond", contentType: "text/plain", warnings: [] }} />);
    const originalScroller = screen.getByRole("region", { name: "最终文件内容" }).querySelector("pre")!;
    const dialog = originalScroller.closest("dialog")!;
    // jsdom has no native dialog top layer; browser coverage verifies modality.
    dialog.close = () => dialog.removeAttribute("open");
    dialog.show = dialog.showModal = () => dialog.setAttribute("open", "");
    originalScroller.scrollTop = 25;

    await user.click(screen.getByRole("button", { name: "放大预览" }));

    expect(screen.getByRole("region", { name: "最终文件内容" }).querySelector("pre")).toBe(originalScroller);
    await user.click(screen.getByRole("button", { name: "收起预览" }));
    expect(screen.getByRole("region", { name: "最终文件内容" }).querySelector("pre")).toBe(originalScroller);
    expect(originalScroller.scrollTop).toBe(25);
  });

  it("keeps loading, failure, and refresh behavior", async () => {
    const user = userEvent.setup();
    const onRefresh = vi.fn();
    const onShare = vi.fn();
    const { rerender } = render(
      <FilePreviewPage backLabel="返回编辑" fileName="default.txt" pending onBack={vi.fn()} onRefresh={onRefresh} onShare={onShare} />,
    );

    expect(screen.getByRole("heading", { name: "正在处理" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "刷新文件预览" })).toBeDisabled();

    rerender(<FilePreviewPage backLabel="返回文件列表" failed fileName="default.txt" onBack={vi.fn()} onRefresh={onRefresh} onShare={onShare} />);
    expect(screen.getByRole("heading", { name: "生成失败" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "分享文件" })).toBeEnabled();

    await user.click(screen.getByRole("button", { name: "分享文件" }));
    await user.click(screen.getByRole("button", { name: "刷新文件预览" }));
    expect(onShare).toHaveBeenCalledTimes(1);
    expect(onRefresh).toHaveBeenCalledTimes(1);
  });

});

describe("FilesPage", () => {
  it("searches files, renders compact metadata, and dispatches list actions", async () => {
    const user = userEvent.setup();
    const items: FileItem[] = [
      { ...files[0], displayName: "移动端配置", title: "移动端配置", description: "主力配置\n多端共用", processorCount: 1 },
      { name: "inline.yaml", title: "inline.yaml", kind: "static", sourceType: "inline", sourceSummary: "本地" },
      { name: "rename.js", title: "rename.js", kind: "script", sourceType: "inline", sourceSummary: "本地", processorCount: 1 },
      { name: "client.yaml", title: "client.yaml", kind: "mihomo", sourceType: "inline", sourceSummary: "本地", subscriptions: ["all", "备用节点"] },
      { name: "client.json", title: "client.json", kind: "sing-box", sourceType: "remote", sourceSummary: "远程", subscriptions: ["a", "b", "c", "d"], processorCount: 2 },
      { name: "custom.bin", title: "custom.bin", kind: "future-client", sourceType: "inline", sourceSummary: "本地" },
    ];
    const onCreateRemote = vi.fn();
    const onDelete = vi.fn();
    const onEdit = vi.fn();
    const onCopy = vi.fn();
    const onExport = vi.fn();
    const onPreview = vi.fn();
    const onShare = vi.fn();
    render(
      <FilesPage
        createActions={[createAction("本地", noop), createAction("远程", onCreateRemote)]}
        items={items}
        onCopy={onCopy}
        onDelete={onDelete}
        onEdit={onEdit}
        onExport={onExport}
        onPreview={onPreview}
        onShare={onShare}
      />,
    );

    expect(screen.getByText("移动端配置")).toBeInTheDocument();
    expect(screen.getByText("default.yaml").tagName.toLowerCase()).toBe("code");
    expect(screen.getByText("default.yaml")).not.toHaveClass("bg-action-hover");
    expect(screen.getByText("主力配置…")).toBeInTheDocument();
    expect(within(screen.getByRole("button", { name: "编辑：rename.js" })).getByText("本地")).toBeInTheDocument();
    expect(screen.getByText("订阅: all, 备用节点")).toBeInTheDocument();
    expect(screen.getByText("订阅: a, b, c 等")).toBeInTheDocument();
    expect(screen.getByText("2 个处理器")).toBeInTheDocument();
    expect(screen.getByText("future-client")).toBeInTheDocument();
    const searchbox = screen.getByRole("searchbox", { name: "搜索文件" });
    fireEvent.change(searchbox, { target: { value: "脚本" } });
    expect(screen.getByText("rename.js")).toBeInTheDocument();
    expect(screen.queryByText("inline.yaml")).not.toBeInTheDocument();
    fireEvent.change(searchbox, { target: { value: "移动端" } });
    expect(screen.getByText("移动端配置")).toBeInTheDocument();
    expect(screen.queryByText("inline.yaml")).not.toBeInTheDocument();
    fireEvent.change(searchbox, { target: { value: "" } });

    const configFilter = screen.getByRole("button", { name: "按配置筛选" });
    await user.click(configFilter);
    expect(configFilter).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByText("client.yaml")).toBeInTheDocument();
    expect(screen.queryByText("移动端配置")).not.toBeInTheDocument();
    expect(screen.queryByText("inline.yaml")).not.toBeInTheDocument();
    await user.click(configFilter);
    expect(screen.getByRole("button", { name: "显示全部" })).toHaveAttribute("aria-pressed", "true");

    await user.click(screen.getByRole("button", { name: "新建文件" }));
    await user.click(await screen.findByRole("menuitem", { name: "远程" }));
    await user.click(screen.getByRole("button", { name: "预览：client.yaml" }));
    expect(onPreview).toHaveBeenCalledWith(items[3]);
    expect(onEdit).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "编辑：移动端配置 (default.yaml)" }));
    await user.click(screen.getByRole("button", { name: "移动端配置 (default.yaml) 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "预览文件" }));
    await user.click(screen.getByRole("button", { name: "移动端配置 (default.yaml) 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "分享文件" }));
    await user.click(screen.getByRole("button", { name: "移动端配置 (default.yaml) 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "复制：移动端配置 (default.yaml)" }));
    await user.click(screen.getByRole("button", { name: "移动端配置 (default.yaml) 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "导出：移动端配置 (default.yaml)" }));
    await user.click(screen.getByRole("button", { name: "移动端配置 (default.yaml) 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "删除" }));

    expect(onCreateRemote).toHaveBeenCalledTimes(1);
    expect(onEdit).toHaveBeenCalledOnce();
    expect(onEdit).toHaveBeenCalledWith(items[0]);
    expect(onPreview).toHaveBeenCalledWith(items[0]);
    expect(onShare).toHaveBeenCalledWith(items[0]);
    expect(onCopy).toHaveBeenCalledWith(items[0]);
    expect(onExport).toHaveBeenCalledWith(items[0]);
    expect(onDelete).toHaveBeenCalledWith(items[0]);
  });
});
