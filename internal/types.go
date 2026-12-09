package internal

// ObjectResult from object lookup
type ObjectResult struct {
	Name             string `json:"name"`
	Module           string `json:"module"`
	Category         string `json:"category"`
	Digest           string `json:"digest"`
	DescriptionText  string `json:"description_text"`
	Inlets           string `json:"inlets"`
	Outlets          string `json:"outlets"`
	Arguments        string `json:"arguments"`
	Attributes       string `json:"attributes"`
	Methods          string `json:"methods"`
	SeeAlso          string `json:"seealso"`
	OutputDesc       string `json:"output_description"`
	WebDescription   string `json:"web_description"`
	WebOutputDesc    string `json:"web_output_description"`
	WebURL           string `json:"web_url"`
	HelpTabCount     int    `json:"help_tab_count"`
	HelpCommentCount int    `json:"help_comment_count"`
	TutorialMentions string `json:"tutorial_mentions"`
}

// SearchResult from unified or scoped FTS
type SearchResult struct {
	SourceType string `json:"source_type"`
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Content    string `json:"content"`
}

// SearchResponse wraps results with total count
type SearchResponse struct {
	Results []SearchResult `json:"results"`
	Total   int            `json:"total"`
	Limit   int            `json:"limit"`
}

// HelpTab from help_patches
type HelpTab struct {
	TabName      string `json:"tab_name"`
	TabIndex     int    `json:"tab_index"`
	Digest       string `json:"digest"`
	CommentCount int    `json:"comment_count"`
}

// HelpComment from help_comments
type HelpComment struct {
	Tab      string `json:"tab,omitempty"` // set when comments of several tabs are listed together
	Text     string `json:"text"`
	IsBubble bool   `json:"is_bubble"`
}

// HelpResult for help command
type HelpResult struct {
	ObjectName string        `json:"object_name"`
	Tabs       []HelpTab     `json:"tabs"`
	Comments   []HelpComment `json:"comments"`
}

// GuideResult for articles/tutorials
type GuideResult struct {
	Type        string `json:"type"`
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Series      string `json:"series"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

// JSAPIClass from js_api_classes
type JSAPIClass struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	ParentClass string           `json:"parent_class"`
	Category    string           `json:"category"`
	Methods     []JSAPIMethod    `json:"methods"`
	Properties  []JSAPIProperty  `json:"properties"`
}

type JSAPIMethod struct {
	Name        string `json:"name"`
	Signature   string `json:"signature"`
	Description string `json:"description"`
	ReturnType  string `json:"return_type"`
	Parameters  string `json:"parameters"`
}

type JSAPIProperty struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Access      string `json:"access"`
	Description string `json:"description"`
}

// JSAPIListItem for jsapi list
type JSAPIListItem struct {
	Name          string `json:"name"`
	MethodCount   int    `json:"method_count"`
	PropertyCount int    `json:"property_count"`
}

// LOMClass from lom_classes
type LOMClass struct {
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	CanonicalPath string        `json:"canonical_path"`
	ParentClass   string        `json:"parent_class"`
	Properties    []LOMProperty `json:"properties"`
	Functions     []LOMFunction `json:"functions"`
}

type LOMProperty struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Access      string `json:"access"`
	Description string `json:"description"`
}

type LOMFunction struct {
	Name        string `json:"name"`
	Signature   string `json:"signature"`
	Description string `json:"description"`
}

// LOMTreeNode for lom tree
type LOMTreeNode struct {
	ClassName string        `json:"class_name"`
	Children  []LOMTreeNode `json:"children"`
}

// UnitStyleLabels translates integer unit styles to readable labels
var UnitStyleLabels = map[int]string{
	0: "int",
	1: "float",
	2: "time",
	3: "Hz",
	4: "dB",
	5: "%",
	6: "pan",
	7: "semitones",
	8: "midi",
	9: "custom",
}
