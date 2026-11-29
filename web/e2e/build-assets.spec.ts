import { brotliDecompressSync } from "node:zlib";

import { expect, test } from "@playwright/test";

test("applies the saved color scheme and links working icons before hydration", async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop", "Both projects use the same production build.");
  await page.addInitScript(() => localStorage.setItem("sandrone.theme.mode", "light"));
  await page.route("**/assets/*.js", (route) => route.abort());
  await page.goto("/");

  await expect(page.locator("html")).toHaveAttribute("data-mui-color-scheme", "light");
  const icons = await page.locator('link[rel="icon"]').evaluateAll(
    (links) => links.map((link) => (link as HTMLLinkElement).href),
  );
  expect(icons.length).toBeGreaterThan(0);
  for (const url of icons) {
    const icon = await page.request.get(url);
    expect(icon.ok(), url).toBe(true);
    expect(icon.headers()["content-type"], url).toMatch(/^image\//u);
  }
});

test("serves a lossless Brotli variant of a generated stylesheet", async ({ request }, testInfo) => {
  test.skip(testInfo.project.name !== "desktop", "Both projects use the same production build.");
  const index = await request.get("/");
  expect(index.ok()).toBe(true);
  const asset = (await index.text()).match(/href="(\/assets\/[^"]+\.css)"/u)?.[1];
  expect(asset, "generated stylesheet referenced by the production HTML").toBeDefined();

  const [original, compressed] = await Promise.all([
    request.get(asset!),
    request.get(`${asset}.br`),
  ]);
  expect(original.ok()).toBe(true);
  expect(compressed.ok()).toBe(true);
  const body = await compressed.body();
  // Playwright already decodes the variant when the preview server labels it as Brotli.
  const decoded = compressed.headers()["content-encoding"] === "br" ? body : brotliDecompressSync(body);
  expect(decoded.equals(await original.body())).toBe(true);
});
