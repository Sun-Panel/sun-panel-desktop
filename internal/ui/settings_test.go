package ui

import (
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
