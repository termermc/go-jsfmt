function f(/* no params */) {}
function g(a /* after a */, b) {}
function h(a, b /* last */) {}
function k() // after params
{
  return 1;
}
const o = {
  // only comment
};
const arr = [
  // only comment
];
call(/* nothing */);
call(a, /* inline */ b);
call(
  a, // trailing a
  b,
);
if (a) {
  // empty if
} else {
  // empty else
}
if (a) b();
// before else
else c();
if (/* lead */ a /* trail */) {
}
while (x /* w */) {}
for (;;) {} // forever
for (const a of b) /* body */ {}
switch (x) {
  // nothing
}
switch (x) {
  case 1: // one
    break;
  default:
  // def
}
try {
  // t
} catch (e) {
  // c
} finally {
  // f
}
label: // lbl
for (;;) {}
const fn = (a) => // arrow
  a + 1;
const fn2 = (a) /* before arrow */ => a;
const x = /* lead value */ 5;
const y = // eol after =
  { a: 1 };
let z = cond /* c */ ? a /* a */ : b; /* b */
z = cond
  // own line before consequent
  ? a
  // own line before alternate
  : b;
class A /* name */ extends B /* sup */ {
  // body only
}
class C {
  m() {} // after m
  /* before n */ n() {}
  #p = 1; // private
  static {
    // static block
  }
}
import { a /* a */, b } from "x"; // import
export {
  // nothing exported
};
export { c, /* d */ d };
const t = `${/* in template */ a}`;
foo(function () {
  // body
});
a = b // trailing b
  + c;
const v = [
  1, // one
  2,
  3, // three
];
/* prettier-ignore */
const   ugly  =  [1,2,
  3];
// prettier-ignore
matrix(
  1, 0, 0,
  0, 1, 0,
);
return_ = () => {
  return (
    // comment in return
    a && b
  );
};
new Foo(/* nothing */);
obj.method(/* x */).other(); // chain
obj
  // comment in chain
  .a()
  .b();
const { a /* pa */, b: /* pb */ bb } = c;
function dflt(a = /* d */ 1) {}
/**
 * JSDoc
 *   indented
 */
function documented() {}
/* multi
   line
     block */
const last = 1;
// trailing file comment
