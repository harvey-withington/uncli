package remote

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The methods a paired device may call. Adding one here is a deliberate
// widening of what the network can do: check it belongs (decision 0021).
var pinnedMethods = []string{
	"AddRemoteServer", "AnswerApproval", "AnswerAsk", "AnswerElicitation", "AnswerPairing", "ApplyFolderTemplate",
	"Archive", "ArtifactFiles", "ArtifactLink", "Bootstrap", "BuildContainer", "CLIChannels", "CLIStatus",
	"CallViewTool", "CancelAddRemoteServer", "CancelContainerAccountSignIn", "CancelContainerSignIn",
	"CancelPairing", "CancelSignIn", "CheckForUpdates", "CloseSignInTerminal", "Commands", "Containers",
	"CreateSession", "CreateSessionWith", "Delete", "DeleteSafeEntry", "DeleteWith", "DisablePlugin", "Editors",
	"EnablePlugin", "ExplainCommand", "ExplainPage", "ExplainSize", "FileLink", "FinishContainerAccountSignIn",
	"FinishContainerSignIn", "FinishSignIn", "Focus", "FolderTemplate", "GitRepo", "HasDecisionKey",
	"ImportContainer", "ImportTranscript", "InstallCLI", "InstallHubPlugin", "InstallProvider", "InstallUpdate",
	"Interrupt", "KnownTools", "ListFolder", "MCPCallback", "MCPCancel", "MCPReconnect", "MCPSignIn",
	"MCPSignOut", "MCPToggle", "MakeFolder", "MarkSafe", "MoveSafeEntry", "PageChanges", "Pages", "PairedDevices",
	"Pinned", "PluginHub", "PluginReportURL", "PluginShareURL", "PreviewClasses", "ProviderChannels",
	"ProviderStatus", "PushKey", "PushState", "PushSubscribe", "PushUnsubscribe", "Queue", "ReadArtifact",
	"ReadSignInTerminal", "ReadView", "ReloadPlugins", "RemoteServers", "RemoteStatus", "RemoveContainer",
	"RemoveContainerConfig", "RemovePlugin", "RemoveRemoteServer", "Rename", "ResizeSignInTerminal", "Restart",
	"RevokeDevice", "SafeList", "SaveContainer", "Search", "Send", "SendQueued", "SendWith", "SessionAllowlist",
	"SetAutoSummary", "SetBookmark", "SetCLIVersion", "SetDecisionKey", "SetMode", "SetModel", "SetPinned",
	"SetPreferences", "SetProviderVersion", "SetPushNotifications", "SetResumeCutOff", "SetSafeEntry",
	"SetSafeLabel", "SetShares", "SetSmartBookmark", "SetSortOrder", "SetUnattended", "SetViewContext", "SignIn",
	"SignInProgress", "SignOutContainerAccount", "SignOutContainers", "SignOutGuests",
	"StartContainerAccountSignIn", "StartContainerSignIn", "StartPairing", "StartSignIn", "StartSignInTerminal",
	"StopContainers", "StopSignIn", "SubmitLoginCode", "SuggestedContainers", "SummarisePage", "Teach",
	"TestDecisionModel", "TestNotification", "TestPush", "ThisPCName", "ToggleModifier", "Transcripts",
	"TurnOffRemoteAccess", "UnlockFinish", "UnlockStart", "Unpair", "Unqueue", "UpdateStatus", "UploadLink", "Usage",
	"UsageReport", "WatchFiles", "WatchRead", "WriteSignInTerminal",
}

func TestRPCMethods(t *testing.T) {
	if got := RPCMethods(); !slices.Equal(got, pinnedMethods) {
		t.Errorf("RPC methods changed:\n got %q\nwant %q", got, pinnedMethods)
	}
	ct := reflect.TypeOf(&client{})
	for _, m := range rpcMethods {
		if _, ok := ct.MethodByName(m); !ok {
			t.Errorf("%s is listed but the client has no such method", m)
		}
	}
	// What stays at the server's own screen.
	for _, m := range []string{"OpenFolder", "OpenFile", "OpenPath", "RevealFile", "RevealCLI",
		"SignInTerminal", "SetRemoteAccess",
		"InstallWSL", "Theme",
		"ArtifactPath", "ClipboardFiles", "DescribePaths", "DescribeAttachments"} {
		if rpcNames[m] {
			t.Errorf("%s must not be reachable remotely", m)
		}
	}
}

// A host's own UNCLI offers its page what a device may call, less push and
// updates and choosing the CLIs' versions and plugins; never what needs the server's screen.
func TestEmbeddedMethods(t *testing.T) {
	ct := reflect.TypeOf(&client{})
	got := EmbeddedMethods()
	for _, m := range got {
		if _, ok := ct.MethodByName(m); !ok {
			t.Errorf("%s is offered but the client has no such method", m)
		}
	}
	for _, m := range []string{"InstallCLI", "InstallProvider", "StartSignIn", "FinishSignIn", "SignInProgress", "StopSignIn", "Send", "AnswerApproval"} {
		if !slices.Contains(got, m) {
			t.Errorf("a host's page can't call %s", m)
		}
	}
	for _, m := range []string{"PushSubscribe", "TestPush", "InstallUpdate", "CheckForUpdates", "SignInTerminal", "StartSignInTerminal", "WriteSignInTerminal", "OpenFolder",
		"SetPreferences", "SetResumeCutOff", "SetSmartBookmark", "SetAutoSummary", "SetDecisionKey", "TestDecisionModel", "TestNotification",
		"RemoteServers", "AddRemoteServer", "CancelAddRemoteServer", "RemoveRemoteServer", "ThisPCName",
		"BuildContainer", "SaveContainer", "RemoveContainer", "RemoveContainerConfig", "StopContainers", "SuggestedContainers", "ImportContainer",
		"StartContainerSignIn", "FinishContainerAccountSignIn", "SignOutContainerAccount", "SignOutGuests",
		"SetCLIVersion", "SetProviderVersion", "EnablePlugin", "DisablePlugin", "ReloadPlugins", "PluginHub", "InstallHubPlugin", "RemovePlugin",
		"RemoteStatus", "PairedDevices", "StartPairing", "CancelPairing", "AnswerPairing", "RevokeDevice", "TurnOffRemoteAccess", "UnlockStart", "Unpair", "UnlockFinish"} {
		if slices.Contains(got, m) {
			t.Errorf("%s must not be offered to a host's page", m)
		}
	}
	if n := len(got); n != len(slices.Compact(slices.Sorted(slices.Values(got)))) {
		t.Errorf("a host's page is offered a method twice: %q", got)
	}
}

type target struct{ calls []string }

func (t *target) Echo(s string, n int) (string, error) { return s + "!", nil }
func (t *target) Fail() error                          { return errors.New("it broke") }
func (t *target) Many() (int, string)                  { return 1, "a" }
func (t *target) Ctx(ctx context.Context, s string) string {
	if ctx == nil {
		return "no ctx"
	}
	return s
}
func (t *target) Boom()   { panic("boom") }
func (t *target) Secret() {}

func raw(vs ...any) []json.RawMessage {
	out := []json.RawMessage{}
	for _, v := range vs {
		b, _ := json.Marshal(v)
		out = append(out, b)
	}
	return out
}

func TestDispatch(t *testing.T) {
	names := map[string]bool{"Echo": true, "Fail": true, "Many": true, "Ctx": true, "Boom": true}
	tg := &target{}
	ctx := context.Background()
	if res, err := dispatch(ctx, tg, names, "Echo", raw("hi", 2)); err != nil || res != "hi!" {
		t.Errorf("Echo = %v, %v", res, err)
	}
	if _, err := dispatch(ctx, tg, names, "Echo", raw("hi")); err == nil || err.Code != errInvalidParams {
		t.Errorf("wrong count = %v", err)
	}
	if _, err := dispatch(ctx, tg, names, "Echo", raw(1, 2)); err == nil || err.Code != errInvalidParams {
		t.Errorf("wrong type = %v", err)
	}
	if _, err := dispatch(ctx, tg, names, "Fail", nil); err == nil || err.Code != errApp || err.Message != "it broke" {
		t.Errorf("Fail = %v", err)
	}
	if res, err := dispatch(ctx, tg, names, "Many", nil); err != nil || !reflect.DeepEqual(res, []any{1, "a"}) {
		t.Errorf("Many = %v, %v", res, err)
	}
	if res, err := dispatch(ctx, tg, names, "Ctx", raw("x")); err != nil || res != "x" {
		t.Errorf("Ctx = %v, %v", res, err)
	}
	if _, err := dispatch(ctx, tg, names, "Boom", nil); err == nil || err.Code != errInternal {
		t.Errorf("Boom = %v", err)
	}
	// Exported but not listed: as good as missing.
	if _, err := dispatch(ctx, tg, names, "Secret", nil); err == nil || err.Code != errMethodNotFound {
		t.Errorf("Secret = %v", err)
	}
}

type bigTarget struct{}

func (bigTarget) Big() string   { return strings.Repeat("page ", 4000) }
func (bigTarget) Small() string { return "hi" }

// A large reply is gzipped for a client that takes it (a long session's
// pages, on a phone); a small one, or one to a client that doesn't, isn't.
func TestRPCGzipsLargeReplies(t *testing.T) {
	names := map[string]bool{"Big": true, "Small": true}
	call := func(method, accept string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`"}`))
		if accept != "" {
			r.Header.Set("Accept-Encoding", accept)
		}
		w := httptest.NewRecorder()
		serveRPC(w, r, bigTarget{}, names)
		return w
	}
	w := call("Big", "gzip, deflate, br")
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("not gzipped: %v", w.Header())
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	var reply struct{ Result string }
	if err := json.NewDecoder(zr).Decode(&reply); err != nil || len(reply.Result) != 20000 {
		t.Errorf("reply = %d chars, %v", len(reply.Result), err)
	}
	for _, c := range []struct{ method, accept string }{{"Small", "gzip"}, {"Big", ""}, {"Big", "gzip;q=0, br"}} {
		w := call(c.method, c.accept)
		if w.Header().Get("Content-Encoding") != "" || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s with %q: %v", c.method, c.accept, w.Header())
		}
	}
}

func TestAcceptsGzip(t *testing.T) {
	for h, want := range map[string]bool{"gzip": true, "deflate, gzip;q=1.0": true, "GZIP": true, "br": false, "": false, "gzip; q=0": false} {
		if got := acceptsGzip(h); got != want {
			t.Errorf("acceptsGzip(%q) = %v", h, got)
		}
	}
}
