#!/usr/bin/env node
"use strict"
import def, { a as b, c } from "module"
import * as ns from './ns.js'
export { b as default2, c }
export * from "other"
export default class Shape extends Base {
  #radius = 1; static count = 0
  static { Shape.count++ }
  constructor(radius) { super(); this.#radius = radius }
  get area() { return Math.PI * this.#radius ** 2 }
  set area(value) { this.#radius = Math.sqrt(value / Math.PI) }
  async *items() { yield* this.list; for await (const x of stream) yield x }
  static #secret() { return #radius in this }
}
const { x, y: [first, ...rest], z = 3, ...others } = object
let longString = 'it\'s a "quoted" string', other = "plain", n = 0XFF + 1e10 + .5 + 5. + 1_000_000n
var re = /ab+c/gi, tpl = `line ${ value + 1 } and ${ nested(`inner ${deep}`) }`
label: for (let i = 0, j = 10; i < j; i++, j--) { if (i === 5) continue label; else if (i > 7) break label }
while (cond) doSomething()
do { x-- } while (x > 0)
for (const key in obj) if (Object.hasOwn(obj, key)) console.log(key)
switch (action.type) {
  case "add": { return state + 1 }
  case "remove":
  case "delete": return state - 1
  default: return state
}
try { risky() } catch { recover() } finally { cleanup() }
try { risky() } catch ({ message }) { log(message) }
const result = await fetch(url).then(response => response.json()).then(data => data.items.filter(item => item.active)).catch(error => console.error(error))
const veryLongVariableNameForTesting = someObject.someProperty.anotherProperty.yetAnotherProperty.finalProperty
someFunction(argumentNumberOne, argumentNumberTwo, argumentNumberThree, argumentNumberFour)
const curried = a => b => c => d => a + b + c + d
promise.then(function namedCallback(result) { return result * 2 })
useEffect(() => { subscribe(); return () => unsubscribe() }, [dependency])
const total = firstValue + secondValue * thirdValue - fourthValue / fifthValue + sixthValue % seventhValue
if (someCondition && anotherCondition || yetAnotherCondition && finalCondition && oneMoreConditionHere) {}
const obj2 = { method() {}, get prop() { return 1 }, [computed + key]: value, 'quoted-key': 1, "valid": 2, 3: three, async *gen() {}, shorthand }
const preserved = {
  a: 1, b: 2 }
const arr = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27]
const matrix = [[1, 0, 0], [0, 1, 0], [0, 0, 1]]
new Foo
new (getClass())()
new (a.b.c)
;(function iife() {})()
;[1, 2].forEach(n => n)
a = b ? c : d
x ??= y; x ||= z; x &&= w; x **= 2
const v = void 0, t = typeof x, d2 = delete obj[key], neg = -(-x), pos = +(+x), notnot = !!x
async function main() { await Promise.all([one(), two()]); for await (const chunk of source) process(chunk) }
function* counter() { let i = 0; while (true) yield i++ }
const optional = a?.b?.[c]?.(d) ?? fallback
debugger
with (scope) { value }
if (a) b(); else if (c) d(); else { e() }
const fn = function () {}, arrow = async () => {}, paramsArrow = async (a, b) => ({ a, b })
export const exported = 1, another = 2
export function exportedFunction() {}
export async function* exportedGenerator() {}
