package app.xani.feature.call

import android.content.Context
import android.net.Uri
import android.view.View
import app.xani.core.net.IceServerData
import org.json.JSONObject

/**
 * Media engine contract. Everything above this line is signalling and UI state;
 * everything below it is libwebrtc (1:1) and the SFU client (rooms). The
 * implementation lives in a build-flag-gated source set so the app compiles and
 * ships with calling reported as unavailable when the native media stack is not
 * bundled, instead of crashing at first call.
 *
 * All callbacks may arrive on engine threads; [CallController] hops to Main.
 */
enum class RtcLink { New, Connecting, Connected, Disconnected, Failed, Closed }

/** One peer-to-peer media session. Created ringing, closed on end. */
interface RtcPeer {
    interface Listener {
        /** A local SDP is ready to be relayed: `offer` or `answer`. */
        fun onLocalDescription(type: String, sdp: String)

        /** A local ICE candidate; forwarded verbatim as the signal payload. */
        fun onIceCandidate(candidate: JSONObject)

        /** Transport state as seen by ICE + DTLS. */
        fun onLink(link: RtcLink)

        /** The remote side is (or stopped) sending video frames. */
        fun onRemoteVideo(present: Boolean)
    }

    /** Create and emit a local offer. `iceRestart` forces new candidates on the same session. */
    fun offer(iceRestart: Boolean)

    /** Apply a remote SDP; an `offer` triggers a local answer via [Listener.onLocalDescription]. */
    fun setRemote(type: String, sdp: String)

    fun addCandidate(candidate: JSONObject)

    fun setMuted(muted: Boolean)

    /** Turn the camera track on or off; turning it on for the first time renegotiates. */
    fun setVideoEnabled(enabled: Boolean)

    fun switchCamera()

    /** Cap on outbound video, driven by the controller's ladder. */
    fun setMaxVideoKbps(kbps: Int)

    /** Platform views that paint the local preview and remote stream; null when audio-only. */
    fun localView(context: Context): View?
    fun remoteView(context: Context): View?

    fun close()
}

/** One SFU room session: group calls, live host, live guest or low-latency viewer. */
interface RtcRoom {
    interface Listener {
        fun onLink(link: RtcLink)

        /** Remote participant identities currently publishing. */
        fun onParticipants(userIds: List<Long>)

        fun onRemoteVideo(userId: Long, present: Boolean)

        /**
         * [userId]'s renderer has actually painted a frame — not just that a
         * track subscribed. A connection swap (viewer ↔ co-host) keeps the
         * old room's last frame on screen until this fires, so the gap is
         * never longer than the real decode time. Default no-op for engines
         * (or renderers) that cannot report it; the fixed cap is the fallback.
         */
        fun onRemoteFirstFrame(userId: Long) = Unit

        /**
         * The remote side's voice started (or stopped) playing from this
         * room. The PK arena uses it to silence the opponent's HLS fallback:
         * the CDN copy of the same person runs seconds behind the SFU track,
         * and both talking at once is the "voice is wrong in PK" report.
         */
        fun onRemoteAudio(userId: Long, present: Boolean) = Unit

        /**
         * Who is audibly speaking right now, this device's own voice included.
         * The audio room draws its seat waves from this; the SFU computes the
         * levels, so every device in the room agrees on who is talking.
         */
        fun onActiveSpeakers(userIds: Set<Long>) = Unit

        /**
         * Our own camera track was published or replaced. The host's renderer
         * only exists once that track does, and for a broadcast with no remote
         * publishers nothing else fires afterwards — without this the host
         * watches a black screen while their viewers see them fine.
         */
        fun onLocalVideo() = Unit

        /** Host BGM could not start (bad file, too large, decode). Default no-op. */
        fun onBgmFailed() = Unit

        /** Host BGM reached the end with loop off. Default no-op. */
        fun onBgmEnded() = Unit
    }

    fun setMuted(muted: Boolean)
    fun setVideoEnabled(enabled: Boolean)
    fun switchCamera()

    /**
     * Mix a local audio file into the published mic track (host BGM). Null
     * [uri] stops it. Stub / 1:1 engines no-op.
     */
    fun setBgm(uri: Uri?, loop: Boolean = false) {}

    /** 0.05..0.70 linear mix gain. Default no-op. */
    fun setBgmGain(gain: Float) {}

    /** Pause mixing without dropping the decoder. Default no-op. */
    fun setBgmPaused(paused: Boolean) {}

    /** Repeat the file when it ends. Default no-op. */
    fun setBgmLoop(loop: Boolean) {}

    /**
     * Locally silence everything this room plays out loud (remote audio). The
     * mic and the connection are untouched, so a viewer who backgrounds the app
     * keeps their seat and resumes instantly. Default no-op: the stub engine
     * has no audio to silence.
     */
    fun setPlaybackMuted(muted: Boolean) {}

    fun localView(context: Context): View?
    fun remoteView(context: Context, userId: Long): View?

    /**
     * A renderer taken out of its room: it keeps painting its last frame
     * for as long as it stays in the window, and the holder must [release]
     * it when done (bounded — never hold one for long).
     */
    interface FrozenView {
        val view: View
        fun release()
    }

    /**
     * Take [userId]'s renderer out of this room before [close], so the frame
     * it holds survives a connection swap (viewer ↔ co-host) instead of the
     * surface flashing empty until the next room's first keyframe. Null when
     * no renderer was ever asked for; default null for engines without video.
     */
    fun freezeRemoteView(userId: Long): FrozenView? = null

    fun close()
}

interface RtcEngine {
    fun createPeer(ice: List<IceServerData>, relayOnly: Boolean, video: Boolean, listener: RtcPeer.Listener): RtcPeer

    /**
     * Join an SFU room with a server-minted token. `publish` false is a viewer
     * seat: no capture, no mic permission needed.
     *
     * `secondary` is a second room on a device that already has one — the PK
     * watch seat. It must leave device audio routing alone: the primary room
     * chose the mode (call audio with echo cancellation for a publisher). The
     * second room plays as media and installs a no-op audio handler so
     * connect/disconnect never take focus or change MODE — two handlers
     * fighting, and the loser's reset on close, is broken voice for the rest
     * of the broadcast.
     */
    fun joinRoom(
        url: String,
        token: String,
        video: Boolean,
        publish: Boolean,
        listener: RtcRoom.Listener,
        secondary: Boolean = false,
    ): RtcRoom

    fun release()
}
