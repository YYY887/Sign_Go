package checkin

import (
	"context"
	"sync"
	"time"
)

// RunBackground runs the same maintenance and daily check-in timers in both the
// server and desktop hosts. It returns after cancellation and all workers finish.
func (s *Service) RunBackground(ctx context.Context) {
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		s.runMaintenance(ctx)
	}()
	go func() {
		defer workers.Done()
		s.runCheckinSchedule(ctx)
	}()
	workers.Wait()
}

func (s *Service) runMaintenance(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	if ctx.Err() != nil {
		return
	}
	s.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Tick(ctx)
		}
	}
}

func (s *Service) runCheckinSchedule(ctx context.Context) {
	updates := s.ScheduleUpdates()
	for {
		if ctx.Err() != nil {
			return
		}
		next, enabled := s.NextCheckinAt(time.Now())
		if !enabled {
			select {
			case <-ctx.Done():
				return
			case <-updates:
				continue
			}
		}
		timer := time.NewTimer(time.Until(next))
		s.logger.Info("下一次自动签到已安排", "at", next)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-updates:
			timer.Stop()
		case <-timer.C:
			s.RunScheduledCheckin(ctx)
		}
	}
}
