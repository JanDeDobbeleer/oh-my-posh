package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/log"
	"github.com/jandedobbeleer/oh-my-posh/src/prompt"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/shell"
	"github.com/jandedobbeleer/oh-my-posh/src/template"

	"github.com/jandedobbeleer/oh-my-posh/src/cmdtree"
)

// Unix only - used by shells that cannot hold a child's stdin open across
// prompts (fish).
var requestPipe string

var serveCmd = createServeCmd()

func init() {
	RootCmd.AddCommand(serveCmd)
}

// Each JSON request is immediately followed - for every
// command, not just render - by a raw "KEY=VALUE\x00" record stream
// terminated by an empty record (a bare NUL); see readEnvBlob. Unknown JSON
// fields are ignored by encoding/json by default, giving forward
// compatibility for free. With --json the environment is part of the request
// and prompt records are JSON objects, which survive newlines in a prompt.
type serveRequest struct {
	Env           map[string]string `json:"env"`
	Command       string            `json:"command"`
	Shell         string            `json:"shell"`
	ShellVersion  string            `json:"shell-version"`
	PWD           string            `json:"pwd"`
	PSWD          string            `json:"pswd"`
	PipeStatus    string            `json:"pipestatus"`
	ViModes       []string          `json:"vi-modes"`
	ID            int64             `json:"id"`
	Status        int               `json:"status"`
	StackCount    int               `json:"stack-count"`
	TerminalWidth int               `json:"terminal-width"`
	JobCount      int               `json:"job-count"`
	ExecutionTime float64           `json:"execution-time"`
	NoStatus      bool              `json:"no-status"`
	Cleared       bool              `json:"cleared"`
	// Wait makes the render synchronous: every segment resolves (bounded by
	// the regular per-segment timeouts, like print primary) and exactly two
	// records are emitted - the final primary and the transient. For shells
	// without an async record consumer (bash): incremental updates would pile
	// up unread in the pipe buffer, and a full pipe blocks the record copier,
	// which stopActiveCycle waits on.
	Wait bool `json:"wait"`
}

const (
	// serveCommandRender asks the daemon to render a new primary prompt cycle.
	serveCommandRender = "render"
	// serveCommandAbort asks the daemon to stop the active render cycle, if any.
	serveCommandAbort = "abort"
	// serveCommandQuit asks the daemon to flush caches and exit cleanly.
	serveCommandQuit = "quit"
)

// serveIDMarker separates the cycle id prefix from the record payload on
// stdout: "<id>\x1f<payload>\x00". \x1f is the ASCII unit separator.
const serveIDMarker = "\x1f"

func createServeCmd() *cmdtree.Command {
	var jsonProtocol bool
	serveCmd := &cmdtree.Command{
		Use:    "serve",
		Short:  "Start a persistent prompt server that streams prompt updates over stdio",
		Hidden: true,
		Args:   cmdtree.NoArgs,
		Run: func(_ *cmdtree.Command, _ []string) {
			// Ctrl-C at the prompt interrupts the shell's whole process group. The
			// shell is about to write to the request pipe at that moment, and in
			// fish that write never returns once the daemon is gone.
			signal.Ignore(os.Interrupt)

			if shellName == "" {
				shellName = shell.GENERIC
			}

			in, err := openServeInput(requestPipe)
			if err != nil {
				os.Exit(1)
			}

			options := []cache.Option{cache.Persist}

			cache.Init(shellName, options...)

			defer cache.Close()

			// template.SaveCache() requires template.Init() to have run at
			// least once (it reads package-level state set there); if the
			// daemon quits/hits EOF before ever handling a render request,
			// skip it instead of panicking on that unset state.
			if renderedAtLeastOnce := runServeLoop(in, os.Stdout, jsonProtocol); renderedAtLeastOnce {
				template.SaveCache()
			}
		},
	}

	serveCmd.Flags().StringVar(&shellName, "shell", "", "the shell to serve for")
	serveCmd.Flags().StringVar(&requestPipe, "request-pipe", "", "named pipe (fifo) to read requests from instead of stdin")
	serveCmd.Flags().BoolVar(&jsonProtocol, "json", false, "exchange newline-delimited JSON requests and prompt records")

	// Hide flags that are for internal use only.
	_ = serveCmd.Flags().MarkHidden("request-pipe")

	return serveCmd
}

// O_RDWR is the load-bearing detail: the daemon itself keeps a writer on the
// fifo, so a client doing open-write-close per request (the only write
// primitive fish has) never EOFs the read side. Unix only - the shell owns
// the fifo's lifecycle.
//
// A request (header line plus its env blob, see readEnvBlob) may span more
// than one write(2) call - the reader is not line/buffer-size bound - but
// those calls must be consecutive with no other writer's bytes landing
// between them. A single sequential writer (one shell session, one request
// at a time) guarantees that regardless of size.
func openServeInput(pipePath string) (*os.File, error) {
	if pipePath == "" {
		return os.Stdin, nil
	}

	return os.OpenFile(pipePath, os.O_RDWR, 0)
}

// serveActiveCycle tracks the currently rendering cycle so a new render
// request (or an abort) can interrupt it before starting the next one. All
// engine rendering must stay serialized: the engine's prompt builder and the
// terminal package globals are not thread-safe, so the previous cycle's
// producer goroutine must be fully stopped (Abort blocks until it is) before
// a new *prompt.Engine starts rendering.
//
// The copier goroutine started in startRenderCycle is the sole reader of the
// engine's streamed-record channel; copierDone is closed once that goroutine
// has drained it to completion (channel closed), which only happens after
// engine.Abort() has returned. Nothing else may read from that channel.
type serveActiveCycle struct {
	engine     *prompt.Engine
	copierDone chan struct{}
}

// runServeLoop reads newline-delimited JSON requests (each immediately
// followed by a raw env record blob, see readEnvBlob) from in and writes
// NUL-delimited, cycle-id-prefixed prompt records to out. It returns when it
// reads a quit command or hits EOF on stdin. The returned bool reports
// whether at least one render request was handled, so the caller knows
// whether template.SaveCache() (which requires template.Init() to have run)
// is safe to call.
//
// stdout carries ONLY protocol records - never log output. Panics during
// cycle setup and rendering are recovered (see startRenderCycle and
// StreamPrimary) so a broken render costs one prompt, not the daemon; the
// shell additionally redirects this process's stderr so anything unrecovered
// can never reach the user's terminal.
func runServeLoop(in, out *os.File, jsonProtocol bool) bool {
	reader := bufio.NewReader(in)

	var active *serveActiveCycle
	renderedAtLeastOnce := false

	// envKeys tracks which variables the previous request's env blob set, so
	// a variable that disappears from a later request (e.g. VIRTUAL_ENV after
	// `deactivate`, or anything a client stops forwarding) gets unset instead
	// of pinning its stale value for the rest of the daemon's life. Scoped to
	// the loop so repeated invocations in the same process (tests) never
	// inherit a previous loop's keys. The serve loop is single-threaded, so
	// no locking.
	envKeys := map[string]struct{}{}

	stopActiveCycle := func() {
		if active == nil {
			return
		}

		// Abort blocks until the previous cycle's producer goroutine has
		// fully exited, guaranteeing no two cycles ever render concurrently.
		// For a Wait cycle (renderComplete) Abort is a no-op - there the
		// wait on copierDone below provides the same guarantee, since the
		// record channel only closes when the render goroutine is done.
		active.engine.Abort()

		// The copier goroutine is the sole reader of the cycle's record
		// channel; wait for it to observe the channel close so we never have
		// two goroutines reading it and never race the next cycle's stdout
		// writes against this one's.
		<-active.copierDone

		active = nil
	}

	for {
		line, err := reader.ReadBytes('\n')
		eof := err != nil

		line = bytes.TrimSuffix(line, []byte{'\n'})
		line = bytes.TrimSuffix(line, []byte{'\r'})
		// Strip a UTF-8 BOM: .NET's default UTF8 encoding writes one on the
		// StreamWriter's first write, which would otherwise make the first
		// request line of a session unparseable.
		line = bytes.TrimPrefix(line, []byte{0xEF, 0xBB, 0xBF})

		if len(line) == 0 {
			if eof {
				break
			}
			continue
		}

		// A well-formed client always sends the env blob right after the
		// header line, for every command - even abort/quit send a bare NUL
		// terminator. Reading it here, unconditionally, is what keeps the
		// stream in sync regardless of the header's command or JSON validity;
		// a client that skipped it on some commands would desync every
		// request after the first one that did.
		var req serveRequest
		jsonErr := json.Unmarshal(line, &req)

		if !jsonProtocol {
			env, envErr := readEnvBlob(reader)
			if envErr != nil {
				break
			}

			req.Env = env
		}

		if jsonErr == nil {
			switch req.Command {
			case serveCommandRender:
				// A new render request implicitly aborts whatever is running.
				stopActiveCycle()
				// A nil cycle means setup panicked before prompt.New completed -
				// template.Init may never have run, in which case the shutdown
				// path must not call template.SaveCache (it dereferences state
				// only Init sets). A started cycle implies Init completed.
				if active = startRenderCycle(&req, out, envKeys, jsonProtocol); active != nil {
					renderedAtLeastOnce = true
				}
			case serveCommandAbort:
				stopActiveCycle()
			case serveCommandQuit:
				stopActiveCycle()
				return renderedAtLeastOnce
			default:
				// Unknown command: ignore for forward compatibility.
			}
		}
		// Malformed JSON header: ignored for forward/backward compatibility
		// (its env blob was already consumed above, keeping the stream in sync).

		if eof {
			break
		}
	}

	// EOF (or a read error) on stdin: behave like an explicit quit so caches
	// are still flushed by the caller's deferred cleanup.
	stopActiveCycle()

	return renderedAtLeastOnce
}

// readEnvBlob reads a "KEY=VALUE\x00" record stream from r, terminated by an
// empty record (a bare NUL byte). Every request line is unconditionally
// followed by this blob - even for commands that ignore its contents - so
// the reader never needs to know in advance whether one is coming.
//
// Environment variable values cannot contain a NUL byte on any OS this
// project targets (POSIX environ entries and the Windows environment block
// are themselves NUL-terminated/-delimited C strings), so this framing needs
// no escaping: a key/value pair is malformed only if it has no '=', in which
// case it is skipped.
func readEnvBlob(r *bufio.Reader) (map[string]string, error) {
	env := map[string]string{}

	for {
		record, err := r.ReadBytes(0)
		if err != nil {
			return nil, err
		}

		record = record[:len(record)-1] // drop the trailing NUL delimiter
		if len(record) == 0 {
			return env, nil
		}

		key, value, found := bytes.Cut(record, []byte{'='})
		if !found {
			continue
		}

		env[string(key)] = string(value)
	}
}

func applyEnvOverlay(env map[string]string, keys map[string]struct{}) {
	for key := range keys {
		if _, ok := env[key]; ok {
			continue
		}

		_ = os.Unsetenv(key)
		delete(keys, key)
	}

	for key, value := range env {
		keys[key] = struct{}{}
		_ = os.Setenv(key, value)
	}
}

// startRenderCycle builds a fresh engine for the request (mirroring
// stream.go/print.go) and starts copying its streamed records to stdout,
// prefixed with the cycle id, in a background goroutine. It does not wait
// for the cycle to complete.
//
// A panic while setting up the cycle (e.g. in prompt.New) is recovered and
// reported as "no cycle": the daemon stays alive, the shell's waiter times
// out and falls back to the legacy path for that prompt.
func startRenderCycle(req *serveRequest, out *os.File, envKeys map[string]struct{}, jsonProtocol bool) (cycle *serveActiveCycle) {
	defer func() {
		if r := recover(); r != nil {
			cycle = nil
		}
	}()

	// The daemon keeps its caches in memory for its whole lifetime (see the
	// comment on copyRecords below) and only reads the on-disk files once,
	// at startup. Refresh picks up writes from other processes that landed
	// since the last cycle: Session for `oh-my-posh toggle` (a segment
	// toggled mid-session shouldn't stay stuck until the daemon exits), and
	// Device for `enable`/`disable` (e.g. `enable reload`, which config.Get
	// in prompt.New checks to bypass its own config cache after an edit -
	// without this the daemon would keep serving the old config until
	// restarted).
	cache.Session.Refresh()
	cache.Device.Refresh()

	// Apply the env overlay BEFORE constructing the engine so segment
	// execution and config templates observe the calling shell's
	// environment. v1 accepts the theoretical race with a still-running
	// background segment from a previous (aborted) cycle reading the
	// overlay applied for this one - see the Engine-per-cycle discussion in
	// the implementation plan.
	applyEnvOverlay(req.Env, envKeys)

	if req.PWD != "" {
		if info, err := os.Stat(req.PWD); err == nil && info.IsDir() {
			_ = os.Chdir(req.PWD)
		}
	}

	// The template cache is per-prompt context (PWD, Folder, Code, Jobs, ...)
	// built once per PROCESS by template.Init - in a daemon that would pin
	// every render to the first request's context (e.g. cd never updating the
	// path segment). Drop it so prompt.New rebuilds it for this request.
	template.ResetCache()

	// prompt.New decodes a FRESH config graph from the session cache on every
	// cycle. Do not memoize or share it across cycles: segment structs carry
	// runtime state, and goroutines abandoned by an aborted cycle still hold
	// pointers into their own cycle's graph - a shared graph would let them
	// race the active render.
	shellName := req.Shell
	if shellName == "" {
		shellName = shell.GENERIC
	}

	flags := &runtime.Flags{
		ConfigPath:    configFlag,
		PWD:           req.PWD,
		PSWD:          req.PSWD,
		PipeStatus:    req.PipeStatus,
		ErrorCode:     req.Status,
		ExecutionTime: req.ExecutionTime,
		StackCount:    req.StackCount,
		TerminalWidth: req.TerminalWidth,
		Shell:         shellName,
		ShellVersion:  req.ShellVersion,
		Plain:         plain,
		Type:          prompt.PRIMARY,
		Cleared:       req.Cleared,
		NoExitCode:    req.NoStatus,
		JobCount:      req.JobCount,
		IsPrimary:     true,
		Escape:        true,
		Streaming:     !req.Wait,
		VIModes:       req.ViModes,
	}

	eng := prompt.New(flags)

	var records <-chan string
	if req.Wait {
		records = renderComplete(eng)
	} else {
		records = eng.StreamPrimary()
	}

	return &serveActiveCycle{
		engine:     eng,
		copierDone: copyRecords(req.ID, records, out, jsonProtocol, len(req.ViModes) > 0),
	}
}

// renderComplete produces the two records of a Wait render: the fully
// resolved primary prompt (Streaming is off, so segments block until done,
// bounded by their regular timeouts - print primary semantics) and the
// transient prompt. Rendered in a single goroutine for the same
// thread-safety reasons as StreamPrimary.
//
// Exactly two records are emitted even when the render panics: wait-mode
// clients (Clink) block-read both records with no timeout mechanism, so a
// short reply would leave them hung on a silent daemon. An empty primary
// tells the client to fall back to its one-shot path for this prompt.
func renderComplete(eng *prompt.Engine) <-chan string {
	records := make(chan string, 2)

	go func() {
		defer close(records)

		sent := 0
		defer func() {
			if recover() == nil {
				return
			}

			if sent == 0 {
				records <- ""
			}

			if sent <= 1 {
				records <- prompt.TransientMarker
			}
		}()

		records <- eng.Primary()
		sent++
		records <- prompt.TransientMarker + eng.PreRenderTransient()
		sent++
	}()

	return records
}

func copyRecords(id int64, records <-chan string, out *os.File, jsonProtocol, viModes bool) chan struct{} {
	done := make(chan struct{})

	go func() {
		defer close(done)

		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)

		for record := range records {
			// Before the record goes out: the shell may ask for a tooltip as soon as it has it.
			cache.Session.Share(prompt.TooltipContextKeys...)

			if jsonProtocol {
				payload := struct {
					Prompt string          `json:"prompt"`
					VI     json.RawMessage `json:"vi,omitempty"`
					ID     int64           `json:"id"`
				}{Prompt: record, ID: id}
				// With vi modes the primary prompt already is a JSON object of mode to prompt;
				// the transient and fallback records are not JSON and stay plain prompts.
				if viModes && strings.HasPrefix(record, "{") {
					payload.VI = json.RawMessage(record)
					payload.Prompt = ""
				}
				if err := encoder.Encode(payload); err != nil {
					log.Error(err)
					return
				}
				continue
			}
			// Single Fprintf call so each record is written to stdout
			// atomically with respect to other os.Stdout writers in this
			// process (there are none today, but keep the invariant).
			// The write error is deliberately unchecked: on Unix, a broken
			// stdout pipe raises SIGPIPE (default disposition on fd 1) and
			// terminates the daemon - the desired lifecycle when the shell
			// disappears without sending quit, and the only exit signal in
			// the request-pipe transport where stdin EOF never arrives.
			fmt.Fprintf(out, "%d%s%s\x00", id, serveIDMarker, record)
		}

		// Deliberately no other cache persistence here: unlike stream/print
		// (--save-cache on every prompt), serve keeps the segment and
		// template caches in memory for the daemon's lifetime - that's the
		// whole point of a long-lived process. Caches are only flushed to
		// disk once, on clean shutdown (quit/EOF), via the cache.Close()/
		// template.SaveCache() defer in createServeCmd. Reads are a
		// different story: cache.Refresh() in startRenderCycle re-syncs from
		// disk each cycle, so writes from other processes are still seen.
	}()

	return done
}
