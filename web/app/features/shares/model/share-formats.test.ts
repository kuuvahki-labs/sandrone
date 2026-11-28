import { describe, expect, it } from "vitest";

import { shareCopyFormats, shareUrlWithArgs, shareUrlWithFormat } from "./share-formats";

describe("share formats", () => {
  it("encodes only the selected argument values and preserves them when switching formats", () => {
    const url = shareUrlWithArgs("/s/mobile/old.txt?arg.skip=1&format=base64#install", {
      skip: "0", filter: "a+b & c=d", empty: "",
    }, ["skip"]);
    expect(shareUrlWithFormat(url, "uri-list", "new.txt")).toBe(
      "/s/mobile/new.txt?format=uri-list&arg.filter=a%2Bb+%26+c%3Dd&arg.empty=#install",
    );
    expect(shareUrlWithArgs("/s/mobile", { tailscale: "1" }, ["tailscale"])).toBe("/s/mobile");
  });

  it("exposes Base64 first and keeps json-nodes hidden", () => {
    expect(shareCopyFormats.map((entry) => entry.value)).toEqual([
      "base64",
      "uri-list",
      "mihomo-proxies",
      "sing-box-outbounds",
      "shadowrocket-proxies",
    ]);
  });

  it("selects Base64 while preserving the friendly filename and fragment", () => {
    expect(shareUrlWithFormat(
      "https://example.com/s/share/mobile.txt?format=uri-list#install",
      "base64",
      "mobile.txt",
    )).toBe("https://example.com/s/share/mobile.txt?format=base64#install");
  });

  it("adds a format to an absolute URL", () => {
    expect(shareUrlWithFormat("https://example.com/s/share", "uri-list")).toBe(
      "https://example.com/s/share?format=uri-list",
    );
  });

  it("replaces an existing format without leaving duplicates", () => {
    expect(shareUrlWithFormat(
      "https://example.com/s/share?format=json-nodes&token=abc&format=uri-list",
      "mihomo-proxies",
    )).toBe("https://example.com/s/share?format=mihomo-proxies&token=abc");
  });

  it("keeps a relative URL relative", () => {
    expect(shareUrlWithFormat("/s/share", "sing-box-outbounds")).toBe(
      "/s/share?format=sing-box-outbounds",
    );
  });

  it("preserves unrelated query parameters and a fragment", () => {
    expect(shareUrlWithFormat("/s/share?token=abc&format=json-nodes#install", "shadowrocket-proxies")).toBe(
      "/s/share?token=abc&format=shadowrocket-proxies#install",
    );
  });

  it("replaces the friendly filename with the selected format filename", () => {
    expect(shareUrlWithFormat(
      "https://example.com/s/sh_nodes/mobile.yaml?token=abc&format=mihomo-proxies#install",
      "shadowrocket-proxies",
      "mobile.yaml",
    )).toBe(
      "https://example.com/s/sh_nodes/mobile.yaml?token=abc&format=shadowrocket-proxies#install",
    );
  });

  it("percent-encodes a selected Unicode filename as one segment", () => {
    expect(shareUrlWithFormat(
      "/s/sh_nodes/mobile.yaml",
      "shadowrocket-proxies",
      "配置 ☁.yaml",
    )).toBe(
      "/s/sh_nodes/%E9%85%8D%E7%BD%AE%20%E2%98%81.yaml?format=shadowrocket-proxies",
    );
  });
});
