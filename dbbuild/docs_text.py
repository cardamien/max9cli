"""Text helpers shared by the database builder and the web scraper.

extract_jsx_text moved here from scrape_docs.py (2026-11-27) so build_max_db.py runs without the scraper,
which the public max9cli export leaves out.
"""
import re


def extract_jsx_text(mdx: str) -> str:
    """Extract readable text from compiled MDX/JSX content.

    Handles both single-string children and array children patterns:
    - _jsx(_components.p, {children: "single string"})
    - _jsxs(_components.p, {children: ["str", _jsx(...), "str"]})
    """
    if not mdx:
        return ""

    # Phase 1: Extract array children from _jsxs patterns
    # Match _jsxs(tag, {children: [...]}) — capture the array contents
    array_texts = []
    for m in re.finditer(r'_jsxs\([^,]+,\s*\{[^}]*children:\s*\[(.*?)\]\s*\}', mdx, re.DOTALL):
        array_content = m.group(1)
        # Extract string literals from the array
        for s in re.findall(r'"([^"]*)"', array_content):
            if s.strip():
                array_texts.append(s)

    # Phase 2: Extract single-string children
    matches = re.findall(r'children:\s*["\']([^"\']+)["\']', mdx)

    # Combine: array texts first (they're richer), then single-string
    all_texts = array_texts + matches
    text = " ".join(all_texts)

    # Collapse multiple spaces
    text = re.sub(r'\s+', ' ', text)

    # Fallback: strip JSX, keep prose-like sequences
    if not text:
        fallback = re.sub(r'[a-zA-Z_]\w*\s*\(', '', mdx)
        fallback = re.sub(r'[{}()\[\];,=]', ' ', fallback)
        words = fallback.split()
        prose_parts = []
        run = []
        for w in words:
            if '_jsx' in w or 'function' in w or w.startswith('"') or len(w) > 40:
                if len(run) >= 3:
                    prose_parts.extend(run)
                run = []
            else:
                run.append(w)
        if len(run) >= 3:
            prose_parts.extend(run)
        if prose_parts:
            text = " ".join(prose_parts)

    return text.strip()


# Backward-compatible alias
