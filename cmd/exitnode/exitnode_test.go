package exitnode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fosrl/newt/newtconfig"
	"github.com/t1nk333r/drivetek-connect-cli/internal/api"
)

// fakeServer keeps one device's offer as EXIT-NODES.md describes it.
type fakeServer struct {
	reason   string
	offer    *api.DeviceExitNodeOffer
	secrets  int
	requests []api.SetDeviceExitNodeRequest
}

func (f *fakeServer) state() *api.DeviceExitNode {
	s := &api.DeviceExitNode{Allowed: f.reason == "", Reason: f.reason}
	if f.offer != nil {
		o := *f.offer
		s.Offer = &o
	}
	return s
}

func (f *fakeServer) GetDeviceExitNode(string, string) (*api.DeviceExitNode, error) {
	return f.state(), nil
}

func (f *fakeServer) SetDeviceExitNode(_ string, req api.SetDeviceExitNodeRequest) (*api.DeviceExitNode, error) {
	f.requests = append(f.requests, req)
	created := f.offer == nil
	if created {
		f.offer = &api.DeviceExitNodeOffer{SiteResourceID: 71, Status: "pending"}
	}
	f.offer.Name, f.offer.Enabled = req.Name, req.Enabled
	s := f.state()
	if created || req.NewCredentials {
		f.secrets++
		s.Credentials = &api.DeviceExitNodeCredentials{ID: "node", Secret: strings.Repeat("s", f.secrets)}
	}
	return s, nil
}

func (f *fakeServer) DeleteDeviceExitNode(string, string) error {
	f.offer = nil
	return nil
}

func testDevice(t *testing.T, f *fakeServer) *device {
	return &device{api: f, orgID: "org", olmID: "olm", endpoint: "https://connect.example.com",
		file: filepath.Join(t.TempDir(), "config", "exit-node.json")}
}

func readFile(t *testing.T, d *device) credentials {
	t.Helper()
	data, err := os.ReadFile(d.file)
	if err != nil {
		t.Fatal(err)
	}
	var c credentials
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestOfferSavesCredentialsTheConnectorReads(t *testing.T) {
	d := testDevice(t, &fakeServer{})
	offer, err := d.offer("Luna")
	if err != nil {
		t.Fatal(err)
	}
	if offer.Status != "pending" || offer.Name != "Luna" || !offer.Enabled {
		t.Errorf("offer: %+v", offer)
	}
	info, err := os.Stat(d.file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("credentials file has mode %v, want nobody else to read it", info.Mode().Perm())
	}

	for _, name := range []string{"CONFIG_FILE", "NEWT_ID", "NEWT_SECRET", "PANGOLIN_ENDPOINT"} {
		t.Setenv(name, "")
	}
	cfg, err := newtconfig.Load(newtconfig.Options{DefaultConfigFile: d.file})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Endpoint != d.endpoint || cfg.ID != "node" || cfg.Secret != "s" {
		t.Errorf("the connector read endpoint %q, id %q and a secret of %d characters", cfg.Endpoint, cfg.ID, len(cfg.Secret))
	}
}

func TestStopAndOfferKeepTheCredentials(t *testing.T) {
	f := &fakeServer{}
	d := testDevice(t, f)
	if _, err := d.offer("Luna"); err != nil {
		t.Fatal(err)
	}
	f.offer.Status = "approved"
	if err := d.stop(); err != nil {
		t.Fatal(err)
	}
	if f.offer.Enabled || f.offer.Name != "Luna" {
		t.Errorf("after stop: %+v", f.offer)
	}
	offer, err := d.offer("Luna")
	if err != nil {
		t.Fatal(err)
	}
	if !offer.Enabled || offer.Status != "approved" || f.secrets != 1 {
		t.Errorf("offered again: %+v after %d secrets, want it approved with the first", offer, f.secrets)
	}
}

func TestOfferReplacesMissingOrForeignCredentials(t *testing.T) {
	f := &fakeServer{}
	d := testDevice(t, f)
	if _, err := d.offer("Luna"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(d.file); err != nil {
		t.Fatal(err)
	}
	if _, err := d.offer("Luna"); err != nil {
		t.Fatal(err)
	}
	if c := readFile(t, d); c.Secret != "ss" {
		t.Errorf("a lost file wasn't replaced with new credentials")
	}

	c := readFile(t, d)
	c.OrgID = "another"
	if err := d.save(c); err != nil {
		t.Fatal(err)
	}
	if err := d.stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.offer("Luna"); err != nil {
		t.Fatal(err)
	}
	if c := readFile(t, d); c.Secret != "sss" || c.OrgID != "org" {
		t.Errorf("another organization's credentials were kept")
	}
}

func TestRemove(t *testing.T) {
	f := &fakeServer{}
	d := testDevice(t, f)
	if err := d.remove(); err == nil {
		t.Error("removing nothing succeeded")
	}
	if _, err := d.offer("Luna"); err != nil {
		t.Fatal(err)
	}
	if err := d.remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(d.file); !os.IsNotExist(err) {
		t.Errorf("credentials file is still there: %v", err)
	}
}

func TestOfferRefused(t *testing.T) {
	f := &fakeServer{reason: "off"}
	d := testDevice(t, f)
	if _, err := d.offer("Luna"); err == nil || !strings.Contains(err.Error(), "organization") {
		t.Errorf("got %v, want the organization's refusal", err)
	}
	if len(f.requests) != 0 {
		t.Error("asked the server to offer although it isn't allowed")
	}
}

func TestDescribe(t *testing.T) {
	offer := func(status string, enabled, online bool) *api.DeviceExitNodeOffer {
		return &api.DeviceExitNodeOffer{Name: "Luna", Status: status, Enabled: enabled, Online: online}
	}
	for _, c := range []struct {
		name  string
		state api.DeviceExitNode
		want  string
	}{
		{"never offered", api.DeviceExitNode{Allowed: true}, "Offer it with"},
		{"not allowed", api.DeviceExitNode{Reason: "off"}, "Not an exit node: your organization"},
		{"waiting", api.DeviceExitNode{Allowed: true, Offer: offer("pending", true, false)}, "waits for"},
		{"waiting, organization said no since", api.DeviceExitNode{Reason: "off", Offer: offer("pending", true, false)}, "can't be approved now"},
		{"turned off", api.DeviceExitNode{Allowed: true, Offer: offer("approved", false, true)}, "turned off"},
		{"not running", api.DeviceExitNode{Allowed: true, Offer: offer("approved", true, false)}, "not running"},
		{"running", api.DeviceExitNode{Allowed: true, Offer: offer("approved", true, true)}, "on and running"},
		{"running, organization said no since", api.DeviceExitNode{Reason: "off", Offer: offer("approved", true, true)}, "nobody can use it now: your organization"},
	} {
		if got := describe(&c.state); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q in it", c.name, got, c.want)
		}
	}
}
