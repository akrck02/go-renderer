// Runs a page's own script (index.html) under Node with a tiny page around it: a canvas without
// WebGL2, as a browser or a device without it has, or with a WebGL2 context that is lost or that
// throws, and a fetch that reads the program from a folder. Once the program has ended, or after
// a while, it prints what the page shows.
//
//   node page.js <the page's folder> <the folder of the program and wasm_exec.js> [none|lost|throwing]
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const [pageFolder, programFolder, contextKind = "none"] = process.argv.slice(2);
const html = fs.readFileSync(path.join(pageFolder, "index.html"), "utf8");
const pageScript = html.match(/<script>([\s\S]*?)<\/script>/)[1];
const loadingText = (html.match(/<p id="loading">([^<]*)<\/p>/) || [, ""])[1];
const loading = { shown: true, remove() { this.shown = false; } };
// lostContext is a WebGL2 context the browser took away (a GPU reset, a phone that put the tab
// aside): it makes nothing, and, as browsers do lost or not, throws a TypeError for a null shader
// or program where WebGL's interface requires one.
const lostContext = () => {
  const needsObject = new Set(["shaderSource", "compileShader", "getShaderParameter", "attachShader",
    "linkProgram", "getProgramParameter", "getUniformLocation", "getAttribLocation"]);
  return new Proxy({ isContextLost() { return true; } }, { get(target, name) {
    if (name in target) return target[name];
    return target[name] = (...values) => {
      if (needsObject.has(name) && values.slice(0, 2).some((value) => value === null)) {
        throw new TypeError("Failed to execute '" + name + "': parameter 1 is not of type 'WebGLShader'");
      }
      return null;
    };
  } });
};
// throwingContext is a WebGL2 context whose every call throws, as a browser's can when its GPU
// process has gone: the Go program panics on the first one.
const throwingContext = () => new Proxy({}, { get() { return () => { throw new Error("the GPU process has gone"); }; } });
const contexts = { none: () => null, lost: lostContext, throwing: throwingContext };
// settleMilliseconds is how long the page is given, after it wrote why it stopped, to write again.
const settleMilliseconds = 200;
const canvas = { style: {}, addEventListener() {}, removeEventListener() {}, getContext() { return contexts[contextKind](); } };
const body = {
  text: "",
  get textContent() { return this.text; },
  set textContent(text) { // it replaces the body's children
    this.text = text;
    loading.shown = false;
    setTimeout(report, settleMilliseconds); // a page that says why it stopped has its last word
  },
};
globalThis.document = { body, getElementById(id) { return { view: canvas, loading }[id] || null; } };
globalThis.fetch = async (name) => ({ name });
WebAssembly.instantiateStreaming = async (response, imports) =>
  WebAssembly.instantiate(fs.readFileSync(path.join(programFolder, (await response).name)), imports);
vm.runInThisContext(fs.readFileSync(path.join(programFolder, "wasm_exec.js"), "utf8"));
const leave = process.exit;
const report = () => {
  console.log("PAGE " + JSON.stringify((loading.shown ? loadingText + " " : "") + body.textContent));
  leave(0);
};
process.exit = report; // the Go program ending (log.Fatal) ends the page's script, not the page
process.on("unhandledRejection", () => {});
vm.runInThisContext(pageScript);
setTimeout(report, 5000);
