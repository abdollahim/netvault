# netvault

Scheduled SSH collection and change tracking for network devices.

> **Status: in development.** A single task can run on a single device and
> every outcome is classified. Storage, scheduling, retries, git history, the
> service, and the CLI are not built yet. See [docs/ROADMAP.md](docs/ROADMAP.md)
> and [CHANGELOG.md](CHANGELOG.md).

## What it will do

netvault connects to network devices over SSH, runs the read-only commands you
define, and stores each output as a timestamped file. It is designed to:

- run on a weekly schedule, by brand, group, or all devices
- retry failed devices within a run and carry unfinished ones to the next run
- keep each device's configuration history in git
- support new brands by adding a profile file, without code changes

## Works today

- SSH with legacy key exchange, cipher, and MAC algorithms, enabled explicitly
  for older devices
- Host key pinning: the first key is trusted and stored, and a changed key
  stops the connection
- Interactive shell sessions with prompt detection, pager handling, and enable mode
- Brand profiles: prompts, paging, enable command, timeouts, SSH algorithms,
  error patterns, and completeness rules are defined in a profile file
- One login and enable secret per brand, read from a file outside the repository
- Validated device and task files
- A runner that executes a task on a device, checks each command's output, and
  classifies every failure. Output is kept only when it passed all checks, and
  results never print output text.

## Safety

- The device account must be **read-only**. netvault runs only the commands in
  your tasks file and never sends configuration changes.
- Archived output and logs can contain sensitive data, such as password hashes
  and SNMP strings. Keep them readable only by the service user.
- Real inventory, task, credential, and host key pin files stay out of the
  repository. They are listed in `.gitignore`, and examples are in `examples/`.

## Requirements

- Go 1.23 or newer
- Development and tests run on any platform with Go
- Linux with systemd for deployment

## Development

```bash
go vet ./...
go test ./...
```

Build a Linux binary from any platform:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o dist/netvault ./cmd/netvault
```

## Configuration

For production, copy the files in `examples/` to `/etc/netvault/`. For
development, copy them to `config/` and use the relative paths shown in the
comments of `config.example.yaml`. Files in `config/` are ignored by git.

| File | Purpose |
|---|---|
| `config.yaml` | Where data, logs, and the other files live |
| `devices.yaml` | Device names, addresses, brands, groups, and status |
| `tasks.yaml` | Command lists, each command in the `archive` or `raw` group |
| `credentials.yaml` | One login and enable secret per brand |
| `profiles/*.yaml` | Brand definitions, committed to the repository |

Relative paths in `config.yaml` are resolved against the folder that contains
it. The config file is found from the `--config` flag, then the
`NETVAULT_CONFIG` environment variable, then `config/config.yaml`, then
`/etc/netvault/config.yaml`.

## Production layout

| Path | Contents |
|---|---|
| `/etc/netvault/` | `config.yaml`, `devices.yaml`, `tasks.yaml`, `credentials.yaml` (root-owned, group `netvault`, mode 0750; the credentials file is mode 0600) |
| `/opt/netvault/profiles/` | Brand profiles |
| `/var/lib/netvault/` | `data_root`: archive, run records, git repositories, host key pins. Any directory works, on a local disk or a mounted volume |
| `/var/log/netvault/` | Logs, rotated by a generated logrotate file |

The service runs as the `netvault` user. Moving the data to another disk means
changing only `data_root`.

## License

See the LICENSE file.