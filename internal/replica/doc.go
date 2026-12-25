// Package replica connects kwatch's own replicas, so that a standby keeps
// a copy of the primary's state file and can take over.
//
// In: a change stream of the primary's store (storage.Source), a standby's
// file (storage.Follower), and the private CA both sides share. Out: one
// mutual TLS connection per standby, opened by the standby and opened
// again whenever it ends.
//
// It decides nothing about leadership: the Lease does, in internal/app.
package replica
