import { afterEach, vi } from "vitest";

Object.defineProperty(navigator, "languages", {
  configurable: true,
  value: ["en-US"],
});

Object.defineProperty(navigator, "language", {
  configurable: true,
  value: "en-US",
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});
