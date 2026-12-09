#!/usr/bin/env python3
"""Build Max Knowledge Database from Max app bundle documentation.

Parses XML refpages and JSON userguide articles from the Max app bundle
into a SQLite + FTS5 database for MCP tool access.

Usage:
    python build_max_db.py [--max-path PATH] [--output PATH] [--dump-articles]
"""

import hashlib
import html
import json
import re
import sys
import xml.etree.ElementTree as ET
from datetime import datetime
from pathlib import Path

from docs_text import extract_jsx_text


_MODULE_ALIASES = {
    "Max": "max", "MSP": "msp", "MC": "msp",
    "Jitter": "jit", "Jitter FX": "jit-fx",
    "Jitter Tools": "jit-tools", "Jitter Geometry": "jit-geometry",
    "Ableton DSP": "ableton-dsp", "Max for Live": "m4l",
    "Node for Max": "node4max", "Gen": "gen-common",
}


def normalize_module(module: str) -> str:
    if not module:
        return ""
    return _MODULE_ALIASES.get(module, module.lower())


def strip_xml_markup(text: str) -> str:
    """Convert XML markup to plain text, preserving readability."""
    if not text:
        return ""
    # Structural conversions
    text = text.replace("<br/>", "\n").replace("<br />", "\n")
    text = re.sub(r"<li>", "\n- ", text)
    text = re.sub(r"</p>|</ul>|</table>", "\n", text)
    # Strip remaining tags
    text = re.sub(r"<[^>]+>", "", text)
    # Decode entities
    text = html.unescape(text)
    # Collapse multiple blank lines
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text.strip()


def get_text(el, tag: str) -> str:
    """Get text content of a child element, or empty string."""
    if el is None:
        return ""
    child = el.find(tag)
    if child is None:
        return ""
    # Get all text including tail of sub-elements.
    # ET.tostring() includes the element's tail, so don't append tail separately.
    parts = []
    if child.text:
        parts.append(child.text)
    for sub in child:
        parts.append(ET.tostring(sub, encoding="unicode"))
    return "".join(parts).strip()


def get_raw_inner_xml(el) -> str:
    """Get raw inner XML of an element (preserving child tags)."""
    if el is None:
        return ""
    # ET.tostring() includes the element's tail, so don't append tail separately.
    parts = []
    if el.text:
        parts.append(el.text)
    for child in el:
        parts.append(ET.tostring(child, encoding="unicode"))
    return "".join(parts).strip()


def parse_inlets_standard(root) -> list:
    """Parse <inletlist>/<inlet> elements."""
    inlets = []
    inletlist = root.find("inletlist")
    if inletlist is None:
        return inlets
    for inlet in inletlist.findall("inlet"):
        inlets.append({
            "id": inlet.get("id"),
            "name": inlet.get("name"),
            "type": inlet.get("type"),
            "digest": get_text(inlet, "digest"),
            "description": get_raw_inner_xml(inlet.find("description")),
        })
    return inlets


def parse_inlets_gen(root) -> list:
    """Parse <geninletlist>/<geninlet> elements."""
    inlets = []
    inletlist = root.find("geninletlist")
    if inletlist is None:
        return inlets
    for inlet in inletlist.findall("geninlet"):
        inlets.append({
            "id": None,
            "name": inlet.get("name"),
            "type": inlet.get("type"),
            "digest": get_text(inlet, "digest"),
            "description": get_raw_inner_xml(inlet.find("description")),
        })
    return inlets


def parse_inlets_api(root) -> list:
    """Parse <apiinletlist>/<inlet> elements (M4L style)."""
    inlets = []
    inletlist = root.find("apiinletlist")
    if inletlist is None:
        return inlets
    for inlet in inletlist.findall("inlet"):
        inlets.append({
            "id": inlet.get("id"),
            "name": inlet.get("name"),
            "type": inlet.get("type"),
            "digest": get_text(inlet, "digest"),
            "description": get_raw_inner_xml(inlet.find("description")),
        })
    return inlets


def parse_outlets_standard(root) -> list:
    """Parse <outletlist>/<outlet> elements."""
    outlets = []
    outletlist = root.find("outletlist")
    if outletlist is None:
        return outlets
    for outlet in outletlist.findall("outlet"):
        outlets.append({
            "id": outlet.get("id"),
            "name": outlet.get("name"),
            "type": outlet.get("type"),
            "digest": get_text(outlet, "digest"),
            "description": get_raw_inner_xml(outlet.find("description")),
        })
    return outlets


def parse_outlets_gen(root) -> list:
    """Parse <genoutletlist>/<genoutlet> elements."""
    outlets = []
    outletlist = root.find("genoutletlist")
    if outletlist is None:
        return outlets
    for outlet in outletlist.findall("genoutlet"):
        outlets.append({
            "id": None,
            "name": outlet.get("name"),
            "type": outlet.get("type"),
            "digest": get_text(outlet, "digest"),
            "description": get_raw_inner_xml(outlet.find("description")),
        })
    return outlets


def parse_outlets_api(root) -> list:
    """Parse <apioutletlist>/<outlet> elements (M4L style)."""
    outlets = []
    outletlist = root.find("apioutletlist")
    if outletlist is None:
        return outlets
    for outlet in outletlist.findall("outlet"):
        outlets.append({
            "id": outlet.get("id"),
            "name": outlet.get("name"),
            "type": outlet.get("type"),
            "digest": get_text(outlet, "digest"),
            "description": get_raw_inner_xml(outlet.find("description")),
        })
    return outlets


def parse_arguments(root) -> list:
    """Parse <objarglist>/<objarg> elements."""
    args = []
    arglist = root.find("objarglist")
    if arglist is None:
        return args
    for arg in arglist.findall("objarg"):
        args.append({
            "name": arg.get("name"),
            "type": arg.get("type"),
            "optional": arg.get("optional"),
            "default": arg.get("default"),
            "units": arg.get("units"),
            "digest": get_text(arg, "digest"),
            "description": get_raw_inner_xml(arg.find("description")),
        })
    return args


def parse_constructors(root) -> list:
    """Parse <constructorlist>/<constructor> elements (gen~ objects)."""
    constructors = []
    clist = root.find("constructorlist")
    if clist is None:
        return constructors
    for c in clist.findall("constructor"):
        constructors.append({
            "name": c.get("name"),
            "digest": get_text(c, "digest"),
        })
    return constructors


def parse_methods(root) -> list:
    """Parse <methodlist>/<method> elements."""
    methods = []
    mlist = root.find("methodlist")
    if mlist is None:
        return methods
    for m in mlist.findall("method"):
        arglist_el = m.find("arglist")
        method_args = []
        if arglist_el is not None:
            for a in arglist_el.findall("arg"):
                method_args.append({
                    "name": a.get("name"),
                    "type": a.get("type"),
                    "units": a.get("units"),
                })
        methods.append({
            "name": m.get("name"),
            "arglist": method_args,
            "digest": get_text(m, "digest"),
            "description": get_raw_inner_xml(m.find("description")),
        })
    return methods


def parse_jitter_methods(root) -> list:
    """Parse <jittermethodlist>/<jittermethod> — name-only entries."""
    methods = []
    jmlist = root.find("jittermethodlist")
    if jmlist is None:
        return methods
    for jm in jmlist.findall("jittermethod"):
        methods.append({
            "name": jm.get("name"),
            "arglist": [],
            "digest": "",
            "description": "",
        })
    return methods


def parse_attributes(root) -> list:
    """Parse <attributelist>/<attribute> with nested defaults and enums."""
    attrs = []
    alist = root.find("attributelist")
    if alist is None:
        return attrs
    for a in alist.findall("attribute"):
        default_val = None
        enum_vals = []
        alias = a.get("alias")
        # Look for nested attributelist with default, enumvals, and metadata
        label = None
        units = None
        style = None
        category = None
        attr_min = None
        attr_max = None
        nested = a.find("attributelist")
        if nested is not None:
            default_attr = nested.find("attribute[@name='default']")
            if default_attr is not None:
                default_val = default_attr.get("value")
            enumvals_attr = nested.find("attribute[@name='enumvals']")
            if enumvals_attr is not None:
                enumlist = enumvals_attr.find("enumlist")
                if enumlist is not None:
                    enum_vals = [e.get("name") for e in enumlist.findall("enum")]
            label_attr = nested.find("attribute[@name='label']")
            if label_attr is not None:
                label = label_attr.get("value")
            units_attr = nested.find("attribute[@name='units']")
            if units_attr is not None:
                units = units_attr.get("value")
            style_attr = nested.find("attribute[@name='style']")
            if style_attr is not None:
                style = style_attr.get("value")
            category_attr = nested.find("attribute[@name='category']")
            if category_attr is not None:
                category = category_attr.get("value")
            min_attr = nested.find("attribute[@name='min']")
            if min_attr is not None:
                attr_min = min_attr.get("value")
            max_attr = nested.find("attribute[@name='max']")
            if max_attr is not None:
                attr_max = max_attr.get("value")
        attrs.append({
            "name": a.get("name"),
            "type": a.get("type"),
            "get": a.get("get"),
            "set": a.get("set"),
            "alias": alias,
            "digest": get_text(a, "digest"),
            "description": get_raw_inner_xml(a.find("description")),
            "default": default_val,
            "enumvals": enum_vals,
            "label": label,
            "units": units,
            "style": style,
            "category": category,
            "min": attr_min,
            "max": attr_max,
        })
    return attrs


def parse_jitter_attributes(root) -> list:
    """Parse <jitterattributelist>/<jitterattribute> — name-only entries."""
    attrs = []
    jalist = root.find("jitterattributelist")
    if jalist is None:
        return attrs
    for ja in jalist.findall("jitterattribute"):
        attrs.append({
            "name": ja.get("name"),
            "type": None,
            "get": None,
            "set": None,
            "alias": None,
            "digest": "",
            "description": "",
            "default": None,
            "enumvals": [],
            "label": None,
            "units": None,
            "style": None,
            "category": None,
            "min": None,
            "max": None,
        })
    return attrs


def parse_seealso(root) -> list:
    """Parse <seealsolist>/<seealso> elements."""
    items = []
    slist = root.find("seealsolist")
    if slist is None:
        return items
    for s in slist.findall("seealso"):
        items.append({
            "name": s.get("name"),
            "display": s.get("display"),
            "type": s.get("type"),
        })
    return items


def parse_tags(root) -> list:
    """Extract tags from <metadatalist>."""
    tags = []
    mlist = root.find("metadatalist")
    if mlist is None:
        return tags
    for m in mlist.findall("metadata"):
        if m.get("name") == "tag" and m.text:
            tags.append(m.text.strip())
    # Add OB3D flag if present
    if root.find("OB3D") is not None:
        tags.append("OB3D")
    return tags


def parse_object_xml(filepath: Path) -> dict:
    """Parse a single .maxref.xml file into a flat dict for DB insertion.

    Returns dict with keys matching the objects table columns.
    All list/dict fields are JSON-serialized strings.
    """
    tree = ET.parse(filepath)
    root = tree.getroot()

    name = root.get("name")
    module = normalize_module(root.get("module") or "")
    category = root.get("category")
    kind = root.get("kind")

    digest = get_text(root, "digest")
    desc_el = root.find("description")
    description_raw = get_raw_inner_xml(desc_el) if desc_el is not None else ""
    description_text = strip_xml_markup(description_raw)

    # Discussion element (optional extended description)
    discussion_el = root.find("discussion")
    discussion = strip_xml_markup(get_raw_inner_xml(discussion_el)) if discussion_el is not None else ""

    # Inlets: try standard, then gen, then M4L API
    inlets = parse_inlets_standard(root)
    if not inlets:
        inlets = parse_inlets_gen(root)
    if not inlets:
        inlets = parse_inlets_api(root)

    # Outlets: try standard, then gen, then M4L API
    outlets = parse_outlets_standard(root)
    if not outlets:
        outlets = parse_outlets_gen(root)
    if not outlets:
        outlets = parse_outlets_api(root)

    # Arguments and constructors
    arguments = parse_arguments(root)
    constructors = parse_constructors(root)

    # Methods: standard + jitter (merged)
    methods = parse_methods(root)
    jitter_methods = parse_jitter_methods(root)
    methods.extend(jitter_methods)

    # Attributes: standard + jitter (merged)
    attributes = parse_attributes(root)
    jitter_attrs = parse_jitter_attributes(root)
    attributes.extend(jitter_attrs)

    seealso = parse_seealso(root)
    tags = parse_tags(root)

    # Output entries
    output_entries = []
    for entry in root.findall(".//misc[@name='Output']/entry"):
        output_entries.append({
            "name": entry.get("name", ""),
            "description": get_text(entry, "description") or "",
        })

    return {
        "name": name,
        "module": module,
        "category": category,
        "kind": kind,
        "digest": digest,
        "description": description_raw,
        "description_text": description_text,
        "discussion": discussion,
        "inlets": json.dumps(inlets),
        "outlets": json.dumps(outlets),
        "arguments": json.dumps(arguments),
        "attributes": json.dumps(attributes),
        "methods": json.dumps(methods),
        "constructors": json.dumps(constructors),
        "seealso": json.dumps(seealso),
        "tags": json.dumps(tags),
        "output_description": json.dumps(output_entries),
    }


# extract_jsx_text is imported from scrape_docs (see top of file).


def parse_article_json(filepath: Path, section: str = "max") -> dict:
    """Parse a userguide JSON article into a flat dict for DB insertion.

    Args:
        filepath: Path to the .json article file.
        section: Section value (derived from parent directory).

    Returns dict with keys matching the articles table columns.
    """
    with open(filepath) as f:
        data = json.load(f)

    content = extract_jsx_text(data.get("content", ""))
    jsx_size = len(data.get("content", ""))
    extracted_size = len(content)
    if jsx_size > 0:
        ratio = extracted_size / jsx_size * 100
        if ratio < 5:
            print(
                f"  WARNING: low extraction ratio for {filepath.name}: "
                f"{jsx_size} -> {extracted_size} ({ratio:.1f}%)",
                file=sys.stderr,
            )

    return {
        "title": data.get("title", ""),
        "section": section,
        "description": data.get("description", ""),
        "headings": json.dumps(data.get("headings", [])),
        "content": content,
        "source_file": filepath.name,
    }


def expand_tilde_query(query: str) -> str:
    """Expand bare terms to match both tilde and non-tilde variants.

    Each term that doesn't already contain ~ or end with * gets expanded:
    term -> (term OR term~). Terms with ~ or * are left as-is.
    """
    if not query.strip():
        return ""
    parts = []
    for term in query.split():
        if "~" in term or term.endswith("*"):
            parts.append(term)
        else:
            parts.append(f"({term} OR {term}~)")
    return " ".join(parts)


# ---------------------------------------------------------------------------
# Database builder
# ---------------------------------------------------------------------------

import argparse
import plistlib
import sqlite3
from datetime import date


# Source directory config — maps module name to refpage subdirectory
REFPAGE_SOURCES = {
    # Core modules (under docs/refpages/)
    "max": "docs/refpages/max-ref",
    "msp": "docs/refpages/msp-ref",
    "jit": "docs/refpages/jit-ref",
    "m4l": "docs/refpages/m4l-ref",
    # Gen (under packages/Gen/)
    "gen-dsp": "packages/Gen/docs/refpages/dsp",
    "gen-common": "packages/Gen/docs/refpages/common",
    "gen-jit": "packages/Gen/docs/refpages/jit",
    # Package refs
    "ableton-dsp": "packages/ableton-dsp/docs",
    "jit-mo": "packages/jit.mo/docs",
    "jit-geometry": "packages/Jitter Geometry/docs",
    "jit-tools": "packages/Jitter Tools/docs",
    "jit-fx": "packages/Jitter Tools/docs/jit.fx",
    "rnbo": "packages/RNBO/docs/refpages/rnbo",
    "rnbo-max": "packages/RNBO/docs/refpages/max",
    "mira": "packages/mira/docs",
    "m4l-elements": "packages/maxforlive-elements/docs",
    "node4max": "packages/Node for Max/docs/refpages",
    "viddll": "packages/VIDDLL/docs/refpages",
}

# Article section derivation from directory name
ARTICLE_SECTIONS = {
    "gen": "gen",
    "mc": "mc",
    "m4l": "m4l",
    "jitter": "jitter",
    "lua": "lua",
}

# Expected minimum counts per domain (80% threshold)
EXPECTED_COUNTS = {
    "max": 378, "msp": 364, "jit": 168, "m4l": 30,
    "gen-dsp": 46, "gen-common": 84, "gen-jit": 22,
    "ableton-dsp": 60, "rnbo": 450, "jit-fx": 70,
    "jit-geometry": 20, "jit-tools": 12, "jit-mo": 6,
}


def derive_section(filepath: Path) -> str:
    """Derive article section from file path."""
    parent = filepath.parent.name
    # Root-level content files -> "max"
    if parent == "content":
        return "max"
    return ARTICLE_SECTIONS.get(parent, "max")


def create_schema(conn: sqlite3.Connection):
    """Create all tables and indexes (NOT FTS — that comes after population)."""
    conn.executescript("""
        CREATE TABLE IF NOT EXISTS objects (
            name TEXT NOT NULL,
            module TEXT NOT NULL,
            category TEXT,
            kind TEXT,
            digest TEXT,
            description TEXT,
            description_text TEXT,
            discussion TEXT,
            search_text TEXT,
            inlets JSON,
            outlets JSON,
            arguments JSON,
            attributes JSON,
            methods JSON,
            constructors JSON,
            seealso JSON,
            tags JSON,
            output_description JSON,
            PRIMARY KEY (name, module)
        );
        CREATE TABLE IF NOT EXISTS articles (
            title TEXT PRIMARY KEY,
            section TEXT,
            description TEXT,
            headings JSON,
            content TEXT,
            source_file TEXT
        );
        CREATE TABLE IF NOT EXISTS metadata (
            key TEXT PRIMARY KEY,
            value TEXT
        );
        CREATE TABLE IF NOT EXISTS object_aliases (
            alias TEXT NOT NULL,
            canonical_name TEXT NOT NULL,
            PRIMARY KEY (alias)
        );
        CREATE INDEX IF NOT EXISTS idx_objects_module ON objects(module);
        CREATE INDEX IF NOT EXISTS idx_objects_category ON objects(category);
        CREATE INDEX IF NOT EXISTS idx_articles_section ON articles(section);
    """)


def create_fts(conn: sqlite3.Connection):
    """Create FTS5 virtual tables and rebuild indexes."""
    conn.executescript("""
        CREATE VIRTUAL TABLE IF NOT EXISTS objects_fts USING fts5(
            name, digest, search_text,
            content='objects',
            content_rowid='rowid',
            tokenize="unicode61 tokenchars '~.-'",
            prefix='2,3'
        );
        INSERT INTO objects_fts(objects_fts, rank) VALUES('rank', 'bm25(10.0, 5.0, 1.0)');
        INSERT INTO objects_fts(objects_fts) VALUES('rebuild');

        CREATE VIRTUAL TABLE IF NOT EXISTS articles_fts USING fts5(
            title, description, content,
            content='articles',
            content_rowid='rowid',
            tokenize="unicode61 tokenchars '~.-'",
            prefix='2,3'
        );
        INSERT INTO articles_fts(articles_fts, rank) VALUES('rank', 'bm25(10.0, 5.0, 1.0)');
        INSERT INTO articles_fts(articles_fts) VALUES('rebuild');
    """)


# --- Content hashing for incremental builds ---


def compute_file_hash(filepath: Path) -> str:
    """SHA-256 hash of a file's contents."""
    return hashlib.sha256(filepath.read_bytes()).hexdigest()


def store_content_hash(db: sqlite3.Connection, source_key: str, content_hash: str):
    """Store or update content hash for a source."""
    db.execute(
        "INSERT OR REPLACE INTO content_hashes (source_key, content_hash, updated_at) VALUES (?, ?, ?)",
        (source_key, content_hash, datetime.now().isoformat()),
    )
    db.commit()


def has_content_changed(db: sqlite3.Connection, source_key: str, current_hash: str) -> bool:
    """Check if content has changed since last build."""
    row = db.execute(
        "SELECT content_hash FROM content_hashes WHERE source_key = ?",
        (source_key,),
    ).fetchone()
    if row is None:
        return True  # Never seen before
    return row[0] != current_hash


# Tables owned by the base build phase — safe to drop on rebuild
_BASE_TABLES = ["objects", "articles", "metadata", "objects_fts", "articles_fts"]


def safe_rebuild_schema(db: sqlite3.Connection):
    """Drop only the tables owned by the base build, preserving other phases."""
    for table in _BASE_TABLES:
        db.execute(f"DROP TABLE IF EXISTS {table}")
    db.commit()


def get_schema_version(db: sqlite3.Connection) -> int:
    """Read current schema version from metadata table."""
    try:
        row = db.execute(
            "SELECT value FROM metadata WHERE key='schema_version'"
        ).fetchone()
        return int(row[0]) if row else 0
    except Exception:
        return 0


def run_migrations(
    db: sqlite3.Connection,
    migrations_dir: Path,
    target_version: int | None = None,
):
    """Run pending SQL migration files in order.

    Migration files named NNN_description.sql where NNN is the version number.
    Only runs migrations with version > current schema_version.
    """
    current = get_schema_version(db)

    migration_files = sorted(migrations_dir.glob("*.sql"))
    for mf in migration_files:
        match = re.match(r"(\d+)_", mf.name)
        if not match:
            continue
        version = int(match.group(1))
        if version <= current:
            continue
        if target_version is not None and version > target_version:
            break

        print(f"  Running migration: {mf.name}")
        sql = mf.read_text()
        if "ALTER TABLE" in sql:
            # Run ALTER TABLE migrations statement-by-statement so duplicate
            # column errors (from fresh schema path) don't block later statements
            for statement in sql.split(";"):
                # Strip comment lines but keep SQL
                lines = [l for l in statement.strip().splitlines()
                         if l.strip() and not l.strip().startswith("--")]
                cleaned = "\n".join(lines).strip()
                if not cleaned:
                    continue
                try:
                    db.execute(cleaned)
                except sqlite3.OperationalError as e:
                    if "duplicate column" in str(e):
                        pass  # Column already exists (fresh schema path)
                    else:
                        raise
        else:
            db.executescript(sql)

    db.commit()


def insert_js_api_class(db: sqlite3.Connection, data: dict) -> None:
    """Insert a JS API class with its methods and properties."""
    db.execute(
        "INSERT OR REPLACE INTO js_api_classes (name, description, parent_class, category, source_url) VALUES (?, ?, ?, ?, ?)",
        (data["class_name"], data.get("description", ""), data.get("parent_class"), data.get("category", "js"), data.get("source_url", "")),
    )
    for m in data.get("methods", []):
        db.execute(
            "INSERT OR REPLACE INTO js_api_methods (class_name, name, signature, description, return_type, parameters) VALUES (?, ?, ?, ?, ?, ?)",
            (data["class_name"], m["name"], m.get("signature", ""), m.get("description", ""), m.get("return_type", ""), m.get("parameters", "[]")),
        )
    for p in data.get("properties", []):
        db.execute(
            "INSERT OR REPLACE INTO js_api_properties (class_name, name, type, access, description) VALUES (?, ?, ?, ?, ?)",
            (data["class_name"], p["name"], p.get("type", ""), p.get("access", "readwrite"), p.get("description", "")),
        )
    db.commit()


def insert_lom_class(db: sqlite3.Connection, data: dict) -> None:
    """Insert a LOM class with its properties and functions."""
    db.execute(
        "INSERT OR REPLACE INTO lom_classes (name, description, canonical_path, parent_class, source_url) VALUES (?, ?, ?, ?, ?)",
        (data["class_name"], data.get("description", ""), data.get("canonical_path", ""), data.get("parent_class"), data.get("source_url", "")),
    )
    for p in data.get("properties", []):
        db.execute(
            "INSERT OR REPLACE INTO lom_properties (class_name, name, type, access, description) VALUES (?, ?, ?, ?, ?)",
            (data["class_name"], p["name"], p.get("type", ""), p.get("access", "readwrite"), p.get("description", "")),
        )
    for m in data.get("methods", []):
        try:
            db.execute(
                "INSERT OR REPLACE INTO lom_functions (class_name, name, signature, description, return_type, parameters) VALUES (?, ?, ?, ?, ?, ?)",
                (data["class_name"], m["name"], m.get("signature", ""), m.get("description", ""),
                 m.get("return_type", ""), m.get("parameters", "[]")),
            )
        except sqlite3.OperationalError:
            # Fallback if return_type/parameters columns don't exist yet (pre-migration 009)
            db.execute(
                "INSERT OR REPLACE INTO lom_functions (class_name, name, signature, description) VALUES (?, ?, ?, ?)",
                (data["class_name"], m["name"], m.get("signature", ""), m.get("description", "")),
            )
    db.commit()


def insert_tutorial(db: sqlite3.Connection, data: dict) -> None:
    """Insert a tutorial page."""
    db.execute(
        "INSERT OR REPLACE INTO tutorials (title, series, lesson_number, description, content, source_url) VALUES (?, ?, ?, ?, ?, ?)",
        (data["title"], data.get("series", ""), data.get("lesson_number"), data.get("description", ""), data.get("content", ""), data.get("source_url", "")),
    )
    db.commit()


def insert_web_object(db: sqlite3.Connection, data: dict) -> None:
    """Insert web-enriched object reference data."""
    try:
        db.execute(
            "INSERT OR REPLACE INTO web_objects (name, module, description, output_description, source_url, web_arguments, web_messages, web_attributes) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
            (data["name"], normalize_module(data.get("module", "")), data.get("description", ""),
             data.get("output_description", ""), data.get("source_url", ""),
             json.dumps(data.get("web_arguments", [])),
             json.dumps(data.get("web_messages", [])),
             json.dumps(data.get("web_attributes", []))),
        )
    except sqlite3.OperationalError:
        # Fallback if web_arguments/web_messages/web_attributes columns don't exist yet
        db.execute(
            "INSERT OR REPLACE INTO web_objects (name, module, description, output_description, source_url) VALUES (?, ?, ?, ?, ?)",
            (data["name"], normalize_module(data.get("module", "")), data.get("description", ""), data.get("output_description", ""), data.get("source_url", "")),
        )
    db.commit()


def insert_web_article(db: sqlite3.Connection, data: dict) -> None:
    """Insert web-sourced userguide article."""
    db.execute(
        "INSERT OR REPLACE INTO web_articles (title, section, description, content, source_url) VALUES (?, ?, ?, ?, ?)",
        (data["title"], data.get("section", ""), data.get("description", ""), data.get("content", ""), data.get("source_url", "")),
    )
    db.commit()


def populate_js_api_fts(db: sqlite3.Connection):
    """Populate js_api_fts from js_api_classes + methods."""
    db.execute("DELETE FROM js_api_fts")
    for cls in db.execute("SELECT name FROM js_api_classes").fetchall():
        class_name = cls[0]
        methods = db.execute(
            "SELECT name, description FROM js_api_methods WHERE class_name = ?",
            (class_name,)
        ).fetchall()
        method_text = " ".join(f"{m[0]} {m[1] or ''}" for m in methods)
        db.execute(
            "INSERT INTO js_api_fts (class_name, method_name, description) VALUES (?, ?, ?)",
            (class_name, method_text, "")
        )
    db.commit()


def populate_lom_fts(db: sqlite3.Connection):
    """Populate lom_fts from lom_classes + properties + functions."""
    db.execute("DELETE FROM lom_fts")
    for cls in db.execute("SELECT name FROM lom_classes").fetchall():
        class_name = cls[0]
        props = db.execute(
            "SELECT name, description FROM lom_properties WHERE class_name = ?",
            (class_name,)
        ).fetchall()
        funcs = db.execute(
            "SELECT name, description FROM lom_functions WHERE class_name = ?",
            (class_name,)
        ).fetchall()
        prop_text = " ".join(f"{p[0]} {p[1] or ''}" for p in props)
        func_text = " ".join(f"{f[0]} {f[1] or ''}" for f in funcs)
        db.execute(
            "INSERT INTO lom_fts (class_name, property_name, description) VALUES (?, ?, ?)",
            (class_name, prop_text, func_text)
        )
    db.commit()


def populate_tutorials_fts(db: sqlite3.Connection):
    """Populate tutorials_fts from tutorials table."""
    db.execute("DELETE FROM tutorials_fts")
    for row in db.execute("SELECT title, content FROM tutorials").fetchall():
        if row[1]:
            db.execute(
                "INSERT INTO tutorials_fts (title, content) VALUES (?, ?)",
                (row[0], row[1])
            )
    db.commit()


def build_web_sources(db: sqlite3.Connection, cache_dir: Path) -> dict[str, int]:
    """Read scraped page cache and populate web source tables.

    Returns dict of {section: records_inserted}.
    """
    from scrape_docs import (
        PageCache, parse_reference_page, parse_apiref_page,
        parse_learn_page, parse_userguide_page,
    )

    stats = {"reference": 0, "apiref": 0, "learn": 0, "userguide": 0}

    for cache_file in sorted(cache_dir.glob("*.json")):
        try:
            envelope = json.loads(cache_file.read_text())
            url = envelope["url"]
            data = envelope["data"]
            # Inject source URL so parsers can use it (page paths may be templates)
            data["_source_url"] = url
        except (json.JSONDecodeError, KeyError):
            continue

        try:
            if "/reference/" in url:
                record = parse_reference_page(data)
                if record["name"]:
                    insert_web_object(db, record)
                    stats["reference"] += 1
            elif "/apiref/" in url:
                record = parse_apiref_page(data)
                if record["class_name"]:
                    category = record["category"]
                    if category == "lom":
                        insert_lom_class(db, record)
                    else:
                        insert_js_api_class(db, record)
                    stats["apiref"] += 1
            elif "/learn/" in url:
                record = parse_learn_page(data)
                if record["title"]:
                    insert_tutorial(db, record)
                    stats["learn"] += 1
            elif "/userguide/" in url:
                record = parse_userguide_page(data)
                if record["title"]:
                    insert_web_article(db, record)
                    stats["userguide"] += 1
        except Exception as e:
            print(f"  [ERROR] {url}: {e}", file=sys.stderr)

    # Populate FTS tables for web sources
    populate_js_api_fts(db)
    populate_lom_fts(db)
    populate_tutorials_fts(db)

    for section, count in stats.items():
        print(f"[web] {section}: {count} records")

    return stats


# --- Operator alias mapping ---

OPERATOR_ALIASES = {
    # Symbol -> verbose name (help files use verbose names)
    "==": "equals", "!=": "notequals", ">": "greaterthan",
    ">=": "greaterthaneq", "<": "lessthan", "<=": "lessthaneq",
    "+": "plus", "-": "minus", "*": "times", "/": "div",
    "%": "modulo", "!-": "rminus", "!/": "rdiv",
    "==~": "equals~", "!=~": "notequals~", ">~": "greaterthan~",
    ">=~": "greaterthaneq~", "<~": "lessthan~", "<=~": "lessthaneq~",
    "+~": "plus~", "-~": "minus~", "*~": "times~", "/~": "div~",
    "%~": "modulo~", "!-~": "rminus~", "!/~": "rdiv~",
    "<<": "shiftleft", ">>": "shiftright",
    "&": "bitand", "|": "bitor", "&&": "logand", "||": "logor",
}


def populate_operator_aliases(db: sqlite3.Connection):
    """Insert operator alias mappings into object_aliases table."""
    for alias, canonical in OPERATOR_ALIASES.items():
        db.execute(
            "INSERT OR REPLACE INTO object_aliases (alias, canonical_name) VALUES (?, ?)",
            (alias, canonical),
        )
    db.commit()


def build_help_patches(db: sqlite3.Connection, max_path: Path) -> dict[str, int]:
    """Parse .maxhelp files and populate help patch tables.

    Returns dict of {stat_name: count}.
    """
    from parse_help import parse_help_file, insert_help_data

    help_dirs = [
        max_path / "Contents" / "Resources" / "C74" / "help" / section
        for section in ("max", "msp", "jitter", "m4l", "resources")
    ] + [
        max_path / "Contents" / "Resources" / "C74" / "packages" / "ableton-dsp" / "help",
        max_path / "Contents" / "Resources" / "Examples",
    ]

    # Package help directories (11 packages with help files)
    package_base = max_path / "Contents" / "Resources" / "C74" / "packages"
    package_help_dirs = [
        "RNBO/help", "Vizzie/help", "BEAP/help",
        "Jitter Tools/help", "Jitter Geometry/help",
        "jit.mo/help", "max-mxj/help",
        "Node for Max/help", "maxforlive-elements/help",
        "mira/help", "VIDDLL/help",
    ]
    for pkg_dir in package_help_dirs:
        full_path = package_base / pkg_dir
        if full_path.exists():
            help_dirs.append(full_path)

    stats = {"files": 0, "tabs": 0, "comments": 0, "examples": 0, "connections": 0, "errors": 0}

    # Clear previous help data to avoid duplicates on re-run
    for table in ("help_connections", "help_examples", "help_comments", "help_patches"):
        db.execute(f"DELETE FROM {table}")
    db.execute("DELETE FROM help_fts")

    for help_dir in help_dirs:
        if not help_dir.exists():
            continue
        for filepath in sorted(help_dir.rglob("*.maxhelp")):
            try:
                result = parse_help_file(filepath)
                if result["tabs"]:
                    insert_help_data(db, result)
                    stats["files"] += 1
                    stats["tabs"] += len(result["tabs"])
                    for tab in result["tabs"]:
                        stats["comments"] += len(tab["comments"])
                        stats["examples"] += len(tab["examples"])
                        stats["connections"] += len(tab["connections"])
            except Exception as e:
                print(f"  [ERROR] {filepath.name}: {e}", file=sys.stderr)
                stats["errors"] += 1

    # Populate operator aliases if the table exists
    try:
        populate_operator_aliases(db)
        print("[help] operator aliases: populated")
    except sqlite3.OperationalError:
        pass  # object_aliases table not yet created (migration 009 pending)

    for stat, count in stats.items():
        print(f"[help] {stat}: {count}")

    return stats


def build_cross_refs(db: sqlite3.Connection) -> dict[str, int]:
    """Populate the unified_fts table from all content sources.

    Returns dict of {source_type: records_inserted}.
    """
    stats = {"object": 0, "article": 0, "tutorial": 0, "jsapi": 0, "lom": 0, "help": 0}

    # Clear previous data for idempotent rebuild
    db.execute("DELETE FROM unified_fts")

    # Objects — use description_text for searchable content
    for row in db.execute("SELECT name, description_text FROM objects").fetchall():
        if row[1]:
            db.execute(
                "INSERT INTO unified_fts (source_type, name, content) VALUES (?, ?, ?)",
                ("object", row[0], row[1]),
            )
            stats["object"] += 1

    # Articles
    for row in db.execute("SELECT title, content FROM articles").fetchall():
        if row[1]:
            db.execute(
                "INSERT INTO unified_fts (source_type, name, content) VALUES (?, ?, ?)",
                ("article", row[0], row[1]),
            )
            stats["article"] += 1

    # Tutorials
    for row in db.execute("SELECT title, content FROM tutorials").fetchall():
        if row[1]:
            db.execute(
                "INSERT INTO unified_fts (source_type, name, content) VALUES (?, ?, ?)",
                ("tutorial", row[0], row[1]),
            )
            stats["tutorial"] += 1

    # JS API — combine class description + method/property names
    for row in db.execute("SELECT name, description FROM js_api_classes").fetchall():
        methods = db.execute(
            "SELECT name, description FROM js_api_methods WHERE class_name = ?",
            (row[0],),
        ).fetchall()
        props = db.execute(
            "SELECT name, description FROM js_api_properties WHERE class_name = ?",
            (row[0],),
        ).fetchall()
        parts = [row[1] or ""]
        for m in methods:
            parts.append(f"{m[0]}: {m[1] or ''}")
        for p in props:
            parts.append(f"{p[0]}: {p[1] or ''}")
        db.execute(
            "INSERT INTO unified_fts (source_type, name, content) VALUES (?, ?, ?)",
            ("jsapi", row[0], " ".join(parts)),
        )
        stats["jsapi"] += 1

    # LOM — combine class description + property/function names
    for row in db.execute("SELECT name, description FROM lom_classes").fetchall():
        props = db.execute(
            "SELECT name, description FROM lom_properties WHERE class_name = ?",
            (row[0],),
        ).fetchall()
        funcs = db.execute(
            "SELECT name, description FROM lom_functions WHERE class_name = ?",
            (row[0],),
        ).fetchall()
        parts = [row[1] or ""]
        for p in props:
            parts.append(f"{p[0]}: {p[1] or ''}")
        for f in funcs:
            parts.append(f"{f[0]}: {f[1] or ''}")
        db.execute(
            "INSERT INTO unified_fts (source_type, name, content) VALUES (?, ?, ?)",
            ("lom", row[0], " ".join(parts)),
        )
        stats["lom"] += 1

    # Help — aggregate comments per object
    for row in db.execute(
        "SELECT DISTINCT object_name FROM help_patches"
    ).fetchall():
        comments = db.execute(
            "SELECT hc.text FROM help_comments hc "
            "JOIN help_patches hp ON hc.help_patch_id = hp.id "
            "WHERE hp.object_name = ?",
            (row[0],),
        ).fetchall()
        if comments:
            db.execute(
                "INSERT INTO unified_fts (source_type, name, content) VALUES (?, ?, ?)",
                ("help", row[0], " ".join(c[0] for c in comments)),
            )
            stats["help"] += 1

    db.commit()

    for source, count in stats.items():
        print(f"[cross-ref] {source}: {count} records")

    return stats


def build_objects_incremental(
    db: sqlite3.Connection,
    xml_dirs: dict[str, list[Path]],
) -> dict[str, int]:
    """Build objects table incrementally, skipping unchanged files.

    Uses content_hashes table to track file SHA-256 and skip re-parsing
    files that haven't changed since the last build.

    Args:
        db: Database connection (must have objects + content_hashes tables).
        xml_dirs: Dict mapping module name to list of XML file paths.

    Returns:
        dict with processed/skipped/errors counts.
    """
    stats = {"processed": 0, "skipped": 0, "errors": 0}

    for module, files in xml_dirs.items():
        for filepath in files:
            source_key = f"file://{filepath}"
            current_hash = compute_file_hash(filepath)

            if not has_content_changed(db, source_key, current_hash):
                stats["skipped"] += 1
                continue

            try:
                obj = parse_object_xml(filepath)
                # Collision detection: warn if filename doesn't match declared name
                expected_name = filepath.stem.replace(".maxref", "")
                actual_name = obj["name"]
                if actual_name != expected_name and expected_name not in ("_ref",):
                    print(f"  WARNING: {filepath.name} declares name='{actual_name}' (expected '{expected_name}')")
                if not obj["module"]:
                    obj["module"] = module

                # Build search text
                search_parts = [obj["description_text"]]
                for tag in json.loads(obj["tags"]):
                    search_parts.append(tag)
                for sa in json.loads(obj["seealso"]):
                    if sa.get("name"):
                        search_parts.append(sa["name"])
                if obj["category"]:
                    search_parts.append(obj["category"])
                search_text = " ".join(search_parts)

                db.execute(
                    "INSERT OR REPLACE INTO objects VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                    (obj["name"], obj["module"], obj["category"], obj["kind"],
                     obj["digest"], obj["description"], obj["description_text"],
                     obj.get("discussion", ""), search_text,
                     obj["inlets"], obj["outlets"], obj["arguments"],
                     obj["attributes"], obj["methods"], obj["constructors"],
                     obj["seealso"], obj["tags"], obj["output_description"]),
                )
                store_content_hash(db, source_key, current_hash)
                stats["processed"] += 1
            except Exception as e:
                print(f"  [ERROR] {filepath.name}: {e}", file=sys.stderr)
                stats["errors"] += 1

    db.commit()
    return stats


def build_db(
    xml_dirs: dict | None = None,
    article_files: list | None = None,
    db_path: Path = Path("max_objects.db"),
    max_path: Path = Path("/Applications/Max.app"),
    max_version: str = "unknown",
    dump_articles: bool = False,
):
    """Build the SQLite database from XML refpages and JSON articles.

    Args:
        xml_dirs: For testing — dict mapping module to list of XML file paths.
                  If None, discovers files from max_path.
        article_files: For testing — list of (filepath, section) tuples.
                       If None, discovers files from max_path.
        db_path: Output database path.
        max_path: Path to Max.app.
        max_version: Max version string.
        dump_articles: If True, write extracted article text to ./article-dump/.
    """
    conn = sqlite3.connect(db_path)
    conn.row_factory = sqlite3.Row
    safe_rebuild_schema(conn)
    create_schema(conn)

    skipped = []
    counts = {}

    # --- Parse XML refpages ---
    if xml_dirs is None:
        # Discover from Max app bundle
        c74 = max_path / "Contents" / "Resources" / "C74"
        xml_dirs = {}
        for module, subdir in REFPAGE_SOURCES.items():
            refdir = c74 / subdir
            if refdir.exists():
                xml_dirs[module] = sorted(refdir.glob("*.xml"))
                # Skip the _c74_ref_modules.xml index file
                xml_dirs[module] = [
                    f for f in xml_dirs[module]
                    if not f.name.startswith("_")
                ]

    for module, files in xml_dirs.items():
        module_count = 0
        for filepath in files:
            try:
                obj = parse_object_xml(filepath)
                # Collision detection: warn if filename doesn't match declared name
                expected_name = filepath.stem.replace(".maxref", "")
                actual_name = obj["name"]
                if actual_name != expected_name and expected_name not in ("_ref",):
                    print(f"  WARNING: {filepath.name} declares name='{actual_name}' (expected '{expected_name}')")
                # Use REFPAGE_SOURCES key as fallback when XML module is empty
                if not obj["module"]:
                    obj["module"] = module
                # Build enriched search text: description + tags + seealso + category
                search_parts = [obj["description_text"]]
                for tag in json.loads(obj["tags"]):
                    search_parts.append(tag)
                for sa in json.loads(obj["seealso"]):
                    if sa.get("name"):
                        search_parts.append(sa["name"])
                if obj["category"]:
                    search_parts.append(obj["category"])
                search_text = " ".join(search_parts)
                conn.execute(
                    "INSERT INTO objects VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
                    (obj["name"], obj["module"], obj["category"], obj["kind"],
                     obj["digest"], obj["description"], obj["description_text"],
                     obj.get("discussion", ""), search_text,
                     obj["inlets"], obj["outlets"], obj["arguments"],
                     obj["attributes"], obj["methods"], obj["constructors"],
                     obj["seealso"], obj["tags"], obj["output_description"]),
                )
                module_count += 1
            except Exception as e:
                skipped.append((filepath.name, str(e)))
                print(f"  WARNING: skipped {filepath.name}: {e}", file=sys.stderr)
        counts[module] = module_count

    # --- Parse userguide articles ---
    if article_files is None:
        content_dir = max_path / "Contents" / "Resources" / "C74" / "docs" / "userguide" / "content"
        article_files = []
        if content_dir.exists():
            for jf in sorted(content_dir.rglob("*.json")):
                if jf.name.startswith("_"):
                    continue
                section = derive_section(jf)
                article_files.append((jf, section))

    article_count = 0
    dump_dir = Path("article-dump") if dump_articles else None
    if dump_dir:
        dump_dir.mkdir(exist_ok=True)

    for filepath, section in article_files:
        try:
            article = parse_article_json(filepath, section=section)
            conn.execute(
                "INSERT INTO articles VALUES (?,?,?,?,?,?)",
                (article["title"], article["section"], article["description"],
                 article["headings"], article["content"], article["source_file"]),
            )
            article_count += 1
            if dump_dir:
                (dump_dir / filepath.stem).write_text(
                    f"# {article['title']}\n\n{article['content']}"
                )
        except Exception as e:
            skipped.append((filepath.name, str(e)))
            print(f"  WARNING: skipped article {filepath.name}: {e}", file=sys.stderr)

    # --- Metadata ---
    total_objects = sum(counts.values())
    conn.execute("INSERT INTO metadata VALUES (?, ?)", ("max_version", max_version))
    conn.execute("INSERT INTO metadata VALUES (?, ?)", ("build_date", str(date.today())))
    conn.execute("INSERT INTO metadata VALUES (?, ?)", ("object_count", str(total_objects)))
    conn.execute("INSERT INTO metadata VALUES (?, ?)", ("article_count", str(article_count)))
    conn.execute("INSERT INTO metadata VALUES (?, ?)", ("skipped_files", str(len(skipped))))
    conn.execute("INSERT INTO metadata VALUES (?, ?)", ("schema_version", "1"))
    conn.commit()

    # --- FTS5 ---
    create_fts(conn)
    conn.commit()
    conn.close()

    # --- Validation ---
    print(f"\nBuild complete: {db_path} ({db_path.stat().st_size / 1024:.0f} KB)")
    print(f"Objects: {total_objects}  Articles: {article_count}  Skipped: {len(skipped)}")
    for module, count in sorted(counts.items()):
        threshold = EXPECTED_COUNTS.get(module, 0)
        marker = " !!!" if threshold and count < threshold else ""
        print(f"  {module}: {count}{marker}")
    if skipped:
        print(f"\nSkipped files:")
        for name, reason in skipped:
            print(f"  {name}: {reason}")

    # Warn on low counts
    for module, threshold in EXPECTED_COUNTS.items():
        actual = counts.get(module, 0)
        if actual < threshold:
            print(
                f"  WARNING: {module} count ({actual}) below threshold ({threshold})",
                file=sys.stderr,
            )


def get_max_version(max_path: Path) -> str:
    """Read Max version from Info.plist."""
    plist_path = max_path / "Contents" / "Info.plist"
    if not plist_path.exists():
        return "unknown"
    with open(plist_path, "rb") as f:
        plist = plistlib.load(f)
    return plist.get("CFBundleShortVersionString", "unknown")


def build_lom_from_web(db_path: Path, cache_dir: Path) -> None:
    """Download the LOM reference pages and insert them. A failure leaves `lom` empty and says so."""
    from lom_fetch import fetch_lom
    from scrape_docs import parse_apiref_page
    try:
        fetched, failed = fetch_lom(cache_dir)
    except OSError as e:
        print(f"WARNING: the Live Object Model reference was not downloaded ({e}); `lom` will be empty. "
              "Rebuild with network access.", file=sys.stderr)
        return
    db = sqlite3.connect(db_path)
    db.row_factory = sqlite3.Row
    count = 0
    for cache_file in sorted(cache_dir.glob("*.json")):
        envelope = json.loads(cache_file.read_text())
        envelope["data"]["_source_url"] = envelope["url"]
        record = parse_apiref_page(envelope["data"])
        if record["class_name"] and record["category"] == "lom":
            insert_lom_class(db, record)
            count += 1
    populate_lom_fts(db)
    db.commit()
    db.close()
    print(f"[lom] {count} classes ({fetched} downloaded, {failed} failed)")
    if failed:
        print("WARNING: some LOM pages failed; rebuild to fetch them.", file=sys.stderr)


def main():
    parser = argparse.ArgumentParser(description="Build Max Knowledge Database")
    parser.add_argument(
        "--max-path", type=Path, default=Path("/Applications/Max.app"),
        help="Path to Max.app (default: /Applications/Max.app)",
    )
    parser.add_argument(
        "--output", type=Path, default=Path("max_objects.db"),
        help="Output database path (default: ./max_objects.db)",
    )
    parser.add_argument(
        "--dump-articles", action="store_true",
        help="Write extracted article text to ./article-dump/ for inspection",
    )
    parser.add_argument(
        "--include-web", action="store_true",
        help="Include docs.cycling74.com web sources (Phase 1A)",
    )
    parser.add_argument(
        "--include-help", action="store_true",
        help="Include .maxhelp patch parsing (Phase 1B)",
    )
    parser.add_argument(
        "--include-packages", action="store_true",
        help="Include package XML parsing (Phase 1C)",
    )
    parser.add_argument(
        "--all", action="store_true",
        help="Run all build phases",
    )
    parser.add_argument(
        "--scrape-first", action="store_true",
        help="Run web scraper before building (fetches new/changed pages)",
    )
    args = parser.parse_args()

    if not args.max_path.exists():
        print(f"ERROR: Max not found at {args.max_path}", file=sys.stderr)
        sys.exit(1)

    # Optionally scrape before building
    if args.scrape_first:
        from scrape_docs import scrape_all
        print("Scraping docs.cycling74.com...")
        scrape_stats = scrape_all()
        for section, count in scrape_stats.items():
            print(f"  [scrape] {section}: {count} pages")

    max_version = get_max_version(args.max_path)
    print(f"Building Max Knowledge DB from {args.max_path} (v{max_version})")

    build_db(
        db_path=args.output,
        max_path=args.max_path,
        max_version=max_version,
        dump_articles=args.dump_articles,
    )

    if args.all:
        # Run ALL migrations upfront so schema is complete before data insertion
        migrations_dir = Path(__file__).parent / "migrations"
        db = sqlite3.connect(args.output)
        db.row_factory = sqlite3.Row
        run_migrations(db, migrations_dir)
        db.close()

    # The web phase reads the scraper's cache; without the scraper (the public max9cli export) --all skips it.
    web_cache = None
    try:
        from scrape_docs import CACHE_DIR
        web_cache = CACHE_DIR if CACHE_DIR.is_dir() else None
    except ImportError:
        pass
    if args.include_web and web_cache is None:
        print("ERROR: --include-web needs scrape_docs.py and its cache (run with --scrape-first)", file=sys.stderr)
        sys.exit(1)
    if (args.include_web or args.all) and web_cache is not None:
        CACHE_DIR = web_cache
        migrations_dir = Path(__file__).parent / "migrations"
        db = sqlite3.connect(args.output)
        db.row_factory = sqlite3.Row
        if not args.all:
            run_migrations(db, migrations_dir, target_version=2)
        build_web_sources(db, CACHE_DIR)
        db.close()

    if args.all and web_cache is None:
        # Max does not install the Live Object Model reference: download its pages (needs network).
        build_lom_from_web(args.output, Path(__file__).parent / "cache" / "lom")

    if args.all:
        # JS API from the Max app itself when the web phase gave none: the code editor embeds the v8 API as
        # TypeScript declarations (jsapi_editor.py; same classes and members as the web reference, 2026-11-27).
        db = sqlite3.connect(args.output)
        db.row_factory = sqlite3.Row
        if db.execute("SELECT COUNT(*) FROM js_api_classes").fetchone()[0] == 0:
            from jsapi_editor import load as load_editor_jsapi
            recs = load_editor_jsapi(args.max_path)
            for rec in recs:
                insert_js_api_class(db, dict(rec, class_name=rec["name"]))
            populate_js_api_fts(db)
            print(f"[jsapi] {len(recs)} classes from the Max code editor's declarations")
        db.close()

    if args.include_help or args.all:
        migrations_dir = Path(__file__).parent / "migrations"
        db = sqlite3.connect(args.output)
        db.row_factory = sqlite3.Row
        if not args.all:
            run_migrations(db, migrations_dir, target_version=3)
        build_help_patches(db, args.max_path)
        db.close()

    if args.all:
        # Phase 1D: cross-reference views + unified FTS
        db = sqlite3.connect(args.output)
        db.row_factory = sqlite3.Row
        build_cross_refs(db)
        db.close()


if __name__ == "__main__":
    main()
