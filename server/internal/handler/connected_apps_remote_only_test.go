package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/multica-ai/multica/server/internal/connectedapps"
)

// newRemoteOnlyFixture is a deployment with the apps secret key and no
// Composio: no client, and the composio_mcp_apps flag off.
func newRemoteOnlyFixture(t *testing.T) *remoteAppsFixture {
	t.Helper()
	f := newRemoteAppsFixture(t, func(cfg *connectedapps.Config) {
		cfg.Composio = nil
		cfg.TxStarter = testPool
		cfg.FrontendBaseURL = "https://app.multica.test/"
	})
	f.h.Composio = nil
	withComposioMCPAppsFlag(t, f.h, false)
	return f
}

// connectApp runs the connect handshake for slug and returns where the
// callback sends the browser.
func (f *remoteAppsFixture) connectApp(t *testing.T, connect http.HandlerFunc, slug string) string {
	t.Helper()
	w := httptest.NewRecorder()
	connect(w, appsReqAs(t, testUserID, http.MethodPost, "/connect", map[string]string{"toolkit_slug": slug}))
	if w.Code != http.StatusOK {
		t.Fatalf("connect %s: %d %s", slug, w.Code, w.Body.String())
	}
	var init ComposioConnectInitResponse
	json.Unmarshal(w.Body.Bytes(), &init)
	authorize, err := url.Parse(init.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	return f.callback(t, "state="+url.QueryEscape(authorize.Query().Get("state"))+"&code=auth-code")
}

func (f *remoteAppsFixture) overview(t *testing.T) AppsOverviewResponse {
	t.Helper()
	w := httptest.NewRecorder()
	f.h.GetAppsOverview(w, appsReqAs(t, testUserID, http.MethodGet, "/api/apps", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", w.Code, w.Body.String())
	}
	var out AppsOverviewResponse
	json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func TestRemoteAppsOnly_CatalogConnectAndRun(t *testing.T) {
	f := newRemoteOnlyFixture(t)
	ctx := context.Background()

	for _, view := range []string{"", "?view=all"} {
		w := httptest.NewRecorder()
		f.h.ListAppCatalog(w, appsReqAs(t, testUserID, http.MethodGet, "/api/apps/catalog"+view, nil))
		var catalog struct {
			Apps []AppCatalogEntry `json:"apps"`
		}
		json.Unmarshal(w.Body.Bytes(), &catalog)
		slugs := []string{}
		for _, app := range catalog.Apps {
			slugs = append(slugs, app.Slug)
		}
		if strings.Join(slugs, ",") != "mobbin,paper" {
			t.Fatalf("catalog%s = %v, want the remote apps only", view, slugs)
		}
	}

	// The fixture's Composio gmail account stays stored but is not offered.
	if personal := f.overview(t).Personal; len(personal) != 0 {
		t.Fatalf("overview lists accounts nothing can use: %+v", personal)
	}
	for name, call := range map[string]*httptest.ResponseRecorder{
		"connect": func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			f.h.ConnectPersonalApp(w, appsReqAs(t, testUserID, http.MethodPost, "/connect", map[string]string{"toolkit_slug": "gmail"}))
			return w
		}(),
		"team connect": func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			f.h.ConnectTeamApp(w, appsReqAs(t, testUserID, http.MethodPost, "/connect", map[string]string{"toolkit_slug": "gmail"}))
			return w
		}(),
		"tools": func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			f.h.ListAppTools(w, appsReqAs(t, testUserID, http.MethodGet, "/api/apps/tools?toolkit_slug=gmail", nil))
			return w
		}(),
		"toolkits": func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			f.h.ListComposioToolkits(w, appsReqAs(t, testUserID, http.MethodGet, "/api/integrations/composio/toolkits", nil))
			return w
		}(),
	} {
		if call.Code < 400 || call.Code >= 500 {
			t.Errorf("%s for a Composio app: %d %s, want a refusal", name, call.Code, call.Body.String())
		}
	}

	if loc := f.connectApp(t, f.h.ConnectPersonalApp, "paper"); loc != "https://app.multica.test/settings?connected=paper&tab=apps" {
		t.Fatalf("callback redirect = %q", loc)
	}
	if loc := f.callback(t, "state=forged&code=x"); loc != "https://app.multica.test/settings?error=composio_connect_failed&tab=apps" {
		t.Fatalf("failed callback redirect = %q", loc)
	}
	if personal := f.overview(t).Personal; len(personal) != 1 || personal[0].ToolkitSlug != "paper" || personal[0].Status != "active" {
		t.Fatalf("overview personal = %+v", personal)
	}

	if w := f.putAgentApps(t, testUserID, []map[string]string{{"toolkit_slug": "paper", "account_scope": "personal", "level": "write"}}); w.Code != http.StatusOK {
		t.Fatalf("UpdateAgentApps: %d %s", w.Code, w.Body.String())
	}
	// An app the agent kept from an earlier Composio setup is not mounted.
	if _, err := testPool.Exec(ctx, `INSERT INTO agent_app (workspace_id, agent_id, toolkit_slug, account_scope, level) VALUES ($1, $2, 'gmail', 'personal', 'write')`, testWorkspaceID, f.agentID); err != nil {
		t.Fatal(err)
	}
	agent, _ := f.h.Queries.GetAgent(ctx, parseUUID(f.agentID))
	overlay, err := f.h.ConnectedApps.BuildTaskOverlay(ctx, parseUUID(testUserID), agent)
	if err != nil {
		t.Fatal(err)
	}
	if len(overlay.ConnectedApps) != 1 || overlay.ConnectedApps[0].ServerName != "paper" || overlay.ConnectedApps[0].AccountStatus != "connected" {
		t.Fatalf("connected apps = %+v", overlay.ConnectedApps)
	}
	if strings.Contains(string(overlay.MCPOverlay), "access-") || !strings.Contains(string(overlay.MCPOverlay), remoteTestBase+"/api/apps/mcp/paper") {
		t.Fatalf("overlay = %s", overlay.MCPOverlay)
	}

	token := f.token(t)
	body := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_screens","arguments":{}}}`)
	req := httptest.NewRequest(http.MethodPost, connectedapps.GatewayPath+"/paper", body)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	f.h.AppsRemoteGateway(w, withURLParam(req, "app", "paper"))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"type":"image"`) {
		t.Fatalf("paper call: %d %s", w.Code, w.Body.String())
	}
	for tool, args := range map[string]map[string]any{
		"apps_search_tools":       {"app": "gmail"},
		"apps_get_tool":           {"tool": "GMAIL_SEND_EMAIL"},
		"apps_run_tool":           {"tool": "GMAIL_SEND_EMAIL", "arguments": map[string]any{}},
		"apps_request_connection": {"app": "gmail"},
	} {
		if code, text, isError := f.gateway(t, token, tool, args); code != http.StatusOK || !isError {
			t.Errorf("%s for a Composio app: %d %s, want a refusal", tool, code, text)
		}
	}
	if n := len(f.sdk.executions()); n != 0 {
		t.Fatalf("Composio ran %d tools", n)
	}
}

// Rows an earlier Composio setup left behind are neither shown nor in the way
// of a remote app with the same slug, and saving an agent's apps keeps them.
func TestRemoteAppsOnly_IgnoresComposioLeftovers(t *testing.T) {
	f := newRemoteOnlyFixture(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := testPool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO agent_app (workspace_id, agent_id, toolkit_slug, account_scope, level) VALUES ($1, $2, 'gmail', 'team', 'write')`, testWorkspaceID, f.agentID)
	exec(`INSERT INTO workspace_composio_connection (workspace_id, toolkit_slug, connected_account_id, auth_config_id, composio_user_id, connected_by, status)
		VALUES ($1, 'paper', 'ca_leftover_paper', 'ac_x', 'cu_x', $2, 'active')`, testWorkspaceID, testUserID)
	t.Cleanup(func() {
		testPool.Exec(ctx, `DELETE FROM workspace_composio_connection WHERE connected_account_id = 'ca_leftover_paper'`)
	})

	if apps := f.overview(t).AgentApps; len(apps) != 0 {
		t.Fatalf("overview lists agent apps nothing can use: %+v", apps)
	}
	w := httptest.NewRecorder()
	f.h.ListAgentApps(w, withURLParam(appsReqAs(t, testUserID, http.MethodGet, "/apps", nil), "id", f.agentID))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "gmail") {
		t.Fatalf("agent apps: %d %s", w.Code, w.Body.String())
	}

	if w := f.putAgentApps(t, testUserID, []map[string]string{{"toolkit_slug": "paper", "account_scope": "personal", "level": "write"}}); w.Code != http.StatusOK {
		t.Fatalf("UpdateAgentApps: %d %s", w.Code, w.Body.String())
	}
	var kept int
	testPool.QueryRow(ctx, `SELECT count(*) FROM agent_app WHERE agent_id = $1 AND toolkit_slug = 'gmail'`, f.agentID).Scan(&kept)
	if kept != 1 {
		t.Fatal("saving the agent's apps removed one the caller could not see")
	}

	if has, err := f.h.teamAppHasAccount(ctx, parseUUID(testWorkspaceID), "paper"); err != nil || has {
		t.Fatalf("teamAppHasAccount = %v, %v; the Composio account does not count", has, err)
	}
	w = httptest.NewRecorder()
	f.h.RequestTeamApp(w, appsReqAs(t, f.member, http.MethodPost, "/api/apps/team/requests", map[string]string{"toolkit_slug": "paper"}))
	if w.Code >= 300 {
		t.Fatalf("asking for a team account: %d %s", w.Code, w.Body.String())
	}
}

// An account belongs to the address it was connected at: after an operator
// moves the app, its token is never sent to the new address.
func TestRemoteApps_AddressChangeNeedsNewSignIn(t *testing.T) {
	f := newRemoteAppsFixture(t)
	f.connect(t, testUserID)
	f.putAgentApps(t, testUserID, []map[string]string{{"toolkit_slug": "mobbin", "account_scope": "personal", "level": "write"}})
	call := func() {
		f.remote(t, f.token(t), "tools/call", map[string]any{"name": "search_screens", "arguments": map[string]any{}})
	}
	call()
	if len(f.up.tokens) != 1 {
		t.Fatalf("calls before the move = %d, want 1", len(f.up.tokens))
	}

	cfg := f.cfg
	cfg.RemoteApps = []connectedapps.RemoteApp{{Slug: "mobbin", Name: "Mobbin", Endpoint: "https://mcp.elsewhere.test"}}
	moved, err := connectedapps.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	moved.SetResumer(f.h)
	f.h.ConnectedApps = moved
	call()
	if len(f.up.tokens) != 1 || len(f.up.refreshed) != 0 {
		t.Fatalf("the old account's credentials reached the new address: %v %v", f.up.tokens, f.up.refreshed)
	}
	if status := f.personalStatus(t); status != "expired" {
		t.Fatalf("status = %q, want expired", status)
	}
	f.connectApp(t, f.h.ConnectPersonalApp, "mobbin")
	if f.up.registered != 2 || f.personalStatus(t) != "active" {
		t.Fatalf("reconnect: registered %d, status %q", f.up.registered, f.personalStatus(t))
	}
	call()
	if len(f.up.tokens) != 2 {
		t.Fatal("the new account does not work")
	}
}

func TestRemoteAppsOnly_Disconnect(t *testing.T) {
	f := newRemoteOnlyFixture(t)
	f.connectApp(t, f.h.ConnectPersonalApp, "paper")
	f.connectApp(t, f.h.ConnectTeamApp, "paper")
	f.putAgentApps(t, testUserID, []map[string]string{{"toolkit_slug": "paper", "account_scope": "personal", "level": "write"}})
	apps := f.overview(t)
	if len(apps.Personal) != 1 || len(apps.Team) != 1 {
		t.Fatalf("accounts = %+v / %+v", apps.Personal, apps.Team)
	}

	id := apps.Personal[0].ID
	w := httptest.NewRecorder()
	f.h.GetComposioConnectionImpact(w, withURLParam(appsReqAs(t, testUserID, http.MethodGet, "/impact", nil), "id", id))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), f.agentID) {
		t.Fatalf("impact: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	f.h.DeleteComposioConnection(w, withURLParam(appsReqAs(t, f.member, http.MethodDelete, "/", nil), "id", id))
	if w.Code != http.StatusNotFound {
		t.Fatalf("another member's disconnect: %d, want 404", w.Code)
	}
	w = httptest.NewRecorder()
	f.h.DeleteComposioConnection(w, withURLParam(appsReqAs(t, testUserID, http.MethodDelete, "/", nil), "id", id))
	if w.Code != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	f.h.DisconnectTeamApp(w, withURLParam(appsReqAs(t, testUserID, http.MethodDelete, "/", nil), "id", apps.Team[0].ID))
	if w.Code != http.StatusNoContent {
		t.Fatalf("team disconnect: %d %s", w.Code, w.Body.String())
	}
	for _, c := range append(f.overview(t).Personal, f.overview(t).Team...) {
		if c.Status == "active" {
			t.Fatalf("still connected: %+v", c)
		}
	}
}

func TestGetConfigDeclaresRemoteAppsOnly(t *testing.T) {
	read := func(h *Handler) map[string]bool {
		w := httptest.NewRecorder()
		h.GetConfig(w, httptest.NewRequest(http.MethodGet, "/api/config", nil))
		var config struct {
			FeatureFlags map[string]bool `json:"feature_flags"`
		}
		json.Unmarshal(w.Body.Bytes(), &config)
		return config.FeatureFlags
	}
	t.Run("without Composio", func(t *testing.T) {
		if flags := read(newRemoteOnlyFixture(t).h); !flags[RemoteAppsOnlyConfigKey] || flags["composio_mcp_apps"] {
			t.Fatalf("flags = %v", flags)
		}
	})
	t.Run("with Composio", func(t *testing.T) {
		if flags := read(newRemoteAppsFixture(t).h); flags[RemoteAppsOnlyConfigKey] || !flags["composio_mcp_apps"] {
			t.Fatalf("flags = %v", flags)
		}
	})
}
