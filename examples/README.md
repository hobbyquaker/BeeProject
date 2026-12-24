# Examples

Files to copy and adjust for running BeeProject without a container, described in
[docs/deployment.md](../docs/deployment.md):

| File | |
|---|---|
| [`systemd/beeproject.service`](systemd/beeproject.service) | the server as a hardened systemd unit |
| [`nginx/beeproject.conf`](nginx/beeproject.conf) | an nginx site with TLS, the event stream unbuffered and the upload limit |
| [`beeproject-backup`](beeproject-backup) | a consistent backup of the data directory while the server runs, with rotation |
| [`systemd/beeproject-backup.service`](systemd/beeproject-backup.service), [`.timer`](systemd/beeproject-backup.timer) | the backup once a day |

For a container, see [`compose.example.yml`](../compose.example.yml).
