package logclass

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// modelBytes is the trained model, written by tools/logmodel/train.py.
//
//go:embed model.bin
var modelBytes []byte

const magic = "KLOGMDL1"

// member is one trained network: an int8 embedding table with a scale
// per row, then an int8 linear head with a scale per class.
type member struct {
	emb, head         []byte
	embScale, hdScale []byte
	bias              []byte
}

// Model is the parsed weights. It points into the bytes it was read
// from, so it costs no copy of the embedded file.
type Model struct {
	classes   []Class
	threshold []float32
	buckets   uint32
	dim       int
	members   []member
}

func f32(b []byte, i int) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
}

// Parse reads a model file and checks its version and checksum.
func Parse(b []byte) (*Model, error) {
	if len(b) < len(magic)+32 || string(b[:len(magic)]) != magic {
		return nil, errors.New("logclass: not a model file")
	}
	body, sum := b[:len(b)-32], b[len(b)-32:]
	if want := sha256.Sum256(body); !bytes.Equal(want[:], sum) {
		return nil, errors.New("logclass: model checksum mismatch")
	}
	r := bytes.NewReader(body[len(magic):])
	var head [5]uint32
	if err := binary.Read(r, binary.LittleEndian, &head); err != nil ||
		head[0] != 1 || head[1] > 24 || head[2] == 0 || head[3] == 0 {
		return nil, errors.New("logclass: unsupported model header")
	}
	m := &Model{buckets: 1 << head[1], dim: int(head[2])}
	n := int(head[3])
	for range n {
		size, err := r.ReadByte()
		name := make([]byte, size)
		if _, rerr := r.Read(name); err != nil || rerr != nil {
			return nil, errors.New("logclass: truncated class list")
		}
		m.classes = append(m.classes, Class(name))
	}
	rest := body[len(body)-r.Len():]
	if len(rest) < 4*n {
		return nil, errors.New("logclass: truncated thresholds")
	}
	for i := range n {
		m.threshold = append(m.threshold, f32(rest, i))
	}
	return m, m.members0(rest[4*n:], int(head[4]))
}

// members0 slices the weights of each network out of the payload.
func (m *Model) members0(p []byte, seeds int) error {
	rows, dim, n := int(m.buckets), m.dim, len(m.classes)
	take := func(size int) []byte {
		if len(p) < size {
			p = nil
			return nil
		}
		out := p[:size]
		p = p[size:]
		return out
	}
	for range seeds {
		m.members = append(m.members, member{
			emb: take(rows * dim), embScale: take(4 * rows),
			head: take(n * dim), hdScale: take(4 * n), bias: take(4 * n)})
	}
	if last := m.members[len(m.members)-1]; last.bias == nil ||
		len(p) != 0 {
		return fmt.Errorf("logclass: model payload has the wrong size")
	}
	return nil
}

// Classes are the class names in the model's output order.
func (m *Model) Classes() []Class { return m.classes }

// Probabilities are the mean softmax of the networks for the buckets of
// one line.
func (m *Model) probabilities(buckets []uint32) []float32 {
	out := make([]float32, len(m.classes))
	for _, net := range m.members {
		for i, p := range net.softmax(buckets, m.dim, len(m.classes)) {
			out[i] += p / float32(len(m.members))
		}
	}
	return out
}

func (net member) softmax(buckets []uint32, dim, n int) []float32 {
	mean := make([]float32, dim)
	for _, b := range buckets {
		scale := f32(net.embScale, int(b))
		row := net.emb[int(b)*dim : int(b)*dim+dim]
		for d := range dim {
			mean[d] += float32(int8(row[d])) * scale
		}
	}
	logits := make([]float32, n)
	peak := float32(math.Inf(-1))
	for c := range n {
		sum := float32(0)
		for d := range dim {
			w := float32(int8(net.head[c*dim+d])) * f32(net.hdScale, c)
			sum += w * (mean[d] / float32(len(buckets)))
		}
		logits[c] = sum + f32(net.bias, c)
		peak = max(peak, logits[c])
	}
	total := float32(0)
	for c := range logits {
		logits[c] = float32(math.Exp(float64(logits[c] - peak)))
		total += logits[c]
	}
	for c := range logits {
		logits[c] /= total
	}
	return logits
}
