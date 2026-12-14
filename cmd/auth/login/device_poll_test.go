package login

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/t1nk333r/drivetek-connect-cli/internal/api"
)

func TestPollOutcome(t *testing.T) {
	cases := []struct {
		message     string
		seenPending bool
		want        devicePollOutcome
	}{
		{"Code not yet verified", false, pollPending},
		{"", false, pollPending},
		{"Code expired", true, pollExpired},
		{"Code not found", false, pollUnknown},
		{"Code not found", true, pollClaimed},
	}
	for _, c := range cases {
		if got := pollOutcome(c.message, c.seenPending); got != c.want {
			t.Errorf("pollOutcome(%q, %v) = %v, want %v", c.message, c.seenPending, got, c.want)
		}
	}
}

// pollServer answers each poll with the next of replies (the server's
// wrapper message), repeating the last; "verified" answers with a token.
func pollServer(t *testing.T, replies ...string) *api.Client {
	t.Helper()
	var mu sync.Mutex
	next := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/auth/device-web-auth/poll/") {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		reply := replies[min(next, len(replies)-1)]
		next++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if reply == "verified" {
			fmt.Fprint(w, `{"success":true,"error":false,"message":"Code verified and session created","data":{"verified":true,"token":"tok"}}`)
			return
		}
		fmt.Fprintf(w, `{"success":true,"error":false,"message":%q,"data":{"verified":false}}`, reply)
	}))
	t.Cleanup(srv.Close)
	client, err := api.NewClient(api.ClientConfig{BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func poll(client *api.Client) (string, error) {
	return pollForSession(client, "ABCD-1234", time.Now().Add(time.Minute), 5*time.Millisecond)
}

func TestPollForSessionClaimedByAnotherPoller(t *testing.T) {
	// The first "not found" (a replica behind the new code) must not stop the
	// login; "not found" after the code was seen waiting means it was claimed.
	client := pollServer(t, "Code not found", "Code not yet verified", "Code not found")
	if _, err := poll(client); !errors.Is(err, errCodeClaimed) {
		t.Fatalf("err = %v, want errCodeClaimed", err)
	}
}

func TestPollForSessionExpired(t *testing.T) {
	client := pollServer(t, "Code expired")
	if _, err := poll(client); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("err = %v, want code expired", err)
	}
}

func TestPollForSessionApproved(t *testing.T) {
	client := pollServer(t, "Code not found", "Code not yet verified", "verified")
	token, err := poll(client)
	if err != nil || token != "tok" {
		t.Fatalf("token, err = %q, %v; want tok, nil", token, err)
	}
}
