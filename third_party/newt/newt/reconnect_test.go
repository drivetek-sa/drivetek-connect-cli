package newt

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	gorilla "github.com/gorilla/websocket"
	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"

	"github.com/fosrl/newt/netstack2"
	"github.com/fosrl/newt/util"
)

// person is someone with a client, who opens a page behind the site.
type person struct {
	key  wgtypes.Key
	ip   string
	http *http.Client
	wg   *device.Device
}

func newPerson(t *testing.T, ip string) *person {
	t.Helper()
	key, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	tun, tnet, err := netstack2.CreateNetTUN([]netip.Addr{netip.MustParseAddr(ip)}, nil, 1280)
	if err != nil {
		t.Fatal(err)
	}
	p := &person{key: key, ip: ip, wg: device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))}
	t.Cleanup(p.wg.Close)
	p.http = &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DialContext: tnet.DialContext, DisableKeepAlives: true}}
	return p
}

func (p *person) connect(t *testing.T, site siteTunnel) {
	t.Helper()
	siteKey, err := wgtypes.ParseKey(site.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.wg.IpcSet(fmt.Sprintf("private_key=%s\npublic_key=%s\nendpoint=127.0.0.1:%d\nallowed_ip=0.0.0.0/0\n",
		util.FixKey(p.key.String()), util.FixKey(siteKey.String()), site.Port)); err != nil {
		t.Fatal(err)
	}
	if err := p.wg.Up(); err != nil {
		t.Fatal(err)
	}
}

// opens tells whether the page answers within the time.
func (p *person) opens(page string, within time.Duration) error {
	var err error
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		var r *http.Response
		if r, err = p.http.Get(page); err == nil {
			body, _ := io.ReadAll(r.Body)
			r.Body.Close()
			if string(body) == "the page" {
				return nil
			}
			err = fmt.Errorf("got %q", body)
		}
	}
	return err
}

// siteTunnel is what the connector asks its configuration with.
type siteTunnel struct {
	PublicKey string `json:"publicKey"`
	Port      int    `json:"port"`
	ChainID   string `json:"chainId"`
}

// The websocket can end while the main tunnel isn't up yet, or isn't up again:
// on a bad line, or when the server restarts. The connector asks for its
// configuration again then. The people who are connected to the site directly
// keep their way in, and get what changed in the meantime. Upstream built a
// second tunnel, which closed the socket, and nobody came in until a restart.
func TestSiteReconnectsBeforeItsTunnelIsUp(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "the page") }))
	defer page.Close()
	at, _ := url.Parse(page.URL)
	port, _ := strconv.Atoi(at.Port())
	inside := fmt.Sprintf("http://10.99.0.5:%d/", port)

	stays, leaves, joins := newPerson(t, "100.90.0.2"), newPerson(t, "100.90.0.3"), newPerson(t, "100.90.0.4")
	members := make(chan []*person, 1) // who may use the site, for the next answer
	asked := make(chan siteTunnel, 16)
	sockets := make(chan *gorilla.Conn, 16)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/newt/get-token", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]string{"token": "t", "serverVersion": "1.28.3"}})
	})
	mux.HandleFunc("/api/v1/ws", func(w http.ResponseWriter, r *http.Request) {
		c, err := (&gorilla.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		answered := false
		for {
			var m struct {
				Type string     `json:"type"`
				Data siteTunnel `json:"data"`
			}
			if err := c.ReadJSON(&m); err != nil {
				return
			}
			// The main tunnel never comes up: nobody answers newt/ping/request.
			if m.Type != "newt/wg/get-config" || answered {
				continue
			}
			answered = true
			var peers, targets []any
			for _, p := range <-members {
				peers = append(peers, map[string]any{"publicKey": p.key.PublicKey().String(), "allowedIps": []string{p.ip + "/32"}})
				targets = append(targets, map[string]any{"sourcePrefix": p.ip + "/32", "destPrefix": "10.99.0.5/32", "rewriteTo": "127.0.0.1"})
			}
			if err := c.WriteJSON(map[string]any{"type": "newt/wg/receive-config", "data": map[string]any{
				"chainId": m.Data.ChainID, "ipAddress": "100.90.0.1/24", "peers": peers, "targets": targets,
			}}); err != nil {
				return
			}
			asked <- m.Data
			sockets <- c
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	ctx, cancel := context.WithCancel(t.Context())
	n, err := Init(ctx, Config{
		Endpoint: server.URL, ID: "id", Secret: "secret", LogLevel: "ERROR", DNS: "9.9.9.9", MTU: 1280,
		ConfigFile: os.DevNull, DisableSSH: true, PingInterval: time.Second, PingTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { n.Start(ctx); close(ended) }()
	defer func() { cancel(); <-ended }()

	answer := func() siteTunnel {
		t.Helper()
		select {
		case s := <-asked:
			return s
		case <-time.After(15 * time.Second):
			t.Fatal("the connector didn't ask for its configuration")
			return siteTunnel{}
		}
	}

	members <- []*person{stays, leaves}
	site := answer()
	for _, p := range []*person{stays, leaves} {
		p.connect(t, site)
		if err := p.opens(inside, 10*time.Second); err != nil {
			t.Fatalf("%s before the connection ended: %v", p.ip, err)
		}
	}

	for round := 1; round <= 3; round++ {
		members <- []*person{stays, joins}
		(<-sockets).Close()
		if again := answer(); again.PublicKey != site.PublicKey || again.Port != site.Port {
			t.Fatalf("round %d: the site has another key or port", round)
		}
		time.Sleep(300 * time.Millisecond) // the connector takes the configuration
		if err := stays.opens(inside, 10*time.Second); err != nil {
			t.Fatalf("round %d: someone who was connected: %v", round, err)
		}
		if round == 1 {
			joins.connect(t, site)
		}
		if err := joins.opens(inside, 10*time.Second); err != nil {
			t.Fatalf("round %d: someone new: %v", round, err)
		}
		if err := leaves.opens(inside, time.Second); err == nil {
			t.Fatalf("round %d: someone who was removed still gets in", round)
		}
	}
}
