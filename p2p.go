package config

import (
	"fmt"
	"math"
	"net/netip"
	"strconv"
	"time"
	"unsafe"

	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/transaction"
)

// The wire length already accounts for fixed fields and recipient bytes.
// Add Go layout overhead, interface slots and the frame's fixed storage.
const (
	entryOverhead = int(unsafe.Sizeof(transaction.Transaction(nil))) + max(
		int(unsafe.Sizeof(transaction.Transfer{}))-transaction.TransferSize,
		int(unsafe.Sizeof(transaction.FeePayment{}))-transaction.RewardPaymentSize,
		int(unsafe.Sizeof(transaction.BlockSubsidy{}))-transaction.RewardPaymentSize,
		int(unsafe.Sizeof(transaction.StakeDeposit{}))-transaction.StakeDepositSize,
		int(unsafe.Sizeof(transaction.GenesisIssuance{}))-transaction.GenesisIssuanceSize,
		int(unsafe.Sizeof(transaction.GenesisWithdrawal{}))-transaction.GenesisWithdrawalSize,
		int(unsafe.Sizeof(transaction.BatchTransfer{}))-transaction.BatchTransferBaseSize+
			transaction.MaxRecipientsPerTransaction*(int(unsafe.Sizeof(transaction.Recipient{}))-transaction.RecipientSize))
	frameOverhead    = int(unsafe.Sizeof(block.Block{})) + int(unsafe.Sizeof([]byte(nil))) - block.FixedSize
	maxDownloadBytes = 3*block.MaxBlockSize + frameOverhead + block.MaxTransactionsPerBlock*entryOverhead
	MinTransferMiB   = (maxDownloadBytes + p2p.MaxGossipPayloadSize + 65536 + MiB - 1) / MiB
)

// BlockDecodeBytes covers the private snapshot and decoded representation.
// The original wire buffer has a separate transport permit.
func BlockDecodeBytes(size, count int) int {
	return 2*size + frameOverhead + count*entryOverhead
}

// P2P controls the transport, peer limits and synchronization budgets. The
// README describes each field and its default value.
type P2P struct {
	ListenAddress                   string
	LocalOnly                       bool
	Port                            int
	MemoryMiB                       int
	UploadMiBPerSecond              int
	DownloadMiBPerSecond            int
	MaxPeers                        int
	MaxInbound                      int
	MaxOutbound                     int
	MinOutbound                     int
	MaxPeersPerIP                   int
	MaxOutboundPeersPerIPv4Subnet   int
	MaxOutboundPeersPerIPv6Subnet   int
	MaxKnownPeers                   int
	MaxSyncPeers                    int
	MaxConcurrentBlockDownloads     int
	MaxPendingHeaders               int
	MaxRequestRetries               int
	HeadersTimeoutSeconds           int
	BlockDownloadIdleTimeoutSeconds int
	BlockDownloadTimeoutSeconds     int
	MempoolSyncPeers                int
	MempoolSyncIntervalSeconds      int
	MaxConcurrentTxRequests         int
	TransactionTimeoutSeconds       int
	MempoolSync                     bool
}

// defaultP2P returns the default network settings. The fields left out are
// empty, false or unlimited.
func defaultP2P() P2P {
	return P2P{
		Port:                            p2p.DefaultPort,
		MemoryMiB:                       1024,
		MaxPeers:                        64,
		MaxInbound:                      48,
		MaxOutbound:                     16,
		MinOutbound:                     8,
		MaxPeersPerIP:                   2,
		MaxOutboundPeersPerIPv4Subnet:   2,
		MaxOutboundPeersPerIPv6Subnet:   2,
		MaxKnownPeers:                   5000,
		MaxSyncPeers:                    4,
		MaxConcurrentBlockDownloads:     2,
		MaxPendingHeaders:               5000,
		MaxRequestRetries:               3,
		HeadersTimeoutSeconds:           15,
		BlockDownloadIdleTimeoutSeconds: 30,
		BlockDownloadTimeoutSeconds:     600,
		MempoolSyncPeers:                3,
		MempoolSyncIntervalSeconds:      900,
		MaxConcurrentTxRequests:         32,
		TransactionTimeoutSeconds:       10,
		MempoolSync:                     true,
	}
}

// Validate checks the ranges and the relations between limits. Reserved
// outbound connections must fit next to the inbound ones.
func (p P2P) Validate() error {
	if _, err := p.ListenIPs(); err != nil {
		return err
	}
	if p.MemoryMiB < MinTransferMiB {
		return &FieldError{Field: "P2P.MemoryMiB", Code: CodeBelowMinimum, Limit: strconv.Itoa(MinTransferMiB), Message: fmt.Sprintf("P2P.MemoryMiB must be at least %d MiB for full block downloads", MinTransferMiB)}
	}
	// Each setting on its own.
	for _, x := range []struct {
		name             string
		value            int
		minimum, maximum uint64
	}{
		{"P2P.Port", p.Port, 1, 65535},
		{"P2P.MemoryMiB", p.MemoryMiB, uint64(MinTransferMiB), math.MaxInt64 / MiB},
		{"P2P.UploadMiBPerSecond", p.UploadMiBPerSecond, 0, math.MaxInt / MiB},
		{"P2P.DownloadMiBPerSecond", p.DownloadMiBPerSecond, 0, math.MaxInt / MiB},
		{"P2P.MaxPeers", p.MaxPeers, 1, 65535},
		// The initial request and all retries must fit in an int.
		{"P2P.MaxRequestRetries", p.MaxRequestRetries, 0, math.MaxInt - 1},
		{"P2P.HeadersTimeoutSeconds", p.HeadersTimeoutSeconds, 1, maxSeconds},
		{"P2P.BlockDownloadIdleTimeoutSeconds", p.BlockDownloadIdleTimeoutSeconds, 1, maxSeconds},
		{"P2P.BlockDownloadTimeoutSeconds", p.BlockDownloadTimeoutSeconds, 1, maxSeconds},
		{"P2P.MempoolSyncIntervalSeconds", p.MempoolSyncIntervalSeconds, 1, maxSeconds},
		{"P2P.TransactionTimeoutSeconds", p.TransactionTimeoutSeconds, 1, maxSeconds},
	} {
		if x.value < 0 || uint64(x.value) < x.minimum || uint64(x.value) > x.maximum {
			return outOfRange(x.name, x.minimum, x.maximum)
		}
	}
	for _, x := range []struct {
		name           string
		value, minimum int
	}{
		{"P2P.MaxInbound", p.MaxInbound, 0},
		{"P2P.MinOutbound", p.MinOutbound, 1},
		{"P2P.MaxPeersPerIP", p.MaxPeersPerIP, 1},
		{"P2P.MaxOutboundPeersPerIPv4Subnet", p.MaxOutboundPeersPerIPv4Subnet, 1},
		{"P2P.MaxOutboundPeersPerIPv6Subnet", p.MaxOutboundPeersPerIPv6Subnet, 1},
		{"P2P.MaxKnownPeers", p.MaxKnownPeers, 1},
		{"P2P.MaxSyncPeers", p.MaxSyncPeers, 1},
		{"P2P.MaxConcurrentBlockDownloads", p.MaxConcurrentBlockDownloads, 1},
		{"P2P.MaxPendingHeaders", p.MaxPendingHeaders, 1},
		{"P2P.MempoolSyncPeers", p.MempoolSyncPeers, 1},
		{"P2P.MaxConcurrentTxRequests", p.MaxConcurrentTxRequests, 1},
	} {
		if x.value < x.minimum {
			return belowMinimum(x.name, uint64(x.minimum))
		}
	}
	// Then the relations between them. The order keeps the sum in range.
	switch {
	case p.MaxInbound > p.MaxPeers:
		return related("P2P.MaxInbound", CodeAboveMaximum, "P2P.MaxPeers")
	case p.MaxOutbound < p.MinOutbound:
		return related("P2P.MaxOutbound", CodeBelowMinimum, "P2P.MinOutbound")
	case p.MaxOutbound > p.MaxPeers:
		return related("P2P.MaxOutbound", CodeAboveMaximum, "P2P.MaxPeers")
	case p.MaxInbound+p.MinOutbound > p.MaxPeers:
		return related("P2P.MaxInbound", CodeAboveMaximum, "P2P.MaxPeers")
	case p.BlockDownloadTimeoutSeconds < p.BlockDownloadIdleTimeoutSeconds:
		return related("P2P.BlockDownloadTimeoutSeconds", CodeBelowMinimum, "P2P.BlockDownloadIdleTimeoutSeconds")
	}
	return nil
}

// maxSeconds is the longest wait that fits in time.Duration.
const maxSeconds = uint64(math.MaxInt64 / int64(time.Second))

// ListenIPs returns the ordered listen policy. An empty address selects
// IPv4 and IPv6 (IPv6 is optional); an explicit literal is mandatory.
func (p P2P) ListenIPs() ([]netip.Addr, error) {
	if p.LocalOnly && protocol.CompiledNetworkMode != protocol.TestNetwork {
		return nil, &FieldError{Field: "P2P.LocalOnly", Code: CodeTestnetOnly, Message: "local-only P2P is available only in testnet"}
	}
	if p.ListenAddress == "" {
		if p.LocalOnly {
			return []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.IPv6Loopback()}, nil
		}
		return []netip.Addr{netip.IPv4Unspecified(), netip.IPv6Unspecified()}, nil
	}
	ip, err := netip.ParseAddr(p.ListenAddress)
	// Reject IPv4-mapped addresses, since they would hide the real family.
	if err != nil || ip.Zone() != "" || ip.Is4In6() || ip.IsMulticast() {
		return nil, &FieldError{Field: "P2P.ListenAddress", Code: CodeInvalid, Message: "P2P listen address must be an unscoped IPv4 or IPv6 literal"}
	}
	if p.LocalOnly && !ip.IsLoopback() {
		return nil, &FieldError{Field: "P2P.ListenAddress", Code: CodeInvalid, Limit: "loopback", Message: "local-only P2P requires a loopback listen address"}
	}
	return []netip.Addr{ip}, nil
}
