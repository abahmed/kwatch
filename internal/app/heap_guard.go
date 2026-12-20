package app

// Heap pressure thresholds, as a share of the memory limit. kwatch
// stops its optional watches at heapShedAt and starts them again only
// below heapResumeAt, so a heap hovering near one line does not flap.
const (
	heapShedAt   = 0.85
	heapResumeAt = 0.70
)

// heapGuard turns heap samples into the decision to shed or resume. It
// keeps the present state only: it never extrapolates a trend.
type heapGuard struct {
	shed bool
}

// heapMove is what a sample asks for.
type heapMove int

const (
	heapStay heapMove = iota
	heapShed
	heapResume
)

// observe judges one sample, used bytes of the limit base. Without a
// limit nothing is judged.
func (g *heapGuard) observe(used, base int64) heapMove {
	if base <= 0 || used < 0 {
		return heapStay
	}
	ratio := float64(used) / float64(base)
	switch {
	case !g.shed && ratio >= heapShedAt:
		g.shed = true
		return heapShed
	case g.shed && ratio < heapResumeAt:
		g.shed = false
		return heapResume
	}
	return heapStay
}
