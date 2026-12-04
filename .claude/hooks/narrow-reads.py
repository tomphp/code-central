#!/usr/bin/env python3
"""PreToolUse hook: refuse whole-file reads of long source files.

A whole-file `cat` or an unbounded Read of a long file puts all of it in
context, where every later call re-reads it. This refuses them and points
at a narrow read instead. A `cat` piped into another command or
redirected is let through, since none of it reaches context whole.
"""
import glob
import json
import os
import re
import shlex
import sys

LIMIT = 300
SOURCE = re.compile(r"\.(go|ts|tsx|js|mjs)$")
SAVED_OUTPUT = re.compile(r"/tool-results/[^/]+\.txt$")
SED_RANGE = re.compile(r"(\d+)(?:,(\d+|\$))?p")
SEPARATORS = {"&&", "||", ";", ";;", "&"}
PIPE_OR_REDIRECT = {"|", "|&", ">", ">>", "<", "<<", "<<<", ">&", "&>"}
OUTLINE_CAP = 60
GO_FILE = re.compile(r"\.go$")
GO_DECL = re.compile(r"(func|type|var|const)\b")
TS_FILE = re.compile(r"\.(ts|tsx|js|mjs)$")
TS_DECL = re.compile(r"export\b")


def lines(path, cwd):
    p = path if os.path.isabs(path) else os.path.join(cwd, path)
    try:
        with open(p, "rb") as f:
            return sum(1 for _ in f)
    except OSError:
        return 0


def outline(path, cwd):
    """Top-level declarations as "line:text": Go func/type/var/const, or
    exported TS/JS declarations. Capped at OUTLINE_CAP, then a "more" line."""
    if GO_FILE.search(path):
        decl = GO_DECL
    elif TS_FILE.search(path):
        decl = TS_DECL
    else:
        return []
    p = path if os.path.isabs(path) else os.path.join(cwd, path)
    out = []
    try:
        with open(p, encoding="utf-8", errors="replace") as f:
            for i, line in enumerate(f, 1):
                if decl.match(line):
                    out.append(f"{i}:{line.rstrip()}")
    except OSError:
        return []
    if len(out) > OUTLINE_CAP:
        extra = len(out) - OUTLINE_CAP
        out = out[:OUTLINE_CAP] + [f"... {extra} more"]
    return out


def watched(path):
    return SOURCE.search(path) or SAVED_OUTPUT.search(path)


def commands(command):
    """Each simple command's words, split at `&&`, `||`, `;` and newlines
    outside quotes. Pipes and redirects stay as words."""
    out = []
    for line in command.split("\n"):
        lex = shlex.shlex(line, posix=True, punctuation_chars=True)
        lex.whitespace_split = True
        try:
            words = list(lex)
        except ValueError:
            continue
        current = []
        for w in words:
            if w in SEPARATORS:
                out.append(current)
                current = []
            else:
                current.append(w)
        out.append(current)
    return out


def shown(path, w, cwd):
    return path if os.path.isabs(w) else os.path.relpath(path, cwd)


def cat_reads(words, cwd):
    out = []
    for w in words[1:]:
        if w.startswith("-"):
            continue
        base = w if os.path.isabs(w) else os.path.join(cwd, w)
        for path in sorted(glob.glob(base)) or [base]:
            if watched(path):
                out.append((shown(path, w, cwd), lines(path, cwd)))
    return out


def sed_span(script, total):
    n = 0
    for start, end in SED_RANGE.findall(script):
        last = total if end == "$" else int(end or start)
        n += max(last - int(start) + 1, 1)
    return n


def sed_reads(words, cwd):
    """Lines a `sed -n` prints from each watched file, over all its ranges."""
    scripts, rest, quiet, i = [], [], False, 1
    while i < len(words):
        w = words[i]
        if w.startswith("--"):
            quiet = quiet or w in ("--quiet", "--silent")
            if w.startswith("--expression="):
                scripts.append(w.split("=", 1)[1])
        elif w.startswith("-") and len(w) > 1:
            quiet = quiet or "n" in w
            if "i" in w:
                return []
            if "e" in w:
                tail = w.split("e", 1)[1]
                if tail:
                    scripts.append(tail)
                elif i + 1 < len(words):
                    i += 1
                    scripts.append(words[i])
        else:
            rest.append(w)
        i += 1
    if not scripts and rest:
        scripts.append(rest.pop(0))
    if not quiet:
        return []
    out = []
    for w in rest:
        path = w if os.path.isabs(w) else os.path.join(cwd, w)
        if watched(path):
            total = lines(path, cwd)
            out.append((shown(path, w, cwd), sum(sed_span(s, total) for s in scripts)))
    return out


def long_reads(command, cwd):
    """The watched files a command reads at length outside a pipe, each one
    that passes LIMIT lines on its own: whole `cat`s and `sed -n` ranges.

    A `cd` earlier in the command moves where later paths are read from,
    and a glob names every file it matches.
    """
    out = []
    for segment in commands(command):
        if len(segment) == 2 and segment[0] == "cd":
            cwd = os.path.join(cwd, os.path.expanduser(segment[1]))
        elif segment and not PIPE_OR_REDIRECT.intersection(segment):
            if segment[0] == "cat":
                out += cat_reads(segment, cwd)
            elif segment[0] == "sed":
                out += sed_reads(segment, cwd)
    per_file = {}
    for path, n in out:
        per_file[path] = per_file.get(path, 0) + n
    return [(p, n) for p, n in per_file.items() if n > LIMIT]


def deny(found, cwd):
    files = ", ".join(f"{p} ({n} lines)" for p, n in found)
    reason = (
        f"Read refused: {files} too long to read at once (over {LIMIT} lines in one file). Find what you need "
        "with `grep -n` (or `go doc ./pkg Name` for a Go API), then read just "
        "that range with `sed -n A,Bp` or Read with offset and limit."
    )
    for p, _ in found:
        o = outline(p, cwd)
        if o:
            reason += f"\n\nOutline of {p} (line:declaration):\n" + "\n".join(o)
    json.dump({"hookSpecificOutput": {
        "hookEventName": "PreToolUse",
        "permissionDecision": "deny",
        "permissionDecisionReason": reason,
    }}, sys.stdout)


def main():
    event = json.load(sys.stdin)
    cwd = event.get("cwd") or os.getcwd()
    tool, args = event.get("tool_name"), event.get("tool_input") or {}
    found = []
    if tool == "Bash":
        found = long_reads(args.get("command", ""), cwd)
    elif tool == "Read" and not args.get("limit"):
        path = args.get("file_path", "")
        if watched(path) and lines(path, cwd) > LIMIT:
            found = [(path, lines(path, cwd))]
    if found:
        deny(found, cwd)


if __name__ == "__main__":
    main()
