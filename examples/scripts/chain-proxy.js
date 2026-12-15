/*
 * Sandrone Mihomo / sing-box 链式代理文件脚本
 *
 * 作为 file-stage script processor 使用，直接修改最终配置：
 *   1. 按 landing_pattern 识别落地代理并设置前置代理；
 *   2. 生成“前置代理”（含直连、前置自动测速及各前置节点）、“落地节点”和“⚡ 前置自动”分组；
 *   3. 将新建分组插到主选择组之后，并把“落地节点”加入主选择组成员列表。
 *
 * 参数（input.args）：
 *   chain_proxy        可选，默认启用，传入字符串 "0" 时跳过
 *   landing_pattern    必填，落地代理名称正则（忽略大小写）
 *   front_proxies      可选，前置节点/分组数组（或 JSON 数组字符串）；省略时使用全部非落地代理
 *   front_group        可选，前置分组名，默认“前置代理”
 *   landing_group      可选，落地分组名，默认“落地节点”
 *   front_auto_group   可选，前置自动测速分组名，默认“⚡ 前置自动”
 *
 * front_proxies 示例：
 *   ["香港节点", "日本节点"]
 *
 * Mihomo 为落地节点写入 dialer-proxy 并创建 select / url-test 组；sing-box 为代理
 * outbound 写入 detour 并创建 selector / urltest outbound。其他客户端不受支持。
 */

var SCRIPT_NAME = "chain-proxy.js";
var TEST_URL = "https://cp.cloudflare.com";
var GROUP_TYPES = {selector: true, urltest: true};
var NON_PROXY_TYPES = {selector: true, urltest: true, direct: true, block: true, dns: true};

var ADAPTERS = {
    "mihomo": {
        parse: parseMihomo,
        stringify: stringifyMihomo,
        candidates: mihomoCandidates,
        nameOf: mihomoNameOf,
        setDetour: setMihomoDetour,
        removeLandingMembers: removeMihomoLandingMembers,
        directMember: mihomoDirectMember,
        upsertGroups: upsertMihomoGroups,
        noLandingMessage: "landing_pattern 未匹配任何 Mihomo 节点，文件保持不变",
        emptyFrontMessage: "前置代理组不能为空"
    },
    "sing-box": {
        parse: parseSingBox,
        stringify: stringifySingBox,
        candidates: singBoxCandidates,
        nameOf: singBoxNameOf,
        setDetour: setSingBoxDetour,
        removeLandingMembers: removeSingBoxLandingMembers,
        directMember: singBoxDirectMember,
        upsertGroups: upsertSingBoxGroups,
        noLandingMessage: "landing_pattern 未匹配任何 sing-box 代理 outbound，文件保持不变",
        emptyFrontMessage: "前置代理 selector 不能为空"
    }
};

function main(input, api) {
    if (input?.args?.chain_proxy === "0") return input;
    requireFile(input);
    var adapter = ADAPTERS[input.file.kind];
    if (!adapter) {
        throw new Error(SCRIPT_NAME + " does not support file kind: " + input.file.kind);
    }

    var args = readArgs(input.args || {});
    var content = applyOperation(input.file.content, args, api, adapter);
    if (content !== undefined) input.file.content = content;
    return input;
}

function readArgs(args) {
    var frontGroup = readName(args.front_group, "前置代理");
    var landingGroup = readName(args.landing_group, "落地节点");
    var frontAutoGroup = readName(args.front_auto_group, "⚡ 前置自动");
    if (frontGroup === landingGroup || frontGroup === frontAutoGroup || landingGroup === frontAutoGroup) {
        throw new Error("前置组、前置自动组和落地组不能同名");
    }
    return {
        matcher: readPattern(args.landing_pattern),
        frontProxies: args.front_proxies,
        frontGroup: frontGroup,
        landingGroup: landingGroup,
        frontAutoGroup: frontAutoGroup
    };
}

function applyOperation(content, args, api, adapter) {
    var document = adapter.parse(content, api);
    var landing = [];
    var ordinary = [];

    adapter.candidates(document).forEach(function(candidate) {
        var name = adapter.nameOf(candidate);
        if (args.matcher.test(name)) {
            adapter.setDetour(candidate, args.frontGroup);
            landing.push(name);
        } else {
            ordinary.push(name);
        }
    });
    if (landing.length === 0) {
        api.warn({code: "chain_proxy_no_landing_nodes", message: adapter.noLandingMessage});
        return undefined;
    }

    var front = readStringList(args.frontProxies, ordinary);
    if (front.length === 0) throw new Error(adapter.emptyFrontMessage);
    var landingSet = toSet(landing);
    front.forEach(function(name) {
        if (name === args.frontGroup || name === args.landingGroup ||
            name === args.frontAutoGroup || landingSet[name]) {
            throw new Error("前置代理不能引用链式分组或落地代理: " + name);
        }
        adapter.removeLandingMembers(document, name, landing, landingSet);
    });

    var directTag = adapter.directMember(document);
    var autoMembers = front.filter(function(name) { return name !== directTag; });
    if (autoMembers.length === 0) throw new Error(adapter.emptyFrontMessage);

    var frontChoices = [args.frontAutoGroup].concat(autoMembers);
    if (directTag && directTag !== args.frontGroup && directTag !== args.landingGroup &&
        directTag !== args.frontAutoGroup && !landingSet[directTag]) {
        frontChoices = [directTag].concat(frontChoices);
    }

    adapter.upsertGroups(document, args, frontChoices, autoMembers, landing);
    return adapter.stringify(document, api);
}

function parseMihomo(content, api) {
    var document = api.yaml.parse(content);
    return document || {};
}

function stringifyMihomo(document, api) {
    return api.yaml.stringify(document);
}

function mihomoCandidates(document) {
    var proxies = Array.isArray(document.proxies) ? document.proxies : [];
    return proxies.filter(function(proxy) {
        return proxy && typeof proxy.name === "string";
    });
}

function mihomoNameOf(proxy) {
    return proxy.name;
}

function setMihomoDetour(proxy, frontGroup) {
    proxy["dialer-proxy"] = frontGroup;
}

function mihomoDirectMember() {
    return "DIRECT";
}

function removeMihomoLandingMembers(document, name, landing, landingSet) {
    var groups = Array.isArray(document["proxy-groups"]) ? document["proxy-groups"] : [];
    var group = findBy(groups, "name", name);
    if (!group) return;
    if (Array.isArray(group.proxies)) {
        group.proxies = group.proxies.filter(function(member) { return !landingSet[member]; });
    }
    if (group["include-all"] === true || group["include-all-proxies"] === true) {
        appendLandingExclusion(group, landing);
    }
}

function upsertMihomoGroups(document, args, frontChoices, autoMembers, landing) {
    var managed = toSet([args.frontGroup, args.landingGroup, args.frontAutoGroup]);
    var groups = Array.isArray(document["proxy-groups"]) ? document["proxy-groups"] : [];
    groups = groups.filter(function(group) {
        return !group || !managed[group.name];
    });

    var primaryIndex = findPrimaryMihomoGroupIndex(groups, document.rules);
    var insertIndex = primaryIndex >= 0 ? primaryIndex + 1 : 0;
    if (primaryIndex >= 0 && Array.isArray(groups[primaryIndex].proxies) &&
        autoMembers.indexOf(groups[primaryIndex].name) === -1) {
        groups[primaryIndex].proxies = insertAfterLead(groups[primaryIndex].proxies, args.landingGroup);
    }

    groups.splice(
        insertIndex,
        0,
        {name: args.frontGroup, type: "select", proxies: frontChoices},
        {name: args.landingGroup, type: "select", proxies: landing},
        {
            name: args.frontAutoGroup,
            type: "url-test",
            proxies: autoMembers,
            url: TEST_URL,
            interval: 300,
            tolerance: 50
        }
    );
    document["proxy-groups"] = groups;
}

function findPrimaryMihomoGroupIndex(groups, rules) {
    var matchTarget = "";
    if (Array.isArray(rules)) {
        for (var i = 0; i < rules.length; i += 1) {
            if (typeof rules[i] !== "string") continue;
            var parts = rules[i].split(",");
            if (parts[0] && parts[0].trim().toUpperCase() === "MATCH" && parts[1] && parts[1].trim()) {
                matchTarget = parts[1].trim();
                break;
            }
        }
    }
    if (matchTarget) {
        var matched = findIndexBy(groups, function(group) {
            return group && group.type === "select" && group.name === matchTarget;
        });
        if (matched >= 0) return matched;
    }
    return findIndexBy(groups, function(group) {
        return group && group.type === "select";
    });
}

function appendLandingExclusion(group, landing) {
    var pattern = "^(?:" + landing.map(escapeRegExp).join("|") + ")$";
    var current = typeof group["exclude-filter"] === "string" ? group["exclude-filter"] : "";
    if (current.indexOf(pattern) === -1) group["exclude-filter"] = current ? current + "|" + pattern : pattern;
}

function parseSingBox(content, api) {
    var document = api.json.parse(content);
    return document || {};
}

function stringifySingBox(document, api) {
    return api.json.stringify(document);
}

function singBoxCandidates(document) {
    var outbounds = Array.isArray(document.outbounds) ? document.outbounds : [];
    return outbounds.filter(isProxyOutbound);
}

function singBoxNameOf(outbound) {
    return outbound.tag;
}

function setSingBoxDetour(outbound, frontGroup) {
    outbound.detour = frontGroup;
}

function singBoxDirectMember(document) {
    var outbounds = Array.isArray(document.outbounds) ? document.outbounds : [];
    for (var index = 0; index < outbounds.length; index += 1) {
        var outbound = outbounds[index];
        if (outbound && outbound.type === "direct" &&
            typeof outbound.tag === "string" && outbound.tag.trim()) {
            return outbound.tag.trim();
        }
    }
    return null;
}

function removeSingBoxLandingMembers(document, tag, landing, landingSet) {
    var outbounds = Array.isArray(document.outbounds) ? document.outbounds : [];
    var group = findBy(outbounds, "tag", tag);
    if (!group || !GROUP_TYPES[group.type] || !Array.isArray(group.outbounds)) return;
    group.outbounds = group.outbounds.filter(function(member) { return !landingSet[member]; });
}

function upsertSingBoxGroups(document, args, frontChoices, autoMembers, landing) {
    var managed = toSet([args.frontGroup, args.landingGroup, args.frontAutoGroup]);
    var outbounds = Array.isArray(document.outbounds) ? document.outbounds : [];
    outbounds = outbounds.filter(function(outbound) {
        return !outbound || !managed[outbound.tag];
    });

    var primaryIndex = findPrimarySingBoxGroupIndex(outbounds, document.route);
    var insertIndex;
    if (primaryIndex >= 0) {
        insertIndex = primaryIndex + 1;
        if (Array.isArray(outbounds[primaryIndex].outbounds) &&
            autoMembers.indexOf(outbounds[primaryIndex].tag) === -1) {
            outbounds[primaryIndex].outbounds = insertAfterLead(outbounds[primaryIndex].outbounds, args.landingGroup);
        }
    } else {
        var firstNonGroup = findIndexBy(outbounds, function(outbound) {
            return !outbound || !GROUP_TYPES[outbound.type];
        });
        insertIndex = firstNonGroup >= 0 ? firstNonGroup : outbounds.length;
    }

    outbounds.splice(
        insertIndex,
        0,
        {type: "selector", tag: args.frontGroup, outbounds: frontChoices},
        {type: "selector", tag: args.landingGroup, outbounds: landing},
        {
            type: "urltest",
            tag: args.frontAutoGroup,
            outbounds: autoMembers,
            url: TEST_URL,
            interval: "5m",
            tolerance: 50
        }
    );
    document.outbounds = outbounds;
}

function findPrimarySingBoxGroupIndex(outbounds, route) {
    var finalTag = route && typeof route.final === "string" ? route.final.trim() : "";
    if (finalTag) {
        var matched = findIndexBy(outbounds, function(outbound) {
            return outbound && outbound.type === "selector" && outbound.tag === finalTag;
        });
        if (matched >= 0) return matched;
    }
    return findIndexBy(outbounds, function(outbound) {
        return outbound && outbound.type === "selector";
    });
}

function insertAfterLead(members, tag) {
    var filtered = members.filter(function(member) { return member !== tag; });
    if (filtered.length === 0) return [tag];
    return [filtered[0], tag].concat(filtered.slice(1));
}

function isProxyOutbound(outbound) {
    return outbound
        && typeof outbound.type === "string"
        && !NON_PROXY_TYPES[outbound.type]
        && typeof outbound.tag === "string"
        && outbound.tag.trim() !== "";
}

function findIndexBy(values, predicate) {
    for (var index = 0; index < values.length; index += 1) {
        if (predicate(values[index])) return index;
    }
    return -1;
}

function findBy(values, key, name) {
    for (var index = 0; index < values.length; index += 1) {
        if (values[index] && values[index][key] === name) return values[index];
    }
    return null;
}

function readStringList(value, fallback) {
    if (value === undefined || value === null || value === "") return fallback.slice();
    if (typeof value === "string" && value.trim().charAt(0) === "[") value = JSON.parse(value);
    if (!Array.isArray(value)) value = [value];
    return value.map(function(item) {
        if (typeof item !== "string" || !item.trim()) throw new Error("front_proxies 必须是非空字符串数组");
        return item.trim();
    }).filter(function(item, index, values) { return values.indexOf(item) === index; });
}

function readPattern(value) {
    if (typeof value !== "string" || !value.trim()) throw new Error("landing_pattern 必须是非空正则表达式");
    return new RegExp(value, "i");
}

function readName(value, fallback) {
    value = value === undefined || value === null ? fallback : String(value).trim();
    if (!value) throw new Error("分组名不能为空");
    return value;
}

function toSet(values) {
    var result = Object.create(null);
    values.forEach(function(value) { result[value] = true; });
    return result;
}

function escapeRegExp(value) {
    return String(value).replace(/[|\\{}()[\]^$+*?.-]/g, "\\$&");
}

function requireFile(input) {
    if (!input || input.stage !== "file" || !input.file ||
        typeof input.file.content !== "string") {
        throw new Error(SCRIPT_NAME + " requires file-stage text input");
    }
}
