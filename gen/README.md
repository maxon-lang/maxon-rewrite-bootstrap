# gen — the generators, in Maxon

The generators of the repository's `*_gen.maxon` files, ported one by one from the Go of `internal/` so that no Go is left at
the cutover. One program, a module per generator, shared helpers as modules:

| Module | Holds |
|---|---|
| `main.maxon` | `gen` runs every generator; `gen <name> [arguments]` runs one |
| `diag/` | the port of `internal/diaggen`: `self/diag/codes.tsv`, `messages.tsv` and `self/driver/skips.tsv` to `codes_gen.maxon`, `messages_gen.maxon` and `skips_gen.maxon`; `gen diag --maxon=<maxon repository>` checks the code table against maxon's `ErrorCodeRegistry.maxon` instead |
| `library/` | the port of `internal/librarygen`: `stdlib/files.txt` to `self/driver/librarydirs_gen.maxon`, the module of the library that the files of each directory of maxon's library go to, where they all go to one |
| `target/` | the port of `internal/targetgen` but for the machine IR's tables: `self/backend/targets.tsv` to `self/ast/targets_gen.maxon` (the target model) and `self/backend/regs_<target>_gen.maxon` (each target's register file and conventions) |
| `tsv/` | reading a table: its rows with their line numbers, empty lines, comments and carriage returns left out |
| `output/` | `Output` (a `.maxon` one goes through the library's `writeLineIfs`, as `internal/lineif` did), `written` (writes only a file whose text changes) and `quoted` (Go's `%q` for ASCII) |

Every generator runs from the repository's root and names its files from there.

## How the gate runs it

`go run ./cmd/gate generate` runs every generator, and the gate's step `generators` runs it and fails when a `*_gen.*` file
changed. Both build `gen/` with `bin/minimaxon` (`maxonProgram` in `cmd/gate/converter.go`, shared with `convert/`), after the
step that builds that compiler from the seed: the compiler is built from the generated files as committed, then builds the
generators, so there is no cycle, and a stale generated file fails the step. The build cache makes the build of an unchanged
`gen/` about 0.06 s. The tests (`*.maxtest`) run in the step `generators' tests` (`minimaxon test gen`), and the step
`layout` holds `gen/` to `fmt`.

## Porting the next generator

1. Write `gen/<name>/` beside `diag/`, from the Go line by line: the same checks in the same order, the same output text.
   Add its name to `main.maxon`.
2. Prove byte identity while both exist, in a first commit: `regenerateGenerated` runs the Go generator (`go generate`),
   then `gen`, and fails when `gen` wrote other bytes to a file the Go wrote (the diag port's first commit had it as
   `sameAsGo` in `cmd/gate/check.go`, with the list of the files). Deleting the outputs and running `bin/gen` alone must leave
   `git status` clean too, and a bad row must give the Go's message.
3. In a second commit, move the Go test cases that test behaviour to `gen/<name>/<name>.maxtest` (a test that regenerates and
   diffs is the gate's step already), delete `internal/<name>` with its `go:generate` line and the comparison, and change the
   generated header's `internal/<name>` to `gen/<name>`, which changes each output by that one line.

A generator that refuses its input `throws` a union of its problems, a case per problem with the line it is at, and the
case's `text()` writes the `path:line: what` that `main` prints (`CodeError`, `MessageError`, `SkipError`, wrapped in
`DiagError`): the language's spelling of Go's `(T, error)`.

## What was awkward

- A `try ... otherwise (error)` handler is a block, so wrapping one error type in another takes three lines a call
  (`readTables`).
- `for c in text` gives a `String` a grapheme and the library's `Ascii` takes a `Character`, so the classification of ASCII
  names is over bytes (`isDigit`, `isUpper`, `isLower` in `diag/codes.maxon`); maxon's library has no such predicates, so
  they stay here, proposed as an addition to the library.
- The Go's regular expressions became short predicates; there is no regular expression library.
- Building text by `b = "{b}..."` is fast enough: the 627 KB `skips_gen.maxon` is written in about 15 ms.
- The range analysis proves many `get(i)` and `last()` in range, and refuses a `try` there (`E3944`); write the `try` only
  where it asks for one.

## Decisions

- **lineif's one home is the library's `writeLineIfs`** (`stdlib/text/lineif`), which `convert/` and `gen/output` share;
  `self/syntax/lineif.maxon` holds the compiler's own rule over the tree, which `gen`'s output is held to by the step
  `single-line ifs`. It reproduces `internal/lineif` byte for byte on real generator output: `library/` writes one `if` a
  directory, all of them in the single-line form, and its first commit proved the file identical to the Go's.
  `internal/lineif` stays until the last Go generator that writes Maxon is ported: abigen, arm64gen, builtingen, cachegen,
  grammargen, irgen, rulegen, textgen and x64gen still put their output through it.
- **The listing's readers.** `stdlib/files.txt` is read by `cmd/gate` (`internal/listing`, Go), by `convert/listing.maxon`
  and by `library/`: two programs cannot share a module, and the listing is no part of the library, so the two Maxon readers
  stay apart until a module can be shared by the repository's programs, proposed as such.
