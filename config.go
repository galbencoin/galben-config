// Package config resolves local settings only. Consensus is supplied separately.
package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"galben.org/node/internal/protocol"
	"galben.org/node/internal/validation"
)

// Units and local limits. None of them affect consensus.
const (
	MiB                              = 1 << 20
	GiB                              = 1 << 30
	MinimumPruneGiB                  = 5
	MaxAlternativeBranchDepth        = 4
	PendingFundingPercent            = 10
	GenesisWithdrawalReservedPercent = 1
	PruneTargetPercent               = 90
	MaxBlockFileSize                 = 512 * MiB
	MaxUndoFileSize                  = 512 * MiB
)

// Config holds the resolved local settings of one node.
type Config struct {
	P2P                                              P2P
	DataDir                                          string
	PruneGiB, MempoolMiB, DBCacheMiB, MinFreeDiskGiB uint64
	TxIndex, AddressIndex                            bool
	MiningRefresh                                    time.Duration
	ReconstructionTimeout                            time.Duration
	Validation                                       validation.Limits
}

// ErrDefaultDir indicates that the caller must supply a data directory.
var ErrDefaultDir = errors.New("cannot determine default data directory")

// defaultDir returns the usual application data directory of the platform.
func defaultDir() (string, error) {
	if runtime.GOOS == "windows" {
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, "Galben"), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(home, "AppData", "Local", "Galben"), nil
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Galben"), nil
	default:
		return filepath.Join(home, ".local", "share", "galben"), nil
	}
}

// Directory returns the data directory for a network. Each network has its
// own subdirectory, so both can share the same base.
func (c Config) Directory(mode protocol.NetworkMode) string {
	name := "testnet"
	if mode == protocol.ProductionNetwork {
		name = "mainnet"
	}
	return filepath.Join(c.DataDir, name)
}

// Load resolves explicit GALBEN_* overrides, then defaults.
// GALBEN_* environment variables are ignored.
// On ErrDefaultDir the other settings are valid. Set DataDir and call
// Validate before using the configuration.
func Load(overrides map[string]string) (Config, error) {
	// The helpers below keep the first error, so all the values can be read
	// before checking it.
	get := func(key, def string) string {
		key = "GALBEN_" + key
		if s, ok := overrides[key]; ok {
			return s
		}
		return def
	}
	var c Config
	var err error
	c.DataDir = get("DATA_DIR", "")
	num := func(k string, d uint64) uint64 {
		// Limit the value to 63 bits so that it also fits in signed integers.
		n, e := strconv.ParseUint(get(k, strconv.FormatUint(d, 10)), 10, 63)
		if e != nil && err == nil {
			err = fmt.Errorf("GALBEN_%s: %w", k, e)
		}
		return n
	}
	flag := func(k string) bool {
		v, e := strconv.ParseBool(get(k, "false"))
		if e != nil && err == nil {
			err = fmt.Errorf("GALBEN_%s: %w", k, e)
		}
		return v
	}
	c.PruneGiB = num("PRUNE_GIB", 0)
	c.MempoolMiB = num("MEMPOOL_MIB", 256)
	c.DBCacheMiB = num("DB_CACHE_MIB", 128)
	c.MinFreeDiskGiB = num("MIN_FREE_DISK_GIB", 2)
	c.TxIndex = flag("TX_INDEX")
	c.AddressIndex = flag("ADDRESS_INDEX")
	sec := num("MINING_REFRESH_SECONDS", 10)
	if err != nil {
		return c, err
	}
	if sec > math.MaxInt64/uint64(time.Second) {
		return c, fmt.Errorf("GALBEN_MINING_REFRESH_SECONDS: mining interval overflow")
	}
	c.MiningRefresh = time.Duration(sec) * time.Second
	c.Validation = validation.DefaultLimits()
	count := func(k string, d uint64) int {
		n := num(k, d)
		if err == nil && n > math.MaxInt32 {
			err = fmt.Errorf("GALBEN_%s out of range", k)
		}
		return int(n)
	}
	c.Validation.MaxConcurrentBlockValidations = count("MAX_CONCURRENT_VALIDATIONS", 2)
	c.Validation.MaxPendingBlocks = count("MAX_PENDING_BLOCKS", 128)
	m := num("MAX_PENDING_MEMORY_MIB", 512)
	if err != nil {
		return c, err
	}
	if m > math.MaxInt64/MiB {
		return c, fmt.Errorf("GALBEN_MAX_PENDING_MEMORY_MIB: pending memory overflow")
	}
	c.Validation.MaxPendingBlocksMemory = m * MiB
	p, parseErr := loadP2P(get, count)
	if err != nil {
		return c, err
	}
	if parseErr != nil {
		return c, parseErr
	}
	c.P2P = p
	// Zero keeps the default, which depends on the number of CPUs.
	if n := count("SIGNATURE_WORKERS", 0); n != 0 {
		c.Validation.MaxSignatureWorkers = n
	}
	if err != nil {
		return c, err
	}
	if err := c.validateSettings(); err != nil {
		return c, err
	}
	// Resolve the directory last, so that ErrDefaultDir comes with valid
	// settings.
	if c.DataDir == "" {
		c.DataDir, err = defaultDir()
		if err != nil {
			return c, fmt.Errorf("%w: %w", ErrDefaultDir, err)
		}
	}
	return c, nil
}

// Validate checks a configuration that was built or modified by the caller.
func (c Config) Validate() error {
	if c.DataDir == "" {
		return fmt.Errorf("GALBEN_DATA_DIR must not be empty")
	}
	return c.validateSettings()
}

// validateSettings checks everything except the data directory.
func (c Config) validateSettings() error {
	if c.ReconstructionTimeout != 0 && (protocol.CompiledNetworkMode != protocol.TestNetwork || c.ReconstructionTimeout < time.Second) {
		return fmt.Errorf("invalid testnet reconstruction timeout")
	}
	// A zero P2P value means that networking has not been configured.
	if c.P2P != (P2P{}) {
		if err := c.P2P.Validate(); err != nil {
			return err
		}
	}
	if c.PruneGiB != 0 && c.PruneGiB < MinimumPruneGiB {
		return fmt.Errorf("GALBEN_PRUNE_GIB must be 0 or at least %d", MinimumPruneGiB)
	}
	switch {
	case c.MinFreeDiskGiB > math.MaxInt64/GiB:
		return fmt.Errorf("GALBEN_MIN_FREE_DISK_GIB out of range")
	case c.PruneGiB > math.MaxInt64/GiB:
		return fmt.Errorf("GALBEN_PRUNE_GIB out of range")
	case c.MempoolMiB == 0 || c.MempoolMiB > math.MaxInt64/MiB:
		return fmt.Errorf("GALBEN_MEMPOOL_MIB out of range")
	case c.DBCacheMiB == 0 || c.DBCacheMiB > math.MaxInt64/MiB:
		return fmt.Errorf("GALBEN_DB_CACHE_MIB out of range")
	case c.MiningRefresh <= 0:
		return fmt.Errorf("GALBEN_MINING_REFRESH_SECONDS must be positive")
	case c.Validation.MaxConcurrentBlockValidations < 1:
		return fmt.Errorf("GALBEN_MAX_CONCURRENT_VALIDATIONS must be positive")
	case c.Validation.MaxPendingBlocks < 1:
		return fmt.Errorf("GALBEN_MAX_PENDING_BLOCKS must be positive")
	case c.Validation.MaxPendingBlocksMemory == 0:
		return fmt.Errorf("GALBEN_MAX_PENDING_MEMORY_MIB must be positive")
	}
	// The validator applies its own checks to the limits.
	_, err := validation.New(c.Validation)
	return err
}
