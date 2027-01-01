package question

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"syscall"
)

const (
	magic      = "KWQ1"
	dim        = 768
	heads      = 12
	headDim    = dim / heads
	layerCount = 22
	innerDim   = 1152
)

var errShort = errors.New("question model file is cut short")

// matrix holds weights rounded to 8 bits, one scale per row. The bytes
// point into the mapped file, so they never count as Go memory.
type matrix struct {
	rows, cols int
	scale      []float32
	data       []byte
}

type layer struct {
	normIn, normMLP         []float32
	qkv, out, widen, narrow matrix
}

// header is the JSON part of the file.
type header struct {
	Vocab  []string `json:"vocab"`
	Merges []string `json:"merges"`
	Kinds  []string `json:"kinds"`
	// To gives the kind of each class the model tells apart.
	To []int `json:"to"`
	// Topics names the classes, when they are finer than the kinds.
	Topics []string `json:"topics"`
	Spread float64  `json:"spread"`
	// Labels gives the class of each example vector.
	Labels []int             `json:"example_kinds"`
	Short  map[string]string `json:"short"`
	Good   map[string]int    `json:"good"`
	Words  []string          `json:"words"`
	// Facts are the single facts a topic is made of, and FactOf gives
	// the fact each of their example questions asks for.
	Facts  []fact `json:"facts"`
	FactOf []int  `json:"fact_of"`
}

// fact is one thing to tell, named as the caller knows it.
type fact struct {
	ID     string   `json:"id"`
	Topics []string `json:"topics"`
}

// weights is everything in the file after the header.
type weights struct {
	embed              matrix
	normEmbed, normOut []float32
	layers             [layerCount]layer
	mean               []float32
	examples           matrix
	crowded            []float32
	kindW, kindB       []float32
	factMean           []float32
	factExamples       matrix
}

type cursor struct {
	b   []byte
	err error
}

func (c *cursor) take(n int) []byte {
	if c.err != nil || n < 0 || n > len(c.b) {
		c.err = errShort
		return nil
	}
	out := c.b[:n:n]
	c.b = c.b[n:]
	return out
}

func (c *cursor) u32() int {
	if b := c.take(4); b != nil {
		return int(binary.LittleEndian.Uint32(b))
	}
	return 0
}

func (c *cursor) floats(n int) []float32 {
	b := c.take(4 * n)
	if b == nil {
		return nil
	}
	out := make([]float32, n)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out
}

// matrix reads one matrix and refuses any size but the expected one;
// rows 0 accepts any number of rows.
func (c *cursor) matrix(rows, cols int) matrix {
	m := matrix{rows: c.u32(), cols: c.u32()}
	if c.err == nil && (m.cols != cols || rows > 0 && m.rows != rows ||
		m.rows > 1<<20) {
		c.err = fmt.Errorf("question model: matrix %dx%d, want %dx%d",
			m.rows, m.cols, rows, cols)
	}
	if c.err != nil {
		return matrix{}
	}
	m.scale = c.floats(m.rows)
	m.data = c.take(m.rows * m.cols)
	return m
}

func (c *cursor) weights(examples, classes, facts int) *weights {
	w := &weights{embed: c.matrix(0, dim), normEmbed: c.floats(dim)}
	for i := range w.layers {
		w.layers[i] = layer{
			normIn:  c.floats(dim),
			qkv:     c.matrix(3*dim, dim),
			out:     c.matrix(dim, dim),
			normMLP: c.floats(dim),
			widen:   c.matrix(2*innerDim, dim),
			narrow:  c.matrix(dim, innerDim),
		}
	}
	w.normOut = c.floats(dim)
	w.mean = c.floats(dim)
	w.examples = c.matrix(examples, dim)
	w.crowded = c.floats(examples)
	w.kindW = c.floats(classes * dim)
	w.kindB = c.floats(classes)
	if facts > 0 {
		w.factMean = c.floats(dim)
		w.factExamples = c.matrix(facts, dim)
	}
	return w
}

// mapFile maps the file read-only: the kernel can drop its pages under
// memory pressure and read them again.
func mapFile(path string) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- the operator names the file
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() < 8 {
		return nil, errShort
	}
	return syscall.Mmap(int(f.Fd()), 0, int(info.Size()),
		syscall.PROT_READ, syscall.MAP_SHARED)
}

func parse(b []byte) (*header, *weights, error) {
	c := &cursor{b: b}
	if string(c.take(len(magic))) != magic {
		return nil, nil, errors.New("not a question model file")
	}
	var h header
	raw := c.take(c.u32())
	if c.err != nil {
		return nil, nil, c.err
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		return nil, nil, fmt.Errorf("question model header: %w", err)
	}
	if err := h.check(); err != nil {
		return nil, nil, err
	}
	w := c.weights(len(h.Labels), len(h.To), len(h.FactOf))
	if c.err == nil && w.embed.rows < len(h.Vocab)+3 {
		c.err = errors.New("question model: fewer vectors than words")
	}
	return &h, w, c.err
}

func (h *header) check() error {
	if len(h.To) < 3 || len(h.Kinds) < 3 ||
		len(h.Topics) > 0 && len(h.Topics) != len(h.To) ||
		len(h.Labels) == 0 ||
		h.Spread <= 0 {
		return errors.New("question model header is not complete")
	}
	for _, k := range h.To {
		if k < 0 || k >= len(h.Kinds) {
			return errors.New("question model header names no such kind")
		}
	}
	for _, k := range h.Labels {
		if k < 0 || k >= len(h.To) {
			return errors.New("question model example has no such kind")
		}
	}
	for _, k := range h.FactOf {
		if k < 0 || k >= len(h.Facts) {
			return errors.New("question model example has no such fact")
		}
	}
	return nil
}
