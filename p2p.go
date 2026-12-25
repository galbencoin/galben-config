package config

import (
	"fmt"
	"math"
	"strconv"
)

type P2P struct {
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

func loadP2P(get func(string, string) string, count func(string, uint64) int) (P2P, error) {
	p := P2P{
		Port:                            count("P2P_PORT", 28444),
		MemoryMiB:                       count("P2P_MEMORY_MIB", 768),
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
	return p, nil
}
func (p P2P) Validate() error {
	if p.Port < 1 || p.Port > 65535 || p.MemoryMiB < 272 || int64(p.MemoryMiB) > math.MaxInt64/MiB || p.UploadMiBPerSecond > math.MaxInt/MiB || p.DownloadMiBPerSecond > math.MaxInt/MiB || p.UploadMiBPerSecond < 0 || p.DownloadMiBPerSecond < 0 {
		return fmt.Errorf("invalid P2P port or transfer budget")
	}
	if p.MaxPeers < 1 || p.MaxPeers > 65535 || p.MaxInbound < 0 || p.MaxInbound > p.MaxPeers || p.MinOutbound < 1 || p.MaxOutbound < p.MinOutbound || p.MaxOutbound > p.MaxPeers || p.MaxInbound+p.MinOutbound > p.MaxPeers || p.MaxPeersPerIP < 1 || p.MaxOutboundPeersPerIPv4Subnet < 1 || p.MaxOutboundPeersPerIPv6Subnet < 1 || p.MaxKnownPeers < 1 {
		return fmt.Errorf("invalid P2P connection limits")
	}
	if p.MaxSyncPeers < 1 || p.MaxConcurrentBlockDownloads < 1 || p.MaxPendingHeaders < 1 || p.MaxRequestRetries < 0 || p.HeadersTimeoutSeconds < 1 || p.BlockDownloadIdleTimeoutSeconds < 1 || p.BlockDownloadTimeoutSeconds < p.BlockDownloadIdleTimeoutSeconds || p.MempoolSyncPeers < 1 || p.MempoolSyncIntervalSeconds < 1 || p.MaxConcurrentTxRequests < 1 || p.TransactionTimeoutSeconds < 1 {
		return fmt.Errorf("invalid P2P synchronization limits")
	}
	return nil
}
