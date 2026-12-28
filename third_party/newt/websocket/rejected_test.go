package websocket

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fosrl/newt/internal/telemetry"
)

func rejectedClient(t *testing.T, answer func(w http.ResponseWriter, n int32)) (*Client, *atomic.Int32) {
	t.Helper()
	if _, err := telemetry.Init(t.Context(), telemetry.Config{ServiceName: "test"}); err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { answer(w, asked.Add(1)) }))
	t.Cleanup(srv.Close)
	c, err := NewClient("newt", "id", "secret", srv.URL, 30*time.Second, WithConfigFile(t.TempDir()+"/c.json"))
	if err != nil {
		t.Fatal(err)
	}
	c.reconnectInterval = 5 * time.Millisecond
	t.Cleanup(func() { _ = c.Close() })
	return c, &asked
}

func refuse(w http.ResponseWriter) {
	w.WriteHeader(http.StatusBadRequest)
	_, _ = w.Write([]byte(`{"data":null,"success":false,"error":true,"message":"No newt found with that newtId","status":400}`))
}

func TestRejectedCredentialsEndTheTries(t *testing.T) {
	c, asked := rejectedClient(t, func(w http.ResponseWriter, _ int32) { refuse(w) })
	reason := make(chan string, 2)
	c.OnRejected(func(r string) { reason <- r })
	_ = c.Connect()
	select {
	case r := <-reason:
		if r != "No newt found with that newtId" {
			t.Errorf("reason %q", r)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("never told that the credentials are refused")
	}
	n := asked.Load()
	time.Sleep(100 * time.Millisecond)
	if asked.Load() != n || n != rejectionLimit {
		t.Errorf("asked %d times, then %d, want %d and no more", n, asked.Load(), rejectionLimit)
	}
}

func TestOtherFailuresAreNoRejection(t *testing.T) {
	c, asked := rejectedClient(t, func(w http.ResponseWriter, n int32) {
		switch n % 4 {
		case 0: // the server says no now and then, never three times in a row
			refuse(w)
		case 1:
			w.WriteHeader(http.StatusBadGateway)
		case 2: // somebody else's 401
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte("<html>Sign in</html>"))
		default:
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"success":false,"error":true,"message":"slow down"}`))
		}
	})
	c.OnRejected(func(r string) { t.Errorf("rejected: %s", r) })
	_ = c.Connect()
	for i := 0; i < 200 && asked.Load() < 20; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if asked.Load() < 20 {
		t.Errorf("gave up after %d tries", asked.Load())
	}
}

func TestWithoutACallbackItGoesOn(t *testing.T) {
	c, asked := rejectedClient(t, func(w http.ResponseWriter, _ int32) { refuse(w) })
	_ = c.Connect()
	for i := 0; i < 200 && asked.Load() < 10; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if asked.Load() < 10 {
		t.Errorf("a site's connector gave up after %d tries", asked.Load())
	}
}
