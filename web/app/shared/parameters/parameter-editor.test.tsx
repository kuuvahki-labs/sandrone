import { useState } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { Parameter } from "./model";
import { ParameterEditor } from "./parameter-editor";

function Editor({ kind = "json", initial = [{ key: "profile", value: "home", enabled: true }] }: { kind?: "json" | "string"; initial?: Parameter[] }) {
  const [value, setValue] = useState(initial);
  return <ParameterEditor label="Arguments" name="args" value={value} valueKind={kind} onChange={setValue} />;
}
function payload(container: HTMLElement) {
  return JSON.parse((container.querySelector('input[name="args"]') as HTMLInputElement).value);
}

describe("parameter editor modes", () => {
  it("preserves notes, switches and values through both modes", async () => {
    const user = userEvent.setup();
    const { container } = render(<Editor kind="string" />);
    fireEvent.change(screen.getByRole("textbox", { name: "Arguments" }), { target: { value: "# Home profile\n! profile=home" } });
    await user.click(screen.getByRole("button", { name: "表单" }));
    expect(screen.getByRole("textbox", { name: "备注" })).toHaveValue("Home profile");
    expect(screen.getByRole("checkbox", { name: "启用" })).not.toBeChecked();
    await user.click(screen.getByRole("checkbox", { name: "启用" }));
    await user.click(screen.getByRole("button", { name: "文本" }));
    expect(screen.getByRole("textbox", { name: "Arguments" })).toHaveValue("# Home profile\nprofile=home");
    expect(payload(container)).toEqual([{ key: "profile", value: "home", enabled: true, comment: "Home profile" }]);
  });
  it("edits raw strings without storing JSON quotes and clears stale row drafts", async () => {
    const user = userEvent.setup();
    const { container } = render(<Editor kind="string" initial={[{ key: "value", value: " first\nsecond ", enabled: true }]} />);
    await user.click(screen.getByRole("button", { name: "表单" }));
    const value = screen.getByRole("textbox", { name: "值" });
    expect(value).toHaveValue(" first\nsecond ");
    fireEvent.change(value, { target: { value: " changed\ntext " } });
    expect(payload(container)[0].value).toBe(" changed\ntext ");
    await user.click(screen.getByRole("button", { name: "文本" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Arguments" }), { target: { value: 'value="next"' } });
    await user.click(screen.getByRole("button", { name: "表单" }));
    expect(screen.getByRole("textbox", { name: "值" })).toHaveValue("next");
  });
  it("keeps incomplete JSON invalid after editing another field and blocks submit", async () => {
    const user = userEvent.setup();
    const submitted = vi.fn((event: React.FormEvent) => event.preventDefault());
    const { container } = render(<form onSubmit={submitted}><Editor /><button type="submit">Save</button></form>);
    await user.click(screen.getByRole("button", { name: "表单" }));
    fireEvent.change(screen.getByRole("textbox", { name: "值" }), { target: { value: '{"incomplete":' } });
    fireEvent.change(screen.getByRole("textbox", { name: "备注" }), { target: { value: "Keep draft" } });
    expect(screen.getByRole("alert")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "文本" }));
    expect(screen.getByRole("textbox", { name: "值" })).toHaveValue('{"incomplete":');
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(submitted).not.toHaveBeenCalled();
    expect(payload(container)[0].value).toBe("home");
    fireEvent.change(screen.getByRole("textbox", { name: "值" }), { target: { value: '{"ok":true}' } });
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(submitted).toHaveBeenCalledTimes(1);
    expect(payload(container)[0]).toMatchObject({ value: { ok: true }, comment: "Keep draft" });
  });
  it("retains invalid text instead of switching to the last valid declarations", async () => {
    const user = userEvent.setup();
    render(<Editor />);
    const textbox = screen.getByRole("textbox", { name: "Arguments" });
    fireEvent.change(textbox, { target: { value: "unfinished" } });
    await user.click(screen.getByRole("button", { name: "表单" }));
    expect(textbox).toHaveValue("unfinished");
    expect(screen.getByRole("alert")).toBeVisible();
  });
  it("retains an invalid value when another row is deleted", async () => {
    const user = userEvent.setup();
    render(<Editor initial={[{ key: "first", value: "one", enabled: true }, { key: "second", value: "two", enabled: true }]} />);
    await user.click(screen.getByRole("button", { name: "表单" }));
    fireEvent.change(screen.getAllByRole("textbox", { name: "值" })[1], { target: { value: "{broken" } });
    await user.click(screen.getByRole("button", { name: "删除参数：first" }));
    expect(screen.getByRole("textbox", { name: "值" })).toHaveValue("{broken");
    expect(screen.getByRole("alert")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "文本" }));
    expect(screen.getByRole("textbox", { name: "值" })).toHaveValue("{broken");
  });
  it("adds and removes rows", async () => {
    const user = userEvent.setup();
    const { container } = render(<Editor />);
    await user.click(screen.getByRole("button", { name: "表单" }));
    await user.click(screen.getByRole("button", { name: "添加参数" }));
    fireEvent.change(screen.getAllByRole("textbox", { name: "参数名" })[1], { target: { value: "extra" } });
    expect(payload(container)).toHaveLength(2);
    await user.click(screen.getByRole("button", { name: "删除参数：profile" }));
    expect(payload(container).map((entry: Parameter) => entry.key)).toEqual(["extra"]);
  });
});
