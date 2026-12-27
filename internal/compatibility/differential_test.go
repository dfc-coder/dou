package compatibility

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/dfc-coder/dou/internal/frontend"
	"github.com/dfc-coder/dou/internal/module"
	"github.com/dfc-coder/dou/internal/runtime"
)

// TestECMAScriptDifferential compares the same executable source in Dou and a
// reference engine. Node is a test tool, never a Dou runtime dependency.
func TestECMAScriptDifferential(t *testing.T) {
	if os.Getenv(frontend.TypeScriptCompilerEnv) == "" {
		t.Skipf("%s is not configured", frontend.TypeScriptCompilerEnv)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js reference executable is not installed")
	}
	cases := []struct {
		name   string
		source string
	}{
		{"falsy while", `let n = 0; while (false) { n++ } while (0) { n++ } while ("") { n++ } while (null) { n++ } while (undefined) { n++ } console.log(n)`},
		{"core coercion", `const key={toString(){return "k"}};const o={};o[key]=1;console.log(({valueOf(){return 42}})+1,[1]==1,String(1e21),"0x1F"*1,o.k)`},
		{"short circuit", `let n = 0; function hit() { n++; return 7 } false && hit(); true || hit(); console.log(n, true && 3, false || 4)`},
		{"conditional", `let n = 0; function hit() { n++; return 9 } console.log(true ? 5 : hit(), false ? hit() : 6, n)`},
		{"loop control", `let n = 0; for (let i = 0; i < 6; i++) { if (i === 2) continue; if (i === 5) break; n = n + i } console.log(n)`},
		{"lexical scope TDZ shadow closure", `let x=1;{let x=2;console.log(x)}try{console.log(y)}catch(e){console.log(e.name)}let y=3;const fs=[];for(let i=0;i<3;i++)fs.push(()=>i);console.log(x,fs.map(f=>f()).join())`},
		{"exception", `try { throw new TypeError("boom") } catch (err) { console.log(err.name, err.message) }`},
		{"promise", `console.log(await Promise.resolve(42))`},
		{"nullish selection", `let n = 0; function hit() { n++; return 17 } console.log(null ?? hit(), 0 ?? hit(), n)`},
		{"compound assignment lvalue", `let hits = 0; const box = {value: 2}; function get() { hits++; return box } get().value += 40; let n = 0; n ||= 3; n &&= 4; n ??= 9; console.log(box.value, hits, n)`},
		{"bitwise and exponentiation assignments", `let x=2; x**=3; x<<=1; x|=3; x&=18; x^=3; x>>=1; x>>>=1; const a=[2]; let i=0; a[i++] **= 3; console.log(x,a[0],i)`},
		{"extended loops", `let n = 0; for (const x of [2, 3]) { n += x } do { n++ } while (n < 7); console.log(n)`},
		{"M10 array transforms", `const a=[1,2,3]; console.log(a.map(x=>x*2).join(","),a.filter(x=>x>1).join(","),a.reduce((x,y)=>x+y,0),a.find(x=>x>1),a.some(x=>x===2),a.every(x=>x>0),a.includes(2),a.indexOf(3)); let n=0;a.forEach(x=>n+=x);console.log(n)`},
		{"M10 array mutations", `const a=[3,1,2];a.sort((a,b)=>a-b);a.push(4);console.log(a.pop(),a.shift(),a.unshift(9),a.splice(1,1,8).join(),a.slice(1).join(),a.reverse().join(),a.concat([6]).join(),Array.from("ab").join(),new Array(1,2).join())`},
		{"M10 string primitives", `const s=" Hello ";console.log(s.trim(),s.toUpperCase().trim(),s.toLowerCase().trim(),s.indexOf("e"),s.lastIndexOf("l"),s.charAt(2),"ab".repeat(2),"abc".replace("b","42"),"ab".padStart(4,"0"),"a".padEnd(3,"x"))`},
		{"M10 object enumeration freeze", `const o={z:1,a:2,"2":3,"1":4};console.log(Object.keys(o).join(),Object.values(o).join(),Object.entries(o)[2].join(),Object.hasOwn(o,"a")); Object.freeze(o);try{o.a=3}catch(e){console.log(e.name)}console.log(o.a,Object.isFrozen(o))`},
		{"M10 numeric standard library", `console.log(Number("42"),String(42),Boolean(0),parseInt("101",2),parseFloat("1.25foo"),isNaN("oops"),Number.isInteger(2),Math.sqrt(16),Math.pow(2,3),Math.max(1,8),Math.round(-1.5),Math.abs(-4),Infinity)`},
		{"M10 IIFE and named expression", `const f=function factorial(n){return n===0?1:n*factorial(n-1)}; console.log((function(x){return x+1})(41),f(5),await (async()=>42)())`},
		{"M10 constructors and receiver", `class A{value;static n=42;constructor(x){this.value=x} get(){return this.value}}const a=new A(7); const o={value:9,get(){return this.value}};console.log(a.get(),A.n,a instanceof A,o.get())`},
		{"class inheritance and Error", `class A{constructor(x){this._x=x}get x(){return this._x}set x(v){this._x=v}m(){return "A"}static s(){return "S"}}class B extends A{constructor(x){super(x)}m(){return super.m()+"B"}static t(){return super.s()+"T"}}const b=new B(2);b.x=3;class E extends Error{}const e=new E("boom");console.log(b.m(),B.t(),b.x,b instanceof A,e instanceof E,e instanceof Error,String(e),e.toString())`},
		{"finally scope on throw and loop exits", `function f(){let a=1;try{throw "X"}finally{console.log("fin",a)}}try{f()}catch(e){console.log("caught",e)}const r=[];for(const i of [1,2,3]){try{const j=i;if(j==2)continue;r.push(j)}finally{r.push("f")}}console.log(r.join())`},
		{"var scopes and constructor parameter prologue", `function g(){try{throw new Error("x")}catch(e){var m=e.message}return m}function k(){for(const x of [1,2,3]){var last=x}return last}class A{constructor(a=2,...r){console.log(a,r.length)}}console.log(g(),k());new A();new A(7,8,9)`},
		{"M10 finally abrupt completion", `let s="";function f(){try{return 42}finally{s+="x"}}console.log(f(),s);try{try{throw new Error("bad")}finally{console.log("clean")}}catch(e){console.log(e.message)};for(let i=0;i<3;i++){try{if(i===1)continue;if(i===2)break;console.log(i)}finally{console.log("end",i)}}`},
		{"M10 finally overrides and nested", `function f(){try{return 1}finally{return 2}};console.log(f());function g(){try{try{return 4}finally{console.log("inner")}}finally{console.log("outer")}}console.log(g());try{try{throw 1}finally{throw 2}}catch(e){console.log(e)}`},
		{"M10 operators and object deletion", `const o={x:1};console.log(1=="1",1!=2,2**3,5&3,5|2,5^1,1<<3,8>>2,-1>>>31,~3,+"3","x" in o,delete o.x,typeof missing)`},
		{"M10 destructuring and computed keys", `const [a=1,...b]=[undefined,2,3];const {x,...r}={x:4,y:5};const k="z";const o={[k]:42};console.log(a,b.join(),r.y,o.z)`},
		{"M11 ordinary function own properties and constructor prototype", `function F(x){if(!(this instanceof F))return new F(x);this.x=x}F.prototype.get=function(){return this.x};F.make=function(x){return F(x)};F["tag"]="ok";const f=F.make(42);console.log(f.get(),f instanceof F,f.constructor===F,F.tag,F.name);const p=F.prototype;F.prototype={get(){return 7}};console.log(f instanceof F,new F(1).get(),p.constructor===F)`},
		{"M11 var duplicate and error identities", `var x=1;var x;var x=2;console.log(x,TypeError===TypeError,ReferenceError===ReferenceError);try{missing}catch(e){console.log(e instanceof ReferenceError,e instanceof Error,e.constructor===ReferenceError)}const error=new SyntaxError({toString(){return "syntax"}});console.log(error.name,error.message,error.constructor===SyntaxError)`},
		{"M11 primitive wrappers and Object constructor", `var b=new Boolean(false);var n=new Number("2");var s=new String(3);var o=new Object();o.x=42;console.log(typeof Object,!!b,b instanceof Boolean,Number(n),String(s),o.x,o instanceof Object,Object(o)===o)`},
		{"M11 property update evaluates base and key once", `let bases=0,keys=0;const box={x:"4"};function get(){bases++;return box}const key={toString(){keys++;return "x"}};console.log(get()[key]++,++get().x,box.x,bases,keys)`},
		{"M11 ordinary property descriptor invariants", `const o={y:1};Object.defineProperty(o,"x",{value:42});console.log(o.x,Object.keys(o).join(),Object.hasOwn(o,"x"));const d=Object.getOwnPropertyDescriptor(o,"x");console.log(d.writable,d.enumerable,d.configurable);try{o["x"]=8}catch(e){console.log(e.name)}try{delete o.x}catch(e){console.log(e.name)}try{Object.defineProperty(o,"x",{value:8})}catch(e){console.log(e.name)}delete o.y;console.log(o.x,Object.hasOwn(o,"x"));let v=0;Object.defineProperty(o,"z",{get(){return v},set(n){v=n},enumerable:true,configurable:true});o["z"]=7;console.log(o.z,Object.keys(o).join());Object.defineProperty(o,"z",{value:9,writable:true});o.z++;console.log(o.z,Object.getOwnPropertyDescriptor(o,"z").enumerable)`},
		{"M11 lexical destructured constants", `const {x,...rest}={x:1,y:2};const [a,...tail]=[3,4];const {nested:{z}}={nested:{z:5}};for(const set of [()=>x=2,()=>rest={},()=>a=4,()=>tail=[],()=>z=6]){try{set()}catch(e){console.log(e.name)}}let [b]=[1];b++;console.log(x,rest.y,a,tail[0],z,b)`},
		{"M11 update errors and coercion order", `try{missing++}catch(e){console.log(e.name,e.message)}let n=0;const x={valueOf(){n++;return 4}};try{x++}catch(e){console.log(e.name,n)}const y={valueOf(){throw new Error("coercion")}};try{--y}catch(e){console.log(e.name,e.message)}`},
		{"M10 Promise constructor and aggregation", `const p=new Promise(resolve=>resolve(42));console.log(await p,await Promise.race([Promise.resolve(1),Promise.resolve(2)]));let results=await Promise.allSettled([Promise.resolve(3),Promise.reject("bad")]);console.log(results[0].status,results[0].value,results[1].status,results[1].reason);console.log(await Promise.resolve(5).finally(()=>console.log("finally")))`},
		{"M10 timer cancellation and microtasks", `const timer=setTimeout(()=>console.log("bad"),100);clearTimeout(timer);queueMicrotask(()=>console.log("micro"));console.log(await new Promise(resolve=>setTimeout(()=>resolve(42),5)))`},
		{"stable timer ordering", `setTimeout(()=>console.log("a"),0);setTimeout(()=>console.log("b"),0);setTimeout(()=>console.log("c"),0)`},
		{"catchable call depth limit", `function f(){return f()}try{f()}catch(e){console.log(e instanceof RangeError,e.message)}`},
		{"huge allocations throw catchable RangeError", `try{"x".repeat(2**31)}catch(e){console.log(e instanceof RangeError,e.message)}try{new Array(2**40)}catch(e){console.log(e instanceof RangeError,e.message)}`},
		{"call frames: arguments, rest, shadowed const and remainder", `const k=1;function f(k){k++;return k}function a(x){const g=()=>arguments.length;return g()+arguments.length}function r(x,...y){return y.length}console.log(f(5),a(1,2,3),r(1,2,3,4),-4%2===0,Object.is(-4%2,-0),5%-3,-5%3,5.5%2,5%0,2**60%7)`},
		{"exceptions from coercion are catchable", `const bad={valueOf(){throw new Error("vo")}};try{console.log(1%bad)}catch(e){console.log("mod",e.message)}try{console.log(bad<1)}catch(e){console.log("lt",e.message)}try{console.log(({})instanceof 5)}catch(e){console.log("inst",e instanceof TypeError)}`},
		{"M10 Map Set standard operations", `const m=new Map([["a",1],["b",2]]);m.set("a",42);m.set(NaN,7);console.log(m.get("a"),m.has("b"),m.size,m.get(NaN),Array.from(m.keys()).join());m.delete("b");console.log(m.size);const s=new Set([1,2,2]);s.add(3);console.log(s.size,s.has(2),Array.from(s.values()).join());s.delete(2);console.log(Array.from(s).join())`},
		{"M10 date and regular expressions", `const d=new Date("2020-01-02T03:04:05Z");console.log(d.toISOString(),d.getUTCFullYear(),d.getUTCMonth(),d.getUTCDate(),d instanceof Date);const r=/a+/gi;console.log(r.test("bAA"),r.lastIndex,r.test("bAA"),r.lastIndex);console.log("ab12".replace(/([a-z]+)([0-9]+)/,"$2-$1"),"abc".search(/b/),"aba".match(/a/g).join())`},
		{"M10 ArrayBuffer shared view", `const b=new ArrayBuffer(4);const a=new Uint8Array(b);a[1]=42;const c=a.subarray(1,3);c[1]=7;console.log(b.byteLength,c[0],a[2],a.buffer===b,c.byteOffset,ArrayBuffer.isView(c),new Uint8Array(b.slice(1,3)).join())`},
		{"M10 JSON options and order", `const o=JSON.parse('{"z":1,"a":2}',(k,v)=>k==="z"?42:v);console.log(JSON.stringify(o),JSON.stringify(o,["a"]),JSON.stringify({a:1},null,2));console.log(JSON.stringify({a:1,b:2},(k,v)=>k==="b"?undefined:v))`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			want, err := exec.CommandContext(ctx, node, "--input-type=module", "--eval", tc.source).Output()
			if err != nil {
				t.Fatalf("reference execution failed: %v", err)
			}
			entry := filepath.Join(t.TempDir(), "main.ts")
			if err := os.WriteFile(entry, []byte(tc.source), 0o600); err != nil {
				t.Fatal(err)
			}
			program, err := module.Build(entry)
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := runtime.Run(program, &got); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("Dou stdout = %q; reference = %q", got.Bytes(), want)
			}
		})
	}
}
