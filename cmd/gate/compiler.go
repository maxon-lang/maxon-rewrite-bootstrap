package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"minimaxon/internal/hosts"
)

// Every command of the gate uses one compiler, bin/minimaxon: the gate builds it from the seed, build builds it through C1,
// and a regeneration builds it first when it is not of the sources as they are, so that nothing is ever made with a
// compiler of other code. compilerStamp, beside it, says how it was built and from what; a build that fails or whose
// sources changed while it ran leaves none, and a compiler without one is not current.
var compilerStamp = filepath.Join(binDirName, "minimaxon.stamp")

// compilerSources are what the compiler is built from: its own source, the runtime and the library that a build of it
// reads, and the seed.
func compilerSources(h host) []string {
	return []string{"self", "runtime", "stdlib", h.seed}
}

// A buildMethod is how bin/minimaxon is built, which its stamp records.
type buildMethod string

const (
	// bySeed is the seed building self/ once, the gate's compiler.
	bySeed buildMethod = "seed"
	// throughC1 is the seed building C1 and C1 building self/, so that the compiler carries today's code generator.
	throughC1 buildMethod = "c1"
)

func compilerStampOf(h host, method buildMethod) (string, error) {
	sources, err := pathsDigest(compilerSources(h), nil)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("built %s\nsources %s\ndefines %s", method, sources, strings.Join(versionDefines(), " ")), nil
}

// compilerBuiltBy is whether bin/minimaxon is there and was built from the sources as they are by one of the methods.
func compilerBuiltBy(h host, methods ...buildMethod) (bool, error) {
	if !isFile(h.compiler("minimaxon")) {
		return false, nil
	}
	for _, m := range methods {
		stamp, err := compilerStampOf(h, m)
		if err != nil {
			return false, err
		}
		if stampHolds(compilerStamp, stamp) {
			return true, nil
		}
	}
	return false, nil
}

// buildCompiler builds bin/minimaxon by the method and stamps it.
func buildCompiler(h host, method buildMethod) error {
	if err := os.MkdirAll(binDirName, 0o755); err != nil {
		return err
	}
	before, err := compilerStampOf(h, method)
	if err != nil {
		return err
	}
	os.Remove(compilerStamp)
	compiler := h.compiler("minimaxon")
	switch method {
	case bySeed:
		err = buildSelfWith(abs(h.seed), compiler)
	case throughC1:
		c1 := h.compiler("c1")
		if err = buildSelfWith(h.seed, c1); err == nil {
			err = buildSelfWith(c1, compiler)
		}
		if err == nil {
			// C1 has built the compiler and nothing reads it after that.
			removeStepOutputs(binDirName, c1)
		}
	default:
		panic(fmt.Sprintf("gate: no build method %q", method))
	}
	if err != nil {
		return err
	}
	// The sources are read again: a change while the build ran leaves the compiler with no stamp, so it is built again.
	after, err := compilerStampOf(h, method)
	if err != nil || after != before {
		return err
	}
	return os.WriteFile(compilerStamp, []byte(after), 0o644)
}

// build makes the day-to-day compiler through C1, unless bin/minimaxon is already that build of the sources as they are.
func build(h host) error {
	current, err := compilerBuiltBy(h, throughC1)
	if err != nil {
		return err
	}
	if current {
		fmt.Printf("build: %s is already built through C1 from the sources as they are\n", h.compiler("minimaxon"))
		return nil
	}
	return buildCompiler(h, throughC1)
}

// currentCompiler is bin/minimaxon made of the sources as they are, by either method, built from the seed first when it is
// missing or of other sources.
func currentCompiler(h host) (string, error) {
	compiler := h.compiler("minimaxon")
	current, err := compilerBuiltBy(h, bySeed, throughC1)
	if err != nil {
		return "", err
	}
	if !current {
		fmt.Printf("%s is missing or not built from %s as they are: building it from the seed\n", compiler, strings.Join(compilerSources(h), ", "))
		if err := buildCompiler(h, bySeed); err != nil {
			return "", err
		}
	}
	return abs(compiler), nil
}

// hashEnvFlag is given to every build of the compiler itself, the owner's ruling that the compiler is built with the flag,
// so that it honours MAXON_HASH_SEED and MAXON_HASH_TIER wherever it hashes through the runtime, as the programs the
// runners build do. A build without it reads neither variable (README, "Where it differs from Maxon").
const hashEnvFlag = "--hash-env"

// buildArgs are the arguments that have the compiler build with args to the executable at path.
func buildArgs(compiler, path string, args ...string) ([]string, error) {
	out, err := hosts.OutputArgs(compiler, path)
	if err != nil {
		return nil, err
	}
	return append(append([]string{"build"}, args...), out...), nil
}

// The constants of self/commandline that a build of the compiler stamps, as maxon-bin/maxon.maxproj stamps maxon's: the
// version (a tag `v<version>` of HEAD, or a branch `release/<version>`, and otherwise the source's default `dev`), the commit
// and the day it was committed.
const (
	versionDefineName    = "commandline.compilerVersion"
	commitDefineName     = "commandline.compilerCommit"
	commitDateDefineName = "commandline.compilerCommitDate"
	releaseTagPrefix     = "v"
	releaseBranchPrefix  = "release/"
)

// versionDefines are the --define flags of every build of the compiler. They are of HEAD alone, never of the time or the
// machine, so every compiler built of one commit says the same and C2 and C3 stay the same bytes. Where git cannot answer,
// as in a tree with no repository, a value keeps the source's default.
var versionDefines = sync.OnceValue(func() []string {
	git := func(args ...string) (string, bool) {
		out, err := output(nil, "", gitCommand, args...)
		return strings.TrimSpace(out), err == nil && strings.TrimSpace(out) != ""
	}
	var defines []string
	if version, ok := releaseVersion(git); ok {
		defines = append(defines, "--define="+versionDefineName+"="+version)
	}
	if commit, ok := git("rev-parse", "--short", "HEAD"); ok {
		defines = append(defines, "--define="+commitDefineName+"="+commit)
	}
	if date, ok := git("log", "-1", "--format=%cd", "--date=short"); ok {
		defines = append(defines, "--define="+commitDateDefineName+"="+date)
	}
	return defines
})

// releaseVersion is the version that HEAD is a release of: its tag `v<version>`, checked first because CI builds a tag on a
// detached HEAD, or its branch `release/<version>`.
func releaseVersion(git func(args ...string) (string, bool)) (string, bool) {
	if tag, ok := git("describe", "--exact-match", "--tags"); ok && strings.HasPrefix(tag, releaseTagPrefix) && len(tag) > len(releaseTagPrefix) {
		return strings.TrimPrefix(tag, releaseTagPrefix), true
	}
	if branch, ok := git("rev-parse", "--abbrev-ref", "HEAD"); ok && strings.HasPrefix(branch, releaseBranchPrefix) && len(branch) > len(releaseBranchPrefix) {
		return strings.TrimPrefix(branch, releaseBranchPrefix), true
	}
	return "", false
}

// selfBuildArgs are the arguments that have the compiler build self/ to the executable at path, with the flags every build of
// the compiler takes and then extra.
func selfBuildArgs(compiler, path string, extra ...string) ([]string, error) {
	args := append([]string{hashEnvFlag, "self"}, versionDefines()...)
	return buildArgs(compiler, path, append(args, extra...)...)
}

// buildSelfWith has the compiler build self/ to the executable at path.
func buildSelfWith(compiler, path string) error {
	args, err := selfBuildArgs(compiler, path)
	if err != nil {
		return err
	}
	return run(nil, compiler, args...)
}
