package segments

import (
	"errors"
	"path/filepath"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
	yaml "go.yaml.in/yaml/v3"
)

type TalosCTL struct {
	Base

	Context string `yaml:"context"`
}

func (t *TalosCTL) Template() string {
	return " {{ .Context}} "
}

func (t *TalosCTL) Enabled() bool {
	configFile, err := t.getConfig()
	if err != nil {
		log.Error(err)
		return false
	}

	err = yaml.Unmarshal([]byte(configFile), t)
	if err != nil {
		log.Error(err)
		return false
	}

	if t.Context == "" {
		return false
	}

	return true
}

func (t *TalosCTL) getConfig() (string, error) {
	if path := t.env.Getenv("TALOSCONFIG"); path != "" {
		if _, err := t.env.StatFile(path); err == nil {
			return t.env.FileContent(path), nil
		}
	}

	return t.getActiveConfig(filepath.Join(t.env.Home(), ".talos"))
}

func (t *TalosCTL) getActiveConfig(cfgDir string) (string, error) {
	activeConfigFile := filepath.Join(cfgDir, "config")
	activeConfigData := t.env.FileContent(activeConfigFile)
	if activeConfigData == "" {
		return "", errors.New("no active config found")
	}
	return activeConfigData, nil
}
