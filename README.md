# galben-config

Manages local configuration for the Galben node independently of consensus settings.

This repository is an internal Go module of the Galben node (`galben.org/node/internal/config`).

## Features

- One declaration for each local option and its default
- Network-specific data directories and resource limits
- Configuration validation for storage, block validation, mining and P2P

## Loading settings

`Defaults` returns a complete `Settings` value. Change the fields you need
and call `Resolve`, which checks them and converts them to the units of
`Config`. The module does not read a `.env` file or take options from the
process environment. Use command-line flags such as `--data-dir` in the
daemon.

```go
s, err := config.Defaults()
if err != nil {
	return err
}
s.DataDir = "./data"
s.P2P.Port = 28445
cfg, err := s.Resolve()
```

When a value is not valid, `Resolve` returns a `*FieldError` that names the
setting. It never contains the rejected value, so it is safe to show:

| Field | Meaning |
| --- | --- |
| `Field` | Path of the setting, such as `PruneGiB` or `P2P.Port` |
| `Code` | `required`, `below_minimum`, `above_maximum`, `out_of_range`, `invalid` or `testnet_only` |
| `Limit` | Accepted limit, a range such as `1-65535`, or the name of the setting that limits this one. It can be empty. |

The codes are stable. Use them, and not the text, to choose a message.

`Settings.Validate` makes the same checks without returning the result, and
`Config.Validate` repeats them on a configuration modified later.

`galben.org/node` exposes these types as `node.Config`,
`node.ValidationConfig` and `node.P2PConfig`. A new option needs a field and
its default here, its conversion in `Resolve` if it is not part of `P2P`, and
a flag in the daemon.

## Data directory

`Config.Directory` adds `mainnet` or `testnet` to the base directory. The
default base depends on the platform:

| Platform | Default |
| --- | --- |
| Linux and other systems | `~/.local/share/galben` |
| macOS | `~/Library/Application Support/Galben` |
| Windows | `%LOCALAPPDATA%\Galben`, or `AppData\Local\Galben` in the user profile |

If no automatic directory is available, `Defaults` returns the other settings
with an error that `errors.Is(err, config.ErrDefaultDir)` identifies. The
caller can continue after setting `DataDir`.

## Settings

The names are the fields of `Settings`. No count may exceed 2147483647.

### Storage, validation and mining

| Field | Default | Meaning |
| --- | ---: | --- |
| `DataDir` | Platform default | Base data directory |
| `PruneGiB` | 0 | Budget for historical blocks and undo data in GiB. Use 0 for full history or at least 5. |
| `PruneMiB` | 0 | The same budget in MiB, without a minimum and instead of `PruneGiB`. Testnet only. |
| `MinFreeDiskGiB` | 2 | Free space reserve in GiB. 0 disables the check. |
| `DBCacheMiB` | 128 | Database cache in MiB |
| `TxIndex` | false | Transaction index |
| `AddressIndex` | false | Address index |
| `MempoolMiB` | 256 | Mempool memory in MiB |
| `Validation.MaxConcurrentBlockValidations` | 2 | Concurrent block validations |
| `Validation.MaxPendingBlocks` | 128 | Blocks waiting for activation |
| `Validation.MaxPendingMemoryMiB` | 512 | Memory for pending blocks in MiB |
| `Validation.SignatureWorkers` | 0 | Signature workers. 0 uses `GOMAXPROCS`. |
| `MiningRefreshSeconds` | 10 | Minimum time before a mempool change replaces a mining job |

The pending block queue defaults to 512 MiB. Allow at least the largest
block on the selected network (272 MiB under the default rules) to admit
one maximum-size block into an empty queue. A smaller positive budget
is accepted for compatibility but may reject a valid block, including a
locally mined block. Other queued blocks also consume this budget.

### P2P

| Field | Default | Meaning |
| --- | ---: | --- |
| `P2P.ListenAddress` | Empty | Literal IPv4 or IPv6 address. Empty selects both families, with optional IPv6. |
| `P2P.LocalOnly` | false | Restricts P2P to loopback. Testnet only. |
| `P2P.Port` | 28444 | TCP and UDP port |
| `P2P.MemoryMiB` | 1024 | Transfer and reconstruction budget in MiB, including block snapshots and decoded data. Minimum 818 on linux/amd64. |
| `P2P.UploadMiBPerSecond` | 0 | Direct request and response upload limit in MiB/s. 0 disables it. |
| `P2P.DownloadMiBPerSecond` | 0 | Direct request and response download limit in MiB/s. 0 disables it. |
| `P2P.MaxPeers` | 64 | Total connections |
| `P2P.MaxInbound` | 48 | Inbound connections |
| `P2P.MaxOutbound` | 16 | Outbound connections |
| `P2P.MinOutbound` | 8 | Outbound connections reserved within the total |
| `P2P.MaxPeersPerIP` | 2 | Connections per IP address |
| `P2P.MaxOutboundPeersPerIPv4Subnet` | 2 | Outbound connections per IPv4 /16 |
| `P2P.MaxOutboundPeersPerIPv6Subnet` | 2 | Outbound connections per IPv6 /48 |
| `P2P.MaxKnownPeers` | 5000 | Remembered peers |
| `P2P.MaxSyncPeers` | 4 | Synchronization sources |
| `P2P.MaxConcurrentBlockDownloads` | 2 | Concurrent block downloads |
| `P2P.MaxPendingHeaders` | 5000 | Pending headers |
| `P2P.MaxRequestRetries` | 3 | Retries after the initial request |
| `P2P.HeadersTimeoutSeconds` | 15 | Header request timeout |
| `P2P.BlockDownloadIdleTimeoutSeconds` | 30 | Full block progress window (8 KiB/s) and per-chunk write timeout |
| `P2P.BlockDownloadTimeoutSeconds` | 600 | Complete block timeout. Not lower than the idle timeout. |
| `P2P.MempoolSync` | true | Mempool synchronization |
| `P2P.MempoolSyncPeers` | 3 | Peers per mempool synchronization |
| `P2P.MempoolSyncIntervalSeconds` | 900 | Time between mempool synchronizations |
| `P2P.MaxConcurrentTxRequests` | 32 | Concurrent transaction requests |
| `P2P.TransactionTimeoutSeconds` | 10 | Transaction request timeout |

- The sum of `P2P.MaxInbound` and `P2P.MinOutbound` cannot exceed `P2P.MaxPeers`.
- libp2p also limits connections by IPv6 /56 and /48. See the [transport limits](../galben-p2p-transport/README.md#connection-limits).
- An explicit listen address must be available when the node starts. Local-only mode accepts only literal loopback addresses.
- On 32-bit systems the maximum retry count is 2147483646. On 64-bit systems it is 2147483647.

`Config.ReconstructionTimeout` is not a setting. The node sets it only for
experimental testnet rules.

## P2P resource settings

`P2P.MemoryMiB` defaults to 1024 MiB. The minimum is
`MinTransferMiB` (818 MiB on linux/amd64). Increase older explicit settings
below this minimum before starting the node. The default reserves no
memory up front. The budget controls admission of simultaneous operations.

A full download charges the wire buffer, the private snapshot, the decoded
block, transaction interfaces, concrete transaction layouts and batch
recipients. The estimate uses serialized sizes plus Go layout overhead.
The minimum allows one maximum block, a compact announcement and 64 KiB
of headroom. If the extra reservation fails, the service releases the
wire permit and reports local contention without charging the peer.
The permits remain held through synchronous consumption. Allocator
rounding, temporary validation work, ledger state, libp2p buffers and
the pending queue fall outside this estimate. RSS may exceed this value.

`P2P.UploadMiBPerSecond` and `P2P.DownloadMiBPerSecond`
limit direct Galben requests and responses in each direction. Zero disables
that limiter. GossipSub, DHT, mDNS, ping and transport overhead are excluded.
Concurrent transaction page downloads share up to eight slots, one per
configured MiB/s, with eight slots when unlimited. Other concurrent traffic
and the remote upload rate can still affect the five-second page deadline.

`P2P.BlockDownloadIdleTimeoutSeconds` applies only to full block
responses. The receiver requires 8 KiB/s over each progress window, excluding
local rate-limiter waits. A short final segment can finish within the window.
The sender applies the same duration to each write of up to 8 KiB.
Global deadlines remain in force.

## Flow

```text
Defaults -> Settings, changed by the command-line flags of galben-daemon
  -> Resolve    check ranges, convert units
  -> Config     DataDir, storage, validation, mining and P2P settings
  -> Directory  DataDir/mainnet or DataDir/testnet
```

## Ports and adapters

The module has no interfaces. `Config` is a value that the node passes to its components.

| Module | Relation |
| --- | --- |
| `galben-node` | Exposes `Settings` as `node.Config`, calls `Resolve` and distributes the result |
| `galben-storage-disk`, `galben-storage-blockfile` | Directory, cache, pruning and free space settings |
| `galben-ledger`, `galben-mempool`, `galben-mining` | Memory limits and shares reserved for some transactions |
| `galben-p2p-peers`, `galben-p2p-transport`, `galben-p2p-service` | `P2P` settings and `BlockDecodeBytes` |
| `galben-validation` | Imported to reuse its `Limits` and their checks |

The network port is the only one configured here: `P2P.Port`, 28444 by default, for TCP and UDP. The RPC socket belongs to `galben-daemon`.

## Example

Save this as `example_test.go` in this directory and run `go test -run Example`.

```go
package config_test

import (
	"fmt"

	"galben.org/node/internal/config"
	"galben.org/node/internal/protocol"
)

func Example() {
	s, err := config.Defaults()
	if err != nil {
		panic(err)
	}
	s.DataDir, s.PruneGiB = "data", 20
	cfg, err := s.Resolve()
	if err != nil {
		panic(err)
	}
	fmt.Println(cfg.Directory(protocol.TestNetwork), cfg.PruneGiB, cfg.P2P.Port)

	s.PruneGiB = 2
	fmt.Println(s.Validate())
	// Output:
	// data/testnet 20 28444
	// PruneGiB must be 0 or at least 5
}
```

## Requirements

- Go 1.27.4 or later, as specified in `go.mod`.
- The Galben module versions pinned in `go.mod`, from the module cache or a configured proxy. To work on several modules together, add their sibling checkouts to a local Go workspace.

## Build

This is a library, so `go build` only checks that it compiles. Build it once for each profile:

```sh
go build ./...
go build -tags=testnet ./...
```

## Testing

Run both build profiles from this repository directory:

```sh
go test ./...
go test -tags=testnet ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
