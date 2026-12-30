package integration

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	respdb "github.com/SocialRoots/rootshoot-responsecapture.git/pkg/db"
	respdbtest "github.com/SocialRoots/rootshoot-responsecapture.git/pkg/dbtest"
	"github.com/SocialRoots/rootshoots-utils/authz/ginmw"
	"github.com/SocialRoots/rootshoots-utils/httpclient"
	"github.com/SocialRoots/sr-email/pkg/email"
	emailsets "github.com/SocialRoots/sr-email/settings"
)

// stubNotesNotifications answers the NOTES/NOTIFICATIONS calls the RESPONSES
// reply handler makes (note lookup, writability, activity, notification
// volume).
func stubNotesNotifications(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/note/link/notekey123/writable":
			w.Write([]byte(`{"writable":true}`))
		case r.URL.Path == "/note/link/notekey123":
			w.Write([]byte(`{"note":{"id":42,"link":"notekey123","sender":{"email":"sender@example.com","user_key":"user-sender","display_name":"Sender Name"},"user_cap_key":{"capability_key":"cap-42"}}}`))
		case strings.HasPrefix(r.URL.Path, "/note/id/") && strings.Contains(r.URL.Path, "/activity/"):
			w.Write([]byte(`{"ok":true}`))
		case strings.HasPrefix(r.URL.Path, "/notifications/notes/get/volume/"):
			w.Write([]byte(`{"volume":"normal"}`))
		case strings.HasPrefix(r.URL.Path, "/notifications/mentions/add/reply/"):
			w.Write([]byte(`{"error":""}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"not found"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// TestEmailReply_WorkerToResponsesAPI drives the real email worker
// (SaveToInbox + ProcessInbox) against the booted RS-RESPONSES API and
// asserts the reply lands in the responses DB with the link-derived identity.
func TestEmailReply_WorkerToResponsesAPI(t *testing.T) {
	// RESPONSES resolves note metadata + notification volume over httpclient.
	stubURL := stubNotesNotifications(t)
	httpclient.Configure(httpclient.Config{
		ResolveURL:   func(service string) string { return stubURL },
		DisableCache: true,
	})

	conn, err := respdb.PGXConnect()
	if err != nil {
		t.Fatalf("responses db connect: %v", err)
	}
	defer conn.Close()
	respdbtest.TruncateResponsesTables(t, conn)

	// The reply endpoint validates X-SR-Internal-Token against ginmw's token.
	const token = "test-internal-token"
	restoreToken := ginmw.SetInternalTokenForTest(token)
	defer restoreToken()

	origDir, origURL, origToken := emailsets.EmailStoreDir, emailsets.ResponsesServiceURL, emailsets.InternalToken
	emailsets.EmailStoreDir = t.TempDir()
	emailsets.ResponsesServiceURL = responsesServerURL
	emailsets.InternalToken = token
	defer func() {
		emailsets.EmailStoreDir = origDir
		emailsets.ResponsesServiceURL = origURL
		emailsets.InternalToken = origToken
	}()

	raw := []byte("timestamp=1721234567&token=abc&signature=whatever" +
		"&recipient=notekey123@mg.org&sender=jane@example.com" +
		"&from=Jane+Smith+%3Cjane%40example.com%3E&stripped-text=my+reply")
	if _, err := email.SaveToInbox(raw, "2026-07-10T12:00:00Z", "notekey123@mg.org"); err != nil {
		t.Fatalf("SaveToInbox: %v", err)
	}

	email.ProcessInbox()

	archived, _ := filepath.Glob(filepath.Join(emailsets.EmailStoreDir, "archive", "*.eml"))
	if len(archived) != 1 {
		t.Fatalf("archived messages = %d, want 1 (reply must be forwarded successfully)", len(archived))
	}

	replies, err := respdb.PGXGetRepliesByNoteID(conn, "42")
	if err != nil {
		t.Fatalf("fetch replies: %v", err)
	}
	if len(replies) != 1 {
		t.Fatalf("replies = %d, want 1", len(replies))
	}
	if replies[0].Reply != "my reply" {
		t.Errorf("reply text = %q, want 'my reply'", replies[0].Reply)
	}
	if replies[0].ReplyName != "Jane Smith" {
		t.Errorf("reply name = %q, want 'Jane Smith'", replies[0].ReplyName)
	}
}
