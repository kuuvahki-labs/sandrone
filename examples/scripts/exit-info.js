/*
 * exit-info.js
 *
 * 通过代理请求 Cloudflare trace 探测出口信息（nodes-stage），向 node.meta 写入
 * exit.valid、exit.ip、exit.country 和 exit.duration_ms。单次探测不代表后续可用性。
 *
 * 参数：
 *   url          可选，trace 接口地址；默认 "https://www.cloudflare.com/cdn-cgi/trace"
 *   core         可选，探测核心；默认 "sing-box"，可选 "sing-box" / "mihomo"
 *   timeout_ms   可选，单节点超时毫秒数；默认 5000
 *   concurrency  可选，并发探测数；默认 4
 */
function main(input, api) {
  var args = input.args || {};
  var results = api.http.request(input.nodes, {
    url: args.url || "https://www.cloudflare.com/cdn-cgi/trace",
    core: args.core || "sing-box",
    method: "GET",
    timeout_ms: args.timeout_ms || 5000,
    concurrency: args.concurrency || 4,
    max_response_bytes: 65536
  });
  var byIndex = [];
  results.forEach(function (result) { byIndex[result.index] = result; });
  // 请求接口需要原始节点，完成查询后才能改写元数据。
  input.nodes.forEach(function (node, index) {
    node.meta = node.meta || {};
    delete node.meta["exit.ip"];
    delete node.meta["exit.country"];
    delete node.meta["exit.duration_ms"];
    node.meta["exit.valid"] = "false";
    var result = byIndex[index];
    var fields = {};
    var duplicate = false;
    if (result && typeof result.body === "string") result.body.split(/\r?\n/).forEach(function (line) {
      var separator = line.indexOf("=");
      if (separator > 0) {
        var key = line.slice(0, separator);
        if (Object.prototype.hasOwnProperty.call(fields, key)) duplicate = true;
        fields[key] = line.slice(separator + 1).trim();
      }
    });
    if (!result || result.error || duplicate || result.status_code !== 200 ||
        typeof result.duration_ms !== "number" || !isFinite(result.duration_ms) || result.duration_ms < 0) {
      api.warn({code: "exit_info_invalid", message: "No valid exit IP/country/duration observation", node_index: index});
      return;
    }
    node.meta["exit.valid"] = "true";
    node.meta["exit.ip"] = fields.ip;
    node.meta["exit.country"] = fields.loc;
    node.meta["exit.duration_ms"] = String(result.duration_ms);
  });
  return input;
}
