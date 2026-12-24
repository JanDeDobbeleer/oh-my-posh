package shell

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed scripts/omp.nu
var nuInit string

func (f Features) Nu() Code {
	switch f {
	case Transient:
		return `$env.TRANSIENT_PROMPT_COMMAND = {|| _omp_transient }`
	case RPrompt:
		return `$env.PROMPT_COMMAND_RIGHT = {|| _omp_get_prompt right }`
	case Upgrade:
		return "^$_omp_executable upgrade --auto"
	case Notice:
		return "^$_omp_executable notice"
	case VIMode:
		return enableVIMode
	case Streaming:
		return `if ('POSH_DISABLE_STREAMING' not-in $env) { _omp_enable_streaming }`
	case PromptMark, PoshGit, Azure, LineError, Jobs, Tooltips, FTCSMarks, CursorPositioning, Async, KeyHandlers:
		fallthrough
	default:
		return ""
	}
}

func quoteNuStr(str string) string {
	if str == "" {
		return "''"
	}

	return fmt.Sprintf(`"%s"`, strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(str))
}
