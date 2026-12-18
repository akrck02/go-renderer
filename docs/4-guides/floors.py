#!/usr/bin/env python3
"""Writes the floors of docs/4-guides/1-architecture.md from the packages' real imports.

Run from the repository's root after a package is added, removed, or imports another:

    python3 docs/4-guides/floors.py

A package sits one floor above the highest package of this module it imports, so the ground floor
(0) imports nothing of the module. The imports are read with `go list` for every build a package
has (the desktop, the browser, Android, macOS, the 3DS, and the font tags), so a package built only for one of them
is placed by its own imports. The architecture test (rules/architecture_test.go) checks that the diagram
still holds.
"""
import os
import re
import subprocess

MODULE = "github.com/akrck02/go-renderer"
PAGE = "docs/4-guides/1-architecture.md"
START = "<!-- floors: written by docs/4-guides/floors.py -->"
END = "<!-- end of floors -->"
LINE_WIDTH = 100

# The builds whose imports count: (environment, build tags). Keep them as rules/architecture_test.go's.
BUILDS = [
    ({"GOOS": "linux"}, ""),
    ({"GOOS": "js", "GOARCH": "wasm"}, ""),
    ({"GOOS": "android", "GOARCH": "arm64", "CGO_ENABLED": "1"}, ""),
    ({"GOOS": "darwin", "CGO_ENABLED": "1"}, ""),
    ({"GOOS": "linux", "GOARCH": "arm", "CGO_ENABLED": "1"}, "nintendo3ds"),
    ({"GOOS": "linux"}, "ownfonts,ownicons"),  # the fonts and icons a program gives
    ({"GOOS": "linux"}, "smallfonts"),  # the small built-in fonts
]


def short_name(path):
    """The package's path inside the module; "." is the module's root command."""
    if path == MODULE:
        return "."
    return path[len(MODULE) + 1:]


def is_ours(path):
    return path == MODULE or path.startswith(MODULE + "/")


def imports_of_every_build():
    """Each package of the module, with the packages of the module it imports in any build."""
    imports = {}
    for environment, tags in BUILDS:
        # a folder of tests only (rules) is no package of code, and has no floor
        template = '{{if or .GoFiles .CgoFiles .IgnoredGoFiles}}{{.ImportPath}}|{{join .Imports " "}}{{end}}'
        command = ["go", "list", "-e", "-f", template]
        if tags:
            command.append("-tags=" + tags)
        output = subprocess.run(command + ["./..."], capture_output=True, text=True, check=True,
                                env={**os.environ, **environment}).stdout
        for line in filter(None, output.splitlines()):
            package, _, imported = line.partition("|")
            ours = {short_name(path) for path in imported.split() if is_ours(path)}
            imports.setdefault(short_name(package), set()).update(ours)
    return imports


def floors(imports):
    """Each package's floor: one above the highest it imports."""
    found = {}

    def floor_of(package):
        if package not in found:
            found[package] = 1 + max((floor_of(name) for name in imports[package]), default=-1)
        return found[package]

    for package in imports:
        floor_of(package)
    return found


def diagram(floor_by_package):
    """The floors from the top, each a line of its packages, wrapped under its number."""
    lines = []
    for floor in range(max(floor_by_package.values()), -1, -1):
        names = sorted(name for name, at in floor_by_package.items() if at == floor)
        line = f"{floor:<3}"
        for index, name in enumerate(names):
            piece = name if index == 0 else " · " + name
            if len(line) + len(piece) > LINE_WIDTH:
                lines.append(line + " ·")  # the floor goes on in the next line
                line, piece = "   ", name
            line += piece
        lines.append(line)
    return "\n".join(lines)


def main():
    text = open(PAGE, encoding="utf-8").read()
    block = f"{START}\n\n```\n{diagram(floors(imports_of_every_build()))}\n```\n\n{END}"
    pattern = re.escape(START) + ".*?" + re.escape(END)
    if not re.search(pattern, text, flags=re.DOTALL):
        raise SystemExit(f"{PAGE} has no {START} … {END} block to write the floors in")
    updated = re.sub(pattern, lambda _: block, text, flags=re.DOTALL)
    open(PAGE, "w", encoding="utf-8").write(updated)


if __name__ == "__main__":
    main()
