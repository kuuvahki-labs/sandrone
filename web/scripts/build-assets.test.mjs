import assert from "node:assert/strict";
import { Buffer } from "node:buffer";
import { brotliDecompressSync } from "node:zlib";
import { mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";

import {
  brotliThresholdBytes,
  precompressAssets,
} from "./precompress-assets.mjs";

test("precompressAssets writes Brotli variants only for eligible JS and CSS", async (t) => {
  const root = await mkdtemp(join(tmpdir(), "sandrone-web-assets-"));
  t.after(async () => {
    await rm(root, { force: true, recursive: true });
  });

  const largeJS = Buffer.from("const sandrone = true;\n".repeat(512));
  const largeCSS = Buffer.from(".sandrone{display:block}\n".repeat(384));
  const smallJS = Buffer.alloc(brotliThresholdBytes - 1, 0x61);
  const image = Buffer.alloc(brotliThresholdBytes + 1, 0x62);
  await writeFile(join(root, "app.js"), largeJS);
  await writeFile(join(root, "app.css"), largeCSS);
  await writeFile(join(root, "small.js"), smallJS);
  await writeFile(join(root, "logo.png"), image);

  await precompressAssets(root);

  assert.deepEqual(brotliDecompressSync(await readFile(join(root, "app.js.br"))), largeJS);
  assert.deepEqual(brotliDecompressSync(await readFile(join(root, "app.css.br"))), largeCSS);
  await assert.rejects(stat(join(root, "small.js.br")), { code: "ENOENT" });
  await assert.rejects(stat(join(root, "logo.png.br")), { code: "ENOENT" });
});
