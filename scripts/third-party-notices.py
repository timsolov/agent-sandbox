#!/usr/bin/env python3
"""Collect license and notice text from the Go module/package closure of sandboxd."""
import hashlib
import json
import os
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]
os.chdir(ROOT)

def stream_json(text):
    decoder = json.JSONDecoder()
    while text.strip():
        text = text.lstrip()
        item, end = decoder.raw_decode(text)
        yield item
        text = text[end:]

def notices(directory):
    if not directory.is_dir():
        return []
    return sorted(p for p in directory.iterdir() if p.is_file() and p.name.upper().startswith(
        ("LICENSE", "LICENCE", "COPYING", "NOTICE", "COPYRIGHT", "PATENTS")))

blocks = {}

def add(path, label):
    content = path.read_bytes()
    key = hashlib.sha256(content).hexdigest()
    blocks.setdefault(key, {"labels": set(), "content": content})["labels"].add(label)

p = subprocess.check_output(["go", "list", "-buildvcs=false", "-deps", "-json", "./cmd/sandboxd"], text=True)
modules = {}
for pkg in stream_json(p):
    module = pkg.get("Module")
    if not module or module.get("Main"):
        continue
    base = Path(module["Dir"])
    name = module["Path"] + "@" + module["Version"]
    modules[name] = base
    directory = Path(pkg["Dir"])
    for ancestor in [directory, *directory.parents]:
        if not ancestor.is_relative_to(base):
            break
        for f in notices(ancestor):
            add(f, name + "/" + f.relative_to(base).as_posix())
        if ancestor == base:
            break

for name, base in modules.items():
    if not any(p.name.upper().startswith(("LICENSE", "LICENCE", "COPYING")) for p in notices(base)):
        raise SystemExit("No root license found: " + name)

goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
version = subprocess.check_output(["go", "env", "GOVERSION"], text=True).strip()
for f in notices(goroot):
    add(f, "Go " + version + "/" + f.name)

with (ROOT / "THIRD_PARTY_NOTICES.txt").open("w", encoding="utf-8", newline="\n") as out:
    out.write("Third-party licenses and notices for the sandboxd Linux binary\n")
    out.write("Generated from the actual Go dependency closure. Identical texts are grouped.\n")
    for block in sorted(blocks.values(), key=lambda b: sorted(b["labels"])[0]):
        out.write("\n" + "=" * 78 + "\n")
        out.write("\n".join(sorted(block["labels"])) + "\n" + "-" * 78 + "\n")
        out.write(block["content"].decode("utf-8", errors="strict").rstrip() + "\n")
print(f"{len(modules)} modules, {len(blocks)} unique notices")
