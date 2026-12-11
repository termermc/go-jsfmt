// Writes the expected outputs of the golden tests with Prettier, which jsfmt follows:
//
//	node testdata/golden/update.mjs path/to/node_modules/prettier
//
// For each input NAME.js and each option set VARIANT in variants.json, it writes
// NAME.VARIANT.out. Options use jsfmt's names; they are translated to Prettier's.
import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const dir = path.dirname(new URL(import.meta.url).pathname);
const prettierDir = process.argv[2];
if (!prettierDir) {
  console.error("usage: node update.mjs path/to/node_modules/prettier");
  process.exit(2);
}
const prettier = await import(pathToFileURL(path.join(prettierDir, "index.mjs")).href);
const variants = JSON.parse(fs.readFileSync(path.join(dir, "variants.json"), "utf8"));

function prettierOptions(options) {
  const out = { parser: "babel" };
  for (const [key, value] of Object.entries(options)) {
    if (key === "ternaryStyle") out.experimentalTernaries = value === "curious";
    else if (key === "operatorPosition") out.experimentalOperatorPosition = value;
    else out[key] = value;
  }
  return out;
}

for (const file of fs.readdirSync(dir).filter((f) => f.endsWith(".js")).sort()) {
  const src = fs.readFileSync(path.join(dir, file), "utf8");
  for (const [name, options] of Object.entries(variants)) {
    const out = await prettier.format(src, prettierOptions(options));
    fs.writeFileSync(path.join(dir, `${file.slice(0, -3)}.${name}.out`), out);
  }
}
