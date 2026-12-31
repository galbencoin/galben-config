// Network settings, listen policy and memory estimates.

package config

import (
	"math"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"galben.org/node/internal/block"
	"galben.org/node/internal/p2p"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/transaction"
)

func TestNetworkSettings(t *testing.T) {
	s := testSettings(t)
	s.P2P.Port, s.P2P.MemoryMiB, s.P2P.MaxKnownPeers, s.P2P.MempoolSync = 28445, 900, 800, false
	if c, err := s.Resolve(); err != nil || c.P2P != s.P2P {
		t.Fatal(c.P2P, err)
	}
	// A node needs every network setting.
	s.P2P = P2P{}
	if s.Validate() == nil {
		t.Fatal("missing P2P settings accepted")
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
		if !valid {
			continue
		}
		if tc.address == "" {
			second := "::"
			if tc.local {
				second = "::1"
			}
			if len(ips) != 2 || ips[0].String() != tc.want || ips[1].String() != second {
				t.Fatal(tc, ips)
			}
		} else if len(ips) != 1 || ips[0].String() != tc.want {
			t.Fatal(tc, ips)
		}
	}
}

func TestP2PDefaultsAndLimits(t *testing.T) {
	c := testSettings(t)
	want := P2P{
		Port:                            28444,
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
	if c.P2P != want {
		t.Fatal(c.P2P, want)
	}
	for _, tc := range []struct {
		name   string
		change func(*P2P)
	}{
		{"port zero", func(p *P2P) { p.Port = 0 }},
		{"port overflow", func(p *P2P) { p.Port = 65536 }},
		{"memory", func(p *P2P) { p.MemoryMiB = MinTransferMiB - 1 }},
		{"upload", func(p *P2P) { p.UploadMiBPerSecond = -1 }},
		{"download", func(p *P2P) { p.DownloadMiBPerSecond = -1 }},
		{"upload overflow", func(p *P2P) { p.UploadMiBPerSecond = math.MaxInt/MiB + 1 }},
		{"download overflow", func(p *P2P) { p.DownloadMiBPerSecond = math.MaxInt/MiB + 1 }},
		{"peers", func(p *P2P) { p.MaxPeers = 0 }},
		{"peer overflow", func(p *P2P) { p.MaxPeers = 65536 }},
		{"inbound", func(p *P2P) { p.MaxInbound = -1 }},
		{"inbound above total", func(p *P2P) { p.MaxInbound = p.MaxPeers + 1 }},
		{"outbound reserve", func(p *P2P) { p.MaxInbound = p.MaxPeers - p.MinOutbound + 1 }},
		{"outbound minimum", func(p *P2P) { p.MinOutbound = 0 }},
		{"outbound below minimum", func(p *P2P) { p.MaxOutbound = p.MinOutbound - 1 }},
		{"outbound above total", func(p *P2P) { p.MaxOutbound = p.MaxPeers + 1 }},
		{"per IP", func(p *P2P) { p.MaxPeersPerIP = 0 }},
		{"IPv4 subnet", func(p *P2P) { p.MaxOutboundPeersPerIPv4Subnet = 0 }},
		{"IPv6 subnet", func(p *P2P) { p.MaxOutboundPeersPerIPv6Subnet = 0 }},
		{"known peers", func(p *P2P) { p.MaxKnownPeers = 0 }},
		{"sync peers", func(p *P2P) { p.MaxSyncPeers = 0 }},
		{"downloads", func(p *P2P) { p.MaxConcurrentBlockDownloads = 0 }},
		{"pending headers", func(p *P2P) { p.MaxPendingHeaders = 0 }},
		{"headers timeout", func(p *P2P) { p.HeadersTimeoutSeconds = 0 }},
		{"idle timeout", func(p *P2P) { p.BlockDownloadIdleTimeoutSeconds = 0 }},
		{"download timeout", func(p *P2P) { p.BlockDownloadTimeoutSeconds = p.BlockDownloadIdleTimeoutSeconds - 1 }},
		{"mempool peers", func(p *P2P) { p.MempoolSyncPeers = 0 }},
		{"mempool interval", func(p *P2P) { p.MempoolSyncIntervalSeconds = 0 }},
		{"transaction requests", func(p *P2P) { p.MaxConcurrentTxRequests = 0 }},
		{"transaction timeout", func(p *P2P) { p.TransactionTimeoutSeconds = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := c.P2P
			tc.change(&p)
			if p.Validate() == nil {
				t.Fatal("invalid P2P settings accepted", p)
			}
		})
	}
	p := c.P2P
	p.Port, p.MemoryMiB = 65535, MinTransferMiB
	p.MaxInbound = p.MaxPeers - p.MinOutbound
	p.BlockDownloadTimeoutSeconds = p.BlockDownloadIdleTimeoutSeconds
	p.UploadMiBPerSecond, p.DownloadMiBPerSecond = math.MaxInt/MiB, math.MaxInt/MiB
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRequestRetries(t *testing.T) {
	c := testSettings(t)
	for _, n := range []int{-1, 0, 3, math.MaxInt - 1, math.MaxInt} {
		p := c.P2P
		p.MaxRequestRetries = n
		if (p.Validate() == nil) != (n >= 0 && n < math.MaxInt) {
			t.Fatal(n)
		}
	}
	for _, n := range []int64{math.MaxInt32 - 1, math.MaxInt32, math.MaxInt32 + 1} {
		next := c
		next.P2P.MaxRequestRetries = int(n)
		if (next.Validate() == nil) != (n <= math.MaxInt32 && n < math.MaxInt) {
			t.Fatal(n)
		}
	}
}

func TestP2PDurationOverflow(t *testing.T) {
	if strconv.IntSize != 64 {
		t.Skip("all positive 32-bit second counts fit in time.Duration")
	}
	c := testSettings(t)
	maxSeconds := int64(math.MaxInt64 / int64(time.Second))
	p := c.P2P
	p.HeadersTimeoutSeconds = int(maxSeconds)
	p.BlockDownloadIdleTimeoutSeconds = int(maxSeconds)
	p.BlockDownloadTimeoutSeconds = int(maxSeconds)
	p.MempoolSyncIntervalSeconds = int(maxSeconds)
	p.TransactionTimeoutSeconds = int(maxSeconds)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, field := range []*int{&p.HeadersTimeoutSeconds, &p.BlockDownloadIdleTimeoutSeconds, &p.BlockDownloadTimeoutSeconds, &p.MempoolSyncIntervalSeconds, &p.TransactionTimeoutSeconds} {
		*field = int(maxSeconds + 1)
		if p.Validate() == nil {
			t.Fatal("timeout overflow accepted", p)
		}
		*field = int(maxSeconds)
	}
	maxMiB := int64(math.MaxInt64 / MiB)
	p.MemoryMiB = int(maxMiB + 1)
	if p.Validate() == nil {
		t.Fatal("memory overflow accepted")
	}
}

// One is the smallest useful value of every count.
func TestSmallestP2PSettings(t *testing.T) {
	c := testSettings(t)
	p := P2P{
		Port: 1, MemoryMiB: MinTransferMiB, MaxPeers: 1, MaxOutbound: 1, MinOutbound: 1,
		MaxPeersPerIP: 1, MaxOutboundPeersPerIPv4Subnet: 1, MaxOutboundPeersPerIPv6Subnet: 1, MaxKnownPeers: 1,
		MaxSyncPeers: 1, MaxConcurrentBlockDownloads: 1, MaxPendingHeaders: 1, MempoolSyncPeers: 1, MaxConcurrentTxRequests: 1,
		HeadersTimeoutSeconds: 1, BlockDownloadIdleTimeoutSeconds: 1, BlockDownloadTimeoutSeconds: 1,
		MempoolSyncIntervalSeconds: 1, TransactionTimeoutSeconds: 1,
	}
	c.P2P = p
	c.Validation.MaxConcurrentBlockValidations, c.Validation.MaxPendingBlocks = 1, 1
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	p.MaxPeers, p.MaxOutbound = 65535, 65535
	if err := p.Validate(); err != nil {
		t.Fatal("largest peer count", err)
	}
	p.ListenAddress = "localhost"
	if p.Validate() == nil {
		t.Fatal("invalid listen address accepted")
	}
}

// The budget must cover the copies of the largest block of each type.
func TestDecodeEstimate(t *testing.T) {
	const slot = int(unsafe.Sizeof(transaction.Transaction(nil)))
	for _, tc := range []struct {
		name          string
		wire, decoded int
	}{
		{"transfer", transaction.TransferSize, int(unsafe.Sizeof(transaction.Transfer{}))},
		{"stake", transaction.StakeDepositSize, int(unsafe.Sizeof(transaction.StakeDeposit{}))},
		{"withdrawal", transaction.GenesisWithdrawalSize, int(unsafe.Sizeof(transaction.GenesisWithdrawal{}))},
		{"batch", transaction.BatchTransferBaseSize + 100*transaction.RecipientSize, int(unsafe.Sizeof(transaction.BatchTransfer{})) + 100*int(unsafe.Sizeof(transaction.Recipient{}))},
	} {
		for _, count := range []int{1, block.MaxTransactionsPerBlock} {
			size := block.FixedSize + count*tc.wire
			// The private snapshot plus the decoded block.
			want := size + int(unsafe.Sizeof(block.Block{})) + count*(slot+tc.decoded)
			got := BlockDecodeBytes(size, count)
			if got < want || got > want+1024+count*1024 {
				t.Fatal(tc.name, count, got, want)
			}
			if total := size + got + p2p.MaxGossipPayloadSize + 65536; total > MinTransferMiB*MiB {
				t.Fatal("minimum budget cannot hold a full block", tc.name, count, total)
			}
		}
	}
	if full := block.MaxBlockSize + BlockDecodeBytes(block.MaxBlockSize, block.MaxTransactionsPerBlock) + p2p.MaxGossipPayloadSize + 65536; full > MinTransferMiB*MiB || full <= (MinTransferMiB-1)*MiB {
		t.Fatal("minimum budget", full, MinTransferMiB)
	}
}
