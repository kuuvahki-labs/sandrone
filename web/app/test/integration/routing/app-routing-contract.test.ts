import { expect, it } from "vitest";

import productionRoutes from "~/routes";

import { integrationRouteEntries } from "./app-routing.test-data";

it("covers the public URL patterns with the corresponding production route modules", async () => {
  const configuredRoutes = await productionRoutes;
  const configuredModules = configuredRoutes.map(({ path, file, index }) => [index ? "/" : `/${path}`, file]);
  const integrationModules = integrationRouteEntries.map((route) => ["index" in route ? "/" : `/${route.path}`, route.file]);

  expect(configuredModules).toHaveLength(integrationModules.length);
  expect(configuredModules).toEqual(expect.arrayContaining(integrationModules));
});
