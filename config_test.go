package config

import (
	"os"
	"runtime"
	"testing"
	"time"
)

func TestLocalOptions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GALBEN_DATA_DIR", "ignored")
	t.Setenv("GALBEN_PRUNE_GIB", "invalid")
	t.Setenv("GALBEN_SIGNATURE_WORKERS", "invalid")
	c, err := Load(map[string]string{"GALBEN_DATA_DIR": dir, "GALBEN_PRUNE_GIB": "5", "GALBEN_SIGNATURE_WORKERS": "3"})
	if err != nil || c.DataDir != dir || c.PruneGiB != 5 || c.Validation.MaxSignatureWorkers != 3 || c.MiningRefresh != 10*time.Second || c.MempoolMiB != 256 {
		t.Fatal(c, err)
	}
	c, err = Load(map[string]string{"GALBEN_PRUNE_GIB": "0", "GALBEN_SIGNATURE_WORKERS": "0"})
	if err != nil || c.PruneGiB != 0 || c.Validation.MaxSignatureWorkers != runtime.GOMAXPROCS(0) {
		t.Fatal(c, err)
	}
	for _, value := range []string{"-1", "1", "2", "3", "4", "5.5", "on", "18446744073709551615"} {
		if _, err = Load(map[string]string{"GALBEN_PRUNE_GIB": value}); err == nil {
			t.Fatal(value)
		}
	}
}

func TestLocalEnvironmentIgnored(t *testing.T) {
	want, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := defaultDir()
	if err != nil || want.DataDir != dir || want.PruneGiB != 0 || want.Validation.MaxSignatureWorkers != runtime.GOMAXPROCS(0) {
		t.Fatal(want, err)
	}
	values := map[string]string{
		"GALBEN_DATA_DIR":                   t.TempDir(),
		"GALBEN_PRUNE_GIB":                  "5",
		"GALBEN_MEMPOOL_MIB":                "128",
		"GALBEN_DB_CACHE_MIB":               "64",
		"GALBEN_MIN_FREE_DISK_GIB":          "0",
		"GALBEN_TX_INDEX":                   "true",
		"GALBEN_ADDRESS_INDEX":              "true",
		"GALBEN_MINING_REFRESH_SECONDS":     "20",
		"GALBEN_MAX_CONCURRENT_VALIDATIONS": "3",
		"GALBEN_MAX_PENDING_BLOCKS":         "64",
		"GALBEN_MAX_PENDING_MEMORY_MIB":     "256",
		"GALBEN_SIGNATURE_WORKERS":          "3",
	}
	for k, v := range values {
		t.Setenv(k, v)
	}
	if c, err := Load(nil); err != nil || c != want {
		t.Fatal(c, err)
	}
	for k := range values {
		t.Setenv(k, "invalid")
	}
	if c, err := Load(nil); err != nil || c != want {
		t.Fatal(c, err)
	}
}

func TestDotEnvIgnored(t *testing.T) {
	want, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("GALBEN_PRUNE_GIB=5\nGALBEN_P2P_PORT=invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if c, err := Load(nil); err != nil || c != want {
		t.Fatal(c, err)
	}
}

func TestLegacyOptionsIgnored(t *testing.T) {
	if _, err := Load(map[string]string{"GALBEN_DATA_DIR": t.TempDir(), "GALBEN_SNAPSHOT_INTERVAL": "obsolete", "GALBEN_SNAPSHOT_COUNT": "obsolete"}); err != nil {
		t.Fatal(err)
	}
}
