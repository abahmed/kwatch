// Package question understands a question typed by a person: which kind
// of answer it asks for and which period it is about. It runs a small
// language model in plain Go, on the CPU of the pod, and never answers
// anything itself: the facts come from kwatch.
package question
