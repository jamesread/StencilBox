package generator

import (
	"text/template"
	"text/template/parse"
)

// Missing keys in data files render as empty text, not as text/template's "<no value>".
//
// text/template prints a missing value as "<no value>", and the html, js and urlquery builtins
// escape that text, so a template had to wrap every optional field in {{ with }}. Nothing can be
// hooked into the printing itself, so after parsing, every action that prints (one that does not
// set a variable) gets blankMissingFunc appended to its pipeline: {{ .sub }} runs as
// {{ .sub | blankMissingFunc }}. That turns a missing or null value into "" and passes anything
// else through unchanged. The data is never rewritten, so a data file that holds "<no value>"
// still prints it.
//
// Templates run with missingkey=default, so {{ .a.b.c }} with no "a" is missing instead of
// failing with "nil pointer evaluating interface {}.b", and eq with a missing key is false.

const blankMissingFunc = "stencilboxBlankMissing"

func blankMissingFuncs() template.FuncMap {
	return template.FuncMap{
		blankMissingFunc: blankMissing,
		"html":           blankMissingEscaper(template.HTMLEscaper),
		"js":             blankMissingEscaper(template.JSEscaper),
		"urlquery":       blankMissingEscaper(template.URLQueryEscaper),
	}
}

// blankMissingEscaper wraps one of the escaping builtins so that a missing argument is escaped
// as "" and not as "<no value>".
func blankMissingEscaper(escape func(args ...any) string) func(args ...any) string {
	return func(args ...any) string {
		return escape(blankMissingArgs(args)...)
	}
}

// blankMissing receives nil for a missing key (text/template passes an invalid value to an any
// parameter as nil).
func blankMissing(v any) any {
	if v == nil {
		return ""
	}
	return v
}

func blankMissingArgs(args []any) []any {
	out := make([]any, len(args))
	for i, arg := range args {
		out[i] = blankMissing(arg)
	}
	return out
}

// parseTemplateFiles parses a template file the way a build does.
func parseTemplateFiles(outputDir, path string) (*template.Template, error) {
	tmpl, err := getNewTemplater(outputDir).ParseFiles(path)
	return blankMissingActions(tmpl, err)
}

// parseTemplateText parses template text the way a build parses a template file.
func parseTemplateText(outputDir, text string) (*template.Template, error) {
	tmpl, err := getNewTemplater(outputDir).Parse(text)
	return blankMissingActions(tmpl, err)
}

func blankMissingActions(tmpl *template.Template, err error) (*template.Template, error) {
	if err != nil {
		return nil, err
	}
	for _, t := range tmpl.Templates() {
		if t.Tree != nil {
			blankMissingNode(t.Tree, t.Root)
		}
	}
	return tmpl, nil
}

func blankMissingNode(tree *parse.Tree, node parse.Node) {
	switch n := node.(type) {
	case *parse.ListNode:
		blankMissingList(tree, n)
	case *parse.ActionNode:
		blankMissingAction(tree, n)
	default:
		blankMissingBranch(tree, branchOf(node))
	}
}

func branchOf(node parse.Node) *parse.BranchNode {
	switch n := node.(type) {
	case *parse.IfNode:
		return &n.BranchNode
	case *parse.RangeNode:
		return &n.BranchNode
	case *parse.WithNode:
		return &n.BranchNode
	}
	return nil
}

func blankMissingBranch(tree *parse.Tree, branch *parse.BranchNode) {
	if branch != nil {
		blankMissingList(tree, branch.List)
		blankMissingList(tree, branch.ElseList)
	}
}

func blankMissingList(tree *parse.Tree, list *parse.ListNode) {
	if list == nil {
		return
	}
	for _, node := range list.Nodes {
		blankMissingNode(tree, node)
	}
}

// blankMissingAction appends blankMissingFunc to an action that prints its value.
func blankMissingAction(tree *parse.Tree, action *parse.ActionNode) {
	if len(action.Pipe.Decl) > 0 {
		return
	}
	ident := parse.NewIdentifier(blankMissingFunc).SetTree(tree).SetPos(action.Pos)
	action.Pipe.Cmds = append(action.Pipe.Cmds, &parse.CommandNode{
		NodeType: parse.NodeCommand,
		Pos:      action.Pos,
		Args:     []parse.Node{ident},
	})
}
