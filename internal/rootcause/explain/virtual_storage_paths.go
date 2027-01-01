package explain

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// watchLimitPattern is a file watch the kernel refused because the
// node's inotify limits are used up, in lower-case text. Linux answers
// ENOSPC, "no space left on device", for a watch: Go prints "watch
// /etc/app: no space left on device", Node.js "ENOSPC: System limit for
// number of file watchers reached". No disk is full. Between the watch and
// the error only the watched path may stand: effect texts join their lines
// with spaces, and "watching /etc/app write /data/x: no space left on
// device" is a full disk.
var watchLimitPattern = regexp.MustCompile(
	`enospc: system limit for number of file watchers reached|` +
		`(?:inotify\w*|fsnotify\w*|\bwatch(?:ers?|es|ing)?\b)` +
		`(?: (?:on|for|of|to|the|file|files|dir|directory|folder|path|` +
		`error|failed|limit|reached)\b)*` +
		`(?:\([^)\n]{0,120}\)| ?["'(]?[\w.@+-]*/[^\s:"')]*["')]?)?` +
		`[\s:=]*(?:no space left on device|enospc)`)

// withoutWatchLimits is lower-case text with its refused file watches
// blanked, so that what is left says whether a disk is full.
func withoutWatchLimits(lower string) string {
	return watchLimitPattern.ReplaceAllString(lower, " ")
}

// pathReach is how far from an error the file it names may be: right
// before it (Go, C) or right after it (Python, Node.js).
const pathReach = 80

// errorPaths are the absolute paths within pathReach of each match of
// pattern in lower-case text: the files the errors are about. A path
// relative to the program's directory ("pg_wal/xlogtemp") says nothing
// of where it is.
func errorPaths(pattern *regexp.Regexp, lower string) []string {
	var out []string
	for _, loc := range pattern.FindAllStringIndex(lower, -1) {
		from := max(loc[0]-pathReach, 0)
		for from > 0 && pathByte(lower[from-1]) {
			from--
		}
		to := min(loc[1]+pathReach, len(lower))
		for to < len(lower) && pathByte(lower[to]) {
			to++
		}
		window := lower[from:to]
		for _, at := range filePath.FindAllStringIndex(window, -1) {
			if at[0] == 0 || !pathByte(window[at[0]-1]) {
				out = append(out, window[at[0]:at[1]])
			}
		}
	}
	return out
}

func pathByte(b byte) bool {
	return b == '/' || b == '.' || b == '_' || b == '-' || b == '@' ||
		b == '+' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9'
}

// diskFullPaths are the files the full-disk errors of lower-case text
// are about, refused file watches left out.
func diskFullPaths(lower string) []string {
	return errorPaths(signalPatterns[SignalDiskFull],
		withoutWatchLimits(lower))
}

// errorOnClaim reports whether an error of the effect, about paths, is
// about the claim. Where kwatch knows where the effect's containers keep
// data on claims, a path must be under one of them; then the text must
// name the claim or its volume, or the claim must be the only one the
// pod mounts.
func (v *view) errorOnClaim(
	claim, effect inventory.EntityID, lower string, paths []string,
) bool {
	if roots, known := v.dataMountRoots(effect); known && len(paths) > 0 &&
		!anyUnder(paths, roots) {
		return false
	}
	if v.namesClaim(claim, lower) {
		return true
	}
	pod, ok := v.unitOf(effect)
	return ok && len(v.s.Model.Related(pod, inventory.Mounts,
		inventory.Outgoing)) == 1
}

// dataMountRoots are where the effect keeps data on claims: its own
// mounts for a container, those of every container for a pod. known is
// false when no container of the pod records any (kube.AttrDataMounts):
// kwatch then cannot tell where its claims are.
func (v *view) dataMountRoots(
	effect inventory.EntityID,
) (roots []string, known bool) {
	pod, ok := v.unitOf(effect)
	if !ok {
		return nil, false
	}
	for _, id := range v.s.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		e, ok := v.s.Model.Entity(id)
		if !ok {
			continue
		}
		mounts, has := e.Attribute(kube.AttrDataMounts)
		if !has {
			continue
		}
		known = true
		if effect.Kind == kube.KindContainer && id != effect {
			continue
		}
		roots = append(roots, strings.Split(mounts.Value.AsText(), ",")...)
	}
	return roots, known
}

// anyUnder reports a path that is one of roots or below one.
func anyUnder(paths, roots []string) bool {
	for _, path := range paths {
		for _, root := range roots {
			root = strings.TrimSuffix(strings.ToLower(root), "/")
			if root != "" && (path == root ||
				strings.HasPrefix(path, root+"/")) {
				return true
			}
		}
	}
	return false
}
