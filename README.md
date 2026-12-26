# galben-config

Manages local configuration for the Galben node independently of consensus settings.

This repository is an internal Go module of the Galben node (`galben.org/node/internal/config`).

## Features

- Defaults and explicit overrides (GALBEN_* environment variables are ignored)
- Network-specific data directories and resource limits
- Configuration validation for storage, mining and P2P

## Requirements

- Go 1.27.4 or later, as specified in `go.mod`.
- The related Galben modules in sibling directories, using the shared Go workspace.

## Testing

Run from this repository directory:

```sh
go test ./...
```

## License

Released into the public domain under the Unlicense. See [LICENSE](LICENSE) for details.
