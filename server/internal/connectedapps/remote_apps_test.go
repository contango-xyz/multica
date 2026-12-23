package connectedapps

import (
	"slices"
	"testing"

	"github.com/multica-ai/multica/server/pkg/remotemcp"
)

func TestBuiltinRemoteAppsAreCurated(t *testing.T) {
	for _, app := range BuiltinRemoteApps {
		if _, ok := Curated(app.Slug); !ok {
			t.Errorf("%s is built in but not in the curated catalog", app.Slug)
		}
	}
	if !slices.ContainsFunc(BuiltinRemoteApps, func(a RemoteApp) bool {
		return a == RemoteApp{Slug: "paper", Name: "Paper", Endpoint: "https://mcp.paper.design", Category: "design"}
	}) {
		t.Error("Paper is not built in")
	}
}

func TestParseRemoteApps(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      []RemoteApp
		errs      int
	}{
		{name: "unset means built in", raw: "  ", want: BuiltinRemoteApps},
		{name: "a selection", raw: " Paper ,", want: BuiltinRemoteApps[1:]},
		{name: "an added app", raw: "mobbin,my-tool=https://mcp.example.com/v1", want: []RemoteApp{
			BuiltinRemoteApps[0], {Slug: "my-tool", Name: "My Tool", Endpoint: "https://mcp.example.com/v1"},
		}},
		{name: "a built-in app at another address", raw: "paper=https://paper.example.com", want: []RemoteApp{
			{Slug: "paper", Name: "Paper", Endpoint: "https://paper.example.com", Category: "design"},
		}},
		{name: "invalid entries are left out", raw: "nope,paper,paper,a=http://x.example.com,b=https://,multica_apps=https://x.example.com,../x=https://x.example.com,q=https://x.example.com/?a=b,u=https://u:p@x.example.com", want: BuiltinRemoteApps[1:], errs: 8},
		{name: "nothing valid offers nothing", raw: "nope", errs: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, errs := ParseRemoteApps(tc.raw)
			if !slices.Equal(got, tc.want) || len(errs) != tc.errs {
				t.Fatalf("got %+v, %v; want %+v and %d errors", got, errs, tc.want, tc.errs)
			}
			if got == nil {
				t.Fatal("nil would offer the built-in apps")
			}
		})
	}
}

func TestRemoteScopes(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		scopes, server, want []string
	}{
		{name: "the app's own list wins", scopes: []string{"openid"}, server: []string{"openid", "offline_access"}, want: []string{"openid"}},
		{name: "no list asks for a refresh token", server: []string{"email", "offline_access"}, want: []string{"offline_access"}},
		{name: "no list and no such scope", server: []string{"email"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := remoteScopes(remotemcp.OAuthMetadata{Scopes: tc.scopes, ServerScopes: tc.server})
			if !slices.Equal(got, tc.want) {
				t.Fatalf("scopes = %v, want %v", got, tc.want)
			}
		})
	}
}
