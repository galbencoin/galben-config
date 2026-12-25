package config

import "testing"

func TestNetworkOverrides(t *testing.T) {
	c, e := Load(map[string]string{"GALBEN_P2P_MEMORY_MIB": "600", "GALBEN_P2P_MAX_KNOWN_PEERS": "800", "GALBEN_P2P_MEMPOOL_SYNC": "false", "GALBEN_P2P_MAX_CONCURRENT_BLOCK_DOWNLOADS": "3", "GALBEN_P2P_MAX_CONCURRENT_TX_REQUESTS": "12"})
	if e != nil || c.P2P.MemoryMiB != 600 || c.P2P.MaxKnownPeers != 800 || c.P2P.MempoolSync || c.P2P.MaxConcurrentBlockDownloads != 3 || c.P2P.MaxConcurrentTxRequests != 12 {
		t.Fatal(c.P2P, e)
	}
	for k, v := range map[string]string{"PORT": "65536", "MAX_PEERS": "1", "MIN_OUTBOUND": "20", "MEMORY_MIB": "271", "HEADERS_TIMEOUT_SECONDS": "0", "MEMPOOL_SYNC": "unknown", "MAX_KNOWN_PEERS": "-1"} {
		if _, e := Load(map[string]string{"GALBEN_P2P_" + k: v}); e == nil {
			t.Fatal(k)
		}
	}
}
