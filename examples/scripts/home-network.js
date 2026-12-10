/*
 * home-network.js
 *
 * 多客户端（Mihomo / sing-box v1.14.4 / Shadowrocket）家庭网络自动分流
 * file-stage 脚本，放在 tailscale-native.js（或 Shadowrocket Tailscale 预设）之后：
 *
 * - sing-box：按 Wi-Fi SSID、默认网卡地址或 Wi-Fi/以太网地址动态判断是否在家。
 *   在家时本地域名及已存在的指定直连域名 rule-set（默认 private、cn）经家庭 DNS，
 *   家庭网段直连；其他域名保留原有 FakeIP / 远程 DNS 策略。原生 Tailscale 节点名优先，
 *   离家后子网仍走 ts-ep；没有 ts-ep 时经家庭路由器访问 Tailnet 并从 TUN 排除 Tailnet 段。
 * - Mihomo：静态家庭模式（无运行时 SSID / 网卡网段条件），不可与原生
 *   type=tailscale 代理同时启用（检测到时报错）。无原生 Tailscale 时将本地、
 *   ts.net 及可用的指定直连域名规则集解析指向家庭 DNS（#DIRECT），排除家庭及 Tailnet
 *   网段并插入直连/防空路由规则。
 * - Shadowrocket：通过 [Host] 的 ssid:<SSID> = server:<DNS> 按家庭 Wi-Fi 动态切换
 *   家庭 DNS，离家自动回退 [General] dns-server；未填 wifi_ssids 时仅允许在无原生
 *   TAILSCALE 规则的纯家庭配置中覆写 [General] dns-server。合并 always-real-ip，
 *   并在无原生 TAILSCALE 规则时追加家庭及 Tailnet 网段直连与 TUN 排除。
 *
 * 参数（input.args）：
 *   home_network                  字符串 "1" 启用，默认关闭；可在分享或 URL 加 ?arg.home_network=1 按请求启用
 *   home_cidrs=192.0.2.0/24       必填，家庭网段（单 CIDR、逗号分隔、数组或 JSON 数组）
 *   dns_server=192.0.2.1          必填，家庭 DNS 的 IPv4/IPv6
 *   wifi_ssids=Example-WiFi       可选，家庭 SSID（单字符串、数组或 JSON 数组，不按空格切分）
 *   rule_sets=private,cn          可选，经家庭 DNS 解析的域名规则集名（默认 private,cn；传 [] 禁用）
 */

var SCRIPT_NAME = "home-network.js";

var BLOCKED_ADDRESSES = ["0.0.0.0/8", "::/128"];
var TAILSCALE_ADDRESSES = ["100.64.0.0/10", "fd7a:115c:a1e0::/48"];
var SING_BOX_LOCAL_SUFFIXES = ["lan", "localdomain", "localhost", "local", "home.arpa", "internal"];
var MIHOMO_LOCAL_SUFFIXES = ["+.lan", "+.local", "+.home.arpa", "+.internal", "+.ts.net"];
var SHADOWROCKET_REAL_IP = [
    "lan", "*.lan",
    "local", "*.local",
    "home.arpa", "*.home.arpa",
    "internal", "*.internal",
    "ts.net", "*.ts.net"
];
var DEFAULT_DIRECT_RULE_SETS = ["private", "cn"];

var ADAPTERS = {
    "mihomo": {apply: applyMihomo},
    "sing-box": {apply: applySingBox},
    "shadowrocket": {apply: applyShadowrocket}
};

function main(input, api) {
    if (!isObject(input) || !isObject(input.args) || input.args.home_network !== "1") return input;
    requireFile(input);
    var adapter = ADAPTERS[input.file.kind];
    if (!adapter) throw new Error(SCRIPT_NAME + " does not support file kind: " + input.file.kind);

    var args = readArgs(input.args, api);
    var content = adapter.apply(input.file.content, args, api);
    if (content !== undefined) input.file.content = content;
    return input;
}

function requireFile(input) {
    if (!isObject(input) || input.stage !== "file" || !isObject(input.file) || typeof input.file.content !== "string") {
        throw new Error(SCRIPT_NAME + " requires file-stage text input");
    }
}

function readArgs(args, api) {
    var rawCidrs = readStringList(args.home_cidrs, "home_cidrs", api, true);
    if (!rawCidrs.length) throw new Error(SCRIPT_NAME + " home_cidrs must not be empty");
    var cidrs = [];
    rawCidrs.forEach(function(cidr) {
        appendUnique(cidrs, normalizeCIDR(cidr));
    });

    var server = args.dns_server;
    if (typeof server !== "string" || !ipFamily(server.trim())) {
        throw new Error(SCRIPT_NAME + " dns_server must be an IPv4 or IPv6 address");
    }

    return {
        cidrs: cidrs,
        ssids: readStringList(args.wifi_ssids, "wifi_ssids", api, false),
        server: server.trim(),
        ruleSets: readRuleSetCandidates(args.rule_sets, api)
    };
}

function readRuleSetCandidates(value, api) {
    if (value === undefined || value === null || value === "") {
        return DEFAULT_DIRECT_RULE_SETS.slice();
    }
    if (typeof value === "string") {
        var text = value.trim();
        if (!text) return DEFAULT_DIRECT_RULE_SETS.slice();
        if (text.charAt(0) === "[") {
            value = api.json.parse(text);
        } else {
            value = text.split(",");
        }
    }
    if (!Array.isArray(value) || value.some(function(item) { return typeof item !== "string" || !item.trim(); })) {
        throw new Error(SCRIPT_NAME + " rule_sets must be a string or an array of non-empty strings");
    }
    var out = [];
    value.forEach(function(item) {
        appendUnique(out, item.trim());
    });
    return out;
}

function readStringList(value, name, api, splitComma) {
    if (value === undefined || value === null || value === "") return [];
    if (typeof value === "string") {
        var text = value.trim();
        if (!text) return [];
        if (text.charAt(0) === "[") {
            value = api.json.parse(text);
        } else {
            value = splitComma ? text.split(",") : [text];
        }
    }
    if (!Array.isArray(value) || value.some(function(item) { return typeof item !== "string" || !item.trim(); })) {
        throw new Error(SCRIPT_NAME + " " + name + " must be a string or an array of non-empty strings");
    }
    var out = [];
    value.forEach(function(item) {
        appendUnique(out, item.trim());
    });
    return out;
}

/* sing-box adapter */

function applySingBox(content, args, api) {
    var document = api.json.parse(content);
    if (!isObject(document) || !isObject(document.dns) || !isObject(document.route)) {
        throw new Error(SCRIPT_NAME + " sing-box requires dns and route objects");
    }
    var dns = document.dns, route = document.route;
    var servers = objectArray(dns.servers, "dns.servers");
    var dnsRules = objectArray(dns.rules === undefined ? [] : dns.rules, "dns.rules");
    var routeRules = objectArray(route.rules === undefined ? [] : route.rules, "route.rules");
    var routeRuleSets = objectArray(route.rule_set === undefined ? [] : route.rule_set, "route.rule_set");
    var endpoints = objectArray(document.endpoints === undefined ? [] : document.endpoints, "endpoints");
    var inbounds = objectArray(document.inbounds === undefined ? [] : document.inbounds, "inbounds");

    var hasTailscaleDNS = servers.some(function(server) { return server.tag === "ts-dns"; });
    var hasTailscaleEndpoint = endpoints.some(function(endpoint) { return endpoint.tag === "ts-ep"; });
    var fakeTags = {};
    var localTags = {};
    servers.forEach(function(server) {
        if (server.type === "fakeip" && typeof server.tag === "string") fakeTags[server.tag] = true;
        if (server.type === "local" && typeof server.tag === "string") localTags[server.tag] = true;
    });

    dns.servers = servers.filter(function(server) { return server.tag !== "dns-home"; });
    dns.servers.push({type: "udp", tag: "dns-home", server: args.server});
    dns.rules = dnsRules.filter(function(rule) { return rule.server !== "dns-home"; });

    // Rebuild both ordered blocks, including when SSIDs or home_cidrs change.
    route.rules = routeRules.filter(function(rule) {
        return !isManagedSingBoxRouteRule(rule);
    });

    var directRuleSets = collectSingBoxDirectRuleSets(args.ruleSets, routeRuleSets, dns.rules, route.rules);

    var localIndex = dns.rules.findIndex(function(rule) {
        return (localTags[rule.server] === true || rule.server === "dns-local")
            && contains(rule.domain_regex, "^[^.]+$");
    });
    if (localIndex < 0) localIndex = dns.rules.findIndex(function(rule) { return fakeTags[rule.server] === true; });
    if (localIndex < 0) localIndex = dns.rules.length;
    dns.rules.splice(localIndex, 0, {
        type: "logical", mode: "and", rules: [buildSingBoxHomeCondition(args), {
            domain_regex: ["^[^.]+$"],
            domain_suffix: SING_BOX_LOCAL_SUFFIXES.slice()
        }], action: "route", server: "dns-home"
    });

    var fakeIndex = dns.rules.findIndex(function(rule) { return fakeTags[rule.server] === true; });
    if (fakeIndex < 0) fakeIndex = dns.rules.length;
    var homeDNSRules = [];
    if (!hasTailscaleDNS) homeDNSRules.push({
        type: "logical", mode: "and", rules: [buildSingBoxHomeCondition(args), {domain_suffix: ["ts.net"]}],
        action: "route", server: "dns-home"
    });
    if (directRuleSets.length) homeDNSRules.push({
        type: "logical", mode: "and", rules: [buildSingBoxHomeCondition(args), {rule_set: directRuleSets.slice()}],
        action: "route", server: "dns-home"
    });
    if (homeDNSRules.length) {
        dns.rules.splice.apply(dns.rules, [fakeIndex, 0].concat(homeDNSRules));
    }

    var forwardIndex = route.rules.findIndex(function(rule) {
        return rule.action === "hijack-dns" || rule.clash_mode !== undefined
            || rule.outbound !== undefined && !(rule.outbound === "ts-ep" && !rule.ip_cidr);
    });
    if (forwardIndex < 0) forwardIndex = route.rules.length;
    route.rules.splice(forwardIndex, 0,
        {ip_cidr: BLOCKED_ADDRESSES.slice(), action: "reject"},
        {type: "logical", mode: "and", rules: [buildSingBoxHomeCondition(args), {ip_cidr: args.cidrs.slice()}], action: "route", outbound: "direct"}
    );

    var hijackIndex = route.rules.findIndex(function(rule) { return rule.action === "hijack-dns"; });
    var resolveIndex = hijackIndex >= 0 ? hijackIndex + 1 : forwardIndex + 2;
    var homeRouteRules = [];
    if (!hasTailscaleEndpoint) homeRouteRules.push({
        type: "logical", mode: "and", rules: [buildSingBoxHomeCondition(args), {domain_suffix: ["ts.net"]}],
        action: "resolve", server: "dns-home", strategy: "ipv4_only"
    });
    if (directRuleSets.length) homeRouteRules.push({
        type: "logical", mode: "and", rules: [buildSingBoxHomeCondition(args), {rule_set: directRuleSets.slice()}],
        action: "resolve", server: "dns-home", strategy: "ipv4_only"
    });
    homeRouteRules.push({ip_cidr: BLOCKED_ADDRESSES.slice(), action: "reject"});
    if (!hasTailscaleEndpoint) {
        homeRouteRules.push({ip_cidr: TAILSCALE_ADDRESSES.slice(), action: "route", outbound: "direct"});
        var selectedTun = selectSingBoxOptionalTun(inbounds);
        if (selectedTun) {
            var excluded = selectedTun.route_exclude_address === undefined ? [] : selectedTun.route_exclude_address;
            if (!isStringArray(excluded)) {
                throw new Error(SCRIPT_NAME + " sing-box TUN route_exclude_address must be an array of strings");
            }
            var merged = excluded.slice();
            TAILSCALE_ADDRESSES.forEach(function(cidr) { appendUnique(merged, cidr); });
            selectedTun.route_exclude_address = merged;
        }
    }
    route.rules.splice.apply(route.rules, [resolveIndex, 0].concat(homeRouteRules));
    return api.json.stringify(document);
}

function selectSingBoxOptionalTun(inbounds) {
    var tun = [];
    var tagged = [];
    inbounds.forEach(function(inbound) {
        if (inbound.type === "tun") tun.push(inbound);
        if (inbound.tag === "tun-in") tagged.push(inbound);
    });
    if (tagged.some(function(inbound) { return inbound.type !== "tun"; })) {
        throw new Error(SCRIPT_NAME + " sing-box inbound tagged tun-in must have type tun");
    }
    if (tun.length > 1 || tagged.length > 1) {
        throw new Error(SCRIPT_NAME + " sing-box found ambiguous TUN inbounds");
    }
    return tun.length === 1 ? tun[0] : null;
}

function buildSingBoxHomeCondition(args) {
    var conditions = [];
    if (args.ssids.length) conditions.push({wifi_ssid: args.ssids.slice()});
    args.cidrs.forEach(function(cidr) {
        conditions.push({default_interface_address: [cidr]});
    });
    conditions.push(
        {network_interface_address: {wifi: args.cidrs.slice()}},
        {network_interface_address: {ethernet: args.cidrs.slice()}}
    );
    return {type: "logical", mode: "or", rules: conditions};
}

function isManagedSingBoxRouteRule(rule) {
    var condition = rule.rules && rule.rules[0];
    if (rule.type === "logical" && rule.mode === "and" && Array.isArray(rule.rules) && rule.rules.length === 2
        && (rule.server === "dns-home" || rule.outbound === "direct")
        && isSingBoxHomeCondition(condition)) {
        return true;
    }
    if (rule.action === "reject" && Object.keys(rule).length === 2 && Array.isArray(rule.ip_cidr)
        && rule.ip_cidr.length === 2 && BLOCKED_ADDRESSES.every(function(value) { return contains(rule.ip_cidr, value); })) {
        return true;
    }
    if (rule.action === "route" && rule.outbound === "direct" && Object.keys(rule).length === 3 && Array.isArray(rule.ip_cidr)
        && rule.ip_cidr.length === 2 && TAILSCALE_ADDRESSES.every(function(value) { return contains(rule.ip_cidr, value); })) {
        return true;
    }
    return false;
}

function isSingBoxHomeCondition(condition) {
    if (!isObject(condition) || condition.type !== "logical" || condition.mode !== "or" || !Array.isArray(condition.rules)) {
        return false;
    }
    var items = condition.rules;
    var index = 0;
    if (index < items.length && isSingleKeyObject(items[index], "wifi_ssid") && Array.isArray(items[index].wifi_ssid)) {
        index += 1;
    }
    var defaultCount = 0;
    while (index < items.length && isSingleKeyObject(items[index], "default_interface_address")
        && Array.isArray(items[index].default_interface_address)) {
        defaultCount += 1;
        index += 1;
    }
    if (defaultCount < 1) return false;
    var remaining = items.length - index;
    if (remaining === 2) {
        return isSingleKeyObject(items[index], "network_interface_address")
            && isSingleKeyObject(items[index].network_interface_address, "wifi")
            && Array.isArray(items[index].network_interface_address.wifi)
            && isSingleKeyObject(items[index + 1], "network_interface_address")
            && isSingleKeyObject(items[index + 1].network_interface_address, "ethernet")
            && Array.isArray(items[index + 1].network_interface_address.ethernet);
    }
    if (remaining === 1) {
        var net = isSingleKeyObject(items[index], "network_interface_address") ? items[index].network_interface_address : null;
        if (!isObject(net)) return false;
        var netKeys = Object.keys(net);
        return netKeys.length === 2 && Array.isArray(net.wifi) && Array.isArray(net.ethernet);
    }
    return false;
}

function collectSingBoxDirectRuleSets(candidates, routeRuleSets, dnsRules, routeRules) {
    var available = {};
    routeRuleSets.forEach(function(item) {
        if (typeof item.tag === "string" && item.tag) available[item.tag] = true;
    });
    collectRuleSetNamesFromRules(dnsRules, available);
    collectRuleSetNamesFromRules(routeRules, available);
    return candidates.filter(function(tag) {
        return available[tag] === true;
    });
}

function collectRuleSetNamesFromRules(rules, out) {
    if (!Array.isArray(rules)) return;
    rules.forEach(function(rule) {
        if (!isObject(rule)) return;
        if (typeof rule.rule_set === "string" && rule.rule_set) {
            out[rule.rule_set] = true;
        } else if (Array.isArray(rule.rule_set)) {
            rule.rule_set.forEach(function(name) {
                if (typeof name === "string" && name) out[name] = true;
            });
        }
        if (Array.isArray(rule.rules)) collectRuleSetNamesFromRules(rule.rules, out);
    });
}

/* Mihomo adapter */

function applyMihomo(content, args, api) {
    var document = api.yaml.parse(content);
    if (!isObject(document)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires a YAML object");
    }
    var proxies = document.proxies === undefined ? [] : document.proxies;
    if (!Array.isArray(proxies) || proxies.some(function(proxy) { return !isObject(proxy); })) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires proxies to be an array of objects");
    }

    var hasNativeTailscale = proxies.some(function(proxy) { return proxy.type === "tailscale"; });
    if (hasNativeTailscale) {
        throw new Error(SCRIPT_NAME + " Mihomo cannot combine home_network=1 with native Tailscale");
    }

    if (!isObject(document.dns)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires a dns object");
    }
    var dns = document.dns;
    if (dns.enable === false) {
        throw new Error(SCRIPT_NAME + " Mihomo requires dns.enable not to be false");
    }
    if (dns["fake-ip-filter-mode"] === "rule") {
        throw new Error(SCRIPT_NAME + " Mihomo does not support fake-ip-filter-mode=rule");
    }
    if (!Array.isArray(document.rules) || !isStringArray(document.rules)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires rules to be an array of strings");
    }
    if (document.tun !== undefined && !isObject(document.tun)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires tun to be an object");
    }
    var ruleProviders = document["rule-providers"];
    if (ruleProviders !== undefined && !isObject(ruleProviders)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires rule-providers to be an object");
    }

    if (dns["enhanced-mode"] === "fake-ip") {
        var filter = dns["fake-ip-filter"] === undefined ? [] : dns["fake-ip-filter"];
        if (!isStringArray(filter)) {
            throw new Error(SCRIPT_NAME + " Mihomo dns.fake-ip-filter must be an array of strings");
        }
        var updatedFilter = filter.slice();
        MIHOMO_LOCAL_SUFFIXES.forEach(function(item) { appendUnique(updatedFilter, item); });
        dns["fake-ip-filter"] = updatedFilter;
    }

    var dnsTarget = (args.server.indexOf(":") >= 0 ? "[" + args.server + "]" : args.server) + "#DIRECT";
    dns["direct-nameserver-follow-policy"] = true;

    var policy = dns["nameserver-policy"] === undefined ? {} : dns["nameserver-policy"];
    if (!isObject(policy)) {
        throw new Error(SCRIPT_NAME + " Mihomo dns.nameserver-policy must be an object");
    }
    MIHOMO_LOCAL_SUFFIXES.forEach(function(key) {
        policy[key] = [dnsTarget];
    });
    args.ruleSets.forEach(function(name) {
        if (isObject(ruleProviders) && isObject(ruleProviders[name]) && ruleProviders[name].behavior !== "ipcidr") {
            policy["rule-set:" + name] = [dnsTarget];
        }
        if (Object.prototype.hasOwnProperty.call(policy, "geosite:" + name)) {
            policy["geosite:" + name] = [dnsTarget];
        }
        if (Object.prototype.hasOwnProperty.call(policy, "rule-set:" + name)) {
            policy["rule-set:" + name] = [dnsTarget];
        }
    });
    dns["nameserver-policy"] = policy;

    if (isObject(document.tun)) {
        var excluded = document.tun["route-exclude-address"] === undefined
            ? [] : document.tun["route-exclude-address"];
        if (!isStringArray(excluded)) {
            throw new Error(SCRIPT_NAME + " Mihomo tun.route-exclude-address must be an array of strings");
        }
        var updatedExcluded = excluded.slice();
        args.cidrs.concat(TAILSCALE_ADDRESSES).forEach(function(cidr) {
            appendUnique(updatedExcluded, cidr);
        });
        document.tun["route-exclude-address"] = updatedExcluded;
    }

    var anchorIndex = mihomoFirstAnchorIndex(document.rules, [
        "RULE-SET,private,",
        "GEOIP,CN,",
        "MATCH,"
    ]);
    if (anchorIndex < 0) {
        throw new Error(SCRIPT_NAME + " Mihomo cannot find a safe rule anchor");
    }

    var homeRules = [
        "IP-CIDR,0.0.0.0/8,REJECT,no-resolve",
        "IP-CIDR6,::/128,REJECT,no-resolve"
    ];
    args.cidrs.forEach(function(cidr) {
        homeRules.push((cidr.indexOf(":") >= 0 ? "IP-CIDR6," : "IP-CIDR,") + cidr + ",DIRECT,no-resolve");
    });
    homeRules.push(
        "DOMAIN-SUFFIX,ts.net,DIRECT",
        "IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
        "IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve"
    );

    var rules = document.rules.filter(function(rule) { return homeRules.indexOf(rule) < 0; });
    var insertionIndex = document.rules
        .slice(0, anchorIndex)
        .filter(function(rule) { return homeRules.indexOf(rule) < 0; })
        .length;
    rules.splice.apply(rules, [insertionIndex, 0].concat(homeRules));
    document.rules = rules;

    return api.yaml.stringify(document);
}

function mihomoFirstAnchorIndex(rules, prefixes) {
    for (var i = 0; i < prefixes.length; i += 1) {
        var prefix = prefixes[i];
        var found = rules.findIndex(function(rule) { return rule.indexOf(prefix) === 0; });
        if (found >= 0) return found;
    }
    return -1;
}

/* Shadowrocket adapter */

function applyShadowrocket(content, args, api) {
    var document = api.ini.parse(content);
    if (!isObject(document) || !Array.isArray(document.sections)) {
        throw new Error(SCRIPT_NAME + " Shadowrocket requires an INI document");
    }
    var ruleSections = iniNamedSections(document.sections, "rule");
    if (!ruleSections.length) {
        throw new Error(SCRIPT_NAME + " Shadowrocket requires a Rule section");
    }

    var hasNativeTailscale = ruleSections.some(function(section) {
        return section.lines.some(function(line) {
            if (typeof line !== "string") return false;
            var trimmed = line.trim();
            if (!trimmed || trimmed.charAt(0) === "#" || trimmed.charAt(0) === ";") return false;
            var fields = trimmed.split(",");
            return fields.length >= 3 && fields[2].trim().toUpperCase() === "TAILSCALE";
        });
    });

    if (hasNativeTailscale && !args.ssids.length) {
        throw new Error(SCRIPT_NAME + " Shadowrocket requires wifi_ssids when native TAILSCALE rules are enabled");
    }

    var generalSections = iniNamedSections(document.sections, "general");
    var generalSection;
    if (generalSections.length) {
        generalSection = generalSections[0];
    } else {
        generalSection = {name: "General", lines: []};
        document.sections.unshift(generalSection);
        generalSections = [generalSection];
    }

    iniMergeCSVKey(generalSections, generalSection, "always-real-ip", SHADOWROCKET_REAL_IP);
    if (!hasNativeTailscale) {
        var excludedRanges = args.cidrs.concat(TAILSCALE_ADDRESSES);
        iniMergeCSVKey(generalSections, generalSection, "skip-proxy", excludedRanges);
        iniMergeCSVKey(generalSections, generalSection, "tun-excluded-routes", excludedRanges);
    }

    if (args.ssids.length) {
        args.ssids.forEach(validateShadowrocketSSID);
        var hostSections = iniNamedSections(document.sections, "host");
        var hostSection;
        if (hostSections.length) {
            hostSection = hostSections[0];
        } else {
            hostSection = {name: "Host", lines: []};
            document.sections.push(hostSection);
            hostSections = [hostSection];
        }
        args.ssids.forEach(function(ssid) {
            iniSetSSIDServer(hostSections, hostSection, ssid, args.server);
        });
    } else {
        iniSetKey(generalSections, generalSection, "dns-server", args.server);
    }

    var topRules = [
        "IP-CIDR,0.0.0.0/8,REJECT,no-resolve",
        "IP-CIDR6,::/128,REJECT,no-resolve"
    ];
    if (!hasNativeTailscale) {
        args.cidrs.forEach(function(cidr) {
            topRules.push((cidr.indexOf(":") >= 0 ? "IP-CIDR6," : "IP-CIDR,") + cidr + ",DIRECT,no-resolve");
        });
        topRules.push(
            "DOMAIN-SUFFIX,ts.net,DIRECT",
            "IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
            "IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve"
        );
    }

    ruleSections.forEach(function(section) {
        section.lines = section.lines.filter(function(line) {
            return typeof line !== "string" || topRules.indexOf(line.trim()) < 0;
        });
    });
    ruleSections[0].lines = topRules.concat(ruleSections[0].lines);

    return api.ini.stringify(document);
}

function validateShadowrocketSSID(ssid) {
    if (/[=,\r\n]/.test(ssid) || /^[#;]|[#;]$/.test(ssid)) {
        throw new Error(SCRIPT_NAME + " Shadowrocket wifi_ssids contains unsupported characters: " + ssid);
    }
}

function iniNamedSections(sections, lowerName) {
    return sections.filter(function(section) {
        return isObject(section)
            && typeof section.name === "string"
            && section.name.toLowerCase() === lowerName
            && Array.isArray(section.lines);
    });
}

function iniParseAssignment(line) {
    if (typeof line !== "string") return null;
    var match = /^\s*([^#;=][^=]*?)\s*=\s*(.*?)\s*$/.exec(line);
    if (!match) return null;
    return {key: match[1].trim(), value: match[2].trim()};
}

function iniInsertIndex(lines) {
    var index = lines.length;
    while (index > 0 && typeof lines[index - 1] === "string" && lines[index - 1].trim() === "") {
        index -= 1;
    }
    return index;
}

function iniSetKey(sections, primarySection, key, value) {
    var lowerKey = key.toLowerCase();
    var targetLine = key + " = " + value;
    var updated = false;
    sections.forEach(function(section) {
        var nextLines = [];
        section.lines.forEach(function(line) {
            var parsed = iniParseAssignment(line);
            if (parsed && parsed.key.toLowerCase() === lowerKey) {
                if (!updated) {
                    nextLines.push(targetLine);
                    updated = true;
                }
            } else {
                nextLines.push(line);
            }
        });
        section.lines = nextLines;
    });
    if (!updated) {
        primarySection.lines.splice(iniInsertIndex(primarySection.lines), 0, targetLine);
    }
}

function iniMergeCSVKey(sections, primarySection, key, expectedValues) {
    var lowerKey = key.toLowerCase();
    var existing = [];
    var seen = {};
    var hasAssignment = false;

    sections.forEach(function(section) {
        section.lines.forEach(function(line) {
            var parsed = iniParseAssignment(line);
            if (!parsed || parsed.key.toLowerCase() !== lowerKey) return;
            hasAssignment = true;
            parsed.value.split(",").forEach(function(part) {
                var item = part.trim();
                if (!item) return;
                var norm = item.toLowerCase();
                if (!seen[norm]) {
                    seen[norm] = true;
                    existing.push(item);
                }
            });
        });
    });

    expectedValues.forEach(function(item) {
        var norm = item.toLowerCase();
        if (!seen[norm]) {
            seen[norm] = true;
            existing.push(item);
        }
    });

    if (hasAssignment) {
        iniSetKey(sections, primarySection, key, existing.join(","));
    } else {
        primarySection.lines.splice(iniInsertIndex(primarySection.lines), 0, key + " = " + existing.join(","));
    }
}

function iniSetSSIDServer(sections, primarySection, ssid, server) {
    var targetLine = "ssid:" + ssid + " = server:" + server;
    var updated = false;
    sections.forEach(function(section) {
        var nextLines = [];
        section.lines.forEach(function(line) {
            var parsed = iniParseAssignment(line);
            if (parsed && parsed.key.length >= 5
                && parsed.key.slice(0, 5).toLowerCase() === "ssid:"
                && parsed.key.slice(5) === ssid) {
                if (!updated) {
                    nextLines.push(targetLine);
                    updated = true;
                }
            } else {
                nextLines.push(line);
            }
        });
        section.lines = nextLines;
    });
    if (!updated) {
        primarySection.lines.splice(iniInsertIndex(primarySection.lines), 0, targetLine);
    }
}

/* Shared helpers */

function objectArray(value, name) {
    if (!Array.isArray(value) || value.some(function(item) { return !isObject(item); })) {
        throw new Error(SCRIPT_NAME + " sing-box " + name + " must be an array of objects");
    }
    return value;
}

function isStringArray(value) {
    return Array.isArray(value) && value.every(function(item) { return typeof item === "string"; });
}

function isObject(value) {
    return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isSingleKeyObject(value, key) {
    if (!isObject(value)) return false;
    var keys = Object.keys(value);
    return keys.length === 1 && keys[0] === key;
}

function contains(value, item) {
    return Array.isArray(value) ? value.indexOf(item) >= 0 : value === item;
}

function appendUnique(values, value) {
    if (values.indexOf(value) < 0) values.push(value);
}

/* Pure ES5 IP & CIDR parsing/normalization; no host APIs are available in scripts. */

function ipv4Octets(address) {
    var octets = address.split(".");
    if (octets.length !== 4 || !octets.every(function(octet) {
        return /^(0|[1-9][0-9]{0,2})$/.test(octet) && Number(octet) < 256;
    })) return null;
    return octets.map(Number);
}

function ipv6Groups(address) {
    if (address.indexOf(".") >= 0) {
        var tail = address.lastIndexOf(":") + 1;
        var embedded = ipv4Octets(address.slice(tail));
        if (!embedded) return null;
        address = address.slice(0, tail) + (embedded[0] * 256 + embedded[1]).toString(16)
            + ":" + (embedded[2] * 256 + embedded[3]).toString(16);
    }
    var halves = address.split("::");
    var left = halves[0] ? halves[0].split(":") : [];
    var right = halves[1] ? halves[1].split(":") : [];
    var missing = 8 - left.length - right.length;
    if (halves.length > 2 || (halves.length === 2 ? missing < 1 : missing !== 0)) return null;
    var groups = left.slice();
    for (var i = 0; i < missing; i += 1) groups.push("0");
    groups = groups.concat(right);
    if (!groups.every(function(group) { return /^[a-f0-9]{1,4}$/i.test(group); })) return null;
    return groups.map(function(group) { return parseInt(group, 16); });
}

function ipFamily(address) {
    if (address.indexOf(":") < 0) return ipv4Octets(address) ? 32 : 0;
    return ipv6Groups(address) ? 128 : 0;
}

function normalizeCIDR(cidr) {
    var parts = cidr.split("/");
    if (parts.length !== 2 || !/^(0|[1-9][0-9]{0,2})$/.test(parts[1])) {
        throw new Error(SCRIPT_NAME + " home_cidrs contains an invalid CIDR");
    }
    var bits = Number(parts[1]);
    if (parts[0].indexOf(":") < 0) {
        var octets = ipv4Octets(parts[0]);
        if (!octets || bits > 32) {
            throw new Error(SCRIPT_NAME + " home_cidrs contains an invalid CIDR");
        }
        var masked4 = octets.map(function(octet, index) {
            var rem = Math.max(0, Math.min(8, bits - index * 8));
            var mask = rem === 0 ? 0 : (0xff << (8 - rem)) & 0xff;
            return octet & mask;
        });
        return masked4.join(".") + "/" + bits;
    }
    var groups = ipv6Groups(parts[0]);
    if (!groups || bits > 128) {
        throw new Error(SCRIPT_NAME + " home_cidrs contains an invalid CIDR");
    }
    var masked6 = groups.map(function(group, index) {
        var rem = Math.max(0, Math.min(16, bits - index * 16));
        var mask = rem === 0 ? 0 : (0xffff << (16 - rem)) & 0xffff;
        return (group & mask).toString(16);
    });
    return formatIPv6(masked6) + "/" + bits;
}

function formatIPv6(groups) {
    var bestStart = 0;
    var bestLen = 1;
    var index = 0;
    while (index < groups.length) {
        var end = index;
        while (end < groups.length && groups[end] === "0") end += 1;
        if (end - index > bestLen) {
            bestStart = index;
            bestLen = end - index;
        }
        index = end + 1;
    }
    if (bestLen === 1) return groups.join(":");
    return groups.slice(0, bestStart).join(":") + "::" + groups.slice(bestStart + bestLen).join(":");
}
