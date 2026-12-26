// Package config resolves local settings only. Consensus is supplied separately.
package config

import (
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

const (
	MiB                              = 1 << 20
	GiB                              = 1 << 30
	MinimumPruneGiB                  = 5
	MaxAlternativeBranchDepth        = 4
	PendingFundingPercent            = 100
	GenesisWithdrawalReservedPercent = 1
	PruneTargetPercent               = 90
	MaxBlockFileSize                 = 512 * MiB
	MaxUndoFileSize                  = 512 * MiB
)

type Config struct {
	P2P                                              P2P
	DataDir                                          string
	PruneGiB, MempoolMiB, DBCacheMiB, MinFreeDiskGiB uint64
	TxIndex, AddressIndex                            bool
	MiningRefresh                                    time.Duration
	ReconstructionTimeout                            time.Duration
	Validation                                       validation.Limits
}

func defaultDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(base, "Galben"), nil
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Galben"), nil
	default:
		return filepath.Join(home, ".local", "share", "galben"), nil
	}
}

func (c Config) Directory(mode protocol.NetworkMode) string {
	name := "testnet"
	if mode == protocol.ProductionNetwork {
		name = "mainnet"
	}
	return filepath.Join(c.DataDir, name)
}

// Load resolves explicit GALBEN_* overrides, then defaults.
// GALBEN_* environment variables are ignored.
func Load(overrides map[string]string) (Config, error) {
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
	if c.DataDir == "" {
		c.DataDir, err = defaultDir()
		if err != nil {
			return c, err
		}
	}
	num := func(k string, d uint64) uint64 {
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
	if sec > math.MaxInt64/uint64(time.Second) {
		return c, fmt.Errorf("mining interval overflow")
	}
	c.MiningRefresh = time.Duration(sec) * time.Second
	c.Validation = validation.DefaultLimits()
	count := func(k string, d uint64) int {
		n := num(k, d)
		if n > math.MaxInt32 {
			err = fmt.Errorf("GALBEN_%s out of range", k)
		}
		return int(n)
	}
	c.Validation.MaxConcurrentBlockValidations = count("MAX_CONCURRENT_VALIDATIONS", 2)
	c.Validation.MaxPendingBlocks = count("MAX_PENDING_BLOCKS", 128)
	m := num("MAX_PENDING_MEMORY_MIB", 512)
	if m > math.MaxInt64/MiB {
		return c, fmt.Errorf("pending memory overflow")
	}
	c.Validation.MaxPendingBlocksMemory = m * MiB
	p, parseErr := loadP2P(get, count)
	if parseErr != nil {
		return c, parseErr
	}
	c.P2P = p
	if n := count("SIGNATURE_WORKERS", 0); n != 0 {
		c.Validation.MaxSignatureWorkers = n
	}
	if err != nil {
		return c, err
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if c.ReconstructionTimeout != 0 && (protocol.CompiledNetworkMode != protocol.TestNetwork || c.ReconstructionTimeout < time.Second) {
		return fmt.Errorf("invalid testnet reconstruction timeout")
	}
	if c.P2P != (P2P{}) {
		if err := c.P2P.Validate(); err != nil {
			return err
		}
	}
	if c.PruneGiB != 0 && c.PruneGiB < MinimumPruneGiB {
		return fmt.Errorf("GALBEN_PRUNE_GIB must be 0 or at least %d", MinimumPruneGiB)
	}
	if c.DataDir == "" || c.MinFreeDiskGiB > math.MaxInt64/GiB || c.PruneGiB > math.MaxInt64/GiB || c.MempoolMiB == 0 || c.MempoolMiB > math.MaxInt64/MiB || c.DBCacheMiB == 0 || c.DBCacheMiB > math.MaxInt64/MiB || c.MiningRefresh <= 0 {
		return fmt.Errorf("invalid local resource settings")
	}
	_, err := validation.New(c.Validation)
	return err
}
