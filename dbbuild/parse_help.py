"""Parser for .maxhelp files — extracts tabs, comments, examples, connections."""

import json
import sqlite3
from pathlib import Path

from maxpat_parser import load_maxpat, walk_objects, walk_connections, resolve_class


def parse_help_file(filepath: Path) -> dict:
    """Parse a .maxhelp file into structured data.

    Returns dict with object_name, source_file, and tabs list. Each tab has
    name, comments, examples, and connections.
    """
    data = load_maxpat(filepath)
    patcher = data.get("patcher", {})

    # Object name from filename (strip .maxhelp extension)
    object_name = filepath.stem

    # Find tab subpatchers (marked with showontab)
    tabs = []
    tab_index = 0
    for box_wrapper in patcher.get("boxes", []):
        box = box_wrapper.get("box", {})
        if "patcher" not in box:
            continue
        sub_patcher = box["patcher"]
        if not sub_patcher.get("showontab"):
            continue

        text = box.get("text", "")
        tab_name = text[2:] if text.startswith("p ") else text

        tab_data = _extract_tab_content(sub_patcher, tab_name, tab_index)
        tabs.append(tab_data)
        tab_index += 1

    # Fallback: if no tabs found, treat root patcher as single tab
    if not tabs:
        tab_data = _extract_tab_content(patcher, "main", 0)
        tabs.append(tab_data)

    return {
        "object_name": object_name,
        "source_file": filepath.name,
        "tabs": tabs,
    }


def _extract_tab_content(patcher: dict, tab_name: str, tab_index: int) -> dict:
    """Extract comments, examples, and connections from a patcher."""
    comments = []
    examples = []

    # Build id -> class map for connection resolution
    id_to_class = {}
    for _, obj in walk_objects(patcher, recursive=False):
        obj_id = obj.get("id")
        if obj_id:
            id_to_class[obj_id] = resolve_class(obj)

    for _, obj in walk_objects(patcher, recursive=False):
        mc = obj.get("maxclass", "")
        if mc == "comment":
            comments.append({
                "text": obj.get("text", ""),
                "is_bubble": 1 if obj.get("bubble") else 0,
                "x": obj.get("patching_rect", [0])[0],
                "y": obj.get("patching_rect", [0, 0])[1],
            })
        elif mc not in ("panel", "jsui", "patchline", "bpatcher"):
            examples.append({
                "object_class": resolve_class(obj),
                "object_text": obj.get("text", ""),
                "attributes": json.dumps({}),
                "x": obj.get("patching_rect", [0])[0],
                "y": obj.get("patching_rect", [0, 0])[1],
            })

    connections = []
    for src_id, src_out, dst_id, dst_in in walk_connections(patcher):
        src_cls = id_to_class.get(src_id, "unknown")
        dst_cls = id_to_class.get(dst_id, "unknown")
        connections.append({
            "src_class": src_cls,
            "src_outlet": src_out,
            "dst_class": dst_cls,
            "dst_inlet": dst_in,
        })

    return {
        "name": tab_name,
        "index": tab_index,
        "comments": comments,
        "examples": examples,
        "connections": connections,
    }


def insert_help_data(db: sqlite3.Connection, data: dict) -> None:
    """Insert parsed help file data into the database."""
    object_name = data["object_name"]
    source_file = data["source_file"]

    for tab in data["tabs"]:
        cursor = db.execute(
            "INSERT OR REPLACE INTO help_patches (object_name, tab_name, tab_index, source_file) VALUES (?, ?, ?, ?)",
            (object_name, tab["name"], tab.get("index"), source_file),
        )
        patch_id = cursor.lastrowid

        for comment in tab["comments"]:
            db.execute(
                "INSERT INTO help_comments (help_patch_id, text, is_bubble, x, y) VALUES (?, ?, ?, ?, ?)",
                (patch_id, comment["text"], comment["is_bubble"], comment["x"], comment["y"]),
            )

        for example in tab["examples"]:
            db.execute(
                "INSERT INTO help_examples (help_patch_id, object_class, object_text, attributes, x, y) VALUES (?, ?, ?, ?, ?, ?)",
                (patch_id, example["object_class"], example["object_text"], example["attributes"], example["x"], example["y"]),
            )

        for conn in tab["connections"]:
            db.execute(
                "INSERT INTO help_connections (help_patch_id, src_class, src_outlet, dst_class, dst_inlet) VALUES (?, ?, ?, ?, ?)",
                (patch_id, conn["src_class"], conn["src_outlet"], conn["dst_class"], conn["dst_inlet"]),
            )

        # Populate FTS — one row per tab with all comment text concatenated
        all_comment_text = " ".join(c["text"] for c in tab["comments"])
        if all_comment_text.strip():
            db.execute(
                "INSERT INTO help_fts (object_name, tab_name, comment_text) VALUES (?, ?, ?)",
                (object_name, tab["name"], all_comment_text),
            )

    db.commit()
