package broadcast

import (
	"context"
	"log/slog"
	"time"

	"xani.dev/identity/internal/livetime"
)

// hostTimeBlocked is when host verified time must freeze: muted in an audio
// room, camera off in a video room. Co-hosts and the other media switch are
// not this rule.
func hostTimeBlocked(kind string, muted, camOff bool) bool {
	if kind == "audio" {
		return muted
	}
	return camOff
}

// applyHostCam records the video host's camera. Caller holds r.pmu.
// The first off stamps hostCamOffAt; turning it on clears the clock.
func (r *room) applyHostCam(off bool, nowMs int64) {
	if r.hostCamOff == off {
		return
	}
	r.hostCamOff = off
	if off {
		if r.hostCamOffAt.Load() == 0 {
			r.hostCamOffAt.Store(nowMs)
		}
		return
	}
	r.hostCamOffAt.Store(0)
}

// cameraOffExpired is true when a video host has had the camera off for
// camOffMax. Audio rooms and keep-open parked hosts are never this.
func (r *room) cameraOffExpired(nowMs int64) bool {
	if r == nil || r.kind != "video" || r.hostParked.Load() || r.ended.Load() {
		return false
	}
	r.pmu.Lock()
	off := r.hostCamOff
	r.pmu.Unlock()
	if !off {
		return false
	}
	at := r.hostCamOffAt.Load()
	if at <= 0 {
		r.hostCamOffAt.CompareAndSwap(0, nowMs)
		return false
	}
	return nowMs-at >= camOffMax.Milliseconds()
}

func (s *Service) endIfCameraOffTooLong(r *room, nowMs int64) bool {
	if r == nil || !r.cameraOffExpired(nowMs) {
		return false
	}
	s.close(r, livetime.ReasonCameraOff)
	return true
}

// syncHostMediaTime applies the current host mic/camera state to the live-time
// ledger. Audio mute and video camera-off close the host's open segment so
// rewards cannot credit the freeze; unmuting / camera on opens a new one.
func (s *Service) syncHostMediaTime(r *room) {
	if r == nil || r.ended.Load() || r.hostParked.Load() {
		return
	}
	r.pmu.Lock()
	wantOff := hostTimeBlocked(r.kind, r.hostMuted, r.hostCamOff)
	r.pmu.Unlock()
	if wantOff {
		s.pauseHostTime(r)
		return
	}
	s.resumeHostTime(r)
}

func (s *Service) pauseHostTime(r *room) {
	if r == nil || r.ended.Load() {
		return
	}
	now := time.Now()
	run := livetime.Running{}
	if s.lt != nil {
		run = s.lt.Running(r.host, r.id, now)
	}
	if !r.hostMediaOff.CompareAndSwap(false, true) {
		// A previous close can fail; retry while the ledger row is still open.
		if s.lt != nil && s.lt.Running(r.host, r.id, now).Known {
			wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if _, err := s.lt.CloseUser(wctx, r.host, r.id, livetime.ReasonMediaOff, now, nil); err != nil {
				slog.Warn("live: media-off retry close host time", "room", r.id, "host", r.host, "err", err)
			} else {
				s.rewardHint(r.host)
			}
			cancel()
		}
		return
	}
	r.hostMediaOffAt.Store(now.UnixMilli())
	if run.Known {
		r.frozenVerified.Store(run.VerifiedMs)
		r.frozenPaused.Store(run.PausedMs)
	} else if s.st != nil {
		wctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if ms, paused, _, err := s.st.LiveTimeClosedInRoom(wctx, r.id, r.host, r.started); err == nil {
			r.frozenVerified.Store(ms)
			r.frozenPaused.Store(paused)
		}
		cancel()
	}
	if s.lt == nil {
		return
	}
	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if _, err := s.lt.CloseUser(wctx, r.host, r.id, livetime.ReasonMediaOff, now, nil); err != nil {
		slog.Warn("live: media-off close host time", "room", r.id, "host", r.host, "err", err)
	} else {
		s.rewardHint(r.host)
	}
	cancel()
}

func (s *Service) resumeHostTime(r *room) {
	if r == nil || r.ended.Load() || r.hostParked.Load() {
		return
	}
	if !r.hostMediaOff.CompareAndSwap(true, false) {
		return
	}
	now := time.Now()
	gap := int(now.UnixMilli() - r.hostMediaOffAt.Load())
	if gap < 0 {
		gap = 0
	}
	if err := s.openHostTime(r, now, gap, livetime.GapMedia); err != nil {
		r.hostMediaOff.Store(true)
		slog.Error("live: media-on open host time", "room", r.id, "host", r.host, "err", err)
		return
	}
	r.hostMediaOffAt.Store(0)
	s.rewardHint(r.host)
}

func (s *Service) ensureHostTimeOpen(r *room, now time.Time) {
	if r == nil || r.ended.Load() || r.hostParked.Load() || r.hostMediaOff.Load() {
		return
	}
	_ = s.openHostTime(r, now, 0, 0)
}

func (s *Service) openHostTime(r *room, now time.Time, gap int, cause int16) error {
	if s.lt == nil {
		return nil
	}
	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := s.lt.Open(wctx, livetime.OpenInput{
		UserID: r.host, RoomID: r.id, Role: livetime.RoleHost, Kind: r.kind, RoomStart: r.started, Now: now,
		GapBeforeMs: gap, GapCause: cause,
	}, nil); err != nil {
		return err
	}
	s.lt.Beat(r.host, r.id, now)
	return nil
}
