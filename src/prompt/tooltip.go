package prompt

import (
	"slices"
	"strings"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/config"
	"github.com/jandedobbeleer/oh-my-posh/src/shell"
	"github.com/jandedobbeleer/oh-my-posh/src/terminal"
)

// The right prompt has its own key: most shells render it in another process than the primary
// prompt, and neither may overwrite what the other one rendered.
const (
	renderedSegmentsKey      = "rendered_segments"
	renderedRightSegmentsKey = "rendered_segments_right"
)

// TooltipContextKeys are the session cache entries of the primary prompt that rendering a tooltip
// depends on. The serve daemon has to share them, as tooltips render in their own process.
var TooltipContextKeys = []string{renderedSegmentsKey, RPromptKey, RPromptLengthKey}

func (e *Engine) needsTooltipContext() bool {
	return slices.ContainsFunc(e.Config.Tooltips, func(tooltip *config.Segment) bool {
		return tooltip.HideIfSegment
	})
}

func (e *Engine) recordRenderedSegments(block *config.Block) {
	if e.renderedSegments == nil || block == nil {
		return
	}

	for _, segment := range block.Segments {
		if segment.Killed || e.segmentPending(segment) || e.segmentAbandoned(segment) {
			continue
		}

		if segment.Enabled {
			e.renderedSegments[segment.Name()] = true
		}
	}
}

// recordRenderedRPrompt also empties what a separate right prompt left behind, for when the shell
// falls back from streaming to printing both prompts at once.
func (e *Engine) recordRenderedRPrompt() {
	if e.renderedSegments == nil {
		return
	}

	e.recordRenderedSegments(e.rpromptBlock)
	cache.Session.Set(renderedRightSegmentsKey, map[string]bool{}, cache.ONEDAY)
}

func (e *Engine) cacheRenderedSegments(key string) {
	cache.Session.Set(key, e.renderedSegments, cache.ONEDAY)
	e.renderedSegments = nil
}

func (e *Engine) shouldCacheRPrompt() bool {
	return !e.Config.ToolTipsAction.IsDefault() || e.renderedSegments != nil || e.needsTooltipContext()
}

func (e *Engine) tooltipFallback() string {
	rprompt, OK := cache.Session.Get[string](RPromptKey)
	if !OK {
		return ""
	}

	rpromptLength, OK := cache.Session.Get[int](RPromptLengthKey)
	if !OK {
		return rprompt
	}

	switch e.Env.Shell() {
	case shell.PWSH:
		e.rprompt = rprompt
		e.currentLineLength = e.Env.Flags().Column

		space, ok := e.canWriteRightBlock(rpromptLength, true)
		if !ok {
			return ""
		}

		e.write(terminal.SaveCursorPosition())
		e.write(strings.Repeat(" ", space))
		e.write(rprompt)
		e.write(terminal.RestoreCursorPosition())
		return e.string()
	default:
		return rprompt
	}
}

func (e *Engine) Tooltip(tip string) string {
	tip = strings.Trim(tip, " ")
	tooltips := make([]*config.Segment, 0, 1)
	var rendered, renderedRight map[string]bool
	contextLoaded := false

	for _, tooltip := range e.Config.Tooltips {
		if !slices.Contains(tooltip.Tips, tip) {
			continue
		}

		if tooltip.HideIfSegment {
			if !contextLoaded {
				rendered, _ = cache.Session.Get[map[string]bool](renderedSegmentsKey)
				renderedRight, _ = cache.Session.Get[map[string]bool](renderedRightSegmentsKey)
				contextLoaded = true
			}
			if rendered[tooltip.Name()] || renderedRight[tooltip.Name()] {
				continue
			}
		}

		tooltip.Execute(e.Env)

		if !tooltip.Enabled {
			continue
		}

		tooltips = append(tooltips, tooltip)
	}

	if len(tooltips) == 0 {
		return e.tooltipFallback()
	}

	// little hack to reuse the current logic
	block := &config.Block{
		Alignment: config.Right,
		Segments:  tooltips,
	}

	text, length := e.writeBlockSegments(block)

	// do not print anything when we don't have any text
	if length == 0 {
		return ""
	}

	text, length = e.handleToolTipAction(text, length)

	switch e.Env.Shell() {
	case shell.PWSH:
		e.rprompt = text
		e.currentLineLength = e.Env.Flags().Column

		space, ok := e.canWriteRightBlock(length, true)
		if !ok {
			return ""
		}

		e.write(terminal.SaveCursorPosition())
		e.write(strings.Repeat(" ", space))
		e.write(text)
		e.write(terminal.RestoreCursorPosition())
		return e.string()
	default:
		return text
	}
}

func (e *Engine) handleToolTipAction(text string, length int) (string, int) {
	if e.Config.ToolTipsAction.IsDefault() {
		return text, length
	}

	rprompt, OK := cache.Session.Get[string](RPromptKey)
	if !OK {
		return text, length
	}

	rpromptLength, OK := cache.Session.Get[int](RPromptLengthKey)
	if !OK {
		return text, length
	}

	length += rpromptLength

	switch e.Config.ToolTipsAction {
	case config.Extend:
		text = rprompt + text
	case config.Prepend:
		text += rprompt
	}

	return text, length
}
