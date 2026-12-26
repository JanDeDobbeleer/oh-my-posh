package e2e

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/e2e/harness"
	"github.com/stretchr/testify/assert"
)

func TestNuReinitializesRunningShell(t *testing.T) {
	const (
		userHook = "$env.config.hooks.pre_prompt ++= [{|| $env.USER_HOOK = 1 }]"
		probe    = `print $"pre:($env.config.hooks.pre_prompt | length) exec:($env.config.hooks.pre_execution | length)` +
			` jobs:(job list | length) transient:('TRANSIENT_PROMPT_COMMAND' in $env)"`
	)

	tests := []struct {
		name  string
		setup string
		want  string
		from  []harness.Overlay
		to    []harness.Overlay
	}{
		{name: "classic to classic", want: "pre:1 exec:0 jobs:0 transient:false"},
		{
			name: "transient to classic",
			from: []harness.Overlay{harness.Transient},
			want: "pre:1 exec:0 jobs:0 transient:false",
		},
		{
			name: "classic to transient",
			to:   []harness.Overlay{harness.Transient},
			want: "pre:1 exec:0 jobs:0 transient:true",
		},
		{
			name: "streaming to classic",
			from: []harness.Overlay{harness.Streaming},
			want: "pre:1 exec:0 jobs:0 transient:false",
		},
		{
			name: "streaming to streaming",
			from: []harness.Overlay{harness.Streaming},
			to:   []harness.Overlay{harness.Streaming},
			want: "pre:2 exec:1 jobs:2 transient:false",
		},
		{
			// the old prompt lives in the vi indicators, which nu draws after the new prompt
			name:  "vi mode to classic",
			setup: "$env.config.edit_mode = 'vi'",
			from:  []harness.Overlay{harness.ViMode},
			want:  "pre:1 exec:0 jobs:0 transient:false",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next := harness.WriteConfig(t, append(tc.to, harness.Colored)...)

			session := harness.Start(t, nuShell(t), harness.WriteConfig(t, tc.from...))
			session.WaitForPrompt()
			assert.NotContains(t, session.Raw(), "CLR")

			if tc.setup != "" {
				session.SendLine(tc.setup)
			}

			// a hook of the user has to survive
			session.SendLine(userHook)
			session.SendLine(fmt.Sprintf("$env.config.hooks.pre_prompt ++= [(^'%s' init nu --eval --config '%s')]", harness.Binary(t), next))
			session.WaitFor(regexp.MustCompile(`E2E:0>CLR`))

			session.SendLine(probe)
			// nu's own vi insert indicator is ": " before 0.118 and "> " since
			session.WaitFor(regexp.MustCompile(regexp.QuoteMeta(tc.want) + `\s+E2E:0>CLR[\s:>]*$`))
			assert.NotContains(t, session.Raw(), "Error:")

			session.ExpectExit()
		})
	}
}
