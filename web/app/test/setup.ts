import "@testing-library/jest-dom/vitest";

import { cleanup } from "@testing-library/react";
import { afterEach, vi } from "vitest";

import { resetApiSession } from "~/shared/storage/api-session";

Object.defineProperty(navigator, "languages", {
  configurable: true,
  value: ["zh-CN"],
});

Object.defineProperty(navigator, "language", {
  configurable: true,
  value: "zh-CN",
});

afterEach(() => {
  cleanup();
  localStorage.clear();
  resetApiSession();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
