const animal = isBird ? "bird" : isCat ? "cat" : isDog ? "dog" : "probably a fish or something else entirely";
const short = a ? b : c;
const message = i % 3 === 0 && i % 5 === 0 ? "fizzbuzz" : i % 3 === 0 ? "fizz" : i % 5 === 0 ? "buzz" : String(i);
function f() {
  return someCondition && anotherCondition ? someVeryLongFunctionName(argumentOne) : otherwise(argumentTwo, three);
}
function g() {
  return x ? y : z ? w : v;
}
const value = (someLongConditionExpression ? someValueWhenTrueThatIsLong : someOtherValueWhenFalse).toString();
foo(condition ? { a: 1, b: 2, c: 3, d: 4, e: 5, f: 6, g: 7 } : { h: 8, i: 9, j: 10, k: 11, l: 12 });
const result = foo != null ? foo : some + long + expression + that + goes + past + the + print + width;
const nested = a ? (b ? 1 : 2) : 3;
const commented = cond
  // when true
  ? yes
  // when false
  : no;
const blocky = cond ? /* inline */ yes : no;
x = (test ? consequentExpressionThatIsLong : alternateExpressionThatIsAlsoLong)(argument);
const inTest = (a ? b : c) ? d : e;
throw cond ? new Error("a very long error message here for testing") : new TypeError("another one");
