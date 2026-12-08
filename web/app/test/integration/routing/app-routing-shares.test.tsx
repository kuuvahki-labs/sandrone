import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  installDefaultFetchMock,
  jsonResponse,
  remoteSubscriptionDefinition,
  renderApp,
  resourceListResponse,
  resources,
  uiCapabilities,
} from "./app-routing.test-data";

describe("React Router app share and delete workflows", () => {
  let originalClipboardDescriptor: PropertyDescriptor | undefined;

  beforeEach(installDefaultFetchMock);
  afterEach(() => {
    window.history.replaceState({}, "", "/");
    if (originalClipboardDescriptor) {
      Object.defineProperty(navigator, "clipboard", originalClipboardDescriptor);
    } else {
      Reflect.deleteProperty(navigator, "clipboard");
    }
    originalClipboardDescriptor = undefined;
  });

  it("uses a confirmation dialog for destructive resource deletes", async () => {
    const user = userEvent.setup();
    renderApp("/subscriptions");

    await screen.findByRole("heading", { name: "我的订阅" });
    await user.click(screen.getByRole("button", { name: "provider 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "删除" }));

    expect(document.querySelector(".dialog-backdrop")).not.toBeInTheDocument();
    expect(document.querySelector(".dialog")).not.toBeInTheDocument();
    const dialog = screen.getByRole("dialog", { name: "删除“provider”？" });
    expect(dialog).toHaveTextContent("不会级联删除");
    expect(within(dialog).getByRole("button", { name: "删除“provider”" })).toHaveTextContent("删除");
  });

  it("views share details from the list, refreshes on edit and saves fields together", async () => {
    const user = userEvent.setup();
    const defaultFetch = fetch;
    const stored: Record<string, unknown> = {
      ...resources.shares[0],
      public_filename: "mobile",
      target_kind: "subscription", target_name: "provider", target_format: "base64",
      valid_from: "2025-01-01T00:00:15.123456Z",
      valid_until: "2027-01-01T00:00:00Z",
      age_recipient: "age1saved",
      args: [{ key: "feature", value: "0", enabled: true }],
    };
    let failLoad = true;
    let failSave = true;
    const patches: Record<string, unknown>[] = [];
    let listReads = 0;
    let detailReads = 0;
    vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input) === "/v1/shares") {
        listReads += 1;
        return jsonResponse({ shares: [stored] });
      }
      if (String(input) === "/v1/shares/sh_123") {
        if (init?.method === "PATCH") {
          const body = JSON.parse(String(init.body));
          patches.push(body);
          if (failSave) return jsonResponse({ error: { code: "invalid_argument", message: "save failed" } }, { status: 400 });
          Object.assign(stored, body, { public_filename: "renamed.json" });
        } else {
          detailReads += 1;
          if (failLoad) return jsonResponse({ error: { code: "unavailable", message: "load failed" } }, { status: 503 });
        }
        return jsonResponse({ share: stored });
      }
      return defaultFetch(input, init);
    }));
    renderApp("/shares");
    await user.click(await screen.findByRole("button", { name: "查看详情：mobile" }));
    const details = within(screen.getByRole("dialog", { name: "分享详情" }));
    expect(details.getByRole("textbox", { name: "名称" })).toBeDisabled();
    expect(details.getByRole("textbox", { name: "分享参数" })).toHaveValue("feature=0");
    expect(details.getByRole("button", { name: "复制链接" })).toBeEnabled();
    expect(detailReads).toBe(0);

    await user.click(details.getByRole("button", { name: "编辑" }));
    expect(await details.findByRole("alert")).toHaveTextContent("load failed");
    expect(details.getByRole("button", { name: "复制链接" })).toBeEnabled();
    expect(details.getByRole("textbox", { name: "名称" })).toBeDisabled();

    stored.args = [{ key: "feature", value: "1", enabled: true }];
    failLoad = false;
    await user.click(details.getByRole("button", { name: "编辑" }));
    await waitFor(() => expect(details.getByRole("textbox", { name: "名称" })).toBeEnabled());
    const name = details.getByRole("textbox", { name: "名称" });
    expect(details.getByRole("textbox", { name: "分享参数" })).toHaveValue("feature=1");
    await user.clear(name);
    await user.type(name, "renamed.json");
    await user.selectOptions(details.getByRole("combobox", { name: "默认输出格式" }), "sing-box-outbounds");
    await user.clear(details.getByLabelText("失效时间"));
    await user.clear(details.getByRole("textbox", { name: "age X25519 加密公钥" }));
    await user.click(details.getByRole("button", { name: "表单" }));
    await user.click(details.getByRole("checkbox", { name: "启用" }));
    expect(patches).toHaveLength(0);
    const readsBeforeSave = { listReads, detailReads };
    await user.click(details.getByRole("button", { name: "保存" }));
    expect(await details.findByRole("alert")).toHaveTextContent("save failed");
    expect(name).toHaveValue("renamed.json");
    expect(details.getByRole("checkbox", { name: "启用" })).not.toBeChecked();
    expect(stored.name).toBe("mobile");
    expect(stored.age_recipient).toBe("age1saved");
    failSave = false;
    await user.click(details.getByRole("button", { name: "保存" }));
    const fullUrl = `${window.location.origin}/s/sh_123/renamed.json?format=sing-box-outbounds`;
    await waitFor(() => expect(details.getByText(fullUrl)).toBeVisible());
    expect(patches).toHaveLength(2);
    expect(patches[1]).toEqual({
      name: "renamed.json",
      target_format: "sing-box-outbounds", age_recipient: "", valid_until: "",
      args: [{ key: "feature", value: "1", enabled: false }],
    });
    expect({ listReads, detailReads }).toEqual(readsBeforeSave);
    expect(stored.valid_from).toBe("2025-01-01T00:00:15.123456Z");
    expect(await details.findByRole("img", { name: "renamed.json 的分享链接二维码" })).toBeVisible();
    await user.click(details.getByRole("button", { name: "取消" }));
    await user.click(screen.getByRole("button", { name: "查看详情：renamed.json" }));
    const reopened = within(screen.getByRole("dialog", { name: "分享详情" }));
    expect(await reopened.findByRole("textbox", { name: "名称" })).toHaveValue("renamed.json");
    expect(reopened.getByRole("textbox", { name: "分享参数" })).toHaveValue("! feature=1");
  });

  it("generates and copies a fully encoded convert URL without executing it", async () => {
    const user = userEvent.setup();
    const writeText = vi.fn(async () => undefined);
    originalClipboardDescriptor = Object.getOwnPropertyDescriptor(navigator, "clipboard");
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    renderApp("/shares");

    await screen.findByRole("heading", { level: 2, name: "分享" });
    await user.click(screen.getByRole("button", { name: "转换链接" }));
    const dialog = screen.getByRole("dialog", { name: "生成转换链接" });
    const sourceURL = "https://subscription.example/nodes?token=a+b&name=HK#primary";
    await user.type(within(dialog).getByRole("textbox", { name: "远程订阅 URL" }), sourceURL);
    const copyButton = within(dialog).getByRole("button", { name: "复制完整链接" });
    await waitFor(() => expect(copyButton).toBeEnabled());
    await user.click(copyButton);

    const expected = `${window.location.origin}/convert?url=https%3A%2F%2Fsubscription.example%2Fnodes%3Ftoken%3Da%2Bb%26name%3DHK%23primary&to_format=base64`;
    expect(writeText).toHaveBeenCalledWith(expected);
    const requests = vi.mocked(fetch).mock.calls.map(([input]) => String(input));
    expect(requests).toContain("/v1/capabilities/formats");
    expect(requests.some((url) => url.startsWith("/convert?"))).toBe(false);

    await user.click(within(dialog).getByRole("button", { name: "取消" }));
    await user.click(screen.getByRole("button", { name: "转换链接" }));
    expect(screen.getByRole("textbox", { name: "远程订阅 URL" })).toHaveValue("");
  });

  it("creates a subscription share after navigating from the list to its editor", async () => {
    const user = userEvent.setup();
    window.history.replaceState({}, "", "/subscriptions");
    const requests: Array<{ url: string; init?: RequestInit }> = [];
    vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      requests.push({ url, init });
      const resourceResponse = resourceListResponse(url, resources, init);
      if (resourceResponse) return resourceResponse;
      if (url.endsWith("/v1/shares") && init?.method === "POST") {
        return jsonResponse({
          share: {
            id: "sh_provider",
            name: "provider",
            target_kind: "subscription",
            target_name: "provider",
            target_format: "base64",
            public_filename: "provider.txt",
          },
        }, { status: 201 });
      }
      if (url.includes("/v1/subscriptions/provider")) {
        return jsonResponse(remoteSubscriptionDefinition);
      }
      if (url === "/v1/capabilities/ui") {
        return jsonResponse(uiCapabilities);
      }
      return jsonResponse({ ok: true }, { status: init?.method === "POST" ? 201 : 200 });
    }));
    const { router } = renderApp("/subscriptions");

    await screen.findByRole("heading", { name: "我的订阅" });
    await user.click(screen.getByRole("button", { name: "编辑：provider" }));
    expect(await screen.findByRole("heading", { name: "编辑订阅" })).toBeInTheDocument();
    expect(await screen.findByRole("group", { name: "处理器 入口重命名" })).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/subscriptions/remote/provider/edit");

    await user.click(screen.getByRole("button", { name: "分享订阅" }));
    const sheet = screen.getByRole("dialog", { name: "创建分享链接" });
    expect(within(sheet).getByRole("textbox", { name: "名称" })).toHaveValue("provider");
    expect(within(sheet).getByRole("textbox", { name: "分享目标" })).toHaveValue("provider");
    const formatSelect = within(sheet).getByRole("combobox", { name: "默认输出格式" });
    expect(formatSelect).toHaveValue("base64");
    expect(within(formatSelect).getAllByRole("option").map((option) => option.getAttribute("value"))).toEqual([
      "base64",
      "uri-list",
      "mihomo-proxies",
      "sing-box-outbounds",
      "shadowrocket-proxies",
    ]);
    expect(within(formatSelect).queryByRole("option", { name: "json-nodes" })).not.toBeInTheDocument();
    await user.click(within(sheet).getByRole("button", { name: "保存分享链接" }));

    const post = requests.find((request) => request.url.endsWith("/v1/shares") && request.init?.method === "POST");
    expect(post).toBeDefined();
    const body = JSON.parse(String(post?.init?.body));
    expect(body).toMatchObject({
      name: "provider",
      target_kind: "subscription",
      target_name: "provider",
      target_format: "base64",
      meta: { ui: "web" },
    });
    expect(window.location.pathname).toBe("/subscriptions");
    expect(router.state.location.pathname).toBe("/subscriptions/remote/provider/edit");
    const result = await screen.findByRole("dialog", { name: "分享链接已创建" });
    expect(within(result).getByText(
      `${window.location.origin}/s/sh_provider/provider.txt?format=base64`,
    )).toBeInTheDocument();
  });

  it("opens a prefilled share sheet from file list actions", async () => {
    const user = userEvent.setup();
    window.history.replaceState({}, "", "/files");
    const requests: Array<{ url: string; init?: RequestInit }> = [];
    vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      requests.push({ url, init });
      const resourceResponse = resourceListResponse(url, resources, init);
      if (resourceResponse) return resourceResponse;
      if (url.endsWith("/v1/shares") && init?.method === "POST") {
        return jsonResponse({
          share: {
            id: "sh_default",
            name: "default.yaml",
            target_kind: "file",
            target_name: "default.yaml",
            public_filename: "default.yaml",
          },
        }, { status: 201 });
      }
      return jsonResponse({ ok: true }, { status: init?.method === "POST" ? 201 : 200 });
    }));
    const { router } = renderApp("/files");

    await screen.findByRole("heading", { name: "我的文件" });
    await user.click(screen.getByRole("button", { name: "default.yaml 更多操作" }));
    await user.click(screen.getByRole("menuitem", { name: "分享文件" }));
    const sheet = screen.getByRole("dialog", { name: "创建分享链接" });
    expect(within(sheet).getByRole("textbox", { name: "名称" })).toHaveValue("default.yaml");
    expect(within(sheet).getByRole("textbox", { name: "分享目标" })).toHaveValue("default.yaml");
    expect(within(sheet).queryByRole("combobox", { name: "默认输出格式" })).not.toBeInTheDocument();

    await user.click(within(sheet).getByRole("button", { name: "1天" }));
    await user.click(within(sheet).getByRole("button", { name: "保存分享链接" }));

    const post = requests.find((request) => request.url.endsWith("/v1/shares") && request.init?.method === "POST");
    expect(post).toBeDefined();
    const body = JSON.parse(String(post?.init?.body));
    expect(body).toMatchObject({
      name: "default.yaml",
      target_kind: "file",
      target_name: "default.yaml",
      content_type: "application/octet-stream",
      meta: { ui: "web" },
    });
    expect(body).not.toHaveProperty("target_format");
    expect(Date.parse(String(body.valid_until))).toBeGreaterThan(Date.now());
    expect(window.location.pathname).toBe("/files");
    expect(router.state.location.pathname).toBe("/files");
    const result = await screen.findByRole("dialog", { name: "分享链接已创建" });
    expect(within(result).getByText(
      `${window.location.origin}/s/sh_default/default.yaml`,
    )).toBeInTheDocument();
  });

});
