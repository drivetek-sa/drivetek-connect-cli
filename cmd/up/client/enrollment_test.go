package client

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/cobra"
)

// enrollCmd is a command with just the flags resolveEnrollmentKey reads.
func enrollCmd(opts *ClientUpCmdOpts) *cobra.Command {
	cmd := &cobra.Command{}
	cmd.Flags().StringVar(&opts.EnrollmentKey, "enrollment-key", "", "")
	cmd.Flags().StringVar(&opts.EnrollmentName, "enrollment-name", "", "")
	return cmd
}

// fakeEnrollServer answers the enroll route and counts the calls.
func fakeEnrollServer(t *testing.T, calls *int) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"clientId":7,"orgId":"acme","niceId":"tidy-otter","name":"web1","olmId":"olm1","secret":"s3cret","roleIds":[]},"success":true,"error":false,"status":201}`))
	}))
	t.Cleanup(ts.Close)
	return ts
}

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SUDO_USER", "")
	t.Setenv("DRIVETEK_CONNECT_ENROLLMENT_KEY", "")
	t.Setenv("DRIVETEK_CONNECT_SUBPROCESS", "")
}

func TestEnrollmentKeyFlagEnrollsOnceAndSetsTheCredentials(t *testing.T) {
	isolate(t)
	calls := 0
	ts := fakeEnrollServer(t, &calls)

	for run := 1; run <= 2; run++ {
		opts := ClientUpCmdOpts{Endpoint: ts.URL}
		cmd := enrollCmd(&opts)
		if err := cmd.Flags().Set("enrollment-key", "key1.secret"); err != nil {
			t.Fatal(err)
		}
		if err := resolveEnrollmentKey(cmd, &opts); err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if opts.ID != "olm1" || opts.Secret != "s3cret" || opts.OrgID != "acme" {
			t.Fatalf("run %d: opts %+v", run, opts)
		}
	}
	if calls != 1 {
		t.Fatalf("server called %d times, want 1 (the second run reuses the client)", calls)
	}
}

func TestEnrollmentKeyFromTheEnvironment(t *testing.T) {
	isolate(t)
	calls := 0
	ts := fakeEnrollServer(t, &calls)
	t.Setenv("DRIVETEK_CONNECT_ENROLLMENT_KEY", "key1.secret")

	// Used when no credentials are given; an --org given stays.
	opts := ClientUpCmdOpts{Endpoint: ts.URL, OrgID: "chosen"}
	if err := resolveEnrollmentKey(enrollCmd(&opts), &opts); err != nil {
		t.Fatal(err)
	}
	if opts.ID != "olm1" || opts.OrgID != "chosen" {
		t.Fatalf("opts %+v", opts)
	}

	// Ignored when credentials are already given, e.g. inherited by the
	// subprocess, which gets --id and --secret from its parent.
	given := ClientUpCmdOpts{Endpoint: ts.URL, ID: "olmX", Secret: "sX"}
	if err := resolveEnrollmentKey(enrollCmd(&given), &given); err != nil {
		t.Fatal(err)
	}
	if given.ID != "olmX" {
		t.Fatalf("credentials replaced: %+v", given)
	}
	t.Setenv("DRIVETEK_CONNECT_SUBPROCESS", "1")
	sub := ClientUpCmdOpts{Endpoint: ts.URL}
	if err := resolveEnrollmentKey(enrollCmd(&sub), &sub); err != nil || sub.ID != "" {
		t.Fatalf("subprocess enrolled: %+v, %v", sub, err)
	}
	if calls != 1 {
		t.Fatalf("server called %d times, want 1", calls)
	}
}

func TestEnrollmentKeyFlagErrors(t *testing.T) {
	isolate(t)

	noEndpoint := ClientUpCmdOpts{}
	cmd := enrollCmd(&noEndpoint)
	_ = cmd.Flags().Set("enrollment-key", "key1.secret")
	if err := resolveEnrollmentKey(cmd, &noEndpoint); err == nil {
		t.Error("an enrollment key without --endpoint was accepted")
	}

	withID := ClientUpCmdOpts{Endpoint: "https://connect.example.com", ID: "olm1", Secret: "s"}
	cmd = enrollCmd(&withID)
	_ = cmd.Flags().Set("enrollment-key", "key1.secret")
	if err := resolveEnrollmentKey(cmd, &withID); err == nil {
		t.Error("--enrollment-key with --id was accepted")
	}

	malformed := ClientUpCmdOpts{Endpoint: "https://connect.example.com"}
	cmd = enrollCmd(&malformed)
	_ = cmd.Flags().Set("enrollment-key", "not-a-key")
	if err := resolveEnrollmentKey(cmd, &malformed); err == nil {
		t.Error("a malformed key was accepted")
	}
}
