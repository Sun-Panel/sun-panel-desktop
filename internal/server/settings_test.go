package server

import (
	"testing"

	"github.com/hslr-s/sun-panel-desktop/internal/config"
)

func TestRejectedEndpointKeepsPreviousPort(t *testing.T) {
	m := Manager{DataDir: t.TempDir()}
	file, err := config.DefaultServer()
	if err != nil {
		t.Fatal(err)
	}
	if err := config.SaveServer(m.DataDir, file); err != nil {
		t.Fatal(err)
	}
	// A malformed address fails even on systems that allow low ports.
	err = m.SaveSettings(map[config.Key]string{
		{Section: "base", Name: "http_address"}: "::invalid::",
		{Section: "base", Name: "http_port"}:    "80",
	})
	if err == nil {
		t.Fatal("expected bind failure")
	}
	saved, err := config.LoadServer(m.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	base := saved.Section("base")
	if base.Key("http_port").String() != "3002" || base.Key("http_address").String() != "127.0.0.1" {
		t.Fatal("failed endpoint was persisted")
	}
}
