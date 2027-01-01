package question

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
)

// The parts of the score, as measured in the experiment.
const (
	nearShare   = .6
	layerShare  = .39
	nearScale   = 12
	vectorSpan  = .17
	crowdedCost = .5
	nearest     = 3
)

// Reader reads questions, one at a time.
type Reader struct {
	mu      sync.Mutex
	threads int
	head    *header
	w       *weights
	tokens  *tokenizer
	spell   *speller
}

// Kind is one reading of a question.
type Kind struct {
	Name string
	// Lead is how far this kind is ahead of the next one, 0 to 1.
	Lead float64
	// Next is the second reading, the one to ask about when Lead is
	// small.
	Next string
	// Third is the reading after Next, offered too when kwatch asks.
	Third string
	// Also is the second fact the same answer should hold; empty when
	// one fact is enough.
	Also string
	// Topic is the exact thing asked, when the model tells it, and
	// TopicLead how far it is ahead of the next topic.
	Topic     string
	TopicLead float64
	// Ranked are the likeliest topics, the first of them Topic.
	Ranked []Ranked
	// Fact is the single fact of the topic nearest to the question, and
	// FactNear how near it is, 1 at most; empty for a topic without any.
	Fact     string
	FactNear float64
}

// Ranked is a topic with its kind and how likely it is, 0 to 1.
type Ranked struct {
	Topic, Kind string
	Share       float64
}

// maxRanked bounds the topics told for one question.
const maxRanked = 8

// alsoLead is the lead up to which a close second kind is answered too,
// as chosen in the experiment.
const alsoLead = .7

// together are the kinds that may share one answer. No others may: two
// facts that are not close would read as two guesses.
var together = map[[2]string]bool{
	{"changes", "state"}:    true,
	{"impact", "state"}:     true,
	{"metrics", "problems"}: true,
	{"logs", "problems"}:    true,
	{"problems", "state"}:   true,
}

func also(first, second string, lead float64) string {
	if lead > alsoLead ||
		!together[[2]string{min(first, second), max(first, second)}] {
		return ""
	}
	return second
}

// Open reads the model file. threads is how many cores one question may
// use.
func Open(path string, threads int) (*Reader, error) {
	b, err := mapFile(path)
	if err != nil {
		return nil, fmt.Errorf("question model: %w", err)
	}
	h, w, err := parse(b)
	if err != nil {
		return nil, err
	}
	r := &Reader{threads: max(1, threads), head: h, w: w,
		tokens: newTokenizer(h.Vocab, h.Merges), spell: newSpeller(h)}
	h.Vocab, h.Merges = nil, nil
	return r, nil
}

// Clean is the text the model sees: small letters, common typing
// mistakes repaired, and every name the caller knows replaced by the
// one service or namespace the model knows.
func (r *Reader) Clean(text string, isName func(string) string) string {
	words := strings.Fields(plain(text))
	for i, w := range words {
		switch isName(w) {
		case NameService:
			words[i] = "checkout"
		case NameNamespace:
			words[i] = "prod"
		default:
			words[i] = r.spell.fix(w)
		}
	}
	return strings.Join(words, " ")
}

// What a name in a question is; empty when the word is no name.
const (
	NameService   = "service"
	NameNamespace = "namespace"
)

// Kind reads cleaned text. Only one question runs at a time, so many
// questions never use more than the given cores.
func (r *Reader) Kind(clean string) Kind {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.w.encode(r.tokens.encode(clean), r.threads)
	classes := r.classes(v)
	p := r.kinds(classes)
	order := make([]int, len(p))
	for k := range order {
		order[k] = k
	}
	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Compare(p[b], p[a])
	})
	first, second, third := order[0], order[1], order[2]
	kind := Kind{Name: r.head.Kinds[first], Lead: p[first] - p[second],
		Next: r.head.Kinds[second], Third: r.head.Kinds[third]}
	kind.Also = also(kind.Name, kind.Next, kind.Lead)
	r.topic(classes, &kind)
	r.fact(v, &kind)
	return kind
}

// topic adds the likeliest topic. Its kind counts even where the topics of
// another kind weigh more together: one topic is asked, not a group.
func (r *Reader) topic(classes []float64, kind *Kind) {
	if len(r.head.Topics) == 0 {
		return
	}
	first, second := 0, -1
	for k := 1; k < len(classes); k++ {
		switch {
		case classes[k] > classes[first]:
			first, second = k, first
		case second < 0 || classes[k] > classes[second]:
			second = k
		}
	}
	kind.Topic = r.head.Topics[first]
	kind.Ranked = r.ranked(classes)
	kind.TopicLead = classes[first] - classes[second]
	if name := r.head.Kinds[r.head.To[first]]; name != kind.Name {
		kind.Name, kind.Next = name, kind.Name
		kind.Lead, kind.Also = kind.TopicLead, ""
	}
}

func (r *Reader) ranked(classes []float64) []Ranked {
	out := make([]Ranked, len(classes))
	for k, share := range classes {
		out[k] = Ranked{r.head.Topics[k], r.head.Kinds[r.head.To[k]], share}
	}
	slices.SortStableFunc(out, func(a, b Ranked) int {
		return cmp.Compare(b.Share, a.Share)
	})
	return slices.Clip(out[:min(len(out), maxRanked)])
}

// AsTopic reads a question as the topic a person picked; an unknown topic
// gives no name.
func (r *Reader) AsTopic(clean, topic string) Kind {
	at := slices.Index(r.head.Topics, topic)
	if at < 0 {
		return Kind{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	kind := Kind{Name: r.head.Kinds[r.head.To[at]], Lead: 1, Topic: topic,
		TopicLead: 1}
	r.fact(r.w.encode(r.tokens.encode(clean), r.threads), &kind)
	return kind
}

// classes is how likely each class of the model is.
func (r *Reader) classes(v []float32) []float64 {
	score := r.layerScore(v)
	for k, s := range r.nearScore(v) {
		score[k] = layerShare*score[k] + nearShare*nearScale*s
	}
	softmax(score)
	return score
}

func (r *Reader) kinds(score []float64) []float64 {
	out := make([]float64, len(r.head.Kinds))
	for k, s := range score {
		out[r.head.To[k]] += s
	}
	return out
}

func (r *Reader) layerScore(v []float32) []float64 {
	out := make([]float64, len(r.head.To))
	for k := range out {
		out[k] = float64(product(v, r.w.kindW[k*dim:(k+1)*dim]) +
			r.w.kindB[k])
	}
	softmax(out)
	for k := range out {
		out[k] = math.Log(max(out[k], 1e-30))
	}
	return out
}

func unit(v []float32) []float32 {
	k := float32(1 / math.Sqrt(float64(product(v, v))+1e-24))
	out := make([]float32, len(v))
	for i, a := range v {
		out[i] = a * k
	}
	return out
}

// nearScore is, per kind, the mean likeness of its closest examples.
func (r *Reader) nearScore(v []float32) []float64 {
	v = unit(v)
	for i := range v {
		v[i] -= r.w.mean[i]
	}
	like := r.w.examples.multiply(unit(v), 1, 1)
	top := make([][nearest]float64, len(r.head.To))
	for k := range top {
		for i := range top[k] {
			top[k][i] = math.Inf(-1)
		}
	}
	for i, k := range r.head.Labels {
		s := float64(like[i])/r.head.Spread*vectorSpan -
			crowdedCost*float64(r.w.crowded[i])
		t := &top[k]
		for j := range t {
			if s > t[j] {
				t[j], s = s, t[j]
			}
		}
	}
	out := make([]float64, len(r.head.To))
	for k, t := range top {
		out[k] = (t[0] + t[1] + t[2]) / nearest
	}
	return out
}

// fact adds the fact of the topic whose example questions are nearest.
func (r *Reader) fact(v []float32, kind *Kind) {
	if len(r.head.FactOf) == 0 {
		return
	}
	v = unit(v)
	for i := range v {
		v[i] -= r.w.factMean[i]
	}
	like := r.w.factExamples.multiply(unit(v), 1, 1)
	top := map[int][]float64{}
	for i, f := range r.head.FactOf {
		if slices.Contains(r.head.Facts[f].Topics, kind.Topic) {
			top[f] = append(top[f], float64(like[i]))
		}
	}
	for f, near := range r.head.Facts {
		if len(top[f]) < nearest {
			continue
		}
		slices.Sort(top[f])
		var sum float64
		for _, s := range top[f][len(top[f])-nearest:] {
			sum += s
		}
		if kind.Fact == "" || sum/nearest > kind.FactNear {
			kind.Fact, kind.FactNear = near.ID, sum/nearest
		}
	}
}
