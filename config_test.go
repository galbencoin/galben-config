package config

import (
	"testing"
	"time"
)

func TestLocalOptions(t *testing.T) {
	t.Setenv("GALBEN_DATA_DIR", t.TempDir())
	t.Setenv("GALBEN_PRUNE_GIB", "5")
	t.Setenv("GALBEN_SIGNATURE_WORKERS", "3")
	c, err := Load(nil)
	if err != nil || c.PruneGiB != 5 || c.Validation.MaxSignatureWorkers != 3 || c.MiningRefresh != 10*time.Second || c.MempoolMiB != 256 {
		t.Fatal(c, err)
	}
	c, err = Load(map[string]string{"GALBEN_PRUNE_GIB": "0", "GALBEN_SIGNATURE_WORKERS": "0"})
	if err != nil || c.PruneGiB != 0 || c.Validation.MaxSignatureWorkers < 1 {
		t.Fatal(c, err)
	}
	for _, value := range []string{"-1", "1", "4", "5.5", "on", "18446744073709551615"} {
		if _, err = Load(map[string]string{"GALBEN_PRUNE_GIB": value}); err == nil {
			t.Fatal(value)
		}
	}
}

func TestLegacyOptionsIgnored(t *testing.T) {
	if _, err := Load(map[string]string{"GALBEN_DATA_DIR": t.TempDir(), "GALBEN_SNAPSHOT_INTERVAL": "obsolete", "GALBEN_SNAPSHOT_COUNT": "obsolete"}); err != nil {
		t.Fatal(err)
	}
}
