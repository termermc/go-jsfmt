const a = {
  key: // after colon
    value,
  /* before b */ b: 2,
  c: 3, // after c
  // before method
  m() {
    return 1;
  },
  fn /* before parens */ () {},
};
function foo(
  // leading param comment
  a,
  b, // after b
) {}
const p = new Promise((resolve) => {
  // comment
  resolve();
});
x = function /* name */ () {};
someFunction(arg1, arg2) // trailing call
  .then((r) => r);
const longVariableName = someCondition // why
  ? valueWhenTrue
  : valueWhenFalse;
if (a) {
  b();
} // after if block
else {
  c();
}
do {
  x++;
} while (x < 5); // after do
const s = "a" + /* mid */ "b";
const r = /* regex */ /ab+c/;
async function af() {
  await /* waiting */ thing();
}
const nested = {
  a: {
    // empty nested
  },
};
foo(() => {
  // only comment in arrow
});
foo(
  // leading arg comment
  a,
);
const [x1 /* first */, , /* hole */ x3] = arr;
for (let i = 0; /* test */ i < n; i++ /* update */) {}
throw /* why */ new Error("x");
export default /* def */ function () {}
export const e = 1; // exported
import def /* d */, { named } from "m";
var v1 = 1, // first
  v2 = 2; // second
let w = (
  // paren comment
  a + b
);
