package broadcast

import (
	"testing"
	"time"
)

func TestHostTimeBlockedAudioMute(t *testing.T) {
	if !hostTimeBlocked("audio", true, false) {
		t.Fatal("audio mute must freeze host time")
	}
	if hostTimeBlocked("audio", false, false) {
		t.Fatal("audio unmuted must count")
	}
	if hostTimeBlocked("audio", false, true) {
		t.Fatal("audio has no camera; camera-off must not freeze")
	}
}

func TestHostTimeBlockedVideoCamera(t *testing.T) {
	if !hostTimeBlocked("video", false, true) {
		t.Fatal("video camera off must freeze host time")
	}
	if hostTimeBlocked("video", false, false) {
		t.Fatal("video camera on must count")
	}
	if hostTimeBlocked("video", true, false) {
		t.Fatal("video mic mute must still count")
	}
}

func TestCameraOffExpiredAfterTwoMinutes(t *testing.T) {
	r := newRoom(1, 2, "video", "t", time.Now(), "", "", HostBrief{})
	now := time.Now().UnixMilli()
	if r.cameraOffExpired(now) {
		t.Fatal("camera on must not expire")
	}
	r.pmu.Lock()
	r.applyHostCam(true, now-camOffMax.Milliseconds()+1_000)
	r.pmu.Unlock()
	if r.cameraOffExpired(now) {
		t.Fatal("under 2 minutes must stay live")
	}
	r.hostCamOffAt.Store(now - camOffMax.Milliseconds())
	if !r.cameraOffExpired(now) {
		t.Fatal("2 minutes camera off must expire")
	}
	r.pmu.Lock()
	r.applyHostCam(false, now)
	r.pmu.Unlock()
	if r.cameraOffExpired(now) {
		t.Fatal("camera on again must clear the clock")
	}
}

func TestCameraOffExpiredSkipsAudioAndParked(t *testing.T) {
	now := time.Now().UnixMilli()
	audio := newRoom(1, 2, "audio", "t", time.Now(), "", "", HostBrief{})
	audio.pmu.Lock()
	audio.applyHostCam(true, now-camOffMax.Milliseconds()*2)
	audio.pmu.Unlock()
	if audio.cameraOffExpired(now) {
		t.Fatal("audio has no camera timeout")
	}
	video := newRoom(3, 4, "video", "t", time.Now(), "", "", HostBrief{})
	video.pmu.Lock()
	video.applyHostCam(true, now-camOffMax.Milliseconds()*2)
	video.pmu.Unlock()
	video.hostParked.Store(true)
	if video.cameraOffExpired(now) {
		t.Fatal("parked keep-open must not camera_off")
	}
}
