# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/),
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.0] - 2026-12-29

Pre-release. Collected output is stored and every run is recorded.

### Added
- Main configuration loader: strict validation, relative paths resolved against the config file's folder, logging defaults, and a search order for the file (`--config`, `NETVAULT_CONFIG`, `config/config.yaml`, `/etc/netvault/config.yaml`).
- Data directory layout with a marker file. `netvault init` prepares it, and the check refuses a directory without the marker, which catches an unmounted volume. A freshly formatted volume holding only `lost+found` is accepted, and a folder with other files is refused.
- `netvault` command with `init`, `collect`, and `version`.
- Archive writer: stores each command output under `archive/<task>/<device>/YYYY/MM/DD/`, written to a temporary file in the data root and published without ever replacing an existing file. Name collisions get a numeric suffix, and path-unsafe names are rejected.
- Run records: one JSON file per run listing each device's state and attempts and every stored file with its size and SHA-256. Records are saved atomically and loaded strictly. Stored files can be verified against their record.
- `netvault collect --device NAME --task NAME`: runs one task on one device, stores every output that passed its checks, verifies each stored file against its checksum, and saves a run record. The record is written as `in_progress` before connecting, so a crash leaves a trace. A device that fails is recorded as unfinished with its failure class, and its summary never contains output text.
- Every device must have a profile and a credential for its brand, checked when the files are loaded.
- Profile folder loading, shared by the commands.

### Changed
- Example configuration shows the production layout and log rotation settings. The examples test allows netvault's own install paths and still rejects other system paths and private addresses.

### Removed
- The throwaway spike command, replaced by `netvault collect`.

## [0.4.0] - 2026-12-29

Pre-release. A task runs on a device, and every outcome is classified.

### Added
- Failure classes for connection and command errors, with a rule for which classes may be retried. Authentication, host key, and enable failures are never retried.
- Brand profiles can define error patterns and completeness rules. Command output is checked against them, and results never include the output text.
- The host key mismatch error is a named error that other code can recognize.
- Runner: runs a task on a device with the brand profile and credentials, checks each command's output, and returns a result with a failure class per command. Output is kept only for commands that passed every check, and printing a result never shows output text.
- In-process fake device for tests, shared by the runner tests.
- Spike runs tasks through the config files and the runner, and prints a summary without output.

### Measured
- Backup task on a production switch through the runner: complete, about 16 seconds.

## [0.3.0] - 2026-12-28

Pre-release. Credentials, devices, and tasks are loaded from files and validated.

### Added
- Credentials loader: one login and optional enable secret per brand, read from a file outside the repository. Unknown fields and missing values are rejected, the file must not be readable by group or others on Linux, and secrets never appear in printed values or error messages.
- Spike reads the login and enable secret from the credentials file instead of prompting for them.
- Device and task types with strict validation: filename-safe names, valid addresses, unique names and addresses, known statuses, and single-line commands without control characters.
- Loaders for the device and task files that reject unknown fields and name the offending device or task.

## [0.2.0] - 2026-11-18

Pre-release. Commands run in an interactive shell driven by brand profiles.

### Added
- Interactive shell session with a PTY, prompt detection, pager handling, and enable mode.
- Brand profiles: prompts, paging, enable command, timeouts, and SSH algorithms are read from a profile file. Adding a brand needs only a new profile.
- Strict profile validation: unknown fields and invalid patterns are rejected at load time, naming the field.
- Completeness check for running configurations: accepted only with the `Current configuration` header and a closing `end` line.
- Spike command requires the device address and the host key pin file as explicit arguments. No site defaults are stored in the code.
- Tests for prompt detection, pager removal, enable success and failure, timeouts, truncated output, and profile validation, all running without hardware.
- Ignore rules for local runtime data (`local/`), captured output, and host key pin files.

### Fixed
- Interactive commands could pick up stale output from an earlier command. Output is drained before each command, and the echoed command is removed from the result.

### Measured
- Full running configuration from a production switch through the interactive shell: complete, `<bytes>` bytes in about `<seconds>` s.

## [0.1.0] - 2026-11-18

Pre-release. The first real connection to a network device works.

### Added
- Legacy SSH transport for devices that offer only older key exchange, cipher, and MAC algorithms.
- Host key pinning: the first key is trusted and stored, and a later change stops the connection.
- Throwaway spike command that runs one command on a device and reports output size and time. It is removed in a later phase.
- Tests against an in-process legacy device covering command execution, refused modern-only clients, wrong passwords, and changed host keys.

### Measured
- Version command on a production switch: about 0.7 seconds, with no algorithm fallback.

### Known issues
- Large running-configuration output is truncated over exec commands. Fixed in the next release.

[Unreleased]: https://github.com/abdollahim/netvault/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/abdollahim/netvault/releases/tag/v0.5.0