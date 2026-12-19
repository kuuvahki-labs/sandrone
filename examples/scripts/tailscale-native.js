/*
 * tailscale-native.js
 *
 * 多客户端（Mihomo / sing-box）Tailscale 原生接管 file-stage 脚本。
 *
 * 参数：
 *   tailscale         可选，启用开关；默认关闭，填 "1" 启用
 *   auth_key          可选，认证密钥；默认 ""（由客户端交互式登录）
 *   subnets           可选，仅 sing-box，接受的远端子网；默认 []，支持逗号分隔或 CIDR 数组（不含 /0）
 *   advertise_routes  可选，仅 sing-box，暴露给 Tailnet 的本机子网；默认 []，格式同 subnets 且不可重叠
 *
 * 按客户端分别生成原生 proxy/endpoint、MagicDNS 和路由规则；sing-box 的 ts-dns
 * 接受搜索域，优先于单标签本地域名规则匹配 Tailnet 短名。
 * 不能与同一文件的 Tailscale 共存 processor 同时启用；家庭分流脚本放在本脚本之后。
 */

var SCRIPT_NAME = "tailscale-native.js";

var ADAPTERS = {
    mihomo: {apply: applyMihomo},
    "sing-box": {apply: applySingBox}
};

function main(input, api) {
    if (input.args?.tailscale !== "1") return input;
    requireFile(input);
    var adapter = ADAPTERS[input.file.kind];
    if (!adapter) throw new Error(SCRIPT_NAME + " does not support file kind: " + input.file.kind);

    var args = readArgs(input.args || {}, input.file.kind, api);
    var content = adapter.apply(input.file.content, args, api);
    if (content !== undefined) input.file.content = content;
    return input;
}

function requireFile(input) {
    if (!input || input.stage !== "file" || !input.file ||
        typeof input.file.content !== "string") {
        throw new Error(SCRIPT_NAME + " requires file-stage text input");
    }
}

function readArgs(args, kind, api) {
    var value = args.auth_key;
    if (value === undefined || value === null) value = "";
    if (typeof value !== "string") throw new Error(SCRIPT_NAME + " auth_key must be a string");
    var subnets = readSubnets(args.subnets, "subnets", kind, api);
    var advertiseRoutes = readSubnets(args.advertise_routes, "advertise_routes", kind, api);
    subnets.forEach(function(remote) {
        var remoteNet = parseSubnet(remote);
        advertiseRoutes.forEach(function(local) {
            var localNet = parseSubnet(local);
            if (containsSubnet(remoteNet, localNet) || containsSubnet(localNet, remoteNet)) {
                throw new Error(SCRIPT_NAME + " subnets and advertise_routes cannot overlap");
            }
        });
    });
    return {authKey: value, subnets: subnets, advertiseRoutes: advertiseRoutes};
}

function readSubnets(value, field, kind, api) {
    if (value == null || value === "") return [];
    if (typeof value === "string") {
        var text = value.trim();
        if (!text) return [];
        value = text.charAt(0) === "[" ? api.json.parse(text) : text.split(",");
    }
    if (!Array.isArray(value)) {
        throw new Error(SCRIPT_NAME + " " + field + " must be a CIDR, comma-separated CIDRs, or an array of CIDRs");
    }
    if (value.length && kind !== "sing-box") {
        throw new Error(SCRIPT_NAME + " " + field + " requires a sing-box file");
    }
    var networks = value.map(function(cidr) {
        if (typeof cidr !== "string" || !cidr.trim()) {
            throw new Error(SCRIPT_NAME + " " + field + " contains an empty or non-string CIDR");
        }
        var network = parseSubnet(cidr.trim());
        if (network.bits === 0) throw new Error(SCRIPT_NAME + " " + field + " cannot use /0");
        return formatSubnet(network);
    });
    return Array.from(new Set(networks));
}

function applyMihomo(content, args, api) {
    var document = api.yaml.parse(content);
    if (!mihomoIsObject(document)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires a YAML object");
    }
    if (!Array.isArray(document.proxies) || document.proxies.some(function(proxy) { return !mihomoIsObject(proxy); })) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires proxies to be an array of objects");
    }
    if (!Array.isArray(document.rules) || document.rules.some(function(rule) { return typeof rule !== "string"; })) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires rules to be an array of strings");
    }
    if (document.dns !== undefined && !mihomoIsObject(document.dns)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires dns to be an object");
    }
    if (document.tun !== undefined && !mihomoIsObject(document.tun)) {
        throw new Error(SCRIPT_NAME + " Mihomo document requires tun to be an object");
    }

    var dns = document.dns || {};
    var fakeIPFilter = dns["fake-ip-filter"] === undefined ? [] : dns["fake-ip-filter"];
    if (!mihomoIsStringArray(fakeIPFilter)) {
        throw new Error(SCRIPT_NAME + " Mihomo dns.fake-ip-filter must be an array of strings");
    }
    if (dns["nameserver-policy"] !== undefined && !mihomoIsObject(dns["nameserver-policy"])) {
        throw new Error(SCRIPT_NAME + " Mihomo dns.nameserver-policy must be an object");
    }

    var tun = document.tun || {};
    var routeExclusions = tun["route-exclude-address"] === undefined
        ? []
        : tun["route-exclude-address"];
    if (!mihomoIsStringArray(routeExclusions)) {
        throw new Error(SCRIPT_NAME + " Mihomo tun.route-exclude-address must be an array of strings");
    }

    document.proxies.forEach(function(proxy) {
        if (proxy.name === "TAILSCALE" && !mihomoIsExactTailscaleProxy(proxy)) {
            throw new Error(SCRIPT_NAME + " Mihomo found incompatible proxy named TAILSCALE");
        }
    });

    var anchorIndex = mihomoFirstAnchorIndex(document.rules, [
        "RULE-SET,private,",
        "GEOIP,CN,",
        "MATCH,"
    ]);
    if (anchorIndex < 0) {
        throw new Error(SCRIPT_NAME + " Mihomo cannot find a safe rule anchor");
    }
    if (document.rules.some(function(rule) { return MIHOMO_EXTERNAL_ROUTE_RULES.indexOf(rule) >= 0; })) {
        throw new Error(SCRIPT_NAME + " Mihomo requires removing the Tailscale coexistence processor first");
    }

    var proxies = [];
    var hasTailscaleProxy = false;
    document.proxies.forEach(function(proxy) {
        if (proxy.name !== "TAILSCALE") {
            proxies.push(proxy);
        } else if (!hasTailscaleProxy) {
            proxies.push(mihomoTailscaleProxy(args.authKey));
            hasTailscaleProxy = true;
        }
    });
    if (!hasTailscaleProxy) proxies.push(mihomoTailscaleProxy(args.authKey));

    var rules = document.rules.filter(function(rule) { return MIHOMO_TAILSCALE_RULES.indexOf(rule) < 0; });
    var insertionIndex = document.rules
        .slice(0, anchorIndex)
        .filter(function(rule) { return MIHOMO_TAILSCALE_RULES.indexOf(rule) < 0; })
        .length;
    rules.splice.apply(rules, [insertionIndex, 0].concat(MIHOMO_TAILSCALE_RULES));

    var updated = {
        ...document,
        proxies: proxies,
        rules: rules,
        dns: {
            ...dns,
            "fake-ip-filter": mihomoEnsureOneExactValue(fakeIPFilter, "+.ts.net"),
            "nameserver-policy": {
                ...(dns["nameserver-policy"] || {}),
                "+.ts.net": "100.100.100.100"
            }
        },
        tun: {
            ...tun,
            "route-exclude-address": routeExclusions.filter(function(value) {
                return MIHOMO_TAILSCALE_RANGES.indexOf(value) < 0;
            })
        }
    };

    return api.yaml.stringify(updated);
}

var MIHOMO_TAILSCALE_RANGES = ["100.64.0.0/10", "fd7a:115c:a1e0::/48"];
var MIHOMO_TAILSCALE_RULES = [
    "DOMAIN-SUFFIX,ts.net,TAILSCALE",
    "IP-CIDR,100.64.0.0/10,TAILSCALE,no-resolve",
    "IP-CIDR6,fd7a:115c:a1e0::/48,TAILSCALE,no-resolve"
];
var MIHOMO_EXTERNAL_ROUTE_RULES = [
    "IP-CIDR,100.64.0.0/10,DIRECT,no-resolve",
    "IP-CIDR6,fd7a:115c:a1e0::/48,DIRECT,no-resolve"
];

function mihomoIsExactTailscaleProxy(proxy) {
    var keys = Object.keys(proxy).sort();
    var baseKeys = ["accept-routes", "ephemeral", "name", "type", "udp"];
    var authKeys = ["accept-routes", "auth-key", "ephemeral", "name", "type", "udp"];
    var expectedKeys = Object.hasOwn(proxy, "auth-key") ? authKeys : baseKeys;
    return keys.length === expectedKeys.length
        && keys.every(function(key, index) { return key === expectedKeys[index]; })
        && proxy.name === "TAILSCALE"
        && proxy.type === "tailscale"
        && proxy.ephemeral === false
        && proxy.udp === true
        && proxy["accept-routes"] === false
        && (!Object.hasOwn(proxy, "auth-key") || typeof proxy["auth-key"] === "string");
}

function mihomoTailscaleProxy(authKey) {
    return {
        name: "TAILSCALE",
        type: "tailscale",
        ...(authKey ? {"auth-key": authKey} : {}),
        ephemeral: false,
        udp: true,
        "accept-routes": false
    };
}

function mihomoFirstAnchorIndex(rules, prefixes) {
    for (var index = 0; index < prefixes.length; index += 1) {
        var found = rules.findIndex(function(rule) { return rule.indexOf(prefixes[index]) === 0; });
        if (found >= 0) return found;
    }
    return -1;
}

function mihomoIsStringArray(value) {
    return Array.isArray(value) && value.every(function(item) { return typeof item === "string"; });
}

function mihomoEnsureOneExactValue(values, expected) {
    var result = [];
    var found = false;
    values.forEach(function(value) {
        if (value !== expected) {
            result.push(value);
        } else if (!found) {
            result.push(value);
            found = true;
        }
    });
    if (!found) result.push(expected);
    return result;
}

function mihomoIsObject(value) {
    return typeof value === "object" && value !== null && !Array.isArray(value);
}

function applySingBox(content, args, api) {
    var document = api.json.parse(content);
    if (!singBoxIsObject(document)) {
        throw new Error(SCRIPT_NAME + " sing-box document requires a JSON object");
    }

    var inbounds = singBoxRequiredObjectArray(
        document.inbounds,
        SCRIPT_NAME + " sing-box document requires inbounds to be an array of objects"
    );
    var tunIndex = singBoxSelectManagedTunIndex(inbounds);
    var selectedTun = inbounds[tunIndex];
    var endpoints = singBoxOptionalObjectArray(
        document.endpoints,
        SCRIPT_NAME + " sing-box endpoints must be an array of objects"
    );
    var outbounds = singBoxOptionalObjectArray(
        document.outbounds,
        SCRIPT_NAME + " sing-box outbounds must be an array of objects"
    );
    var dns = singBoxOptionalObject(
        document.dns,
        SCRIPT_NAME + " sing-box dns must be an object"
    );
    var dnsServers = singBoxOptionalObjectArray(
        dns.servers,
        SCRIPT_NAME + " sing-box dns.servers must be an array of objects"
    );
    var dnsRules = singBoxOptionalObjectArray(
        dns.rules,
        SCRIPT_NAME + " sing-box dns.rules must be an array of objects"
    );
    var route = singBoxRequiredObject(
        document.route,
        SCRIPT_NAME + " sing-box document requires a route object"
    );
    var routeRules = singBoxRequiredObjectArray(
        route.rules,
        SCRIPT_NAME + " sing-box route.rules must be an array of objects"
    );
    if (routeRules.some(function(rule) {
        return SING_BOX_EXTERNAL_ROUTE_RULES.some(function(externalRule) {
            return singBoxExactEqual(rule, externalRule);
        });
    })) {
        throw new Error(SCRIPT_NAME + " sing-box requires removing the Tailscale coexistence processor first");
    }

    endpoints.forEach(function(endpoint) {
        if (endpoint.tag === "ts-ep" && !singBoxIsCompatibleNativeEndpoint(endpoint, args.subnets.length > 0)) {
            throw new Error(SCRIPT_NAME + " sing-box found incompatible endpoint tag ts-ep");
        }
    });
    outbounds.forEach(function(outbound) {
        if (outbound.tag === "ts-ep") {
            throw new Error(SCRIPT_NAME + " sing-box found incompatible outbound tag ts-ep");
        }
    });
    dnsServers.forEach(function(server) {
        if (server.tag === "ts-dns" && (
            server.accept_search_domain !== undefined && typeof server.accept_search_domain !== "boolean"
            || !singBoxExactEqual({...server, accept_search_domain: true}, SING_BOX_NATIVE_DNS_SERVER)
        )) {
            throw new Error(SCRIPT_NAME + " sing-box found incompatible DNS server tag ts-dns");
        }
    });

    var localTags = new Set(dnsServers
        .filter(function(server) { return server.type === "local" && typeof server.tag === "string"; })
        .map(function(server) { return server.tag; }));
    var anchorIndex = singBoxFirstAnchorIndex(routeRules, localTags);
    if (anchorIndex < 0) throw new Error(SCRIPT_NAME + " sing-box cannot find a safe rule anchor");
    var nativeRule = args.subnets.length ? SING_BOX_NATIVE_PEERS_RULE : SING_BOX_NATIVE_ROUTE_RULE;
    var subnetRule = {ip_cidr: args.subnets, action: "route", outbound: "ts-ep"};
    var advertiseRule = {inbound: ["ts-ep"], ip_cidr: args.advertiseRoutes, action: "route", outbound: "direct"};
    var managedRules = [SING_BOX_NATIVE_ROUTE_RULE, SING_BOX_NATIVE_PEERS_RULE];
    if (args.subnets.length) managedRules.push(subnetRule);
    function keepRouteRule(rule) {
        return !singBoxIsManagedAdvertiseRule(rule)
            && !managedRules.some(function(managed) { return singBoxExactEqual(rule, managed); });
    }
    var updatedRouteRules = routeRules.filter(keepRouteRule);
    var routeInsertionIndex = routeRules.slice(0, anchorIndex).filter(keepRouteRule).length;
    var injectedNativeRules = args.advertiseRoutes.length ? [advertiseRule, nativeRule] : [nativeRule];
    updatedRouteRules.splice.apply(updatedRouteRules, [routeInsertionIndex, 0].concat(injectedNativeRules));
    if (args.subnets.length) {
        var firstRoute = updatedRouteRules.findIndex(function(rule) {
            return !singBoxExactEqual(rule, nativeRule)
                && !singBoxExactEqual(rule, advertiseRule)
                && (rule.outbound !== undefined || rule.action === "hijack-dns" || rule.action === "bypass");
        });
        updatedRouteRules.splice(firstRoute, 0, subnetRule);
    }

    var fakeTags = new Set(dnsServers
        .filter(function(server) { return server.type === "fakeip" && typeof server.tag === "string"; })
        .map(function(server) { return server.tag; }));
    var retainedDNSRules = dnsRules.filter(function(rule) {
        return !singBoxExactEqual(rule, SING_BOX_NATIVE_DNS_RULE);
    });
    var dnsInsertionIndex = retainedDNSRules.findIndex(function(rule) {
        var patterns = Array.isArray(rule.domain_regex) ? rule.domain_regex : [rule.domain_regex];
        return singBoxIsLocalDNSServerTag(rule.server, localTags) && patterns.indexOf("^[^.]+$") >= 0;
    });
    if (dnsInsertionIndex < 0) {
        dnsInsertionIndex = retainedDNSRules.findIndex(function(rule) {
            return typeof rule.server === "string" && fakeTags.has(rule.server);
        });
    }
    retainedDNSRules.splice(dnsInsertionIndex < 0 ? retainedDNSRules.length : dnsInsertionIndex, 0, SING_BOX_NATIVE_DNS_RULE);

    var updatedInbounds = inbounds.slice();
    updatedInbounds[tunIndex] = singBoxNativeTun(selectedTun, args.subnets);
    var updated = {
        ...document,
        endpoints: singBoxEnsureOneTaggedObject(endpoints, singBoxNativeEndpoint(args)),
        dns: {
            ...dns,
            servers: singBoxEnsureOneTaggedObject(dnsServers, SING_BOX_NATIVE_DNS_SERVER),
            rules: retainedDNSRules
        },
        inbounds: updatedInbounds,
        route: {...route, rules: updatedRouteRules}
    };
    return api.json.stringify(updated);
}

var SING_BOX_TAILSCALE_RANGES = ["100.64.0.0/10", "fd7a:115c:a1e0::/48"];
var SING_BOX_NATIVE_ENDPOINT = {
    type: "tailscale",
    tag: "ts-ep",
    ephemeral: false
};
var SING_BOX_NATIVE_DNS_SERVER = {
    type: "tailscale",
    tag: "ts-dns",
    endpoint: "ts-ep",
    accept_default_resolvers: false,
    accept_search_domain: true
};
var SING_BOX_NATIVE_DNS_RULE = {preferred_by: "ts-dns", action: "route", server: "ts-dns"};
var SING_BOX_NATIVE_ROUTE_RULE = {preferred_by: ["ts-ep"], action: "route", outbound: "ts-ep"};
// 启用 accept_routes 后，preferred_by 还会匹配其他已发布的子网。
var SING_BOX_NATIVE_PEERS_RULE = {
    type: "logical", mode: "and", action: "route", outbound: "ts-ep",
    rules: [
        {preferred_by: ["ts-ep"]},
        {type: "logical", mode: "or", rules: [
            {ip_cidr: SING_BOX_TAILSCALE_RANGES},
            {ip_cidr: ["0.0.0.0/0", "::/0"], invert: true}
        ]}
    ]
};
var SING_BOX_EXTERNAL_ROUTE_RULES = [
    {domain_suffix: ["tailscale.com"], outbound: "direct"},
    {ip_cidr: SING_BOX_TAILSCALE_RANGES, outbound: "direct"}
];

function singBoxNativeEndpoint(args) {
    return {
        ...SING_BOX_NATIVE_ENDPOINT,
        accept_routes: args.subnets.length > 0,
        ...(args.advertiseRoutes.length ? {advertise_routes: args.advertiseRoutes} : {}),
        ...(args.authKey ? {auth_key: args.authKey} : {})
    };
}

function singBoxNativeTun(tun, subnets) {
    var excluded = singBoxTunPrefixes(tun.route_exclude_address, "route_exclude_address").filter(function(cidr) {
        return SING_BOX_TAILSCALE_RANGES.indexOf(cidr) < 0;
    });
    if (!subnets.length) return {...tun, route_exclude_address: excluded};

    var included = singBoxTunPrefixes(tun.route_address, "route_address").slice();
    // Apple 客户端添加具体子网时还需保留原地址族的默认路由。
    var splitFamilies = new Set(included.map(function(cidr) { return parseSubnet(cidr).width; }));
    subnets.forEach(function(cidr) {
        var width = parseSubnet(cidr).width;
        if (tun.auto_route && !splitFamilies.has(width) && !tun.route_address_set?.length) {
            included.push(width === 32 ? "0.0.0.0/0" : "::/0");
            splitFamilies.add(width);
        }
        if (included.indexOf(cidr) < 0) included.push(cidr);
    });
    return {...tun, auto_route: true, route_address: included, route_exclude_address: subtractSubnets(excluded, subnets)};
}

function singBoxTunPrefixes(value, field) {
    if (typeof value === "string") return [value];
    return singBoxOptionalStringArray(value, SCRIPT_NAME + " sing-box TUN " + field + " requires CIDRs");
}

function singBoxIsCompatibleNativeEndpoint(endpoint, acceptRoutes) {
    var allowed = ["accept_routes", "advertise_routes", "auth_key", "ephemeral", "tag", "type"];
    var keys = Object.keys(endpoint);
    return Object.hasOwn(endpoint, "accept_routes")
        && keys.every(function(key) { return allowed.indexOf(key) >= 0; })
        && endpoint.type === SING_BOX_NATIVE_ENDPOINT.type
        && endpoint.tag === SING_BOX_NATIVE_ENDPOINT.tag
        && endpoint.ephemeral === SING_BOX_NATIVE_ENDPOINT.ephemeral
        && (endpoint.accept_routes === false || endpoint.accept_routes === acceptRoutes)
        && (!Object.hasOwn(endpoint, "auth_key") || typeof endpoint.auth_key === "string")
        && (!Object.hasOwn(endpoint, "advertise_routes") || (
            Array.isArray(endpoint.advertise_routes)
            && endpoint.advertise_routes.every(function(item) { return typeof item === "string"; })
        ));
}

function singBoxIsManagedAdvertiseRule(rule) {
    return singBoxIsObject(rule)
        && Object.keys(rule).length === 4
        && singBoxExactEqual(rule.inbound, ["ts-ep"])
        && rule.action === "route"
        && rule.outbound === "direct"
        && Array.isArray(rule.ip_cidr)
        && rule.ip_cidr.every(function(item) { return typeof item === "string"; });
}

function singBoxIsLocalDNSServerTag(tag, localTags) {
    return typeof tag === "string" && (tag === "dns-local" || localTags.has(tag));
}

function singBoxFirstAnchorIndex(rules, localTags) {
    var localResolve = rules.findIndex(function(rule) {
        return rule.action === "resolve" && singBoxIsLocalDNSServerTag(rule.server, localTags);
    });
    if (localResolve >= 0) return localResolve;
    var privateRuleSet = rules.findIndex(function(rule) {
        return singBoxContainsPrivateRuleSet(rule.rule_set);
    });
    if (privateRuleSet >= 0) return privateRuleSet;
    var privateIP = rules.findIndex(function(rule) { return rule.ip_is_private === true; });
    if (privateIP >= 0) return privateIP;
    return rules.findIndex(singBoxIsMatchAllFinalRule);
}

function singBoxContainsPrivateRuleSet(value) {
    return Array.isArray(value) ? value.indexOf("private") >= 0 : value === "private";
}

function singBoxIsMatchAllFinalRule(rule) {
    if (typeof rule.outbound !== "string") return false;
    return Object.keys(rule).every(function(key) {
        return key === "outbound" || key === "action" && rule.action === "route";
    });
}

function singBoxSelectManagedTunIndex(inbounds) {
    var tagged = [];
    var tun = [];
    inbounds.forEach(function(inbound, index) {
        if (inbound.tag === "tun-in") tagged.push(index);
        if (inbound.type === "tun") tun.push(index);
    });
    if (tagged.some(function(index) { return inbounds[index].type !== "tun"; })) {
        throw new Error(SCRIPT_NAME + " sing-box inbound tagged tun-in must have type tun");
    }
    if (tagged.length > 1 || tun.length > 1) {
        throw new Error(SCRIPT_NAME + " sing-box found ambiguous TUN inbounds");
    }
    if (tun.length !== 1) {
        throw new Error(SCRIPT_NAME + " sing-box requires a TUN inbound");
    }
    return tun[0];
}

function singBoxEnsureOneTaggedObject(values, expected) {
    var result = [];
    var found = false;
    values.forEach(function(value) {
        if (value.tag !== expected.tag) {
            result.push(value);
        } else if (!found) {
            result.push(expected);
            found = true;
        }
    });
    if (!found) result.push(expected);
    return result;
}

function singBoxExactEqual(left, right) {
    if (left === right) return true;
    if (Array.isArray(left) || Array.isArray(right)) {
        return Array.isArray(left) && Array.isArray(right)
            && left.length === right.length
            && left.every(function(value, index) { return singBoxExactEqual(value, right[index]); });
    }
    if (!singBoxIsObject(left) || !singBoxIsObject(right)) return false;
    var leftKeys = Object.keys(left);
    var rightKeys = Object.keys(right);
    return leftKeys.length === rightKeys.length && leftKeys.every(function(key) {
        return Object.prototype.hasOwnProperty.call(right, key) && singBoxExactEqual(left[key], right[key]);
    });
}

function singBoxRequiredObject(value, message) {
    if (!singBoxIsObject(value)) throw new Error(message);
    return value;
}

function singBoxRequiredObjectArray(value, message) {
    if (!Array.isArray(value) || value.some(function(item) { return !singBoxIsObject(item); })) {
        throw new Error(message);
    }
    return value;
}

function singBoxOptionalObjectArray(value, message) {
    if (value === undefined) return [];
    return singBoxRequiredObjectArray(value, message);
}

function singBoxOptionalStringArray(value, message) {
    if (value === undefined) return [];
    if (!Array.isArray(value) || value.some(function(item) { return typeof item !== "string"; })) {
        throw new Error(message);
    }
    return value;
}

function singBoxOptionalObject(value, message) {
    if (value === undefined) return {};
    return singBoxRequiredObject(value, message);
}

function singBoxIsObject(value) {
    return typeof value === "object" && value !== null && !Array.isArray(value);
}

function ipv4Octets(address) {
    var octets = address.split(".");
    if (octets.length !== 4 || !octets.every(function(octet) {
        return /^(0|[1-9][0-9]{0,2})$/.test(octet) && Number(octet) < 256;
    })) return null;
    return octets.map(Number);
}

function parseSubnet(cidr) {
    function invalid() { throw new Error(SCRIPT_NAME + " invalid CIDR: " + cidr); }
    if (typeof cidr !== "string") invalid();
    var parts = cidr.split("/");
    if (parts.length !== 2 || !/^(0|[1-9][0-9]{0,2})$/.test(parts[1])) invalid();
    var address = parts[0], bits = Number(parts[1]);
    var width = address.includes(":") ? 128 : 32;
    if (bits > width) invalid();

    var value;
    if (width === 32) {
        var octets = ipv4Octets(address);
        if (!octets) invalid();
        value = BigInt(octets.reduce(function(acc, octet) { return acc * 256 + octet; }, 0));
    } else {
        // IPv4 尾部占两个 IPv6 分组。
        if (address.includes(".")) {
            var tail = address.lastIndexOf(":") + 1;
            var embedded = ipv4Octets(address.slice(tail));
            if (!embedded) invalid();
            address = address.slice(0, tail) + (embedded[0] * 256 + embedded[1]).toString(16)
                + ":" + (embedded[2] * 256 + embedded[3]).toString(16);
        }
        var halves = address.split("::");
        var left = halves[0] ? halves[0].split(":") : [];
        var right = halves[1] ? halves[1].split(":") : [];
        var missing = 8 - left.length - right.length;
        if (halves.length > 2 || (halves.length === 2 ? missing < 1 : missing !== 0)) invalid();
        var groups = left.concat(Array(missing).fill("0"), right);
        if (!groups.every(function(group) { return /^[a-f0-9]{1,4}$/i.test(group); })) invalid();
        value = BigInt("0x" + groups.map(function(group) { return group.padStart(4, "0"); }).join(""));
    }
    var hostBits = BigInt(width - bits);
    return {address: (value >> hostBits) << hostBits, bits: bits, width: width};
}

function formatSubnet(subnet) {
    var hex = subnet.address.toString(16).padStart(subnet.width / 4, "0");
    if (subnet.width === 32) {
        return hex.match(/../g).map(function(octet) { return parseInt(octet, 16); }).join(".") + "/" + subnet.bits;
    }
    var groups = hex.match(/..../g).map(function(group) { return parseInt(group, 16).toString(16); });
    var start = 0, length = 1;
    for (var index = 0; index < groups.length;) {
        var end = index;
        while (end < groups.length && groups[end] === "0") end++;
        if (end - index > length) {
            start = index;
            length = end - index;
        }
        index = end + 1;
    }
    var address = length === 1 ? groups.join(":")
        : groups.slice(0, start).join(":") + "::" + groups.slice(start + length).join(":");
    return address + "/" + subnet.bits;
}

function containsSubnet(outer, inner) {
    return outer.width === inner.width && outer.bits <= inner.bits
        && ((outer.address ^ inner.address) >> BigInt(outer.width - outer.bits)) === 0n;
}

function subtractSubnets(exclusions, subnets) {
    var targets = subnets.map(parseSubnet);
    var result = [];
    function retain(prefix, candidates, original) {
        if (candidates.some(function(target) { return containsSubnet(target, prefix); })) return;
        var inside = candidates.filter(function(target) { return containsSubnet(prefix, target); });
        if (!inside.length) {
            result.push(original || formatSubnet(prefix));
            return;
        }
        var next = prefix.bits + 1;
        var halfSize = 1n << BigInt(prefix.width - next);
        retain({address: prefix.address, bits: next, width: prefix.width}, inside);
        retain({address: prefix.address + halfSize, bits: next, width: prefix.width}, inside);
    }
    exclusions.forEach(function(cidr) { retain(parseSubnet(cidr), targets, cidr); });
    return result;
}
