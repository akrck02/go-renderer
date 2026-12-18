#!/usr/bin/env python3
"""Writes the package reference in docs/5-reference from the Go doc comments.

Run from the repository's root after changing a public API:

    python3 docs/5-reference/generate.py

Each page is the package's comment, then its functions, constants and types, each type with its
declaration and the first sentence of every constructor's and method's comment. The doc comments
are the source of truth: improve them, not the generated pages.
"""
import os
import re
import subprocess

MODULE = "github.com/akrck02/go-renderer"

# (folder, page, operating system for go doc, architecture)
PACKAGES = [
    ("scene", "1-scene.md", "", ""),
    ("viewer", "2-viewer.md", "", ""),
    ("input", "3-input.md", "", ""),
    ("viewpoint/camera", "4-viewpoint-camera.md", "", ""),
    ("viewpoint", "29-viewpoint.md", "", ""),
    ("draw2d", "5-draw2d.md", "", ""),
    ("svg", "23-svg.md", "", ""),
    ("gltf", "6-gltf.md", "", ""),
    ("graphics", "7-graphics.md", "", ""),
    ("window", "8-window.md", "", ""),
    ("immediate", "22-immediate.md", "", ""),
    ("scene/sample", "9-scene-sample.md", "", ""),
    ("backend/opengl", "16-backend-opengl.md", "", ""),
    ("overlay", "15-overlay.md", "", ""),
    ("backend/metal", "14-backend-metal.md", "darwin", "arm64"),  # macOS: elsewhere it is a stub that says so
    ("backend/gles", "13-backend-gles.md", "", ""),
    ("platform/browser", "11-platform-browser.md", "js", "wasm"),
    ("platform/android", "10-platform-android.md", "android", "arm64"),
    ("window/desktop", "17-window-desktop.md", "", ""),
    ("failure", "18-failure.md", "", ""),
    ("backend/software", "19-backend-software.md", "", ""),
    ("backend/vulkan", "20-backend-vulkan.md", "", ""),
    ("backend/webgpu", "21-backend-webgpu.md", "", ""),
    ("platform/nintendo3ds", "24-platform-nintendo3ds.md", "linux", "arm"),
    ("overlay/lucide", "26-overlay-lucide.md", "", ""),
    ("platform/android/java", "27-platform-android-java.md", "android", "arm64"),
    ("platform/android/callmain", "28-platform-android-callmain.md", "android", "arm64"),
    ("water", "30-water.md", "", ""),
    ("water/waterfile", "31-water-waterfile.md", "", ""),
]

# The build tags a package is made only with, for go doc to read its files.
BUILD_TAGS = {"platform/nintendo3ds": "nintendo3ds"}

# What a page says of the build it shows, for a package that builds everywhere but differs by
# system: its page is read for one system, so it reads the same whoever runs the script.
BUILD_NOTES = {
    "backend/metal": "Shown as built with `GOOS=darwin`. On other systems the package builds as a stub "
                     "whose windows return `metal.unavailable`.",
}

def first_sentence(text):
    text = " ".join(text.split())
    match = re.match(r"(.+?\.)(\s|$)", text)
    return (match.group(1) if match else text).replace("|", "\\|")

def parse(output):
    section = None
    lines = output.split("\n")
    index = 0
    entries = []  # (kind, declaration lines, doc)
    while index < len(lines):
        line = lines[index]
        if line in ("CONSTANTS", "VARIABLES", "FUNCTIONS", "TYPES"):
            section = line; index += 1; continue
        if section and line and not line.startswith(" ") and not line.startswith("\t"):
            declaration = [line]
            index += 1
            if line.count("`") % 2 == 1:  # a raw string over many lines (a shader): skip to its end
                while index < len(lines) and lines[index].count("`") % 2 == 0:
                    index += 1
                index += 1
            if line.rstrip().endswith(("{", "(")):
                while index < len(lines) and not (lines[index].startswith(("}", ")"))):
                    declaration.append(lines[index]); index += 1
                if index < len(lines):
                    declaration.append(lines[index]); index += 1
            doc = []
            while index < len(lines) and (lines[index].startswith("    ") or lines[index] == ""):
                if lines[index].startswith("    "):
                    doc.append(lines[index].strip())
                index += 1
                if index < len(lines) and lines[index] == "" and index + 1 < len(lines) and not lines[index+1].startswith("    "):
                    index += 1; break
            entries.append((section, declaration, " ".join(doc)))
            continue
        index += 1
    return entries

def signature(line):
    return line.strip().rstrip("{").strip()

def render_output(output):
    header = output.split("\n")
    entries = parse(output)
    out = []
    comment = []
    for line in header[1:]:
        if line in ("CONSTANTS", "VARIABLES", "FUNCTIONS", "TYPES"):
            break
        comment.append(line)
    package_comment = "\n".join(comment).strip()
    if package_comment:
        out.append(package_comment + "\n")
    functions = [e for e in entries if e[0] == "FUNCTIONS"]
    constants = [e for e in entries if e[0] in ("CONSTANTS", "VARIABLES")]
    types = [e for e in entries if e[0] == "TYPES"]
    if functions:
        out.append("### Functions\n\n| Function | |\n|---|---|")
        for _, declaration, doc in functions:
            out.append(f"| `{signature(declaration[0])}` | {first_sentence(doc)} |")
        out.append("")
    if constants:
        out.append("### Constants and variables\n")
        for _, declaration, doc in constants:
            if "`" in declaration[0]:  # a shader's source: its name is enough
                declaration = [declaration[0].split("=")[0].rstrip() + " = …"]
            out.append("```go\n" + "\n".join(declaration) + "\n```\n")
            if doc: out.append(first_sentence(doc) + "\n")
    rows = []
    def flush():
        if rows:
            out.append("| Function or method | |\n|---|---|")
            out.extend(rows)
            out.append("")
        rows.clear()
    for _, declaration, doc in types:
        head = declaration[0]
        if head.startswith("type "):
            flush()
            name = head.split()[1]
            out.append(f"### {name}\n")
            if doc: out.append(" ".join(doc.split()) .replace("|","\\|") + "\n")
            decl = "\n".join(declaration)
            out.append("```go\n" + decl + "\n```\n")
        elif head.startswith("func "):
            rows.append(f"| `{signature(head)}` | {first_sentence(doc)} |")
        else:
            out.append("```go\n" + "\n".join(declaration) + "\n```\n")
            if doc: out.append(first_sentence(doc) + "\n")
    flush()
    return "\n".join(out)


def write_page(folder, page, goos, goarch):
    environment = dict(os.environ)
    if goos:
        environment["GOOS"], environment["GOARCH"] = goos, goarch
        environment["CGO_ENABLED"] = "1"  # without it, go doc leaves out the files that use cgo
    tags = BUILD_TAGS.get(folder, "")
    if tags:
        environment["GOFLAGS"] = "-tags=" + tags  # go doc has no -tags of its own
    output = subprocess.run(["go", "doc", "-all", "./" + folder], capture_output=True, text=True,
                            check=True, env=environment).stdout
    body = render_output(output)
    import_path = MODULE + "/" + folder
    built = f"\n> Built only with `GOOS={goos}`.\n" if goos else ""
    if tags:
        built = f"\n> Built only with the `{tags}` build tag.\n"
    if folder in BUILD_NOTES:
        built = f"\n> {BUILD_NOTES[folder]}\n"
    text = (f"# {folder}\n\n```go\nimport \"{import_path}\"\n```\n{built}\n"
            f"{body}\n---\n\n[← Reference](0-packages.md) · generated from the doc comments by `generate.py`\n")
    with open(os.path.join("docs", "5-reference", page), "w") as file:
        file.write(text)


if __name__ == "__main__":
    for folder, page, goos, goarch in PACKAGES:
        write_page(folder, page, goos, goarch)
        print("wrote", page)
