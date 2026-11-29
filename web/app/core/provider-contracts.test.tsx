import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  completeProjectSettings,
  defaultProjectSettings,
  defaultSettingsEnvelope,
  settingsUpdateFromView,
} from "~/features/settings/model/project-settings";
import type { ApiClient, SettingsEnvelope, SettingsUpdate } from "~/shared/api/client";

import { useNotice } from "./provider/use-notice";
import { useProjectSettings } from "./provider/use-project-settings";

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("useProjectSettings", () => {
  it("keeps traffic disabled until server settings load", async () => {
    const pending = deferred<SettingsEnvelope>();
    const client = { getSettings: vi.fn(() => pending.promise) } as unknown as ApiClient;
    const showNotice = vi.fn();
    const setLocaleMode = vi.fn();
    const { result } = renderHook(() => useProjectSettings({
      client,
      setLocaleMode,
      showNotice,
      t,
    }));

    expect(result.current.settingsLoaded).toBe(false);
    expect(result.current.effectiveSettings.subscriptions.auto_load_traffic).toBe(false);

    pending.resolve(defaultSettingsEnvelope({
      ...defaultProjectSettings,
      subscriptions: {
        ...defaultProjectSettings.subscriptions,
        auto_load_traffic: true,
      },
    }));
    await waitFor(() => expect(result.current.settingsLoaded).toBe(true));
    expect(result.current.effectiveSettings.subscriptions.auto_load_traffic).toBe(true);
  });

  it("applies server appearance and rolls back an optimistic failed save", async () => {
    const loaded = defaultSettingsEnvelope({
      ...defaultProjectSettings,
      appearance: { theme_mode: "light", locale: "en-US" },
    });
    const client = {
      getSettings: vi.fn().mockResolvedValue(loaded),
      updateSettings: vi.fn().mockRejectedValue(new Error("save failed")),
    } as unknown as ApiClient;
    const setLocaleMode = vi.fn();
    const showNotice = vi.fn();
    const { result } = renderHook(() => useProjectSettings({
      client,
      setLocaleMode,
      showNotice,
      t,
    }));
    await waitFor(() => expect(result.current.settingsLoaded).toBe(true));

    const changed = {
      ...result.current.settings,
      appearance: { theme_mode: "dark", locale: "zh-CN" } as const,
    };
    await act(async () => {
      await expect(result.current.updateSettings(settingsUpdateFromView(changed))).rejects.toThrow("save failed");
    });

    expect(result.current.effectiveSettings.appearance).toEqual(loaded.effective.appearance);
    expect(setLocaleMode).toHaveBeenLastCalledWith("en-US");
  });

  it("persists one global ignored warning rule and deduplicates repeated actions", async () => {
    const loaded = defaultSettingsEnvelope(defaultProjectSettings);
    const client = {
      getSettings: vi.fn().mockResolvedValue(loaded),
      updateSettings: vi.fn(async (update: SettingsUpdate) => defaultSettingsEnvelope(completeProjectSettings(update))),
    } as unknown as ApiClient;
    const setLocaleMode = vi.fn();
    const showNotice = vi.fn();
    const { result } = renderHook(() => useProjectSettings({
      client,
      setLocaleMode,
      showNotice,
      t,
    }));
    await waitFor(() => expect(result.current.settingsLoaded).toBe(true));
    const ignored = {
      code: "parse_unknown_field",
      field: "uri.query.mode",
      source: "uri-list",
    };

    await act(async () => {
      await result.current.ignoreWarning(ignored);
      await result.current.ignoreWarning(ignored);
    });

    expect(client.updateSettings).toHaveBeenCalledTimes(1);
    expect(client.updateSettings).toHaveBeenCalledWith(expect.objectContaining({
      subscriptions: {
        auto_load_traffic: false,
        ignored_warnings: [ignored],
      },
    }));
    expect(result.current.settings.subscriptions.ignored_warnings).toEqual([ignored]);
  });
});

const t = ((key: string) => key) as never;

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((resolvePromise) => {
    resolve = resolvePromise;
  });
  return { promise, resolve };
}

describe("useNotice", () => {
  it("keeps notices visible concurrently and dismisses each one independently", () => {
    vi.useFakeTimers();
    const { result } = renderHook(() => useNotice());

    act(() => {
      result.current.showNotice("Saved");
    });
    act(() => vi.advanceTimersByTime(1000));
    act(() => {
      result.current.showNotice("Request failed", "error");
    });

    expect(result.current.notices).toEqual([
      expect.objectContaining({ message: "Saved", severity: "success" }),
      expect.objectContaining({ message: "Request failed", severity: "error" }),
    ]);

    act(() => vi.advanceTimersByTime(1600));

    expect(result.current.notices).toEqual([
      expect.objectContaining({ message: "Request failed", severity: "error" }),
    ]);

    act(() => vi.advanceTimersByTime(1000));

    expect(result.current.notices).toEqual([]);
  });
});
