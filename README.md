# galben-config

Manages local configuration for the Galben node independently of consensus settings.

This repository is an internal Go module of the Galben node (`galben.org/node/internal/config`).

## Features

- Defaults and explicit overrides (GALBEN_* environment variables are ignored)
- Network-specific data directories and resource limits
- Configuration validation for storage, mining and P2P
- Explicit `GALBEN_P2P_LISTEN_ADDRESS` (empty for automatic IPv4/IPv6) and testnet-only `GALBEN_P2P_LOCAL_ONLY` overrides. Local-only accepts only literal loopback listen addresses.

## Loading settings

Pass overrides directly to `Load`. The keys in the map start with `GALBEN_`.
The loader does not read a `.env` file or take these options from the
process environment. Use command-line flags such as `--data-dir` in the daemon.

An explicit, nonempty `GALBEN_DATA_DIR` bypasses home directory lookup.
On Windows the default uses `LOCALAPPDATA` first. If no automatic directory
is available, `errors.Is(err, config.ErrDefaultDir)` identifies the error.
The caller must set `DataDir` and call `Validate` before using the returned
settings. Other errors must be handled before using the configuration.

The pending block queue defaults to 512 MiB. Allow at least the largest
block on the selected network (272 MiB under the default rules) to admit
one maximum-size block into an empty queue. A smaller positive budget
is accepted for compatibility but may reject a valid block, including a
locally mined block. Other queued blocks also consume this budget.

The retry count excludes the initial request. On 32-bit systems the
maximum is 2147483646. On 64-bit systems `Load` accepts up to 2147483647.

## Requirements

- Go 1.27.4 or later, as specified in `go.mod`.
- The related Galben modules in sibling directories, using the shared Go workspace.

## Testing

Run from this repository directory:

```sh
go test ./...
go test -tags=testnet ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
