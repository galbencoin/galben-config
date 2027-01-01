// Package config resolves local settings only. Consensus is supplied separately.
package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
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

// Settings holds the local options in the units that the user writes. Obtain a
// complete value with Defaults before changing fields. PruneMiB replaces
// PruneGiB in testnet, without its minimum.
type Settings struct {
	DataDir                                          string
	PruneGiB, MempoolMiB, DBCacheMiB, MinFreeDiskGiB uint64
	PruneMiB                                         uint64
	TxIndex, AddressIndex                            bool
	MiningRefreshSeconds                             uint64
	Validation                                       ValidationSettings
	P2P                                              P2P
}

// ValidationSettings controls local block admission and signature verification.
// SignatureWorkers is zero for automatic selection.
type ValidationSettings struct {
	MaxConcurrentBlockValidations int
	MaxPendingBlocks              int
	MaxPendingMemoryMiB           uint64
	SignatureWorkers              int
}

// Config holds the resolved local settings of one node.
type Config struct {
	P2P                                              P2P
	DataDir                                          string
	PruneGiB, MempoolMiB, DBCacheMiB, MinFreeDiskGiB uint64
	PruneMiB                                         uint64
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

// PruneBytes returns the budget for historical blocks and undo data. Zero keeps
// the full history.
func (c Config) PruneBytes() uint64 {
	if c.PruneMiB != 0 {
		return c.PruneMiB * MiB
	}
	return c.PruneGiB * GiB
}

// Defaults returns the default settings. GALBEN_* environment variables are
// ignored. On ErrDefaultDir the other settings are valid. Set DataDir before
// using them.
func Defaults() (Settings, error) {
	limits := validation.DefaultLimits()
	s := Settings{
		MempoolMiB:           256,
		DBCacheMiB:           128,
		MinFreeDiskGiB:       2,
		MiningRefreshSeconds: 10,
		Validation: ValidationSettings{
			MaxConcurrentBlockValidations: limits.MaxConcurrentBlockValidations,
			MaxPendingBlocks:              limits.MaxPendingBlocks,
			MaxPendingMemoryMiB:           limits.MaxPendingBlocksMemory / MiB,
		},
		P2P: defaultP2P(),
	}
	dir, err := defaultDir()
	if err != nil {
		return s, fmt.Errorf("%w: %w", ErrDefaultDir, err)
	}
	s.DataDir = dir
	return s, nil
}

// Validate checks the settings without opening files or sockets.
func (s Settings) Validate() error {
	_, err := s.Resolve()
	return err
}

// Resolve checks the settings and converts them to the units that the modules
// use.
func (s Settings) Resolve() (Config, error) {
	// Internal storage-only configurations may omit P2P. A node cannot.
	if err := s.P2P.Validate(); err != nil {
		return Config{}, err
	}
	if err := errors.Join(checkCounts("P2P", s.P2P), checkCounts("Validation", s.Validation)); err != nil {
		return Config{}, err
	}
	if s.MiningRefreshSeconds > math.MaxInt64/uint64(time.Second) {
		return Config{}, outOfRange("MiningRefreshSeconds", 1, math.MaxInt64/uint64(time.Second))
	}
	if s.Validation.MaxPendingMemoryMiB > math.MaxInt64/MiB {
		return Config{}, outOfRange("Validation.MaxPendingMemoryMiB", 1, math.MaxInt64/MiB)
	}
	c := Config{
		P2P:            s.P2P,
		DataDir:        s.DataDir,
		PruneGiB:       s.PruneGiB,
		PruneMiB:       s.PruneMiB,
		MempoolMiB:     s.MempoolMiB,
		DBCacheMiB:     s.DBCacheMiB,
		MinFreeDiskGiB: s.MinFreeDiskGiB,
		TxIndex:        s.TxIndex,
		AddressIndex:   s.AddressIndex,
		MiningRefresh:  time.Duration(s.MiningRefreshSeconds) * time.Second,
		Validation:     validation.DefaultLimits(),
	}
	c.Validation.MaxConcurrentBlockValidations = s.Validation.MaxConcurrentBlockValidations
	c.Validation.MaxPendingBlocks = s.Validation.MaxPendingBlocks
	c.Validation.MaxPendingBlocksMemory = s.Validation.MaxPendingMemoryMiB * MiB
	// Zero keeps the default, which depends on the number of CPUs.
	if n := s.Validation.SignatureWorkers; n != 0 {
		if n < 0 {
			return Config{}, belowMinimum("Validation.SignatureWorkers", 0)
		}
		c.Validation.MaxSignatureWorkers = n
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// checkCounts limits every count of a group to 32 bits, so that the same
// settings are valid on every platform.
func checkCounts(group string, settings any) error {
	v := reflect.ValueOf(settings)
	for i := range v.NumField() {
		if f := v.Field(i); f.CanInt() && f.Int() > math.MaxInt32 {
			name := group + "." + v.Type().Field(i).Name
			return &FieldError{Field: name, Code: CodeAboveMaximum, Limit: strconv.Itoa(math.MaxInt32), Message: name + " out of range"}
		}
	}
	return nil
}

// Validate checks a configuration that was built or modified by the caller.
func (c Config) Validate() error {
	if c.DataDir == "" {
		return &FieldError{Field: "DataDir", Code: CodeRequired, Message: "DataDir must not be empty"}
	}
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
		return &FieldError{Field: "PruneGiB", Code: CodeBelowMinimum, Limit: strconv.Itoa(MinimumPruneGiB), Message: fmt.Sprintf("PruneGiB must be 0 or at least %d", MinimumPruneGiB)}
	}
	switch {
	case c.PruneMiB != 0 && protocol.CompiledNetworkMode != protocol.TestNetwork:
		return &FieldError{Field: "PruneMiB", Code: CodeTestnetOnly, Message: "PruneMiB is available only in testnet"}
	case c.PruneMiB != 0 && c.PruneGiB != 0:
		return &FieldError{Field: "PruneMiB", Code: CodeInvalid, Message: "PruneMiB and PruneGiB are mutually exclusive"}
	case c.PruneMiB > math.MaxInt64/MiB:
		return outOfRange("PruneMiB", 0, math.MaxInt64/MiB)
	case c.MinFreeDiskGiB > math.MaxInt64/GiB:
		return outOfRange("MinFreeDiskGiB", 0, math.MaxInt64/GiB)
	case c.PruneGiB > math.MaxInt64/GiB:
		return outOfRange("PruneGiB", 0, math.MaxInt64/GiB)
	case c.MempoolMiB == 0 || c.MempoolMiB > math.MaxInt64/MiB:
		return outOfRange("MempoolMiB", 1, math.MaxInt64/MiB)
	case c.DBCacheMiB == 0 || c.DBCacheMiB > math.MaxInt64/MiB:
		return outOfRange("DBCacheMiB", 1, math.MaxInt64/MiB)
	case c.MiningRefresh <= 0:
		return belowMinimum("MiningRefreshSeconds", 1)
	case c.Validation.MaxConcurrentBlockValidations < 1:
		return belowMinimum("Validation.MaxConcurrentBlockValidations", 1)
	case c.Validation.MaxPendingBlocks < 1:
		return belowMinimum("Validation.MaxPendingBlocks", 1)
	case c.Validation.MaxPendingBlocksMemory == 0:
		return belowMinimum("Validation.MaxPendingMemoryMiB", 1)
	}
	// The validator applies its own checks to the limits.
	_, err := validation.New(c.Validation)
	return err
}
