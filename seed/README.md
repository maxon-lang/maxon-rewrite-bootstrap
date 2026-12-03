# seed

The seeds are the compilers that every build of minimaxon starts from: the self-hosted compiler, `self/`, compiled by
itself, one for each host it is built on: `minimaxon.exe` for x64 Windows, `minimaxon-x64-linux` for x64 Linux and
`minimaxon-arm64-macos` for arm64 macOS.
Nothing else in the repository compiles Maxon, so the gate itself, `gate/`, is built by the host's seed (`gate.ps1` and
`gate.sh` build it when what it is built from changed), and the gate (`.\gate.ps1 check` or `./gate.sh check`, which
`.\check.ps1` and `./check.sh` run) and the day-to-day build both begin by having the host's seed build `self/`; the gate
builds one compiler that way and tests it, so the seed's code generator is the one the gate tests. A new seed must compile
`gate/` too, which the renewal checks.

The Windows seed was first built from the commit that added it (whose parent is `ecd1797`), the commit at which the Go
compiler was removed: the Go compiler built `self/` into C1, C1 built C2, C2 built a C3 byte-identical to it, and C2 passed
the corpus and became this file.

## Renewing them

A seed has to compile `self/` and `runtime/`, so the seeds are renewed when they are to use a language feature or a
built-in the seeds do not compile. They are also renewed after a batch of features lands, so that the compiler the gate
tests is not far behind today's code generator. For a language feature, land the feature in `self/` first, written without
using it, then run, on x64 Windows,

```powershell
.\seed.ps1
```

which is `.\gate.ps1 seed`, the command `gate seed` of the gate written in Maxon (`gate/seed`). It has the Windows seed build `bin\c1.exe`, C1 build `bin\c2.exe` and C2 build
`bin\c3.exe` (each uncached, C3 with its IR verified), and refuses unless C2 and C3 are identical, a check of seconds that
keeps a compiler that does not reproduce itself out of `seed/`. C2 then cross-builds the Linux compiler
(`--target=x64-linux`) and the macOS one (`--target=arm64-macos`, under the seed's own file name, since a Mach-O
executable is signed under its name), and C2 replaces `minimaxon.exe` and the cross-built compilers `minimaxon-x64-linux`
and `minimaxon-arm64-macos`; before it does, it has C2 `check gate`, and refuses when C2 cannot, since the seed builds
`gate/` in every run of a command of the gate. The renewal runs no suites and proves nothing on another machine: CI does that. Every gate whose
parts include `main` ends with the step `compiler reproduces itself`, in which the host's seed builds C1 of the tree, C1
builds C2 and C2 a C3 identical to it, so the push of the new seeds has `windows-x64` prove the Windows seed, `linux-x64`
the Linux seed and `macos-arm64` the macOS seed, each on its own platform (README, "Continuous integration"). arm64 Linux
has no seed.

The three seeds therefore always come from one commit of `self/` and one renewal: there is no way to renew one alone.
The renewal runs on Windows, whose seed starts it, and Linux and macOS only build from their seeds. Windows keeps no
executable bit, so the renewal marks the Linux and macOS seeds executable in git's index (`git update-index --chmod=+x`),
without which a clone could not start them.
Commit the new seeds on their own, saying in the message what they can now compile; `self/` and `runtime/` may use the
feature from the next commit on.

## A fix to a miscompile

After a fix to a miscompile (wrong code from lowering, the optimizer or a back end), the seeds are renewed before `self/` or
`runtime/` relies on the fixed form. The gate's compiler is built by the seed: C1 is the seed's code generator's output, so
until the renewal the compiler the gate tests still carries the fault wherever `self/` uses the form, whatever the fixed
compiler would make of it. Land the fix with `self/` written around the fault, renew the seeds, and use the form from the
next commit on, as for a language feature.

## A change of a layout the seeds bake in

A few layouts are shared between the code a compiler makes and the runtime that code links, and are baked into the seed's
code generator: a String's two words are one (`self/backend/abi.tsv`'s String rows, `runtime/inline.maxon`). A change of such a
layout cannot land as an ordinary change, nor as the two commits of a language feature: the seed can compile neither the new
runtime, which reads the words through intrinsics the seed does not know, nor code that agrees with it. It lands as one commit
that carries the change and the seeds renewed for it, by a staged renewal, run on x64 Windows before the change is
committed:

1. Apply the change to a checkout of `main` and regenerate (`.\gate.ps1 generate`); commit nothing yet.
2. `.\seed.ps1 --staged` (`.\gate.ps1 seed --staged`). The seed builds `bin\c0.exe` of today's `self/` against the
   runtime of `HEAD`, which is the one it was renewed with: it runs from `bin\seed-stage\`, which holds a copy of it, that
   runtime and `HEAD`'s `stdlib/` (from `git archive`) and `self/`, since a compiler finds the runtime, the library and its
   own source by its executable's directory. C0 makes code of the new layout, so it builds C1 against the new runtime in the seed's place, and the renewal
   goes on as above: C1 builds C2, C2 builds a C3 identical to it, C2 cross-builds the Linux and macOS compilers, and the
   three seeds are replaced.
3. `.\check.ps1`: the gate builds its compiler from the new seed.
4. Commit the change and the three seeds together, saying in the message that the seeds were renewed for the layout.

## A change that makes the compiler prove more than the seed

When the compiler learns to prove more, it refuses what it now proves needless (a `try` that cannot fail is `E3944`), so the
change removes those from `self/` and `runtime/`, and the seed, which does not prove them, can no longer build its sources.
Such a change lands as one commit with the seeds renewed for it, by a renewal from the revision before the removal:

1. On a branch of `main`, commit the compiler's change alone, with `self/` and `runtime/` still written for the seed (the
   seed builds that commit), then the removal of what the new compiler refuses.
2. `.\seed.ps1 --from=<the first commit>` (`.\gate.ps1 seed --from=<rev>`), with the removal committed or in the
   working tree. The revision must be an ancestor of `HEAD`. The seed builds `bin\c0.exe` of the `self/` and `runtime/` of
   that revision, from `bin\seed-stage\`, which holds a copy of the seed and those two trees with the revision's `stdlib/`
   (from `git archive`); building `self/` reads nothing else, the library modules it names among it. C0 proves what the change proves, so it builds C1 of the working tree's `self/` and `runtime/`
   in the seed's place, and the renewal goes on as above: C1 builds C2, C2 builds a C3 identical to it, C2 cross-builds
   the Linux and macOS compilers, and the three seeds are replaced. The renewal prints the revision's commit and tree.
3. Make the change, the removal and the three seeds one commit, saying in the message that the seeds were renewed because
   the compiler proves more than the old seed, and naming the tree of the revision C0 was built of.
