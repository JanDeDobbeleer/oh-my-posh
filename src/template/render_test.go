package template

import (
	"fmt"
	"sync"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func initTemplates() {
	env := new(mock.Environment)
	env.On("Shell").Return("foo")
	Cache = new(cache.Template)
	Init(env, nil, nil)
}

func TestNamedTemplates(t *testing.T) {
	cases := []struct {
		Case     string
		Previous string
		Template string
		Expected string
		Error    bool
	}{
		{
			Case:     "declared and invoked",
			Template: `{{ define "part" }}[{{ . }}]{{ end }}{{ template "part" .Data }}`,
			Expected: "[<<>red<>>]",
		},
		{
			Case:     "block with a default body",
			Template: `{{ block "part" .Data }}({{ . }}){{ end }}`,
			Expected: "(<<>red<>>)",
		},
		{
			Case:     "a declaration does not leak into the next template",
			Previous: `{{ define "part" }}leaked{{ end }}`,
			Template: `{{ template "part" .Data }}`,
			Error:    true,
		},
		{
			Case:     "a declaration does not replace that of another template",
			Previous: `{{ define "part" }}other{{ end }}`,
			Template: `{{ define "part" }}own{{ end }}{{ template "part" .Data }}`,
			Expected: "own",
		},
		{
			Case:     "templates cannot invoke each other by their internal name",
			Previous: "other",
			Template: `{{ template "cache" .Data }}`,
			Error:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			initTemplates()

			data := struct{ Data string }{Data: "<red>"}

			_, err := RenderTrusted(tc.Previous, data)
			require.NoError(t, err)

			got, err := RenderTrusted(tc.Template, data)
			if tc.Error {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.Expected, got)
		})
	}
}

// Segments render on their own goroutine, so different templates get parsed at the same time.
func TestConcurrentFirstRenders(t *testing.T) {
	cases := []struct {
		Render   func(template string, context any) (string, error)
		Case     string
		Expected string
	}{
		{Case: "trusted", Render: RenderTrusted, Expected: "<b>"},
		{Case: "untrusted", Render: RenderUntrusted, Expected: "<<>b<>>"},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			initTemplates()

			type data struct {
				Text   string
				Markup Markup
			}

			var wg sync.WaitGroup

			for i := range 100 {
				wg.Go(func() {
					text := fmt.Sprintf("%d {{ .Text }} {{ .Markup }}", i)
					got, err := tc.Render(text, data{Text: "<red>", Markup: RawMarkup("<b>")})

					assert.NoError(t, err)
					assert.Equal(t, fmt.Sprintf("%d <<>red<>> %s", i, tc.Expected), got)
				})
			}

			wg.Wait()
		})
	}
}
