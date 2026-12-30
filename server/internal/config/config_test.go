package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestYAMLAndEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("bt:\n  metadata_timeout: 45s\nstream:\n  read_timeout: 4s\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MP_BT_LISTEN_PORT", "43000")
	t.Setenv("MP_BT_EXTRA_TRACKERS", "https://one.example/announce,udp://two.example:80/announce")
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.BT.MetadataTimeout != 45*time.Second || c.Stream.ReadTimeout != 4*time.Second || c.BT.ListenPort != 43000 || len(c.BT.ExtraTrackers) != 2 {
		t.Fatalf("override failed: %#v", c)
	}
	if c.Storage.DownloadDir != filepath.Join(dir, "data", "downloads") {
		t.Fatal("relative config paths not anchored")
	}
}
func TestUnsafeConfig(t *testing.T) {
	c := Default()
	c.Auth.Enabled = false
	c.Server.Listen = "0.0.0.0:8080"
	if c.Validate() == nil {
		t.Fatal("public auth bypass allowed")
	}
	c = Default()
	c.BT.MaxActiveTasks = 0
	if c.Validate() == nil {
		t.Fatal("invalid concurrency allowed")
	}
	c = Default()
	c.Stream.ReadTimeout = 0
	if c.Validate() == nil {
		t.Fatal("invalid timeout allowed")
	}
}
