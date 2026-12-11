// Generates prettier-cases.json: random documents printed by Prettier's document printer, so that
// the Go port can be checked against it. Run with the path of a Prettier installation:
//
//	node generate.mjs /path/to/node_modules/prettier > prettier-cases.json
import { pathToFileURL } from "node:url";
import { join } from "node:path";

const prettierDir = process.argv[2];
const { builders: b, printer } = await import(pathToFileURL(join(prettierDir, "doc.mjs")).href);

// A small deterministic random number generator, so that the cases are reproducible.
let seed = 12345;
const random = () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648);
const pick = (a) => a[Math.floor(random() * a.length)];

const words = ["a", "bb", "ccc", "dddd", "eeeee", "foo(", ")", "[", "]", ",", ";", "x = ", "=> ", "{", "}", "日本", "é", ""];

// gen returns [prettier doc, JSON description] pairs.
let nextId = 1;
function gen(depth, ids) {
  const leaf = depth <= 0 || random() < 0.25;
  if (leaf) {
    switch (Math.floor(random() * 10)) {
      case 0: return [b.line, { t: "line" }];
      case 1: return [b.softline, { t: "softline" }];
      case 2: return random() < 0.3 ? [b.hardline, { t: "hardline" }] : [b.line, { t: "line" }];
      case 3: return random() < 0.2 ? [b.literalline, { t: "literalline" }] : [b.softline, { t: "softline" }];
      case 4: return random() < 0.2 ? [b.breakParent, { t: "breakParent" }] : ["  ", "  "];
      case 5: return random() < 0.2 ? [b.trim, { t: "trim" }] : [" ", " "];
      case 6: return random() < 0.3 ? [b.lineSuffixBoundary, { t: "lineSuffixBoundary" }] : ["z", "z"];
      default: { const w = pick(words); return [w, w]; }
    }
  }
  const children = (n) => {
    const docs = [], json = [];
    for (let i = 0; i < n; i++) {
      const [d, j] = gen(depth - 1, ids);
      docs.push(d); json.push(j);
    }
    return [docs, json];
  };
  switch (Math.floor(random() * 11)) {
    case 0: case 1: {
      const [docs, json] = children(1 + Math.floor(random() * 5));
      return [docs, json];
    }
    case 2: case 3: {
      const [docs, json] = children(1 + Math.floor(random() * 5));
      const shouldBreak = random() < 0.1;
      const id = random() < 0.3 ? nextId++ : 0;
      const sym = id ? Symbol("g" + id) : undefined;
      if (id) ids.push([id, sym]);
      return [b.group(docs, { shouldBreak, id: sym }), { t: "group", c: json, break: shouldBreak, id }];
    }
    case 4: {
      const [a, ja] = gen(depth - 1, ids), [c, jc] = gen(depth - 1, ids), [d, jd] = gen(depth - 1, ids);
      return [b.conditionalGroup([a, c, d]), { t: "conditionalGroup", states: [ja, jc, jd] }];
    }
    case 5: {
      const [d, j] = gen(depth - 1, ids);
      return [b.indent(d), { t: "indent", c: j }];
    }
    case 6: {
      const [d, j] = gen(depth - 1, ids);
      const n = pick([2, 4, -1, "> ", Number.NEGATIVE_INFINITY, "root"]);
      const doc = n === "root" ? b.markAsRoot(d) : n === Number.NEGATIVE_INFINITY ? b.dedentToRoot(d) : b.align(n, d);
      const jn = n === Number.NEGATIVE_INFINITY ? "toRoot" : n;
      return [doc, { t: "align", n: jn, c: j }];
    }
    case 7: {
      const [x, jx] = gen(depth - 1, ids), [y, jy] = gen(depth - 1, ids);
      const [id, sym] = ids.length > 0 && random() < 0.5 ? pick(ids) : [0, undefined];
      return [b.ifBreak(x, y, { groupId: sym }), { t: "ifBreak", break: jx, flat: jy, id }];
    }
    case 8: {
      const [x, jx] = gen(depth - 1, ids);
      if (ids.length === 0) return [b.indent(x), { t: "indent", c: jx }];
      const [id, sym] = pick(ids);
      const negate = random() < 0.3;
      return [b.indentIfBreak(x, { groupId: sym, negate }), { t: "indentIfBreak", c: jx, id, negate }];
    }
    case 9: {
      const [docs, json] = children(1 + Math.floor(random() * 3));
      return [b.lineSuffix(docs), { t: "lineSuffix", c: json }];
    }
    default: {
      const parts = [], json = [];
      const n = 1 + Math.floor(random() * 6);
      for (let i = 0; i < n; i++) {
        const [d, j] = gen(depth - 1, ids);
        parts.push(d); json.push(j);
        if (i < n - 1) {
          const sep = pick([[b.line, { t: "line" }], [b.softline, { t: "softline" }], [[",", b.line], [",", { t: "line" }]]]);
          parts.push(sep[0]); json.push(sep[1]);
        }
      }
      return [b.fill(parts), { t: "fill", parts: json }];
    }
  }
}

const cases = [];
for (let i = 0; i < 1500; i++) {
  nextId = 1;
  const [d, json] = gen(2 + Math.floor(random() * 5), []);
  const width = pick([0, 5, 10, 20, 40, 80]);
  const tabWidth = pick([2, 4]);
  const useTabs = random() < 0.3;
  let output;
  try {
    output = printer.printDocToString(d, { printWidth: width, tabWidth, useTabs }).formatted;
  } catch (e) {
    continue;
  }
  cases.push({ doc: json, width, tabWidth, useTabs, output });
}
process.stdout.write(JSON.stringify(cases) + "\n");
