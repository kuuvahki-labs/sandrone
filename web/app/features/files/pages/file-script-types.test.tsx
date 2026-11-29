import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { FileEditPage } from "./file-edit-page";
import { FileNewPage } from "./file-new-page";

const defaults = [
  { key: "port", value: 7890, enabled: true, comment: "Common" },
  { key: "paused", value: false, enabled: false },
];

describe("script defaults in the original file editor", () => {
  it.each(["local", "remote"] as const)("infers script type from a .js name in the %s creation form", async (source) => {
    const user = userEvent.setup();
    const onSave = vi.fn();
    render(<FileNewPage source={source} onBack={() => {}} onSave={onSave} />);
    expect(screen.getByRole("combobox", { name: "文件类型" })).toHaveTextContent("通用");
    const sourceValue = source === "local" ? "function main(input) { return input; }" : "https://example.com/processor.js";
    fireEvent.change(screen.getByRole("textbox", { name: source === "local" ? "内容" : "远程地址" }), { target: { value: sourceValue } });
    fireEvent.change(screen.getByRole("textbox", { name: "名称" }), { target: { value: "  processor.JS  " } });
    expect(screen.getByRole("combobox", { name: "文件类型" })).toHaveTextContent("脚本");
    fireEvent.change(screen.getByRole("textbox", { name: "默认参数" }), { target: { value: "port=7890" } });
    if (source === "local") {
      expect(screen.getByRole("textbox", { name: "内容" }).closest("[data-highlighted-textarea]")!.querySelector(".token.keyword")).toHaveTextContent("function");
    }
    await user.click(screen.getByRole("button", { name: "保存文件" }));
    expect(onSave.mock.calls[0][0]).toBe("script");
    const form = onSave.mock.calls[0][1] as FormData;
    expect(JSON.parse(String(form.get("args")))).toEqual([{ key: "port", value: 7890, enabled: true }]);
    expect(JSON.parse(String(form.get("source")))).toEqual(source === "local"
      ? { type: "inline", content: sourceValue }
      : { type: "remote", remote: { url: sourceValue } });
  });

  it("keeps an explicit type choice when the name changes", async () => {
    const user = userEvent.setup();
    render(<FileNewPage source="local" onBack={() => {}} onSave={vi.fn()} />);
    const name = screen.getByRole("textbox", { name: "名称" });
    fireEvent.change(name, { target: { value: "processor.js" } });
    await chooseFileType(user, "通用");
    fireEvent.change(name, { target: { value: "renamed.js" } });
    expect(screen.getByRole("combobox", { name: "文件类型" })).toHaveTextContent("通用");
    expect(screen.queryByRole("textbox", { name: "默认参数" })).not.toBeInTheDocument();
    await chooseFileType(user, "脚本");
    fireEvent.change(name, { target: { value: "renamed.txt" } });
    expect(screen.getByRole("combobox", { name: "文件类型" })).toHaveTextContent("脚本");
  });

  it.each(["mihomo", "sing-box", "shadowrocket"] as const)("keeps the %s creation preset when its name ends in .js", (source) => {
    render(<FileNewPage source={source} onBack={() => {}} onSave={vi.fn()} />);
    const type = screen.getByRole("group", { name: "文件类型" });
    const originalType = type.textContent;
    fireEvent.change(screen.getByRole("textbox", { name: "名称" }), { target: { value: "client.js" } });
    expect(type).toHaveTextContent(originalType!);
    expect(screen.queryByRole("combobox", { name: "文件类型" })).not.toBeInTheDocument();
    expect(screen.queryByRole("textbox", { name: "默认参数" })).not.toBeInTheDocument();
  });

  it("keeps the stored type when editing an existing .js file", () => {
    render(<FileEditPage
      item={{ name: "general.js", title: "General", kind: "static" }}
      detail={{ name: "general.js", kind: "static", source: { type: "inline", content: "function main(input) { return input; }" }, processors: [], rawSpec: {} }}
      onBack={() => {}} onPreview={() => {}} onShare={() => {}} onSave={vi.fn()}
    />);
    expect(screen.getByRole("textbox", { name: "名称" })).toBeDisabled();
    expect(screen.getByRole("combobox", { name: "文件类型" })).toHaveTextContent("通用");
    expect(screen.queryByRole("textbox", { name: "默认参数" })).not.toBeInTheDocument();
  });

  it("updates actual syntax tokens when changing file type without changing the draft", async () => {
    const user = userEvent.setup();
    render(<FileNewPage source="local" onBack={() => {}} onSave={vi.fn()} />);
    const content = screen.getByRole("textbox", { name: "内容" });
    const body = 'const enabled = true;\nfunction main(input) { return input; }';
    fireEvent.change(content, { target: { value: body } });
    await chooseFileType(user, "脚本");
    const editor = content.closest("[data-highlighted-textarea]")!;
    expect(editor.querySelector(".token.keyword")).toHaveTextContent("const");
    expect(editor.querySelector(".token.boolean")).toHaveTextContent("true");
    await chooseFileType(user, "通用");
    expect(editor.querySelectorAll(".token:not(.plain)")).toHaveLength(0);
    expect(content).toHaveValue(body);
    await chooseFileType(user, "脚本");
    expect(editor.querySelector(".token.keyword")).toHaveTextContent("const");
    expect(content).toHaveValue(body);
  });

  it("preserves defaults, content and the original chain while inferring type from the name", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn();
    render(<FileNewPage source="local" onBack={() => {}} onSave={onSave} />);
    fireEvent.change(screen.getByRole("textbox", { name: "名称" }), { target: { value: "port-code" } });
    fireEvent.change(screen.getByRole("textbox", { name: "显示名称" }), { target: { value: "Port" } });
    fireEvent.change(screen.getByRole("textbox", { name: "描述" }), { target: { value: "Keep description" } });
    const body = "function main(input) { return input; }";
    fireEvent.change(screen.getByRole("textbox", { name: "内容" }), { target: { value: body } });
    await user.click(screen.getByRole("button", { name: "添加处理器" }));
    const processors = document.querySelector<HTMLInputElement>('input[name="processors"]')!.value;
    fireEvent.change(screen.getByRole("textbox", { name: "名称" }), { target: { value: "port-code.js" } });
    fireEvent.change(screen.getByRole("textbox", { name: "默认参数" }), { target: { value: "# Common\nport=7890\n! paused=false" } });
    fireEvent.change(screen.getByRole("textbox", { name: "名称" }), { target: { value: "port-code.txt" } });
    expect(screen.getByRole("combobox", { name: "文件类型" })).toHaveTextContent("通用");
    expect(screen.queryByRole("textbox", { name: "默认参数" })).not.toBeInTheDocument();
    fireEvent.change(screen.getByRole("textbox", { name: "名称" }), { target: { value: "port-code.js" } });
    expect(screen.getByRole("textbox", { name: "默认参数" })).toHaveValue("# Common\nport=7890\n! paused=false");
    expect(screen.getByRole("textbox", { name: "内容" })).toHaveValue(body);
    expect(document.querySelector<HTMLInputElement>('input[name="processors"]')!.value).toBe(processors);
    expect(screen.getByRole("textbox", { name: "显示名称" })).toHaveValue("Port");
    expect(screen.getByRole("textbox", { name: "描述" })).toHaveValue("Keep description");
    await user.click(screen.getByRole("button", { name: "保存文件" }));
    expect(onSave.mock.calls[0][0]).toBe("script");
    const form = onSave.mock.calls[0][1] as FormData;
    expect(JSON.parse(String(form.get("args")))).toEqual(defaults);
    expect(JSON.parse(String(form.get("source")))).toEqual({ type: "inline", content: body });
    expect(form.get("processors")).toBe(processors);
  });

  it("loads and saves typed defaults with comments and disabled values without touching the script", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn();
    const source = { type: "remote", remote: { url: "https://example.com/port.js" } };
    render(<FileEditPage
      item={{ name: "port-code", title: "Port", kind: "script" }}
      detail={{ name: "port-code", displayName: "Port", kind: "script", source, args: defaults, processors: [], rawSpec: {} }}
      onBack={() => {}} onPreview={() => {}} onShare={() => {}} onSave={onSave}
    />);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "预览文件" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "添加处理器" })).toHaveTextContent("添加");
    expect(screen.getByRole("textbox", { name: "默认参数" })).toHaveValue("# Common\nport=7890\n! paused=false");
    fireEvent.change(screen.getByRole("textbox", { name: "默认参数" }), { target: { value: '# Revised\nport=7892\n! paused=false\nsettings={"nested":[false,0,null]}' } });
    await user.click(screen.getByRole("button", { name: "保存文件" }));
    const form = onSave.mock.calls[0][0] as FormData;
    expect(JSON.parse(String(form.get("args")))).toEqual([
      { key: "port", value: 7892, enabled: true, comment: "Revised" }, defaults[1],
      { key: "settings", value: { nested: [false, 0, null] }, enabled: true },
    ]);
    expect(JSON.parse(String(form.get("source")))).toEqual(source);
  });
});

async function chooseFileType(user: ReturnType<typeof userEvent.setup>, label: string) {
  await user.click(screen.getByRole("combobox", { name: "文件类型" }));
  await user.click(screen.getByRole("option", { name: label }));
}
