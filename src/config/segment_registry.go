//go:build !(js && wasm)

package config

import (
	"encoding/gob"
	"errors"
	"sync"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/segments"
)

// newSegmentWriter constructs the writer a segment renders through. Split out per platform: the
// js/wasm build renders only from recorded data and has no writers at all (see
// segment_registry_js.go), and keeping the registry itself out of that build is what lets the
// linker drop every segment package with it - measured at 4.2MB raw, 0.5MB brotli.
func newSegmentWriter(segmentType SegmentType) (SegmentWriter, error) {
	f, ok := Segments[segmentType]
	if !ok {
		return nil, errors.New("unable to map writer")
	}

	return f(), nil
}

func init() {
	// These are in a store on their own, the segments themselves only as part of a snapshot.
	gob.Register(&segments.AntigravityData{})
	gob.Register(&segments.ClaudeData{})
	gob.Register(&segments.CopilotCLIData{})
	gob.Register(&segments.UpgradeCache{})
	gob.Register(&segments.Version{})

	cache.RegisterTypes = sync.OnceFunc(func() {
		for _, newWriter := range Segments {
			gob.Register(newWriter())
		}
	})
}

var Segments = map[SegmentType]func() SegmentWriter{
	ANGULAR:         func() SegmentWriter { return &segments.Angular{} },
	ANTIGRAVITY:     func() SegmentWriter { return &segments.Antigravity{} },
	ARGOCD:          func() SegmentWriter { return &segments.Argocd{} },
	ASPIRE:          func() SegmentWriter { return &segments.Aspire{} },
	AURELIA:         func() SegmentWriter { return &segments.Aurelia{} },
	AWS:             func() SegmentWriter { return &segments.Aws{} },
	AZ:              func() SegmentWriter { return &segments.Az{} },
	AZD:             func() SegmentWriter { return &segments.Azd{} },
	AZFUNC:          func() SegmentWriter { return &segments.AzFunc{} },
	BATTERY:         func() SegmentWriter { return &segments.Battery{} },
	BAZEL:           func() SegmentWriter { return &segments.Bazel{} },
	BLOOD:           func() SegmentWriter { return segments.NewLanguage(string(BLOOD)) },
	BREWFATHER:      func() SegmentWriter { return &segments.Brewfather{} },
	BUF:             func() SegmentWriter { return &segments.Buf{} },
	BUN:             func() SegmentWriter { return &segments.Bun{} },
	CARBONINTENSITY: func() SegmentWriter { return &segments.CarbonIntensity{} },
	CDS:             func() SegmentWriter { return &segments.Cds{} },
	CF:              func() SegmentWriter { return &segments.Cf{} },
	CFTARGET:        func() SegmentWriter { return &segments.CfTarget{} },
	CLAUDE:          func() SegmentWriter { return &segments.Claude{} },
	CLOJURE:         func() SegmentWriter { return segments.NewLanguage(string(CLOJURE)) },
	CMAKE:           func() SegmentWriter { return &segments.Cmake{} },
	CONNECTION:      func() SegmentWriter { return &segments.Connection{} },
	COPILOT:         func() SegmentWriter { return &segments.Copilot{} },
	COPILOTCLI:      func() SegmentWriter { return &segments.CopilotCLI{} },
	CRYSTAL:         func() SegmentWriter { return segments.NewLanguage(string(CRYSTAL)) },
	DART:            func() SegmentWriter { return segments.NewLanguage(string(DART)) },
	DENO:            func() SegmentWriter { return &segments.Deno{} },
	DOCKER:          func() SegmentWriter { return &segments.Docker{} },
	DOTNET:          func() SegmentWriter { return &segments.Dotnet{} },
	DVC:             func() SegmentWriter { return &segments.Dvc{} },
	ELIXIR:          func() SegmentWriter { return segments.NewLanguage(string(ELIXIR)) },
	EXECUTIONTIME:   func() SegmentWriter { return &segments.Executiontime{} },
	EXIT:            func() SegmentWriter { return &segments.Status{} },
	FIREBASE:        func() SegmentWriter { return &segments.Firebase{} },
	FLUTTER:         func() SegmentWriter { return &segments.Flutter{} },
	FORTRAN:         func() SegmentWriter { return segments.NewLanguage(string(FORTRAN)) },
	FOSSIL:          func() SegmentWriter { return &segments.Fossil{} },
	GCP:             func() SegmentWriter { return &segments.Gcp{} },
	GIT:             func() SegmentWriter { return &segments.Git{} },
	GITVERSION:      func() SegmentWriter { return &segments.GitVersion{} },
	GOLANG:          func() SegmentWriter { return &segments.Golang{} },
	GPGAGENT:        func() SegmentWriter { return &segments.GPGAgent{} },
	GRADLE:          func() SegmentWriter { return &segments.Gradle{} },
	HASKELL:         func() SegmentWriter { return &segments.Haskell{} },
	HELM:            func() SegmentWriter { return &segments.Helm{} },
	IPIFY:           func() SegmentWriter { return &segments.IPify{} },
	JAVA:            func() SegmentWriter { return &segments.Java{} },
	HTTP:            func() SegmentWriter { return &segments.HTTP{} },
	JUJUTSU:         func() SegmentWriter { return &segments.Jujutsu{} },
	JULIA:           func() SegmentWriter { return segments.NewLanguage(string(JULIA)) },
	KOTLIN:          func() SegmentWriter { return segments.NewLanguage(string(KOTLIN)) },
	KUBECTL:         func() SegmentWriter { return &segments.Kubectl{} },
	LANGUAGE:        func() SegmentWriter { return &segments.ConfiguredLanguage{} },
	LASTFM:          func() SegmentWriter { return &segments.LastFM{} },
	LUA:             func() SegmentWriter { return segments.NewLanguage(string(LUA)) },
	MERCURIAL:       func() SegmentWriter { return &segments.Mercurial{} },
	MOJO:            func() SegmentWriter { return &segments.Mojo{} },
	MVN:             func() SegmentWriter { return &segments.Mvn{} },
	NBA:             func() SegmentWriter { return &segments.Nba{} },
	NBGV:            func() SegmentWriter { return &segments.Nbgv{} },
	NIGHTSCOUT:      func() SegmentWriter { return &segments.Nightscout{} },
	NIXSHELL:        func() SegmentWriter { return &segments.NixShell{} },
	NIM:             func() SegmentWriter { return segments.NewLanguage(string(NIM)) },
	NODE:            func() SegmentWriter { return &segments.Node{} },
	NPM:             func() SegmentWriter { return &segments.Npm{} },
	NX:              func() SegmentWriter { return &segments.Nx{} },
	OCAML:           func() SegmentWriter { return segments.NewLanguage(string(OCAML)) },
	ORTHODOXCAL:     func() SegmentWriter { return &segments.OrthodoxCal{} },
	OS:              func() SegmentWriter { return &segments.Os{} },
	OWM:             func() SegmentWriter { return &segments.Owm{} },
	PATH:            func() SegmentWriter { return &segments.Path{} },
	PEAR:            func() SegmentWriter { return &segments.Pear{} },
	PERL:            func() SegmentWriter { return segments.NewLanguage(string(PERL)) },
	PHP:             func() SegmentWriter { return segments.NewLanguage(string(PHP)) },
	PLASTIC:         func() SegmentWriter { return &segments.Plastic{} },
	PNPM:            func() SegmentWriter { return &segments.Pnpm{} },
	PROJECT:         func() SegmentWriter { return &segments.Project{} },
	PULUMI:          func() SegmentWriter { return &segments.Pulumi{} },
	PYTHON:          func() SegmentWriter { return &segments.Python{} },
	QUASAR:          func() SegmentWriter { return &segments.Quasar{} },
	R:               func() SegmentWriter { return segments.NewLanguage(string(R)) },
	RAMADAN:         func() SegmentWriter { return &segments.Ramadan{} },
	REACT:           func() SegmentWriter { return &segments.React{} },
	ROOT:            func() SegmentWriter { return &segments.Root{} },
	RUBY:            func() SegmentWriter { return segments.NewLanguage(string(RUBY)) },
	RUST:            func() SegmentWriter { return segments.NewLanguage(string(RUST)) },
	SAPLING:         func() SegmentWriter { return &segments.Sapling{} },
	SESSION:         func() SegmentWriter { return &segments.Session{} },
	SHELL:           func() SegmentWriter { return &segments.Shell{} },
	SITECORE:        func() SegmentWriter { return &segments.Sitecore{} },
	SPOTIFY:         func() SegmentWriter { return &segments.Spotify{} },
	SSHAGENT:        func() SegmentWriter { return &segments.SSHAgent{} },
	STATUS:          func() SegmentWriter { return &segments.Status{} },
	STRAVA:          func() SegmentWriter { return &segments.Strava{} },
	SVELTE:          func() SegmentWriter { return &segments.Svelte{} },
	SVN:             func() SegmentWriter { return &segments.Svn{} },
	SWIFT:           func() SegmentWriter { return segments.NewLanguage(string(SWIFT)) },
	SYSTEMINFO:      func() SegmentWriter { return &segments.SystemInfo{} },
	TALOSCTL:        func() SegmentWriter { return &segments.TalosCTL{} },
	TASKWARRIOR:     func() SegmentWriter { return &segments.Taskwarrior{} },
	TAURI:           func() SegmentWriter { return &segments.Tauri{} },
	TERRAFORM:       func() SegmentWriter { return &segments.Terraform{} },
	TEXT:            func() SegmentWriter { return &segments.Text{} },
	TIME:            func() SegmentWriter { return &segments.Time{} },
	TIMEWARRIOR:     func() SegmentWriter { return &segments.Timewarrior{} },
	TODOIST:         func() SegmentWriter { return &segments.Todoist{} },
	UI5TOOLING:      func() SegmentWriter { return &segments.UI5Tooling{} },
	UMBRACO:         func() SegmentWriter { return &segments.Umbraco{} },
	UNO:             func() SegmentWriter { return &segments.Uno{} },
	UNITY:           func() SegmentWriter { return &segments.Unity{} },
	UNREAL:          func() SegmentWriter { return &segments.Unreal{} },
	UPGRADE:         func() SegmentWriter { return &segments.Upgrade{} },
	V:               func() SegmentWriter { return segments.NewLanguage(string(V)) },
	VALA:            func() SegmentWriter { return segments.NewLanguage(string(VALA)) },
	VIMODE:          func() SegmentWriter { return &segments.VIMode{} },
	WAKATIME:        func() SegmentWriter { return &segments.Wakatime{} },
	WINGET:          func() SegmentWriter { return &segments.WinGet{} },
	WINREG:          func() SegmentWriter { return &segments.WindowsRegistry{} },
	WITHINGS:        func() SegmentWriter { return &segments.Withings{} },
	XMAKE:           func() SegmentWriter { return &segments.XMake{} },
	YARN:            func() SegmentWriter { return &segments.Yarn{} },
	YTM:             func() SegmentWriter { return &segments.Ytm{} },
	ZIG:             func() SegmentWriter { return segments.NewLanguage(string(ZIG)) },
	ZVM:             func() SegmentWriter { return &segments.Zvm{} },
}
