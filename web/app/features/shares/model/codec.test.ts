import { describe, expect, it } from "vitest";

import { createTranslator } from "~/shared/i18n/context";

import { decodeShareLinkArgs, decodeShareLinkSettings, shareFromCreateResponse, sharesFromShareList } from "./codec";
import { formatLinkArgs, parseLinkArgs } from "./parse-link-args";

describe("share model codec", () => {
  it("preserves stored arguments that contain extra delimiters when editing", () => {
    const args = { "custom=key": " first\r\nsecond=✓ ", empty: "" };
    expect(decodeShareLinkArgs({ share: { id: "s1", link_args: args } })).toEqual(args);
    expect(parseLinkArgs(formatLinkArgs(args), createTranslator("en-US"))).toEqual(args);
    expect(decodeShareLinkArgs({ share: { id: "s1" } })).toEqual({});
    expect(() => decodeShareLinkArgs({ share: { id: "s1", link_args: { value: false } } })).toThrow();
  });

  it("maps a create response to the canonical default URL", () => {
    expect(shareFromCreateResponse({ share: {
      id: "sh_new",
      name: "mobile",
      target_kind: "subscription",
      target_name: "provider",
      target_format: "mihomo-proxies",
      public_filename: "mobile.yaml",
      format_filenames: { "mihomo-proxies": "mobile.yaml" },
      link_args: { enabled: "0", label: "a&b=c" },
      link_arg_enabled: { enabled: false },
    } }, "https://public.example/base/")).toEqual(expect.objectContaining({
      id: "sh_new",
      linkArgs: { enabled: "0", label: "a&b=c" },
      linkArgEnabled: { enabled: false },
      publicUrl: "https://public.example/base/s/sh_new/mobile.yaml?format=mihomo-proxies",
    }));
  });

  it("requires settings from the updated share and supports legacy enabled defaults", () => {
    expect(() => decodeShareLinkSettings({ ok: true }, "s1")).toThrow();
    expect(() => decodeShareLinkSettings({ share: { id: "s2" } }, "s1")).toThrow();
    expect(() => decodeShareLinkSettings({ share: { id: "s1", link_arg_enabled: { opt: "false" } } }, "s1")).toThrow();
    expect(decodeShareLinkSettings({ share: { id: "s1", link_args: { opt: "0" } } }, "s1"))
      .toEqual({ linkArgs: { opt: "0" }, linkArgEnabled: undefined });
    expect(decodeShareLinkSettings({ share: { id: "s1", updated_at: "2026-11-28T10:00:00Z" } }, "s1"))
      .toMatchObject({ updatedAt: "2026-11-28T10:00:00Z" });
  });

  it.each([
    [{ share: { public_filename: "mobile.txt" } }, "id"],
    [{ share: { id: "sh_new" } }, "public_filename"],
  ])("rejects a create response missing %s", (response, _field) => {
    expect(() => shareFromCreateResponse(response, "https://public.example")).toThrow(
      "Invalid create share response",
    );
  });

  it("maps share target kinds and public URLs", () => {
    expect(sharesFromShareList({ shares: [
      {
        id: "sh_123",
        name: "mobile",
        target_kind: "file",
        target_name: "default.yaml",
        public_filename: "shadowrocket.conf",
        link_args: { empty: "", ["__proto__"]: "literal" },
        created_at: "2026-07-01T01:02:03Z",
        updated_at: "2026-07-02T04:05:06Z",
      },
      {
        id: "sh_nodes",
        name: "nodes",
        target_kind: "subscription",
        target_name: "provider",
        target_format: "mihomo-proxies",
        public_filename: "mobile.yaml",
        format_filenames: {
          "uri-list": "mobile.txt",
          "mihomo-proxies": "mobile.yaml",
          "shadowrocket-proxies": "mobile.yaml",
          "sing-box-outbounds": "mobile.json",
          "json-nodes": "mobile.json",
        },
      },
    ] }, "https://example.com")).toEqual([
      expect.objectContaining({
        id: "sh_123",
        targetKind: "file",
        linkArgs: { empty: "", ["__proto__"]: "literal" },
        createdAt: "2026-07-01T01:02:03Z",
        updatedAt: "2026-07-02T04:05:06Z",
        status: "valid",
        publicUrl: "https://example.com/s/sh_123/shadowrocket.conf",
      }),
      expect.objectContaining({
        id: "sh_nodes",
        targetKind: "subscription",
        targetFormat: "mihomo-proxies",
        formatFilenames: {
          "uri-list": "mobile.txt",
          "mihomo-proxies": "mobile.yaml",
          "shadowrocket-proxies": "mobile.yaml",
          "sing-box-outbounds": "mobile.json",
          "json-nodes": "mobile.json",
        },
        status: "valid",
        publicUrl: "https://example.com/s/sh_nodes/mobile.yaml?format=mihomo-proxies",
      }),
    ]);
  });

  it("percent-encodes the filename as one path segment", () => {
    const [share] = sharesFromShareList({ shares: [{
      id: "unicode",
      name: "配置",
      target_kind: "file",
      target_name: "client",
      public_filename: "配置 ☁.conf",
    }] });

    expect(share.publicUrl).toBe("/s/unicode/%E9%85%8D%E7%BD%AE%20%E2%98%81.conf");
  });

  it("keeps legacy URLs when an older server omits presentation fields", () => {
    const [share] = sharesFromShareList({ shares: [{
      id: "legacy",
      target_kind: "subscription",
      target_name: "provider",
      target_format: "uri-list",
    }] }, "https://example.com");

    expect(share.publicUrl).toBe("https://example.com/s/legacy?format=uri-list");
    expect(share.formatFilenames).toEqual({});
    expect(share.linkArgs).toBeUndefined();
  });

  it("derives share status from valid time range", () => {
    const future = new Date(Date.now() + 60 * 60 * 1000).toISOString();
    const past = new Date(Date.now() - 60 * 60 * 1000).toISOString();
    const shares = sharesFromShareList({ shares: [
      { id: "future", target_kind: "file", target_name: "client", valid_from: future },
      { id: "expired", target_kind: "file", target_name: "client", valid_until: past },
      { id: "active", target_kind: "file", target_name: "client", valid_from: past, valid_until: future },
    ] });

    expect(shares.map((share) => [share.id, share.status])).toEqual([
      ["future", "upcoming"],
      ["expired", "expired"],
      ["active", "valid"],
    ]);
  });

  it("maps age encryption", () => {
    const [share] = sharesFromShareList({ shares: [{
      id: "encrypted",
      target_kind: "file",
      target_name: "client",
      age_recipient: "age1recipient",
    }] });
    expect(share).toMatchObject({
      ageRecipient: "age1recipient",
      status: "valid",
    });
  });
});
