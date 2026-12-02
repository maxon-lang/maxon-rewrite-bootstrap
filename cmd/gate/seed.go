package main

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"minimaxon/internal/hosts"
	"minimaxon/internal/specsource"
)

// renewSeeds renews the three seeds from self/, and refuses unless each reproduces itself. On x64 Windows the Windows seed
// builds C1, C1 builds C2 and C2 builds C3, which must be C2's bytes; C2 must pass the suites. C2 then builds the Linux
// compiler by cross-compilation, and that compiler is proven under WSL: it builds C1, which must be its own bytes, so that a
// compile does not depend on the host it runs on, C1 builds C2, and C2 builds C3, which must be C2's bytes. C2 builds the
// macOS compiler the same way, which the Mac proves the same way (proveMacSeed). Only then are the seeds replaced, C2 as the
// Windows seed and the cross-built compilers as the others, so the three always come from one commit of self/. The gate
// never builds a C3: this is the only place that checks that a compiler reproduces itself, so a compiler that does not is
// never committed. seed/README.md says when a renewal is needed.
//
// A staged renewal is the one for a change of a layout that the seed bakes into the code it makes and that the runtime
// shares with that code, such as a String's two words: the seed can compile neither the new runtime nor code that agrees
// with it. The seed then first builds C0, the new self/ against the runtime it was renewed with, which is HEAD's while the
// change is not committed (stageSeed), and C0, which makes code of the new layout, builds C1 in the seed's place.
//
// A renewal from a revision is the one for a change that makes the compiler prove more than the seed: today's self/ then
// holds no check that the new compiler finds needless, so the seed, which needs them, cannot build it. The seed first builds
// C0 of the self/ and runtime/ of the revision, which it compiles, and C0, which proves what the change proves, builds C1 of
// today's sources in the seed's place.
func renewSeeds(h host, opts seedOptions) error {
	if !h.windows() {
		return errors.New("seed: the seeds are renewed on x64 Windows with WSL and the Mac's share, which run and prove all three; another host cannot run the Windows seed")
	}
	src, staging := opts.c0Source()
	if opts.from != "" {
		commit, tree, err := fromRevision(opts.from)
		if err != nil {
			return err
		}
		fmt.Printf("seed: C0 is built of the self/ and runtime/ of %s (commit %s, tree %s)\n", opts.from, commit, tree)
		src.revision = commit
	}
	if err := os.MkdirAll(binDirName, 0o755); err != nil {
		return err
	}
	first := abs(h.seed)
	if staging {
		c0 := h.compiler("c0")
		if err := stageSeed(h, src, c0); err != nil {
			return err
		}
		first = abs(c0)
	}
	c1, c2, c3 := h.compiler("c1"), h.compiler("c2"), h.compiler("c3")
	if err := chain(first, c1, c2, c3, nil); err != nil {
		return err
	}
	if err := suites(h, c2, nil); err != nil {
		return fmt.Errorf("%v\nseed not renewed: C2 does not pass the suites", err)
	}
	if err := assertWsl(); err != nil {
		return err
	}
	linuxSeed := filepath.Join(binDirName, "seed-x64-linux")
	if err := stage("the Linux compiler", nil, abs(c2), "build", "self", "--target=x64-linux", "-o", linuxSeed); err != nil {
		return err
	}
	l1, l2, l3 := filepath.Join(binDirName, "c1-x64-linux"), filepath.Join(binDirName, "c2-x64-linux"), filepath.Join(binDirName, "c3-x64-linux")
	if err := chain(linuxSeed, l1, l2, l3, wslCommand); err != nil {
		return err
	}
	if same, err := sameBytes(linuxSeed, l1); err != nil || !same {
		return errors.Join(err, errors.New("seed not renewed: the Linux compiler that Windows built differs from the one it builds of itself on Linux, so a compile depends on its host"))
	}
	// Under the seed's own name, which a Mach-O executable is signed under.
	macSeed := filepath.Join(binDirName, "seed-arm64-macos", hosts.MacOSSeedName)
	if err := os.MkdirAll(filepath.Dir(macSeed), 0o755); err != nil {
		return err
	}
	if err := stage("the macOS compiler", cacheOffEnvironment(), abs(c2), "build", "self", "--target=arm64-macos", "-o", macSeed); err != nil {
		return err
	}
	if err := proveMacSeed(macSeed); err != nil {
		return err
	}
	if err := copyFile(c2, h.seed); err != nil {
		return err
	}
	if err := copyFile(linuxSeed, hosts.SeedPath("x64-linux")); err != nil {
		return err
	}
	if err := copyFile(macSeed, hosts.SeedPath("arm64-macos")); err != nil {
		return err
	}
	// Windows keeps no executable bit for git to commit, so the Linux and macOS seeds are marked executable in the index,
	// without which a clone of the commit cannot start them.
	for _, t := range []string{"x64-linux", "arm64-macos"} {
		if err := quiet(nil, "git", "update-index", "--chmod=+x", hosts.SeedPath(t)); err != nil {
			return fmt.Errorf("%w\nseeds copied, but %s is not marked executable in the index: run git update-index --chmod=+x %s", err, hosts.SeedPath(t), hosts.SeedPath(t))
		}
	}
	fmt.Printf("seeds renewed: %s from %s, %s from %s, %s from %s\n", h.seed, c2, hosts.SeedPath("x64-linux"), linuxSeed, hosts.SeedPath("arm64-macos"), macSeed)
	// The seeds are in seed/ now, and what built and proved them is read by nothing after this. A renewal that stops
	// leaves them to be looked at, and the next command removes them.
	removeStepOutputs(binDirName, h.compiler("c0"), c1, c2, c3, linuxSeed, l1, l2, l3, filepath.Dir(macSeed), seedStageDir)
	return nil
}

// seedStageDir is where a renewal puts together the seed, the runtime and the sources it builds C0 from.
var seedStageDir = filepath.Join(binDirName, "seed-stage")

const (
	// stagedFlag is `gate seed --staged`, the renewal for a change of a layout that the seed bakes in.
	stagedFlag = "--staged"
	// fromFlag is `gate seed --from=<rev>`, the renewal for a change that makes the compiler prove more than the seed.
	fromFlag = "--from="
	// stagedRuntimeRevision is the commit whose runtime the seed compiles in a staged renewal: the change of the layout is
	// renewed for before it is committed, so HEAD's runtime is the one the seed was renewed with.
	stagedRuntimeRevision = "HEAD"
	compilerTree          = "self"
	runtimeTree           = "runtime"
	libraryTree           = "stdlib"
)

// seedOptions are the options of `gate seed`. At most one of them is set.
type seedOptions struct {
	staged bool
	from   string
}

// parseSeedArgs reads the options of `gate seed`.
func parseSeedArgs(args []string) (seedOptions, error) {
	var opts seedOptions
	for _, a := range args {
		switch {
		case a == stagedFlag && !opts.staged:
			opts.staged = true
		case strings.HasPrefix(a, fromFlag) && opts.from == "":
			opts.from = strings.TrimPrefix(a, fromFlag)
			if opts.from == "" {
				return seedOptions{}, errors.New("seed: --from names the revision whose self/ and runtime/ the seed builds C0 of: --from=<rev>")
			}
		default:
			return seedOptions{}, fmt.Errorf("seed: %s is no option; the options are %s, for a change of a layout that the seed bakes in, and %s<rev>, for a change that makes the compiler prove more than the seed (seed/README.md)", a, stagedFlag, fromFlag)
		}
	}
	if opts.staged && opts.from != "" {
		return seedOptions{}, fmt.Errorf("seed: %s and %s are two renewals, each with a C0 of its own: name one", stagedFlag, fromFlag)
	}
	return opts, nil
}

// c0Source is what the seed builds C0 of: the trees extracted from a revision, and with them, when workingSelf is set, the
// working tree's self/.
type c0Source struct {
	revision    string
	trees       []string
	workingSelf bool
	// what names C0 in the step, and hint is said when the seed cannot build it.
	what, hint string
}

// c0Source is what the renewal builds C0 of, and whether it builds one: a plain renewal has the seed build C1 itself.
//
// Building self/ reads self/, runtime/ and the modules of stdlib/ that self/ names: a compiler compiles its own source, the
// self/ nearest its executable, with the standard library beside it, so the stdlib/ of the revision is staged with its
// runtime/, and a C0 is the compiler of exactly the trees staged.
func (o seedOptions) c0Source() (c0Source, bool) {
	switch {
	case o.staged:
		return c0Source{
			revision:    stagedRuntimeRevision,
			trees:       []string{runtimeTree, libraryTree},
			workingSelf: true,
			what:        "the new self/ against the runtime and library of " + stagedRuntimeRevision,
			hint:        "a staged renewal is run before the change of the layout is committed, so that the seed compiles the runtime of " + stagedRuntimeRevision,
		}, true
	case o.from != "":
		return c0Source{
			revision: o.from,
			trees:    []string{compilerTree, runtimeTree, libraryTree},
			what:     "the self/, runtime/ and stdlib/ of " + o.from,
			hint:     "the revision of --from is the last one whose self/, runtime/ and stdlib/ the seed compiles, before the change that makes the compiler prove more",
		}, true
	}
	return c0Source{}, false
}

// fromRevision is the commit and the tree of the revision of --from, which must be an ancestor of HEAD: a renewal goes from
// the sources the seed compiles to those that follow them, never from another line of work.
func fromRevision(rev string) (commit, tree string, err error) {
	out, err := output(nil, "", gitCommand, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	if err != nil {
		return "", "", fmt.Errorf("%sseed: --from=%s names no commit: %w", out, rev, err)
	}
	commit = strings.TrimSpace(out)
	out, err = output(nil, "", gitCommand, "merge-base", "--is-ancestor", commit, "HEAD")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", "", fmt.Errorf("seed: --from=%s (%s) is not an ancestor of HEAD; name the last commit of this branch whose self/ and runtime/ the seed compiles", rev, commit)
		}
		return "", "", fmt.Errorf("%s%w", out, err)
	}
	out, err = output(nil, "", gitCommand, "rev-parse", "--verify", commit+"^{tree}")
	if err != nil {
		return "", "", fmt.Errorf("%s%w", out, err)
	}
	return commit, strings.TrimSpace(out), nil
}

// stageSeed has the seed build c0 of src. A compiler finds the runtime and its own source by its executable's directory
// (README, "The runtime"), so the seed runs from bin/seed-stage, which holds a copy of it and the trees of src; each build is
// uncached, since the cache does not know which runtime a module was compiled against.
func stageSeed(h host, src c0Source, c0 string) error {
	dir := seedStageDir
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	for _, tree := range src.trees {
		if err := extractTree(src.revision, tree, dir); err != nil {
			return fmt.Errorf("seed not renewed: cannot stage the %s/ of %s: %w", tree, src.revision, err)
		}
	}
	if src.workingSelf {
		if err := robocopy(context.Background(), compilerTree, filepath.Join(dir, compilerTree), "/E"); err != nil {
			return fmt.Errorf("seed not renewed: cannot stage self: %w", err)
		}
	}
	seed := filepath.Join(dir, filepath.Base(h.seed))
	if err := copyFile(h.seed, seed); err != nil {
		return err
	}
	if err := stage(filepath.Base(c0)+", "+src.what, cacheOffEnvironment(), abs(seed), "build", abs(filepath.Join(dir, compilerTree)), "-o", c0); err != nil {
		return fmt.Errorf("%w\n%s", err, src.hint)
	}
	return nil
}

// extractTree writes the files under path at a revision of the repository below dir, at their paths in the repository.
func extractTree(revision, path, dir string) error {
	cmd := exec.Command(gitProgram(), "archive", "--format=tar", revision, path)
	var archive, errs bytes.Buffer
	cmd.Stdout = &archive
	cmd.Stderr = &errs
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s%w", errs.String(), err)
	}
	r := tar.NewReader(&archive)
	for {
		hdr, err := r.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(hdr.Name))
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			data, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			if err := os.WriteFile(target, data, 0o644); err != nil {
				return err
			}
		case tar.TypeXGlobalHeader:
		default:
			return fmt.Errorf("%s: an entry of type %q, which a tree of sources does not hold", hdr.Name, hdr.Typeflag)
		}
	}
}

// chain has seed build c1, c1 build c2 and c2 build C3, each uncached and C3 with its IR verified, through wrap when it is
// not nil, and refuses unless C2 and C3 are the same bytes. C3 is built in the directory c3 under C2's own file name, as an
// executable may hold its name: a Mach-O one is signed with it as its identifier, so two compilers of the same bytes but
// for that name could not be told apart from two that differ (sameDir).
func chain(seed, c1, c2, c3 string, wrap func(compiler string, args ...string) (string, []string)) error {
	if err := sameDir(c3); err != nil {
		return err
	}
	c3 = filepath.Join(c3, filepath.Base(c2))
	for _, s := range [][2]string{{seed, c1}, {c1, c2}, {c2, c3}} {
		name, args := s[0], []string{"build", "self", "-o", s[1]}
		if s[1] == c3 {
			args = append(args, "--verify-ir")
		}
		if wrap != nil {
			name, args = wrap(s[0], args...)
		}
		if err := stage(filepath.Base(s[1]), cacheOffEnvironment(), name, args...); err != nil {
			return err
		}
	}
	same, err := sameBytes(c2, c3)
	if err != nil {
		return err
	}
	if !same {
		return fmt.Errorf("seed not renewed: %s and %s differ, so the compiler does not reproduce itself", c2, c3)
	}
	return nil
}

// sameDir makes dir an empty directory for C3, removing what is there first: a file of that name, which a chain that built
// C3 under the name dir left, or a C3 of an earlier chain.
func sameDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

func stage(name string, env []string, compiler string, args ...string) error {
	if out, err := output(env, "", compiler, args...); err != nil {
		return fmt.Errorf("%s\nseed not renewed: %s failed: %w", out, name, err)
	}
	return nil
}

// wslCommand runs a Linux compiler of the repository under WSL, with its paths the repository's from the root, which WSL
// sees under /mnt. A WSL session started from Windows carries no TMPDIR, and the compiler then uses /tmp, the distribution's
// own directory of temporary files.
func wslCommand(compiler string, args ...string) (string, []string) {
	root := wslPath(abs("."))
	words := []string{"--cd", root, "--exec", "./" + filepath.ToSlash(compiler)}
	for _, a := range args {
		words = append(words, filepath.ToSlash(a))
	}
	return "wsl.exe", words
}

// regenerateSpecs regenerates specs/ from maxon's spec tests: the converter (convert/) converts their syntax, then the compiler's fix
// command applies the fix of each diagnostic that minimaxon's language differences raise (README, "Where it differs from
// Maxon"), on every target's branches of a test. The compiler is bin/minimaxon, built first when it is not of the sources
// as they are (currentCompiler). The run at the end runs every test (replayed when it can, specRun) and writes specs/passed.txt again: the
// new passes are added, a listed test that the conversion now skips is dropped (the line "DROPPED"), and a listed test that
// fails stays, so the gate goes on failing until it is fixed.
func regenerateSpecs(h host, maxonSpecs string, advance bool) error {
	out, replayed, err := regeneratedSpecs(h, maxonSpecs, advance)
	fmt.Print(out)
	if replayed != "" {
		fmt.Println(replayed)
	}
	if err != nil {
		return err
	}
	scoped, err := listedScopedCount()
	if err == nil {
		fmt.Println("specs/passed.txt: " + scoped)
	}
	return err
}

// regeneratedSpecs is regenerateSpecs, giving what the runner wrote and the line that says it replayed instead of printing them.
func regeneratedSpecs(h host, maxonSpecs string, advance bool) (string, string, error) {
	pinHashSeed()
	compiler, err := currentCompiler(h)
	if err != nil {
		return "", "", err
	}
	if err := convertSpecsIfStale(compiler, maxonSpecs, advance); err != nil {
		return "", "", err
	}
	out, replayed, err := specRun(compiler, true, "--record-passed")
	if err != nil {
		return out, replayed, err
	}
	return out, replayed, recordScopedRowsOnLinux(h, compiler)
}

// recordSpecs writes specs/passed.txt again from a run of every spec test as specs/ are, with no conversion (`gate specs
// --record`): the run of the regeneration, under the same pins of the hash's seed and tier (pinHashSeed) and with the
// interpreter, so that what it records is what the gate's spec step requires. A run of `minimaxon spec-test specs --record-passed`
// by hand has none of the pins, and records what passes under the processor's own hash tier.
func recordSpecs(h host) error {
	pinHashSeed()
	compiler, err := currentCompiler(h)
	if err != nil {
		return err
	}
	out, replayed, err := specRun(compiler, true, "--record-passed")
	if replayed != "" {
		fmt.Println(replayed)
	}
	if err != nil {
		fmt.Print(out)
		return err
	}
	if err := recordScopedRowsOnLinux(h, compiler); err != nil {
		return err
	}
	counts := specCounts.FindString(out)
	scoped, err := listedScopedCount()
	if err != nil {
		return err
	}
	fmt.Printf("specs: %s; %d added to and %d dropped from specs/passed.txt; %s\n", counts, len(specNew.FindAllString(out, -1)), len(specDropped.FindAllString(out, -1)), scoped)
	return nil
}

// recordFlag is `gate specs --record`, recordSpecs.
const recordFlag = "--record"

// recordCommand is the command that records the spec tests that pass, which the spec step's hint names.
const recordCommand = "go run ./cmd/gate specs " + recordFlag

// convertSpecsIfStale converts maxon's spec tests and fixes them with the compiler (convertSpecs).
//
// The conversion and the fix are skipped when what they read and what they wrote are as they were when they last ended:
// maxon's spec files, the converter's source, and the compiler that formats and fixes with the runtime and the library it
// finds beside itself and the skip table, and the specs they wrote, which anything may have edited since. Whatever differs,
// or if the last conversion did not end, they run, and the stamp is written last.
func convertSpecsIfStale(compiler, maxonSpecs string, advance bool) error {
	conversionStamp := filepath.Join(binDirName, "specs-conversion.stamp")
	inputs := []string{maxonSpecs, converterSource, compiler, "runtime", "stdlib", filepath.Join("self", "driver", "skips.tsv")}
	stampOf := func() (string, string, error) {
		read, err := pathsDigest(inputs, nil)
		if err != nil {
			return "", "", err
		}
		written, err := pathsDigest([]string{"specs"}, []string{abs(filepath.Join("specs", "passed.txt"))})
		if err != nil {
			return "", "", err
		}
		return read, "inputs " + read + "\nspecs " + written, nil
	}
	read, stamp, err := stampOf()
	if err != nil {
		return err
	}
	if stampHolds(conversionStamp, stamp) {
		fmt.Printf("specs: conversion and fix skipped, the inputs and the specs are those of the last ones (stamp %s)\n", stampID(stamp))
		return nil
	}
	os.Remove(conversionStamp)
	if err := convertSpecs(compiler, maxonSpecs, advance); err != nil {
		return err
	}
	// The inputs are read again: a change while the conversion ran leaves it with no stamp.
	readAfter, after, err := stampOf()
	if err != nil {
		return err
	}
	if readAfter == read {
		return os.WriteFile(conversionStamp, []byte(after), 0o644)
	}
	return nil
}

const (
	specsDir = "specs"
	// specsPassedFile is the list of the tests that pass, which a run that records writes again.
	specsPassedFile = "passed.txt"
	specsReadmeFile = "README.md"
	specFileSuffix  = ".md"
)

// convertedSpec tells whether a file of specs/, by its name, is one that the conversion writes and deletes: every spec file
// but the README that describes the directory.
func convertedSpec(name string) bool {
	return strings.HasSuffix(name, specFileSuffix) && !strings.EqualFold(name, specsReadmeFile)
}

// convertSpecs writes specs/ again: maxon's spec files converted, then fixed. A source of other content than specs/SOURCE
// pins is refused before anything is deleted, unless advance moves the pin (internal/specsource).
func convertSpecs(compiler, maxonSpecs string, advance bool) error {
	if _, err := specsource.Check(maxonSpecs, "specs", advance); err != nil {
		return err
	}
	// The conversion lays out what it writes with the same compiler, whatever the environment names.
	env := []string{converterCompilerVariable + "=" + compiler}
	old, err := filepath.Glob(filepath.Join("specs", "*.md"))
	if err != nil {
		return err
	}
	for _, f := range old {
		if convertedSpec(filepath.Base(f)) {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	key, err := layoutKey()
	if err != nil {
		return err
	}
	defer removeStepOutputs(binDirName, layoutScratchDir)
	converter, err := converterProgram(compiler)
	if err != nil {
		return err
	}
	args := []string{"--specs", "--out=specs", "--layout-cache=" + abs(layoutCachePath), "--layout-key=" + key, "--layout-dir=" + abs(layoutScratchDir)}
	if advance {
		args = append(args, specsource.AdvanceFlag)
	}
	if err := run(env, converter, append(args, maxonSpecs)...); err != nil {
		return err
	}
	return fixSpecs(env, compiler, "specs")
}
