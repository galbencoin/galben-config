// Defaults, limits and data directories. The environment must be ignored.

package config

import (
	"errors"
	"math"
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

// testSettings returns the defaults with a temporary data directory.
func testSettings(t *testing.T) Settings {
	t.Helper()
	s, err := Defaults()
	if err != nil && !errors.Is(err, ErrDefaultDir) {
		t.Fatal(err)
	}
	s.DataDir = t.TempDir()
	return s
}

func TestLocalOptions(t *testing.T) {
	s := testSettings(t)
	s.PruneGiB, s.Validation.SignatureWorkers = 5, 3
	c, err := s.Resolve()
	if err != nil || c.DataDir != s.DataDir || c.PruneGiB != 5 || c.Validation.MaxSignatureWorkers != 3 || c.MiningRefresh != 10*time.Second || c.MempoolMiB != 256 {
		t.Fatal(c, err)
	}
	s.PruneGiB, s.Validation.SignatureWorkers = 0, 0
	c, err = s.Resolve()
	if err != nil || c.PruneGiB != 0 || c.Validation.MaxSignatureWorkers != runtime.GOMAXPROCS(0) {
		t.Fatal(c, err)
	}
	for _, value := range []uint64{1, 2, 3, 4, math.MaxUint64} {
		s.PruneGiB = value
		if _, err = s.Resolve(); err == nil || !strings.Contains(err.Error(), "PruneGiB") {
			t.Fatal(value, err)
		}
	}
}

// Every setting must reach the resolved configuration.
func TestResolveConversion(t *testing.T) {
	s := testSettings(t)
	want, err := s.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	s.PruneGiB, s.MempoolMiB, s.DBCacheMiB, s.MinFreeDiskGiB = 5, 123, 43, 0
	s.TxIndex, s.AddressIndex = true, true
	s.MiningRefreshSeconds = 23
	s.Validation = ValidationSettings{MaxConcurrentBlockValidations: 3, MaxPendingBlocks: 37, MaxPendingMemoryMiB: 99, SignatureWorkers: 4}
	s.P2P.Port, s.P2P.ListenAddress = 28445, "127.0.0.1"
	want.PruneGiB, want.MempoolMiB, want.DBCacheMiB, want.MinFreeDiskGiB = 5, 123, 43, 0
	want.TxIndex, want.AddressIndex = true, true
	want.MiningRefresh = 23 * time.Second
	want.Validation.MaxConcurrentBlockValidations = 3
	want.Validation.MaxPendingBlocks = 37
	want.Validation.MaxPendingBlocksMemory = 99 * MiB
	want.Validation.MaxSignatureWorkers = 4
	want.P2P = s.P2P
	if got, err := s.Resolve(); err != nil || got != want {
		t.Fatal(got, want, err)
	}
	if s.Validate() != nil {
		t.Fatal("valid settings rejected")
	}
}

func TestLocalEnvironmentIgnored(t *testing.T) {
	setTestHome(t)
	want, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := defaultDir()
	if err != nil || want.DataDir != dir || want.PruneGiB != 0 || want.Validation.SignatureWorkers != 0 {
		t.Fatal(want, err)
	}
	for _, value := range []string{"5", "invalid"} {
		for _, k := range []string{"DATA_DIR", "PRUNE_GIB", "TX_INDEX", "SIGNATURE_WORKERS", "P2P_PORT", "P2P_LOCAL_ONLY"} {
			t.Setenv("GALBEN_"+k, value)
		}
		if s, err := Defaults(); err != nil || s != want {
			t.Fatal(s, err)
		}
	}
}

func TestDotEnvIgnored(t *testing.T) {
	setTestHome(t)
	want, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("GALBEN_PRUNE_GIB=5\nGALBEN_P2P_PORT=invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if c, err := Defaults(); err != nil || c != want {
		t.Fatal(c, err)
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
	s, err := Defaults()
	if err != nil || s.DataDir != want {
		t.Fatal(s.DataDir, want, err)
	}
	c, err := s.Resolve()
	if err != nil {
		t.Fatal(err)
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
	want, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", "")
	s, err := Defaults()
	if !errors.Is(err, ErrDefaultDir) || s.DataDir != "" || s.Validate() == nil {
		t.Fatal(s, err)
	}
	s.DataDir = t.TempDir()
	want.DataDir = s.DataDir
	if s != want || s.Validate() != nil {
		t.Fatal(s, want)
	}
}

func TestLocalDefaultsAndLimits(t *testing.T) {
	s := testSettings(t)
	c, err := s.Resolve()
	if err != nil {
		t.Fatal(err)
	}
	want := Config{DataDir: s.DataDir, P2P: s.P2P, MempoolMiB: 256, DBCacheMiB: 128, MinFreeDiskGiB: 2, MiningRefresh: 10 * time.Second, Validation: validation.DefaultLimits()}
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
	type settings = *Settings
	for _, tc := range []struct {
		name  string
		value uint64
		set   func(settings, uint64)
		valid bool
	}{
		{"MinFreeDiskGiB", 8589934591, func(s settings, n uint64) { s.MinFreeDiskGiB = n }, true},
		{"MinFreeDiskGiB", 8589934592, func(s settings, n uint64) { s.MinFreeDiskGiB = n }, false},
		{"PruneGiB", 8589934591, func(s settings, n uint64) { s.PruneGiB = n }, true},
		{"PruneGiB", 8589934592, func(s settings, n uint64) { s.PruneGiB = n }, false},
		{"MempoolMiB", 0, func(s settings, n uint64) { s.MempoolMiB = n }, false},
		{"MempoolMiB", 8796093022207, func(s settings, n uint64) { s.MempoolMiB = n }, true},
		{"MempoolMiB", 8796093022208, func(s settings, n uint64) { s.MempoolMiB = n }, false},
		{"DBCacheMiB", 0, func(s settings, n uint64) { s.DBCacheMiB = n }, false},
		{"DBCacheMiB", 8796093022207, func(s settings, n uint64) { s.DBCacheMiB = n }, true},
		{"DBCacheMiB", 8796093022208, func(s settings, n uint64) { s.DBCacheMiB = n }, false},
		{"MiningRefreshSeconds", 0, func(s settings, n uint64) { s.MiningRefreshSeconds = n }, false},
		{"MiningRefreshSeconds", 9223372036, func(s settings, n uint64) { s.MiningRefreshSeconds = n }, true},
		{"MiningRefreshSeconds", 9223372037, func(s settings, n uint64) { s.MiningRefreshSeconds = n }, false},
		{"MaxConcurrentBlockValidations", 0, func(s settings, n uint64) { s.Validation.MaxConcurrentBlockValidations = int(n) }, false},
		{"MaxPendingBlocks", 0, func(s settings, n uint64) { s.Validation.MaxPendingBlocks = int(n) }, false},
		{"MaxPendingBlocks", 2147483647, func(s settings, n uint64) { s.Validation.MaxPendingBlocks = int(n) }, true},
		{"MaxPendingBlocks", 2147483648, func(s settings, n uint64) { s.Validation.MaxPendingBlocks = int(n) }, false},
		{"MaxPendingMemoryMiB", 0, func(s settings, n uint64) { s.Validation.MaxPendingMemoryMiB = n }, false},
		{"MaxPendingMemoryMiB", 99, func(s settings, n uint64) { s.Validation.MaxPendingMemoryMiB = n }, true},
		{"MaxPendingMemoryMiB", 256, func(s settings, n uint64) { s.Validation.MaxPendingMemoryMiB = n }, true},
		{"MaxPendingMemoryMiB", 272, func(s settings, n uint64) { s.Validation.MaxPendingMemoryMiB = n }, true},
		{"MaxPendingMemoryMiB", 8796093022207, func(s settings, n uint64) { s.Validation.MaxPendingMemoryMiB = n }, true},
		{"MaxPendingMemoryMiB", 8796093022208, func(s settings, n uint64) { s.Validation.MaxPendingMemoryMiB = n }, false},
	} {
		next := s
		tc.set(&next, tc.value)
		_, err := next.Resolve()
		if (err == nil) != tc.valid || err != nil && !strings.Contains(err.Error(), tc.name) {
			t.Fatal(tc.name, tc.value, err)
		}
	}
	s.Validation.SignatureWorkers = -1
	if s.Validate() == nil {
		t.Fatal("negative signature workers accepted")
	}
	c.DataDir = ""
	if c.Validate() == nil {
		t.Fatal("empty data directory accepted")
	}
}
