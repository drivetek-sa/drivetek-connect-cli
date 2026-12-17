package enrollment

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/t1nk333r/drivetek-connect-cli/internal/api"
)

type fakeServer struct {
	calls int
	next  int
	err   error
}

func (f *fakeServer) enroll(endpoint, key, name string) (*api.EnrollMachineResponse, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	f.next++
	return &api.EnrollMachineResponse{
		ClientID: f.next,
		OrgID:    "acme",
		NiceID:   "machine-" + name,
		Name:     name,
		OlmID:    "olm" + string(rune('a'+f.next)),
		Secret:   "secret" + string(rune('a'+f.next)),
	}, nil
}

func TestKeyID(t *testing.T) {
	id, err := KeyID(" abc.def.ghi ")
	if err != nil || id != "abc" {
		t.Fatalf("KeyID = %q, %v", id, err)
	}
	for _, bad := range []string{"", "abc", ".abc", "abc."} {
		if _, err := KeyID(bad); err == nil {
			t.Errorf("KeyID(%q) accepted", bad)
		}
	}
}

func TestNormalizeEndpoint(t *testing.T) {
	for in, want := range map[string]string{
		"connect.example.com":           "https://connect.example.com",
		"https://Connect.Example.com/":  "https://connect.example.com",
		"http://10.0.0.1:3000":          "http://10.0.0.1:3000",
		" https://connect.example.com ": "https://connect.example.com",
	} {
		if got := NormalizeEndpoint(in); got != want {
			t.Errorf("NormalizeEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveEnrollsOnceThenReuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "conf", FileName)
	server := &fakeServer{}

	first, isNew, err := Resolve(path, "connect.example.com", "key1.secret", "web1", server.enroll)
	if err != nil || !isNew {
		t.Fatalf("first Resolve: new=%v err=%v", isNew, err)
	}
	if first.OlmID == "" || first.Secret == "" || first.OrgID != "acme" || first.KeyID != "key1" {
		t.Fatalf("first Resolve kept %+v", first)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("file mode %v, want 0600", info.Mode().Perm())
		}
	}

	// Same server (spelled differently) and key: kept, no second client.
	again, isNew, err := Resolve(path, "https://Connect.example.com/", "key1.secret", "web1", server.enroll)
	if err != nil || isNew || again.OlmID != first.OlmID || again.Secret != first.Secret {
		t.Fatalf("second Resolve: %+v new=%v err=%v", again, isNew, err)
	}
	if server.calls != 1 {
		t.Fatalf("server called %d times, want 1", server.calls)
	}

	// Another key, or another server: a client of its own.
	if _, isNew, err := Resolve(path, "connect.example.com", "key2.secret", "web1", server.enroll); err != nil || !isNew {
		t.Fatalf("other key: new=%v err=%v", isNew, err)
	}
	if _, isNew, err := Resolve(path, "other.example.com", "key1.secret", "web1", server.enroll); err != nil || !isNew {
		t.Fatalf("other server: new=%v err=%v", isNew, err)
	}
	machines, err := Load(path)
	if err != nil || len(machines) != 3 {
		t.Fatalf("Load: %d machines, %v", len(machines), err)
	}
}

func TestResolveNeverEnrollsAgainOverAnUnreadableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := &fakeServer{}
	if _, _, err := Resolve(path, "connect.example.com", "key1.secret", "web1", server.enroll); err == nil {
		t.Fatal("Resolve over a broken file succeeded")
	}
	if server.calls != 0 {
		t.Fatalf("server called %d times, want 0", server.calls)
	}
}

func TestResolveKeepsNothingWhenTheServerRefuses(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	server := &fakeServer{err: errors.New("This enrollment key has been revoked")}
	if _, _, err := Resolve(path, "connect.example.com", "key1.secret", "web1", server.enroll); err == nil {
		t.Fatal("Resolve with a refused key succeeded")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a file was written: %v", err)
	}
	if _, _, err := Resolve(path, "connect.example.com", "not-a-key", "web1", server.enroll); err == nil {
		t.Fatal("Resolve with a malformed key succeeded")
	}
}

func TestEnrollMachineCallsTheServer(t *testing.T) {
	var gotPath, gotCSRF, gotCookie string
	var gotBody api.EnrollMachineRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.Method + " " + r.URL.Path
		gotCSRF = r.Header.Get("X-CSRF-Token")
		gotCookie = r.Header.Get("Cookie")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"clientId":7,"orgId":"acme","niceId":"tidy-otter","name":"web1","olmId":"olm1","secret":"s3cret","roleIds":[3]},"success":true,"error":false,"message":"Machine enrolled","status":201}`))
	}))
	defer ts.Close()

	res, err := EnrollWithAPI(ts.URL, "key1.secret", "web1")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "POST /api/v1/drivetek/client/enroll" {
		t.Errorf("request %q", gotPath)
	}
	if gotCSRF != "x-csrf-protection" {
		t.Errorf("CSRF header %q", gotCSRF)
	}
	if gotCookie != "" {
		t.Errorf("sent a session cookie: %q", gotCookie)
	}
	if gotBody.EnrollmentKey != "key1.secret" || gotBody.Name != "web1" {
		t.Errorf("body %+v", gotBody)
	}
	if res.OlmID != "olm1" || res.Secret != "s3cret" || res.OrgID != "acme" || res.ClientID != 7 {
		t.Errorf("response %+v", res)
	}
}

func TestEnrollMachineReportsTheServersRefusal(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"data":null,"success":false,"error":true,"message":"This enrollment key has been revoked","status":401}`))
	}))
	defer ts.Close()
	_, err := EnrollWithAPI(ts.URL, "key1.secret", "web1")
	if err == nil || err.Error() != "This enrollment key has been revoked" {
		t.Fatalf("error %v", err)
	}
}
