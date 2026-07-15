# portalloc-cli

Hands out free local ports from a fixed range and remembers each lease in a
small JSONL file. I wrote it while wiring cron style jobs that all want their
own port and kept forgetting which ones were already busy.

## What it does

- `--range 9000-9100` sets the window; both ends are validated (1-65535, start <= end)
- `--lease 60s` sets how long a reservation stays valid
- picks the lowest free port, so repeated runs stay predictable
- expired leases are purged before every reserve and list
- the store is read line by line with `bufio.Scanner`, one JSON object per line
- saves go through a temp file plus rename, so a crash never truncates the store

## Usage

```
git clone https://github.com/era-zimina/portalloc-cli
cd portalloc-cli
go run . --range 9000-9100 --lease 60s --owner nightly-backup
```

That prints the port it took, for example `9000`. Then:

```
go run . --list
9000    nightly-backup  2024-05-01T12:01:00Z
go run . --release 9000
released 9000
```

## Edge cases

- a lease of zero or less is rejected before anything is written
- releasing a port nobody holds returns an error and a non-zero exit code
- reservations outside `--range` are ignored when the store loads
- a full range fails with `no free port left in ...`

## Known caveats

- single machine only; two processes writing at once can clobber each other
- it never checks whether the OS already bound the port
- the store is plain text, so anyone can hand edit it

## Tests

```
go test ./...
```
