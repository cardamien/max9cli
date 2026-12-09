# scrape_docs.py
"""Scraper for docs.cycling74.com — fetches pages, extracts structured JSON, caches locally."""

import json
import hashlib
import re
import sys
import time
from pathlib import Path

from docs_text import extract_jsx_text  # noqa: F401  (moved; kept importable from here)
_extract_jsx_text = extract_jsx_text
from xml.etree import ElementTree as ET

try:
    import httpx
except ImportError:
    httpx = None  # Deferred — only needed for live fetching, not parsing/tests

SITEMAP_NS = "{http://www.sitemaps.org/schemas/sitemap/0.9}"
SECTIONS = ("reference", "apiref", "learn", "userguide")
CACHE_DIR = Path(__file__).parent / "cache" / "docs.cycling74.com"
SITEMAP_URL = "https://docs.cycling74.com/sitemap.xml"
RATE_LIMIT_SECONDS = 0.75  # ~1.3 req/sec


def parse_sitemap(xml_text: str) -> dict[str, list[str]]:
    """Parse sitemap XML into URLs grouped by section."""
    root = ET.fromstring(xml_text)
    result = {s: [] for s in SECTIONS}
    for url_el in root.findall(f"{SITEMAP_NS}url"):
        loc = url_el.findtext(f"{SITEMAP_NS}loc", "")
        for section in SECTIONS:
            if f"/{section}/" in loc:
                result[section].append(loc)
                break
    return result


def extract_page_data(html: str) -> dict:
    """Extract structured JSON from a docs.cycling74.com page.

    Tries __NEXT_DATA__ script tag first, falls back to window.props assignment.
    """
    # Try __NEXT_DATA__ (standard Next.js)
    match = re.search(
        r'<script\s+id="__NEXT_DATA__"[^>]*>(.*?)</script>',
        html, re.DOTALL
    )
    if match:
        return json.loads(match.group(1))

    # Try window.props = {...};
    match = re.search(r'window\.props\s*=\s*({.*?});', html, re.DOTALL)
    if match:
        return json.loads(match.group(1))

    raise ValueError("No structured data found in page HTML")


class PageCache:
    """File-based cache for scraped page data. URL → JSON file."""

    def __init__(self, cache_dir: Path):
        self.cache_dir = cache_dir
        self.cache_dir.mkdir(parents=True, exist_ok=True)

    def _key(self, url: str) -> str:
        return hashlib.sha256(url.encode()).hexdigest()[:16]

    def _path(self, url: str) -> Path:
        return self.cache_dir / f"{self._key(url)}.json"

    def is_cached(self, url: str) -> bool:
        return self._path(url).exists()

    def store(self, url: str, data: dict) -> None:
        path = self._path(url)
        path.write_text(json.dumps({"url": url, "data": data}, indent=2))

    def load(self, url: str) -> dict | None:
        path = self._path(url)
        if not path.exists():
            return None
        envelope = json.loads(path.read_text())
        return envelope["data"]


def parse_reference_page(page_data: dict) -> dict:
    """Parse an object reference page from docs.cycling74.com.

    Real structure: refpage has name, package, description, categories,
    html (rendered HTML with Arguments, Attributes, Messages, Output,
    See Also sections), headings.
    """
    page_props = page_data.get("props", {}).get("pageProps", {})
    refpage = page_props.get("refpage", {})

    if not refpage:
        return {"name": "", "module": "", "description": "",
                "output_description": "", "seealso": [], "categories": [],
                "source_url": "",
                "web_arguments": [], "web_messages": [], "web_attributes": []}

    html = refpage.get("html", "")

    return {
        "name": refpage.get("name", ""),
        "module": refpage.get("package", ""),
        "description": refpage.get("description", ""),
        "output_description": _extract_html_section_text(html, "output"),
        "seealso": _extract_seealso_from_html(html),
        "categories": refpage.get("categories", []),
        "source_url": _extract_url(page_data),
        "web_arguments": _extract_html_arguments(html),
        "web_messages": _extract_html_messages(html),
        "web_attributes": _extract_html_attributes(html),
    }


def _get_html_section(html: str, section_id: str) -> str:
    """Extract raw HTML content of a section by id."""
    match = re.search(
        rf'<section[^>]*id="{section_id}"[^>]*>(.*?)</section>',
        html, re.DOTALL
    )
    return match.group(1) if match else ""


def _get_span_text(html_fragment: str, class_name: str) -> str:
    """Extract text from a <span> with the given class."""
    m = re.search(rf'<span\s+class="{class_name}"[^>]*>(.*?)</span>', html_fragment, re.DOTALL)
    return m.group(1).strip() if m else ""


def _get_p_text(html_fragment: str, class_name: str) -> str:
    """Extract text from a <p> with the given class."""
    m = re.search(rf'<p\s+class="{class_name}"[^>]*>(.*?)</p>', html_fragment, re.DOTALL)
    if not m:
        return ""
    text = re.sub(r'<[^>]+>', ' ', m.group(1))
    import html as html_mod
    text = html_mod.unescape(text)
    return re.sub(r'\s+', ' ', text).strip()


def _extract_html_section_text(html: str, section_id: str) -> str:
    """Extract plain text from an HTML section by id."""
    section_html = _get_html_section(html, section_id)
    if not section_html:
        return ""
    # Strip tags, decode entities, collapse whitespace
    text = re.sub(r'<h2[^>]*>.*?</h2>', '', section_html, flags=re.DOTALL)
    text = re.sub(r'<[^>]+>', ' ', text)
    import html as html_mod
    text = html_mod.unescape(text)
    return re.sub(r'\s+', ' ', text).strip()


def _extract_html_arguments(html: str) -> list[dict]:
    """Parse argument groups from the arguments HTML section."""
    section = _get_html_section(html, "arguments")
    if not section:
        return []
    results = []
    for m in re.finditer(r'<div\s+class="argument_group"[^>]*>(.*?)</div>', section, re.DOTALL):
        group = m.group(1)
        results.append({
            "name": _get_span_text(group, "name"),
            "type": _get_span_text(group, "type"),
            "units": _get_span_text(group, "units"),
            "description": _get_p_text(group, "description"),
        })
    return results


def _extract_html_messages(html: str) -> list[dict]:
    """Parse message/method groups from the messages HTML section."""
    section = _get_html_section(html, "messages")
    if not section:
        return []
    results = []
    for m in re.finditer(r'<div\s+class="method_group"[^>]*>(.*?)</div>', section, re.DOTALL):
        group = m.group(1)
        results.append({
            "name": _get_span_text(group, "name"),
            "description": _get_p_text(group, "description"),
        })
    return results


def _extract_html_attributes(html: str) -> list[dict]:
    """Parse attribute groups from the attributes HTML section."""
    section = _get_html_section(html, "attributes")
    if not section:
        return []
    results = []
    for m in re.finditer(r'<div\s+class="attribute_group"[^>]*>(.*?)</div>', section, re.DOTALL):
        group = m.group(1)
        results.append({
            "name": _get_span_text(group, "name"),
            "type": _get_span_text(group, "type"),
            "default": _get_span_text(group, "defaultval"),
            "description": _get_p_text(group, "description"),
        })
    return results


def _extract_seealso_from_html(html: str) -> list[str]:
    """Extract see-also object names from the seealso HTML section."""
    match = re.search(
        r'<section[^>]*id="seealso"[^>]*>(.*?)</section>',
        html, re.DOTALL
    )
    if not match:
        return []
    # Find all href links in the seealso section
    return re.findall(r'href="/reference/([^"]+)"', match.group(1))


def _extract_url(page_data: dict) -> str:
    """Extract canonical URL from page data.

    Priority: _source_url (injected from cache envelope) > nested page.path >
    top-level page path. The top-level page field may be a Next.js dynamic
    route template like /reference/[name] which isn't useful.
    """
    # Injected source URL from cache envelope (most reliable)
    if page_data.get("_source_url"):
        return page_data["_source_url"]
    # Try nested page.path (apiref/userguide structure)
    page_props = page_data.get("props", {}).get("pageProps", {})
    nested_page = page_props.get("page", {})
    if isinstance(nested_page, dict):
        path = nested_page.get("path", "")
        if path and "[" not in path:
            return f"https://docs.cycling74.com{path}"
    # Top-level page path (skip if it's a dynamic route template)
    path = page_data.get("page", "")
    if path and "[" not in path:
        return f"https://docs.cycling74.com{path}"
    return ""


def parse_apiref_page(page_data: dict) -> dict:
    """Parse a JS API, LOM, or Node for Max reference page.

    Real structure: pageProps has page (with title, description, mdx,
    headings, path) and basePath. Methods/properties derived from headings.
    Index pages (no page.title or path ending in /) are skipped.
    """
    page_props = page_data.get("props", {}).get("pageProps", {})
    page = page_props.get("page", {})

    if not isinstance(page, dict):
        return {"class_name": "", "description": "", "parent_class": None,
                "category": "js", "source_url": "", "methods": [],
                "properties": []}

    title = page.get("title", "")
    path = page.get("path", "")
    base_path = page_props.get("basePath", "")

    # Skip index/listing pages (paths ending in /index or too shallow)
    if not title or path.rstrip("/").endswith("/index") or path.rstrip("/").count("/") < 3:
        return {"class_name": "", "description": "", "parent_class": None,
                "category": _derive_api_category_from_path(base_path, path),
                "source_url": "", "methods": [], "properties": []}

    headings = page.get("headings", [])
    mdx = page.get("mdx", "")
    methods, properties = _extract_api_members_from_headings(headings, mdx)

    # Class description: prefer page metadata, fall back to first <p>
    # after the h1 in MDX (LOM pages leave metadata empty but have prose).
    description = page.get("description", "")
    if not description and mdx:
        description = _extract_class_description_from_mdx(mdx)

    result = {
        "class_name": title,
        "description": description,
        "parent_class": None,
        "category": _derive_api_category_from_path(base_path, path),
        "source_url": f"https://docs.cycling74.com{path}" if path else "",
        "methods": methods,
        "properties": properties,
    }

    # LOM sub-classes are named Parent.Child (Clip.View, Song.View)
    if result["category"] == "lom" and "." in title:
        result["parent_class"] = title.rsplit(".", 1)[0]

    # Extract canonical_path for LOM pages
    canonical_path = _extract_canonical_path_from_mdx(mdx, headings)
    if canonical_path:
        result["canonical_path"] = canonical_path

    return result


def _extract_class_description_from_mdx(mdx: str) -> str:
    """Extract the first <p> after the <h1> as the class description.

    Used as a fallback when page.description is empty (e.g., LOM pages).
    """
    # Find the h1 heading block end
    h1_match = re.search(r'_jsx\(_components\.h1,\s*\{[^}]*\}\)', mdx)
    if not h1_match:
        return ""
    search_start = h1_match.end()

    # Find first paragraph after h1 (before any h2/h3)
    next_heading = re.search(r'_jsxs?\(_components\.h[23],\s*\{', mdx[search_start:])
    search_end = search_start + next_heading.start() if next_heading else len(mdx)
    section = mdx[search_start:search_end]

    return _extract_description_from_mdx(section)


def _derive_api_category_from_path(base_path: str, page_path: str) -> str:
    """Derive 'js', 'lom', or 'nodeformax' from basePath or page path."""
    check = base_path or page_path
    if "/lom" in check:
        return "lom"
    if "/nodeformax" in check:
        return "nodeformax"
    return "js"


def _extract_api_members_from_headings(headings: list[dict], mdx: str = "") -> tuple[list[dict], list[dict]]:
    """Extract method and property names from page headings.

    Headings follow a pattern: depth-2 = section (Properties, Methods),
    depth-3 = individual member names.

    When mdx is provided, slices it at h3 boundaries to extract descriptions,
    signatures, return types, and parameters for each member.
    """
    methods = []
    properties = []
    current_section = None

    # If MDX provided, slice it by (name, id) — name preserves display casing
    # (e.g. "capsLock") while id matches the MDX markup (e.g. "capslock").
    member_refs = [
        (h.get("text", "").strip(), h.get("id", "").strip())
        for h in headings if h.get("depth") == 3
    ]
    mdx_data = _slice_mdx_by_members(mdx, member_refs) if mdx else {}

    for h in headings:
        depth = h.get("depth", 0)
        text = h.get("text", "").strip()

        if depth == 2:
            low = text.lower()
            if "method" in low or "function" in low:
                current_section = "methods"
            elif "propert" in low:
                current_section = "properties"
            elif "constructor" in low:
                current_section = "methods"
            else:
                current_section = None
        elif depth == 3 and current_section and text:
            name = text.strip()
            member_info = mdx_data.get(name, {})
            if current_section == "methods":
                methods.append({
                    "name": name,
                    "signature": member_info.get("signature", ""),
                    "description": member_info.get("description", ""),
                    "return_type": member_info.get("return_type", ""),
                    "parameters": member_info.get("parameters", "[]"),
                })
            elif current_section == "properties":
                properties.append({
                    "name": name,
                    "type": member_info.get("type", ""),
                    "access": "readwrite",
                    "description": member_info.get("description", ""),
                })

    return methods, properties


def _slice_mdx_by_members(mdx: str, member_refs) -> dict:
    """Slice MDX at h3 heading boundaries.

    Accepts a list of (name, id) tuples where `name` is the display name
    (may be camelCase or mixed-case, used as the dict key) and `id` is the
    lowercased heading id (used to locate the heading in MDX).

    For backward compatibility, also accepts a list of plain strings —
    treats each as both name and id.

    Returns dict of {name: {description, signature, return_type, type, parameters}}.
    """
    if not mdx or not member_refs:
        return {}

    # Normalize: accept strings or (name, id) tuples
    normalized = []
    for item in member_refs:
        if isinstance(item, str):
            normalized.append((item, item.lower()))
        else:
            name, _id = item
            normalized.append((name, _id or name.lower()))

    result = {}

    for name, heading_id in normalized:
        # Find the h3 heading using its `id` attribute (lowercased in MDX).
        # Two forms observed:
        #   Method:   _jsx(_components.h3, {id: "name", children: "name"})
        #   Property: _jsxs(_components.h3, {id: "name", children: ["displayName ", _jsx(span, {...type...})]})
        escaped_id = re.escape(heading_id)
        pattern = rf'_jsxs?\(_components\.h3,\s*\{{[^}}]*id:\s*"{escaped_id}"'
        match = re.search(pattern, mdx)
        if not match:
            # Fallback: legacy children-based match (when id isn't present)
            pattern_legacy = rf'_jsx\(_components\.h3,\s*\{{[^}}]*children:\s*"{re.escape(name)}"\s*\}}\)'
            match = re.search(pattern_legacy, mdx)
            if not match:
                continue

        # For property h3s (_jsxs with array children), advance past the full
        # heading block so we can extract the type span inside.
        # The heading block ends at the closing `})` — find it by bracket counting.
        start_heading = match.start()
        # Locate heading_end: matching brace close for the h3 _jsx/_jsxs call
        depth = 0
        idx = start_heading
        heading_end = start_heading
        while idx < len(mdx):
            ch = mdx[idx]
            if ch == '(':
                depth += 1
            elif ch == ')':
                depth -= 1
                if depth == 0:
                    heading_end = idx + 1
                    break
            idx += 1

        heading_mdx = mdx[start_heading:heading_end]

        # Section body starts right after the heading block
        start = heading_end

        # Find the next h2 or h3 heading to delimit the section
        next_heading = re.search(
            r'_jsxs?\(_components\.h[23],\s*\{',
            mdx[start:]
        )
        end = start + next_heading.start() if next_heading else len(mdx)
        section_mdx = mdx[start:end]

        # For properties, the type is in a span inside the heading itself
        inline_type = _extract_type_from_heading(heading_mdx)

        sig = _extract_signature_from_mdx(section_mdx)
        info = {
            "description": _extract_description_from_mdx(section_mdx),
            "signature": sig,
            "return_type": _extract_return_type_from_signature(sig),
            "type": inline_type or _extract_type_from_mdx(section_mdx),
            "parameters": _extract_params_from_mdx(section_mdx),
        }
        result[name] = info

    return result


def _extract_type_from_heading(heading_mdx: str) -> str:
    """Extract property type from the c74-api-type span inside an h3 heading.

    Property headings look like:
      _jsxs(_components.h3, {id: "loaded",
        children: ["loaded ", _jsx(_components.span, {
          className: "c74-api-type",
          children: "number"
        })]
      })

    Also handles:
      - String-literal unions: children: "\"mouse\" | \"pen\" | \"touch\""
      - Linked types (LOM): children: _jsx(a, {href, title, children: "Clip.View"})
    """
    # Direct string child — handle escaped quotes
    m = re.search(
        r'className:\s*"c74-api-type"[^}]*children:\s*"((?:[^"\\]|\\.)*)"',
        heading_mdx, re.DOTALL
    )
    if m:
        return m.group(1).replace('\\"', '"').replace('\\\\', '\\')
    # Linked type: children is a nested _jsx(a, ...) — extract the link's children
    m = re.search(
        r'className:\s*"c74-api-type"[^}]*children:\s*_jsxs?\(_components\.a,\s*\{([^}]+)\}\)',
        heading_mdx, re.DOTALL
    )
    if m:
        # The link's children: field is the type name
        link_body = m.group(1)
        inner = re.search(r'children:\s*"((?:[^"\\]|\\.)*)"', link_body)
        if inner:
            return inner.group(1).replace('\\"', '"').replace('\\\\', '\\')
    return ""


def _extract_description_from_mdx(section_mdx: str) -> str:
    """Extract description text from the first paragraph in a section.

    Handles two forms:
      - Simple: `_jsx(_components.p, {children: "text"})`
      - Rich:   `_jsxs(_components.p, {children: ["text", _jsx(a, {href, title, children: "label"}), "more"]})`

    For the rich form, nested elements (links, inline code) have their
    `children:` value extracted while `href` and `title` attributes are
    discarded. This prevents `./slug Label Label` artifact sequences from
    polluting descriptions.
    """
    # Simple form: single string child. Allow escaped quotes inside the string.
    m = re.search(r'_jsx\(_components\.p,\s*\{[^}]*children:\s*"((?:[^"\\]|\\.)*)"', section_mdx)
    if m:
        return m.group(1).replace('\\"', '"').replace('\\\\', '\\')

    # Rich form: array children with nested elements.
    # Find the opening `_jsxs(_components.p, {` and track bracket depth
    # to locate the matching closing `}` for the paragraph.
    para_match = re.search(r'_jsxs\(_components\.p,\s*\{', section_mdx)
    if not para_match:
        return ""
    start = para_match.end()
    # Find matching closing brace — starting inside the paragraph props object
    depth = 1
    i = start
    while i < len(section_mdx) and depth > 0:
        ch = section_mdx[i]
        if ch == '{':
            depth += 1
        elif ch == '}':
            depth -= 1
        i += 1
    if depth != 0:
        return ""
    para_body = section_mdx[start:i - 1]

    # Extract children array
    m = re.search(r'children:\s*\[(.*)\]\s*$', para_body, re.DOTALL)
    if not m:
        return ""
    children_content = m.group(1)

    return _stringify_mdx_children(children_content)


def _stringify_mdx_children(children_content: str) -> str:
    """Convert MDX children array contents to plain prose.

    Top-level string literals are kept as-is.
    Nested `_jsx(_components.X, {...children: "Y"...})` elements contribute
    only their `children:` value — attributes like `href`, `title`, `className`
    are discarded.
    """
    # Walk the string, collecting top-level text and nested children values.
    out_parts = []
    i = 0
    n = len(children_content)
    while i < n:
        ch = children_content[i]
        # Top-level string literal
        if ch == '"':
            # Find matching unescaped close quote
            j = i + 1
            while j < n:
                if children_content[j] == '\\' and j + 1 < n:
                    j += 2
                    continue
                if children_content[j] == '"':
                    break
                j += 1
            if j < n:
                literal = children_content[i + 1:j].replace('\\"', '"').replace('\\\\', '\\')
                if literal.strip():
                    out_parts.append(literal)
                i = j + 1
                continue
        # Nested jsx/jsxs element — extract its children: value
        if children_content[i:i + 4] == '_jsx':
            # Skip past element name `_jsx(` or `_jsxs(`
            open_paren = children_content.find('(', i)
            if open_paren == -1:
                i += 1
                continue
            # Find matching closing paren
            depth = 1
            k = open_paren + 1
            while k < n and depth > 0:
                if children_content[k] == '(':
                    depth += 1
                elif children_content[k] == ')':
                    depth -= 1
                k += 1
            element_body = children_content[open_paren + 1:k - 1]
            # Extract this element's children: value (may be nested further)
            nested_text = _extract_children_value(element_body)
            if nested_text:
                out_parts.append(nested_text)
            i = k
            continue
        i += 1

    # Join, collapse multiple spaces
    text = "".join(out_parts)
    return re.sub(r'\s+', ' ', text).strip()


def _extract_children_value(element_body: str) -> str:
    """Get the `children:` value from a single jsx/jsxs element body.

    Returns string for `children: "..."`, recurses for `children: [...]`,
    returns empty string if no children.
    """
    # Try string child first
    m = re.search(r'children:\s*"((?:[^"\\]|\\.)*)"', element_body)
    if m:
        return m.group(1).replace('\\"', '"').replace('\\\\', '\\')
    # Array children: recurse
    arr_match = re.search(r'children:\s*\[', element_body)
    if arr_match:
        start = arr_match.end()
        depth = 1
        k = start
        while k < len(element_body) and depth > 0:
            c = element_body[k]
            if c == '[':
                depth += 1
            elif c == ']':
                depth -= 1
            k += 1
        inner = element_body[start:k - 1]
        return _stringify_mdx_children(inner)
    return ""


def _extract_signature_from_mdx(section_mdx: str) -> str:
    """Extract function signature from code blocks in MDX section.

    The MDX code block has strings like `"hljs-attr"`, `"cap"`, `"\"butt\""`.
    The last form (escaped quotes inside) is how string-literal union types
    appear — we must preserve the quotes for signatures like
    `cap: "butt" | "round" | "square"`.
    """
    # Look for _jsx(_components.pre, ...) containing code
    m = re.search(r'_jsxs?\(_components\.pre,\s*\{[^}]*children:\s*_jsxs?\(_components\.code,\s*\{(.*?)\}\)\s*\}',
                  section_mdx, re.DOTALL)
    if not m:
        return ""
    code_content = m.group(1)

    # Match string literals with support for escaped characters.
    # This captures "foo\"bar\"" as foo\"bar\" (we unescape below).
    parts = []
    for item in re.findall(r'"((?:[^"\\]|\\.)*)"', code_content):
        # Skip hljs-* class name markers (always unescaped, no backslashes)
        if item.startswith("hljs"):
            continue
        # Unescape inner quotes: \" → "
        unescaped = item.replace('\\"', '"').replace('\\\\', '\\')
        if unescaped.strip():
            parts.append(unescaped)
    sig = "".join(parts)
    return re.sub(r'\s+', ' ', sig).strip()


def _extract_return_type_from_mdx(section_mdx: str) -> str:
    """Extract return type from code block signature.

    Deprecated: the old implementation used the first `hljs-title class_` span
    in the section, but this picks up class references from example code
    blocks in the description — not from the signature. Use
    `_extract_return_type_from_signature` instead.

    Retained for backward compat / tests; returns empty string.
    """
    return ""


def _extract_return_type_from_signature(sig: str) -> str:
    """Extract return type from a TypeScript-style signature string.

    Handles:
      - `foo(): void;`                      → "void"
      - `foo(x: number): number;`           → "number"
      - `foo(): [number, number];`          → "[number, number]"
      - `foo(cb: (x: number) => string);`   → "" (no outer return type)
      - `foo(x: T): A | B;`                 → "A | B"

    Uses bracket counting to find the outermost `)`, so nested callbacks
    like `(x: number) => string` in parameters don't fool it.
    """
    if not sig:
        return ""
    # Strip trailing literal `\n` (backslash-n, not newline) and whitespace
    clean = re.sub(r';?\s*(\\n)?\s*$', '', sig.strip())
    # Walk to find outermost closing paren
    depth = 0
    outer_close = -1
    for i, ch in enumerate(clean):
        if ch == '(':
            depth += 1
        elif ch == ')':
            depth -= 1
            if depth == 0:
                outer_close = i
                break
    if outer_close == -1:
        return ""
    # After outermost `)`, look for `: <type>`
    after = clean[outer_close + 1:].lstrip()
    if not after.startswith(':'):
        return ""
    return after[1:].strip()


def _extract_type_from_mdx(section_mdx: str) -> str:
    """Extract property type from code span in MDX section. Handles escaped quotes."""
    m = re.search(r'_jsx\(_components\.code,\s*\{[^}]*children:\s*"((?:[^"\\]|\\.)*)"', section_mdx)
    if m:
        return m.group(1).replace('\\"', '"').replace('\\\\', '\\')
    return ""


def _extract_params_from_mdx(section_mdx: str) -> str:
    """Extract parameter details from MDX table rows as structured JSON.

    The MDX table has rows with three td children:
      [name, type, description]

    "Return Value" rows are filtered out (they belong in return_type).

    Returns JSON array of {name, type, description} objects.
    """
    # Find the tbody section
    tbody_match = re.search(r'_jsxs?\(_components\.tbody,\s*\{', section_mdx)
    if not tbody_match:
        return "[]"

    # Find matching closing brace for tbody props
    start = tbody_match.end()
    depth = 1
    i = start
    while i < len(section_mdx) and depth > 0:
        ch = section_mdx[i]
        if ch == '{':
            depth += 1
        elif ch == '}':
            depth -= 1
        i += 1
    tbody_body = section_mdx[start:i - 1]

    # Find each tr element and extract its three td children values
    params = []
    # Match each _jsxs(_components.tr, {children: [...]})
    for tr_match in re.finditer(r'_jsxs?\(_components\.tr,\s*\{', tbody_body):
        tr_start = tr_match.end()
        d = 1
        k = tr_start
        while k < len(tbody_body) and d > 0:
            if tbody_body[k] == '{':
                d += 1
            elif tbody_body[k] == '}':
                d -= 1
            k += 1
        tr_body = tbody_body[tr_start:k - 1]

        # Extract each td value — handles simple string children and escaped quotes
        td_values = re.findall(r'_jsxs?\(_components\.td,\s*\{[^}]*children:\s*"((?:[^"\\]|\\.)*)"', tr_body)
        if len(td_values) >= 3:
            # Unescape
            vals = [v.replace('\\"', '"').replace('\\\\', '\\') for v in td_values[:3]]
            name, ptype, desc = vals
            if name.strip() == "Return Value":
                continue  # belongs in return_type, not params
            params.append({"name": name, "type": ptype, "description": desc})

    return json.dumps(params)


def _extract_canonical_path_from_mdx(mdx: str, headings: list[dict]) -> str:
    """Extract LOM canonical path from MDX content.

    Looks for a 'Canonical Path' h2 heading, then extracts the next paragraph's text.
    """
    if not mdx:
        return ""
    # Check if there's a Canonical Path heading
    has_canonical = any(
        h.get("text", "").lower() in ("canonical path", "canonical paths")
        for h in headings if h.get("depth") == 2
    )
    if not has_canonical:
        return ""

    # Find the Canonical Path section in MDX and extract the next paragraph
    m = re.search(
        r'_jsx\(_components\.h2,\s*\{[^}]*children:\s*"Canonical Paths?"\s*\}',
        mdx
    )
    if not m:
        return ""

    after = mdx[m.end():]
    nxt = re.search(r'_jsxs?\(_components\.h2,', after)
    if nxt:
        after = after[:nxt.start()]
    # The path sits in a code block ("live_app\n"), or in a paragraph on some pages.
    p = (re.search(r'_jsxs?\(_components\.code,\s*\{[^}]*?children:\s*"((?:[^"\\]|\\.)*)"', after, re.S)
         or re.search(r'_jsxs?\(_components\.p,\s*\{[^}]*?children:\s*"((?:[^"\\]|\\.)*)"', after, re.S))
    if p:
        return json.loads('"' + p.group(1) + '"').strip().replace("\n", "; ")
    return ""


def parse_learn_page(page_data: dict) -> dict:
    """Parse a tutorial/learn page into structured content.

    Real structure: article pages have pageProps.article (with title,
    description, slug, mdx, nested series object). Series landing pages
    have pageProps.series. Index pages have pageProps.sections.
    """
    page_props = page_data.get("props", {}).get("pageProps", {})

    # Series page (most common content page)
    series = page_props.get("series")
    if isinstance(series, dict) and series.get("title"):
        mdx = series.get("mdx", "")
        return {
            "title": series.get("title", ""),
            "series": series.get("slug", ""),
            "lesson_number": None,
            "description": series.get("description", ""),
            "content": _extract_jsx_text(mdx),
            "source_url": _extract_url(page_data),
            "is_series_index": True,
        }

    # Article page (real structure: pageProps.article with nested series)
    article = page_props.get("article")
    if isinstance(article, dict) and article.get("title"):
        mdx = article.get("mdx", "")
        article_series = article.get("series", {})
        series_slug = article_series.get("slug", "") if isinstance(article_series, dict) else ""
        return {
            "title": article.get("title", ""),
            "series": series_slug,
            "lesson_number": article.get("order", None),
            "description": article.get("description", ""),
            "content": _extract_jsx_text(mdx),
            "source_url": _extract_url(page_data),
            "is_series_index": False,
        }

    # Legacy article page (pageProps.page)
    page = page_props.get("page")
    if isinstance(page, dict) and page.get("title"):
        mdx = page.get("mdx", "")
        return {
            "title": page.get("title", ""),
            "series": _derive_series(page.get("path", "")),
            "lesson_number": page.get("order", None),
            "description": page.get("description", ""),
            "content": _extract_jsx_text(mdx),
            "source_url": f"https://docs.cycling74.com{page.get('path', '')}",
            "is_series_index": False,
        }

    # Index/listing page — skip
    return {
        "title": "",
        "series": "",
        "lesson_number": None,
        "description": "",
        "content": "",
        "source_url": "",
        "is_series_index": False,
    }


def _derive_series(url_path: str) -> str:
    """Extract tutorial series name from URL path.

    Paths like /learn/series/max-tutorials/01-hello -> 'max-tutorials'
    or /learn/articles/max-tutorials/hello -> 'max-tutorials'
    """
    parts = url_path.strip("/").split("/")
    if len(parts) >= 3:
        return parts[2]
    return ""


def parse_userguide_page(page_data: dict) -> dict:
    """Parse a userguide page from docs.cycling74.com.

    Real structure: pageProps has page (with title, description, mdx, path)
    and toc. Section derived from path.
    """
    page_props = page_data.get("props", {}).get("pageProps", {})
    page = page_props.get("page", {})

    if not isinstance(page, dict) or not page.get("title"):
        return {"title": "", "section": "", "description": "",
                "content": "", "source_url": ""}

    path = page.get("path", "")
    mdx = page.get("mdx", "")

    return {
        "title": page.get("title", ""),
        "section": _derive_userguide_section_from_path(path),
        "description": page.get("description", ""),
        "content": _extract_jsx_text(mdx),
        "source_url": f"https://docs.cycling74.com{path}" if path else "",
    }


def _derive_userguide_section_from_path(path: str) -> str:
    """Derive section from userguide URL path."""
    parts = path.strip("/").split("/")
    return parts[1] if len(parts) >= 2 else "general"


def _require_httpx():
    """Ensure httpx is available for live fetching."""
    if httpx is None:
        print("ERROR: httpx required. Install: uv pip install httpx", file=sys.stderr)
        sys.exit(1)


def fetch_sitemap() -> dict[str, list[str]]:
    """Fetch and parse the live sitemap."""
    _require_httpx()
    resp = httpx.get(SITEMAP_URL, follow_redirects=True, timeout=30)
    resp.raise_for_status()
    return parse_sitemap(resp.text)


def scrape_all(
    cache_dir: Path = CACHE_DIR,
    sections: list[str] | None = None,
    max_pages: int | None = None,
    dry_run: bool = False,
) -> dict[str, int]:
    """Fetch all pages from docs.cycling74.com, cache locally.

    Returns dict of {section: pages_fetched}.
    """
    _require_httpx()
    cache = PageCache(cache_dir)
    sitemap = fetch_sitemap()
    stats = {}

    for section in (sections or SECTIONS):
        urls = sitemap.get(section, [])
        fetched = 0
        skipped = 0

        for url in urls:
            if max_pages and fetched >= max_pages:
                break
            if cache.is_cached(url):
                skipped += 1
                continue
            if dry_run:
                print(f"  [DRY RUN] Would fetch: {url}")
                fetched += 1
                continue

            try:
                resp = httpx.get(url, follow_redirects=True, timeout=30)
                resp.raise_for_status()
                data = extract_page_data(resp.text)
                cache.store(url, data)
                fetched += 1
                if fetched % 50 == 0:
                    print(f"  [{section}] {fetched} fetched, {skipped} cached")
            except Exception as e:
                print(f"  [ERROR] {url}: {e}", file=sys.stderr)

            time.sleep(RATE_LIMIT_SECONDS)

        stats[section] = fetched
        print(f"[{section}] Done: {fetched} fetched, {skipped} already cached, {len(urls)} total")

    return stats


if __name__ == "__main__":
    import argparse
    parser = argparse.ArgumentParser(description="Scrape docs.cycling74.com")
    parser.add_argument("--sections", nargs="+", choices=SECTIONS, help="Sections to scrape")
    parser.add_argument("--max-pages", type=int, help="Max pages per section (for testing)")
    parser.add_argument("--dry-run", action="store_true", help="Print URLs without fetching")
    parser.add_argument("--cache-dir", type=Path, default=CACHE_DIR, help="Cache directory")
    args = parser.parse_args()
    scrape_all(args.cache_dir, args.sections, args.max_pages, args.dry_run)
