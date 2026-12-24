package template

import (
	"bytes"
	"errors"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"text/template/parse"
	"unicode"
	"unicode/utf8"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/generics"
	"github.com/jandedobbeleer/oh-my-posh/src/log"
)

type Data any

type context struct {
	Data
	Getenv func(string) string
	cache.Template
}

func (c *context) init(t *Text) {
	c.Data = t.context
	c.Template = *Cache

	if t.trusted {
		c.Getenv = env.Getenv
		return
	}

	// Untrusted templates never get real env values: .Env.NAME is rewritten by
	// patchTemplate into (call .Getenv "NAME"), but a raw {{ call .Getenv "NAME" }}
	// bypasses that rewrite entirely, so the binding itself must be the boundary.
	c.Getenv = func(string) string { return "" }
}

var (
	renderPool *generics.Pool[*renderer]
)

// renderer holds only per-render mutable state: an output buffer and a context.
// The parsed template is now looked up from the shared parsedTemplates cache.
type renderer struct {
	context *context
	buffer  bytes.Buffer
}

func (t *renderer) release() {
	t.buffer.Reset()
	t.context.Data = nil
	renderPool.Put(t)
}

// Encodes the raw (unpatched) template text, the trust level (parsed
// templates are bound to a func map at Parse time, so a trusted and a
// restricted render of identical text must never share a cache entry), and,
// when context is non-nil, the reflect.Type of the context so that two
// different struct types whose patchTemplate output would differ (via
// hasField) get separate cache entries. For map[string]any contexts the key
// also includes the sorted exported key names, since patchTemplate output
// depends on which keys are present.
func templateCacheKey(rawText string, trusted bool, ctx any) string {
	key := rawText + "\x00" + strconv.FormatBool(trusted)

	if ctx == nil {
		return key
	}

	t := reflect.TypeOf(ctx)
	if t.Kind() == reflect.Map {
		if m, ok := ctx.(map[string]any); ok {
			keys := make([]string, 0, len(m))
			for k := range m {
				if r, _ := utf8.DecodeRuneInString(k); unicode.IsUpper(r) {
					keys = append(keys, k)
				}
			}
			sort.Strings(keys)
			return key + "\x00" + t.String() + "\x00" + strings.Join(keys, "\x01")
		}
	}

	return key + "\x00" + t.String()
}

// The first call for a given key parses and stores it; subsequent calls
// return the cached value. Concurrent first-renders of the same template
// may both parse, but LoadOrStore ensures only one result is shared.
func parsedTemplate(text *Text) (*template.Template, error) {
	// Key on the raw, unpatched template text plus the trust level and context
	// type so that cache hits can skip patchTemplate entirely: patching is only
	// needed the first time a given (raw template, trust level, context type)
	// combination is seen.
	key := templateCacheKey(text.template, text.trusted, text.context)

	if cached, ok := parsedTemplates.Load(key); ok {
		return cached.(*template.Template), nil
	}

	// Cache miss: patch the raw template into its executable form.
	text.patchTemplate()

	tmpl, err := parseTemplate(text)
	if err != nil {
		return nil, err
	}

	// Store; if another goroutine already stored an equivalent template, use theirs.
	actual, _ := parsedTemplates.LoadOrStore(key, tmpl)
	return actual.(*template.Template), nil
}

var (
	trustedBase    = sync.OnceValue(func() *template.Template { return newBaseTemplate(true) })
	restrictedBase = sync.OnceValue(func() *template.Template { return newBaseTemplate(false) })
)

// missingkey=zero makes a missing map key a typed nil, which escapeActionValue
// renders as <no value> instead of failing on an invalid reflect.Value. The
// visible output matches the default option.
func newBaseTemplate(trusted bool) *template.Template {
	return template.New("cache").Funcs(funcMap(trusted)).Option("missingkey=zero")
}

// parseTemplate shares one base per trust level, because registering the func
// map costs far more than parsing a template. Templates created from the same
// base also share their named templates, so a text that declares or invokes one
// needs a base of its own.
func parseTemplate(text *Text) (*template.Template, error) {
	if mayUseNamedTemplates(text.template) {
		tmpl, err := newBaseTemplate(text.trusted).Parse(text.template)
		if err != nil {
			return nil, err
		}

		escapePrintActions(tmpl.Templates()...)

		return tmpl, nil
	}

	base := restrictedBase
	if text.trusted {
		base = trustedBase
	}

	tmpl, err := base().New("cache").Parse(text.template)
	if err != nil {
		return nil, err
	}

	escapePrintActions(tmpl)

	return tmpl, nil
}

// A match outside an action only costs the text its own base.
func mayUseNamedTemplates(text string) bool {
	return strings.Contains(text, "define") || strings.Contains(text, "block") || strings.Contains(text, "template")
}

// escapePrintActions appends escapeActionValue to every print action's
// pipeline, so interpolated values get their chevrons neutralized (unless the
// value is Markup) while literal template text keeps its anchors. This is the
// boundary between user-authored markup and attacker-influenceable data
// (branch names, manifest fields, folder names): without it both land in the
// writer as indistinguishable text and data can forge anchors.
func escapePrintActions(templates ...*template.Template) {
	for _, t := range templates {
		if t.Tree == nil {
			continue
		}

		escapeListActions(t.Tree, t.Root)
	}
}

func escapeListActions(tree *parse.Tree, list *parse.ListNode) {
	if list == nil {
		return
	}

	for _, node := range list.Nodes {
		switch n := node.(type) {
		case *parse.ActionNode:
			escapePipe(tree, n.Pipe)
		case *parse.IfNode:
			escapeBranchActions(tree, &n.BranchNode)
		case *parse.RangeNode:
			escapeBranchActions(tree, &n.BranchNode)
		case *parse.WithNode:
			escapeBranchActions(tree, &n.BranchNode)
		}
	}
}

func escapeBranchActions(tree *parse.Tree, branch *parse.BranchNode) {
	escapeListActions(tree, branch.List)
	escapeListActions(tree, branch.ElseList)
}

func escapePipe(tree *parse.Tree, pipe *parse.PipeNode) {
	// assignments and declarations produce no output
	if pipe == nil || len(pipe.Decl) != 0 || len(pipe.Cmds) == 0 {
		return
	}

	pos := pipe.Cmds[len(pipe.Cmds)-1].Position()
	ident := parse.NewIdentifier(escapeFuncName).SetTree(tree).SetPos(pos)
	cmd := &parse.CommandNode{
		NodeType: parse.NodeCommand,
		Pos:      pos,
		Args:     []parse.Node{ident},
	}
	pipe.Cmds = append(pipe.Cmds, cmd)
}

func (t *renderer) execute(text *Text) (string, error) {
	tmpl, err := parsedTemplate(text)
	if err != nil {
		log.Error(err)
		return "", errors.New(InvalidTemplate)
	}

	t.context.init(text)

	err = tmpl.Execute(&t.buffer, t.context)
	if err != nil {
		log.Error(err)
		return "", errors.New(IncorrectTemplate)
	}

	output := t.buffer.String()

	// issue with missingkey=zero ignored for map[string]any
	// https://github.com/golang/go/issues/24963
	output = strings.ReplaceAll(output, noValue, "")

	return output, nil
}
