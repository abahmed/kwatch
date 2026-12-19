package kube

import (
	"regexp"
	"strings"
	"sync"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A CRD can declare printer columns (spec.versions[].
// additionalPrinterColumns), the fields "kubectl get" shows. Operators
// that keep their health in one status string almost always declare it
// as a column named Status, State, Phase or Health, so the column says
// where the health is without a per-tool entry (HealthField). A value
// that is one of failureWords reads as a Ready=False condition, like a
// HealthField does.

// stateColumnNames are the column names (lower-case) that carry an
// object's health. Ready is included for operators that print a status
// string under it; the usual "1/3" or True/False values are never a
// failure word, so they read as healthy.
var stateColumnNames = map[string]bool{
	"status": true, "state": true, "phase": true, "health": true,
	"ready": true,
}

// messageColumnNames are the sibling columns that carry the operator's
// own words for a failure, best first.
var messageColumnNames = []string{"message", "reason"}

// failureWords are the values that mean an object fails, compared
// without regard to case and only against the whole value:
//   - Failed, Failure, Error, Errored: the operator gave up.
//   - Invalid: the operator rejects the object's spec.
//   - Degraded: Argo CD, Argo Rollouts and Flux health use it for an
//     object that is not serving.
//   - Unhealthy: the operator's own health check fails.
//   - CrashLoopBackOff: the workload the object manages cannot start.
//   - red: Elasticsearch and OpenSearch health, a primary shard is
//     unassigned.
//   - HEALTH_ERR: Ceph health, the cluster has a failing component.
//
// Pending, Unknown, Warning, yellow, HEALTH_WARN and NotReady are left
// out: each is also what a healthy object says while it starts or while
// it serves with a spare lost.
var failureWords = []string{
	"Failed", "Failure", "Error", "Errored", "Degraded", "Invalid",
	"CrashLoopBackOff", "Unhealthy", "red", "HEALTH_ERR",
}

// maxStatusColumns bounds the columns kept per CRD.
const maxStatusColumns = 8

// statusColumn is a printer column read from a path under status.
type statusColumn struct {
	Name string
	// Path is the path under status.
	Path []string
}

// segmentPattern is one plain field name of a JSONPath. Filters,
// indexes, wildcards, recursion and quoting never match it.
var segmentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// statusPath reads the path under status of a simple ".status.a.b"
// JSONPath. Any other form is not read.
func statusPath(jsonPath string) ([]string, bool) {
	rest, ok := strings.CutPrefix(jsonPath, ".status.")
	if !ok {
		return nil, false
	}
	path := strings.Split(rest, ".")
	for _, segment := range path {
		if !segmentPattern.MatchString(segment) {
			return nil, false
		}
	}
	return path, true
}

// wantedColumn reports whether a column name is one that is read.
func wantedColumn(name string) bool {
	lower := strings.ToLower(name)
	if stateColumnNames[lower] {
		return true
	}
	for _, m := range messageColumnNames {
		if lower == m {
			return true
		}
	}
	return false
}

// crdColumns reads a CRD's group, Kubernetes kind and the readable
// columns of all its versions, in declared order without duplicates.
func crdColumns(
	u *unstructured.Unstructured,
) (group, kind string, cols []statusColumn) {
	group, _, _ = unstructured.NestedString(u.Object, "spec", "group")
	kind, _, _ = unstructured.NestedString(
		u.Object, "spec", "names", "kind")
	versions, _, _ := unstructured.NestedSlice(u.Object, "spec", "versions")
	seen := map[string]bool{}
	for _, v := range versions {
		vm, _ := v.(map[string]any)
		raw, _ := vm["additionalPrinterColumns"].([]any)
		for _, c := range raw {
			col, ok := readColumn(c)
			key := col.Name + "\x00" + strings.Join(col.Path, ".")
			if !ok || seen[key] || len(cols) >= maxStatusColumns {
				continue
			}
			seen[key] = true
			cols = append(cols, col)
		}
	}
	return group, kind, cols
}

// readColumn reads one printer column when it is a wanted name with a
// simple status path.
func readColumn(raw any) (statusColumn, bool) {
	m, _ := raw.(map[string]any)
	name, _ := m["name"].(string)
	jsonPath, _ := m["jsonPath"].(string)
	if !wantedColumn(name) {
		return statusColumn{}, false
	}
	path, ok := statusPath(jsonPath)
	return statusColumn{Name: name, Path: path}, ok
}

// columnFailure is the Ready=False condition of an object whose first
// failing state column holds a failure word. bad is false when no state
// column does, and for a column the object does not have.
func columnFailure(
	cols []statusColumn, u *unstructured.Unstructured,
) (c condition, bad bool) {
	for _, col := range cols {
		if !stateColumnNames[strings.ToLower(col.Name)] {
			continue
		}
		value := columnValue(col, u)
		if !isFailureWord(value) {
			continue
		}
		message := siblingMessage(cols, u)
		if message == "" {
			message = "status " + col.Name + " is " + value
		}
		return condition{Type: "Ready", Status: "False",
			Reason: value, Message: message}, true
	}
	return condition{}, false
}

func columnValue(col statusColumn, u *unstructured.Unstructured) string {
	path := append([]string{"status"}, col.Path...)
	value, _, _ := unstructured.NestedString(u.Object, path...)
	return value
}

func isFailureWord(value string) bool {
	for _, word := range failureWords {
		if strings.EqualFold(value, word) {
			return true
		}
	}
	return false
}

// siblingMessage is the value of the first declared Message or Reason
// column the object fills, Message first.
func siblingMessage(
	cols []statusColumn, u *unstructured.Unstructured,
) string {
	for _, name := range messageColumnNames {
		for _, col := range cols {
			if strings.ToLower(col.Name) != name {
				continue
			}
			if value := columnValue(col, u); value != "" {
				return value
			}
		}
	}
	return ""
}

// withColumnHealth adds the Ready=False the printer columns of the
// object's CRD imply. An object that says Ready itself, and a kind with
// an explicit HealthField, are never read through columns. A run that
// has ended (finishedAt, completionTime) keeps its final phase for ever
// and is not a live failure.
func (s UnstructuredSchema) withColumnHealth(
	u *unstructured.Unstructured, read []condition,
) []condition {
	if s.columns == nil || hasReady(read) ||
		hasHealthEntry(s.group, s.kind) {
		return read
	}
	if _, ended := finishedAt(u); ended {
		return read
	}
	if c, bad := columnFailure(s.columns(s.group, s.kind), u); bad {
		return append(read, c)
	}
	return read
}

func hasReady(read []condition) bool {
	for _, c := range read {
		if c.Type == "Ready" {
			return true
		}
	}
	return false
}

// hasHealthEntry reports whether a tool lists a HealthField for the
// kind; that entry is then the only status string read.
func hasHealthEntry(group string, kind inventory.Kind) bool {
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, h := range tool.Health {
			if h.Kind == kind {
				return true
			}
		}
	}
	return false
}

// columnIndex holds the readable printer columns of every CRD seen, by
// the group and kind the CRD defines. It is filled from the CRD watch.
type columnIndex struct {
	mu     sync.RWMutex
	byKind map[columnKey][]statusColumn
	byCRD  map[string]columnKey
}

type columnKey struct {
	group string
	kind  inventory.Kind
}

func newColumnIndex() *columnIndex {
	return &columnIndex{
		byKind: map[columnKey][]statusColumn{},
		byCRD:  map[string]columnKey{},
	}
}

// lookup is the columns of a kind; nil when its CRD declares none.
func (x *columnIndex) lookup(
	group string, kind inventory.Kind,
) []statusColumn {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.byKind[columnKey{GroupFor(group), kind}]
}

// set records the columns of a CRD, replacing what it declared before.
func (x *columnIndex) set(u *unstructured.Unstructured) {
	group, kind, cols := crdColumns(u)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.forgetLocked(u.GetName())
	if kind == "" || len(cols) == 0 {
		return
	}
	key := columnKey{GroupFor(group), KindFor(kind)}
	x.byKind[key] = cols
	x.byCRD[u.GetName()] = key
}

func (x *columnIndex) forget(name string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.forgetLocked(name)
}

func (x *columnIndex) forgetLocked(name string) {
	if key, ok := x.byCRD[name]; ok {
		delete(x.byKind, key)
		delete(x.byCRD, name)
	}
}

// handler keeps the index current from the CRD watch.
func (x *columnIndex) handler() cache.ResourceEventHandler {
	apply := func(obj any) {
		if u, ok := obj.(*unstructured.Unstructured); ok {
			x.set(u)
		}
	}
	return cache.ResourceEventHandlerFuncs{
		AddFunc:    apply,
		UpdateFunc: func(_, obj any) { apply(obj) },
		DeleteFunc: func(obj any) {
			if tomb, ok := obj.(cache.DeletedFinalStateUnknown); ok {
				obj = tomb.Obj
			}
			if u, ok := obj.(*unstructured.Unstructured); ok {
				x.forget(u.GetName())
			}
		},
	}
}

// crdTransform is statusTransform for CRDs, which also keeps the kind
// and the readable printer columns of every version, so the cache does
// not hold the CRD's schema.
func crdTransform(obj any) (any, error) {
	src, _ := obj.(*unstructured.Unstructured)
	var kind string
	var versions []any
	if src != nil {
		_, kind, _ = crdColumns(src)
		versions = readableVersions(src)
	}
	out, err := statusTransform(obj)
	u, ok := out.(*unstructured.Unstructured)
	if err != nil || !ok || len(versions) == 0 {
		return out, err
	}
	spec, _ := u.Object["spec"].(map[string]any)
	if spec == nil {
		spec = map[string]any{}
		u.Object["spec"] = spec
	}
	spec["names"] = map[string]any{"kind": kind}
	spec["versions"] = versions
	return u, nil
}

// readableVersions is spec.versions reduced to the readable columns.
func readableVersions(u *unstructured.Unstructured) []any {
	versions, _, _ := unstructured.NestedSlice(u.Object, "spec", "versions")
	var out []any
	for _, v := range versions {
		vm, _ := v.(map[string]any)
		raw, _ := vm["additionalPrinterColumns"].([]any)
		var kept []any
		for _, c := range raw {
			if _, ok := readColumn(c); ok {
				m, _ := c.(map[string]any)
				kept = append(kept, map[string]any{
					"name": m["name"], "jsonPath": m["jsonPath"]})
			}
		}
		if len(kept) > 0 {
			out = append(out, map[string]any{
				"additionalPrinterColumns": kept})
		}
	}
	return out
}
