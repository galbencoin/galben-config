package config

import (
	"fmt"
	"math"
	"net/netip"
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
		return fmt.Errorf("P2P.MemoryMiB must be at least %d MiB for full block downloads", MinTransferMiB)
	}
	if p.Port < 1 || p.Port > 65535 || int64(p.MemoryMiB) > math.MaxInt64/MiB || p.UploadMiBPerSecond > math.MaxInt/MiB || p.DownloadMiBPerSecond > math.MaxInt/MiB || p.UploadMiBPerSecond < 0 || p.DownloadMiBPerSecond < 0 {
		return fmt.Errorf("invalid P2P port or transfer budget")
	}
	if p.MaxPeers < 1 || p.MaxPeers > 65535 || p.MaxInbound < 0 || p.MaxInbound > p.MaxPeers || p.MinOutbound < 1 || p.MaxOutbound < p.MinOutbound || p.MaxOutbound > p.MaxPeers || p.MaxInbound+p.MinOutbound > p.MaxPeers || p.MaxPeersPerIP < 1 || p.MaxOutboundPeersPerIPv4Subnet < 1 || p.MaxOutboundPeersPerIPv6Subnet < 1 || p.MaxKnownPeers < 1 {
		return fmt.Errorf("invalid P2P connection limits")
	}
	// The initial request and all retries must fit in an int.
	if p.MaxRequestRetries < 0 || p.MaxRequestRetries == math.MaxInt {
		return fmt.Errorf("P2P.MaxRequestRetries out of range")
	}
	if p.MaxSyncPeers < 1 || p.MaxConcurrentBlockDownloads < 1 || p.MaxPendingHeaders < 1 || !validSeconds(p.HeadersTimeoutSeconds) || !validSeconds(p.BlockDownloadIdleTimeoutSeconds) || !validSeconds(p.BlockDownloadTimeoutSeconds) || p.BlockDownloadTimeoutSeconds < p.BlockDownloadIdleTimeoutSeconds || p.MempoolSyncPeers < 1 || !validSeconds(p.MempoolSyncIntervalSeconds) || p.MaxConcurrentTxRequests < 1 || !validSeconds(p.TransactionTimeoutSeconds) {
		return fmt.Errorf("invalid P2P synchronization limits")
	}
	return nil
}

// validSeconds rejects values that would overflow time.Duration.
func validSeconds(n int) bool {
	return n > 0 && int64(n) <= math.MaxInt64/int64(time.Second)
}

// ListenIPs returns the ordered listen policy. An empty address selects
// IPv4 and IPv6 (IPv6 is optional); an explicit literal is mandatory.
func (p P2P) ListenIPs() ([]netip.Addr, error) {
	if p.LocalOnly && protocol.CompiledNetworkMode != protocol.TestNetwork {
		return nil, fmt.Errorf("local-only P2P is available only in testnet")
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
		return nil, fmt.Errorf("P2P listen address must be an unscoped IPv4 or IPv6 literal")
	}
	if p.LocalOnly && !ip.IsLoopback() {
		return nil, fmt.Errorf("local-only P2P requires a loopback listen address")
	}
	return []netip.Addr{ip}, nil
}
