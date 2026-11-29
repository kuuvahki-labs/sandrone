import { expect, test } from "@playwright/test";

import type { FileSpecInput } from "~/shared/api/client";
import { parametersFromValues } from "~/shared/parameters/model";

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

test("keeps script defaults in the original file editor and clients store only their overrides", async ({ page }, testInfo) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const files = new Map<string, FileSpecInput>(["client.txt", "other.txt", "general.js"].map((name) => [name, { name, kind: "static", source: { type: "inline", content: "fixture" }, processors: [] }]));
  await page.addInitScript(() => {
    localStorage.setItem("sandrone.locale", "en-US");
    localStorage.setItem("sandrone.publicBaseUrl", window.location.origin);
  });
  await page.route("**/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path === "/v1/files") {
      if (request.method() === "POST") {
        const file = request.postDataJSON() as FileSpecInput;
        files.set(file.name, file);
        await route.fulfill({ json: { ok: true } });
      } else await route.fulfill({ json: { items: [...files.values()].map(({ name, kind, display_name, processors }) => ({ name, target: kind, display_name, type: "inline", processor_count: processors?.length ?? 0 })) } });
      return;
    }
    if (path.startsWith("/v1/files/")) {
      const file = files.get(decodeURIComponent(path.slice("/v1/files/".length)));
      await route.fulfill({ status: file ? 200 : 404, json: file ?? { error: { message: "missing" } } });
      return;
    }
    if (path === "/v1/settings") { await route.fulfill({ json: { settings, effective: settings, overrides: {}, restart_required: [] } }); return; }
    if (path === "/v1/capabilities/ui") { await route.fulfill({ json: { features: [] } }); return; }
    if (path === "/v1/subscriptions" || path === "/v1/capabilities/formats") { await route.fulfill({ json: { items: [] } }); return; }
    errors.push(`${request.method()} ${path}`);
    await route.abort();
  });
  await page.route("**/version", (route) => route.fulfill({ json: { name: "sandrone", version: "test" } }));
  await page.route("**/healthz", (route) => route.fulfill({ body: "ok" }));
  async function chooseFileType(label: string) {
    await page.getByRole("combobox", { name: "File type", exact: true }).click();
    await page.getByRole("option", { name: label, exact: true }).click();
  }
  await page.goto("/files");
  await page.getByRole("button", { name: "New file", exact: true }).click();
  await page.getByRole("menuitem", { name: "Local file", exact: true }).click();
  await page.getByRole("textbox", { name: "Name", exact: true }).fill("code.js");
  await expect(page.getByRole("combobox", { name: "File type", exact: true })).toHaveText("Script");
  await expect(page.getByRole("textbox", { name: "Default arguments", exact: true })).toBeVisible();
  await page.getByRole("textbox", { name: "Content", exact: true }).fill("function main(input) { return input; }");
  const contentEditor = page.locator("[data-highlighted-textarea]").filter({ has: page.getByRole("textbox", { name: "Content", exact: true }) });
  async function expectJavaScriptHighlight() {
    const keyword = contentEditor.locator(".token.keyword").first();
    await expect(keyword).toHaveText("function");
    await expect(keyword).toBeVisible();
    const colors = await keyword.evaluate((element) => ({ token: getComputedStyle(element).color, plain: getComputedStyle(element.closest("code")!).color }));
    expect(colors.token).not.toBe(colors.plain);
  }
  await expectJavaScriptHighlight();
  await page.getByRole("button", { name: "Expand editor", exact: true }).click();
  await expectJavaScriptHighlight();
  await page.keyboard.press("Escape");
  await page.getByRole("textbox", { name: "Default arguments", exact: true }).fill("# Common\nport=7890\n! paused=false");
  await chooseFileType("General");
  await expect(contentEditor.locator(".token:not(.plain)")).toHaveCount(0);
  await expect(page.getByRole("textbox", { name: "Default arguments", exact: true })).toHaveCount(0);
  await chooseFileType("Script");
  await expectJavaScriptHighlight();
  await expect(page.getByRole("textbox", { name: "Default arguments", exact: true })).toHaveValue("# Common\nport=7890\n! paused=false");
  await page.getByRole("button", { name: "Save file", exact: true }).click();
  await expect(page).toHaveURL(/\/files\/code\.js\/edit$/);
  expect(files.get("code.js")?.kind).toBe("script");
  expect(files.get("code.js")?.args).toEqual([{ key: "port", value: 7890, enabled: true, comment: "Common" }, { key: "paused", value: false, enabled: false }]);
  await page.goto("/files");
  await page.getByRole("button", { name: "Filter by Script", exact: true }).click();
  await expect(page.getByRole("button", { name: "Edit: code.js", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Edit: general.js", exact: true })).toHaveCount(0);
  async function reference(name: string, override: string) {
    await page.goto(`/files/${name}/edit`);
    const add = page.getByRole("button", { name: "Add processor", exact: true });
    await expect(add).toHaveText("Add");
    await add.click();
    await page.getByRole("button", { name: "File", exact: true }).click();
    const select = page.getByRole("combobox", { name: "File", exact: true });
    await select.selectOption("code.js");
    await expect(select.getByRole("option", { name: "general.js", exact: true })).toHaveCount(0);
    if (override) await page.getByRole("textbox", { name: "Arguments", exact: true }).fill(override);
    const saved = page.waitForResponse((response) => response.url().endsWith("/v1/files") && response.request().method() === "POST");
    await page.getByRole("button", { name: "Save file", exact: true }).click();
    await saved;
  }
  await reference("client.txt", "# Client\nport=7891\n! unused=false");
  const first = structuredClone(files.get("client.txt"));
  expect(first?.processors).toEqual([{ type: "script", stage: "file", params: parametersFromValues({ source: { type: "file", name: "code.js" }, args: [{ key: "port", value: 7891, enabled: true, comment: "Client" }, { key: "unused", value: false, enabled: false }] }) }]);
  await reference("other.txt", "");
  const second = structuredClone(files.get("other.txt"));
  await page.goto("/files/code.js/edit");
  await page.getByRole("textbox", { name: "Default arguments", exact: true }).fill("# Revised\nport=7892\n! paused=false");
  const savedDefaults = page.waitForResponse((response) => response.url().endsWith("/v1/files") && response.request().method() === "POST");
  await page.getByRole("button", { name: "Save file", exact: true }).click();
  await savedDefaults;
  expect(files.get("client.txt")).toEqual(first);
  expect(files.get("other.txt")).toEqual(second);
  await page.reload();
  await expectJavaScriptHighlight();
  await expect(page.getByRole("textbox", { name: "Default arguments", exact: true })).toHaveValue("# Revised\nport=7892\n! paused=false");
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
  const screenshot = `/tmp/sandrone-script-defaults-${testInfo.project.name}.png`;
  await page.screenshot({ path: screenshot, fullPage: false, animations: "disabled", caret: "hide" });
  await testInfo.attach("script-defaults", { path: screenshot, contentType: "image/png" });
  await page.goto("/files/client.txt/edit");
  await expect(page.getByRole("textbox", { name: "Arguments", exact: true })).toHaveValue("# Client\nport=7891\n! unused=false");
  expect(errors).toEqual([]);
});
