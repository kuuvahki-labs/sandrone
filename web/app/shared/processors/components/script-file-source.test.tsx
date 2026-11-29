import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { ScriptProcessorParamsEditor } from "./script-processor-params-editor";

const initial = { source: { type: "file", name: "legacy.js" }, args: [{ key: "port", value: 7891, enabled: true, comment: "Client" }], timeout_ms: 3200 };
function Harness() {
  const [params, setParams] = useState<Record<string, unknown>>(initial);
  return <>
    <ScriptProcessorParamsEditor params={params} onChange={(patch) => setParams((current) => ({ ...current, ...patch }))} remoteDefaults={{ cacheTTLSeconds: 0 }} scriptFiles={[
      { name: "typed-code", title: "Typed script", kind: "script" },
      { name: "general.js", title: "General JS", kind: "static" },
    ]} />
    <input type="hidden" name="params" value={JSON.stringify(params)} />
  </>;
}

describe("script file references", () => {
  it("filters by kind and preserves a saved legacy reference and local argument overrides", async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const select = screen.getByRole("combobox", { name: "文件" });
    expect(select).toHaveValue("legacy.js");
    expect(screen.queryByRole("option", { name: "General JS (general.js)" })).not.toBeInTheDocument();
    await user.selectOptions(select, "typed-code");
    expect(JSON.parse(document.querySelector<HTMLInputElement>('input[name="params"]')!.value)).toEqual({ ...initial, source: { type: "file", name: "typed-code" } });
  });
});
