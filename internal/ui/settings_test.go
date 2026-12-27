package ui

import (
	"strings"
	"testing"

	"github.com/hslr-s/sun-panel-desktop/internal/config"
)

func TestAddressChangeKeepsDisplayedPort(t *testing.T) {
	address := config.Key{Section: "base", Name: "http_address"}
	port := config.Key{Section: "base", Name: "http_port"}
	original := map[config.Key]string{address: "127.0.0.1", port: "3002"}
	if len(settingsChanges(original, original)) != 0 {
		t.Fatal("unchanged settings should not restart the server")
	}
	values := map[config.Key]string{address: "0.0.0.0", port: "3002"}
	changes := settingsChanges(original, values)
	if changes[address] != "0.0.0.0" || changes[port] != "3002" {
		t.Fatalf("unexpected endpoint: %v", changes)
	}
}

func TestPrivilegedPortHintOnlyOnLinux(t *testing.T) {
	tr := func(zh, en string) string { return zh }
	for _, goos := range []string{"darwin", "windows"} {
		if hint := privilegedPortHint(goos, tr); hint != "" {
			t.Fatalf("unexpected hint on %s: %q", goos, hint)
		}
	}
	hint := privilegedPortHint("linux", tr)
	if hint == "" || !strings.Contains(hint, "1024") || !strings.Contains(hint, "root") {
		t.Fatalf("unexpected Linux hint: %q", hint)
	}
	if en := privilegedPortHint("linux", func(zh, en string) string { return en }); !strings.Contains(en, "CAP_NET_BIND_SERVICE") {
		t.Fatalf("unexpected English hint: %q", en)
	}
}

func TestIsPrivilegedPort(t *testing.T) {
	cases := map[string]bool{
		"1": true, "80": true, "443": true, " 1023 ": true,
		"1024": false, "3002": false, "65535": false,
		"0": false, "-1": false, "abc": false, "": false,
	}
	for value, want := range cases {
		if got := isPrivilegedPort(value); got != want {
			t.Errorf("isPrivilegedPort(%q) = %v, want %v", value, got, want)
		}
	}
}
