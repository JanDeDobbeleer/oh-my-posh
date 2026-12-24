package cli

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
)

const cygpathTimeout = time.Second

// posixPathConverter translates the POSIX paths an MSYS2 or Cygwin shell sends
// to a native Windows daemon. For a one-shot render the MSYS2 runtime rewrites
// the environment when it starts the process, but serve requests travel over
// stdin and arrive untouched: without this, /c/Users/me is not a directory,
// HOME does not match and git is not on the PATH.
//
// Only the serve loop uses it, so there is no locking.
type posixPathConverter struct {
	// resolve maps paths that depend on the mount table (/usr/bin, /home/me)
	// to Windows paths, in order. It is one call for all paths of a request as
	// starting a process is expensive here.
	resolve func(paths []string) ([]string, error)
	known   map[string]string
}

func newPosixPathConverter() *posixPathConverter {
	return &posixPathConverter{
		resolve: runCygpath,
		known:   map[string]string{},
	}
}

// convert rewrites the request in place. A native shell never reports a working
// directory starting with a slash, which leaves its requests alone.
func (c *posixPathConverter) convert(req *serveRequest) {
	if !strings.HasPrefix(req.PWD, "/") {
		return
	}

	lists := make(map[string][]string)
	paths := []string{req.PWD}

	for key, value := range req.Env {
		list, ok := posixPathList(key, value)
		if !ok {
			continue
		}

		lists[key] = list
		paths = append(paths, list...)
	}

	c.learn(paths)

	req.PWD = c.windowsPath(req.PWD)

	for key, list := range lists {
		converted := make([]string, len(list))
		for i, path := range list {
			converted[i] = c.windowsPath(path)
		}

		req.Env[key] = strings.Join(converted, ";")
	}
}

// learn resolves the paths that are neither a drive path nor known yet. A path
// that fails to resolve is remembered as is, so it can't slow down every prompt.
func (c *posixPathConverter) learn(paths []string) {
	var unknown []string

	for _, path := range paths {
		if !strings.HasPrefix(path, "/") {
			continue
		}

		if _, ok := drivePath(path); ok {
			continue
		}

		if _, ok := c.known[path]; ok {
			continue
		}

		c.known[path] = path
		unknown = append(unknown, path)
	}

	if len(unknown) == 0 {
		return
	}

	resolved, err := c.resolve(unknown)
	if err != nil {
		log.Error(err)
		return
	}

	for i, path := range unknown {
		c.known[path] = resolved[i]
	}
}

func (c *posixPathConverter) windowsPath(path string) string {
	if converted, ok := drivePath(path); ok {
		return converted
	}

	if converted, ok := c.known[path]; ok {
		return converted
	}

	return path
}

// posixPathList splits an environment value into its paths, reporting false when
// it isn't a path or a list of paths. PATH can hold relative entries.
func posixPathList(key, value string) ([]string, bool) {
	if value == "" || strings.Contains(value, "\n") {
		return nil, false
	}

	list := strings.Split(value, ":")
	if key == "PATH" {
		return list, true
	}

	for _, path := range list {
		if !strings.HasPrefix(path, "/") {
			return nil, false
		}
	}

	return list, true
}

// drivePath converts /c/Users and /cygdrive/c/Users to C:\Users.
func drivePath(path string) (string, bool) {
	path = strings.TrimPrefix(path, "/cygdrive")

	if len(path) < 2 || path[0] != '/' || (len(path) > 2 && path[2] != '/') {
		return "", false
	}

	letter := path[1] &^ 0x20
	if letter < 'A' || letter > 'Z' {
		return "", false
	}

	rest := path[2:]
	if rest == "" {
		rest = "/"
	}

	return string(letter) + ":" + strings.ReplaceAll(rest, "/", `\`), true
}

// runCygpath passes the paths over stdin: the MSYS2 runtime expands wildcards
// in the arguments it receives from a native program.
func runCygpath(paths []string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cygpathTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "cygpath", "-w", "-f", "-")
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\n") + "\n")

	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	output = bytes.ReplaceAll(output, []byte("\r\n"), []byte("\n"))
	resolved := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")

	if len(resolved) != len(paths) {
		return nil, errors.New("cygpath returned an unexpected number of paths")
	}

	return resolved, nil
}
