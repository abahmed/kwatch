package storage

import "context"

// Confirmation is what waiting for a standby gave.
type Confirmation int

const (
	// NoStandby means no standby in sync is connected: the change is on
	// this disk alone, and there is nobody to wait for.
	NoStandby Confirmation = iota
	// Confirmed means a standby has the change on its disk.
	Confirmed
	// Late means ctx ended before a standby in sync confirmed.
	Late
)

// Confirm waits until one standby in sync has every change up to now on
// its disk, or ctx ends. A standby that let a wait run out is not waited
// for again until it catches up, so one that hangs delays one wait, not
// every one.
func (src *Source) Confirm(ctx context.Context) Confirmation {
	number := src.Head()
	for {
		result, wake := src.confirmed(number)
		if result != Late {
			return result
		}
		select {
		case <-wake:
		case <-ctx.Done():
			return src.markLate(number)
		}
	}
}

// confirmed is where number stands, and the channel that closes when that
// may have changed. Late means a standby is still worth waiting for.
func (src *Source) confirmed(number uint64) (Confirmation, <-chan struct{}) {
	src.mu.Lock()
	defer src.mu.Unlock()
	result := NoStandby
	if src.closed {
		return result, src.acked
	}
	for s := range src.followers {
		switch s.stands(number) {
		case Confirmed:
			return Confirmed, src.acked
		case Late:
			result = Late
		}
	}
	return result, src.acked
}

// stands is where one standby stands on number. One that was in sync
// stays worth waiting for while it is a few changes behind.
func (s *session) stands(number uint64) Confirmation {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.state.Confirmed < s.late || !s.live:
		return NoStandby
	case s.state.Confirmed >= number:
		return Confirmed
	}
	return Late
}

// markLate stops waiting for the standbys that did not confirm number.
func (src *Source) markLate(number uint64) Confirmation {
	src.mu.Lock()
	defer src.mu.Unlock()
	for s := range src.followers {
		if s.stands(number) == Late {
			s.mu.Lock()
			s.late = number
			s.mu.Unlock()
		}
	}
	return Late
}

// wakeWaiters lets every Confirm look again; src.mu is held.
func (src *Source) wakeWaiters() {
	close(src.acked)
	src.acked = make(chan struct{})
}
