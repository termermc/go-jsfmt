class K extends Base {
  constructor() {
    super(); // call super
  }

  // between members

  get v() /* getter */ {
    return 1;
  }
  static s = 1 /* static */;
}
function last() {
  doThing();
  // trailing comment in block
}
function lastTwo() {
  doThing();

  // after blank line
  /* block after */
}
if (a) {
  x();
} else if (b) {
  // empty else-if
} else {
  y();
}
const chain = promise
  .then((x) => x) // first
  .then((y) => y) // second
  .catch(() => {}); // third
const t = cond
  ? /* yes */ a
  : /* no */ b;
const seq = (a, /* mid */ b);
foo(/* a */ a, /* b */ b);
foo(a /* a */, b /* b */);
const { x, // x
  y } = obj;
function params({ a, b }, /* rest */ ...rest) {}
const tpl = `line ${
  // comment in interpolation
  value
}`;
/* eslint-disable */
module.exports = {
  a, // a
  b /* b */,
};
let longer = someFunctionCall(argumentNumberOne, argumentNumberTwo); // a long trailing comment here
return_(
  a, /* weird */
);
const fnExpr = async function* gen() /* after */ {};
while (true) {
  break; // stop
}
