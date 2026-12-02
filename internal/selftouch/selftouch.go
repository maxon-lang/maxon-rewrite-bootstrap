// Package selftouch times a rebuild of self/ with a warm build cache after one module's source is touched, which is what a
// change of one module costs a developer: `cmd/selfab` compares two versions of the compiler by it, and `gate selftime` records
// it in each row of docs/self-compile-times.md. The rebuild runs in a copy of the checkout, so the checkout is never touched.
package selftouch

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"minimaxon/internal/hosts"
)

const (
	// CacheVariable names the compiler's environment variable that gives the directory of its build cache.
	CacheVariable = "MINIMAXON_CACHE"

	// scratchName is the prefix of the temporary directory that holds the copy.
	scratchName = "selftouch-"

	generatedSuffix = "_gen.maxon"
	sourceSuffix    = ".maxon"
	outputName      = "selftouch-out"
)

// treeDirectories are the directories of a checkout that a compiler built into its bin/ needs to build self/: its own source,
// and the runtime and library that it finds by walking up from its executable.
var treeDirectories = []string{"self", "runtime", "stdlib"}

// Copy is a checkout's copy, with a compiler in its bin/ and a build cache of its own, in which the source of the modules it
// was made for is touched and the rebuild timed.
type Copy struct {
	dir      string
	compiler string
	env      []string
	log      io.Writer
	// files, originals and touches are, for each module, the file that is touched, its text before any touch and how often it
	// was touched.
	files     []string
	originals []string
	touches   []int
}

// New copies the tree's self/, runtime/ and stdlib/ and the compiler into a temporary directory, for touches of the modules
// (directories of self/). The compiler's output goes to log. The cache is empty until the first Build.
func New(tree, compiler string, modules []string, log io.Writer) (*Copy, error) {
	dir, err := os.MkdirTemp("", scratchName)
	if err != nil {
		return nil, err
	}
	c := &Copy{dir: dir, env: []string{CacheVariable + "=" + filepath.Join(dir, "cache")}, log: log}
	if err := c.copyTree(tree, compiler); err != nil {
		c.Remove()
		return nil, err
	}
	for _, module := range modules {
		file, err := touchedFile(filepath.Join(dir, "self", module))
		if err != nil {
			c.Remove()
			return nil, err
		}
		text, err := os.ReadFile(file)
		if err != nil {
			c.Remove()
			return nil, err
		}
		c.files = append(c.files, file)
		c.originals = append(c.originals, string(text))
		c.touches = append(c.touches, 0)
	}
	return c, nil
}

// Remove deletes the copy.
func (c *Copy) Remove() { os.RemoveAll(c.dir) }

func (c *Copy) copyTree(tree, compiler string) error {
	for _, name := range treeDirectories {
		if err := os.CopyFS(filepath.Join(c.dir, name), os.DirFS(filepath.Join(tree, name))); err != nil {
			return err
		}
	}
	c.compiler = filepath.Join(c.dir, "bin", filepath.Base(compiler))
	if err := os.MkdirAll(filepath.Dir(c.compiler), 0o755); err != nil {
		return err
	}
	text, err := os.ReadFile(compiler)
	if err != nil {
		return err
	}
	return os.WriteFile(c.compiler, text, 0o755)
}

// Build builds self/ of the copy with its cache, which the first build fills, and gives the wall time of the build.
func (c *Copy) Build() (time.Duration, error) {
	output := filepath.Join(c.dir, "bin", outputName+filepath.Ext(c.compiler))
	out, err := hosts.OutputArgs(c.compiler, output)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(c.compiler, append([]string{"build", "self"}, out...)...)
	cmd.Dir = c.dir
	cmd.Env = append(os.Environ(), c.env...)
	cmd.Stdout, cmd.Stderr = c.log, c.log
	start := time.Now()
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("%s build self: %w", c.compiler, err)
	}
	return time.Since(start), nil
}

// Touch is the wall time of the rebuild after the file of the module of index m is written as its original and one comment
// line that no earlier touch wrote, so that of all the modules only this one's source differs from what the last build
// compiled.
func (c *Copy) Touch(m int) (time.Duration, error) {
	c.touches[m]++
	text := fmt.Sprintf("%s\n// selftouch %d\n", c.originals[m], c.touches[m])
	if err := os.WriteFile(c.files[m], []byte(text), 0o644); err != nil {
		return 0, err
	}
	return c.Build()
}

// touchedFile is the first source file of the module's directory by name that no generator writes.
func touchedFile(moduleDir string) (string, error) {
	entries, err := os.ReadDir(moduleDir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, sourceSuffix) && !strings.HasSuffix(name, generatedSuffix) {
			return filepath.Join(moduleDir, name), nil
		}
	}
	return "", fmt.Errorf("%s has no source file that is not generated", moduleDir)
}
