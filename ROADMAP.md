# Roadmap

Versions below 1.0.0 are pre-releases. Each phase is developed on its own
branch, merged into `master`, and tagged.

## Done

| Version | Contents |
|---|---|
| 0.1.0 | Legacy SSH transport and host key pinning |
| 0.2.0 | Interactive shell, brand profiles, completeness check |
| 0.3.0 | Credentials, devices, and tasks, with validation |
| 0.4.0 | Runner with failure classes and output checks |

## Planned

| Version | Phase | Contents |
|---|---|---|
| 0.5.0 | Storage | Config file loader, archive writer with atomic writes, run records that list every file with size and checksum, data root with a mount marker, `netvault init` |
| 0.6.0 | Run engine | One run over many devices: concurrency limit, three attempts an hour apart, unfinished devices carried to the next run, maintenance devices skipped, resume after a reboot, automatic fallback to legacy SSH algorithms remembered per device, weekly version probe |
| 0.7.0 | Git history | Output normalization, one repository per task, commit only on real change, device timeline, show and restore a version |
| 0.8.0 | Lifecycle | 180-day retention, daily branch check, verified tarballs, retired tasks, device removal |
| 0.9.0 | Service and logs | Daemon, systemd unit, log categories, generated logrotate file, startup checks |
| 0.10.0 | CLI | `status` with `--json`, history, device, task, and schedule management, complete help, generated reference |
| 1.0.0 | First full release | Deployed and tested end to end on the target VM, documentation complete |

## Later

- Web interface on the same core
- Optional SQLite index, rebuilt from the files
- Syslog and SNMP output

## Design rules

- Files and git are the source of truth. There is no database.
- Archive layout: `archive/<task>/<device>/YYYY/MM/DD/`, one file per command.
- Removing a device deletes its files immediately. Its git history is removed
  when the yearly branch is pruned.
- Output and logs are kept 180 days. Change history is kept longer.
- Authentication, enable, and host key failures are never retried.