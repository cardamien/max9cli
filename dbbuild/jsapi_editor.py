"""JS API reference from the Max app itself.

Max 9's code editor (C74/interfaces/www/ced_editor/ceditor.html) embeds the v8 API as TypeScript declaration
files with TSDoc comments: 33 files, 38 classes and the global functions in Max 9.2.1 (found 2026-11-27). This
module reads them into the js_api_classes / js_api_methods / js_api_properties records build_max_db.py inserts,
so the builder has a JS API reference without the docs.cycling74.com scraper.
"""
import json
import re
from pathlib import Path

EDITOR = Path("Contents/Resources/C74/interfaces/www/ced_editor/ceditor.html")
SOURCE = "Max.app code editor declarations"
GLOBALS = "globals"   # class name for top-level functions (post, cpost, error, messnamed)


def declaration_files(max_path: Path) -> list[str]:
    """The embedded .d.ts texts, unescaped."""
    html = (max_path / EDITOR).read_text(encoding="utf-8")
    out = []
    for m in re.finditer(r"=`((?:[^`\\]|\\.)*)`", html):
        body = m.group(1)
        if "export declare" in body:
            out.append(re.sub(r"\\(.)", r"\1", body))
    return out


def _doc(comment: str) -> dict:
    """Split a /** ... */ comment into summary text, @param descriptions and @returns."""
    lines = [re.sub(r"^\s*\*\s?", "", l) for l in comment.strip()[3:-2].splitlines()]
    text, params, returns, tag = [], {}, "", None
    for l in lines:
        m = re.match(r"@(\w+)\s*(.*)", l.strip())
        if m:
            tag, rest = m.group(1), m.group(2)
            if tag == "param":
                pm = re.match(r"(\w+)\s*-?\s*(.*)", rest)
                if pm:
                    params[pm.group(1)] = pm.group(2)
                    tag = ("param", pm.group(1))
            elif tag == "returns":
                returns = rest
            elif tag == "remarks":
                text.append(rest)
                tag = None
            continue
        if isinstance(tag, tuple):
            params[tag[1]] += " " + l.strip()
        elif tag in (None, "public"):
            text.append(l)
    params = {k: re.sub(r"\s+", " ", v).strip() for k, v in params.items()}
    desc = re.sub(r"\n{3,}", "\n\n", "\n".join(text)).strip()
    desc = re.sub(r"\{@link ([^}]+)\}", r"\1", desc)
    return {"description": desc, "params": params, "returns": returns}


def _split_args(args: str) -> list[dict]:
    out, depth, cur, prev = [], 0, "", ""
    for ch in args:
        if ch in "([{<":
            depth += 1
        elif ch in ")]}" or (ch == ">" and prev != "="):   # "=>" in a function type is not a bracket
            depth -= 1
        prev = ch
        if ch == "," and depth == 0:
            out.append(cur)
            cur = ""
        else:
            cur += ch
    if cur.strip():
        out.append(cur)
    res = []
    for a in out:
        m = re.match(r"\s*(\.\.\.)?(\w+)(\?)?\s*(?::\s*(.*))?$", a.strip(), re.S)
        if m:
            res.append({"name": ("..." if m.group(1) else "") + m.group(2), "type": (m.group(4) or "any").strip(),
                        "optional": bool(m.group(3))})
    return res


MEMBER = re.compile(r"^(?:(?:public|static|readonly|abstract)\s+)*(?:(get|set)\s+)?(\w+)(\?)?\s*(<[^(]*>)?\s*(\()?")


def parse(texts: list[str]) -> list[dict]:
    """Records in insert_js_api_class's shape: name, description, methods, properties, ..."""
    classes: dict[str, dict] = {}
    for t in texts:
        i, n, pending, cur, depth = 0, len(t), None, None, 0
        while i < n:
            if t.startswith("/**", i):
                j = t.index("*/", i) + 2
                pending = _doc(t[i:j])
                i = j
                continue
            if t[i] in " \t\n":
                i += 1
                continue
            j = t.find("\n", i)
            j = n if j < 0 else j
            line = t[i:j].strip()
            if depth == 0:
                m = re.match(r"export declare (class|interface) (\w+)(?:\s+extends\s+(\w+))?", line)
                if m:
                    cur = classes.setdefault(m.group(2), {"name": m.group(2), "description": "", "parent_class": m.group(3),
                                                           "category": "js", "source_url": SOURCE, "methods": [], "properties": []})
                    if pending:
                        cur["description"] = pending["description"]
                    depth = line.count("{") - line.count("}")
                    pending, i = None, j
                    continue
                m = re.match(r"export declare function (\w+)\s*\(", line)
                if m:
                    k, d = t.index("(", i), 0
                    for k2 in range(k, n):
                        d += {"(": 1, ")": -1}.get(t[k2], 0)
                        if d == 0:
                            break
                    rest = t[k2 + 1:t.find("\n", k2)].strip()
                    g = classes.setdefault(GLOBALS, {"name": GLOBALS, "description": "Global functions of the v8 environment",
                                                     "parent_class": None, "category": "js", "source_url": SOURCE,
                                                     "methods": [], "properties": []})
                    doc = pending or {"description": "", "params": {}, "returns": ""}
                    args = _split_args(t[k + 1:k2])
                    for a in args:
                        a["description"] = doc["params"].get(a["name"].lstrip("."), "")
                    g["methods"].append({"name": m.group(1), "signature": f"{m.group(1)}({t[k + 1:k2].strip()}){rest}",
                                         "description": doc["description"], "return_type": rest.lstrip(":").strip() or "void",
                                         "parameters": json.dumps(args)})
                    pending, i = None, k2 + 1
                    continue
                pending, i = None, j
                continue
            # inside a class body
            if line.startswith("}") and depth == 1:
                depth, cur, pending, i = 0, None, None, j
                continue
            m = MEMBER.match(line)
            if m and depth == 1 and m.group(2) not in ("constructor",):
                acc, name, paren = m.group(1), m.group(2), m.group(5)
                doc = pending or {"description": "", "params": {}, "returns": ""}
                if paren:   # method or accessor: read the balanced argument list, possibly over lines
                    k, d = i + line.index("(") + (len(t[i:j]) - len(t[i:j].lstrip())), 0
                    k = t.index("(", i)
                    for k2 in range(k, n):
                        d += {"(": 1, ")": -1}.get(t[k2], 0)
                        if d == 0:
                            break
                    after = t[k2 + 1:t.find("\n", k2) if t.find("\n", k2) > 0 else n].strip()
                    ret = after.lstrip(":").strip()
                    if acc:
                        access = "read" if acc == "get" else "write"
                        typ = ret if acc == "get" else (_split_args(t[k + 1:k2]) or [{"type": ""}])[0]["type"]
                        ex = next((p for p in cur["properties"] if p["name"] == name), None)
                        if ex:
                            ex["access"] = "readwrite" if ex["access"] != access else access
                            ex["description"] = ex["description"] or doc["description"]
                        else:
                            cur["properties"].append({"name": name, "type": typ, "access": access,
                                                      "description": doc["description"]})
                    else:
                        args = _split_args(t[k + 1:k2])
                        for a in args:
                            a["description"] = doc["params"].get(a["name"].lstrip("."), "")
                        sig = f"{name}({t[k + 1:k2].strip()}){(': ' + ret) if ret else ''}"
                        if not any(x["name"] == name for x in cur["methods"]):   # first overload wins
                            cur["methods"].append({"name": name, "signature": re.sub(r"\s+", " ", sig),
                                                   "description": doc["description"], "return_type": ret or "void",
                                                   "parameters": json.dumps(args)})
                    pending, i = None, k2 + 1
                    continue
                pm = re.match(r"^(?:(?:public|static)\s+)*(readonly\s+)?(\w+)\??\s*:\s*(.+)$", line)
                if pm:
                    cur["properties"].append({"name": pm.group(2), "type": pm.group(3).strip(),
                                              "access": "read" if pm.group(1) else "readwrite",
                                              "description": doc["description"]})
            depth += line.count("{") - line.count("}")
            pending, i = None, j
    return list(classes.values())


def load(max_path: Path) -> list[dict]:
    return parse(declaration_files(max_path))


if __name__ == "__main__":
    import sys
    recs = load(Path(sys.argv[1] if len(sys.argv) > 1 else "/Applications/Max.app"))
    for r in recs:
        print(f"{r['name']}: {len(r['methods'])} methods, {len(r['properties'])} properties")
