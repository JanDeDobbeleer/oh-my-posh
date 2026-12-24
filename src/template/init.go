package template

import (
	"sync"

	"github.com/jandedobbeleer/oh-my-posh/src/generics"
	"github.com/jandedobbeleer/oh-my-posh/src/maps"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
)

const (
	InvalidTemplate   = "invalid template text"
	IncorrectTemplate = "unable to create text based on template"

	globalRef = ".$"

	elvish = "elvish"
	xonsh  = "xonsh"
)

var (
	shell       string
	env         runtime.Environment
	knownFields sync.Map // keyed by reflect.Type → fieldSet (immutable once stored)
	textPool    *generics.Pool[*Text]

	// Keyed by templateKey. Execute on a cached template is concurrency-safe;
	// we never re-Parse it.
	parsedTemplates sync.Map
)

// parsedTemplatesLimit is far more than a config needs. It bounds a long-lived
// process (serve), as template text can be composed from runtime data, such as
// folder names.
const parsedTemplatesLimit = 512

func Init(environment runtime.Environment, vars maps.Simple[any], aliases *maps.Config) {
	env = environment
	shell = env.Shell()

	limitParsedTemplates()

	renderPool = generics.NewPool(func() *renderer {
		return &renderer{
			context: &context{},
		}
	})

	textPool = generics.NewPool(func() *Text {
		return &Text{}
	})

	if Cache != nil && !refreshCache {
		return
	}

	refreshCache = false
	loadCache(vars, aliases)
}

// limitParsedTemplates empties the cache rather than trimming it, as a parsed template only depends
// on its key and gets parsed again when needed. Clear, not a struct reassignment: the serve daemon
// calls Init once per prompt while segment goroutines abandoned by the previous cycle may still be
// mid-Load on the map, and overwriting a live sync.Map is a data race that can end in a fatal
// runtime throw.
func limitParsedTemplates() {
	count := 0
	for range parsedTemplates.Range {
		count++
	}

	if count > parsedTemplatesLimit {
		parsedTemplates.Clear()
	}
}

var refreshCache bool

// One-shot commands never need this - the cache is per-process by design
// (and tests rely on injecting a canned Cache before Init). The serve daemon
// does: its process outlives many prompts, and a surviving Cache pins
// per-prompt context (PWD, Folder, Code, Jobs, ...) to the values of the
// first render. The rebuild is deferred to Init (not done here) so Cache is
// never nil or partially built under a template render from an abandoned
// cycle's segment goroutine.
func ResetCache() {
	refreshCache = true
}
