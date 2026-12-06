package nettool

import "sync/atomic"

// eventSink is a bounded, non-blocking channel. Transports must never stall
// on a slow UI, so a full queue drops the event and counts it.
type eventSink struct {
	ch      chan Event
	dropped atomic.Uint64
}

func newEventSink(size int) *eventSink {
	return &eventSink{ch: make(chan Event, size)}
}

func (s *eventSink) emit(event Event) {
	select {
	case s.ch <- event:
	default:
		s.dropped.Add(1)
	}
}
