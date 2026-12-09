"""Shared parser for .maxpat, .maxhelp, .amxd, .gendsp JSON files."""

import json
from pathlib import Path


def load_maxpat(filepath: Path) -> dict:
    """Load a maxpat-format JSON file. Handles .amxd binary trailer and double-brace."""
    text = filepath.read_text(encoding="utf-8", errors="ignore")
    decoder = json.JSONDecoder()
    idx = 0
    while idx < len(text):
        try:
            next_brace = text.index("{", idx)
            result, _ = decoder.raw_decode(text, next_brace)
            return result
        except (json.JSONDecodeError, ValueError):
            idx = next_brace + 1
    raise ValueError(f"No valid JSON found in {filepath}")


def walk_objects(patcher: dict, path: str = "", recursive: bool = True):
    """Yield (path, box_dict) for every object in a patcher hierarchy.

    path is slash-separated: "" for root, "basic" for first-level subpatcher, etc.
    """
    for box_wrapper in patcher.get("boxes", []):
        box = box_wrapper.get("box", {})
        maxclass = box.get("maxclass", "")
        if maxclass == "patchline":
            continue
        yield (path, box)

        # Recurse into embedded subpatchers
        if recursive and "patcher" in box:
            text = box.get("text", "")
            if text.startswith("p "):
                sub_name = text[2:]
            else:
                sub_name = box.get("varname", "sub")
            sub_path = f"{path}/{sub_name}" if path else sub_name
            yield from walk_objects(box["patcher"], sub_path, recursive)


def walk_connections(patcher: dict):
    """Yield (source_id, source_outlet, dest_id, dest_inlet) for each patchline."""
    for line_wrapper in patcher.get("lines", []):
        line = line_wrapper.get("patchline", {})
        src = line.get("source", [])
        dst = line.get("destination", [])
        if len(src) >= 2 and len(dst) >= 2:
            yield (src[0], src[1], dst[0], dst[1])


def resolve_class(box: dict) -> str:
    """Resolve the actual class of an object from its box dict.

    For 'newobj', the class is the first word of the 'text' property.
    For UI objects, maxclass IS the class.
    """
    maxclass = box.get("maxclass", "")
    if maxclass == "newobj":
        text = box.get("text", "")
        return text.split()[0] if text else "newobj"
    return maxclass


# ---------------------------------------------------------------------------
# Constants for extraction helpers
# ---------------------------------------------------------------------------

LIVE_PARAM_CLASSES = {"live.dial", "live.slider", "live.numbox", "live.menu",
                      "live.toggle", "live.button", "live.tab", "live.text",
                      "live.gain~"}

SEND_CLASSES = {"send", "send~", "s", "s~"}
RECEIVE_CLASSES = {"receive", "receive~", "r", "r~"}


# ---------------------------------------------------------------------------
# Extraction functions
# ---------------------------------------------------------------------------

def _unwrap(val):
    """Unwrap single-element lists (Max stores some param values as [x])."""
    if isinstance(val, list) and len(val) == 1:
        return val[0]
    return val


def extract_parameters(box: dict) -> dict | None:
    """Extract Live parameter config from saved_attribute_attributes.valueof.

    Returns dict with param_longname, param_shortname, param_type, param_min,
    param_max, param_default, param_exponent, param_steps, param_unitstyle,
    param_enum. Returns None for non-live.* objects or objects without params.
    """
    if box.get("maxclass") not in LIVE_PARAM_CLASSES:
        return None
    saved = box.get("saved_attribute_attributes", {})
    valueof = saved.get("valueof", {})
    if not valueof:
        return None
    return {
        "param_longname": _unwrap(valueof.get("parameter_longname", "")),
        "param_shortname": _unwrap(valueof.get("parameter_shortname", "")),
        "param_type": _unwrap(valueof.get("parameter_type", 0)),
        "param_min": _unwrap(valueof.get("parameter_mmin")),
        "param_max": _unwrap(valueof.get("parameter_mmax")),
        "param_default": _unwrap(valueof.get("parameter_initial")),
        "param_exponent": _unwrap(valueof.get("parameter_exponent")),
        "param_steps": _unwrap(valueof.get("parameter_steps")),
        "param_unitstyle": _unwrap(valueof.get("parameter_unitstyle")),
        "param_enum": json.dumps(valueof.get("parameter_enum", [])),
    }


def extract_code(box: dict) -> dict | None:
    """Extract GenExpr or JS code from codebox/jsui objects.

    Returns dict with code_type, code_subtype, code_text, line_count, source_file.
    Returns None for objects without code.
    """
    mc = box.get("maxclass", "")

    if mc in ("codebox", "codebox~") and box.get("code"):
        subtype = "codebox_tilde" if mc == "codebox~" else "codebox"
        return {
            "code_type": "genexpr",
            "code_subtype": subtype,
            "code_text": box["code"],
            "line_count": box["code"].count("\n") + 1,
            "source_file": None,
        }
    # v8.codebox — JavaScript embedded in code property
    elif mc == "v8.codebox" and box.get("code"):
        return {
            "code_type": "javascript",
            "code_subtype": "v8.codebox",
            "code_text": box["code"],
            "line_count": box["code"].count("\n") + 1,
            "source_file": None,
        }
    elif mc in ("jsui", "v8ui", "js"):
        text = box.get("text", "")
        parts = text.split()
        filename = None
        for part in parts:
            if part.endswith(".js"):
                filename = part
                break
        if filename:
            return {
                "code_type": "javascript",
                "code_subtype": mc,
                "code_text": f"// External: {filename}",
                "line_count": 0,
                "source_file": filename,
            }
    return None


def extract_send_receive(box: dict) -> dict | None:
    """Detect send/receive objects and extract channel names.

    Returns dict with direction ('send'/'receive') and channel_name.
    Returns None for non-send/receive objects.
    """
    cls = resolve_class(box)
    text = box.get("text", "")
    parts = text.split() if text else []

    if cls in SEND_CLASSES and len(parts) >= 2:
        return {"direction": "send", "channel_name": parts[1]}
    elif cls in RECEIVE_CLASSES and len(parts) >= 2:
        return {"direction": "receive", "channel_name": parts[1]}
    return None
