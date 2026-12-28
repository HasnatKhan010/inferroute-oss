import { gzipSync } from "node:zlib";
import { build } from "esbuild";
import { readFile } from "node:fs/promises";

const license = await readFile("./node_modules/three/LICENSE", "utf8");
const outfile = "../../site/gateway.min.js";
await build({
  entryPoints: ["gateway.js"],
  bundle: true,
  format: "esm",
  target: "es2020",
  minify: true,
  banner: { js: "/*! Three.js\n" + license + "\n*/" },
  outfile,
  logLevel: "info",
});
const bytes = gzipSync(await readFile(outfile)).length;
console.log("Compressed scene size:", bytes, "bytes");
if (bytes > 200 * 1024)
  throw new Error("Scene exceeds the 200 KiB gzip budget");
