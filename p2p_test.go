package config

import (
	"galben.org/node/internal/protocol"
	"testing"
)

func TestNetworkOverrides(t *testing.T) {
	t.Setenv("GALBEN_P2P_PORT", "invalid")
	t.Setenv("GALBEN_P2P_MEMPOOL_SYNC", "invalid")
	c, e := Load(map[string]string{"GALBEN_P2P_PORT": "28445", "GALBEN_P2P_MEMORY_MIB": "600", "GALBEN_P2P_MAX_KNOWN_PEERS": "800", "GALBEN_P2P_MEMPOOL_SYNC": "false", "GALBEN_P2P_MAX_CONCURRENT_BLOCK_DOWNLOADS": "3", "GALBEN_P2P_MAX_CONCURRENT_TX_REQUESTS": "12"})
	if e != nil || c.P2P.Port != 28445 || c.P2P.MemoryMiB != 600 || c.P2P.MaxKnownPeers != 800 || c.P2P.MempoolSync || c.P2P.MaxConcurrentBlockDownloads != 3 || c.P2P.MaxConcurrentTxRequests != 12 {
		t.Fatal(c.P2P, e)
	}
	for k, v := range map[string]string{"PORT": "65536", "MAX_PEERS": "1", "MIN_OUTBOUND": "20", "MEMORY_MIB": "271", "HEADERS_TIMEOUT_SECONDS": "0", "MEMPOOL_SYNC": "unknown", "MAX_KNOWN_PEERS": "-1"} {
		if _, e := Load(map[string]string{"GALBEN_P2P_" + k: v}); e == nil {
			t.Fatal(k)
		}
	}
}

func TestNetworkEnvironmentIgnored(t *testing.T) {
	want, err := Load(nil)
	if err != nil || want.P2P.Port != 28444 || want.P2P.MemoryMiB != 768 || !want.P2P.MempoolSync {
		t.Fatal(want.P2P, err)
	}
	values := map[string]string{
		"GALBEN_P2P_PORT":                                "28445",
		"GALBEN_P2P_LISTEN_ADDRESS":                      "127.0.0.1",
		"GALBEN_P2P_LOCAL_ONLY":                          "true",
		"GALBEN_P2P_MEMORY_MIB":                          "600",
		"GALBEN_P2P_UPLOAD_MIB_PER_SECOND":               "8",
		"GALBEN_P2P_DOWNLOAD_MIB_PER_SECOND":             "16",
		"GALBEN_P2P_MAX_PEERS":                           "80",
		"GALBEN_P2P_MAX_INBOUND":                         "50",
		"GALBEN_P2P_MAX_OUTBOUND":                        "20",
		"GALBEN_P2P_MIN_OUTBOUND":                        "10",
		"GALBEN_P2P_MAX_PEERS_PER_IP":                    "3",
		"GALBEN_P2P_MAX_OUTBOUND_PEERS_PER_IPV4_SUBNET":  "3",
		"GALBEN_P2P_MAX_OUTBOUND_PEERS_PER_IPV6_SUBNET":  "3",
		"GALBEN_P2P_MAX_KNOWN_PEERS":                     "800",
		"GALBEN_P2P_MAX_SYNC_PEERS":                      "5",
		"GALBEN_P2P_MAX_CONCURRENT_BLOCK_DOWNLOADS":      "3",
		"GALBEN_P2P_MAX_PENDING_HEADERS":                 "1000",
		"GALBEN_P2P_MAX_REQUEST_RETRIES":                 "4",
		"GALBEN_P2P_HEADERS_TIMEOUT_SECONDS":             "20",
		"GALBEN_P2P_BLOCK_DOWNLOAD_IDLE_TIMEOUT_SECONDS": "40",
		"GALBEN_P2P_BLOCK_DOWNLOAD_TIMEOUT_SECONDS":      "800",
		"GALBEN_P2P_MEMPOOL_SYNC_PEERS":                  "4",
		"GALBEN_P2P_MEMPOOL_SYNC_INTERVAL_SECONDS":       "600",
		"GALBEN_P2P_MAX_CONCURRENT_TX_REQUESTS":          "12",
		"GALBEN_P2P_TRANSACTION_TIMEOUT_SECONDS":         "15",
		"GALBEN_P2P_MEMPOOL_SYNC":                        "false",
	}
	for k, v := range values {
		t.Setenv(k, v)
	}
	if c, err := Load(nil); err != nil || c.P2P != want.P2P {
		t.Fatal(c.P2P, err)
	}
	for k := range values {
		t.Setenv(k, "invalid")
	}
	if c, err := Load(nil); err != nil || c.P2P != want.P2P {
		t.Fatal(c.P2P, err)
	}
	for _, value := range []string{"0", "-1", "65536", "invalid"} {
		t.Setenv("GALBEN_P2P_PORT", value)
		if c, err := Load(nil); err != nil || c.P2P != want.P2P {
			t.Fatal(c.P2P, err)
		}
		if _, err := Load(map[string]string{"GALBEN_P2P_PORT": value}); err == nil {
			t.Fatal(value)
		}
	}
}

func TestListenPolicy(t *testing.T) {
	for _, tc := range []struct {
		address      string
		local, valid bool
		want         string
	}{
		{"", false, true, "0.0.0.0"},
		{"127.0.0.1", false, true, "127.0.0.1"},
		{"::1", false, true, "::1"},
		{"0.0.0.0", false, true, "0.0.0.0"},
		{"::", false, true, "::"},
		{"localhost", false, false, ""},
		{"127.0.0.1:28444", false, false, ""},
		{"::ffff:127.0.0.1", false, false, ""},
		{"fe80::1%eth0", false, false, ""},
		{"ff02::1", false, false, ""},
		{"", true, true, "127.0.0.1"},
		{"127.0.0.2", true, true, "127.0.0.2"},
		{"::1", true, true, "::1"},
		{"0.0.0.0", true, false, ""},
		{"::", true, false, ""},
		{"192.0.2.1", true, false, ""},
		{"10.0.0.2", true, false, ""},
	} {
		p := P2P{ListenAddress: tc.address, LocalOnly: tc.local}
		ips, err := p.ListenIPs()
		valid := tc.valid && (!tc.local || protocol.CompiledNetworkMode == protocol.TestNetwork)
		if (err == nil) != valid {
			t.Fatal(tc, err)
		}
		if valid && (ips[0].String() != tc.want || (tc.address == "" && len(ips) != 2) || (tc.address != "" && len(ips) != 1)) {
			t.Fatal(tc, ips)
		}
	}
	if _, err := Load(map[string]string{"GALBEN_P2P_LOCAL_ONLY": "invalid"}); err == nil {
		t.Fatal("invalid bool accepted")
	}
	c, err := Load(map[string]string{"GALBEN_P2P_LISTEN_ADDRESS": "::1", "GALBEN_P2P_LOCAL_ONLY": "false"})
	if err != nil || c.P2P.ListenAddress != "::1" || c.P2P.LocalOnly {
		t.Fatal(c, err)
	}
}
