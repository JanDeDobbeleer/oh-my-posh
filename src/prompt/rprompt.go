package prompt

import (
	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/config"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/shell"
)

const (
	RPromptKey       = "rprompt"
	RPromptLengthKey = "rprompt_length"
)

func (e *Engine) RPrompt() string {
	e.renderedSegments = nil
	if e.needsTooltipContext() {
		e.renderedSegments = make(map[string]bool)
		defer e.cacheRenderedSegments(renderedRightSegmentsKey)
	}
	var rprompt *config.Block

	for _, block := range e.Config.Blocks {
		if block.Type != config.RPrompt {
			continue
		}

		rprompt = block
		break
	}

	if rprompt == nil {
		return ""
	}

	text, length := e.writeBlockSegments(rprompt)

	// do not print anything when we don't have any text
	if length == 0 {
		return ""
	}

	e.rpromptLength = length
	e.recordRenderedSegments(rprompt)

	if e.Env.Shell() == shell.ELVISH && e.Env.GOOS() != runtime.WINDOWS {
		// Workaround to align with a right-aligned block on non-Windows systems.
		text += " "
	}

	if e.shouldCacheRPrompt() {
		cache.Session.Set(RPromptKey, text, cache.INFINITE)
		cache.Session.Set(RPromptLengthKey, e.rpromptLength, cache.INFINITE)
	}

	return text
}
