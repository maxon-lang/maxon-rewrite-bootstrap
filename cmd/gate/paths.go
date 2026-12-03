package main

import (
	"fmt"
	"slices"
	"strings"
)

// The sets of paths by which a landing chooses its tier and whether it times the build of self/ (landtier.go, selftime.go), as
// gate/check/focused.maxon's triggers choose the focused gate's steps.

// A trigger is a set of paths, the repository's from its root with slashes.
type trigger struct {
	matches func(path string) bool
	// exempt is the paths of the trigger that do not count after all, nil for a trigger without an exemption.
	exempt func(path string) bool
}

// except is the trigger without the paths, which do not count for the reason why.
func except(t trigger, why string, paths ...string) trigger {
	t.exempt = func(path string) bool { return slices.Contains(paths, path) }
	return t
}

// under is the paths below the directories, or the files of that name.
func under(names ...string) trigger {
	return trigger{matches: func(path string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.HasPrefix(path, n) })
	}}
}

// matching is the changed paths that the trigger holds.
func matching(changed []string, t trigger) []string {
	return slices.DeleteFunc(slices.Clone(changed), func(p string) bool { return !t.matches(p) || t.exempt != nil && t.exempt(p) })
}

// summarize names the first of the paths and counts the rest.
func summarize(paths []string) string {
	const shown = 3
	if len(paths) <= shown {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:shown], ", "), len(paths)-shown)
}
