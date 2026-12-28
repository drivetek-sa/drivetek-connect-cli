package newt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Every message type has to be sorted into "the tunnel needs it" or "off", so
// one that a later version adds is looked at when the copy is refreshed.
func TestInternetOnlyMessagesAreSorted(t *testing.T) {
	off := []string{
		"newt/blueprint/results",
		"newt/browsergateway/add", "newt/browsergateway/remove",
		"newt/certs/add", "newt/certs/remove",
		"newt/healthcheck/add", "newt/healthcheck/disable", "newt/healthcheck/enable", "newt/healthcheck/remove",
		"newt/healthcheck/status/request",
		"newt/pam/connection",
		"newt/socket/check", "newt/socket/fetch",
		"newt/tcp/add", "newt/tcp/remove", "newt/udp/add", "newt/udp/remove",
		"newt/wg/client-identities/add",
	}
	sorted := map[string]bool{}
	for _, m := range append(off, internetOnlyMessages...) {
		if sorted[m] {
			t.Errorf("%s is listed twice", m)
		}
		sorted[m] = true
	}
	found := map[string]bool{}
	re := regexp.MustCompile(`RegisterHandler\("([^"]+)"`)
	for _, pattern := range []string{"*.go", "../clients/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range re.FindAllStringSubmatch(string(src), -1) {
				found[m[1]] = true
			}
		}
	}
	for m := range found {
		if !sorted[m] {
			t.Errorf("%s is new: decide whether internet-only mode may act on it", m)
		}
	}
	for m := range sorted {
		if !found[m] {
			t.Errorf("%s no longer exists", m)
		}
	}
}

func TestInternetOnlyConfigTurnsEverythingElseOff(t *testing.T) {
	got := internetOnlyConfig(Config{
		InternetOnly: true, DisableClients: true, UseNativeInterface: true, UseNativeMainInterface: true,
		BlueprintFile: "a", ProvisioningBlueprintFile: "b", UpdownScript: "c", DockerSocket: "d", Kubernetes: true,
		Endpoint: "https://connect.example.com", ID: "id",
	})
	want := Config{InternetOnly: true, DisableSSH: true, Endpoint: "https://connect.example.com", ID: "id"}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Errorf("got  %s\nwant %s", a, b)
	}
}

// A server that asks for a health check of the device's network must not get a
// connection, and its Docker question no answer.
func TestInternetOnlyIgnoresConnectorMessages(t *testing.T) {
	run := func(internetOnly bool) (wasProbed, answered bool) {
		probed := make(chan struct{}, 8)
		lan := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			select {
			case probed <- struct{}{}:
			default:
			}
		}))
		defer lan.Close()
		host, port, _ := strings.Cut(strings.TrimPrefix(lan.URL, "http://"), ":")
		replies := make(chan string, 64)
		sent := make(chan struct{})
		mux := http.NewServeMux()
		mux.HandleFunc("/api/v1/auth/newt/get-token", func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]string{"token": "t", "serverVersion": "1.28.3"}})
		})
		mux.HandleFunc("/api/v1/ws", func(w http.ResponseWriter, r *http.Request) {
			c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer c.Close()
			var portNumber int
			json.Unmarshal([]byte(port), &portNumber)
			for _, m := range []map[string]any{
				{"type": "newt/healthcheck/add", "data": map[string]any{"targets": []map[string]any{{
					"id": 1, "hcEnabled": true, "hcPath": "/", "hcScheme": "http", "hcMode": "http",
					"hcHostname": host, "hcPort": portNumber, "hcInterval": 1, "hcUnhealthyInterval": 1, "hcTimeout": 1, "hcMethod": "GET",
				}}}},
				{"type": "newt/socket/check", "data": map[string]any{}},
			} {
				c.WriteJSON(m)
			}
			close(sent)
			for {
				var m struct {
					Type string `json:"type"`
				}
				if err := c.ReadJSON(&m); err != nil {
					return
				}
				replies <- m.Type
			}
		})
		server := httptest.NewServer(mux)
		defer server.Close()

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		n, err := Init(ctx, Config{
			Endpoint: server.URL, ID: "id", Secret: "secret", LogLevel: "ERROR", DNS: "9.9.9.9", MTU: 1280,
			ConfigFile: filepath.Join(t.TempDir(), "c.json"), DisableSSH: true, InternetOnly: internetOnly,
			PingInterval: time.Second, PingTimeout: time.Second,
		})
		if err != nil {
			t.Fatal(err)
		}
		go n.Start(ctx)
		select {
		case <-sent:
		case <-time.After(10 * time.Second):
			t.Fatal("the connector didn't connect")
		}
		deadline := time.After(3 * time.Second)
		for {
			select {
			case <-probed:
				wasProbed = true
			case m := <-replies:
				answered = answered || m == "newt/socket/status"
			case <-deadline:
				return wasProbed, answered
			}
			if wasProbed && answered {
				return wasProbed, answered
			}
		}
	}

	if probed, answered := run(false); !probed || !answered {
		t.Fatalf("a site connector: probed %t, answered %t, want both (test setup)", probed, answered)
	}
	if probed, answered := run(true); probed || answered {
		t.Errorf("internet-only: probed %t, answered %t, want neither", probed, answered)
	}
}
