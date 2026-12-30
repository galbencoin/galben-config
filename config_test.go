// Defaults, explicit overrides and data directories. The environment must be
// ignored.

package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"galben.org/node/internal/protocol"
	"galben.org/node/internal/validation"
)

func setTestHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("USERPROFILE", dir)
		t.Setenv("LOCALAPPDATA", filepath.Join(dir, "Local"))
	case "plan9":
		t.Setenv("home", dir)
	default:
		t.Setenv("HOME", dir)
	}
	return dir
}

func TestLocalOptions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GALBEN_DATA_DIR", "ignored")
	t.Setenv("GALBEN_PRUNE_GIB", "invalid")
	t.Setenv("GALBEN_SIGNATURE_WORKERS", "invalid")
	c, err := Load(map[string]string{"GALBEN_DATA_DIR": dir, "GALBEN_PRUNE_GIB": "5", "GALBEN_SIGNATURE_WORKERS": "3"})
	if err != nil || c.DataDir != dir || c.PruneGiB != 5 || c.Validation.MaxSignatureWorkers != 3 || c.MiningRefresh != 10*time.Second || c.MempoolMiB != 256 {
		t.Fatal(c, err)
	}
	c, err = Load(map[string]string{"GALBEN_DATA_DIR": dir, "GALBEN_PRUNE_GIB": "0", "GALBEN_SIGNATURE_WORKERS": "0"})
	if err != nil || c.PruneGiB != 0 || c.Validation.MaxSignatureWorkers != runtime.GOMAXPROCS(0) {
		t.Fatal(c, err)
	}
	for _, value := range []string{"-1", "1", "2", "3", "4", "5.5", "on", "18446744073709551615"} {
		if _, err = Load(map[string]string{"GALBEN_DATA_DIR": dir, "GALBEN_PRUNE_GIB": value}); err == nil || !strings.Contains(err.Error(), "GALBEN_PRUNE_GIB") {
			t.Fatal(value)
		}
	}
}

func TestLocalEnvironmentIgnored(t *testing.T) {
	setTestHome(t)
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
	setTestHome(t)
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

func TestDefaultDirectories(t *testing.T) {
	home := setTestHome(t)
	want := filepath.Join(home, ".local", "share", "galben")
	switch runtime.GOOS {
	case "windows":
		t.Setenv("USERPROFILE", "")
		want = filepath.Join(home, "Local", "Galben")
	case "darwin":
		want = filepath.Join(home, "Library", "Application Support", "Galben")
	}
	c, err := Load(nil)
	if err != nil || c.DataDir != want {
		t.Fatal(c.DataDir, want, err)
	}
	if c.Directory(protocol.ProductionNetwork) != filepath.Join(want, "mainnet") || c.Directory(protocol.TestNetwork) != filepath.Join(want, "testnet") {
		t.Fatal(c.DataDir)
	}
	if runtime.GOOS == "windows" {
		t.Setenv("LOCALAPPDATA", "")
		t.Setenv("USERPROFILE", home)
		if dir, err := defaultDir(); err != nil || dir != filepath.Join(home, "AppData", "Local", "Galben") {
			t.Fatal(dir, err)
		}
	}
}

func TestMissingHome(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux home directory lookup")
	}
	t.Setenv("HOME", "")
	dir := t.TempDir()
	explicit, err := Load(map[string]string{"GALBEN_DATA_DIR": dir})
	if err != nil || explicit.DataDir != dir {
		t.Fatal(explicit, err)
	}
	c, err := Load(nil)
	if !errors.Is(err, ErrDefaultDir) || c.DataDir != "" || c.Validate() == nil {
		t.Fatal(c, err)
	}
	c.DataDir = dir
	if c != explicit || c.Validate() != nil {
		t.Fatal(c, explicit)
	}
	if _, err := Load(map[string]string{"GALBEN_DB_CACHE_MIB": "0"}); err == nil || errors.Is(err, ErrDefaultDir) {
		t.Fatal("missing home masked an invalid setting", err)
	}
}

func TestLocalDefaultsAndLimits(t *testing.T) {
	dir := t.TempDir()
	c, err := Load(map[string]string{"GALBEN_DATA_DIR": dir})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{DataDir: dir, P2P: c.P2P, MempoolMiB: 256, DBCacheMiB: 128, MinFreeDiskGiB: 2, MiningRefresh: 10 * time.Second, Validation: validation.DefaultLimits()}
	if c != want {
		t.Fatal(c, want)
	}
	for _, d := range []time.Duration{-1, 0, time.Second - 1, time.Second} {
		next := c
		next.ReconstructionTimeout = d
		valid := d == 0 || d == time.Second && protocol.CompiledNetworkMode == protocol.TestNetwork
		if (next.Validate() == nil) != valid {
			t.Fatal(d)
		}
	}
	for _, tc := range []struct {
		key   string
		value string
		valid bool
	}{
		{"MIN_FREE_DISK_GIB", "8589934591", true},
		{"MIN_FREE_DISK_GIB", "8589934592", false},
		{"PRUNE_GIB", "8589934591", true},
		{"PRUNE_GIB", "8589934592", false},
		{"MEMPOOL_MIB", "0", false},
		{"MEMPOOL_MIB", "8796093022207", true},
		{"MEMPOOL_MIB", "8796093022208", false},
		{"DB_CACHE_MIB", "0", false},
		{"DB_CACHE_MIB", "8796093022207", true},
		{"DB_CACHE_MIB", "8796093022208", false},
		{"MINING_REFRESH_SECONDS", "0", false},
		{"MINING_REFRESH_SECONDS", "9223372036", true},
		{"MINING_REFRESH_SECONDS", "9223372037", false},
		{"MAX_CONCURRENT_VALIDATIONS", "0", false},
		{"MAX_PENDING_BLOCKS", "0", false},
		{"MAX_PENDING_BLOCKS", "2147483647", true},
		{"MAX_PENDING_BLOCKS", "2147483648", false},
		{"MAX_PENDING_MEMORY_MIB", "0", false},
		{"MAX_PENDING_MEMORY_MIB", "99", true},
		{"MAX_PENDING_MEMORY_MIB", "256", true},
		{"MAX_PENDING_MEMORY_MIB", "272", true},
		{"MAX_PENDING_MEMORY_MIB", "8796093022207", true},
		{"MAX_PENDING_MEMORY_MIB", "8796093022208", false},
		{"TX_INDEX", "invalid", false},
		{"ADDRESS_INDEX", "invalid", false},
	} {
		key := "GALBEN_" + tc.key
		_, err := Load(map[string]string{"GALBEN_DATA_DIR": dir, key: tc.value})
		if (err == nil) != tc.valid || err != nil && !strings.Contains(err.Error(), key) {
			t.Fatal(tc, err)
		}
	}
	c.DataDir = ""
	if c.Validate() == nil {
		t.Fatal("empty data directory accepted")
	}
}

func TestFirstParseError(t *testing.T) {
	for first, options := range map[string]map[string]string{
		"GALBEN_PRUNE_GIB":          {"GALBEN_PRUNE_GIB": "invalid", "GALBEN_MINING_REFRESH_SECONDS": "9223372037"},
		"GALBEN_MAX_PENDING_BLOCKS": {"GALBEN_MAX_PENDING_BLOCKS": "invalid", "GALBEN_MAX_PENDING_MEMORY_MIB": "8796093022208"},
		"GALBEN_P2P_PORT":           {"GALBEN_P2P_PORT": "invalid", "GALBEN_P2P_MAX_PEERS": "2147483648", "GALBEN_P2P_LOCAL_ONLY": "invalid"},
	} {
		options["GALBEN_DATA_DIR"] = t.TempDir()
		_, err := Load(options)
		if err == nil || !strings.Contains(err.Error(), first) {
			t.Fatal(options, err)
		}
	}
}
