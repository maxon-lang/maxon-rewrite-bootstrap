# Compile time of `self/`

One build of `self/` per row (`go run ./cmd/gate selftime`; `.\selftime.ps1` calls it).

## Until 2026-11-21: built by the Go compiler

Total is the Go compiler's wall time (`minimaxon build self --timings`, uncached); check and generate are its task time
summed over the modules. C1 is `self/` built by the Go compiler and C2 is `self/` built by C1; their columns are the
wall time of each building `self/`. The Go compiler was removed on 2026-11-21, and its columns end with it.

| Date | Commit | Stage | `self/` lines | Total ms | Check ms | Generate ms | C1 ms | C2 ms |
|---|---|---|---:|---:|---:|---:|---:|---:|
| 2026-11-21 | ca214e8 | Before Stage 1.2a | 8708 | 17.8 | 15.8 | 13.7 | — | — |
| 2026-11-21 | fa6af54 | 1.2a syntax realignment | 8718 | 15.2 | 11.0 | 11.0 | — | — |
| 2026-11-21 | 1e781fd | 1.2a diagnostics table | 8806 | 17.3 | 11.5 | 11.9 | — | — |
| 2026-11-21 | 6476c3c | 1.2a built-ins generator | 8948 | 15.6 | 15.1 | 12.5 | — | — |
| 2026-11-21 | 90ecf9f | 1.2a modules | 9021 | 16.1 | 16.0 | 9.0 | — | — |
| 2026-11-21 | 35d0ed5 | 1.2a errors (throws) | 9052 | 16.6 | 16.3 | 12.2 | — | — |
| 2026-11-21 | 46d0574 | 1.2a scheduled front | 9052 | 15.9 | 12.0 | 10.6 | — | — |
| 2026-11-21 | 588462b | 1.2a maxon message text | 9353 | 17.6 | 10.0 | 12.1 | — | — |
| 2026-11-21 | 0a3c110 | 1.2a collection built-ins | 9389 | 16.6 | 12.1 | 11.2 | — | — |
| 2026-11-21 | 26ce7e8 | 1.2a byte arrays | 9394 | 18.7 | 13.6 | 13.8 | — | — |
| 2026-11-21 | 64a224d | 1.2a OS built-ins | 9602 | 17.1 | 10.9 | 13.2 | — | — |
| 2026-11-21 | 8a4afe2 | 1.4 self command line | 9740 | 17.8 | 12.6 | 14.2 | — | — |
| 2026-11-21 | e8db56c | 1.4 PE writer | 10099 | 20.9 | 16.9 | 16.1 | — | — |
| 2026-11-21 | 3423b29 | 1.4 x64 encoder generator | 11044 | 28.8 | 20.5 | 19.8 | — | — |
| 2026-11-21 | 6287bbd | 1.4 IR generator, declare passes | 15876 | 20.7 | 16.9 | 21.4 | — | — |
| 2026-11-21 | d818d1e | 1.3 generated parser | 16874 | 21.0 | 18.6 | 23.0 | — | — |
| 2026-11-21 | 1ff3eb5 | 1.4 codegen and linker | 19488 | 20.7 | 20.5 | 25.7 | — | — |
| 2026-11-21 | c15cbee | 1.4 IR lowering | 24558 | 25.3 | 29.0 | 29.0 | — | — |
| 2026-11-21 | ca244dc | 1.4 bodies check | 26939 | 29.5 | 28.7 | 32.0 | — | — |
| 2026-11-21 | dce0db3 | 1.4 runtime core, behaviours | 28588 | 34.2 | 36.2 | 31.3 | — | — |
| 2026-11-21 | b394ea3 | 1.4 ownership pass | 30889 | 46.1 | 42.2 | 39.8 | — | — |
| 2026-11-21 | 181cfdf | 1.4 runtime arrays, layout table | 30889 | 39.3 | 38.6 | 30.6 | — | — |
| 2026-11-21 | 655806e | 1.4 range analysis, runtime OS | 32961 | 53.9 | 45.8 | 39.6 | — | — |
| 2026-11-21 | 054227e | 1.5 self-compile works | 33606 | 48.2 | 38.8 | 37.7 | 2032 | 4471 |
| 2026-11-21 | 7260842 | 1.5 M1 gate: c1 and c2 test pass | 34043 | 131.0 | 120.0 | 221.6 | 3896 | 7034 |
| 2026-11-21 | 5b316e8 | 1.6 interpreter, 1.7 spec runner | 41083 | 49.7 | 53.4 | 45.5 | 2387 | 5719 |

## From 2026-11-21: built from the seed

Seed is the wall time of the host's seed building `self/` into C1, C1 that of C1 building it into C2, and C2 that of C2
building it again, each without the build cache. Rows since 2026-11-29 are written by `go run ./cmd/gate selftime`, which
`gate land` runs after each push that changes `self/` or `runtime/` (not the skip table), so every such landing has a row;
a row is one build each for the seed and C1, and for C2 the fastest of three. Date is the date of the commit measured (as
`git log --format=%cs` gives it; the day of the measurement in the older rows), Commit its first eight digits, and Stage that commit's subject; the rows are in the order
of the dates, a commit measured again on a host replaces its row, and a conflict between two landings' rows is resolved by
tool to the union of the rows in that order, with one row for each commit and machine. `self/` lines are the lines that are not
blank. `.text` bytes is the size of C2's code (the virtual size of its `.text` section on Windows, its `__text` section on
macOS, its first segment after the headers on Linux); rows before Phase 3 have none. Peak MB is the most physical memory C2's
build held at once (its peak working set on Windows, its maximum resident set on Linux and macOS) and Commit MB the most it
had committed, which only Windows tells: `—` on the other hosts, and on rows before 2026-11-22. The numbers of one host are
not those of another, even of one target: Host is the machine's name and its target (`eric-pc x64-windows`, `coordinator
x64-windows`, `cloud x64-linux`), the name being the lowercased hostname or the value of `MAXON_SELFTIME_MACHINE` when that is
set, and the watch compares a row only with the last five rows of its own Host cell. Watch is empty, or says what rose more
than 3% over the median of that machine's last five rows (with at least three): C2's time, or C2's time per thousand lines of
`self/` (`gate land` says it in words on its `Landed:` line). A row without a Host cell (written by `selftime.ps1` before the
column existed) or with a target alone is the coordinator's machine, and is read as `coordinator x64-windows` (or `coordinator`
and its target). The rows up to 2026-11-29 were taken on the coordinator's machine, except the row of 134702cd, which was
taken on `eric-pc` and whose cell was corrected. Cached ms is C2 rebuilding `self/` with a warm build cache after one comment
line is added to a source file of `check`, a module in the middle of the graph (best of three, in a copy of the tree with a cache
of its own): what a change of one module costs; rows before 2026-11-29 have none, and the watch does not read it.

| Date | Commit | Stage | `self/` lines | Seed ms | C1 ms | C2 ms | `.text` bytes | Peak MB | Commit MB | Host | Watch | Cached ms |
|---|---|---|---:|---:|---:|---:|---:|---:|---:|---|---|---:|
| 2026-11-21 | 750979c | cutover: seed, Go compiler removed | 49378 | 7723 | 7850 | 7355 | — |
| 2026-11-21 | 8cbb12d | fix command; specs at 2,251 | 50660 | 7972 | 7113 | 7132 | — |
| 2026-11-21 | c840d38 | formatter selftests | 50743 | 7810 | 7145 | 7422 | — |
| 2026-11-21 | 0272a11 | operator chains walked with a loop | 50933 | 7772 | 7497 | 7533 | — |
| 2026-11-21 | e056ae6 | inline collection fast paths | 51031 | 8067 | 7717 | 3436 | — |
| 2026-11-21 | c38fecb | return converts a proved integer | 51113 | 8140 | 7747 | 3664 | — |
| 2026-11-21 | ce3da3f | fix specs skips differing codes | 51232 | 8307 | 7652 | 3493 | — |
| 2026-11-21 | 8041219 | Phase 2: literals, try handler, for over a collection | 52220 | 7730 | 8527 | 4098 | — |
| 2026-11-21 | 58013ee | Phase 2: typealiases in types, built-ins, conditional try | 54696 | 8704 | 8466 | 4214 | — |
| 2026-11-21 | bd64be8 | Phase 2: message texts, Type from value | 55242 | 9102 | 8231 | 4247 | — |
| 2026-11-21 | fa4b30a | seed renewed; closures; one-compiler gate | 56765 | 4217 | 4086 | 4014 | — |
| 2026-11-21 | 98aae37 | Phase 2: closures, floats, tuples, extensions, interfaces, raw values | 64354 | 5114 | 5546 | 5500 | — |
| 2026-11-21 | a65524a | Phase 2: third batch (extensions, sibling calls, project model, fixed arrays, directives) | 66926 | 5506 | — | — | — |
| 2026-11-21 | 6f9999f | Phase 2: fourth batch (interface values, extensions, casts, frame box), seed 6f9999f | 69471 | 5723 | 5843 | 5785 | — |
| 2026-11-21 | 3f5b380 | Phase 3 T1: measurement tools | 69860 | 6804 | 6431 | 6017 | 6443248 |
| 2026-11-21 | 30d6d11 | Phase 3: new allocator on every build, constants in data, structural hash handles, stage signatures part 1 (machine shared with two agents) | 89248 | 8422 | 26111 | 7639 | 3631833 |
| 2026-11-22 | e81e761 | Phase 3: parallel executor and runners, register convention, inlining, element ops, CSE/LICM, selection quality, division by constant, xmm class | 101499 | 2065 | 2044 | 2043 | 2588568 |
| 2026-11-22 | 3fcdf6d | Phase 3 done: build cache, x64-linux, per-thread heap; first row with memory (two agents building alongside) | 103039 | 1480 | 1401 | 1408 | 2611481 | 425.8 | 441.4 |
| 2026-11-22 | 87cc499 | Phase 4: stdlib loader, line-fit code placement, fallback IR on demand (three agents building alongside) | 103870 | 2729 | 1708 | 1411 | 2811949 | 387.9 | 403.5 |
| 2026-11-22 | 84f5f83 | Phase 4: green-thread runtime, async/await, borrowed iterators, interface bounds (one agent building alongside) | 107696 | 2694 | 2593 | 2610 | 2922605 | 390.9 | 402.8 |
| 2026-11-22 | 36944b1 | native Map, neutral backend, behaviours without stacks | 110696 | 1913 | 1882 | 1843 | 3479085 | 440.4 | 453.3 |
| 2026-11-22 | 2c02f3b | arm64 targets, swiss Map, service batching, String intrinsics | 124783 | 2213 | 2216 | 2254 | 4082349 | 482.2 | 500.6 |
| 2026-11-22 | 4997b01 | panic line lookup and ownership borrow cache | 124903 | 2292 | 1799 | 1962 | 4088746 | 470.2 | 497.2 |
| 2026-11-23 | d87df6e | two-word String (stage 1), lower split from inline | 126630 | 2297 | 1495 | 1469 | 4630314 | 527.2 | 554.7 |
| 2026-11-23 | 0ecefbe | String elements in place, empty-slot panic entry | 126925 | 2408 | 1568 | 1573 | 4353898 | 511.3 | 543.9 |
| 2026-11-23 | 882e693 | read-only literals, ASCII bit, StringBuilder | 127167 | 2291 | 1434 | 1672 | 4361642 | 516.0 | 540.5 |
| 2026-11-23 | b64577c | debug info behind a flag; one-allocation interpolation, builder and append removed | 129770 | 2305 | 1521 | 1444 | 4355178 | 526.4 | 545.6 |
| 2026-11-23 | 9dbfc6e | String views, var views, debug-info locals, E3944 removed, seed renewed | 131958 | 1792 | 1684 | 1652 | 4437738 | 526.4 | 546.6 |
| 2026-11-23 | fc53e85 | page heap, demand-driven imports, debug port (measured with five agents building) | 132425 | 1774 | 1667 | 1680 | 4463530 | 548.6 | 561.8 |
| 2026-11-24 | 1130276f | maps without Option, readers lend (1130276f); machine busy | 142299 | 1699 | 1462 | 1473 | 4785962 | 572.5 | 589.8 |
| 2026-11-24 | 1130276f | The compiler's maps hold no Option per slot and lend their values; hot readers and passes read and move in place | 142299 | 2137 | 1903 | 1794 | 4785962 | 548.9 | 564.0 | eric-pc x64-windows |  |
| 2026-11-24 | ca631aa3 | Directory.delete of a path through a file is notFound on Linux and macOS, as on Windows | 142890 | 1871 | 1846 | 1809 | 5019114 | 543.4 | 557.1 | eric-pc x64-windows |  |
| 2026-11-24 | cde2a8be | An Option of a record or an array is the payload's address, 0 for none: no box | 144109 | 1856 | 1865 | 1844 | 5030775 | 553.4 | 566.6 | eric-pc x64-windows |  |
| 2026-11-24 | 3d39e14d | The monitor does not suspend again a Windows thread that has not run since, and green-preempt-runtime counts slices, not seconds | 146031 | 1914 | 1970 | 1918 | 5167994 | 428.0 | 433.7 | eric-pc x64-windows | C2 +5.0%, ms per 1000 lines +3.2% |
| 2026-11-24 | 04550936 | The gate compiles, and runs none of, the corpus for each target the host cannot run, and the spec tests for one | 147597 | 1938 | 1947 | 1933 | 5350775 | 445.5 | 456.4 | eric-pc x64-windows | C2 +4.9% |
| 2026-11-25 | 6a6cd871 | Merge main into proven-access | 148329 | 1939 | 1921 | 1897 | 5366903 | 446.7 | 456.4 | eric-pc x64-windows |  |
| 2026-11-25 | 1075196d | Merge main into proven-access | 150414 | 1979 | 1878 | 1853 | 5460407 | 466.9 | 479.0 | eric-pc x64-windows |  |
| 2026-11-25 | 62abb589 | rules.maxtest reports a broken bound with its full panic message in checkReached again, without the reportBroken and stepText workarounds that hid the allocator bug 59d43678 fixes. | 151455 | 1927 | 1867 | 1870 | 5497591 | 473.9 | 489.7 | eric-pc x64-windows |  |
| 2026-11-25 | 00dd7b08 | A while loop may state an invariant after 'requires', which the range analysis proves where the loop is entered, at the end of its body and at each continue and then knows inside the loop and after it, and a midpoint lo + (hi - lo) / 2 of a range known not to be empty lies inside it, so a binary search, a reverse, two pointers and a stride need no try | 153374 | 2114 | 1890 | 1873 | 5480887 | 468.3 | 484.9 | eric-pc x64-windows |  |
| 2026-11-26 | b262344e | The fuzzer fixes a generated program in the library tier, where main now checks it, so a program refused only for a needless try runs again | 158559 | 1962 | 1929 | 1881 | 5657591 | 493.5 | 509.1 | eric-pc x64-windows |  |
| 2026-11-26 | da1f76ac | On Windows a path of 248 units or more, or one not rooted at a drive or a share, reaches Win32 as its full path in the extended form, as maxon's runtime hands it over | 159070 | 1945 | 1908 | 1893 | 5676215 | 491.6 | 504.8 | eric-pc x64-windows |  |
| 2026-11-26 | 8380a566 | A program started with a standard fd closed opens the null device there at start-up, so a child that inherits the stream gets it | 159847 | 1910 | 1949 | 1917 | 5699767 | 491.7 | 506.9 | eric-pc x64-windows |  |
| 2026-11-26 | 11e1fc5b | The interpreter hands the host the empty name for a path that holds a NUL, as the runtime reads it, instead of stopping at a joined path that FilePath.from refuses on Windows | 160647 | 1949 | 1959 | 1925 | 5726135 | 492.6 | 507.2 | eric-pc x64-windows |  |
| 2026-11-27 | 46dd4347 | A message's handle to its own service is self.handle, another owner of the service whose message runs, as a copy of a handle is, and self.handle outside an export instance method of the type is E3953 | 163345 | 2014 | 1982 | 1967 | 5812087 | 506.7 | 520.7 | eric-pc x64-windows |  |
| 2026-11-27 | a3bd69bf | The library's names index (.names) is trimmed, counted and cleared with the cache's other files, and a compile that reads it writes down its use, as one that reads an entry, a checked state or a summary does, where it was never deleted and one was left for every compiler's build | 165547 | 1990 | 2031 | 2012 | 5895479 | 511.9 | 527.6 | eric-pc x64-windows | C2 +4.5% |
| 2026-11-27 | f407188a | A timer or ticker armed toward a service that has ended holds no message: timerArm takes armedListAdd's answer, and where the service's armed word carries armedEnded the record, never listed and so seen by no end, loses its postedOnTimer mark and its timer word and is queued at once, cancelled, leaving the timer as it was, as socketNotify does for a socket | 167549 | 2100 | 2064 | 2091 | 5995127 | 522.0 | 537.0 | eric-pc x64-windows | C2 +6.3%, ms per 1000 lines +3.6% |
| 2026-11-27 | fdcb8196 | A test whose exit is not the expected one shows the end of its standard output beside its standard error, in the corpus runner (natively and under the interpreter) and the spec runner: its last 20 lines, at most 2000 bytes, cut at a character, after "..." where more came first (stdoutTail), where the report gave standard error alone and a program that said what failed on standard output said nothing | 168147 | 2151 | 2149 | 2101 | 6021751 | 525.4 | 541.0 | eric-pc x64-windows | C2 +4.5% |
| 2026-11-28 | b554dc98 | A slice, an append and a clone of an array of plain data copy their span in one copy of the bytes: ir.plainElementBytes decides, rt.array.appendSpan copies a slice's and an append's, and the copy routine copies the buffer whole | 174375 | 2242 | 2386 | 2441 | 6202423 | 541.6 | 559.2 | eric-pc x64-windows | C2 +16.7%, ms per 1000 lines +12.2% |
| 2026-11-28 | 4234b541 | runtime: zeroRange takes a count of at least one byte, a ZeroedBytes, so a call with nothing to zero is refused where it is written or ends the program, never a quiet no-op | 178280 | 2942 | 2855 | 2482 | 6341047 | 550.4 | 571.2 | eric-pc x64-windows | C2 +18.2%, ms per 1000 lines +11.4% |
| 2026-11-28 | 6b452ab6 | The spec runner's cleanup never panics: an entry it cannot list or delete is given its access back, and one that stays is named | 184502 | 2732 | 2967 | 2779 | 6799031 | 626.2 | 652.6 | eric-pc x64-windows | C2 +13.9%, ms per 1000 lines +8.2% |
| 2026-11-28 | e68e60e2 | An awaited send's handler binds the send's error merged with the reply's, as maxon's | 186714 | 2594 | 3001 | 2870 | 6970039 | 642.3 | 670.4 | eric-pc x64-windows | C2 +15.7%, ms per 1000 lines +9.8% |
| 2026-11-28 | 2fe9f0dd | test --repeat=N makes each program of the corpus N jobs, file#1 to file#N, that share one compile: the first copy compiles and the others queue a run of its executable on the board, so the runner's window of executables runs them side by side as 25 hand-made copies of a program did (50 copies of green-preempt-runtime compile once and pass 50/50), a copy that fails is named in the RUN, FAIL and PASS lines and the summary adds `N runs of each, F failed runs`, the copies of a `// runs: alone` program run one after another, and the board deletes the shared executable when the last copy has ended | 169260 | 2117 | 2170 | 2084 | 6067703 | 529.4 | 544.6 | eric-pc x64-windows |  |
| 2026-11-28 | 6e2314e5 | A server reads into a buffer it lends and sends a response's head and body in one vectored send and a file by sendfile: TcpClient.readAvailableInto, sendPair and sendFile, over the runtime's socketSendPair and socketSendFile | 174257 | 2153 | 2358 | 2343 | 6232567 | 544.4 | 561.2 | eric-pc x64-windows |  |
| 2026-11-28 | ac63c0b7 | A field that a module's name is read past before a type of the module is held to the same check as a local or a parameter: where its type has a member of the type's name, the name is ambiguous (E3964) | 169345 | 2079 | 2118 | 2062 | 6069751 | 529.4 | 544.7 | eric-pc x64-windows |  |
| 2026-11-28 | dd3c470b | The runtime's source has 128-bit vectors: the built-in type __Vector128, which only the runtime module names, and the __Raw vector intrinsics (load and store at any address, zero, of two words, a word by its lane, xor, and, or, the sum of 32-bit lanes, a byte shuffle, and shifts of the whole vector by bytes and of each 64-bit lane by bits), each one IR vector operation (VecLoad, VecStore, VecZero, VecFromWords, VecWord, VecBin, VecShift) on a register of the new kind vector, which the class analysis puts in an xmm register: SSE2 to SSE4.1 forms on x64, q-register forms on arm64 (proved against Go's arm64 assembler). An xmm register's spill slot is two words, 16-aligned on arm64, and arm64 copies an xmm register whole, so a vector is spilled and moved whole; a callee-saved vector register takes two words of the frame, rt.asyncPreempt saves all 128 bits of each vector register, and every spill slot, a parameter's moved to memory among them, is given out through spillSlotGiven and spillSlotsAfter; tests/runtime/vectors.maxon holds each intrinsic to its words and twenty vectors across a call | 171627 | 2131 | 2308 | 2291 | 6150583 | 530.7 | 546.7 | eric-pc x64-windows |  |
| 2026-11-28 | 936e1121 | The runtime's vectors have the shuffles, the AES rounds, the carry-less product, each target's SHA-256 instructions and a probe of the processor's features: everything the runtime's AES-GCM and SHA-256 are to be written on before the seed is renewed | 174145 | 2143 | 2384 | 2336 | 6227895 | 539.4 | 554.5 | eric-pc x64-windows |  |
| 2026-11-28 | b5500f82 | A call through a bound of a type parameter is judged at the instance's type argument: a message that upserts into a Map with String keys or fills a Set of counts is no longer refused as one that may wait on another party (E3221), and an instance whose key's hash does wait still is | 169589 | 2084 | 2269 | 2257 | 6085559 | 529.0 | 547.7 | eric-pc x64-windows |  |
| 2026-11-28 | 4527a656 | ecdh.md runs natively only: the interpreter runs its six recorded tests past the 10 s run deadline under a full spec run's load | 169590 | 2099 | 2276 | 2261 | 6085623 | 529.6 | 546.1 | eric-pc x64-windows |  |
| 2026-11-28 | b55b8b86 | cmd/convert converts a for loop over a string's split(delimiter): minimaxon's split gives an array of the pieces, which a loop walks, so the loop is no unsupported iteration | 169345 | 2098 | 2103 | 2098 | 6069751 | 528.7 | 545.1 | eric-pc x64-windows |  |
| 2026-11-28 | 1560d38a | Two shifts and an or that make a rotation fold to one rotation, of a word or, where the bits above 32 are known to be 0, of its low 32 bits | 181366 | 2674 | 2636 | 2597 | 6500855 | 565.8 | 586.2 | eric-pc x64-windows |  |
| 2026-11-28 | af93beac | The ending fix of a return whose value reads the local takes the value first, so it converges | 182046 | 2538 | 2682 | 2639 | 6564407 | 573.3 | 593.3 | eric-pc x64-windows |  |
| 2026-11-28 | 3b90a885 | Add-with-carry built-ins: a sum of words and its carry are one add, and a chain of them one add and adds with carry, on x64 and arm64 | 183188 | 2502 | 2698 | 2647 | 6595639 | 580.2 | 602.5 | eric-pc x64-windows |  |
| 2026-11-29 | d6bc4580 | A digit escape of a string or a byte string with too few hex digits is E1004 in maxon's words and place | 191501 | 2278 | 2401 | 2305 | 7164983 | 665.8 | 695.9 | x64-windows | C2 +39.5% |
| 2026-11-29 | 134702cd | first row of `gate selftime`, on origin/main (the third of three runs: 3005, 3137, 3108 ms); the first row since 2026-11-24 | 191430 | 3101 | 3125 | 3108 | 7161783 | 657.4 | 686.2 | eric-pc x64-windows |  |
| 2026-11-29 | 27e6f939 | An integer literal past u64.max is E2011 in maxon's words, not the generic E2004 | 191505 | 2582 | 2882 | 2539 | 7165239 | 665.6 | 695.0 | desky x64-windows |  |
| 2026-11-29 | dc1cd7b5 | A reserved name used as a value is E3155, and an implements clause naming no interface E3015, in maxon's words | 191558 | 2395 | 2335 | 2302 | 7167479 | 665.8 | 694.2 | desky x64-windows |  |
| 2026-11-29 | 9599cb4a | A replacing send of a coalescing kind takes a place only for the behaviour it queues, so no place is given back unstarted | 191503 | 2319 | 2418 | 2383 | 7165303 | 663.5 | 696.1 | desky x64-windows |  |
| 2026-11-29 | fd454da3 | specs/ regenerated for the HeapStats rows: their tests carry the skip, and the rows that pass on the Mac too lose their scope | 191514 | 1969 | 2001 | 1938 | 6833896 | 671.8 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 89d5c6b3 | A raw door's own argument is put first only where it is refused, not where it is a consequence | 191549 | 3087 | 3009 | 2983 | 7167927 | 655.4 | 684.3 | eric-pc x64-windows |  |
| 2026-11-29 | 6a77c335 | The spec conversion keeps the tests that name the library's __ManagedDirectory, and the ones that now pass are recorded | 191765 | 1672 | 1652 | 1639 | 6842344 | 673.1 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 814fa870 | A call through an interface value or a type parameter's bound may name its first argument | 191604 | 2448 | 2459 | 2392 | 7169591 | 661.3 | 690.0 | desky x64-windows |  |
| 2026-11-29 | 0c47aa65 | On macOS File.renameNew is renamex_np with RENAME_EXCL, as maxon's, so a directory moves too; a file system that refuses the flag still gets the link and unlink | 191765 | 1674 | 1650 | 1646 | 6842344 | 664.1 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 924eab69 | The spec tests of __Builtins.ucdByteAt and ucdI64At, with the try that the fix now gives their unproved arithmetic, pass on arm64 macOS and are recorded | 192022 | 1703 | 1723 | 1698 | 6849640 | 664.2 | — | joyces-macbook-pro.local arm64-macos | C2 +3.2%, ms per 1000 lines +3.0% |
| 2026-11-29 | 661ae945 | The UCD intrinsics' tables and readers go only to the runtime and the interpreter, so the parser no longer carries them | 192002 | 1684 | 1658 | 1653 | 6849640 | 662.3 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 5171dfc5 | The skip rows and the README say Expect is not yet ported, where the runner's difference is recorded | 192022 | 2523 | 2450 | 2324 | 7182775 | 670.1 | 701.6 | desky x64-windows |  |
| 2026-11-29 | d7997875 | O4: handles are scalars, only the explicit ends end a service, and a service's end waits for its children | 192167 | 2399 | 2362 | 2323 | 7188215 | 668.9 | 696.6 | desky x64-windows |  |
| 2026-11-29 | 16a3bf46 | A cast to a bits(64) pattern of a negative word that arithmetic folds to is its 64 bits, as at run time | 192231 | 2537 | 2457 | 2405 | 7191351 | 669.0 | 699.8 | desky x64-windows | C2 +3.5%, ms per 1000 lines +3.4% |
| 2026-11-29 | a4112d5e | A use of a moved value is all that the ownership pass says of its site, as maxon says | 186574 | 2560 | 2965 | 2832 | 6964023 | 642.2 | 671.5 | eric-pc x64-windows |  |
| 2026-11-29 | 3721f1b4 | A subreaper waits for the orphans it adopts, and a var of the runtime names its type | 188223 | 2980 | 2939 | 2900 | 7031927 | 647.0 | 673.1 | eric-pc x64-windows |  |
| 2026-11-29 | 6105beb3 | __Builtins.runProcess runs a command line through the host's shell, and maxon's bare-name process builtins are skip rows | 190407 | 3059 | 3020 | 3010 | 7120695 | 656.6 | 685.0 | eric-pc x64-windows | C2 +4.9% |
| 2026-11-29 | a1ccdab7 | Positions where maxon's differ: a closure of the wrong arity, a binary expression and the other single places | 191063 | 3002 | 3000 | 2994 | 7146679 | 653.7 | 680.3 | eric-pc x64-windows | C2 +3.2% |
| 2026-11-29 | d6bc4580 | A digit escape of a string or a byte string with too few hex digits is E1004 in maxon's words and place | 191501 | 2989 | 2990 | 3005 | 7164983 | 650.4 | 679.3 | eric-pc x64-windows |  |
| 2026-11-29 | 27e6f939 | An integer literal past u64.max is E2011 in maxon's words, not the generic E2004 | 191505 | 3010 | 3062 | 3007 | 7165239 | 660.0 | 687.7 | eric-pc x64-windows |  |
| 2026-11-29 | e219ecef | Self compile times of eric-pc from 1130276f to 27e6f939: 38 rows of the bisect | 192517 | 3092 | 2612 | 2610 | 7190711 | 666.7 | 693.8 | eric-pc x64-windows |  |
| 2026-11-29 | 6429df3f | The spec tests of graphemeBreakProperty, isExtendedPictographic, findGraphemeEnd beside an author's BytePos, byteIndexToGraphemeIndex and String.isAscii, now served by maxon's converted grapheme.maxon, unicodeCategory.maxon and String.maxon members, pass on arm64 macOS and are recorded, with the try the fix now gives the program that adds two byte positions | 192678 | 1644 | 1441 | 1419 | 6862056 | 676.4 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 4763d9b2 | specs/ regenerated for the decode's widening: the corpus segmenter's test passes and is recorded | 192678 | 1657 | 1440 | 1428 | 6862056 | 673.0 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 5b420699 | specs/ regenerated for the native row: the megabyte stdin feed's test says native, passes natively and is recorded | 192679 | 1638 | 1421 | 1436 | 6862056 | 667.8 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 3f36bd93 | specs/ regenerated for the SharedSegment rows: fifteen tests carry the not-yet skip line | 192694 | 1665 | 1460 | 1435 | 6863336 | 666.4 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 3551ae76 | The page heap's search for a free run walks the bitmap a run of equal bits at a time with trailingZeros, not a page at a time: a build of self/ made 76,000 searches and 101 million page steps (87 million of them in the 61,000 that found nothing in an arena), now 13 million; the self-build is 3.6% faster | 192694 | 3022 | 2564 | 2535 | 7195767 | 667.1 | 694.9 | eric-pc x64-windows |  |
| 2026-11-29 | 52f6dfc5 | The corpus's block ifs that the single-line form says the same are written in it | 192979 | 2560 | 2314 | 2045 | 7215543 | 665.9 | 693.8 | desky x64-windows |  |
| 2026-11-29 | f00b5895 | specs/ regenerated for the fix that binds a passing try first: tls-handshake-codec's decode-errors-1 and -2 pass on arm64-macos | 193117 | 1426 | 1397 | 1390 | 6886248 | 672.5 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 3a0fc906 | The three tests of process-descendants that the orphans of the started children decide pass on arm64-macos too, so their rows are no longer scoped | 193117 | 1467 | 1404 | 1390 | 6887016 | 675.3 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | c4b5298e | README: E3167's exemption of the library covers all of its signatures, broader than maxon's, and why | 193249 | 1437 | 1383 | 1384 | 6893288 | 669.5 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 08d24c3b | A parallel loop's caller always takes its last helper's ready, so the ready never wakes the await after the loop | 193117 | 2169 | 1994 | 1943 | 7222583 | 668.8 | 698.5 | desky x64-windows |  |
| 2026-11-29 | bc3ad4bd | A constant of arithmetic over operands of agreeing integer aliases is of their alias where its value fits, as maxon folds it | 193357 | 2076 | 2116 | 2065 | 7233783 | 673.9 | 704.6 | desky x64-windows |  |
| 2026-11-29 | c3f076cf | specs/ regenerated for the two compiler fixes: 17 more handshake tests pass on arm64-macos | 193498 | 1447 | 1410 | 1382 | 6900712 | 677.0 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | b205238a | The runtime drops the entries the old seed's table forced it to keep: serviceUnplace, servicePostedNew, the four stop entries that delegated to shutdownCloses and the other Closes functions, and osWriteText and osWriteBinary | 193498 | 2003 | 1945 | 1929 | 7237943 | 684.6 | 713.7 | desky x64-windows |  |
| 2026-11-29 | 457c9d77 | A wait that took a completion reports it ready, so a cancel after the completion no longer waits for one that is not owed | 193498 | 2658 | 2573 | 2544 | 7238327 | 662.2 | 687.9 | eric-pc x64-windows |  |
| 2026-11-29 | 2cd8b340 | AES-GCM on the processor's instructions reaches maxon's speed at 16 KiB and two thirds of it at 64 bytes | 193498 | 1483 | 1381 | 1380 | 6900840 | 669.9 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 8ab6b7a2 | The pending marks of an event entry are bits of the word a process's entry keeps its pid in, so an entry is 128 bytes again | 193498 | 2645 | 2577 | 2552 | 7238327 | 667.4 | 695.9 | eric-pc x64-windows |  |
| 2026-11-29 | 8865fb15 | fix's String append after a then is named for both of its places, a match arm and a single-line if, with a test | 193533 | 2269 | 2090 | 2003 | 7239671 | 666.2 | 692.9 | desky x64-windows |  |
| 2026-11-29 | 5c4b7082 | fillWords's store size is named apart from a runtime test's vectorBytes | 193620 | 1412 | 1408 | 1281 | 6913960 | 677.1 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 5736939d | bench.ps1 runs every program of tests/bench: string-accumulation has the `//>` line of its result, and a program with none is named in an error where the script died on a null | 193649 | 2583 | 2561 | 2473 | 7246967 | 636.3 | 658.7 | eric-pc x64-windows |  |
| 2026-11-29 | c356ca37 | A case of an enum or a union may be named by a keyword, as in maxon: in the case list, before the end of its line, a raw value or a payload, and in an arm, before then, gives, or, panic or its bindings; 23 spec tests pass | 193772 | 2207 | 2097 | 2011 | 7257079 | 649.5 | 670.9 | desky x64-windows |  |
| 2026-11-29 | 7b5d9827 | The grace-period test holds its spinner's processor in the runtime's code, which the monitor never stops | 193772 | 2049 | 1980 | 1874 | 7257079 | 631.6 | 654.3 | desky x64-windows |  |
| 2026-11-29 | bbf97ac3 | bench/crypto: 64 MB through a TlsStream over loopback TCP, maxon against minimaxon, with its table in bench/README.md | 193702 | 1397 | 1404 | 1294 | 6921256 | 642.1 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 1ab238b6 | The event entry is 64 bytes on Linux and macOS and 128 on Windows, and is made a page at a time: an idle connection costs 64 bytes less of RSS on Linux | 193702 | 2605 | 2559 | 2459 | 7254071 | 640.5 | 661.3 | eric-pc x64-windows |  |
| 2026-11-29 | 27fa572c | The interpreter has the service table's ended record, and every entry given a handle checks its generation in one place | 193733 | 2110 | 2090 | 1965 | 7254391 | 640.8 | 665.8 | desky x64-windows |  |
| 2026-11-29 | 7ed8710f | The README's one Maxon example that the single-line form says the same is written in it | 182441 | 2259 | 2353 | 2124 | 7254391 | 639.9 | 662.4 | desky x64-windows | C2 +8.1%, ms per 1000 lines +14.8% |
| 2026-11-29 | b50ac001 | The two https run tests write their single-statement ifs on one line | 182450 | 1413 | 1398 | 1276 | 6922024 | 648.1 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 1b31a7ff | A service's completion steps its generation by an atomic exchange, so a watch registered as it completes is never lost | 182450 | 1995 | 1965 | 1926 | 7254775 | 633.3 | 656.3 | desky x64-windows |  |
| 2026-11-29 | d77b045c | specs/ regenerated for the two native rows of tls-stream | 182452 | 1418 | 1394 | 1292 | 6922152 | 644.4 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 9ba3dcca | specs/ regenerated: the arms of a match past a socket leave after it, and three tls-interop tests pass | 182513 | 1422 | 1405 | 1283 | 6927912 | 647.9 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 15418cee | specs/ regenerated for stream-reader's close-notify skip | 182514 | 1386 | 1409 | 1279 | 6928040 | 641.5 | — | joyces-macbook-pro.local arm64-macos |  |
| 2026-11-29 | 66dce71e | gate selftime records a cached rebuild of self/, and MAXON_COUNT_SLOWED_SENDS counts slowed sends | 182514 | 2069 | 2129 | 1940 | 7262775 | 631.6 | 662.2 | desky x64-windows |  | 1396 |
| 2026-11-29 | 30435573 | runtime/servicetable.maxon's one block if that landed since the rewrite is written in the single-line form | 171860 | 1989 | 2016 | 1877 | 7262775 | 639.0 | 663.5 | desky x64-windows | ms per 1000 lines +3.5% | 1368 |
| 2026-11-29 | 9abfcaad | bench/README.md: ChaCha20-Poly1305 and the TLS ChaCha20 loopback on the vectors, against the portable rounds and Go | 172240 | 1494 | 1403 | 1286 | 6944296 | 641.9 | — | joyces-macbook-pro.local arm64-macos | ms per 1000 lines +6.6% | 884 |
| 2026-11-29 | 15f1e21e | the stack's block ifs in the single-line form | 172029 | 2054 | 1976 | 1875 | 7270455 | 638.0 | 658.8 | desky x64-windows |  | 1419 |
| 2026-11-29 | 643a5ec5 | The compiler's executor runs on services instead of cowns and behaviours | 172313 | 1961 | 1955 | 1933 | 7289015 | 640.0 | 663.1 | desky x64-windows |  | 1402 |
| 2026-11-29 | 5b0b70bb | Switch lowering costs less: no fold after it, chains left as they are, a cheaper test for a function that may hold one | 173498 | 2667 | 2575 | 2436 | 7239927 | 651.7 | 676.2 | eric-pc x64-windows | ms per 1000 lines +6.8% | 1795 |
| 2026-11-29 | 8d3ef79c | A preempted or yielding green thread alone on its processor wakes no thread, and MAXON_COUNT_PREEMPTS counts what preemption does | 173498 | 2041 | 2063 | 1886 | 7241335 | 648.1 | 680.8 | desky x64-windows |  | 1347 |
| 2026-11-29 | 8de66981 | libscan: an unmarked type is a word still, and a primitive's static is its own name | 173522 | 1410 | 1444 | 1257 | 6945576 | 654.1 | — | joyces-macbook-pro.local arm64-macos | ms per 1000 lines +3.1% | 855 |
| 2026-11-29 | a1d1d6bf | The test runner and the fix runner run on services and parallel for, not cowns and when | 173643 | 2052 | 2132 | 1929 | 7252023 | 651.7 | 674.6 | desky x64-windows |  | 1385 |
| 2026-11-29 | 36206cef | libscan: no unmarked name is a word, and a program that names one is told it is hidden | 173698 | 1390 | 1399 | 1248 | 6956968 | 651.1 | — | joyces-macbook-pro.local arm64-macos |  | 849 |
| 2026-11-29 | c2f2c232 | An extension's typealias is not held to E3167, and a qualified name the resolve refused is no second E3011 | 173811 | 2230 | 2456 | 2008 | 7258295 | 652.6 | 675.2 | desky x64-windows | C2 +6.5%, ms per 1000 lines +5.8% | 1369 |
| 2026-11-29 | 2b703d6e | curves: P-256 verify's u1 G by the precomputed comb and u2 Q by a fixed window | 173869 | 1406 | 1418 | 1261 | 6962856 | 652.0 | — | joyces-macbook-pro.local arm64-macos |  | 861 |
| 2026-11-29 | c7b66675 | debug --symbolize takes an offset from the image's start (image=0x...), as macOS's sample prints one, and takes the place of the code off it from the sidecar; the gate holds the form to the bare offset on every target | 173889 | 1418 | 1410 | 1240 | 6963624 | 647.2 | — | joyces-macbook-pro.local arm64-macos |  | 855 |
| 2026-11-29 | cfb646a8 | A Windows connect is ConnectEx's, as Go's is, so no read of its outcome waits for Winsock | 173889 | 1972 | 2012 | 1866 | 7261175 | 649.5 | 673.7 | desky x64-windows |  | 1352 |
| 2026-11-29 | c7e6d7b5 | README: a local the optimizer takes out of memory has no debug location, and the optimizer's two known limits of the promotions | 174080 | 3007 | 2824 | 2632 | 7293303 | 646.8 | 670.2 | eric-pc x64-windows | C2 +6.5% | 1864 |
| 2026-11-29 | 0e800ef0 | An if of one simple statement is one line in the files landed since the last rewrite | 174127 | 2032 | 1993 | 1859 | 7298615 | 642.8 | 667.9 | desky x64-windows |  | 1345 |
| 2026-11-29 | e222f7c0 | The fuzzers stop writing cowns and behaviours; --concurrent gains a frozen table | 173833 | 1932 | 2036 | 1853 | 7286263 | 654.5 | 680.3 | desky x64-windows |  | 1374 |
| 2026-11-29 | d5e87165 | interp: a service's record lives until it has completed, not only until its last drop | 173853 | 2034 | 2131 | 1929 | 7286583 | 652.1 | 678.3 | desky x64-windows | C2 +3.4%, ms per 1000 lines +3.4% | 1417 |
| 2026-11-29 | 3ee9acd1 | The page heap counts its creation as its last release pass, so a process's first page free no longer makes an aged pass at once: from a clock word of zero it aged the run just freed, and a first HeapStats.scavenge() gave back pages free at no pass the program saw, slab-sharding.a-parked-span-still-reaches-the-scavenger's exit 2 on macos-arm64 CI (caught by the probe of cloud/scavenger-probe, run 46372777237) | 173853 | 1446 | 1458 | 1297 | 6983336 | 656.6 | — | joyces-macbook-pro.local arm64-macos | C2 +3.2%, ms per 1000 lines +3.0% | 888 |
| 2026-11-29 | ada9c6c3 | tests: a child's arguments are the library's StringArray, as Configuration.arguments is declared | 174065 | 2350 | 3957 | 1937 | 7297399 | 651.0 | 675.2 | desky x64-windows | C2 +3.8%, ms per 1000 lines +3.7% | 1403 |
| 2026-11-30 | 4ff603b8 | cown and when leave the language | 173196 | 2290 | 2259 | 1988 | 7254071 | 648.4 | 672.6 | desky x64-windows | C2 +6.5%, ms per 1000 lines +7.0% | 1347 |
| 2026-11-30 | acf132ec | driver: a compile that fails on names the library hides is done once more with their modules | 173291 | 1450 | 1501 | 1301 | 6957352 | 650.7 | — | joyces-macbook-pro.local arm64-macos | C2 +3.6%, ms per 1000 lines +3.7% | 865 |
| 2026-11-30 | 0f4e829e | A processor's first slice begins when the monitor first sees it, not at clock 0 | 173291 | 2759 | 2804 | 2569 | 7257655 | 642.6 | 669.3 | eric-pc x64-windows | C2 +3.9% | 1809 |
| 2026-11-30 | 19faf15e | The brand doors ask for no brand of a value of no generic instance, and their long ifs are blocks | 173321 | 2043 | 2049 | 1932 | 7256311 | 652.8 | 678.0 | desky x64-windows |  | 1320 |
| 2026-11-30 | 817c6dfc | tests: the nested-typealias run test states its output | 173571 | 2003 | 2081 | 1853 | 7270903 | 648.0 | 673.4 | desky x64-windows |  | 1316 |
| 2026-11-30 | 0dbe4a6c | The engine under services takes one service per behaviour | 173478 | 1977 | 2040 | 1853 | 7264503 | 653.2 | 677.3 | desky x64-windows |  | 1320 |
| 2026-11-30 | 4abd3c38 | tests: the SHA-256 one-shot test runs sha256HardwareOnce only where the processor has SHA | 173523 | 2775 | 2895 | 2559 | 7266295 | 644.4 | 665.7 | eric-pc x64-windows | C2 +3.5% | 1820 |
| 2026-11-30 | db4d9d13 | Names say service where only a service's record is left | 173522 | 1981 | 2055 | 1909 | 7266295 | 654.0 | 679.6 | desky x64-windows |  | 1335 |
| 2026-11-30 | 0b379929 | The runtime names the acquire for services and drops entries no compiler calls | 173522 | 1997 | 2008 | 1925 | 7266295 | 643.9 | 667.3 | desky x64-windows |  | 1347 |
| 2026-11-30 | f635c1c5 | --verify-ir holds a register stored to two slots to both: the placement check of spill code took one slot for each register, and the gate verifies every target's corpus | 173529 | 2770 | 2820 | 2607 | 7266167 | 650.5 | 674.6 | eric-pc x64-windows |  | 1828 |
| 2026-11-30 | 8e823c09 | gate: the spec tests that expect a compile error are held to the reach a user's program gets | 173565 | 2763 | 2754 | 2606 | 7266871 | 636.8 | 663.1 | eric-pc x64-windows |  | 1803 |
| 2026-11-30 | f4f2b7df | bench/crypto/crypto.maxon is maxon's source converted again: the P-256 signature rows are in both | 173714 | 1478 | 1485 | 1294 | 6973864 | 653.5 | — | joyces-macbook-pro.local arm64-macos |  | 869 |
| 2026-11-30 | 79231f3c | The behaviour record loses its count word and blocked flag, and the seed's entries go | 173705 | 1941 | 1970 | 1901 | 7273271 | 651.0 | 675.7 | desky x64-windows |  | 1322 |
| 2026-11-30 | 5d646cff | bench/README: the seal in place's rows | 173705 | 1333 | 1288 | 1301 | 6973608 | 654.8 | — | joyces-macbook-pro.local arm64-macos |  | 862 |
| 2026-11-30 | 1688758b | ChaCha20's rotations by 12 and 7 take the shifts of 32-bit lanes (__Raw.vectorShiftLanes32Left/Right), which the seeds renewed at 79231f3c know: a ChaCha20-Poly1305 seal of 16 KiB 847 -> 941 MB/s on arm64, the 64 MB loopback with ChaCha20 TLS 1.3 659 -> 727 MB/s and TLS 1.2 680 -> 744 MB/s (best of 3, alternated against main) | 173705 | 1305 | 1341 | 1301 | 6973608 | 647.5 | — | joyces-macbook-pro.local arm64-macos |  | 873 |
| 2026-11-30 | 3ffc2115 | check: a function's preconditions, stated with 'requires' lines at the start of its body | 174388 | 1902 | 1921 | 1902 | 7310007 | 647.1 | 672.3 | desky x64-windows |  | 1330 |
| 2026-11-30 | ac0d17cb | x509: the manual bundle test says whether every root parsed, so it passes on any host, and gives the count on standard error | 174398 | 1323 | 1291 | 1310 | 7008680 | 661.0 | — | joyces-macbook-pro.local arm64-macos |  | 892 |
| 2026-11-30 | 20b128ba | trust, stage 1: the imports, the scheduler's word and __Builtins.platformVerifyChain, answering trustCannotAsk | 174448 | 1340 | 1306 | 1302 | 7010984 | 655.3 | — | joyces-macbook-pro.local arm64-macos |  | 887 |
| 2026-11-30 | 23c1e22e | check: a 'requires' side moved by a named constant, and lines inherited through an extension's conformance | 174555 | 1926 | 1911 | 1922 | 7319927 | 652.4 | 674.7 | desky x64-windows |  | 1399 |
| 2026-11-30 | beca11d2 | tls: the system's trust on Linux by its roots on disk, kept once for the process as Go's lazy CertPool keeps them | 174665 | 1342 | 1328 | 1304 | 7020328 | 658.3 | — | joyces-macbook-pro.local arm64-macos |  | 889 |
| 2026-11-30 | 7e52b5d3 | specs/ regenerated: the two spec tests that read maxon's system roots as a list are skipped | 174667 | 1314 | 1323 | 1309 | 7020584 | 659.6 | — | joyces-macbook-pro.local arm64-macos |  | 892 |
| 2026-11-30 | bc8277c4 | The Mac lane stages every run its replay asks for, and each batchrun row runs in a directory of its own | 174689 | 2680 | 2625 | 2634 | 7324535 | 649.9 | 674.1 | eric-pc x64-windows |  | 1859 |
| 2026-11-30 | cbca83d2 | A big-endian read of a constant width is two compares and branches and one 32-bit swap | 175413 | 2616 | 2639 | 2627 | 7372663 | 656.5 | 681.4 | eric-pc x64-windows |  | 1880 |
| 2026-11-30 | d24f0304 | runtime: the process exits when main returns (E1) | 175485 | 1926 | 1970 | 1932 | 7378295 | 650.1 | 675.7 | desky x64-windows |  | 1362 |
| 2026-11-30 | 1246a4f6 | tls: the macOS platform's verification of the system's trust (stage 2, after the seed renewal) | 175485 | 1358 | 1345 | 1314 | 7072424 | 667.6 | — | joyces-macbook-pro.local arm64-macos |  | 891 |
| 2026-11-30 | 80b35bbe | A body that loops is copied at a call outside any loop where its constants make a dispatch of a function it calls in a loop | 175695 | 2721 | 2641 | 2693 | 7395703 | 649.5 | 673.1 | eric-pc x64-windows | C2 +3.3% | 1875 |
| 2026-11-30 | 3059e60d | A module named by its typealiases of instances alone is waited on by the aliases stage alone | 175921 | 2038 | 2229 | 1983 | 7408695 | 673.1 | 698.2 | desky x64-windows | C2 +3.2% | 1439 |
| 2026-11-30 | 86fe0332 | An assignment through a directory's name names nothing (E2004), and two closure failures of recorded differences are skipped | 175941 | 2053 | 2094 | 2032 | 7409911 | 662.6 | 690.1 | desky x64-windows | C2 +5.7%, ms per 1000 lines +4.9% | 1448 |
| 2026-11-30 | 06808efb | opt: carry pairs in either order, a plain sum as the word, chains lifted together (carries.maxon) | 176327 | 1658 | 1638 | 1614 | 7116840 | 660.5 | — | joyces-macbook-pro.local arm64-macos | C2 +23.3%, ms per 1000 lines +22.3% | 1001 |
| 2026-11-30 | a2cee304 | A declared clone in three spec tests is skipped for the recorded difference of maxon's Cloneable | 176335 | 2132 | 2099 | 1975 | 7425847 | 672.7 | 698.7 | desky x64-windows |  | 1472 |
| 2026-11-30 | 899ae8e3 | arm64: a carry instruction's word that is the constant 0 reads the zero register | 176338 | 1703 | 1684 | 1711 | 7117352 | 659.2 | — | joyces-macbook-pro.local arm64-macos | C2 +30.8%, ms per 1000 lines +29.6% | 1022 |
| 2026-11-30 | 0586727d | fmt: an interface's function with requires lines is set apart after another's lines too | 176353 | 2081 | 2011 | 1920 | 7426999 | 658.1 | 685.5 | desky x64-windows |  | 1395 |
| 2026-11-30 | 685d2486 | A fix that converts a value to the anonymous 64-bit range names it FullRangeInt | 176358 | 1953 | 2005 | 1994 | 7426743 | 657.5 | 682.0 | desky x64-windows |  | 1436 |
| 2026-11-30 | ed117630 | A function with no loop that a loop of its module calls copies the bodies it calls with a constant, where the copies leave nothing calling out below it | 176494 | 2630 | 2577 | 2549 | 7348279 | 657.9 | 680.3 | eric-pc x64-windows |  | 1841 |
| 2026-11-30 | b86095ae | opt: a copy of a module constant that is only lent and dropped is the constant (copies.maxon, datumLent) | 176577 | 1375 | 1340 | 1317 | 7124520 | 666.5 | — | joyces-macbook-pro.local arm64-macos |  | 884 |
| 2026-11-30 | 071b9c97 | A for over a let Set or List written from bare numbers binds the range the numbers span | 176632 | 1895 | 1945 | 1906 | 7353463 | 676.2 | 701.3 | desky x64-windows |  | 1345 |
| 2026-11-30 | 915d8a22 | A type parameter that several constraints of a where name has the bounds of each, as maxon's, and a call on its value passes over the static requirements of the name | 176636 | 2123 | 2149 | 1964 | 7353655 | 667.6 | 690.3 | desky x64-windows |  | 1378 |
| 2026-11-30 | a883f68b | specs regenerated for the refusal marks | 176700 | 1985 | 1984 | 1880 | 7355895 | 668.1 | 694.6 | desky x64-windows |  | 1332 |
| 2026-11-30 | ae46bf36 | A method with a refused parameter is not held to an interface's requirement: its own error is reported | 176717 | 1962 | 1946 | 1890 | 7356663 | 674.0 | 698.2 | desky x64-windows |  | 1319 |
| 2026-11-30 | 6e1a4761 | A payload-free enum's own hash or equals, in its body or an extension of its module, replaces the one it is given and is held to the requirement (E3130) | 176839 | 1893 | 1910 | 1867 | 7361591 | 667.1 | 691.8 | desky x64-windows |  | 1314 |
| 2026-11-30 | c5869d22 | opt: an index proven at most the length less a constant is below the length by that constant, so the second test of a read of an ordered word after the library's fit test is decided and its branches fold away | 177188 | 2589 | 2660 | 2563 | 7374071 | 668.4 | 692.8 | eric-pc x64-windows |  | 1851 |
| 2026-11-30 | 3f2f2c64 | An implements clause that names one of maxon's literal markers is refused for the raw memory surface, so the spec tests of a record that takes the array's surface by one are skipped with its reason | 177195 | 1874 | 1923 | 1893 | 7375159 | 674.4 | 699.7 | desky x64-windows |  | 1339 |
| 2026-11-30 | 52477816 | abigen: libSystem's poll is listed among macOS's imports, unused yet, so one renewal of the seed binds it | 177196 | 1349 | 1373 | 1325 | 7148392 | 676.3 | — | joyces-macbook-pro.local arm64-macos |  | 896 |
| 2026-11-30 | e0b57148 | opt: a loop of several chains of working words is repeated by the chains' length together, so SHA-512's rounds leave no move on the way back | 177226 | 2600 | 2633 | 2604 | 7376439 | 664.2 | 690.0 | eric-pc x64-windows |  | 1858 |
| 2026-11-30 | 186bd971 | The two curve25519 library tests lose the try on a factor that the bitwise spans now bound | 177280 | 1910 | 2110 | 1925 | 7378935 | 666.3 | 693.6 | desky x64-windows |  | 1353 |
| 2026-11-30 | a6d8ceb2 | arm64: the SHA-512 instructions as __Raw intrinsics of the runtime's vectors, unused until the seed is renewed: vectorSha512H, vectorSha512H2, vectorSha512Su0 and vectorSha512Su1 (sha512h, sha512h2 and sha512su1 reading their third vector in v0, sha512su0), refused by x64's back end; tests/runtime/vector-sha512.maxon compresses FIPS 180-4's "abc" on them as Go's arm64 routine schedules it | 177403 | 1330 | 1346 | 1329 | 7155688 | 675.0 | — | joyces-macbook-pro.local arm64-macos |  | 892 |
| 2026-11-30 | 80bb9c56 | specs regenerated | 177575 | 2023 | 2133 | 2020 | 7392695 | 679.5 | 703.3 | desky x64-windows | C2 +6.9%, ms per 1000 lines +6.5% | 1430 |
| 2026-11-30 | 86227861 | SHA-256 on an x64 processor without SHA-NI takes a vector message-schedule tier | 177575 | 2605 | 2618 | 2622 | 7392695 | 657.5 | 680.5 | eric-pc x64-windows |  | 1859 |
| 2026-11-30 | 169a4844 | vectors: __Raw.vectorAddLanes64, each 64-bit lane's wrapping sum (paddq on x64, add .2d on arm64), as vectorAddLanes32 is made; tests/runtime/vector-sha512.maxon checks it on every target and takes its SHA-512 block's lane adds from it | 177669 | 1354 | 1350 | 1326 | 7169640 | 673.7 | — | joyces-macbook-pro.local arm64-macos |  | 906 |
| 2026-11-30 | 3835179a | The SSE SHA-256 tier zeroes its schedule sums before it frees the scratch | 177669 | 2569 | 2623 | 2560 | 7397047 | 655.6 | 686.6 | eric-pc x64-windows |  | 1839 |
| 2026-11-30 | 20013d0d | macOS: a FIFO's read waits in a bounded poll, not a blocking read that can miss its writer's close | 177669 | 1349 | 1342 | 1338 | 7169640 | 676.6 | — | joyces-macbook-pro.local arm64-macos |  | 906 |
| 2026-11-30 | 342f2ac9 | The renewed seeds bound an 'and' by its non-negative operand, so the three masks of ir/spans and the arm64 immediate are plain casts again and table.masked is deleted | 177663 | 2217 | 2291 | 2025 | 7396215 | 674.5 | 699.0 | desky x64-windows | C2 +7.0%, ms per 1000 lines +6.6% | 1489 |
| 2026-11-30 | 061e7103 | sha2: SHA-512 and SHA-384 compress on arm64's SHA-512 instructions where the processor has them: runtime/sha512.maxon is Go's arm64 routine step for step (__Builtins.cpuHasSha512 and sha512Blocks), the probe reads macOS's hw.optional.arm.FEAT_SHA512 and Linux's HWCAP_SHA512, and x64 answers false; 1,778 MB/s at 16 KiB against 610 before and Go's 1,804 | 177735 | 1431 | 1420 | 1368 | 7171560 | 670.3 | — | joyces-macbook-pro.local arm64-macos | C2 +3.2% | 895 |
| 2026-11-30 | adad9a74 | Array.contains, containsSequence and equals leave their loop at the first element that decides the answer | 177737 | 2626 | 2649 | 2654 | 7399415 | 666.9 | 691.3 | eric-pc x64-windows | C2 +3.6%, ms per 1000 lines +3.2% | 1885 |
| 2026-11-30 | cf1550b4 | An interpolation with a specifier calls a type's own toString(format) with it, as maxon hands it to a FormattedStringable | 177827 | 2005 | 2004 | 1990 | 7402615 | 678.1 | 702.5 | desky x64-windows | C2 +3.4%, ms per 1000 lines +3.1% | 1373 |
| 2026-11-30 | 7db7a9c2 | arm64: two loads or stores are paired only where store-to-load forwarding keeps (arm64PairForwards) | 177986 | 1385 | 1356 | 1412 | 7211880 | 678.6 | — | joyces-macbook-pro.local arm64-macos | C2 +6.3%, ms per 1000 lines +6.0% | 919 |
| 2026-11-30 | 896ffe5a | ir: an append of a slice made for it alone is the slice's bounds checks and one span appended from its source: no array for the slice and one copy (appendSliceOf), for every element type | 178051 | 1350 | 1362 | 1371 | 7214184 | 682.5 | — | joyces-macbook-pro.local arm64-macos |  | 915 |
| 2026-11-30 | 14cd8c72 | A raw surface type named by a typealias outside the library tiers is refused there and kept (E3185), so each use of its surface is refused at its own door and a use of the alias is not refused again | 178045 | 2041 | 2021 | 1998 | 7410999 | 667.8 | 691.4 | desky x64-windows |  | 1346 |
| 2026-11-30 | e7adf39f | The range analysis and the ownership pass run on each sound body of a module with an error, and the verify's errors are reported past a failure | 178237 | 1930 | 1952 | 1902 | 7417335 | 670.5 | 695.7 | desky x64-windows |  | 1352 |
| 2026-11-30 | d0d31cbb | A call's arguments are each refused for a constant outside their parameter's range, past the first | 178253 | 1994 | 1994 | 1941 | 7417655 | 668.7 | 701.7 | desky x64-windows |  | 1385 |
| 2026-11-30 | 745c1d1d | A bare name that two other modules each keep unexported stays unknown (E3004), not hidden (E3008) | 178257 | 2005 | 2004 | 1945 | 7417719 | 670.4 | 694.5 | desky x64-windows |  | 1352 |
| 2026-11-30 | 74a6c343 | A type parameter one type is given is fixed where its parameters' types name it, in their order; only a join of aliases overrides that | 178304 | 2011 | 2021 | 1978 | 7419447 | 688.2 | 715.3 | desky x64-windows |  | 1392 |
| 2026-11-30 | 7298bd1d | arrays: an array made for a count, and a copy, whose elements take at most 232 bytes is one allocation, its buffer right after the box's words (rt.array.newWith, rt.bytes.newWith; boxWithBuffer in the copy routines); outgrown, the elements move to a heap buffer and the room stays unused, and a drop frees the buffer only when it is not the box's own. An array made empty stays a box alone. TLS 1.3 handshake 5,713 to 4,066 allocations; SHA-256 Digest 10 to 6 | 178410 | 1370 | 1375 | 1359 | 7236264 | 676.5 | — | joyces-macbook-pro.local arm64-macos |  | 922 |
| 2026-11-30 | 4c202059 | A type's method written as the function that backs an enum case is an undefined name (E2004), as maxon refuses it | 178416 | 2050 | 1976 | 1958 | 7426935 | 684.5 | 709.9 | desky x64-windows |  | 1391 |
| 2026-11-30 | 42ba539f | ownership: a lend ends at its last use. A let or a var bound to a borrowed result holds what it is lent from only until it is read for the last time: a change of the lender makes it stale (factLentChanged, on the moved-value facts), and E3186 is reported at the change only where the let is read again on some path, a later iteration among them; binding it again ends that. The change is refused at once where the let is still held: passed to the same call, captured or borrowed by a value that lives, lent to a coroutine, or held by the code around the change | 178644 | 1370 | 1363 | 1351 | 7246760 | 682.7 | — | joyces-macbook-pro.local arm64-macos |  | 918 |
| 2026-11-30 | cac9c6e6 | A static that a type written through its module lacks is a member miss of the type (E4006), as maxon refuses it | 178662 | 1960 | 1977 | 1920 | 7438903 | 676.4 | 704.6 | desky x64-windows |  | 1390 |
| 2026-11-30 | 6b316009 | Skip rows for four tests that need MachinePin or show a recorded difference | 178666 | 1986 | 2010 | 1940 | 7439223 | 678.9 | 705.5 | desky x64-windows |  | 1366 |
| 2026-11-30 | ec231ad5 | CPU levels: a VEX encoder, BMI2 forms at level avx2, the call rule as a compile error, xgetbv, frame buffers, the search of bytes | 179579 | 2576 | 2591 | 2548 | 7466487 | 666.9 | 690.5 | eric-pc x64-windows |  | 1865 |
| 2026-11-30 | 30acbf8e | CPU levels: the VEX twins of the xmm forms, the vexify pass, VEX copies, spills and saves and vzeroupper at level avx2 | 180135 | 2604 | 2598 | 2545 | 7483319 | 664.4 | 693.2 | eric-pc x64-windows |  | 1863 |
| 2026-11-30 | 6857bd3a | The bound fix writes Copyable in place of a Droppable the constraint names, as Copyable includes it | 180159 | 2148 | 2017 | 2008 | 7484983 | 680.4 | 704.5 | desky x64-windows | C2 +3.3% | 1411 |
| 2026-11-30 | 7b07cfaa | Array.swapRemove: remove in constant time, the last element moved into the gap | 180219 | 1362 | 1383 | 1393 | 7298088 | 690.4 | — | joyces-macbook-pro.local arm64-macos |  | 913 |
| 2026-11-30 | d6bbc3a9 | slots: Slots with T in stdlib/collections/slots, a fixed number of optional slots over a slot array at stable indexes: create and from, count, isEmpty (true past the last), put (Droppable, refusing a full slot), replace (Droppable), take, a lent get and drain into an owned array, each misuse a SlotError the caller handles; awaitAny over slots of promises by a built-in Awaitable bound that only promises meet, on the capability machinery, through a __SlotArray.awaitAny row on Array's intrinsic | 180232 | 1402 | 1379 | 1395 | 7298984 | 675.8 | — | joyces-macbook-pro.local arm64-macos |  | 920 |
| 2026-11-30 | 79d501ab | Copies of elements written as .clone() where code keeps one, ahead of get lending | 180232 | 2004 | 2079 | 2045 | 7487543 | 689.1 | 713.3 | desky x64-windows | C2 +4.5%, ms per 1000 lines +3.4% | 1396 |
| 2026-11-30 | a02d926b | The word read of a String and a ByteArray: Word64, Word32 and Word16, readWord64/32/16, byteSwapped; the tries it proves needless removed from self/, and the seeds renewed for it | 181201 | 2146 | 2117 | 1924 | 7503479 | 691.9 | 716.0 | desky x64-windows |  | 1357 |
| 2026-11-30 | c5ba4a7b | inline: a body or a leaf that keeps frame slots is copied where each slot is renewed on every pass, stored before any read on every path from its entry and, where it owns what it holds, moved out or dropped on every ret and throw, its address going only to the body's calls (opt/slotcopies.maxon); the copy's slots are appended to the caller's frame, one set per site. SHA-2's digest readout through sha2DigestOfWords is copied and its width dispatch folds: SHA-256 Digest 121 to 87 ns, SHA-512 187 to 150 ns with 7d82e9e0 | 181335 | 1375 | 1432 | 1380 | 7320104 | 683.9 | — | joyces-macbook-pro.local arm64-macos |  | 965 |
| 2026-11-30 | 8773157b | get, first, last and a cursor's peek lend the element; a scalar element read into a call is no place | 181362 | 1909 | 1998 | 1896 | 7507319 | 683.8 | 710.7 | desky x64-windows |  | 1360 |
| 2026-11-30 | e26f9f15 | A scalar element read into a call is told by its subscript node before its path is made | 181364 | 1950 | 1938 | 1946 | 7507447 | 681.9 | 707.9 | desky x64-windows |  | 1366 |
| 2026-11-30 | a614ddb1 | CPU levels: the 256-bit vector kind, its allocation, and the built-ins and forms of the SHA routines of AVX2 | 182828 | 2613 | 2699 | 2611 | 7577143 | 670.6 | 695.7 | eric-pc x64-windows |  | 1873 |
| 2026-11-30 | 5820aba1 | --timings reports the instance copies the link drops and their share of the code, and the README records the figure on self/ (Stage 0 of the generics plan: instances stay per module) | 182876 | 2041 | 2127 | 2085 | 7578679 | 689.6 | 713.9 | desky x64-windows | C2 +7.2%, ms per 1000 lines +6.3% | 1438 |
| 2026-11-30 | fc0a0f65 | A record literal written with a generic type's own bare name inside its own code is the instance over its own parameters, as Self is; outside that code it stays E2056 (Stage 1 of the generics plan) | 182880 | 2086 | 2202 | 2054 | 7578551 | 697.1 | 721.9 | desky x64-windows | C2 +5.6%, ms per 1000 lines +4.7% | 1410 |
| 2026-11-30 | 5d929354 | A generic type that grows through another base is E3184 at its field, before E4014; growth through a function-typed field has a finite layout (Stage 3 of the generics plan) | 182906 | 2023 | 2098 | 2009 | 7579383 | 686.5 | 711.9 | desky x64-windows | C2 +3.3% | 1464 |
| 2026-11-30 | fb252e40 | words: a ByteArray writes words, writeWord64/32/16(at, value:) over its bytes from at on and appendWord64/32/16(value) after the last, little-endian on every target as readWord reads, checked rows and proven twins on requiresRoom; rt.bytes.writeWord and rt.bytes.appendWord written in place by the backend for a constant width (one store, and for an append the capacity test), so the library's ordered append takes the same path; stdlib's ordered reads and appends of a constant 2, 4 or 8 bytes over whole words moved to the new doors | 183234 | 1389 | 1390 | 1364 | 7400232 | 693.4 | — | joyces-macbook-pro.local arm64-macos |  | 928 |
| 2026-11-30 | 5f0bbfa5 | A promise leaves an array only by a door that removes it: the run-time slot take and abort 118 are gone | 183174 | 1400 | 1423 | 1381 | 7397288 | 698.2 | — | joyces-macbook-pro.local arm64-macos |  | 935 |
| 2026-11-30 | a81cd808 | grammar: `parallel` alone begins a parallel loop, the `for` after it optional | 183178 | 1422 | 1420 | 1406 | 7397544 | 688.4 | — | joyces-macbook-pro.local arm64-macos |  | 941 |
| 2026-11-30 | a06a0821 | The probe sets level avx2's bit, and cpuHasSha256 stands beside cpuHasSha | 183207 | 2207 | 2239 | 2097 | 7589431 | 694.2 | 722.5 | desky x64-windows | C2 +4.4%, ms per 1000 lines +4.2% | 1478 |

## Self-build A/B and the run-time checks in the compiler

One row per measurement of `go run ./cmd/selfab --note <stage>` (README, "Tools"). A is a base revision and B the working
tree, each built as C1 by its own seed; the medians are of `<C1> build self` with `MINIMAXON_CACHE=off` (`--full`) run alternately on both, in
milliseconds. B/A is the ratio of the medians, and its range is over the pairs of runs, so the row of two identical
versions (the baseline) is the noise floor: a ratio inside it says nothing. Check is the share of the build that the
`bodies` and `verify` stages of `--timings` take, and bounds and empty-slot count the `bounds` operations and the calls of
`rt.panicEmptySlot` in the optimized IR (`--emit-ir`) of the compiler that B's C1 makes of `self/`.

| Date | Commit | Stage | Runs | A ms | B ms | B/A | B/A range | Check | Bounds | Empty slot |
|---|---|---|---:|---:|---:|---:|---|---:|---:|---:|
| 2026-11-24 | d1f764dd | P0 baseline: A = B, the noise floor | 11 | 1502 | 1495 | 0.995 | 0.943-1.051 | 18.5% | 11362 | 3802 |
| 2026-11-24 | 7a37ea8e+ | P3b proven get and set in counted loops | 11 | 1487 | 1493 | 1.003 | 0.977-1.061 | 17.9% | 11413 | 3829 |
| 2026-11-25 | 15f5a2ab+ | P5 drop in place, ranges timing (A = P4 tip) | 11 | 1368 | 1361 | 0.995 | 0.897-1.025 | 15.9% | 11402 | 3829 |
| 2026-11-25 | 15f5a2ab+ | P5 checkpoint, stage so far (A = 4c494e68, before P1) | 11 | 1481 | 1374 | 0.928 | 0.883-0.956 | 17.3% | 11402 | 3829 |
| 2026-11-25 | 213afb4d+ | P6: chains, bindings, offsets, tightened operands (A = 213afb4d) | 11 | 1369 | 1356 | 0.991 | 0.962-1.023 | 16.5% | 11418 | 3841 |
| 2026-11-25 | a47129a6+ | S4 array reads lose the empty-slot test (A = a47129a6) | 21 | 1341 | 1316 | 0.982 | 0.945-1.013 | 18.1% | 11578 | 60 |
| 2026-11-25 | 11745dbd+ | P7 loop effect scan, facts kept at loop tops (A = 11745dbd) | 21 | 1315 | 1323 | 1.006 | 0.960-1.034 | 17.4% | 11622 | 62 |
| 2026-11-25 | 0a3f9ade+ | P8 proven pop, first, last, remove; exact steps (A = 0a3f9ade) | 11 | 1422 | 1406 | 0.989 | 0.951-1.042 | 18.2% | 11723 | 62 |
| 2026-11-25 | cc149a94+ | P9 while invariants, midpoint, bridged relations (A = cc149a94) | 11 | 1351 | 1357 | 1.005 | 0.976-1.048 | 18.4% | 11744 | 62 |
| 2026-11-25 | 00dd7b08+ | P10 proven subscripts (A = 00dd7b08) | 11 | 1365 | 1358 | 0.995 | 0.957-1.037 | 18.1% | 10248 | 62 |
| 2026-11-25 | 00dd7b08+ | P10 measurement, stage so far (A = e9db0f07, the merge base with main) | 11 | 1413 | 1351 | 0.956 | 0.936-0.979 | 17.7% | 10248 | 62 |

At the P5 checkpoint the counts in the compiler's own IR were 11386 bounds and 3816 empty-slot at 4c494e68, 11400 and 3829
at the tip before P5, and 11402 and 3829 after it. The stage is under its limit (+2%) by a wide margin because the slot-array
commits of the same branch, which A lacks, make the build faster. The `ranges` line of `--timings` shows the range analysis at
about 4% of a `build self`, and is part of the `verify` stage.

At S4 the compiler's own IR keeps 60 empty-slot panics, every one a lent read of a value of the compiler's IntMap or
StringMap (`self/table/map.maxon`, a `__SlotArray`'s `lendSlot`), 45 in the maps' methods and 15 where they are inlined.
The bounds count rises by 153 because the functions that lost their tests are smaller and more of them are inlined, each
copy with its bounds. The compiler's `.text` falls from 5,500,151 to 5,385,463 bytes (-2.1%).

At P10 the range analysis judges the 11,858 subscripts of `self/` and proves 2,616 of them (22%); `stdlib/` has 55, 13
proven, and `runtime/` none. The bounds in the compiler's own IR fall from 11744 to 10248 (-12.7%), and its `.text` from
5,480,887 to 5,455,735 bytes (-25,152 bytes, -0.46%, about 17 bytes per removed check). From the merge base with main
(e9db0f07, 11321 bounds and 3779 empty-slot) to P10 the self-build is 4.4% faster.
