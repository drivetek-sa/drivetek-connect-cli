//go:build !windows

package olm

import (
	"errors"
	"os"
	"strconv"
	"testing"
)

func TestTunnelAPIOwner(t *testing.T) {
	for _, name := range []string{"SUDO_UID", "PKEXEC_UID", "DOAS_USER"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv(APIOwnerEnv, "")
	want := ""
	if uid := os.Getuid(); uid != 0 {
		want = strconv.Itoa(uid)
	}
	if got, err := TunnelAPIOwner(); err != nil || got != want {
		t.Errorf("without sudo: %q, %v; want %q", got, err, want)
	}

	t.Setenv(APIOwnerEnv, "1001")
	if got, err := TunnelAPIOwner(); err != nil || got != "1001" {
		t.Errorf("from %s: %q, %v; want 1001", APIOwnerEnv, got, err)
	}

	t.Setenv(APIOwnerEnv, "S-1-5-18")
	if _, err := TunnelAPIOwner(); err == nil {
		t.Errorf("a SID owner was accepted on Unix")
	}
}

func TestInvokingUserOwner(t *testing.T) {
	lookup := func(name string) (string, error) {
		switch name {
		case "alice":
			return "1500", nil
		case "root":
			return "0", nil
		}
		return "", errors.New("unknown user")
	}
	tests := []struct {
		name      string
		euid, uid int
		env       map[string]string
		want      string
		wantErr   bool
	}{
		{name: "user", euid: 1000, uid: 1000, want: "1000"},
		{name: "user setting SUDO_UID is ignored", euid: 1000, uid: 1000, env: map[string]string{"SUDO_UID": "1234"}, want: "1000"},
		{name: "user setting DOAS_USER is ignored", euid: 1000, uid: 1000, env: map[string]string{"DOAS_USER": "alice"}, want: "1000"},
		{name: "root", want: ""},
		{name: "sudo", env: map[string]string{"SUDO_UID": "1234"}, want: "1234"},
		{name: "sudo by root", env: map[string]string{"SUDO_UID": "0"}, want: ""},
		{name: "pkexec", env: map[string]string{"PKEXEC_UID": "1300"}, want: "1300"},
		{name: "doas", env: map[string]string{"DOAS_USER": "alice"}, want: "1500"},
		{name: "doas by root", env: map[string]string{"DOAS_USER": "root"}, want: ""},
		{name: "sudo wins over doas", env: map[string]string{"SUDO_UID": "1234", "DOAS_USER": "alice"}, want: "1234"},
		{name: "doas unknown user", env: map[string]string{"DOAS_USER": "bob"}, wantErr: true},
		{name: "bad SUDO_UID", env: map[string]string{"SUDO_UID": "x"}, wantErr: true},
		{name: "bad PKEXEC_UID", env: map[string]string{"PKEXEC_UID": "-1"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := invokingUserOwner(tt.euid, tt.uid, func(k string) string { return tt.env[k] }, lookup)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("got %q, want an error", got)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
