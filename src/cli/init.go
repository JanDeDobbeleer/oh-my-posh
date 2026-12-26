package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/cli/dsc"
	"github.com/jandedobbeleer/oh-my-posh/src/cmdflag"
	"github.com/jandedobbeleer/oh-my-posh/src/cmdtree"
	"github.com/jandedobbeleer/oh-my-posh/src/config"
	"github.com/jandedobbeleer/oh-my-posh/src/log"
	"github.com/jandedobbeleer/oh-my-posh/src/prompt"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/path"
	"github.com/jandedobbeleer/oh-my-posh/src/shell"
	"github.com/jandedobbeleer/oh-my-posh/src/template"
)

var (
	printOutput bool
	strict      bool
	debug       bool

	supportedShells = []string{
		"bash",
		"zsh",
		"fish",
		"powershell",
		"pwsh",
		"cmd",
		"nu",
		"elvish",
		"xonsh",
		"yash",
	}

	initCmd = createInitCmd()
)

func init() {
	RootCmd.AddCommand(initCmd)
}

func createInitCmd() *cmdtree.Command {
	initCmd := &cmdtree.Command{
		Use:   "init [bash|zsh|fish|powershell|pwsh|cmd|nu|elvish|xonsh|yash]",
		Short: "Initialize your shell and config",
		Long: `Initialize your shell and config.

See the documentation to initialize your shell: https://ohmyposh.dev/docs/installation/shell.`,
		ValidArgs: supportedShells,
		Args:      NoArgsOrOneValidArg,
		Run: func(cmd *cmdtree.Command, args []string) {
			if len(args) == 0 {
				_ = cmd.Help()
				return
			}

			runInit(args[0], getInitCommand(cmd, args))
		},
	}

	initCmd.Flags().BoolVarP(&printOutput, "print", "p", false, "print the init script")
	initCmd.Flags().BoolVarP(&strict, "strict", "s", false, "resolve the executable through PATH")
	initCmd.Flags().BoolVar(&debug, "debug", false, "enable/disable debug mode")
	initCmd.Flags().BoolVar(&eval, "eval", false, "output the full init script for eval")

	_ = initCmd.MarkPersistentFlagRequired("config")

	return initCmd
}

func runInit(sh, command string) {
	if os.Getenv("CURSOR_AGENT") == "1" {
		log.Errorf("oh-my-posh init is disabled when running inside Cursor agent mode")
		return
	}

	if debug {
		log.Enable(plain)
	}

	if sh == "powershell" {
		sh = shell.PWSH
	}

	initCache(sh)

	cfg := config.Load(configFlag)

	flags := &runtime.Flags{
		Shell:      sh,
		ConfigPath: cfg.Source,
		ConfigHash: cfg.Hash(),
		Strict:     strict,
		Debug:      debug,
		Init:       true,
		Eval:       eval,
		Plain:      plain,
	}

	env := &runtime.Terminal{}
	env.Init(flags)

	template.Init(env, cfg.Var, cfg.Maps)

	defer func() {
		cfg.Store()
		template.SaveCache()
		if err := cache.Clear(false, shell.InitScriptName(env.Flags())); err != nil {
			log.Error(err)
		}
		cache.Close()
	}()

	feats := cfg.Features(env)

	secondary := initSecondaryPrompt(cfg, env)

	var output string

	switch {
	case debug:
		output = shell.Debug(env, feats, secondary, &startTime)
	case printOutput:
		output = shell.Script(env, feats, secondary)
	default:
		output = shell.Init(env, feats, secondary)
	}

	dsc.RecordInit(sh, command)

	if silent {
		return
	}

	fmt.Print(output)

	if sh == shell.NU && !eval && !printOutput && !debug {
		noticeNuAutoload()
	}
}

func noticeNuAutoload() {
	const key = "NUAUTOLOADNOTICE"

	if _, OK := cache.Device.Get[bool](key); OK {
		return
	}

	// a login shell loads its config for remote commands too, stdout belongs to those
	fmt.Fprint(os.Stderr, `Oh My Posh: "oh-my-posh init nu" without --eval is deprecated.
In your Nushell config, add --eval next to your other flags and wrap the command in a hook:

  $env.config.hooks.pre_prompt ++= [(oh-my-posh init nu --eval)]

`)

	cache.Device.Set(key, true, cache.ONEWEEK)
}

func initSecondaryPrompt(cfg *config.Config, env runtime.Environment) shell.SecondaryPrompt {
	sh := env.Flags().Shell
	switch sh {
	case shell.PWSH, shell.BASH, shell.ZSH, shell.NU, shell.YASH:
	default:
		return shell.SecondaryPrompt{}
	}

	if !debug && !printOutput && eval && sh == shell.PWSH {
		return shell.SecondaryPrompt{}
	}

	flags := env.Flags()
	originalEval, originalEscape := flags.Eval, flags.Escape
	defer func() {
		flags.Eval, flags.Escape = originalEval, originalEscape
	}()
	flags.Eval, flags.Escape = false, true

	engine := prompt.NewWithConfig(cfg, env)
	secondary := shell.SecondaryPrompt{Text: engine.ExtraPrompt(prompt.Secondary)}
	if cfg.SecondaryPrompt != nil {
		secondary.KeepPrompt = cfg.SecondaryPrompt.MultilineKeepPrompt
	}

	return secondary
}

// PowerShell and Elvish have init call itself with --print, so without dropping the flags that
// only change the output, the recorded command would not load the prompt when it's applied.
func getInitCommand(cmd *cmdtree.Command, args []string) string {
	return getFullCommand(cmd, args, "print", "debug", "silent")
}

func getFullCommand(cmd *cmdtree.Command, args []string, ignoredFlags ...string) string {
	// Start with the command path
	cmdPath := cmd.CommandPath()

	// Add arguments
	if len(args) > 0 {
		cmdPath += " " + strings.Join(args, " ")
	}

	// Add flags that were actually set
	cmd.MergedFlags().VisitAll(func(flag *cmdflag.Flag) {
		if !flag.Changed || slices.Contains(ignoredFlags, flag.Name) {
			return
		}

		if flag.Value.Type() == "bool" && flag.Value.String() == "true" {
			cmdPath += fmt.Sprintf(" --%s", flag.Name)
			return
		}

		if flag.Name == "config" {
			configPath := flag.Value.String()
			if configPath == "" {
				return
			}

			// cleaning a URL collapses the slashes after its scheme
			if !strings.HasPrefix(configPath, "https://") {
				configPath = path.ReplaceHomeDirPrefixWithTilde(filepath.Clean(configPath))
				// POSIX shells drop unquoted backslashes when they run the recorded command
				configPath = filepath.ToSlash(configPath)
			}

			cmdPath += fmt.Sprintf(" --%s=%s", flag.Name, configPath)
			return
		}

		cmdPath += fmt.Sprintf(" --%s=%s", flag.Name, flag.Value.String())
	})

	return cmdPath
}

func initCache(sh string) {
	switch {
	case !printOutput:
		if (eval && sh == shell.PWSH) || sh == shell.ELVISH {
			cache.Init(sh)
			return
		}

		fallthrough
	default:
		cache.Init(sh, cache.NewSession, cache.Persist)
	}
}
