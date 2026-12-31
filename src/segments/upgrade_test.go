package segments

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/build"
	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	runtimehttp "github.com/jandedobbeleer/oh-my-posh/src/runtime/http"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"

	"github.com/stretchr/testify/assert"
)

type releaseServer struct {
	latest   string
	requests int
}

func (r *releaseServer) Do(_ *http.Request) (*http.Response, error) {
	r.requests++

	if r.latest == "" {
		return nil, errors.New("offline")
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("v" + r.latest + "\n")),
	}, nil
}

func TestUpgrade(t *testing.T) {
	savedVersion := build.Version
	savedClient := runtimehttp.HTTPClient
	t.Cleanup(func() {
		build.Version = savedVersion
		runtimehttp.HTTPClient = savedClient
		cache.Device.Delete(UPGRADECACHEKEY)
	})

	cases := []struct {
		Cached           *UpgradeCache
		Case             string
		CurrentVersion   string
		ReleasedVersion  string
		ExpectedLatest   string
		ExpectedRequests int
		ExpectedEnabled  bool
	}{
		{
			Case:             "Should upgrade",
			CurrentVersion:   "1.0.0",
			ReleasedVersion:  "1.0.1",
			ExpectedLatest:   "1.0.1",
			ExpectedRequests: 1,
			ExpectedEnabled:  true,
		},
		{
			Case:             "On latest",
			CurrentVersion:   "1.0.1",
			ReleasedVersion:  "1.0.1",
			ExpectedRequests: 1,
		},
		{
			Case:             "Offline",
			CurrentVersion:   "1.0.0",
			ExpectedRequests: 1,
		},
		{
			Case:            "On previous, from cache",
			Cached:          &UpgradeCache{Current: "1.0.2", Latest: "1.0.3"},
			CurrentVersion:  "1.0.2",
			ReleasedVersion: "1.0.4",
			ExpectedLatest:  "1.0.3",
			ExpectedEnabled: true,
		},
		{
			Case:            "On latest, from cache",
			Cached:          &UpgradeCache{Current: "1.0.3", Latest: "1.0.3"},
			CurrentVersion:  "1.0.3",
			ReleasedVersion: "1.0.4",
		},
		{
			Case:             "On latest, version changed",
			Cached:           &UpgradeCache{Current: "1.0.1", Latest: "1.0.3"},
			CurrentVersion:   "1.0.4",
			ReleasedVersion:  "1.0.4",
			ExpectedRequests: 1,
		},
		{
			Case:             "On previous, version changed",
			Cached:           &UpgradeCache{Current: "1.0.1", Latest: "1.0.3"},
			CurrentVersion:   "1.0.2",
			ReleasedVersion:  "1.0.4",
			ExpectedLatest:   "1.0.4",
			ExpectedRequests: 1,
			ExpectedEnabled:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			cache.Device.Delete(UPGRADECACHEKEY)
			if tc.Cached != nil {
				cache.Device.Set(UPGRADECACHEKEY, tc.Cached, cache.INFINITE)
			}

			server := &releaseServer{latest: tc.ReleasedVersion}
			runtimehttp.HTTPClient = server
			build.Version = tc.CurrentVersion

			ug := &Upgrade{}
			ug.Init(options.Map{}, new(mock.Environment))

			assert.Equal(t, tc.ExpectedEnabled, ug.Enabled())
			assert.Equal(t, tc.ExpectedLatest, ug.Latest)
			assert.Equal(t, tc.ExpectedRequests, server.requests)
		})
	}
}
