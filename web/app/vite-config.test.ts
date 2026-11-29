import { matchesGlob } from "node:path";

import { expect, it } from "vitest";

import viteConfig from "../vite.config";

it("forwards backend routes to the same local service as the health check", () => {
  const proxy = viteConfig.server?.proxy;
  const healthCheck = proxy?.["/healthz"];
  const target = typeof healthCheck === "string" ? healthCheck : healthCheck?.target;
  expect(target).toEqual(expect.any(String));
  for (const endpoint of ["/version", "/convert", "/s/", "/v1"]) {
    const route = proxy?.[endpoint];
    expect(typeof route === "string" ? route : route?.target, endpoint).toBe(target);
  }
});

it.each([
  ["app/shared/model.test.ts", "node"],
  ["app/shared/storage.dom.test.ts", "jsdom"],
  ["app/shared/component.test.tsx", "jsdom"],
])("runs %s only in %s", async (file, environment) => {
  const projects = await Promise.all(viteConfig.test?.projects ?? []);
  const matchingEnvironments = projects.flatMap((project) => {
    if (typeof project === "string" || typeof project === "function") return [];
    const settings = project.test;
    return settings?.include?.some((pattern) => matchesGlob(file, pattern))
      && !settings.exclude?.some((pattern) => matchesGlob(file, pattern))
      ? [settings.environment] : [];
  });

  expect(matchingEnvironments).toEqual([environment]);
});
