import { describe, expect, it } from "vitest";

import { persistedResourceActionBlocker } from "./persisted-resource-actions";

describe("persisted resource actions", () => {
  it("prioritizes loading, then saving, then dirty state", () => {
    expect(persistedResourceActionBlocker({ dirty: false, loading: false, saving: false })).toBeNull();
    expect(persistedResourceActionBlocker({ dirty: true, loading: false, saving: false })).toBe("dirty");
    expect(persistedResourceActionBlocker({ dirty: true, loading: false, saving: true })).toBe("saving");
    expect(persistedResourceActionBlocker({ dirty: true, loading: true, saving: true })).toBe("loading");
  });
});
