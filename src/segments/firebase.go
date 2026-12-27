package segments

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/path"
)

const (
	FIREBASENOACTIVECONFIG = "NO ACTIVE CONFIG FOUND"
)

type Firebase struct {
	Base

	Project string
}

type FirebaseData struct {
	ActiveProject map[string]string `json:"activeProjects"`
}

func (f *Firebase) Template() string {
	return " {{ .Project}} "
}

func (f *Firebase) Enabled() bool {
	cfgDir := filepath.Join(f.env.Home(), ".config", "configstore")
	configFile, err := f.getActiveConfig(cfgDir)
	if err != nil {
		log.Error(err)
		return false
	}

	data, err := f.getFirebaseData(configFile)
	if err != nil {
		log.Error(err)
		return false
	}

	// Within the activeProjects is a key value pair
	// of the path to the project and the project name

	// Test if the current directory is inside a project path
	// and if it is, return the name of the closest project
	pwd := f.env.Pwd()
	root := ""
	for key, value := range data.ActiveProject {
		if len(key) > len(root) && isWithinDir(pwd, key) {
			root, f.Project = key, value
		}
	}

	return root != ""
}

// isWithinDir expects a non-empty dir.
func isWithinDir(pwd, dir string) bool {
	rest, found := strings.CutPrefix(pwd, dir)
	return found && (rest == "" || path.IsSeparator(rest[0]) || path.IsSeparator(dir[len(dir)-1]))
}

func (f *Firebase) getActiveConfig(cfgDir string) (string, error) {
	activeConfigFile := filepath.Join(cfgDir, "firebase-tools.json")
	activeConfigData := f.env.FileContent(activeConfigFile)
	if activeConfigData == "" {
		return "", errors.New(FIREBASENOACTIVECONFIG)
	}
	return activeConfigData, nil
}

func (f *Firebase) getFirebaseData(configFile string) (*FirebaseData, error) {
	var data FirebaseData

	err := json.Unmarshal([]byte(configFile), &data)
	if err != nil {
		return nil, err
	}

	return &data, nil
}
