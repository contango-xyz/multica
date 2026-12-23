package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/multica-ai/multica/server/internal/analytics"
	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/internal/featureflags"
	"github.com/multica-ai/multica/server/internal/realtime"
	"github.com/multica-ai/multica/server/internal/util/secretbox"
	"github.com/multica-ai/multica/server/pkg/featureflag"
)

// Remote MCP apps need only MULTICA_APPS_SECRET_KEY, and Composio needs its own
// key and flag. This builds the real router for each combination.
func TestRemoteAppsStartWithAndWithoutComposio(t *testing.T) {
	var composioCalls atomic.Int32
	composioAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		composioCalls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer composioAPI.Close()
	appsKey := base64.StdEncoding.EncodeToString(make([]byte, secretbox.KeySize))

	for _, tc := range []struct {
		name                 string
		appsKey, composioKey string
		flag                 bool
		composio             bool
		apps, remoteOnly     bool
		remote               int
	}{
		{name: "nothing configured"},
		{name: "apps key alone", appsKey: appsKey, apps: true, remoteOnly: true, remote: 2},
		{name: "apps key alone, Composio flag on", appsKey: appsKey, flag: true, apps: true, remoteOnly: true, remote: 2},
		{name: "Composio alone", composioKey: "key", flag: true, composio: true, apps: true},
		{name: "Composio and apps key", appsKey: appsKey, composioKey: "key", flag: true, composio: true, apps: true, remote: 2},
		{name: "Composio switched off by its flag", composioKey: "key"},
		{name: "Composio switched off by its flag, apps key", appsKey: appsKey, composioKey: "key", apps: true, remoteOnly: true, remote: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("MULTICA_APPS_SECRET_KEY", tc.appsKey)
			t.Setenv("MULTICA_REMOTE_APPS", "")
			t.Setenv("COMPOSIO_API_KEY", tc.composioKey)
			t.Setenv("COMPOSIO_BASE_URL", composioAPI.URL)
			t.Setenv("JWT_SECRET", "remote-apps-wiring")
			t.Setenv("MULTICA_PUBLIC_URL", "https://api.multica.test")
			composioCalls.Store(0)
			provider := featureflag.NewStaticProvider()
			provider.Set(featureflags.ComposioMCPApps, featureflag.Rule{Default: tc.flag})

			_, h := NewRouterWithOptions(nil, realtime.NewHub(), events.New(), analytics.NoopClient{}, nil,
				RouterOptions{FeatureFlags: featureflag.NewService(provider)})

			if got := h.Composio != nil; got != tc.composio {
				t.Errorf("Composio on = %v, want %v", got, tc.composio)
			}
			if got := h.ConnectedApps != nil; got != tc.apps {
				t.Fatalf("connected apps on = %v, want %v", got, tc.apps)
			}
			if h.TaskService.RemoteAppsOnly != tc.remoteOnly || (h.TaskService.Composio != nil) != tc.apps {
				t.Errorf("task overlay: builder set = %v, remote only = %v", h.TaskService.Composio != nil, h.TaskService.RemoteAppsOnly)
			}
			if n := composioCalls.Load(); n != 0 {
				t.Errorf("startup called Composio %d times", n)
			}
			if !tc.apps {
				return
			}
			if got := h.ConnectedApps.RemoteOnly(); got != tc.remoteOnly {
				t.Errorf("remote only = %v, want %v", got, tc.remoteOnly)
			}
			if got := h.ConnectedApps.RemoteApps(); len(got) != tc.remote {
				t.Errorf("remote apps = %+v, want %d", got, tc.remote)
			}
		})
	}
}

func TestRemoteAppsFromEnv(t *testing.T) {
	t.Setenv("MULTICA_APPS_SECRET_KEY", base64.StdEncoding.EncodeToString(make([]byte, secretbox.KeySize)))
	t.Setenv("MULTICA_REMOTE_APPS", "paper")
	t.Setenv("COMPOSIO_API_KEY", "")
	t.Setenv("JWT_SECRET", "remote-apps-wiring")
	t.Setenv("MULTICA_PUBLIC_URL", "https://api.multica.test")
	_, h := NewRouterWithOptions(nil, realtime.NewHub(), events.New(), analytics.NoopClient{}, nil, RouterOptions{})
	if h.ConnectedApps == nil {
		t.Fatal("connected apps are off")
	}
	if apps := h.ConnectedApps.RemoteApps(); len(apps) != 1 || apps[0].Slug != "paper" {
		t.Fatalf("remote apps = %+v, want only paper", apps)
	}
}
