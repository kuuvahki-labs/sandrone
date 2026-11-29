import { expect, type Locator, type Page, test, type TestInfo } from "@playwright/test";

interface Parameter {
  key: string;
  value: unknown;
  enabled: boolean;
  comment?: string;
}

interface StoredFile {
  name: string;
  kind: string;
  source: { type: string; content: string };
  processors: Array<{ name: string; type: string; stage: string; params: Parameter[] }>;
}

const initialArguments: Parameter[] = [
  { key: "count", value: 2, enabled: true, comment: "Numeric count" },
  { key: "feature", value: true, enabled: false, comment: "Feature flag" },
  { key: "label", value: "true", enabled: true, comment: "Literal text" },
  { key: "empty", value: null, enabled: false, comment: "Null value" },
  { key: "options", value: { nested: [1, false, "x"] }, enabled: true, comment: "Structured data" },
  { key: "blank", value: "", enabled: false, comment: "Keep empty string" },
];

function initialFile(): StoredFile {
  return {
    name: "parameter-fixture.txt",
    kind: "static",
    source: { type: "inline", content: "fixture content" },
    processors: [{
      name: "Editable script",
      type: "script",
      stage: "file",
      params: [
        { key: "source", value: { type: "inline", content: "function main(input) { return input; }" }, enabled: true, comment: "Inline script" },
        { key: "args", value: structuredClone(initialArguments), enabled: true, comment: "Editable arguments" },
        { key: "timeout_ms", value: 3200, enabled: false, comment: "Paused timeout" },
      ],
    }],
  };
}

const settings = {
  schema_version: 1,
  http: { listen: "127.0.0.1:19137" },
  mcp: { path: "/mcp", max_output_bytes: 1048576 },
  log: { level: "info" },
  remote_defaults: { timeout_ms: 15000 },
  probe_defaults: { method: "url_test", core: "sing-box", url: "https://cp.cloudflare.com", ntp_server: "time.apple.com", timeout_ms: 5000, attempts: 1, concurrency: 10 },
  script_defaults: { timeout_ms: 2000 },
  cache_defaults: { fetch_ttl_seconds: 0, probe_ttl_seconds: 0, snapshot_ttl_seconds: 0 },
  appearance: { theme_mode: "dark", locale: "en-US" },
  subscriptions: { auto_load_traffic: false, ignored_warnings: [] },
  scheduled_refresh: { enabled: false, schedule: "@every 10m", targets: [] },
};

async function mockFileAPI(page: Page, testInfo: TestInfo) {
  const baseURL = testInfo.project.use.baseURL;
  if (typeof baseURL !== "string") throw new Error("Playwright baseURL must be configured");
  const origin = new URL(baseURL).origin;
  let stored = initialFile();
  const saves: StoredFile[] = [];
  const unexpectedRequests: string[] = [];
  await page.addInitScript(() => {
    localStorage.setItem("sandrone.locale", "en-US");
    localStorage.setItem("sandrone.publicBaseUrl", window.location.origin);
  });
  await page.route("**/*", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    if (url.origin !== origin) {
      unexpectedRequests.push(request.url());
      await route.abort();
      return;
    }
    if (url.pathname === "/v1/files") {
      if (request.method() === "POST") {
        stored = request.postDataJSON() as StoredFile;
        saves.push(structuredClone(stored));
        await route.fulfill({ json: { ok: true } });
      } else {
        await route.fulfill({ json: { items: [{ name: stored.name, type: "inline", target: "static", processor_count: stored.processors.length }] } });
      }
      return;
    }
    if (url.pathname === `/v1/files/${stored.name}` && url.searchParams.get("mode") === "spec") {
      await route.fulfill({ json: stored });
      return;
    }
    if (url.pathname === "/v1/subscriptions" || url.pathname === "/v1/rule-set-catalog") {
      await route.fulfill({ json: { items: [] } });
      return;
    }
    if (url.pathname === "/v1/settings") {
      await route.fulfill({ json: { settings, effective: settings, overrides: {}, restart_required: [] } });
      return;
    }
    if (url.pathname === "/v1/capabilities/ui") {
      await route.fulfill({ json: { features: ["probe.enabled", "scheduler.enabled", "core.mihomo", "core.sing_box"].map((key) => ({ key, enabled: true })) } });
      return;
    }
    if (url.pathname === "/v1/capabilities/formats") {
      await route.fulfill({ json: { items: [] } });
      return;
    }
    if (url.pathname === "/version") {
      await route.fulfill({ json: { name: "sandrone", version: "0.1.0", revision: "0123456789abcdef" } });
      return;
    }
    if (url.pathname === "/healthz") {
      await route.fulfill({ body: "ok" });
      return;
    }
    if (url.pathname.startsWith("/v1/")) {
      unexpectedRequests.push(`${request.method()} ${url.pathname}${url.search}`);
      await route.abort();
      return;
    }
    await route.continue();
  });
  return { saves, unexpectedRequests };
}

function parameterEditor(card: Locator, label: string): Locator {
  return card.getByRole("group", { name: `${label} editor mode`, exact: true }).locator("..").locator("..");
}

async function switchEditor(editor: Locator, mode: "Text" | "Form") {
  await editor.getByRole("button", { name: mode, exact: true }).click();
  await expect(editor.getByRole("button", { name: mode, exact: true })).toHaveAttribute("aria-pressed", "true");
}

async function expectParameterNames(editor: Locator, names: string[]) {
  const fields = editor.getByRole("textbox", { name: "Parameter name", exact: true });
  await expect(fields).toHaveCount(names.length);
  expect(await fields.evaluateAll((inputs) => inputs.map((input) => (input as HTMLInputElement).value))).toEqual(names);
}

test("script arguments preserve notes, disabled values and types through both editors and reload", async ({ page }, testInfo) => {
  const issues: string[] = [];
  page.on("pageerror", (error) => issues.push(error.message));
  page.on("console", (message) => {
    if (message.type() === "error" || message.type() === "warning") issues.push(`${message.type()}: ${message.text()}`);
  });
  const api = await mockFileAPI(page, testInfo);
  await page.goto("/files/parameter-fixture.txt/edit");
  await expect(page).toHaveTitle("Sandrone");
  await expect(page.getByRole("heading", { name: "Edit file", exact: true })).toBeVisible();
  await expect(page.locator("vite-error-overlay")).toHaveCount(0);
  await expect(page.getByText("Unexpected Application Error!", { exact: true })).toHaveCount(0);
  const card = page.getByRole("group", { name: "Processor Editable script", exact: true });
  const argsEditor = parameterEditor(card, "Arguments");
  const argumentsText = argsEditor.getByRole("textbox", { name: "Arguments", exact: true });
  const processorInput = page.locator('input[name="processors"]');
  await expect(argumentsText).toBeVisible();
  expect(await argumentsText.inputValue()).toContain('# Numeric count\ncount=2\n# Feature flag\n! feature=true');
  expect(await argumentsText.inputValue()).toContain('label="true"');
  expect(await argumentsText.inputValue()).toContain("! empty=null");

  await switchEditor(argsEditor, "Form");
  await expectParameterNames(argsEditor, ["count", "feature", "label", "empty", "options", "blank"]);
  await expect(argsEditor.getByRole("textbox", { name: "Value", exact: true }).nth(4)).toHaveValue('{"nested":[1,false,"x"]}');
  await expect(argsEditor.getByRole("checkbox", { name: "Enabled", exact: true }).nth(3)).not.toBeChecked();
  await expect(argsEditor.getByRole("textbox", { name: "Value", exact: true }).nth(5)).toHaveValue("");
  await argsEditor.getByRole("textbox", { name: "Value", exact: true }).nth(0).fill('"2"');
  await argsEditor.getByRole("textbox", { name: "Comment", exact: true }).nth(0).fill("Count kept as text");
  await argsEditor.getByRole("checkbox", { name: "Enabled", exact: true }).nth(1).check();
  await switchEditor(argsEditor, "Text");
  expect(await argumentsText.inputValue()).toContain('# Count kept as text\ncount="2"');
  expect(await argumentsText.inputValue()).toContain("# Feature flag\nfeature=true");

  const expected = initialFile().processors;
  const expectedArgs = structuredClone(initialArguments);
  expectedArgs[0] = { ...expectedArgs[0], value: "2", comment: "Count kept as text" };
  expectedArgs[1] = { ...expectedArgs[1], enabled: true };
  expected[0].params[1].value = expectedArgs;
  await expect.poll(async () => JSON.parse(await processorInput.inputValue())).toEqual(expected);

  const validText = await argumentsText.inputValue();
  const invalidText = 'count={"incomplete":';
  await argumentsText.fill(invalidText);
  await expect(argsEditor.getByRole("alert")).toBeVisible();
  await card.getByRole("button", { name: "Collapse Editable script", exact: true }).click();
  const save = page.getByRole("button", { name: "Save file", exact: true });
  expect(await save.evaluate((button) => (button.closest("form") as HTMLFormElement).checkValidity())).toBe(false);
  const savedInvalid = page.waitForRequest((request) => new URL(request.url()).pathname === "/v1/files" && request.method() === "POST", { timeout: 300 }).then(() => true, () => false);
  await save.click();
  expect(await savedInvalid).toBe(false);
  expect(api.saves).toHaveLength(0);
  await card.getByRole("button", { name: "Expand Editable script", exact: true }).click();
  await expect(argumentsText).toHaveValue(invalidText);
  await argumentsText.fill(validText);
  await expect(argsEditor.getByRole("alert")).toHaveCount(0);

  await save.click();
  await expect.poll(() => api.saves.length).toBe(1);
  await expect(page.getByText("File saved", { exact: true })).toBeVisible();
  expect(api.saves[0].processors).toEqual(expected);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Edit file", exact: true })).toBeVisible();
  await expect.poll(async () => JSON.parse(await processorInput.inputValue())).toEqual(expected);
  expect(await argumentsText.inputValue()).toContain('# Count kept as text\ncount="2"');
  await switchEditor(argsEditor, "Form");
  await expect(argsEditor.getByRole("textbox", { name: "Comment", exact: true }).nth(0)).toHaveValue("Count kept as text");
  await expect(argsEditor.getByRole("checkbox", { name: "Enabled", exact: true }).nth(1)).toBeChecked();
  await expect(argsEditor.getByRole("checkbox", { name: "Enabled", exact: true }).nth(3)).not.toBeChecked();
  await expect(argsEditor.getByRole("textbox", { name: "Value", exact: true }).nth(0)).toHaveValue('"2"');
  await expect(argsEditor.getByRole("textbox", { name: "Value", exact: true }).nth(4)).toHaveValue('{"nested":[1,false,"x"]}');
  await argsEditor.getByRole("textbox", { name: "Parameter name", exact: true }).first().scrollIntoViewIfNeeded();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(1);
  expect(issues).toEqual([]);
  expect(api.unexpectedRequests).toEqual([]);
  const screenshot = `/tmp/sandrone-parameter-editors-${testInfo.project.name}.png`;
  await page.screenshot({ path: screenshot, fullPage: false });
  await testInfo.attach("parameter-editors", { path: screenshot, contentType: "image/png" });
});
