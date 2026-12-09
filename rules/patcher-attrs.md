# max9cli rules: Patcher attributes, their enums, Max for Live attributes

Read before setting attributes of the top-level patcher or a subpatcher. Core rules: `../RULES.md`. Moved from the single RULES.md on 2026-11-10.

### Patcher attributes

**Top-level patcher** (current patcher) has ~74 attributes. Use `patch` subcommands:

```bash
max9cli patch attr-names                        # list all 74 attribute names
max9cli patch get-attr openinpresentation        # read a value
max9cli patch set-attr openinpresentation 1      # set a value
max9cli patch set-attr title "My Device"
max9cli patch set-attr gridsize "10 10"
```

**Subpatchers** (`p`, `cs`) — use `sa` on the subpatcher varname:

```bash
# Metadata
max9cli sa sub1 description "My synth voice"
max9cli sa sub1 title "Synth Voice"
max9cli sa sub1 tags "synth audio"

# Colors (all RGBA 0.0-1.0)
max9cli sa sub1 bgcolor 0.1 0.1 0.2 1.0
max9cli sa sub1 locked_bgcolor 0.15 0.15 0.25 1.0
max9cli sa sub1 editing_bgcolor 0.2 0.2 0.3 1.0
max9cli sa sub1 patchlinecolor 0.5 0.5 0.8 1.0
max9cli sa sub1 selectioncolor 1.0 0.5 0.0 1.0
max9cli sa sub1 textcolor 0.8 0.8 0.8 1.0
max9cli sa sub1 textcolor_inverse 0.9 0.9 0.9 1.0

# Syntax coloring
max9cli sa sub1 syntax_objectcolor 0.2 0.6 1.0 1.0
max9cli sa sub1 syntax_attributecolor 0.8 0.4 0.2 1.0

# Font
max9cli sa sub1 fontname "Ableton Sans Medium"
max9cli sa sub1 fontsize 11
max9cli sa sub1 fontface 1                         # 0=regular, 1=bold, 2=italic, 3=bold italic

# Grid/snap
max9cli sa sub1 gridsize 10 10
max9cli sa sub1 gridonopen 1
max9cli sa sub1 gridsnaponopen 1
max9cli sa sub1 objectsnaponopen 1
max9cli sa sub1 integercoordinates 1

# Display
max9cli sa sub1 openinpresentation 1
max9cli sa sub1 toolbarvisible 0
max9cli sa sub1 tallnewobj 1

# Audio
max9cli sa sub1 isolateaudio 1
```

**Patcher attribute enum values:**

| Attribute | Values |
|-----------|--------|
| fontface | 0=regular, 1=bold, 2=italic, 3=bold italic |
| fontsize | 8, 9, 10, 11, 12, 13, 14, 16, 18, 20, 24, 30, 36, 48, 64, 72 |
| cluebar | 0=Current Preference, 1=Yes, 2=No |
| toolbar pinning | 0=last saved, 1=pin, 2=unpin |
| textjustification | 0=left, 1=center, 2=right |
| taborientation | 0=top, 1=left |
| showontab | 0=none, 1=parent, 2=top-level |
| openrectmode | 0=Window, 1=bpatcher |
| platform_compatibility | 0=All, 1=Mac Only, 2=Windows Only |
| subpatcher_template | 26 built-in templates (use `doc patcher --full` to see list) |

**M4L-specific attributes** (top-level patcher only, not subpatchers):

| Attribute | Type | Purpose |
|-----------|------|---------|
| is_mpe | int | Patch supports MPE |
| latency | int | Defined latency in samples |
| minimum_live_version | symbol | e.g., "11.0" |
| minimum_max_version | symbol | e.g., "9.0" |
| platform_compatibility | int | 0=All, 1=Mac, 2=Windows |
| external_mpe_tuning_enabled | int | Tuning via MPE |
