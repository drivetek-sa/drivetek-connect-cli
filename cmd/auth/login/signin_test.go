package login

import (
	"testing"

	"github.com/t1nk333r/drivetek-connect-cli/internal/config"
)

func TestAccountForSignIn(t *testing.T) {
	creds := &config.OlmCredentials{ID: "olm-1", Secret: "s"}
	store := config.NewReadOnlyAccountStore("", map[string]config.Account{
		"signed-in":  {UserID: "signed-in", Host: "https://a.example.com", SessionToken: "tok", OlmCredentials: creds},
		"signed-out": {UserID: "signed-out", Host: "https://a.example.com", OlmCredentials: creds},
		"http":       {UserID: "http", Host: "http://a.example.com", OlmCredentials: creds},
	})

	// The same server keeps the entry and its device credentials.
	if a, err := accountForSignIn(store, "signed-in", "https://a.example.com/"); err != nil || a.OlmCredentials != creds {
		t.Fatalf("same server: %+v, %v", a, err)
	}
	if a, err := accountForSignIn(store, "http", "https://a.example.com"); err != nil || a.OlmCredentials != creds {
		t.Fatalf("http moved to https: %+v, %v", a, err)
	}
	// Another server claiming a signed-in account's ID is refused.
	if _, err := accountForSignIn(store, "signed-in", "https://evil.example.com"); err == nil {
		t.Fatal("another server took over a signed-in account")
	}
	// A signed-out account's entry is replaced, without its credentials.
	if a, err := accountForSignIn(store, "signed-out", "https://evil.example.com"); err != nil || a.OlmCredentials != nil || a.Host != "" {
		t.Fatalf("another server got the signed-out account's entry: %+v, %v", a, err)
	}
	if a, err := accountForSignIn(store, "new", "https://b.example.com"); err != nil || a.OlmCredentials != nil {
		t.Fatalf("new account: %+v, %v", a, err)
	}
}

func TestValidateServerURL(t *testing.T) {
	for host, ok := range map[string]bool{
		"https://a.example.com":     true,
		"http://localhost:3000":     true,
		"http://127.0.0.1":          true,
		"http://[::1]:8080":         true,
		"http://a.example.com":      false,
		"http://192.168.1.10":       false,
		"https://user:pw@a.example": false,
		"ftp://a.example.com":       false,
		"https://":                  false,
	} {
		if err := validateServerURL(host); (err == nil) != ok {
			t.Errorf("validateServerURL(%q) = %v, want ok=%v", host, err, ok)
		}
	}
}
