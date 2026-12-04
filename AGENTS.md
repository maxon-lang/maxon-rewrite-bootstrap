# minimaxon — instructions for agents

minimaxon is the next Maxon compiler, which replaces the current one (`maxon-bin/` in the maxon repository). It is
`self/`, written in Maxon and compiling itself, and it grows from the subset it implements into the full Maxon compiler.
Treat every design choice as the foundation of that compiler, not as experiment code. `README.md` describes the
language subset, the pipeline, the packages and the IR; read it before changing the compiler.

## Direction

- **Finish fast.** Reaching a self-hosted compiler and then full Maxon quickly is the priority. This is a
  re-implementation of a language that already has a compiler and 17,649 spec tests, so do not spend time on extra
  tests, reviews or re-checking beyond what is required below; do what moves the plan forward.
- **Compatible with current Maxon, except for minimaxon's language changes.** Where minimaxon has not deliberately
  changed the language (README, "Where it differs from Maxon"), do what the current compiler does: its syntax, rules,
  error codes, and runtime behaviour such as Win32 calls and command-line splitting. A new difference is a language
  change made on purpose and recorded in that README section, never an accident of implementation. A language change
  gets no shim and no deprecation period.
- **Reuse maxon's code and tests.** Pull code from the maxon repository with the converter (`convert/`) wherever it fits rather than
  writing it again, and regenerate converted files instead of hand-editing them. Conversion is part of implementing a
  file, not an ongoing process: once a converted file is complete in minimaxon it graduates (the word `graduated` ends
  its line of `stdlib/files.txt`), leaves the conversion and is hand-edited from then on, and the regeneration neither
  writes nor compares it (README, "The standard library"). Graduation goes one group directory of `stdlib/` at a time,
  with the conversion's rules that only that group used. Where maxon's code is not converted, read it first and follow
  its behaviour, edge cases and names.
- **Assume the source being compiled is correct.** Modules' stages keep running in parallel, each waiting only for
  what it reads. A check that needs another module's results is deferred to the latest point where the answer is
  actually needed, and done there quickly: a call to a function the module does not declare is assumed to exist
  elsewhere until the call is resolved, and only then is a missing or mismatched function an error. Correct programs
  pay nothing. A failed declaration is marked, not fatal: the check goes on past it, and a use of it is a consequence.
- **Keep the architecture.** Per-module stages scheduled by what they read, unions over closed sets of types, explicit
  passes, and data the program owns. A reference that is not an owner's hold on its part (a declaration, a caller, an
  instance, an IR block) is a handle or an index, never a shared pointer. No dependency outside the repository, and no
  runtime-specific trick that the design depends on. The generators (`gen/`) and the tools (`gate/`, `convert/`) are Maxon
  programs; the only Go is the Go side of the benchmarks' comparisons (`bench/`, `tests/bench/go/`), idiomatic Go with no
  dependency outside the standard library.
- **Generated code is allowed when its input is the source of truth** (for example the parser's dispatch generated
  from the grammar). The generator is a module of the Maxon program `gen/` (`gen/README.md`), its output is checked in
  and deterministic, and the gate regenerates it and fails if the checked-in file differs.
- **Speed is a requirement.** Both the compiler's own build and its compile speed must stay fast. The landing measures it: `gate land`
  times the build of `self/` after each push that changes `self/` or `runtime/` (`gate selftime`, one row of
  `docs/self-compile-times.md`) and its `Landed:` line says `WATCH` when either figure is more than 3% slower than the median of
  this machine's last five rows (a machine is its name and target): C2's uncached build of `self/`, or C2's cached rebuild after a
  touch in one module (the Cached column); the line says which. Do not run `.\selftime.ps1` after a task; run it by hand only when asked.
- **The design is CPU-cache optimized.** A worker keeps a module on its core from one stage to the next while its data
  is hot, rather than sweeping every module through one phase. Data is flat and indexed by handles: small fixed-size
  records in slices (the 8-byte token is the model), frequently used fields apart from rarely used ones, and no
  pointer graphs or maps on hot paths. Allocation is memory traffic, so keep it down.

## Building and testing

The compiler is `self/`, written in Maxon, and nothing else in the repository compiles Maxon. Every build starts from
the seed, `seed\minimaxon.exe`: a committed compiler built from `self/` (`seed/README.md`). The gate itself
(`gate/`) is a Maxon program that `.\gate.ps1` (`./gate.sh` on Linux and macOS) builds with the seed and runs: every command
of the repository is `.\gate.ps1 <command>`. Nothing in the gate needs Go; Go 1.27 (at `C:\Program Files\Go\bin`, which may
not be on `PATH` in a fresh shell) builds only the Go side of the benchmarks' comparisons.

```powershell
.\build.ps1
```

builds the day-to-day compiler, `bin\minimaxon.exe`: the seed builds C1 into `bin\`, and C1 builds `self/`, so it
carries today's code generator. It is the one compiler of the gate and its regenerations, which build it first when it is
not built from the sources as they are.

```powershell
.\check.ps1
```

is the gate (`.\gate.ps1 check`): it builds one compiler from the seed (`bin\minimaxon.exe`), runs the generators
(`gen/`, built by the seed) and fails if a generated file changed, and then has that compiler run `selftest`, `check runtime`, `check self`,
`fmt --check`, the corpus, the corpus again for `--target=x64-linux` (compiled for Linux and run under WSL, so WSL and
a distribution must be installed: the step fails without them and never skips), every spec test (failing when one that
`specs/passed.txt` lists does not pass) and `fuzz`. Where maxon is checked out, `MAXON_STDLIB` naming its `stdlib`
directory adds a step that fails when regenerating `stdlib/` (`.\stdlib.ps1 <that directory>`, `.\gate.ps1 stdlib`)
gives anything but what is committed (the files that have not graduated, and the curves' generated `CombTables.maxon`).
`.\seed.ps1` renews the three seeds, Windows's, Linux's and macOS's, all built on Windows (the Linux and macOS ones cross-built) with only
the check that C2 builds a C3 identical to it; every gate whose parts include `main` holds the host's seed to reproducing itself (seed
builds C1, C1 builds C2, C2 builds a C3 identical to it), which is how CI proves each platform's new seed.

- **On Linux** the seed is `seed/minimaxon-x64-linux` and the gate is `./check.sh`, **on macOS** (arm64) the seed is
  `seed/minimaxon-arm64-macos` and the gate is the same `./check.sh`: every script runs `gate check` (`./gate.sh check`, `.\gate.ps1 check`), which
  holds the one list of steps (README, "Building on Linux" and "Building on macOS"). A step is added or changed there, never
  in a script.
- **CI** (`.github/workflows/ci.yml`, README, "Continuous integration") runs the Linux gate (as three jobs at once, `--part=main`,
  `--part=fuzz` and `--part=cross` of `./check.sh`) and the macOS gate (two jobs, `--part=main,fuzz` and `--part=cross`) and, natively on GitHub's
  arm64 Linux runner, the `arm64-linux` lanes (`./gate.sh suites <compiler>`) on every push; on GitHub's Windows runner, which has no
  WSL distribution or Mac, it runs the lanes of x64 Windows alone (`.\check.ps1 --host-only`, as two jobs at once, `--part=main,fuzz` and `--part=cross`).
- **A landing on `main` is `.\gate.ps1 land`** (`./gate.sh land`) (README, "Tests"; `.claude/skills/land`): the focused gate on the branch, then
  a rebase and as much of the gate again as what main gained calls for, without the landing lock, then the lock on origin (the branch
  `land-lock`, so that agents on several machines push one at a time) and a fast-forward push, the last round holding the lock through
  its checks. Never push to `main` around it.
- **Before a commit, `.\check.ps1` (or `./check.sh`) passes.** Nothing else is required: no test written first, no test per change, no
  timing.
- **The seed is renewed only when `self/` or `runtime/` is to use a language feature the seed does not compile.**
  Land the feature written without using it, run `.\seed.ps1`, and commit the new seed on its own (`seed/README.md`).
- **Add a test only when** a bug would otherwise come back, or nothing in the corpus covers a feature. A test of a part
  of the compiler is a `test 'name'` declaration in a `.maxtest` file of its module's directory, run by
  `minimaxon test self/<module>` (all of them by `selftest`); a test of a generator or of the gate is a `.maxtest` file of its module in `gen/` or `gate/`.
- **Corpus tests** under `tests/` run whole programs (`tests/run/`), diagnostics (`tests/errors/`, with
  `// expect-error: CODE [at L:C]`), programs that must only compile clean (`tests/check/`), claims about the optimized IR
  of a program's functions (`tests/ir/`, with `// expect-ir: <function> has no|has some|has N <op>` and `calls|does not call
  <symbol>`, names only, README "Tests") and multi-module projects (`tests/modules/<case>/`). Maxon's spec tests (`specs/`) are the corpus that measures progress: the count that passes
  may only go up. The gate runs every spec test (`spec-test specs --require-passed`) and fails when a test that
  `specs/passed.txt` lists does not pass, so a regression in one stops the commit that makes it; a test that passes and
  is not listed is counted as new. `specs.ps1` writes the list again (`--record-passed`): it adds the new passes, each scoped
  to the host that recorded it (`file.md: test @x64-windows`, until every platform that runs it has passed it; README, "Tests"),
  drops a listed test only where the conversion now skips it, and keeps one that fails. A host is held only to the rows that
  are unscoped or name it, and scopes are written by the runner, never by hand. A language change that makes a listed
  test wrong changes its status through the conversion's skips (`self/driver/skips.tsv`, `convert/`), never by an
  edit of the list.
- **Determinism.** Never let the iteration order of a map, in the compiler or a generator, reach output, diagnostics,
  or the order in which registers, slots, blocks, strings or symbols are allocated: iterate lists or sorted keys, and
  merge parallel results in source order.

## Structure

- **The modules of `self/` are layers** (`README.md`, "Packages"). A module names only the modules below it in the
  list; a change that needs a cycle is a design problem, not a reason to merge modules. Put new code in the module
  whose phase it belongs to, and export only what another module uses.
- **A module's stage waits only on the modules it names.** Each stage of a module (parse, resolve, aliases, declare,
  constants, check, generate) is a task that waits for the module's stage before it and for the stages of the modules
  it names whose results it reads (README, "The modules phase"); there is no barrier across all modules. A stage reads
  only results of stages it waited on, and never writes another module's declarations or types.
- **Data the driver owns stays out of the model.** `ast.Module` holds what describes a module; per-phase products
  such as IR and code units belong to the driver.

## Code quality

- **Fix the class, not the instance.** Before fixing a defect, find where else the same decision is made, and make it
  in one place that every caller goes through.
- **No workarounds.** Fix the cause. A symptom without a mechanism is the next thing to debug, never a known issue to
  describe as unexplained.
- **Never hand-write what a generator writes.** Syntax, AST nodes, tokens and keywords are edited in
  `self/syntax/Maxon.g4`, the diagnostics in `self/diag/codes.tsv` and `messages.tsv`, the targets' register files and
  conventions in `self/backend/targets.tsv`, the IR's operations in `self/ir/ops.tsv`, the x64 and arm64 forms in
  `self/backend/x64.tsv` and `arm64.tsv`, the layouts and the system's numbers and imports in `self/backend/abi.tsv`, and
  the built-in types in `self/ast/builtins_types.tsv`, the runtime's entries in `self/ir/runtime_entries.tsv` and the built-in functions in `self/ast/builtins_functions.tsv`, `builtins_library.tsv` and `builtins_raw.tsv`; then `.\gate.ps1 generate`. Never edit a `*_gen.*` file. Code that handles every member of a closed set (a node
  kind, an IR operation) matches on every one, with no default arm, so a new member fails the build where it is not
  handled yet.
- **No silent unhandled cases.** A type switch or `if` chain that does not cover every case ends in a panic with a
  message naming what was not handled, never a default value. No sentinel return values.
- **Diagnostics are deterministic and name the fix.** A compile error is a property of the program, says what is
  wrong and how to fix it, and is a `diag.CompileError` in the stage's error list. Any panic is an internal compiler
  error. A syntax error gets the parser's generic error, not a dedicated diagnostic.
- **No duplicated logic.** Factor shared code into one helper, including duplication that already exists.
- **Comments explain why, never how, and never history.** Most code needs none. Git holds the history.
- **No magic values.** Name constants that carry meaning.

## Working in this repository

- **Automate repetitive work with tools.** A change that repeats across many files (renaming built-ins, renumbering
  error codes, rewriting `tests/` and `self/`, importing maxon code or specs) is done by a tool, not by hand. A tool
  that will be run again is a command of the compiler (`self/driver`, as `rewrite`, `qualify` and `rename` are) or
  is a command of the gate (`gate/`), or is a Maxon program of its own, as `convert/` is; a one-off goes in the scratch
  directory.
- **Scratch files stay out of the repository**: logs, generated test projects, diffs and notes go in the system temp
  directory or your session's scratch directory.
- **Commit only when the user asks.** Commit messages describe what changed and why; the first line is a summary.
- **Keep `README.md` true per stage.** When a stage of the plan lands, update the README for what it changed (the
  language subset, commands and flags, packages, pipeline, IR, and "Where it differs from Maxon").
