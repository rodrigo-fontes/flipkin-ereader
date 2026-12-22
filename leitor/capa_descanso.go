package main

import (
	"context"
	"image"
	"time"
)

type sleepCoverSource struct{ path, ref string }
type sleepCoverResult struct {
	source sleepCoverSource
	art    *image.Gray
}
type sleepCoverCache struct {
	wanted   sleepCoverSource
	result   sleepCoverResult
	timer    *time.Timer
	delay    <-chan time.Time
	finished <-chan sleepCoverResult
	cancel   context.CancelFunc
}

func (s *sleepCoverCache) get(source sleepCoverSource) (*image.Gray, bool) {
	if s.result.source != source {
		return nil, false
	}
	return s.result.art, true
}

func (s *sleepCoverCache) schedule(source sleepCoverSource) {
	if source == s.wanted {
		return
	}
	s.wanted = source
	if s.timer != nil {
		s.timer.Stop()
	}
	s.delay = nil
	if s.cancel != nil {
		s.cancel()
	}
	if source.path == "" {
		s.result = sleepCoverResult{}
	} else if _, cached := s.get(source); !cached {
		s.timer = time.NewTimer(500 * time.Millisecond)
		s.delay = s.timer.C
	}
}

func (s *sleepCoverCache) start(ctx context.Context) {
	s.delay = nil
	if s.finished != nil || s.wanted.path == "" {
		return
	}
	child, cancel := context.WithCancel(ctx)
	out := make(chan sleepCoverResult, 1)
	s.finished, s.cancel = out, cancel
	go func(source sleepCoverSource) {
		var art *image.Gray
		if child.Err() == nil {
			art = loadCoverContext(child, source.path, source.ref, image.Pt(width, height))
		}
		if child.Err() != nil {
			source = sleepCoverSource{}
		}
		out <- sleepCoverResult{source, art}
	}(s.wanted)
}

func (s *sleepCoverCache) finish(result sleepCoverResult) {
	s.cancel()
	s.finished, s.cancel = nil, nil
	if result.source == s.wanted {
		s.result = result
		return
	}
	wanted := s.wanted
	s.wanted = sleepCoverSource{}
	s.schedule(wanted)
}
