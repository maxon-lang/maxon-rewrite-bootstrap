# gate — the gate, in Maxon

The commands of `cmd/gate` ported one stage at a time, so that no Go is left at the cutover. One program, a module per
command and per helper:

| Module | Holds |
|---|---|
| `main.maxon` | `gate <command> [arguments]`: `selfab`, `stdlib`, and `cachedrebuild`, which `gate selftime` (Go) runs for its Cached column |
| `selfab/` | the port of `cmd/selfab`: `gate selfab` compares the self-build of two versions of the compiler (README, "Tools") |
| `library/` | the port of `stdlib.go` and `combtables.go`: `gate stdlib [--check]`, the regeneration of `stdlib/` from maxon's library and the curves' tables, which the Go gate's `stdlib` command and step `library regenerates` run with the compiler and the converter they built |
| `listing/` | the port of `internal/listing`: `stdlib/files.txt` |
| `selftouch/` | the port of `internal/selftouch`: a copy of a checkout with a build cache of its own, whose modules are touched and rebuilt |
| `hosts/` | the host's target and seed, how a compiler is told the executable it writes, and the check that the machine's lock is held |
| `sys/` | what every command does with the system: `Failure`, the programs it runs (`ran`, `execute`, `capture`), files and trees (`Files`, a tree held to compare and put back), the clock |

## How it runs until the cutover

The Go gate builds `gate/` with `bin/minimaxon` (`gateProgram` in `cmd/gate/converter.go`, the memo keyed by the content of
what the build reads, as for `gen/` and `convert/`) and runs a ported command as a child (`maxonGate`): `go run ./cmd/gate
selfab ...`. The Go gate holds the machine's lock of the heavy commands and names itself in `MINIMAXON_HEAVY_OWNER`, which the
child inherits; a command of `gate/` started without a live holder there refuses to run (`hosts.requireHeavyLock`), since
taking the lock itself needs a library surface that does not exist yet (a named mutex on Windows, `flock` elsewhere). The
gate's step `gate's tests` runs `minimaxon test gate`, and `layout` holds `gate/` to `fmt`.

A ported command's Go is deleted in the landing that ports it; Go that a command still in Go shares with a ported one calls
the ported one (`gate selftime` runs `gate cachedrebuild` for the cached rebuild).

## Differences from the Go

- A program's standard output and error are collected and written to the gate's when it ends, rather than as they come:
  the library's `Configuration` sends a child's output to a stream of its own or collects it, and has no way to send its
  standard output to the parent's standard error.
- `gate selfab --note`'s row is dated by the UTC day: the library has no local time.
- `--base-compiler` is a path from the repository's root, where the Go gate runs every command.
