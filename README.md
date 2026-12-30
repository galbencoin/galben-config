# galben-config

Manages local configuration for the Galben node independently of consensus settings.

This repository is an internal Go module of the Galben node (`galben.org/node/internal/config`).

## Features

- Defaults and explicit overrides
- Network-specific data directories and resource limits
- Configuration validation for storage, block validation, mining and P2P

## Loading settings

Pass overrides directly to `Load`. The keys in the map start with `GALBEN_`.
The loader does not read a `.env` file or take these options from the
process environment. Use command-line flags such as `--data-dir` in the daemon.

```go
cfg, err := config.Load(map[string]string{
	"GALBEN_DATA_DIR": "./data",
	"GALBEN_P2P_PORT": "28445",
})
```

`Load` ignores keys that it does not recognize. It returns an error for a
value that cannot be parsed or is out of range. `Validate` repeats the checks
on a modified configuration.

## Data directory

`Config.Directory` adds `mainnet` or `testnet` to the base directory. The
default base depends on the platform:

| Platform | Default |
| --- | --- |
| Linux and other systems | `~/.local/share/galben` |
| macOS | `~/Library/Application Support/Galben` |
| Windows | `%LOCALAPPDATA%\Galben`, or `AppData\Local\Galben` in the user profile |

An explicit, nonempty `GALBEN_DATA_DIR` bypasses the home directory lookup.
If no automatic directory is available, `errors.Is(err, config.ErrDefaultDir)`
identifies the error. The caller must set `DataDir` and call `Validate` before
using the returned settings. Other errors must be handled before using the
configuration.

## Settings

All keys in the following tables omit the `GALBEN_` prefix.

### Storage, validation and mining

| Key | Default | Meaning |
| --- | ---: | --- |
| `DATA_DIR` | Platform default | Base data directory |
| `PRUNE_GIB` | 0 | Budget for historical blocks and undo data in GiB. Use 0 for full history or at least 5. |
| `MIN_FREE_DISK_GIB` | 2 | Free space reserve in GiB. 0 disables the check. |
| `DB_CACHE_MIB` | 128 | Database cache in MiB |
| `TX_INDEX` | false | Transaction index |
| `ADDRESS_INDEX` | false | Address index |
| `MEMPOOL_MIB` | 256 | Mempool memory in MiB |
| `MAX_CONCURRENT_VALIDATIONS` | 2 | Concurrent block validations |
| `MAX_PENDING_BLOCKS` | 128 | Blocks waiting for activation |
| `MAX_PENDING_MEMORY_MIB` | 512 | Memory for pending blocks in MiB |
| `SIGNATURE_WORKERS` | 0 | Signature workers. 0 uses `GOMAXPROCS`. |
| `MINING_REFRESH_SECONDS` | 10 | Minimum time before a mempool change replaces a mining job |

The pending block queue defaults to 512 MiB. Allow at least the largest
block on the selected network (272 MiB under the default rules) to admit
one maximum-size block into an empty queue. A smaller positive budget
is accepted for compatibility but may reject a valid block, including a
locally mined block. Other queued blocks also consume this budget.

### P2P

| Key | Default | Meaning |
| --- | ---: | --- |
| `P2P_LISTEN_ADDRESS` | Empty | Literal IPv4 or IPv6 address. Empty selects both families, with optional IPv6. |
| `P2P_LOCAL_ONLY` | false | Restricts P2P to loopback. Testnet only. |
| `P2P_PORT` | 28444 | TCP and UDP port |
| `P2P_MEMORY_MIB` | 1024 | Transfer and reconstruction budget in MiB, including block snapshots and decoded data. Minimum 818 on linux/amd64. |
| `P2P_UPLOAD_MIB_PER_SECOND` | 0 | Direct request and response upload limit in MiB/s. 0 disables it. |
| `P2P_DOWNLOAD_MIB_PER_SECOND` | 0 | Direct request and response download limit in MiB/s. 0 disables it. |
| `P2P_MAX_PEERS` | 64 | Total connections |
| `P2P_MAX_INBOUND` | 48 | Inbound connections |
| `P2P_MAX_OUTBOUND` | 16 | Outbound connections |
| `P2P_MIN_OUTBOUND` | 8 | Outbound connections reserved within the total |
| `P2P_MAX_PEERS_PER_IP` | 2 | Connections per IP address |
| `P2P_MAX_OUTBOUND_PEERS_PER_IPV4_SUBNET` | 2 | Outbound connections per IPv4 /16 |
| `P2P_MAX_OUTBOUND_PEERS_PER_IPV6_SUBNET` | 2 | Outbound connections per IPv6 /48 |
| `P2P_MAX_KNOWN_PEERS` | 5000 | Remembered peers |
| `P2P_MAX_SYNC_PEERS` | 4 | Synchronization sources |
| `P2P_MAX_CONCURRENT_BLOCK_DOWNLOADS` | 2 | Concurrent block downloads |
| `P2P_MAX_PENDING_HEADERS` | 5000 | Pending headers |
| `P2P_MAX_REQUEST_RETRIES` | 3 | Retries after the initial request |
| `P2P_HEADERS_TIMEOUT_SECONDS` | 15 | Header request timeout |
| `P2P_BLOCK_DOWNLOAD_IDLE_TIMEOUT_SECONDS` | 30 | Full block progress window (8 KiB/s) and per-chunk write timeout |
| `P2P_BLOCK_DOWNLOAD_TIMEOUT_SECONDS` | 600 | Complete block timeout. Not lower than the idle timeout. |
| `P2P_MEMPOOL_SYNC` | true | Mempool synchronization |
| `P2P_MEMPOOL_SYNC_PEERS` | 3 | Peers per mempool synchronization |
| `P2P_MEMPOOL_SYNC_INTERVAL_SECONDS` | 900 | Time between mempool synchronizations |
| `P2P_MAX_CONCURRENT_TX_REQUESTS` | 32 | Concurrent transaction requests |
| `P2P_TRANSACTION_TIMEOUT_SECONDS` | 10 | Transaction request timeout |

- The sum of `P2P_MAX_INBOUND` and `P2P_MIN_OUTBOUND` cannot exceed `P2P_MAX_PEERS`.
- libp2p also limits connections by IPv6 /56 and /48. See the [transport limits](../galben-p2p-transport/README.md#connection-limits).
- An explicit listen address must be available when the node starts. Local-only mode accepts only literal loopback addresses.
- On 32-bit systems the maximum retry count is 2147483646. On 64-bit systems `Load` accepts up to 2147483647.

`Config.ReconstructionTimeout` has no key. The node sets it only for
experimental testnet rules.

## P2P resource settings

`GALBEN_P2P_MEMORY_MIB` defaults to 1024 MiB. The minimum is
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

`GALBEN_P2P_UPLOAD_MIB_PER_SECOND` and `GALBEN_P2P_DOWNLOAD_MIB_PER_SECOND`
limit direct Galben requests and responses in each direction. Zero disables
that limiter. GossipSub, DHT, mDNS, ping and transport overhead are excluded.
Concurrent transaction page downloads share up to eight slots, one per
configured MiB/s, with eight slots when unlimited. Other concurrent traffic
and the remote upload rate can still affect the five-second page deadline.

`GALBEN_P2P_BLOCK_DOWNLOAD_IDLE_TIMEOUT_SECONDS` applies only to full block
responses. The receiver requires 8 KiB/s over each progress window, excluding
local rate-limiter waits. A short final segment can finish within the window.
The sender applies the same duration to each write of up to 8 KiB.
Global deadlines remain in force.

## Flow

```text
command-line flags -> galben-daemon -> map of GALBEN_* keys
  -> Load       parse values, apply defaults, check ranges
  -> Config     DataDir, storage, validation, mining and P2P settings
  -> Directory  DataDir/mainnet or DataDir/testnet
```

## Ports and adapters

The module has no interfaces. `Config` is a value that the node passes to its components.

| Module | Relation |
| --- | --- |
| `galben-node` | Calls `Load` and distributes the result |
| `galben-storage-disk`, `galben-storage-blockfile` | Directory, cache, pruning and free space settings |
| `galben-ledger`, `galben-mempool`, `galben-mining` | Memory limits and shares reserved for some transactions |
| `galben-p2p-peers`, `galben-p2p-transport`, `galben-p2p-service` | `P2P` settings and `BlockDecodeBytes` |
| `galben-validation` | Imported to reuse its `Limits` and their checks |

The network port is the only one configured here: `GALBEN_P2P_PORT`, 28444 by default, for TCP and UDP. The RPC socket belongs to `galben-daemon`.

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
	cfg, err := config.Load(map[string]string{
		"GALBEN_DATA_DIR":  "data",
		"GALBEN_PRUNE_GIB": "20",
	})
	if err != nil {
		panic(err)
	}
	fmt.Println(cfg.Directory(protocol.TestNetwork), cfg.PruneGiB, cfg.P2P.Port)

	_, err = config.Load(map[string]string{"GALBEN_DATA_DIR": "data", "GALBEN_PRUNE_GIB": "2"})
	fmt.Println(err)
	// Output:
	// data/testnet 20 28444
	// GALBEN_PRUNE_GIB must be 0 or at least 5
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
