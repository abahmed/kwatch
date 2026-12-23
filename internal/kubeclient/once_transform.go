package kubeclient

import (
	"crypto/rand"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/client-go/tools/cache"
)

// transformedMark is written to the selfLink of a transformed object. The
// API server clears selfLink on every write and never fills it, and the
// random part keeps any other server from guessing it, so it only ever
// says that this process already transformed the object.
var transformedMark = "kwatch:transformed:" + rand.Text()

// onceTransform runs transform once per object. The reflector may hand an
// object it already transformed back to the transform: a watch-list
// initial list (client-go's default) passes every object through twice.
// A transform that rewrites what it reads, such as digesting values or
// stamping what it then drops, would otherwise cache an object listed at
// start differently from the same object seen later by the watch.
func onceTransform(transform cache.TransformFunc) cache.TransformFunc {
	return func(obj any) (any, error) {
		if m, err := meta.Accessor(obj); err == nil &&
			m.GetSelfLink() == transformedMark {
			return obj, nil
		}
		out, err := transform(obj)
		if err != nil {
			return out, err
		}
		if m, accessErr := meta.Accessor(out); accessErr == nil {
			m.SetSelfLink(transformedMark)
		}
		return out, nil
	}
}
