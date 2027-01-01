package question

import (
	"math"
	"sync"
)

// localEvery: every third layer uses the rotation for long texts.
const (
	localEvery  = 3
	globalTheta = 160000.0
	localTheta  = 10000.0
	// inputLevels keeps 1,152 products of inputLevels*127 in an int32.
	inputLevels = 8191
	normEps     = 1e-5
)

// multiply returns x (tokens rows of m.cols) times m, tokens split over
// threads.
func (m matrix) multiply(x []float32, tokens, threads int) []float32 {
	y := make([]float32, tokens*m.rows)
	var wg sync.WaitGroup
	for g := range min(threads, tokens) {
		wg.Go(func() {
			in := make([]int32, m.cols)
			for t := g; t < tokens; t += threads {
				m.row(x[t*m.cols:(t+1)*m.cols], in,
					y[t*m.rows:(t+1)*m.rows])
			}
		})
	}
	wg.Wait()
	return y
}

func (m matrix) row(x []float32, in []int32, y []float32) {
	var top float32
	for _, a := range x {
		top = max(top, a, -a)
	}
	scale := top/inputLevels + 1e-12
	for i, a := range x {
		in[i] = int32(math.Round(float64(a / scale)))
	}
	for r := range y {
		y[r] = float32(dot(in, m.data[r*m.cols:(r+1)*m.cols])) *
			scale * m.scale[r]
	}
}

func dot(in []int32, w []byte) int32 {
	w = w[:len(in)]
	var a, b, c, d int32
	for len(in) >= 4 && len(w) >= 4 {
		a += in[0] * int32(int8(w[0]))
		b += in[1] * int32(int8(w[1]))
		c += in[2] * int32(int8(w[2]))
		d += in[3] * int32(int8(w[3]))
		in, w = in[4:], w[4:]
	}
	return a + b + c + d
}

// normalize returns x with every token at mean 0 and spread 1, times
// gain.
func normalize(x, gain []float32) []float32 {
	y := make([]float32, len(x))
	for t := 0; t < len(x); t += dim {
		in, out := x[t:t+dim], y[t:t+dim]
		var mean, spread float32
		for _, a := range in {
			mean += a
		}
		mean /= dim
		for _, a := range in {
			spread += (a - mean) * (a - mean)
		}
		k := float32(1 / math.Sqrt(float64(spread/dim)+normEps))
		for i, a := range in {
			out[i] = (a - mean) * k * gain[i]
		}
	}
	return y
}

// rotation holds the cosine and sine of each token's place.
type rotation struct{ cos, sin []float32 }

func newRotation(tokens int, theta float64) rotation {
	const half = headDim / 2
	r := rotation{make([]float32, tokens*half), make([]float32, tokens*half)}
	for t := range tokens {
		for i := range half {
			a := float64(t) / math.Pow(theta, float64(2*i)/headDim)
			r.cos[t*half+i] = float32(math.Cos(a))
			r.sin[t*half+i] = float32(math.Sin(a))
		}
	}
	return r
}

// turn rotates one head of token t in place.
func (r rotation) turn(v []float32, t int) {
	const half = headDim / 2
	cos, sin := r.cos[t*half:(t+1)*half], r.sin[t*half:(t+1)*half]
	for i := range half {
		a, b := v[i], v[i+half]
		v[i] = a*cos[i] - b*sin[i]
		v[i+half] = b*cos[i] + a*sin[i]
	}
}

// attend mixes the tokens: qkv holds, per token, all heads of query,
// key and value one after another.
func attend(qkv []float32, tokens int, r rotation) []float32 {
	out := make([]float32, tokens*dim)
	part := func(t, which, head int) []float32 {
		at := t*3*dim + which*dim + head*headDim
		return qkv[at : at+headDim]
	}
	weight := make([]float64, tokens)
	for h := range heads {
		for t := range tokens {
			r.turn(part(t, 0, h), t)
			r.turn(part(t, 1, h), t)
		}
		for t := range tokens {
			query := part(t, 0, h)
			for u := range weight {
				weight[u] = float64(product(query, part(u, 1, h))) /
					math.Sqrt(headDim)
			}
			softmax(weight)
			to := out[t*dim+h*headDim:][:headDim]
			for u, w := range weight {
				for i, v := range part(u, 2, h) {
					to[i] += float32(w) * v
				}
			}
		}
	}
	return out
}

func product(a, b []float32) float32 {
	b = b[:len(a)]
	var s float32
	for i, x := range a {
		s += x * b[i]
	}
	return s
}

func softmax(x []float64) {
	top, sum := math.Inf(-1), 0.0
	for _, a := range x {
		top = max(top, a)
	}
	for i, a := range x {
		x[i] = math.Exp(a - top)
		sum += x[i]
	}
	for i := range x {
		x[i] /= sum
	}
}

// encode returns the vector of the first token.
func (w *weights) encode(ids []int, threads int) []float32 {
	n := len(ids)
	x := make([]float32, 0, n*dim)
	for _, id := range ids {
		for _, b := range w.embed.data[id*dim : (id+1)*dim] {
			x = append(x, float32(int8(b))*w.embed.scale[id])
		}
	}
	x = normalize(x, w.normEmbed)
	global, local := newRotation(n, globalTheta), newRotation(n, localTheta)
	for i := range w.layers {
		l, r := &w.layers[i], local
		if i%localEvery == 0 {
			r = global
		}
		in := x
		if i > 0 { // the first layer takes its input as it is
			in = normalize(x, l.normIn)
		}
		mixed := attend(l.qkv.multiply(in, n, threads), n, r)
		add(x, l.out.multiply(mixed, n, threads))
		wide := l.widen.multiply(normalize(x, l.normMLP), n, threads)
		add(x, l.narrow.multiply(gate(wide, n), n, threads))
	}
	return normalize(x[:dim], w.normOut)
}

func add(x, y []float32) {
	for i, a := range y {
		x[i] += a
	}
}

// gate multiplies the smoothed first half of each token by its second.
func gate(wide []float32, tokens int) []float32 {
	out := make([]float32, tokens*innerDim)
	for t := range tokens {
		in := wide[t*2*innerDim : (t+1)*2*innerDim]
		for i, a := range in[:innerDim] {
			smooth := a * float32(.5*(1+math.Erf(float64(a)/math.Sqrt2)))
			out[t*innerDim+i] = smooth * in[innerDim+i]
		}
	}
	return out
}
