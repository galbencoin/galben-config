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

// P2P holds the network limits and timeouts of the node. The README describes
// the key and the default value of each field.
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

// loadP2P reads the P2P settings with the helpers of Load.
func loadP2P(get func(string, string) string, count func(string, uint64) int) (P2P, error) {
	p := P2P{
		ListenAddress:                   get("P2P_LISTEN_ADDRESS", ""),
		Port:                            count("P2P_PORT", p2p.DefaultPort),
		MemoryMiB:                       count("P2P_MEMORY_MIB", 1024),
		UploadMiBPerSecond:              count("P2P_UPLOAD_MIB_PER_SECOND", 0),
		DownloadMiBPerSecond:            count("P2P_DOWNLOAD_MIB_PER_SECOND", 0),
		MaxPeers:                        count("P2P_MAX_PEERS", 64),
		MaxInbound:                      count("P2P_MAX_INBOUND", 48),
		MaxOutbound:                     count("P2P_MAX_OUTBOUND", 16),
		MinOutbound:                     count("P2P_MIN_OUTBOUND", 8),
		MaxPeersPerIP:                   count("P2P_MAX_PEERS_PER_IP", 2),
		MaxOutboundPeersPerIPv4Subnet:   count("P2P_MAX_OUTBOUND_PEERS_PER_IPV4_SUBNET", 2),
		MaxOutboundPeersPerIPv6Subnet:   count("P2P_MAX_OUTBOUND_PEERS_PER_IPV6_SUBNET", 2),
		MaxKnownPeers:                   count("P2P_MAX_KNOWN_PEERS", 5000),
		MaxSyncPeers:                    count("P2P_MAX_SYNC_PEERS", 4),
		MaxConcurrentBlockDownloads:     count("P2P_MAX_CONCURRENT_BLOCK_DOWNLOADS", 2),
		MaxPendingHeaders:               count("P2P_MAX_PENDING_HEADERS", 5000),
		MaxRequestRetries:               count("P2P_MAX_REQUEST_RETRIES", 3),
		HeadersTimeoutSeconds:           count("P2P_HEADERS_TIMEOUT_SECONDS", 15),
		BlockDownloadIdleTimeoutSeconds: count("P2P_BLOCK_DOWNLOAD_IDLE_TIMEOUT_SECONDS", 30),
		BlockDownloadTimeoutSeconds:     count("P2P_BLOCK_DOWNLOAD_TIMEOUT_SECONDS", 600),
		MempoolSyncPeers:                count("P2P_MEMPOOL_SYNC_PEERS", 3),
		MempoolSyncIntervalSeconds:      count("P2P_MEMPOOL_SYNC_INTERVAL_SECONDS", 900),
		MaxConcurrentTxRequests:         count("P2P_MAX_CONCURRENT_TX_REQUESTS", 32),
		TransactionTimeoutSeconds:       count("P2P_TRANSACTION_TIMEOUT_SECONDS", 10),
	}
	enabled, err := strconv.ParseBool(get("P2P_MEMPOOL_SYNC", "true"))
	if err != nil {
		return p, fmt.Errorf("GALBEN_P2P_MEMPOOL_SYNC: %w", err)
	}
	p.MempoolSync = enabled
	p.LocalOnly, err = strconv.ParseBool(get("P2P_LOCAL_ONLY", "false"))
	if err != nil {
		return p, fmt.Errorf("GALBEN_P2P_LOCAL_ONLY: %w", err)
	}
	return p, nil
}

// Validate checks the ranges and the relations between limits. Reserved
// outbound connections must fit next to the inbound ones.
func (p P2P) Validate() error {
	if _, err := p.ListenIPs(); err != nil {
		return err
	}
	if p.MemoryMiB < MinTransferMiB {
		return fmt.Errorf("GALBEN_P2P_MEMORY_MIB must be at least %d MiB for full block downloads", MinTransferMiB)
	}
	if p.Port < 1 || p.Port > 65535 || int64(p.MemoryMiB) > math.MaxInt64/MiB || p.UploadMiBPerSecond > math.MaxInt/MiB || p.DownloadMiBPerSecond > math.MaxInt/MiB || p.UploadMiBPerSecond < 0 || p.DownloadMiBPerSecond < 0 {
		return fmt.Errorf("invalid P2P port or transfer budget")
	}
	if p.MaxPeers < 1 || p.MaxPeers > 65535 || p.MaxInbound < 0 || p.MaxInbound > p.MaxPeers || p.MinOutbound < 1 || p.MaxOutbound < p.MinOutbound || p.MaxOutbound > p.MaxPeers || p.MaxInbound+p.MinOutbound > p.MaxPeers || p.MaxPeersPerIP < 1 || p.MaxOutboundPeersPerIPv4Subnet < 1 || p.MaxOutboundPeersPerIPv6Subnet < 1 || p.MaxKnownPeers < 1 {
		return fmt.Errorf("invalid P2P connection limits")
	}
	// The initial request and all retries must fit in an int.
	if p.MaxRequestRetries < 0 || p.MaxRequestRetries == math.MaxInt {
		return fmt.Errorf("GALBEN_P2P_MAX_REQUEST_RETRIES out of range")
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
