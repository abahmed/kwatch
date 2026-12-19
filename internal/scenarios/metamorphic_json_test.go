package scenarios

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// The renaming and shifting relations rewrite a log as JSON, so every
// entity, text and time in it is reached without knowing which
// observation kind holds it.

// jsonRewrite walks a decoded JSON value. entity runs on every entity
// identifier (an object of kind and name, with optional group and
// namespace); text runs on every other string.
type jsonRewrite struct {
	entity func(map[string]any)
	text   func(string) string
	// header applies the rewrite to the header line too.
	header bool
}

func (w jsonRewrite) walk(v any) any {
	switch x := v.(type) {
	case map[string]any:
		if isEntityJSON(x) {
			if w.entity != nil {
				w.entity(x)
			}
			return x
		}
		for key, value := range x {
			x[key] = w.walk(value)
		}
		return x
	case []any:
		for i, value := range x {
			x[i] = w.walk(value)
		}
		return x
	case string:
		if w.text != nil {
			return w.text(x)
		}
	}
	return v
}

// isEntityJSON recognizes an entity identifier: strings under only the
// keys group, kind, namespace and name, with kind and name present.
func isEntityJSON(m map[string]any) bool {
	for key, value := range m {
		if _, ok := value.(string); !ok {
			return false
		}
		switch key {
		case "group", "kind", "namespace", "name":
		default:
			return false
		}
	}
	_, hasKind := m["kind"]
	_, hasName := m["name"]
	return hasKind && hasName
}

// rewriteLog encodes log, rewrites every line after the header and
// decodes it again.
func rewriteLog(log replay.Log, w jsonRewrite) (replay.Log, error) {
	var buf bytes.Buffer
	if err := replay.Write(&buf, log); err != nil {
		return replay.Log{}, err
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var out bytes.Buffer
	for i, line := range lines {
		var value any
		dec := json.NewDecoder(strings.NewReader(line))
		dec.UseNumber()
		if err := dec.Decode(&value); err != nil {
			return replay.Log{}, err
		}
		step := w
		if i == 0 && !w.header {
			step = jsonRewrite{}
		}
		data, err := json.Marshal(step.walk(value))
		if err != nil {
			return replay.Log{}, err
		}
		out.Write(data)
		out.WriteByte('\n')
	}
	return replay.Read(&out)
}

func metaParseTime(s string) (time.Time, bool) {
	if len(s) < 20 || s[4] != '-' || s[10] != 'T' {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// shiftLog moves every time in log by d.
func shiftLog(log replay.Log, d time.Duration) (replay.Log, error) {
	move := func(s string) string {
		t, ok := metaParseTime(s)
		if !ok {
			return s
		}
		return t.Add(d).UTC().Format(time.RFC3339Nano)
	}
	return rewriteLog(log, jsonRewrite{header: true, text: move})
}

// metaPrefix is put in front of every renamed namespace and name. A
// common prefix keeps the order of the names among themselves.
const metaPrefix = "mr-"

// metaReserved are the namespaces kwatch treats specially; the renaming
// leaves them alone.
var metaReserved = map[string]bool{
	"kube-system": true, "kube-public": true, "kube-node-lease": true,
	"default": true, "kwatch": true,
}

// metaWellKnown are object names kwatch knows: the root CA ConfigMap
// every namespace holds, the default ServiceAccount. The renaming keeps
// them.
var metaWellKnown = map[string]bool{
	"kube-root-ca.crt": true, "default": true, "kubernetes": true,
}

var metaWord = regexp.MustCompile(`[A-Za-z0-9_-]+`)

// metaNames are the names the renaming changes.
type metaNames struct {
	namespaces map[string]bool
	table      map[string]string
	inverse    map[string]string
}

// collectNames finds the namespaces of log, outside the reserved ones,
// and the names of the entities in them. A word that also names an
// entity kept as it is (a cluster-scoped object, or one in a reserved
// namespace, such as the root CA ConfigMap every namespace holds) is
// left alone: renaming it in text would point at another object.
func collectNames(log replay.Log) (*metaNames, error) {
	n := &metaNames{namespaces: map[string]bool{}}
	moved, kept := map[string]bool{}, map[string]bool{}
	pass := jsonRewrite{entity: func(e map[string]any) {
		ns, _ := e["namespace"].(string)
		name := fmt.Sprint(e["name"])
		if ns != "" && !metaReserved[ns] {
			n.namespaces[ns] = true
			moved[name] = true
			return
		}
		kept[name] = true
	}}
	if _, err := rewriteLog(log, pass); err != nil {
		return nil, err
	}
	for ns := range n.namespaces {
		moved[ns] = true
	}
	n.table, n.inverse = map[string]string{}, map[string]string{}
	for name := range moved {
		if (!kept[name] && !metaWellKnown[name]) || n.namespaces[name] {
			n.table[name] = metaPrefix + name
			n.inverse[metaPrefix+name] = name
		}
	}
	return n, nil
}

func (n *metaNames) renameEntity(e map[string]any) {
	ns, _ := e["namespace"].(string)
	name, _ := e["name"].(string)
	kind, _ := e["kind"].(string)
	switch {
	case ns != "" && n.namespaces[ns]:
		e["namespace"] = metaPrefix + ns
		if to, ok := n.table[name]; ok {
			e["name"] = to
		}
	case kind == "namespace" && n.namespaces[name]:
		e["name"] = metaPrefix + name
	}
}

// words replaces each whole word of s found in table.
func metaWords(table map[string]string, s string) string {
	return metaWord.ReplaceAllStringFunc(s, func(w string) string {
		if to, ok := table[w]; ok {
			return to
		}
		return w
	})
}

// renameLog renames the namespaces and the objects in them, in
// identifiers and in text. It returns the log and the function that
// maps a string built from the renamed log back to the original names.
func renameLog(log replay.Log) (replay.Log, func(string) string, error) {
	n, err := collectNames(log)
	if err != nil {
		return replay.Log{}, nil, err
	}
	if len(n.namespaces) == 0 {
		return replay.Log{}, nil, nil
	}
	out, err := rewriteLog(log, jsonRewrite{
		entity: n.renameEntity,
		text:   func(s string) string { return metaWords(n.table, s) },
	})
	back := func(s string) string { return metaWords(n.inverse, s) }
	return out, back, err
}
