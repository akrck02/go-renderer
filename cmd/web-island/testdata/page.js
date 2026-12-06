// Runs the island page's own script (index.html) under Node with a tiny page around it: a canvas
// without WebGL2, as a browser or a device without it has, and a fetch that reads the program from
// a folder. Once the program has ended, or after a while, it prints what the page shows.
//
//   node page.js <the page's folder> <the folder of island.wasm and wasm_exec.js>
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const [pageFolder, programFolder] = process.argv.slice(2);
const html = fs.readFileSync(path.join(pageFolder, "index.html"), "utf8");
const pageScript = html.match(/<script>([\s\S]*?)<\/script>/)[1];
const loadingText = html.match(/<p id="loading">([^<]*)<\/p>/)[1];
const loading = { shown: true, remove() { this.shown = false; } };
const canvas = { style: {}, getContext() { return null; } };
const body = {
  text: "",
  get textContent() { return this.text; },
  set textContent(text) { this.text = text; loading.shown = false; }, // it replaces the body's children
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
