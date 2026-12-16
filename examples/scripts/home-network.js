/*
 * home-network.js
 *
 * 多客户端（Mihomo / sing-box v1.14.4 / Shadowrocket）静态家庭网络分流
 * file-stage 脚本，按参数在渲染时切换（与 tailscale-native.js 同链时放在其后，
 * 与原生 Tailscale 互斥：在家用 home_network=1、tailscale=0，外出用 home_network=0、tailscale=1）：
 *
 * - sing-box：本地域名、ts.net 及可用直连域名规则集（默认 private、cn）经家庭 DNS
 *   返回真实 IP，Tailnet 与可选家庭网段绕过 TUN 并直连；境外域名保留 FakeIP 与远程 DoH。
 * - Mihomo：本地域名、ts.net 加入 fake-ip-filter，连同可用直连域名规则集在
 *   nameserver-policy 中指向家庭 DNS（#DIRECT），排除并直连 Tailnet 与可选家庭网段。
 * - Shadowrocket：合并 always-real-ip、skip-proxy 与 tun-excluded-routes，将主
 *   dns-server 设为家庭 DNS（保留 proxy-dns-server 与远程代理规则），前置直连与防空规则。
 *
 * 参数（input.args）：
 *   home_network                  可选，启用开关；字符串 "1" 启用，默认关闭（其他值或缺省不修改文件，可用 ?arg.home_network=1 按请求启用）
 *   dns_server=192.0.2.1          必填（启用时），家庭 DNS 的 IPv4 或 IPv6 地址
 *   home_cidrs=192.0.2.0/24       可选，额外家庭网段，默认空（默认模板已排除并直连 RFC 1918 私网；非标网段可传单 CIDR、逗号分隔、数组或 JSON 数组）
 *   rule_sets=private,cn          可选，经家庭 DNS 解析的域名规则集名，默认 private,cn（可传逗号分隔、数组或 JSON 数组；传 [] 禁用）
 */

const SCRIPT_NAME = "home-network.js";
const BLOCKED_ADDRESSES = ["0.0.0.0/8", "::/128"];
const TAILSCALE_ADDRESSES = ["100.64.0.0/10", "fd7a:115c:a1e0::/48"];
const SING_BOX_HOME_SUFFIXES = ["lan", "localdomain", "home.arpa", "internal", "ts.net"];
const MIHOMO_LOCAL_SUFFIXES = ["+.lan", "+.local", "+.home.arpa", "+.internal", "+.ts.net"];
const SHADOWROCKET_REAL_IP = [
  "lan", "*.lan", "local", "*.local", "home.arpa", "*.home.arpa",
  "internal", "*.internal", "ts.net", "*.ts.net"
];
const DEFAULT_DIRECT_RULE_SETS = ["private", "cn"];

const ADAPTERS = {
  mihomo: applyMihomo,
  "sing-box": applySingBox,
  shadowrocket: applyShadowrocket
};

function main(input, api) {
  if (!isObject(input) || !isObject(input.args) || input.args.home_network !== "1") return input;
  if (input.stage !== "file" || !isObject(input.file) || typeof input.file.content !== "string") {
    throw new Error(SCRIPT_NAME + " requires file-stage text input");
  }
  const apply = ADAPTERS[input.file.kind];
  if (!apply) throw new Error(SCRIPT_NAME + " does not support file kind: " + input.file.kind);

  input.file.content = apply(input.file.content, readArgs(input.args, api), api);
  return input;
}

function readArgs(raw, api) {
  const server = typeof raw.dns_server === "string" ? raw.dns_server.trim() : "";
  if (!parseIP(server)) throw new Error(SCRIPT_NAME + " dns_server must be an IPv4 or IPv6 address");

  const cidrs = unique(readStringList(raw.home_cidrs, "home_cidrs", api).map(normalizeCIDR));
  const hasRuleSets = raw.rule_sets !== undefined && raw.rule_sets !== null && String(raw.rule_sets).trim() !== "";
  const ruleSets = hasRuleSets ? readStringList(raw.rule_sets, "rule_sets", api) : DEFAULT_DIRECT_RULE_SETS.slice();
  return { server, cidrs, directCidrs: unique(cidrs.concat(TAILSCALE_ADDRESSES)), ruleSets };
}

function readStringList(value, name, api) {
  if (value === undefined || value === null || value === "") return [];
  if (typeof value === "string") {
    const text = value.trim();
    if (!text) return [];
    value = text.startsWith("[") ? api.json.parse(text) : text.split(",");
  }
  if (!Array.isArray(value) || value.some((item) => typeof item !== "string" || !item.trim())) {
    throw new Error(SCRIPT_NAME + " " + name + " must be a string or an array of non-empty strings");
  }
  return unique(value.map((item) => item.trim()));
}

function applySingBox(content, args, api) {
  const doc = api.json.parse(content);
  if (!isObject(doc) || !isObject(doc.dns) || !isObject(doc.route)) {
    throw new Error(SCRIPT_NAME + " sing-box requires dns and route objects");
  }
  const servers = objectArray(doc.dns.servers, "dns.servers");
  const dnsRules = objectArray(doc.dns.rules ?? [], "dns.rules");
  const routeRules = objectArray(doc.route.rules ?? [], "route.rules");
  const routeRuleSets = objectArray(doc.route.rule_set ?? [], "route.rule_set");
  const endpoints = objectArray(doc.endpoints ?? [], "endpoints");
  const inbounds = objectArray(doc.inbounds ?? [], "inbounds");

  if (endpoints.some((ep) => ep.type === "tailscale" || ep.tag === "ts-ep")
      || servers.some((srv) => srv.type === "tailscale" || srv.tag === "ts-dns")) {
    throw new Error(SCRIPT_NAME + " sing-box cannot combine home_network=1 with native Tailscale");
  }

  const fakeTags = new Set(servers.filter((s) => s.type === "fakeip" && typeof s.tag === "string").map((s) => s.tag));
  const localTags = new Set(servers.filter((s) => s.type === "local" && typeof s.tag === "string").map((s) => s.tag));
  const directRuleSets = collectSingBoxRuleSets(args.ruleSets, routeRuleSets, dnsRules, routeRules);

  doc.dns.servers = servers.filter((s) => s.tag !== "dns-home").concat([{ type: "udp", tag: "dns-home", server: args.server }]);
  const cleanDNSRules = dnsRules.filter((r) => r.server !== "dns-home");

  let localIdx = cleanDNSRules.findIndex((r) => (localTags.has(r.server) || r.server === "dns-local") && hasItem(r.domain_regex, "^[^.]+$"));
  if (localIdx < 0) localIdx = cleanDNSRules.findIndex((r) => fakeTags.has(r.server));
  cleanDNSRules.splice(localIdx < 0 ? cleanDNSRules.length : localIdx, 0, {
    domain_regex: ["^[^.]+$"],
    domain_suffix: SING_BOX_HOME_SUFFIXES,
    action: "route",
    server: "dns-home"
  });

  if (directRuleSets.length) {
    const fakeIdx = cleanDNSRules.findIndex((r) => fakeTags.has(r.server));
    cleanDNSRules.splice(fakeIdx < 0 ? cleanDNSRules.length : fakeIdx, 0, {
      rule_set: directRuleSets,
      action: "route",
      server: "dns-home"
    });
  }
  doc.dns.rules = cleanDNSRules;

  const cleanRouteRules = routeRules.filter((r) => !isOwnedSingBoxRouteRule(r, args.directCidrs));
  const hijackIdx = cleanRouteRules.findIndex((r) => r.action === "hijack-dns");
  const fallbackIdx = cleanRouteRules.findIndex((r) => r.clash_mode !== undefined || r.outbound !== undefined);
  const insertIdx = hijackIdx >= 0 ? hijackIdx + 1 : (fallbackIdx >= 0 ? fallbackIdx : cleanRouteRules.length);

  const injected = [
    { domain_suffix: ["ts.net"], action: "resolve", server: "dns-home", strategy: "ipv4_only" }
  ];
  if (directRuleSets.length) {
    injected.push({ rule_set: directRuleSets, action: "resolve", server: "dns-home", strategy: "ipv4_only" });
  }
  injected.push(
    { ip_cidr: BLOCKED_ADDRESSES, action: "reject" },
    { ip_cidr: args.directCidrs, action: "route", outbound: "direct" }
  );
  cleanRouteRules.splice(insertIdx, 0, ...injected);
  doc.route.rules = cleanRouteRules;

  const tun = selectSingBoxOptionalTun(inbounds);
  if (tun) {
    const excluded = tun.route_exclude_address ?? [];
    if (!isStringArray(excluded)) {
      throw new Error(SCRIPT_NAME + " sing-box TUN route_exclude_address must be an array of strings");
    }
    tun.route_exclude_address = unique(excluded.concat(args.directCidrs));
  }
  return api.json.stringify(doc);
}

function isOwnedSingBoxRouteRule(rule, directCidrs) {
  if (rule.server === "dns-home") return true;
  if (rule.action === "reject" && Object.keys(rule).length === 2 && sameSet(rule.ip_cidr, BLOCKED_ADDRESSES)) return true;
  return rule.action === "route" && rule.outbound === "direct" && Object.keys(rule).length === 3
    && Array.isArray(rule.ip_cidr) && (sameSet(rule.ip_cidr, directCidrs) || TAILSCALE_ADDRESSES.every((c) => rule.ip_cidr.includes(c)));
}

function selectSingBoxOptionalTun(inbounds) {
  const tun = inbounds.filter((inb) => inb.type === "tun");
  const tagged = inbounds.filter((inb) => inb.tag === "tun-in");
  if (tagged.some((inb) => inb.type !== "tun")) throw new Error(SCRIPT_NAME + " sing-box inbound tagged tun-in must have type tun");
  if (tun.length > 1 || tagged.length > 1) throw new Error(SCRIPT_NAME + " sing-box found ambiguous TUN inbounds");
  return tun[0] ?? null;
}

function collectSingBoxRuleSets(candidates, routeRuleSets, dnsRules, routeRules) {
  const available = new Set();
  routeRuleSets.forEach((item) => { if (typeof item.tag === "string" && item.tag) available.add(item.tag); });
  const scan = (rules) => rules.forEach((rule) => {
    if (!isObject(rule)) return;
    [].concat(rule.rule_set ?? []).forEach((tag) => { if (typeof tag === "string" && tag) available.add(tag); });
    if (Array.isArray(rule.rules)) scan(rule.rules);
  });
  scan(dnsRules);
  scan(routeRules);
  return candidates.filter((tag) => available.has(tag));
}

function applyMihomo(content, args, api) {
  const doc = api.yaml.parse(content);
  if (!isObject(doc) || !isObject(doc.dns)) throw new Error(SCRIPT_NAME + " Mihomo document requires a dns object");
  const proxies = doc.proxies ?? [];
  if (!Array.isArray(proxies) || proxies.some((p) => !isObject(p))) {
    throw new Error(SCRIPT_NAME + " Mihomo document requires proxies to be an array of objects");
  }
  if (proxies.some((p) => p.type === "tailscale")) {
    throw new Error(SCRIPT_NAME + " Mihomo cannot combine home_network=1 with native Tailscale");
  }
  if (doc.dns.enable === false) throw new Error(SCRIPT_NAME + " Mihomo requires dns.enable not to be false");
  if (doc.dns["fake-ip-filter-mode"] === "rule") throw new Error(SCRIPT_NAME + " Mihomo does not support fake-ip-filter-mode=rule");
  if (!isStringArray(doc.rules)) throw new Error(SCRIPT_NAME + " Mihomo document requires rules to be an array of strings");
  if (doc.tun !== undefined && !isObject(doc.tun)) throw new Error(SCRIPT_NAME + " Mihomo document requires tun to be an object");
  const providers = doc["rule-providers"];
  if (providers !== undefined && !isObject(providers)) throw new Error(SCRIPT_NAME + " Mihomo document requires rule-providers to be an object");

  if (doc.dns["enhanced-mode"] === "fake-ip") {
    const filter = doc.dns["fake-ip-filter"] ?? [];
    if (!isStringArray(filter)) throw new Error(SCRIPT_NAME + " Mihomo dns.fake-ip-filter must be an array of strings");
    doc.dns["fake-ip-filter"] = unique(filter.concat(MIHOMO_LOCAL_SUFFIXES));
  }

  const dnsTarget = (args.server.includes(":") ? "[" + args.server + "]" : args.server) + "#DIRECT";
  const policy = doc.dns["nameserver-policy"] ?? {};
  if (!isObject(policy)) throw new Error(SCRIPT_NAME + " Mihomo dns.nameserver-policy must be an object");
  MIHOMO_LOCAL_SUFFIXES.forEach((key) => { policy[key] = [dnsTarget]; });
  args.ruleSets.forEach((name) => {
    if (isObject(providers?.[name]) && providers[name].behavior !== "ipcidr") policy["rule-set:" + name] = [dnsTarget];
    if (Object.hasOwn(policy, "geosite:" + name)) policy["geosite:" + name] = [dnsTarget];
    if (Object.hasOwn(policy, "rule-set:" + name)) policy["rule-set:" + name] = [dnsTarget];
  });
  doc.dns["direct-nameserver-follow-policy"] = true;
  doc.dns["nameserver-policy"] = policy;

  if (isObject(doc.tun)) {
    const excluded = doc.tun["route-exclude-address"] ?? [];
    if (!isStringArray(excluded)) throw new Error(SCRIPT_NAME + " Mihomo tun.route-exclude-address must be an array of strings");
    doc.tun["route-exclude-address"] = unique(excluded.concat(args.directCidrs));
  }

  const anchorIdx = ["RULE-SET,private,", "GEOIP,CN,", "MATCH,"]
    .map((prefix) => doc.rules.findIndex((rule) => rule.startsWith(prefix)))
    .find((idx) => idx >= 0) ?? -1;
  if (anchorIdx < 0) throw new Error(SCRIPT_NAME + " Mihomo cannot find a safe rule anchor");

  const homeRules = [
    "IP-CIDR,0.0.0.0/8,REJECT,no-resolve",
    "IP-CIDR6,::/128,REJECT,no-resolve",
    ...args.cidrs.map((cidr) => (cidr.includes(":") ? "IP-CIDR6," : "IP-CIDR,") + cidr + ",DIRECT,no-resolve"),
    "DOMAIN-SUFFIX,ts.net,DIRECT",
    "IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
    "IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve"
  ];
  const homeSet = new Set(homeRules);
  const insertAt = doc.rules.slice(0, anchorIdx).filter((r) => !homeSet.has(r)).length;
  const retained = doc.rules.filter((r) => !homeSet.has(r));
  retained.splice(insertAt, 0, ...homeRules);
  doc.rules = retained;

  return api.yaml.stringify(doc);
}

function applyShadowrocket(content, args, api) {
  const doc = api.ini.parse(content);
  if (!isObject(doc) || !Array.isArray(doc.sections)) throw new Error(SCRIPT_NAME + " Shadowrocket requires an INI document");
  const ruleSections = doc.sections.filter((s) => isObject(s) && typeof s.name === "string" && s.name.toLowerCase() === "rule" && Array.isArray(s.lines));
  if (!ruleSections.length) throw new Error(SCRIPT_NAME + " Shadowrocket requires a Rule section");

  const ruleLines = [];
  ruleSections.forEach((section) => section.lines.forEach((line) => {
    if (typeof line !== "string") return;
    const trimmed = line.trim();
    if (trimmed && !trimmed.startsWith("#") && !trimmed.startsWith(";")) {
      const fields = trimmed.split(",");
      if (fields.length >= 3 && fields[2].trim().toUpperCase() === "TAILSCALE") {
        throw new Error(SCRIPT_NAME + " Shadowrocket cannot combine home_network=1 with native TAILSCALE rules");
      }
    }
    ruleLines.push(line);
  }));

  const realIP = mergeINICSV(doc.sections, "general", "always-real-ip", SHADOWROCKET_REAL_IP);
  const skipProxy = mergeINICSV(doc.sections, "general", "skip-proxy", args.directCidrs);
  const excludedRoutes = mergeINICSV(doc.sections, "general", "tun-excluded-routes", args.directCidrs);
  const topRules = [
    "IP-CIDR,0.0.0.0/8,REJECT,no-resolve",
    "IP-CIDR6,::/128,REJECT,no-resolve",
    ...args.cidrs.map((cidr) => (cidr.includes(":") ? "IP-CIDR6," : "IP-CIDR,") + cidr + ",DIRECT,no-resolve"),
    "DOMAIN-SUFFIX,ts.net,DIRECT",
    "IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
    "IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve"
  ];
  const topSet = new Set(topRules);
  const mergedRules = topRules.concat(ruleLines.filter((line) => typeof line !== "string" || !topSet.has(line.trim())));

  const patch = [
    "[General]",
    "always-real-ip = " + realIP.join(","),
    "skip-proxy = " + skipProxy.join(","),
    "tun-excluded-routes = " + excludedRoutes.join(","),
    "dns-server = " + args.server,
    "",
    "[Rule!]",
    ...mergedRules,
    ""
  ].join("\n");
  return api.ini.override(content, patch);
}

function mergeINICSV(sections, lowerSection, lowerKey, additions) {
  const out = [];
  const seen = new Set();
  const push = (item) => {
    const norm = item.toLowerCase();
    if (!seen.has(norm)) {
      seen.add(norm);
      out.push(item);
    }
  };
  sections.forEach((section) => {
    if (!isObject(section) || typeof section.name !== "string" || section.name.toLowerCase() !== lowerSection || !Array.isArray(section.lines)) return;
    section.lines.forEach((line) => {
      const match = typeof line === "string" ? /^\s*([^#;=][^=]*?)\s*=\s*(.*?)\s*$/.exec(line) : null;
      if (!match || match[1].trim().toLowerCase() !== lowerKey) return;
      match[2].split(",").map((s) => s.trim()).filter(Boolean).forEach(push);
    });
  });
  additions.forEach(push);
  return out;
}

function parseIPv4(text) {
  const parts = text.split(".");
  if (parts.length !== 4 || !parts.every((p) => /^(0|[1-9][0-9]{0,2})$/.test(p) && Number(p) <= 255)) return null;
  return parts.reduce((acc, p) => (acc << 8n) + BigInt(Number(p)), 0n);
}

function parseIP(text) {
  if (!text) return null;
  if (!text.includes(":")) {
    const v4 = parseIPv4(text);
    return v4 === null ? null : { value: v4, width: 32 };
  }
  let addr = text;
  if (addr.includes(".")) {
    const tail = addr.lastIndexOf(":") + 1;
    const v4 = parseIPv4(addr.slice(tail));
    if (v4 === null) return null;
    addr = addr.slice(0, tail) + ((v4 >> 16n) & 0xffffn).toString(16) + ":" + (v4 & 0xffffn).toString(16);
  }
  const halves = addr.split("::");
  const left = halves[0] ? halves[0].split(":") : [];
  const right = halves[1] ? halves[1].split(":") : [];
  const missing = 8 - left.length - right.length;
  if (halves.length > 2 || (halves.length === 2 ? missing < 1 : missing !== 0)) return null;
  const groups = [...left, ...Array(missing).fill("0"), ...right];
  if (!groups.every((g) => /^[0-9a-f]{1,4}$/i.test(g))) return null;
  return { value: BigInt("0x" + groups.map((g) => g.padStart(4, "0")).join("")), width: 128 };
}

function normalizeCIDR(cidr) {
  const parts = cidr.split("/");
  if (parts.length !== 2 || !/^(0|[1-9][0-9]{0,2})$/.test(parts[1])) {
    throw new Error(SCRIPT_NAME + " home_cidrs contains an invalid CIDR");
  }
  const parsed = parseIP(parts[0]);
  const bits = Number(parts[1]);
  if (!parsed || bits > parsed.width) throw new Error(SCRIPT_NAME + " home_cidrs contains an invalid CIDR");
  const shift = BigInt(parsed.width - bits);
  const masked = shift === BigInt(parsed.width) ? 0n : (parsed.value >> shift) << shift;
  const hex = masked.toString(16).padStart(parsed.width / 4, "0");
  if (parsed.width === 32) {
    return hex.match(/../g).map((b) => parseInt(b, 16)).join(".") + "/" + bits;
  }
  const groups = hex.match(/..../g).map((g) => parseInt(g, 16).toString(16));
  let bestStart = 0, bestLen = 1;
  for (let i = 0; i < 8;) {
    let end = i;
    while (end < 8 && groups[end] === "0") end++;
    if (end - i > bestLen) { bestStart = i; bestLen = end - i; }
    i = end + 1;
  }
  const formatted = bestLen === 1
    ? groups.join(":")
    : groups.slice(0, bestStart).join(":") + "::" + groups.slice(bestStart + bestLen).join(":");
  return formatted + "/" + bits;
}

function objectArray(value, name) {
  if (!Array.isArray(value) || value.some((item) => !isObject(item))) {
    throw new Error(SCRIPT_NAME + " sing-box " + name + " must be an array of objects");
  }
  return value;
}
function isObject(v) { return typeof v === "object" && v !== null && !Array.isArray(v); }
function isStringArray(v) { return Array.isArray(v) && v.every((s) => typeof s === "string"); }
function hasItem(v, item) { return Array.isArray(v) ? v.includes(item) : v === item; }
function unique(list) { return Array.from(new Set(list)); }
function sameSet(list, target) { return Array.isArray(list) && list.length === target.length && target.every((x) => list.includes(x)); }
