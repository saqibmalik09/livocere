import { useState, useEffect, useRef } from "react"

type Screen = "splash" | "onboarding" | "auth-choice" | "signup" | "login" | "verify-otp" | "home"

// ─── Logo System ────────────────────────────────────────────────────────────

let _uid = 0

function XaniMark({ size = 40, bg = false }: { size?: number bg?: boolean }) {
  const [id] = useState(() => `xm${_uid++}`)
  const strokeH = size * 0.225
  const strokeW = size * 1.32
  const rx = strokeH / 2
  const rectX = (size - strokeW) / 2
  const rectY = (size - strokeH) / 2
  const cx = size / 2,
    cy = size / 2

  return (
    <svg
      width={size}
      height={size}
      viewBox={`0 0 ${size} ${size}`}
      fill="none"
      style={{ overflow: "visible" }}
    >
      <defs>
        <linearGradient
          id={`${id}grad`}
          x1="0"
          y1="0"
          x2={size}
          y2={size}
          gradientUnits="userSpaceOnUse"
        >
          <stop offset="0%" stopColor="#A78BFA" />
          <stop offset="100%" stopColor="#F472B6" />
        </linearGradient>
        <clipPath id={`${id}clip`}>
          <rect
            x={rectX}
            y={rectY}
            width={strokeW}
            height={strokeH}
            rx={rx}
            transform={`rotate(45 ${cx} ${cy})`}
          />
          <rect
            x={rectX}
            y={rectY}
            width={strokeW}
            height={strokeH}
            rx={rx}
            transform={`rotate(-45 ${cx} ${cy})`}
          />
        </clipPath>
      </defs>

      {bg && (
        <rect width={size} height={size} rx={size * 0.28} fill="#0B0B1A" />
      )}

      {/* Cyan echo — shifts top-right, appears behind */}
      <g transform={`translate(${size * 0.09}, ${-size * 0.065})`}>
        <rect
          x="0"
          y="0"
          width={size}
          height={size}
          fill="#22D3EE"
          clipPath={`url(#${id}clip)`}
          opacity="0.55"
        />
      </g>

      {/* Pink echo — shifts bottom-left */}
      <g transform={`translate(${-size * 0.065}, ${size * 0.09})`}>
        <rect
          x="0"
          y="0"
          width={size}
          height={size}
          fill="#F472B6"
          clipPath={`url(#${id}clip)`}
          opacity="0.42"
        />
      </g>

      {/* Main gradient X */}
      <rect
        x="0"
        y="0"
        width={size}
        height={size}
        fill={`url(#${id}grad)`}
        clipPath={`url(#${id}clip)`}
      />
    </svg>
  )
}

function XaniWordmark({
  markSize = 36,
  textSize = 36,
}: {
  markSize?: number
  textSize?: number
}) {
  return (
    <div
      style={{ display: "flex", alignItems: "center", gap: markSize * 0.28 }}
    >
      <XaniMark size={markSize} />
      <span
        style={{
          fontFamily: "'Outfit', sans-serif",
          fontWeight: 800,
          fontSize: textSize,
          letterSpacing: "-0.03em",
          lineHeight: 1,
          background: "linear-gradient(135deg, #E2D9FF 0%, #F9D6EE 100%)",
          WebkitBackgroundClip: "text",
          WebkitTextFillColor: "transparent",
          backgroundClip: "text",
        }}
      >
        xani
      </span>
    </div>
  )
}

// ─── Shared Components ───────────────────────────────────────────────────────

function Btn({
  children,
  onClick,
  disabled = false,
  variant = "primary",
}: {
  children: React.ReactNode
  onClick?: () => void
  disabled?: boolean
  variant?: "primary" | "secondary" | "ghost"
}) {
  const styles: Record<string, React.CSSProperties> = {
    primary: {
      background: "linear-gradient(135deg, #8B5CF6 0%, #EC4899 100%)",
      color: "#fff",
      boxShadow:
        "0 6px 28px rgba(139,92,246,0.38), 0 2px 8px rgba(236,72,153,0.2)",
    },
    secondary: {
      background: "rgba(255,255,255,0.06)",
      border: "1.5px solid rgba(139,92,246,0.28)",
      color: "#C4B5FD",
    },
    ghost: {
      background: "transparent",
      color: "#A78BFA",
    },
  }

  return (
    <button
      onClick={onClick}
      disabled={disabled}
      style={{
        width: "100%",
        height: 56,
        borderRadius: 18,
        border: "none",
        fontFamily: "'Outfit', sans-serif",
        fontWeight: 600,
        fontSize: 15,
        letterSpacing: "0.01em",
        cursor: disabled ? "default" : "pointer",
        opacity: disabled ? 0.38 : 1,
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        gap: 8,
        transition: "transform 0.15s ease, opacity 0.15s ease",
        ...styles[variant],
      }}
      onMouseDown={(e) => {
        if (!disabled)
          (e.currentTarget as HTMLElement).style.transform = "scale(0.97)"
      }}
      onMouseUp={(e) => {
        ;(e.currentTarget as HTMLElement).style.transform = "scale(1)"
      }}
      onTouchStart={(e) => {
        if (!disabled)
          (e.currentTarget as HTMLElement).style.transform = "scale(0.97)"
      }}
      onTouchEnd={(e) => {
        ;(e.currentTarget as HTMLElement).style.transform = "scale(1)"
      }}
    >
      {children}
    </button>
  )
}

function XInput({
  label,
  placeholder,
  type = "text",
  value,
  onChange,
  hint,
  rightSlot,
  focused,
  onFocus,
  onBlur,
}: {
  label: string
  placeholder: string
  type?: string
  value: string
  onChange: (v: string) => void
  hint?: React.ReactNode
  rightSlot?: React.ReactNode
  focused?: boolean
  onFocus?: () => void
  onBlur?: () => void
}) {
  return (
    <div>
      <div
        style={{
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
          marginBottom: 8,
        }}
      >
        <label
          style={{
            fontSize: 11,
            fontWeight: 600,
            letterSpacing: "0.18em",
            color: "#7C7CA8",
            textTransform: "uppercase",
          }}
        >
          {label}
        </label>
        {hint}
      </div>
      <div style={{ position: "relative" }}>
        <input
          type={type}
          placeholder={placeholder}
          value={value}
          onFocus={onFocus}
          onBlur={onBlur}
          onChange={(e) => onChange(e.target.value)}
          style={{
            width: "100%",
            height: 54,
            borderRadius: 14,
            border: focused
              ? "1.5px solid rgba(139,92,246,0.65)"
              : "1px solid rgba(139,92,246,0.18)",
            background: focused
              ? "rgba(139,92,246,0.07)"
              : "rgba(255,255,255,0.04)",
            color: "#F0EEFF",
            fontFamily: "'Outfit', sans-serif",
            fontSize: 15,
            padding: rightSlot ? "0 48px 0 18px" : "0 18px",
            outline: "none",
            transition: "border-color 0.2s, background 0.2s",
            boxSizing: "border-box",
            colorScheme: "dark",
          }}
          placeholder-style={{ color: "#7C7CA8" }}
        />
        {rightSlot && (
          <div
            style={{
              position: "absolute",
              right: 14,
              top: "50%",
              transform: "translateY(-50%)",
            }}
          >
            {rightSlot}
          </div>
        )}
      </div>
    </div>
  )
}

// ─── Screens ────────────────────────────────────────────────────────────────

function SplashScreen({ onDone }: { onDone: () => void }) {
  const [phase, setPhase] = useState(0) // 0=hidden 1=mark 2=wordmark 3=tagline

  useEffect(() => {
    const t1 = setTimeout(() => setPhase(1), 200)
    const t2 = setTimeout(() => setPhase(2), 700)
    const t3 = setTimeout(() => setPhase(3), 1100)
    const t4 = setTimeout(onDone, 2600)
    return () => {
      clearTimeout(t1)
      clearTimeout(t2)
      clearTimeout(t3)
      clearTimeout(t4)
    }
  }, [onDone])

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#07070F",
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        justifyContent: "center",
      }}
    >
      {/* Ambient glow */}
      <div
        style={{
          position: "absolute",
          inset: 0,
          background:
            "radial-gradient(ellipse 70% 50% at 50% 45%, rgba(139,92,246,0.18) 0%, transparent 70%)",
          pointerEvents: "none",
        }}
      />

      <div
        style={{
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          gap: 20,
        }}
      >
        {/* Mark */}
        <div
          style={{
            opacity: phase >= 1 ? 1 : 0,
            transform: phase >= 1 ? "scale(1)" : "scale(0.72)",
            transition: "all 0.55s cubic-bezier(0.22,1,0.36,1)",
          }}
        >
          <XaniMark size={88} />
        </div>

        {/* Wordmark */}
        <div
          style={{
            opacity: phase >= 2 ? 1 : 0,
            transform: phase >= 2 ? "translateY(0)" : "translateY(10px)",
            transition: "all 0.45s cubic-bezier(0.22,1,0.36,1)",
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            gap: 6,
          }}
        >
          <span
            style={{
              fontFamily: "'Outfit', sans-serif",
              fontWeight: 800,
              fontSize: 52,
              letterSpacing: "-0.04em",
              lineHeight: 1,
              background: "linear-gradient(135deg, #E2D9FF 10%, #F9D6EE 90%)",
              WebkitBackgroundClip: "text",
              WebkitTextFillColor: "transparent",
              backgroundClip: "text",
            }}
          >
            xani
          </span>
        </div>

        {/* Tagline */}
        <div
          style={{
            opacity: phase >= 3 ? 1 : 0,
            transform: phase >= 3 ? "translateY(0)" : "translateY(8px)",
            transition: "all 0.4s ease",
          }}
        >
          <span
            style={{
              fontSize: 12,
              fontWeight: 400,
              letterSpacing: "0.28em",
              color: "#4A4A72",
              textTransform: "uppercase",
            }}
          >
            Entertainment Reimagined
          </span>
        </div>
      </div>
    </div>
  )
}

// Onboarding illustration components
function IllustrationWatch() {
  return (
    <svg width="200" height="200" viewBox="0 0 200 200" fill="none">
      <defs>
        <linearGradient
          id="iw1"
          x1="0"
          y1="0"
          x2="200"
          y2="200"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#A78BFA" />
          <stop offset="1" stopColor="#F472B6" />
        </linearGradient>
        <linearGradient
          id="iw2"
          x1="0"
          y1="0"
          x2="200"
          y2="200"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#22D3EE" />
          <stop offset="1" stopColor="#8B5CF6" />
        </linearGradient>
      </defs>
      {/* Phone frame */}
      <rect
        x="54"
        y="20"
        width="92"
        height="160"
        rx="18"
        fill="#111128"
        stroke="rgba(139,92,246,0.3)"
        strokeWidth="1.5"
      />
      {/* Screen content - gradient fill */}
      <rect
        x="60"
        y="26"
        width="80"
        height="148"
        rx="13"
        fill="url(#iw2)"
        opacity="0.12"
      />
      {/* Video content strips */}
      <rect x="60" y="26" width="80" height="148" rx="13" fill="#1A1A35" />
      {/* Fake content: user avatar */}
      <circle
        cx="100"
        cy="90"
        r="28"
        fill="rgba(139,92,246,0.15)"
        stroke="rgba(139,92,246,0.3)"
        strokeWidth="1"
      />
      <circle cx="100" cy="80" r="10" fill="rgba(167,139,250,0.5)" />
      <ellipse cx="100" cy="100" rx="16" ry="8" fill="rgba(167,139,250,0.3)" />
      {/* Play indicator */}
      <polygon points="96,84 96,98 107,91" fill="white" opacity="0.9" />
      {/* Right action bar */}
      {[0, 1, 2].map((i) => (
        <g key={i} transform={`translate(126, ${108 + i * 18})`}>
          <circle r="8" fill="rgba(255,255,255,0.07)" />
          <circle r="3" fill="rgba(167,139,250,0.6)" />
        </g>
      ))}
      {/* Bottom text lines */}
      <rect
        x="66"
        y="148"
        width="48"
        height="3"
        rx="1.5"
        fill="rgba(255,255,255,0.25)"
      />
      <rect
        x="66"
        y="155"
        width="36"
        height="2"
        rx="1"
        fill="rgba(255,255,255,0.12)"
      />
      {/* Notch */}
      <rect x="88" y="27" width="24" height="4" rx="2" fill="#07070F" />
      {/* LIVE badge */}
      <rect x="64" y="30" width="26" height="12" rx="4" fill="#EC4899" />
      <text
        x="77"
        y="39"
        textAnchor="middle"
        fill="white"
        fontSize="7"
        fontFamily="Outfit"
        fontWeight="700"
      >
        LIVE
      </text>
    </svg>
  )
}

function IllustrationCreate() {
  return (
    <svg width="200" height="200" viewBox="0 0 200 200" fill="none">
      <defs>
        <linearGradient
          id="ic1"
          x1="0"
          y1="0"
          x2="200"
          y2="200"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#A78BFA" />
          <stop offset="1" stopColor="#F472B6" />
        </linearGradient>
      </defs>
      {/* Viewfinder */}
      <rect
        x="30"
        y="40"
        width="140"
        height="110"
        rx="16"
        fill="#111128"
        stroke="rgba(139,92,246,0.25)"
        strokeWidth="1.5"
      />
      {/* Viewfinder corners */}
      {[
        [36, 46],
        [36, 46],
        [154, 46],
        [36, 144],
        [154, 144],
      ].map((_, i) => null)}
      <path
        d="M46 56 L36 56 L36 46"
        stroke="url(#ic1)"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <path
        d="M154 56 L164 56 L164 46"
        stroke="url(#ic1)"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <path
        d="M46 134 L36 134 L36 144"
        stroke="url(#ic1)"
        strokeWidth="2"
        strokeLinecap="round"
      />
      <path
        d="M154 134 L164 134 L164 144"
        stroke="url(#ic1)"
        strokeWidth="2"
        strokeLinecap="round"
      />
      {/* Subject: silhouette */}
      <circle cx="100" cy="82" r="18" fill="rgba(167,139,250,0.2)" />
      <ellipse
        cx="100"
        cy="108"
        rx="28"
        ry="14"
        fill="rgba(167,139,250,0.12)"
      />
      {/* Grid overlay */}
      <line
        x1="77"
        y1="40"
        x2="77"
        y2="150"
        stroke="rgba(139,92,246,0.08)"
        strokeWidth="1"
      />
      <line
        x1="123"
        y1="40"
        x2="123"
        y2="150"
        stroke="rgba(139,92,246,0.08)"
        strokeWidth="1"
      />
      <line
        x1="30"
        y1="77"
        x2="170"
        y2="77"
        stroke="rgba(139,92,246,0.08)"
        strokeWidth="1"
      />
      <line
        x1="30"
        y1="113"
        x2="170"
        y2="113"
        stroke="rgba(139,92,246,0.08)"
        strokeWidth="1"
      />
      {/* Bottom controls */}
      <rect x="30" y="158" width="140" height="34" rx="10" fill="#111128" />
      {/* Filter dots */}
      {[54, 78, 100, 122, 146].map((x, i) => (
        <circle
          key={i}
          cx={x}
          cy="175"
          r={i === 2 ? 9 : 7}
          fill={i === 2 ? "url(#ic1)" : "rgba(255,255,255,0.08)"}
          stroke={i === 2 ? "none" : "rgba(139,92,246,0.2)"}
          strokeWidth="1"
        />
      ))}
      {/* Record button */}
      <circle cx="100" cy="175" r="9" fill="url(#ic1)" />
      <circle cx="100" cy="175" r="5" fill="white" />
      {/* Flash icon */}
      <path
        d="M158 166 L155 174 L159 174 L156 182"
        stroke="#F59E0B"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

function IllustrationEarn() {
  return (
    <svg width="200" height="200" viewBox="0 0 200 200" fill="none">
      <defs>
        <linearGradient
          id="ie1"
          x1="0"
          y1="0"
          x2="200"
          y2="200"
          gradientUnits="userSpaceOnUse"
        >
          <stop stopColor="#A78BFA" />
          <stop offset="1" stopColor="#F472B6" />
        </linearGradient>
      </defs>
      {/* Central coin */}
      <circle
        cx="100"
        cy="105"
        r="42"
        fill="rgba(251,191,36,0.08)"
        stroke="rgba(251,191,36,0.3)"
        strokeWidth="1.5"
      />
      <circle
        cx="100"
        cy="105"
        r="32"
        fill="#1A1510"
        stroke="rgba(251,191,36,0.5)"
        strokeWidth="1.5"
      />
      <text
        x="100"
        y="114"
        textAnchor="middle"
        fill="#FCD34D"
        fontSize="26"
        fontFamily="Outfit"
        fontWeight="800"
      >
        ¥
      </text>
      {/* Gift box */}
      <rect
        x="36"
        y="128"
        width="32"
        height="28"
        rx="5"
        fill="#1E1A35"
        stroke="rgba(139,92,246,0.4)"
        strokeWidth="1"
      />
      <rect
        x="36"
        y="120"
        width="32"
        height="10"
        rx="3"
        fill="rgba(167,139,250,0.2)"
        stroke="rgba(139,92,246,0.4)"
        strokeWidth="1"
      />
      <line
        x1="52"
        y1="120"
        x2="52"
        y2="156"
        stroke="rgba(167,139,250,0.5)"
        strokeWidth="1.5"
      />
      <path
        d="M52 120 C52 115 44 112 44 116 C44 120 52 120 52 120"
        stroke="rgba(167,139,250,0.7)"
        strokeWidth="1.5"
        fill="none"
      />
      <path
        d="M52 120 C52 115 60 112 60 116 C60 120 52 120 52 120"
        stroke="rgba(167,139,250,0.7)"
        strokeWidth="1.5"
        fill="none"
      />
      {/* Crown */}
      <path
        d="M130 134 L134 120 L140 128 L146 116 L152 128 L158 120 L162 134 Z"
        fill="rgba(251,191,36,0.15)"
        stroke="#FCD34D"
        strokeWidth="1.5"
        strokeLinejoin="round"
      />
      {/* Stars */}
      {[
        [68, 56, 0.9],
        [148, 62, 0.7],
        [40, 90, 0.5],
        [164, 98, 0.6],
        [90, 36, 0.8],
      ].map(([x, y, o], i) => (
        <g key={i} transform={`translate(${x},${y})`}>
          <path
            d="M0,-5 L1.2,-1.5 L5,-1.5 L2,0.8 L3.1,4.8 L0,2.5 L-3.1,4.8 L-2,0.8 L-5,-1.5 L-1.2,-1.5 Z"
            fill="#FCD34D"
            opacity={o as number}
            transform="scale(0.7)"
          />
        </g>
      ))}
      {/* Floating coins */}
      {[
        [72, 72],
        [148, 88],
        [58, 145],
      ].map(([x, y], i) => (
        <circle
          key={i}
          cx={x}
          cy={y}
          r="7"
          fill="rgba(251,191,36,0.15)"
          stroke="rgba(251,191,36,0.4)"
          strokeWidth="1"
        />
      ))}
    </svg>
  )
}

const SLIDES = [
  {
    illustration: <IllustrationWatch />,
    tag: "WATCH",
    title: "Stories that\nmove you",
    body: "Discover short videos, live streams and creator content tailored to your taste.",
    accent: "#22D3EE",
  },
  {
    illustration: <IllustrationCreate />,
    tag: "CREATE",
    title: "Your stage,\nyour rules",
    body: "Go live, post clips, share stories. Build an audience on your own terms.",
    accent: "#A78BFA",
  },
  {
    illustration: <IllustrationEarn />,
    tag: "EARN",
    title: "Passion\nthat pays",
    body: "Receive gifts, unlock rewards, and turn creativity into real earnings.",
    accent: "#FCD34D",
  },
]

function OnboardingScreen({ onDone }: { onDone: () => void }) {
  const [index, setIndex] = useState(0)
  const [entering, setEntering] = useState(true)
  const slide = SLIDES[index]

  function advance() {
    if (index < SLIDES.length - 1) {
      setEntering(false)
      setTimeout(() => {
        setIndex((i) => i + 1)
        setEntering(true)
      }, 180)
    } else {
      onDone()
    }
  }

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#07070F",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Skip */}
      <div
        style={{
          display: "flex",
          justifyContent: "flex-end",
          padding: "56px 24px 0",
        }}
      >
        <button
          onClick={onDone}
          style={{
            background: "rgba(255,255,255,0.06)",
            border: "1px solid rgba(139,92,246,0.2)",
            borderRadius: 20,
            padding: "6px 16px",
            color: "#7C7CA8",
            fontFamily: "'Outfit', sans-serif",
            fontSize: 13,
            fontWeight: 500,
            cursor: "pointer",
          }}
        >
          Skip
        </button>
      </div>

      {/* Illustration */}
      <div
        style={{
          flex: 1,
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          opacity: entering ? 1 : 0,
          transform: entering ? "scale(1)" : "scale(0.94)",
          transition: "all 0.3s cubic-bezier(0.22,1,0.36,1)",
        }}
      >
        {slide.illustration}
      </div>

      {/* Text block */}
      <div
        style={{
          padding: "0 32px",
          opacity: entering ? 1 : 0,
          transform: entering ? "translateY(0)" : "translateY(12px)",
          transition: "all 0.35s cubic-bezier(0.22,1,0.36,1) 0.06s",
        }}
      >
        <div
          style={{
            display: "inline-block",
            fontSize: 10,
            fontWeight: 700,
            letterSpacing: "0.22em",
            color: slide.accent,
            marginBottom: 12,
            padding: "4px 10px",
            borderRadius: 20,
            background: `rgba(${
              slide.accent === "#22D3EE"
                ? "34,211,238"
                : slide.accent === "#A78BFA"
                  ? "167,139,250"
                  : "252,211,77"
            },0.1)`,
            border: `1px solid rgba(${
              slide.accent === "#22D3EE"
                ? "34,211,238"
                : slide.accent === "#A78BFA"
                  ? "167,139,250"
                  : "252,211,77"
            },0.25)`,
          }}
        >
          {slide.tag}
        </div>
        <h1
          style={{
            fontFamily: "'Fraunces', Georgia, serif",
            fontSize: 38,
            fontWeight: 700,
            lineHeight: 1.08,
            color: "#F0EEFF",
            margin: "0 0 12px",
            whiteSpace: "pre-line",
          }}
        >
          {slide.title}
        </h1>
        <p
          style={{
            fontSize: 15,
            color: "#7C7CA8",
            lineHeight: 1.65,
            margin: 0,
            fontWeight: 300,
            maxWidth: 290,
          }}
        >
          {slide.body}
        </p>
      </div>

      {/* Controls */}
      <div
        style={{
          padding: "28px 32px 52px",
          display: "flex",
          flexDirection: "column",
          gap: 20,
        }}
      >
        {/* Dots */}
        <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
          {SLIDES.map((_, i) => (
            <button
              key={i}
              onClick={() => {
                setEntering(false)
                setTimeout(() => {
                  setIndex(i)
                  setEntering(true)
                }, 180)
              }}
              style={{
                background: "none",
                border: "none",
                cursor: "pointer",
                padding: 0,
              }}
            >
              <div
                style={{
                  height: 4,
                  borderRadius: 2,
                  width: i === index ? 28 : 6,
                  background:
                    i === index
                      ? "linear-gradient(90deg,#8B5CF6,#EC4899)"
                      : "rgba(139,92,246,0.2)",
                  transition: "all 0.3s ease",
                }}
              />
            </button>
          ))}
        </div>
        <Btn onClick={advance}>
          {index < SLIDES.length - 1 ? "Continue" : "Get started"}
        </Btn>
      </div>
    </div>
  )
}

function AuthChoiceScreen({
  onSignup,
  onLogin,
}: {
  onSignup: () => void
  onLogin: () => void
}) {
  const outlineBtn = (
    label: string,
    icon: React.ReactNode,
    onClick?: () => void,
  ) => (
    <button
      key={label}
      onClick={onClick}
      style={{
        width: "100%",
        height: 52,
        borderRadius: 6,
        background: "#fff",
        border: "1.5px solid #DBDBDB",
        display: "flex",
        alignItems: "center",
        cursor: "pointer",
        fontFamily: "'Outfit', sans-serif",
        fontSize: 15,
        fontWeight: 500,
        color: "#111",
        position: "relative",
        padding: "0 16px",
      }}
    >
      <span
        style={{
          position: "absolute",
          left: 16,
          display: "flex",
          alignItems: "center",
        }}
      >
        {icon}
      </span>
      <span style={{ flex: 1, textAlign: "center" }}>{label}</span>
    </button>
  )

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Help */}
      <div
        style={{
          display: "flex",
          justifyContent: "flex-end",
          padding: "52px 20px 0",
        }}
      >
        <button
          style={{
            width: 30,
            height: 30,
            borderRadius: 15,
            border: "1.5px solid #D0D0D0",
            background: "transparent",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            cursor: "pointer",
          }}
        >
          <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
            <circle cx="7" cy="7" r="6" stroke="#888" strokeWidth="1.3" />
            <path
              d="M5.5 5.3C5.5 4.45 6.17 3.8 7 3.8s1.5.65 1.5 1.5c0 .7-.45 1.15-1 1.4-.4.18-.5.4-.5.8"
              stroke="#888"
              strokeWidth="1.3"
              strokeLinecap="round"
            />
            <circle cx="7" cy="10" r=".7" fill="#888" />
          </svg>
        </button>
      </div>

      {/* Main content */}
      <div
        style={{
          flex: 1,
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          padding: "20px 32px 0",
        }}
      >
        {/* Logo mark */}
        <div className="animate-scale-in" style={{ marginBottom: 20 }}>
          <XaniMark size={68} />
        </div>

        {/* Title */}
        <h1
          className="animate-slide-up stagger-1"
          style={{
            fontFamily: "'Outfit', sans-serif",
            fontWeight: 700,
            fontSize: 28,
            color: "#111",
            textAlign: "center",
            margin: "0 0 10px",
            letterSpacing: "-0.02em",
          }}
        >
          Log in to Xani
        </h1>
        <p
          className="animate-slide-up stagger-2"
          style={{
            fontSize: 14,
            color: "#888",
            textAlign: "center",
            margin: "0 0 32px",
            lineHeight: 1.55,
            maxWidth: 260,
          }}
        >
          Watch videos, go LIVE, and connect with millions of creators.
        </p>

        {/* Buttons */}
        <div
          className="animate-slide-up stagger-3"
          style={{
            width: "100%",
            display: "flex",
            flexDirection: "column",
            gap: 10,
          }}
        >
          {/* Primary: Email */}
          <button
            onClick={onSignup}
            style={{
              width: "100%",
              height: 52,
              borderRadius: 6,
              border: "none",
              background: "linear-gradient(135deg, #8B5CF6 0%, #EC4899 100%)",
              display: "flex",
              alignItems: "center",
              cursor: "pointer",
              fontFamily: "'Outfit', sans-serif",
              fontSize: 15,
              fontWeight: 600,
              color: "#fff",
              position: "relative",
              padding: "0 16px",
              boxShadow: "0 4px 20px rgba(139,92,246,0.3)",
            }}
          >
            <span
              style={{
                position: "absolute",
                left: 16,
                display: "flex",
                alignItems: "center",
              }}
            >
              <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                <rect
                  x="2"
                  y="4"
                  width="16"
                  height="12"
                  rx="3"
                  stroke="white"
                  strokeWidth="1.5"
                />
                <path
                  d="M2 7.5l7.2 5a1.4 1.4 0 001.6 0L18 7.5"
                  stroke="white"
                  strokeWidth="1.5"
                />
              </svg>
            </span>
            <span style={{ flex: 1, textAlign: "center" }}>
              Continue with Email
            </span>
          </button>

          {/* Google */}
          {outlineBtn(
            "Continue with Google",
            <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
              <path
                d="M19.6 10.23c0-.68-.06-1.36-.18-2H10v3.79h5.44a4.65 4.65 0 01-2.02 3.05v2.53h3.27c1.91-1.76 3.01-4.36 3.01-7.37z"
                fill="#4285F4"
              />
              <path
                d="M10 20c2.7 0 4.97-.9 6.62-2.4l-3.27-2.53c-.9.6-2.06.96-3.35.96-2.58 0-4.77-1.74-5.55-4.08H1.07v2.61A9.99 9.99 0 0010 20z"
                fill="#34A853"
              />
              <path
                d="M4.45 11.95A6.01 6.01 0 014.14 10c0-.68.12-1.34.31-1.95V5.44H1.07A9.99 9.99 0 000 10c0 1.61.39 3.13 1.07 4.56l3.38-2.61z"
                fill="#FBBC05"
              />
              <path
                d="M10 3.97c1.47 0 2.79.5 3.83 1.5l2.87-2.87C14.96.99 12.69 0 10 0A9.99 9.99 0 001.07 5.44l3.38 2.61C5.23 5.71 7.42 3.97 10 3.97z"
                fill="#EA4335"
              />
            </svg>,
          )}

          {/* Apple */}
          {outlineBtn(
            "Continue with Apple",
            <svg width="18" height="20" viewBox="0 0 18 20" fill="none">
              <path
                d="M14.95 10.63c-.02-2.3 1.88-3.4 1.97-3.46-1.08-1.58-2.76-1.8-3.36-1.82-1.43-.15-2.8.84-3.53.84-.73 0-1.85-.82-3.04-.8-1.56.02-3 .91-3.8 2.3-1.63 2.82-.42 6.99 1.17 9.28.78 1.12 1.7 2.38 2.9 2.34 1.17-.05 1.61-.75 3.03-.75 1.41 0 1.81.75 3.04.73 1.26-.02 2.06-1.14 2.83-2.27a10.3 10.3 0 001.27-2.62c-.03-.01-2.44-.93-2.48-3.77zM12.57 3.52C13.24 2.71 13.7 1.6 13.57.46c-.99.04-2.2.66-2.91 1.47-.64.72-1.2 1.88-1.05 2.99 1.1.08 2.23-.56 2.96-1.4z"
                fill="#111"
              />
            </svg>,
          )}

          {/* Facebook */}
          {outlineBtn(
            "Continue with Facebook",
            <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
              <path
                d="M20 10C20 4.477 15.523 0 10 0S0 4.477 0 10c0 4.991 3.657 9.128 8.438 9.878V12.89H5.898V10h2.54V7.797c0-2.506 1.492-3.89 3.777-3.89 1.094 0 2.238.195 2.238.195v2.46h-1.26c-1.243 0-1.63.771-1.63 1.562V10h2.773l-.443 2.89h-2.33v6.988C16.343 19.128 20 14.991 20 10z"
                fill="#1877F2"
              />
            </svg>,
          )}
        </div>

        {/* More options */}
        <div style={{ marginTop: 24 }}>
          <svg width="16" height="10" viewBox="0 0 16 10" fill="none">
            <path
              d="M1 1l7 7 7-7"
              stroke="#BBBBBE"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </div>
      </div>

      {/* Bottom */}
      <div
        style={{
          padding: "16px 32px 36px",
          display: "flex",
          flexDirection: "column",
          gap: 16,
        }}
      >
        <p
          style={{
            fontSize: 11,
            color: "#AAAAAA",
            textAlign: "center",
            margin: 0,
            lineHeight: 1.7,
          }}
        >
          By continuing, you agree to our{" "}
          <span
            style={{
              color: "#555",
              textDecoration: "underline",
              cursor: "pointer",
            }}
          >
            Terms of Service
          </span>{" "}
          and acknowledge that you have read our{" "}
          <span
            style={{
              color: "#555",
              textDecoration: "underline",
              cursor: "pointer",
            }}
          >
            Privacy Policy
          </span>{" "}
          to learn how we collect, use, and share your data.
        </p>
        <p style={{ textAlign: "center", margin: 0, fontSize: 14 }}>
          <span style={{ color: "#555" }}>Don't have an account? </span>
          <button
            onClick={onSignup}
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              fontSize: 14,
              fontWeight: 700,
              color: "#8B5CF6",
              fontFamily: "'Outfit', sans-serif",
              padding: 0,
            }}
          >
            Sign up
          </button>
        </p>
      </div>
    </div>
  )
}

function SignupScreen({
  onBack,
  onVerify,
}: {
  onBack: () => void
  onVerify: () => void
}) {
  const [form, setForm] = useState({
    name: "",
    email: "",
    password: "",
    dob: "",
  })
  const [focused, setFocused] = useState<string | null>(null)
  const [showPw, setShowPw] = useState(false)

  const valid =
    form.name.length >= 2 &&
    form.email.includes("@") &&
    form.password.length >= 6

  const pwStrength =
    form.password.length === 0
      ? -1
      : form.password.length < 4
        ? 0
        : form.password.length < 8
          ? 1
          : 2
  const pwColors = ["#EC4899", "#F59E0B", "#34D399"]
  const pwLabels = ["Weak", "Fair", "Strong"]

  const eyeBtn = (
    <button
      onClick={() => setShowPw((v) => !v)}
      style={{
        background: "none",
        border: "none",
        cursor: "pointer",
        display: "flex",
        alignItems: "center",
        color: "#7C7CA8",
        padding: 0,
      }}
    >
      {showPw ? (
        <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
          <path
            d="M2 2L18 18M8.5 8.6A2.5 2.5 0 0011.4 11.5M6 5.4C4 6.8 2.4 8.2 1 10c2 3.6 5.5 6 9 6 1.6 0 3.2-.5 4.6-1.4M9 4.1C9.3 4 9.7 4 10 4c3.5 0 7 2.4 9 6-0.6 1.1-1.4 2.2-2.4 3"
            stroke="currentColor"
            strokeWidth="1.4"
            strokeLinecap="round"
          />
        </svg>
      ) : (
        <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
          <ellipse
            cx="10"
            cy="10"
            rx="3.5"
            ry="2.5"
            stroke="currentColor"
            strokeWidth="1.4"
          />
          <path
            d="M1 10C3 6.4 6.5 4 10 4s7 2.4 9 6c-2 3.6-5.5 6-9 6s-7-2.4-9-6z"
            stroke="currentColor"
            strokeWidth="1.4"
            strokeLinejoin="round"
          />
        </svg>
      )}
    </button>
  )

  const lightInput = (isFocused: boolean): React.CSSProperties => ({
    width: "100%",
    height: 52,
    borderRadius: 6,
    boxSizing: "border-box" as const,
    border: isFocused ? "1.5px solid #8B5CF6" : "1.5px solid #DBDBDB",
    background: "#FAFAFA",
    color: "#111",
    fontFamily: "'Outfit', sans-serif",
    fontSize: 15,
    padding: "0 16px",
    outline: "none",
    transition: "border-color 0.2s",
  })

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          padding: "52px 20px 0",
        }}
      >
        <button
          onClick={onBack}
          style={{
            width: 36,
            height: 36,
            borderRadius: 18,
            border: "1.5px solid #D0D0D0",
            background: "transparent",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            cursor: "pointer",
          }}
        >
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
            <path
              d="M10 3L5 8L10 13"
              stroke="#333"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
      </div>

      {/* Logo + Title */}
      <div
        style={{
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          padding: "20px 32px 0",
        }}
      >
        <div className="animate-scale-in" style={{ marginBottom: 16 }}>
          <XaniMark size={56} />
        </div>
        <h1
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
            fontSize: 26,
            color: "#111",
            margin: "0 0 6px",
            letterSpacing: "-0.02em",
          }}
        >
          Create your account
        </h1>
        <p
          style={{
            fontSize: 13,
            color: "#999",
            margin: "0 0 4px",
            textAlign: "center",
          }}
        >
          Step 1 of 2 · Basic info
        </p>
        {/* Progress */}
        <div
          style={{
            width: "100%",
            maxWidth: 280,
            height: 3,
            borderRadius: 2,
            background: "#EBEBEB",
            marginTop: 12,
            overflow: "hidden",
          }}
        >
          <div
            style={{
              height: "100%",
              width: "50%",
              borderRadius: 2,
              background: "linear-gradient(90deg,#8B5CF6,#EC4899)",
            }}
          />
        </div>
      </div>

      {/* Form */}
      <div
        style={{
          flex: 1,
          padding: "24px 28px 0",
          display: "flex",
          flexDirection: "column",
          gap: 12,
          overflowY: "auto",
        }}
      >
        <div className="animate-slide-up stagger-1">
          <input
            placeholder="Display name"
            value={form.name}
            onFocus={() => setFocused("name")}
            onBlur={() => setFocused(null)}
            onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
            style={lightInput(focused === "name")}
          />
        </div>

        <div className="animate-slide-up stagger-2">
          <input
            placeholder="Email address"
            type="email"
            value={form.email}
            onFocus={() => setFocused("email")}
            onBlur={() => setFocused(null)}
            onChange={(e) => setForm((f) => ({ ...f, email: e.target.value }))}
            style={lightInput(focused === "email")}
          />
        </div>

        <div
          className="animate-slide-up stagger-3"
          style={{ position: "relative" }}
        >
          <input
            placeholder="Password (at least 6 characters)"
            type={showPw ? "text" : "password"}
            value={form.password}
            onFocus={() => setFocused("pw")}
            onBlur={() => setFocused(null)}
            onChange={(e) =>
              setForm((f) => ({ ...f, password: e.target.value }))
            }
            style={{ ...lightInput(focused === "pw"), paddingRight: 44 }}
          />
          <button
            onClick={() => setShowPw((v) => !v)}
            style={{
              position: "absolute",
              right: 14,
              top: "50%",
              transform: "translateY(-50%)",
              background: "none",
              border: "none",
              cursor: "pointer",
              color: "#AAAAAA",
              display: "flex",
              alignItems: "center",
            }}
          >
            {showPw ? (
              <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                <path
                  d="M2 2L18 18M8.5 8.6A2.5 2.5 0 0011.4 11.5M6 5.4C4 6.8 2.4 8.2 1 10c2 3.6 5.5 6 9 6 1.6 0 3.2-.5 4.6-1.4"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinecap="round"
                />
              </svg>
            ) : (
              <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                <ellipse
                  cx="10"
                  cy="10"
                  rx="3.5"
                  ry="2.5"
                  stroke="currentColor"
                  strokeWidth="1.4"
                />
                <path
                  d="M1 10C3 6.4 6.5 4 10 4s7 2.4 9 6c-2 3.6-5.5 6-9 6s-7-2.4-9-6z"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinejoin="round"
                />
              </svg>
            )}
          </button>
          {pwStrength >= 0 && (
            <div
              style={{
                display: "flex",
                gap: 4,
                alignItems: "center",
                marginTop: 6,
              }}
            >
              {[0, 1, 2].map((i) => (
                <div
                  key={i}
                  style={{
                    flex: 1,
                    height: 3,
                    borderRadius: 2,
                    background:
                      i <= pwStrength ? pwColors[pwStrength] : "#EBEBEB",
                    transition: "background 0.3s",
                  }}
                />
              ))}
              <span
                style={{
                  fontSize: 11,
                  marginLeft: 4,
                  fontWeight: 600,
                  color: pwColors[Math.max(0, pwStrength)],
                }}
              >
                {pwLabels[Math.max(0, pwStrength)]}
              </span>
            </div>
          )}
        </div>

        <div className="animate-slide-up stagger-4">
          <input
            type="date"
            value={form.dob}
            onFocus={() => setFocused("dob")}
            onBlur={() => setFocused(null)}
            onChange={(e) => setForm((f) => ({ ...f, dob: e.target.value }))}
            style={{ ...lightInput(focused === "dob"), colorScheme: "light" }}
          />
        </div>
      </div>

      {/* CTA */}
      <div
        style={{
          padding: "20px 28px 40px",
          display: "flex",
          flexDirection: "column",
          gap: 14,
        }}
      >
        <button
          onClick={onVerify}
          disabled={!valid}
          style={{
            width: "100%",
            height: 52,
            borderRadius: 6,
            border: "none",
            background: valid
              ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
              : "#E5E5E5",
            color: valid ? "#fff" : "#AAAAAA",
            fontFamily: "'Outfit',sans-serif",
            fontSize: 15,
            fontWeight: 600,
            cursor: valid ? "pointer" : "default",
            boxShadow: valid ? "0 4px 18px rgba(139,92,246,0.28)" : "none",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            gap: 8,
            transition: "all 0.2s",
          }}
        >
          Continue
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
            <path
              d="M3 8h10M9 4l4 4-4 4"
              stroke="currentColor"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <p
          style={{
            textAlign: "center",
            margin: 0,
            fontSize: 14,
            color: "#555",
          }}
        >
          Already have an account?{" "}
          <button
            onClick={onBack}
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              fontSize: 14,
              fontWeight: 700,
              color: "#8B5CF6",
              fontFamily: "'Outfit',sans-serif",
              padding: 0,
            }}
          >
            Log in
          </button>
        </p>
      </div>
    </div>
  )
}

function LoginScreen({
  onBack,
  onSuccess,
}: {
  onBack: () => void
  onSuccess: () => void
}) {
  const [form, setForm] = useState({ email: "", password: "" })
  const [focused, setFocused] = useState<string | null>(null)
  const [showPw, setShowPw] = useState(false)
  const [loading, setLoading] = useState(false)

  const valid = form.email.length > 3 && form.password.length >= 6

  function login() {
    if (!valid) return
    setLoading(true)
    setTimeout(() => {
      setLoading(false)
      onSuccess()
    }, 1300)
  }

  const eyeBtn = (
    <button
      onClick={() => setShowPw((v) => !v)}
      style={{
        background: "none",
        border: "none",
        cursor: "pointer",
        display: "flex",
        alignItems: "center",
        color: "#7C7CA8",
        padding: 0,
      }}
    >
      {showPw ? (
        <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
          <path
            d="M2 2L18 18M8.5 8.6A2.5 2.5 0 0011.4 11.5M6 5.4C4 6.8 2.4 8.2 1 10c2 3.6 5.5 6 9 6 1.6 0 3.2-.5 4.6-1.4M9 4.1C9.3 4 9.7 4 10 4c3.5 0 7 2.4 9 6-0.6 1.1-1.4 2.2-2.4 3"
            stroke="currentColor"
            strokeWidth="1.4"
            strokeLinecap="round"
          />
        </svg>
      ) : (
        <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
          <ellipse
            cx="10"
            cy="10"
            rx="3.5"
            ry="2.5"
            stroke="currentColor"
            strokeWidth="1.4"
          />
          <path
            d="M1 10C3 6.4 6.5 4 10 4s7 2.4 9 6c-2 3.6-5.5 6-9 6s-7-2.4-9-6z"
            stroke="currentColor"
            strokeWidth="1.4"
            strokeLinejoin="round"
          />
        </svg>
      )}
    </button>
  )

  const socialBtn = (label: string, icon: React.ReactNode) => (
    <button
      key={label}
      style={{
        flex: 1,
        height: 52,
        borderRadius: 16,
        background: "rgba(255,255,255,0.05)",
        border: "1px solid rgba(139,92,246,0.18)",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        gap: 8,
        color: "#C4B5FD",
        fontFamily: "'Outfit',sans-serif",
        fontSize: 13,
        fontWeight: 500,
        cursor: "pointer",
        transition: "background 0.15s ease",
      }}
    >
      {icon}
      <span>{label}</span>
    </button>
  )

  const lightInput: React.CSSProperties = {
    width: "100%",
    height: 52,
    borderRadius: 6,
    boxSizing: "border-box",
    border:
      focused === "email" || focused === "pw"
        ? "1.5px solid #8B5CF6"
        : "1.5px solid #DBDBDB",
    background: "#FAFAFA",
    color: "#111",
    fontFamily: "'Outfit', sans-serif",
    fontSize: 15,
    padding: "0 44px 0 16px",
    outline: "none",
    transition: "border-color 0.2s",
  }

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          padding: "52px 20px 0",
        }}
      >
        <button
          onClick={onBack}
          style={{
            width: 36,
            height: 36,
            borderRadius: 18,
            border: "1.5px solid #D0D0D0",
            background: "transparent",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            cursor: "pointer",
          }}
        >
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
            <path
              d="M10 3L5 8L10 13"
              stroke="#333"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
      </div>

      {/* Logo + Title */}
      <div
        style={{
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          padding: "24px 32px 0",
        }}
      >
        <div className="animate-scale-in" style={{ marginBottom: 18 }}>
          <XaniMark size={60} />
        </div>
        <h1
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
            fontSize: 26,
            color: "#111",
            margin: "0 0 6px",
            letterSpacing: "-0.02em",
          }}
        >
          Log in to Xani
        </h1>
        <p
          style={{
            fontSize: 13,
            color: "#999",
            margin: "0 0 28px",
            textAlign: "center",
          }}
        >
          Enter your details to continue
        </p>
      </div>

      {/* Form */}
      <div
        style={{
          flex: 1,
          padding: "0 28px",
          display: "flex",
          flexDirection: "column",
          gap: 12,
        }}
      >
        <div
          className="animate-slide-up stagger-1"
          style={{ position: "relative" }}
        >
          <input
            type="email"
            placeholder="Email or phone"
            value={form.email}
            onFocus={() => setFocused("email")}
            onBlur={() => setFocused(null)}
            onChange={(e) => setForm((f) => ({ ...f, email: e.target.value }))}
            style={{
              ...lightInput,
              border:
                focused === "email"
                  ? "1.5px solid #8B5CF6"
                  : "1.5px solid #DBDBDB",
            }}
          />
        </div>

        <div
          className="animate-slide-up stagger-2"
          style={{ position: "relative" }}
        >
          <input
            type={showPw ? "text" : "password"}
            placeholder="Password"
            value={form.password}
            onFocus={() => setFocused("pw")}
            onBlur={() => setFocused(null)}
            onChange={(e) =>
              setForm((f) => ({ ...f, password: e.target.value }))
            }
            style={{
              ...lightInput,
              border:
                focused === "pw"
                  ? "1.5px solid #8B5CF6"
                  : "1.5px solid #DBDBDB",
            }}
          />
          <button
            onClick={() => setShowPw((v) => !v)}
            style={{
              position: "absolute",
              right: 14,
              top: "50%",
              transform: "translateY(-50%)",
              background: "none",
              border: "none",
              cursor: "pointer",
              color: "#AAAAAA",
              display: "flex",
              alignItems: "center",
            }}
          >
            {showPw ? (
              <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                <path
                  d="M2 2L18 18M8.5 8.6A2.5 2.5 0 0011.4 11.5M6 5.4C4 6.8 2.4 8.2 1 10c2 3.6 5.5 6 9 6 1.6 0 3.2-.5 4.6-1.4M9 4.1C9.3 4 9.7 4 10 4c3.5 0 7 2.4 9 6-0.6 1.1-1.4 2.2-2.4 3"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinecap="round"
                />
              </svg>
            ) : (
              <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                <ellipse
                  cx="10"
                  cy="10"
                  rx="3.5"
                  ry="2.5"
                  stroke="currentColor"
                  strokeWidth="1.4"
                />
                <path
                  d="M1 10C3 6.4 6.5 4 10 4s7 2.4 9 6c-2 3.6-5.5 6-9 6s-7-2.4-9-6z"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinejoin="round"
                />
              </svg>
            )}
          </button>
        </div>

        <div
          className="animate-slide-up stagger-2"
          style={{ display: "flex", justifyContent: "flex-end" }}
        >
          <button
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              fontSize: 13,
              fontWeight: 600,
              color: "#8B5CF6",
              fontFamily: "'Outfit',sans-serif",
            }}
          >
            Forgot password?
          </button>
        </div>

        {/* Sign in button */}
        <div className="animate-slide-up stagger-3">
          <button
            onClick={login}
            disabled={!valid}
            style={{
              width: "100%",
              height: 52,
              borderRadius: 6,
              border: "none",
              background: valid
                ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                : "#E5E5E5",
              color: valid ? "#fff" : "#AAAAAA",
              fontFamily: "'Outfit',sans-serif",
              fontSize: 15,
              fontWeight: 600,
              cursor: valid ? "pointer" : "default",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              boxShadow: valid ? "0 4px 18px rgba(139,92,246,0.28)" : "none",
              transition: "all 0.2s",
            }}
          >
            {loading ? (
              <svg
                className="animate-spin"
                width="20"
                height="20"
                viewBox="0 0 20 20"
                fill="none"
              >
                <circle
                  cx="10"
                  cy="10"
                  r="8"
                  stroke="rgba(255,255,255,0.3)"
                  strokeWidth="2"
                />
                <path
                  d="M10 2a8 8 0 018 8"
                  stroke="white"
                  strokeWidth="2"
                  strokeLinecap="round"
                />
              </svg>
            ) : (
              "Log in"
            )}
          </button>
        </div>

        {/* Divider */}
        <div
          className="animate-slide-up stagger-3"
          style={{ display: "flex", alignItems: "center", gap: 12 }}
        >
          <div style={{ flex: 1, height: 1, background: "#E8E8E8" }} />
          <span style={{ fontSize: 12, color: "#AAAAAA" }}>or</span>
          <div style={{ flex: 1, height: 1, background: "#E8E8E8" }} />
        </div>

        {/* Social row */}
        <div
          className="animate-slide-up stagger-4"
          style={{ display: "flex", gap: 10 }}
        >
          {[
            {
              label: "Google",
              icon: (
                <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                  <path
                    d="M19.6 10.23c0-.68-.06-1.36-.18-2H10v3.79h5.44a4.65 4.65 0 01-2.02 3.05v2.53h3.27c1.91-1.76 3.01-4.36 3.01-7.37z"
                    fill="#4285F4"
                  />
                  <path
                    d="M10 20c2.7 0 4.97-.9 6.62-2.4l-3.27-2.53c-.9.6-2.06.96-3.35.96-2.58 0-4.77-1.74-5.55-4.08H1.07v2.61A9.99 9.99 0 0010 20z"
                    fill="#34A853"
                  />
                  <path
                    d="M4.45 11.95A6.01 6.01 0 014.14 10c0-.68.12-1.34.31-1.95V5.44H1.07A9.99 9.99 0 000 10c0 1.61.39 3.13 1.07 4.56l3.38-2.61z"
                    fill="#FBBC05"
                  />
                  <path
                    d="M10 3.97c1.47 0 2.79.5 3.83 1.5l2.87-2.87C14.96.99 12.69 0 10 0A9.99 9.99 0 001.07 5.44l3.38 2.61C5.23 5.71 7.42 3.97 10 3.97z"
                    fill="#EA4335"
                  />
                </svg>
              ),
            },
            {
              label: "Apple",
              icon: (
                <svg width="18" height="20" viewBox="0 0 18 20" fill="none">
                  <path
                    d="M14.95 10.63c-.02-2.3 1.88-3.4 1.97-3.46-1.08-1.58-2.76-1.8-3.36-1.82-1.43-.15-2.8.84-3.53.84-.73 0-1.85-.82-3.04-.8-1.56.02-3 .91-3.8 2.3-1.63 2.82-.42 6.99 1.17 9.28.78 1.12 1.7 2.38 2.9 2.34 1.17-.05 1.61-.75 3.03-.75 1.41 0 1.81.75 3.04.73 1.26-.02 2.06-1.14 2.83-2.27a10.3 10.3 0 001.27-2.62c-.03-.01-2.44-.93-2.48-3.77zM12.57 3.52C13.24 2.71 13.7 1.6 13.57.46c-.99.04-2.2.66-2.91 1.47-.64.72-1.2 1.88-1.05 2.99 1.1.08 2.23-.56 2.96-1.4z"
                    fill="#111"
                  />
                </svg>
              ),
            },
            {
              label: "Facebook",
              icon: (
                <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                  <path
                    d="M20 10C20 4.477 15.523 0 10 0S0 4.477 0 10c0 4.991 3.657 9.128 8.438 9.878V12.89H5.898V10h2.54V7.797c0-2.506 1.492-3.89 3.777-3.89 1.094 0 2.238.195 2.238.195v2.46h-1.26c-1.243 0-1.63.771-1.63 1.562V10h2.773l-.443 2.89h-2.33v6.988C16.343 19.128 20 14.991 20 10z"
                    fill="#1877F2"
                  />
                </svg>
              ),
            },
          ].map(({ label, icon }) => (
            <button
              key={label}
              style={{
                flex: 1,
                height: 48,
                borderRadius: 6,
                border: "1.5px solid #DBDBDB",
                background: "#fff",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                cursor: "pointer",
                gap: 0,
              }}
              title={label}
            >
              {icon}
            </button>
          ))}
        </div>
      </div>

      {/* Bottom */}
      <div style={{ padding: "20px 28px 40px", textAlign: "center" }}>
        <p style={{ fontSize: 14, margin: 0, color: "#555" }}>
          Don't have an account?{" "}
          <button
            onClick={onBack}
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              fontSize: 14,
              fontWeight: 700,
              color: "#8B5CF6",
              fontFamily: "'Outfit',sans-serif",
              padding: 0,
            }}
          >
            Sign up
          </button>
        </p>
      </div>
    </div>
  )
}

function OtpScreen({ onDone }: { onDone: () => void }) {
  const [digits, setDigits] = useState(["", "", "", "", "", ""])
  const [verified, setVerified] = useState(false)
  const [timer, setTimer] = useState(59)
  const refs = useRef<(HTMLInputElement | null)[]>([])

  useEffect(() => {
    if (timer <= 0) return
    const t = setInterval(() => setTimer((v) => v - 1), 1000)
    return () => clearInterval(t)
  }, [timer])

  useEffect(() => {
    refs.current[0]?.focus()
  }, [])

  useEffect(() => {
    if (digits.every((d) => d) && !verified) {
      setVerified(true)
      setTimeout(onDone, 900)
    }
  }, [digits, verified, onDone])

  function handleInput(val: string, i: number) {
    const d = val.replace(/\D/g, "").slice(-1)
    const next = [...digits]
    next[i] = d
    setDigits(next)
    if (d && i < 5) refs.current[i + 1]?.focus()
  }

  function handleKey(e: React.KeyboardEvent, i: number) {
    if (e.key === "Backspace" && !digits[i] && i > 0) {
      refs.current[i - 1]?.focus()
    }
  }

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#07070F",
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
      }}
    >
      <div
        style={{
          position: "absolute",
          inset: 0,
          background:
            "radial-gradient(ellipse 70% 40% at 50% 0%, rgba(139,92,246,0.14) 0%, transparent 65%)",
          pointerEvents: "none",
        }}
      />

      <div
        className="animate-slide-up"
        style={{
          flex: 1,
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          width: "100%",
          padding: "0 32px",
        }}
      >
        {/* Icon */}
        <div
          style={{
            width: 80,
            height: 80,
            borderRadius: 24,
            background: "rgba(139,92,246,0.08)",
            border: "1px solid rgba(139,92,246,0.2)",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            marginBottom: 28,
          }}
        >
          <svg width="36" height="36" viewBox="0 0 36 36" fill="none">
            <defs>
              <linearGradient
                id="otpGrad"
                x1="0"
                y1="0"
                x2="36"
                y2="36"
                gradientUnits="userSpaceOnUse"
              >
                <stop stopColor="#A78BFA" />
                <stop offset="1" stopColor="#F472B6" />
              </linearGradient>
            </defs>
            <rect
              x="4"
              y="8"
              width="28"
              height="20"
              rx="5"
              stroke="url(#otpGrad)"
              strokeWidth="1.5"
            />
            <path d="M4 15h28" stroke="url(#otpGrad)" strokeWidth="1.5" />
            <circle cx="11" cy="22" r="2" fill="url(#otpGrad)" />
            <circle cx="18" cy="22" r="2" fill="url(#otpGrad)" />
            <circle cx="25" cy="22" r="2" fill="url(#otpGrad)" />
          </svg>
        </div>

        <h2
          style={{
            fontSize: 26,
            fontWeight: 700,
            color: "#F0EEFF",
            margin: "0 0 8px",
            textAlign: "center",
          }}
        >
          Enter the code
        </h2>
        <p
          style={{
            fontSize: 14,
            color: "#5C5C84",
            textAlign: "center",
            margin: "0 0 36px",
            lineHeight: 1.6,
          }}
        >
          Sent to{" "}
          <span style={{ color: "#A78BFA", fontWeight: 600 }}>
            +1 ••• ••• 4782
          </span>
        </p>

        {/* Digits */}
        <div style={{ display: "flex", gap: 10, marginBottom: 32 }}>
          {digits.map((d, i) => (
            <input
              key={i}
              ref={(el) => {
                refs.current[i] = el
              }}
              inputMode="numeric"
              maxLength={1}
              value={d}
              onChange={(e) => handleInput(e.target.value, i)}
              onKeyDown={(e) => handleKey(e, i)}
              style={{
                width: 46,
                height: 58,
                borderRadius: 14,
                textAlign: "center",
                fontFamily: "'Outfit',sans-serif",
                fontSize: 24,
                fontWeight: 700,
                color: "#F0EEFF",
                outline: "none",
                background: d
                  ? "rgba(139,92,246,0.14)"
                  : "rgba(255,255,255,0.04)",
                border: verified
                  ? "1.5px solid #34D399"
                  : d
                    ? "1.5px solid rgba(139,92,246,0.7)"
                    : "1px solid rgba(139,92,246,0.18)",
                transition: "all 0.2s ease",
                caretColor: "#8B5CF6",
              }}
            />
          ))}
        </div>

        {/* Verified */}
        {verified && (
          <div
            className="animate-scale-in"
            style={{
              display: "flex",
              alignItems: "center",
              gap: 8,
              padding: "8px 16px",
              borderRadius: 20,
              background: "rgba(52,211,153,0.1)",
              border: "1px solid rgba(52,211,153,0.3)",
              marginBottom: 24,
            }}
          >
            <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
              <path
                d="M2.5 7L5.5 10L11.5 4"
                stroke="#34D399"
                strokeWidth="1.8"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
            <span style={{ fontSize: 13, fontWeight: 600, color: "#34D399" }}>
              Verified!
            </span>
          </div>
        )}

        <div style={{ width: "100%", marginBottom: 20 }}>
          <Btn onClick={onDone} disabled={!digits.every((d) => d)}>
            {verified ? "Entering Xani…" : "Verify code"}
          </Btn>
        </div>

        {timer > 0 ? (
          <p style={{ fontSize: 13, color: "#5C5C84", textAlign: "center" }}>
            Resend in{" "}
            <span style={{ color: "#A78BFA", fontWeight: 600 }}>
              0:{timer.toString().padStart(2, "0")}
            </span>
          </p>
        ) : (
          <button
            onClick={() => setTimer(59)}
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              fontSize: 13,
              fontWeight: 600,
              color: "#A78BFA",
              fontFamily: "'Outfit',sans-serif",
            }}
          >
            Resend code
          </button>
        )}
      </div>
    </div>
  )
}

// ─── Home Screen Data ────────────────────────────────────────────────────────

const FEED_POSTS = [
  {
    id: 0,
    img: "https://images.unsplash.com/photo-1508700929628-666bc8bd84ea?w=480&h=852&fit=crop&auto=format",
    creator: {
      handle: "@marcus_dance",
      name: "Marcus B.",
      verified: true,
      initials: "MB",
      color: "#7C3AED",
    },
    description:
      "Best dance challenge of 2024 🔥 who's doing it with me?? #fyp #dancechallenge #viral",
    sound: "As It Was – Harry Styles (Remix)",
    likes: "847.3K",
    comments: "12.4K",
    shares: "28.6K",
    saves: "41.2K",
  },
  {
    id: 1,
    img: "https://images.unsplash.com/photo-1542648870-438579cbd0ba?w=480&h=852&fit=crop&auto=format",
    creator: {
      handle: "@maya_creates",
      name: "Maya Laurent",
      verified: true,
      initials: "ML",
      color: "#EC4899",
    },
    description:
      "GRWM for my first brand collab 💜✨ details in bio! #fashion #grwm #lifestyle",
    sound: "Espresso – Sabrina Carpenter",
    likes: "523.1K",
    comments: "8.7K",
    shares: "15.2K",
    saves: "67.8K",
  },
  {
    id: 2,
    img: "https://images.unsplash.com/photo-1576967402682-19976eb930f2?w=480&h=852&fit=crop&auto=format",
    creator: {
      handle: "@jay_music",
      name: "Jay Ramos",
      verified: false,
      initials: "JR",
      color: "#0EA5E9",
    },
    description:
      "Dropped the new verse 🎤 what do y'all think?? 👇 #music #rap #newmusic",
    sound: "Original Sound – Jay Ramos",
    likes: "1.2M",
    comments: "34.5K",
    shares: "89.3K",
    saves: "102.4K",
  },
  {
    id: 3,
    img: "https://images.unsplash.com/photo-1583795484071-3c453e3a7c71?w=480&h=852&fit=crop&auto=format",
    creator: {
      handle: "@zara_festivals",
      name: "Zara K.",
      verified: true,
      initials: "ZK",
      color: "#F59E0B",
    },
    description:
      "This concert was INSANE 🎪🔊 you had to be there!! #concert #festival #music",
    sound: "Blinding Lights – The Weeknd",
    likes: "382.7K",
    comments: "5.1K",
    shares: "11.4K",
    saves: "29.6K",
  },
  {
    id: 4,
    img: "https://images.unsplash.com/photo-1536129808005-fae894214c73?w=480&h=852&fit=crop&auto=format",
    creator: {
      handle: "@leo_street",
      name: "Leo M.",
      verified: false,
      initials: "LM",
      color: "#10B981",
    },
    description:
      "Street freestyle 🕺 catch me every Friday downtown! #streetdance #freestyle",
    sound: "HIGHEST IN THE ROOM – Travis Scott",
    likes: "291.4K",
    comments: "3.8K",
    shares: "9.7K",
    saves: "18.3K",
  },
]

const LIVE_STREAMS = [
  {
    id: 0,
    host: "@king_gamer99",
    name: "KingGamer",
    viewers: "12.4K",
    category: "🎮 Gaming",
    initials: "KG",
    color: "#7C3AED",
    img: "https://images.unsplash.com/photo-1536129808005-fae894214c73?w=200&h=320&fit=crop&auto=format",
  },
  {
    id: 1,
    host: "@soul_singer",
    name: "SoulSinger",
    viewers: "8.7K",
    category: "🎵 Music",
    initials: "SS",
    color: "#EC4899",
    img: "https://images.unsplash.com/photo-1576967402682-19976eb930f2?w=200&h=320&fit=crop&auto=format",
  },
  {
    id: 2,
    host: "@fit_ali",
    name: "FitWithAli",
    viewers: "5.2K",
    category: "💪 Fitness",
    initials: "FA",
    color: "#10B981",
    img: "https://images.unsplash.com/photo-1508700929628-666bc8bd84ea?w=200&h=320&fit=crop&auto=format",
  },
  {
    id: 3,
    host: "@chef_marcus",
    name: "Chef Marcus",
    viewers: "3.1K",
    category: "🍳 Cooking",
    initials: "CM",
    color: "#F59E0B",
    img: "https://images.unsplash.com/photo-1618244965061-1d27b208d6e8?w=200&h=320&fit=crop&auto=format",
  },
  {
    id: 4,
    host: "@art_luna",
    name: "ArtByLuna",
    viewers: "2.8K",
    category: "🎨 Art",
    initials: "AL",
    color: "#0EA5E9",
    img: "https://images.unsplash.com/photo-1583795484071-3c453e3a7c71?w=200&h=320&fit=crop&auto=format",
  },
  {
    id: 5,
    host: "@comedy_rex",
    name: "ComedyKing",
    viewers: "1.9K",
    category: "😂 Comedy",
    initials: "CK",
    color: "#EF4444",
    img: "https://images.unsplash.com/photo-1542648870-438579cbd0ba?w=200&h=320&fit=crop&auto=format",
  },
]

const INBOX_CHATS = [
  {
    id: 0,
    name: "Maya Laurent",
    handle: "@maya_creates",
    msg: "Omg that collab was 🔥",
    time: "2m",
    unread: 3,
    initials: "ML",
    color: "#EC4899",
  },
  {
    id: 1,
    name: "Jay Ramos",
    handle: "@jay_music",
    msg: "Bro check this new beat 🎧",
    time: "18m",
    unread: 0,
    initials: "JR",
    color: "#0EA5E9",
  },
  {
    id: 2,
    name: "Zara K.",
    handle: "@zara_festivals",
    msg: "Are you going to the event?",
    time: "1h",
    unread: 1,
    initials: "ZK",
    color: "#F59E0B",
  },
  {
    id: 3,
    name: "Leo M.",
    handle: "@leo_street",
    msg: "Practice session tmrw 10am 🕺",
    time: "3h",
    unread: 0,
    initials: "LM",
    color: "#10B981",
  },
  {
    id: 4,
    name: "Xani Team",
    handle: "@xani_official",
    msg: "Your video got featured! 🎉",
    time: "1d",
    unread: 1,
    initials: "X",
    color: "#8B5CF6",
  },
]

// ─── Home Screen Components ───────────────────────────────────────────────────

function ActionBtn({
  icon,
  label,
  onClick,
  active = false,
  activeColor = "white",
}: {
  icon: React.ReactNode
  label?: string
  onClick?: () => void
  active?: boolean
  activeColor?: string
}) {
  return (
    <button
      onClick={onClick}
      style={{
        background: "none",
        border: "none",
        cursor: "pointer",
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        gap: 4,
        padding: 0,
      }}
    >
      {icon}
      {label && (
        <span
          style={{
            fontSize: 12,
            fontWeight: 600,
            color: active ? activeColor : "white",
            fontFamily: "'Outfit',sans-serif",
            textShadow: "0 1px 3px rgba(0,0,0,0.5)",
          }}
        >
          {label}
        </span>
      )}
    </button>
  )
}

function NavItem({
  icon,
  label,
  active,
  onClick,
  badge,
}: {
  icon: React.ReactNode
  label: string
  active: boolean
  onClick: () => void
  badge?: number
}) {
  return (
    <button
      onClick={onClick}
      style={{
        background: "none",
        border: "none",
        cursor: "pointer",
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        gap: 3,
        position: "relative",
        minWidth: 44,
        padding: "4px 0",
      }}
    >
      <div style={{ position: "relative" }}>
        {icon}
        {badge ? (
          <div
            style={{
              position: "absolute",
              top: -4,
              right: -6,
              width: 16,
              height: 16,
              borderRadius: 8,
              background: "#EC4899",
              border: "2px solid rgba(0,0,0,0.92)",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <span style={{ fontSize: 9, fontWeight: 700, color: "white" }}>
              {badge}
            </span>
          </div>
        ) : null}
      </div>
      <span
        style={{
          fontSize: 10,
          fontWeight: active ? 700 : 500,
          color: active ? "white" : "rgba(255,255,255,0.4)",
          fontFamily: "'Outfit',sans-serif",
        }}
      >
        {label}
      </span>
    </button>
  )
}

// ─── Page stubs rendered inside HomeScreen ────────────────────────────────────

function GamesPage() {
  return (
    <div
      style={{
        flex: 1,
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        justifyContent: "center",
        gap: 16,
        background: "#07070F",
      }}
    >
      <div style={{ fontSize: 52 }}>🎮</div>
      <div
        style={{
          fontFamily: "'Fraunces',Georgia,serif",
          fontSize: 28,
          fontWeight: 700,
          color: "#F0EEFF",
        }}
      >
        Games
      </div>
      <p
        style={{
          fontSize: 14,
          color: "#5C5C84",
          textAlign: "center",
          maxWidth: 220,
          lineHeight: 1.6,
        }}
      >
        Third-party games integration coming soon.
      </p>
      <div
        style={{
          padding: "8px 20px",
          borderRadius: 20,
          background: "rgba(139,92,246,0.15)",
          border: "1px solid rgba(139,92,246,0.3)",
        }}
      >
        <span style={{ fontSize: 12, color: "#A78BFA", fontWeight: 600 }}>
          COMING SOON
        </span>
      </div>
    </div>
  )
}

const INBOX_TABS = ["Chats", "Notifications", "Activity"] as const
type InboxTab = typeof INBOX_TABS[number]

const ACTIVITY_ITEMS = [
  {
    id: 0,
    type: "like",
    user: "Maya Laurent",
    handle: "@maya_creates",
    msg: "liked your video",
    time: "2m",
    initials: "ML",
    color: "#EC4899",
  },
  {
    id: 1,
    type: "follow",
    user: "KingGamer",
    handle: "@king_gamer99",
    msg: "started following you",
    time: "14m",
    initials: "KG",
    color: "#7C3AED",
  },
  {
    id: 2,
    type: "comment",
    user: "Jay Ramos",
    handle: "@jay_music",
    msg: 'commented on your video: "Bro this is fire 🔥"',
    time: "1h",
    initials: "JR",
    color: "#0EA5E9",
  },
  {
    id: 3,
    type: "save",
    user: "Zara K.",
    handle: "@zara_festivals",
    msg: "saved your video",
    time: "2h",
    initials: "ZK",
    color: "#F59E0B",
  },
  {
    id: 4,
    type: "profile",
    user: "Leo M.",
    handle: "@leo_street",
    msg: "viewed your profile",
    time: "3h",
    initials: "LM",
    color: "#10B981",
  },
  {
    id: 5,
    type: "system",
    user: "Xani",
    handle: "@xani_official",
    msg: "Your video 'Dance challenge 🔥' was featured on For You!",
    time: "1d",
    initials: "X",
    color: "#8B5CF6",
  },
  {
    id: 6,
    type: "system",
    user: "Xani Weekly",
    handle: "@xani_official",
    msg: "You spent 4h 32m on Xani this week. Set a screen time goal?",
    time: "2d",
    initials: "X",
    color: "#8B5CF6",
  },
]

const GROUP_CHATS = [
  {
    id: 100,
    name: "Dance Crew 🕺",
    handle: "group",
    isGroup: true,
    members: ["@marcus_dance", "@maya_creates", "@leo_street"],
    msg: "Marcus: Let's practice tmrw!",
    time: "5m",
    unread: 7,
    initials: "DC",
    color: "#7C3AED",
  },
  {
    id: 101,
    name: "Music Vibes 🎵",
    handle: "group",
    isGroup: true,
    members: ["@jay_music", "@soul_singer"],
    msg: "Jay: New track dropping Friday 🔥",
    time: "1h",
    unread: 0,
    initials: "MV",
    color: "#EC4899",
  },
]

const DUMMY_MESSAGES = [
  {
    id: 0,
    from: "them",
    text: "Hey! Did you see that new dance trend? 🔥",
    time: "10:24",
  },
  {
    id: 1,
    from: "me",
    text: "Yes omg!! I've been practicing it all morning 😂",
    time: "10:25",
  },
  {
    id: 2,
    from: "them",
    text: "We should collab on it! Could go viral fr",
    time: "10:26",
  },
  { id: 3, from: "me", text: "I'm in! My place this weekend?", time: "10:27" },
  {
    id: 4,
    from: "them",
    type: "image",
    text: "",
    mediaUrl:
      "https://images.unsplash.com/photo-1506905925346-21bda4d32df4?w=280&h=200&fit=crop",
    time: "10:28",
  },
  {
    id: 5,
    from: "me",
    text: "HAHA yes we're professionals now 😭✨",
    time: "10:29",
  },
  {
    id: 6,
    from: "me",
    type: "video",
    text: "",
    mediaUrl:
      "https://images.unsplash.com/photo-1531746020798-e6953c6e8e04?w=280&h=200&fit=crop",
    time: "10:30",
  },
  {
    id: 7,
    from: "them",
    text: "Send me the audio link when you get a chance",
    time: "10:31",
  },
]

const GROUP_MESSAGES = [
  {
    id: 0,
    from: "Marcus B.",
    text: "yo everyone free this weekend?",
    time: "11:00",
    initials: "MB",
    color: "#7C3AED",
  },
  {
    id: 1,
    from: "me",
    text: "I'm free Saturday!",
    time: "11:01",
    initials: "ME",
    color: "#8B5CF6",
  },
  {
    id: 2,
    from: "Maya L.",
    text: "Same! what are we doing 👀",
    time: "11:02",
    initials: "ML",
    color: "#EC4899",
  },
  {
    id: 3,
    from: "Marcus B.",
    text: "Let's practice the collab choreo 🔥🔥",
    time: "11:03",
    initials: "MB",
    color: "#7C3AED",
  },
  {
    id: 4,
    from: "Leo M.",
    text: "I'm in but late, maybe 3pm?",
    time: "11:05",
    initials: "LM",
    color: "#10B981",
  },
  {
    id: 5,
    from: "me",
    text: "3pm works for me!",
    time: "11:06",
    initials: "ME",
    color: "#8B5CF6",
  },
  {
    id: 6,
    from: "Maya L.",
    text: "Let's gooo 🙌🙌",
    time: "11:07",
    initials: "ML",
    color: "#EC4899",
  },
]

type ChatEntry = {
  id: number
  name: string
  handle: string
  isGroup?: boolean
  members?: string[]
  msg: string
  time: string
  unread: number
  initials: string
  color: string
}

// ─── Call Screens ─────────────────────────────────────────────────────────────
// Shared hangup icon
function HangupIcon() {
  return (
    <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
      <path
        d="M2 16.5C5.5 10 11 6 14 6C17 6 22.5 10 26 16.5L23 19C22.5 19.5 21.5 19.5 21 18.5L19.5 15.5C19 14.5 19.5 13.5 20.5 13C19 11 16.5 9.5 14 9.5C11.5 9.5 9 11 7.5 13C8.5 13.5 9 14.5 8.5 15.5L7 18.5C6.5 19.5 5.5 19.5 5 19L2 16.5Z"
        fill="white"
      />
    </svg>
  )
}

// Shared dark background with subtle dot-matrix pattern (like WhatsApp)
function CallBg() {
  return (
    <svg
      style={{
        position: "absolute",
        inset: 0,
        width: "100%",
        height: "100%",
        opacity: 0.06,
      }}
      xmlns="http://www.w3.org/2000/svg"
    >
      <defs>
        <pattern
          id="dots"
          x="0"
          y="0"
          width="24"
          height="24"
          patternUnits="userSpaceOnUse"
        >
          <circle cx="2" cy="2" r="1.5" fill="white" />
        </pattern>
      </defs>
      <rect width="100%" height="100%" fill="url(#dots)" />
    </svg>
  )
}

function AudioCallScreen({
  chat,
  onEnd,
}: {
  chat: ChatEntry
  onEnd: () => void
}) {
  const [muted, setMuted] = useState(false)
  const [speaker, setSpeaker] = useState(false)
  const [video, setVideo] = useState(false)
  const [secs, setSecs] = useState(0)
  useEffect(() => {
    const t = setInterval(() => setSecs((s) => s + 1), 1000)
    return () => clearInterval(t)
  }, [])
  const fmt = (s: number) =>
    `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`

  const BtnIcon = ({
    children,
    label,
    active,
    onClick,
    red,
  }: {
    children: React.ReactNode
    label: string
    active?: boolean
    onClick?: () => void
    red?: boolean
  }) => (
    <button
      onClick={onClick}
      style={{
        background: "none",
        border: "none",
        cursor: "pointer",
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        gap: 10,
      }}
    >
      <div
        style={{
          width: 64,
          height: 64,
          borderRadius: 32,
          background: red
            ? "#EF4444"
            : active
              ? "rgba(255,255,255,0.25)"
              : "rgba(255,255,255,0.12)",
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          boxShadow: red ? "0 4px 20px rgba(239,68,68,0.55)" : "none",
          transition: "background 0.15s",
        }}
      >
        {children}
      </div>
      <span
        style={{
          fontSize: 12,
          color: "rgba(255,255,255,0.75)",
          fontFamily: "'Outfit',sans-serif",
          fontWeight: 500,
        }}
      >
        {label}
      </span>
    </button>
  )

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 110,
        background: "#1a1f2e",
        display: "flex",
        flexDirection: "column",
        overflow: "hidden",
      }}
    >
      <CallBg />

      {/* Top bar */}
      <div
        style={{
          position: "relative",
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "52px 20px 0",
        }}
      >
        <button
          style={{
            width: 44,
            height: 44,
            borderRadius: 22,
            background: "rgba(255,255,255,0.12)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <path
              d="M11 3H3v8M7 11l-4-4 4-4M7 7h11v8"
              stroke="white"
              strokeWidth="1.6"
              strokeLinecap="round"
              strokeLinejoin="round"
              opacity="0.8"
            />
          </svg>
        </button>
        <div style={{ textAlign: "center" }}>
          <div
            style={{
              fontFamily: "'Outfit',sans-serif",
              fontSize: 17,
              fontWeight: 700,
              color: "white",
            }}
          >
            {chat.name}
          </div>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 5,
              justifyContent: "center",
              marginTop: 3,
            }}
          >
            <svg width="11" height="11" viewBox="0 0 11 11" fill="none">
              <path
                d="M5.5 1L6.8 4H10L7.4 5.9 8.4 9 5.5 7 2.6 9 3.6 5.9 1 4H4.2L5.5 1Z"
                fill="rgba(255,255,255,0.45)"
              />
            </svg>
            <span style={{ fontSize: 11, color: "rgba(255,255,255,0.45)" }}>
              End-to-end encrypted
            </span>
          </div>
        </div>
        <button
          style={{
            width: 44,
            height: 44,
            borderRadius: 22,
            background: "rgba(255,255,255,0.12)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
            <circle
              cx="8"
              cy="8"
              r="4"
              stroke="white"
              strokeWidth="1.6"
              opacity="0.8"
            />
            <path
              d="M5 14c0-2 1.3-3.5 3-3.5S14 12 14 14"
              stroke="white"
              strokeWidth="1.6"
              strokeLinecap="round"
              opacity="0.8"
            />
            <path
              d="M15 7v6M12 10h6"
              stroke="white"
              strokeWidth="1.8"
              strokeLinecap="round"
            />
          </svg>
        </button>
      </div>

      {/* Avatar — large, centered, with pulse rings */}
      <div
        style={{
          position: "relative",
          flex: 1,
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          gap: 20,
        }}
      >
        <div
          style={{
            position: "relative",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          {/* Pulse rings */}
          {[1, 2, 3].map((i) => (
            <div
              key={i}
              style={{
                position: "absolute",
                width: 140 + i * 36,
                height: 140 + i * 36,
                borderRadius: "50%",
                background: `rgba(255,255,255,${0.04 - i * 0.01})`,
                border: `1px solid rgba(255,255,255,${0.08 - i * 0.02})`,
                animation: `pulseRing ${1.4 + i * 0.35}s ease-in-out infinite`,
                animationDelay: `${i * 0.25}s`,
              }}
            />
          ))}
          {/* Avatar circle */}
          <div
            style={{
              width: 140,
              height: 140,
              borderRadius: 70,
              background: `linear-gradient(145deg, ${chat.color}, ${chat.color}99)`,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 48,
              fontWeight: 800,
              color: "white",
              boxShadow: `0 0 0 6px rgba(255,255,255,0.08), 0 12px 40px rgba(0,0,0,0.4)`,
              position: "relative",
              zIndex: 1,
              fontFamily: "'Outfit',sans-serif",
            }}
          >
            {chat.initials}
          </div>
        </div>
        {/* Status */}
        <div style={{ textAlign: "center" }}>
          <div
            style={{
              fontSize: 15,
              color: "rgba(255,255,255,0.55)",
              fontFamily: "'Outfit',sans-serif",
            }}
          >
            {secs === 0 ? "Calling…" : fmt(secs)}
          </div>
        </div>
      </div>

      {/* Control panel card */}
      <div
        style={{
          margin: "0 12px 32px",
          background: "rgba(255,255,255,0.07)",
          borderRadius: 28,
          padding: "24px 20px 20px",
          backdropFilter: "blur(12px)",
          border: "1px solid rgba(255,255,255,0.1)",
        }}
      >
        {/* Row 1 */}
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr 1fr",
            justifyItems: "center",
            marginBottom: 20,
          }}
        >
          <BtnIcon
            label="Speaker"
            active={speaker}
            onClick={() => setSpeaker((s) => !s)}
          >
            <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
              <path
                d="M4 9H8L14 4v18L8 17H4V9Z"
                fill="white"
                opacity={speaker ? 1 : 0.6}
              />
              <path
                d="M17 9C18.5 10.5 18.5 15.5 17 17"
                stroke="white"
                strokeWidth="1.8"
                strokeLinecap="round"
                opacity={speaker ? 1 : 0.5}
              />
              <path
                d="M20 6C23 8.5 23 17.5 20 20"
                stroke="white"
                strokeWidth="1.8"
                strokeLinecap="round"
                opacity={speaker ? 1 : 0.35}
              />
            </svg>
          </BtnIcon>
          <BtnIcon
            label="Video"
            active={video}
            onClick={() => setVideo((v) => !v)}
          >
            <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
              <rect
                x="2"
                y="7"
                width="15"
                height="12"
                rx="3"
                fill="white"
                opacity={video ? 1 : 0.6}
              />
              <path
                d="M17 11l7-4v12l-7-4V11Z"
                fill="white"
                opacity={video ? 1 : 0.6}
              />
              {!video && (
                <line
                  x1="2"
                  y1="24"
                  x2="24"
                  y2="2"
                  stroke="white"
                  strokeWidth="2"
                  strokeLinecap="round"
                />
              )}
            </svg>
          </BtnIcon>
          <BtnIcon
            label={muted ? "Unmute" : "Mute"}
            active={muted}
            onClick={() => setMuted((m) => !m)}
          >
            <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
              <rect
                x="9"
                y="2"
                width="8"
                height="14"
                rx="4"
                fill="white"
                opacity={muted ? 0.4 : 1}
              />
              <path
                d="M5 13C5 17.4 8.6 21 13 21C17.4 21 21 17.4 21 13"
                stroke="white"
                strokeWidth="2"
                strokeLinecap="round"
                opacity={muted ? 0.4 : 1}
              />
              <line
                x1="13"
                y1="21"
                x2="13"
                y2="24"
                stroke="white"
                strokeWidth="2"
                strokeLinecap="round"
                opacity={muted ? 0.4 : 1}
              />
              {muted && (
                <line
                  x1="3"
                  y1="3"
                  x2="23"
                  y2="23"
                  stroke="white"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                />
              )}
            </svg>
          </BtnIcon>
        </div>
        {/* Row 2 */}
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr 1fr",
            justifyItems: "center",
          }}
        >
          <BtnIcon label="More">
            <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
              <circle cx="7" cy="13" r="2.2" fill="white" opacity="0.7" />
              <circle cx="13" cy="13" r="2.2" fill="white" opacity="0.7" />
              <circle cx="19" cy="13" r="2.2" fill="white" opacity="0.7" />
            </svg>
          </BtnIcon>
          <BtnIcon label="Share">
            <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
              <path
                d="M13 3V17M8 8l5-5 5 5"
                stroke="white"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
                opacity="0.7"
              />
              <path
                d="M5 14V21H21V14"
                stroke="white"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
                opacity="0.7"
              />
            </svg>
          </BtnIcon>
          <BtnIcon label="End" red onClick={onEnd}>
            <HangupIcon />
          </BtnIcon>
        </div>
      </div>
    </div>
  )
}

function VideoCallScreen({
  chat,
  onEnd,
}: {
  chat: ChatEntry
  onEnd: () => void
}) {
  const [muted, setMuted] = useState(false)
  const [camOff, setCamOff] = useState(false)
  const [speaker, setSpeaker] = useState(true)
  const [secs, setSecs] = useState(0)
  useEffect(() => {
    const t = setInterval(() => setSecs((s) => s + 1), 1000)
    return () => clearInterval(t)
  }, [])
  const fmt = (s: number) =>
    `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`

  // Waveform bar heights for animation feel
  const bars = [
    18, 28, 14, 32, 22, 36, 16, 30, 24, 20, 34, 12, 28, 38, 18, 26, 32, 14, 22,
    30,
  ]

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 110,
        background: "#000",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Full-screen camera area */}
      <div
        style={{
          position: "relative",
          flex: 1,
          background: "#050505",
          overflow: "hidden",
        }}
      >
        {/* Subtle radial glow simulating camera */}
        <div
          style={{
            position: "absolute",
            inset: 0,
            background: `radial-gradient(ellipse 70% 60% at 50% 45%, ${chat.color}18, transparent 75%)`,
          }}
        />

        {/* Self-cam PiP — top-right */}
        <div
          style={{
            position: "absolute",
            top: 110,
            right: 14,
            width: 80,
            height: 112,
            borderRadius: 14,
            background: camOff
              ? "#1a1a1a"
              : `linear-gradient(145deg,${chat.color}cc,${chat.color}55)`,
            border: "2px solid rgba(255,255,255,0.18)",
            boxShadow: "0 4px 20px rgba(0,0,0,0.6)",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            overflow: "hidden",
            zIndex: 2,
          }}
        >
          {camOff ? (
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <line
                x1="2"
                y1="2"
                x2="20"
                y2="20"
                stroke="rgba(255,255,255,0.35)"
                strokeWidth="1.7"
                strokeLinecap="round"
              />
              <rect
                x="1"
                y="5"
                width="14"
                height="11"
                rx="2"
                stroke="rgba(255,255,255,0.3)"
                strokeWidth="1.3"
              />
              <path
                d="M15 9l6-3v8l-6-3"
                stroke="rgba(255,255,255,0.3)"
                strokeWidth="1.3"
              />
            </svg>
          ) : (
            <span style={{ fontSize: 28 }}>🤳</span>
          )}
        </div>

        {/* Right-side vertical icon stack */}
        <div
          style={{
            position: "absolute",
            top: 56,
            right: 14,
            display: "flex",
            flexDirection: "column",
            gap: 14,
            zIndex: 2,
          }}
        >
          {/* Add person */}
          <button
            style={{
              width: 46,
              height: 46,
              borderRadius: 23,
              background: "rgba(40,40,40,0.85)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              backdropFilter: "blur(8px)",
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <circle
                cx="9"
                cy="8"
                r="4"
                stroke="white"
                strokeWidth="1.6"
                opacity="0.85"
              />
              <path
                d="M2 19c0-3.3 3.1-6 7-6"
                stroke="white"
                strokeWidth="1.6"
                strokeLinecap="round"
                opacity="0.85"
              />
              <path
                d="M17 12v8M13 16h8"
                stroke="white"
                strokeWidth="2"
                strokeLinecap="round"
              />
            </svg>
          </button>
          {/* Flip camera */}
          <button
            style={{
              width: 46,
              height: 46,
              borderRadius: 23,
              background: "rgba(40,40,40,0.85)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              backdropFilter: "blur(8px)",
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <path
                d="M4 11C4 7.7 7.1 5 11 5C14.9 5 18 7.7 18 11"
                stroke="white"
                strokeWidth="1.6"
                strokeLinecap="round"
                opacity="0.85"
              />
              <path
                d="M18 11C18 14.3 14.9 17 11 17C7.1 17 4 14.3 4 11"
                stroke="white"
                strokeWidth="1.6"
                strokeLinecap="round"
                opacity="0.85"
              />
              <path
                d="M15 2l3 3-3 3"
                stroke="white"
                strokeWidth="1.7"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
              <path
                d="M7 20l-3-3 3-3"
                stroke="white"
                strokeWidth="1.7"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </button>
          {/* Effects */}
          <button
            style={{
              width: 46,
              height: 46,
              borderRadius: 23,
              background: "rgba(40,40,40,0.85)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              backdropFilter: "blur(8px)",
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <path
                d="M12 3l1.5 3.5L17 8l-3.5 1.5L12 13l-1.5-3.5L7 8l3.5-1.5L12 3Z"
                fill="white"
                opacity="0.85"
              />
              <path
                d="M5 14l.8 2L8 17l-2.2.8L5 20l-.8-2.2L2 17l2.2-.8L5 14Z"
                fill="white"
                opacity="0.6"
              />
            </svg>
          </button>
        </div>

        {/* Top header — name + encrypted */}
        <div
          style={{
            position: "absolute",
            top: 0,
            left: 0,
            right: 70,
            padding: "52px 16px 0",
            zIndex: 2,
          }}
        >
          <div
            style={{
              fontFamily: "'Outfit',sans-serif",
              fontSize: 17,
              fontWeight: 700,
              color: "white",
            }}
          >
            {chat.name}
          </div>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 5,
              marginTop: 3,
            }}
          >
            <svg width="11" height="11" viewBox="0 0 11 11" fill="none">
              <rect
                x="2"
                y="5"
                width="7"
                height="5"
                rx="1"
                stroke="rgba(255,255,255,0.5)"
                strokeWidth="1.1"
              />
              <path
                d="M3.5 5V3.5a2 2 0 014 0V5"
                stroke="rgba(255,255,255,0.5)"
                strokeWidth="1.1"
              />
            </svg>
            <span style={{ fontSize: 11, color: "rgba(255,255,255,0.5)" }}>
              End-to-end encrypted
            </span>
          </div>
        </div>

        {/* Live mic indicator top-right corner */}
        {!muted && (
          <div
            style={{
              position: "absolute",
              top: 52,
              left: 16,
              background: "rgba(0,0,0,0.5)",
              borderRadius: 20,
              padding: "4px 10px",
              display: "flex",
              alignItems: "center",
              gap: 5,
              zIndex: 2,
            }}
          >
            <div
              style={{
                width: 6,
                height: 6,
                borderRadius: 3,
                background: "#22C55E",
                animation: "pulseGlow 1.2s ease-in-out infinite",
              }}
            />
            <span style={{ color: "white", fontSize: 11, fontWeight: 600 }}>
              {secs > 0 ? fmt(secs) : "Connecting…"}
            </span>
          </div>
        )}

        {/* Animated waveform (recording mic indicator) */}
        {!muted && secs > 0 && (
          <div
            style={{
              position: "absolute",
              bottom: 24,
              left: "50%",
              transform: "translateX(-50%)",
              display: "flex",
              alignItems: "center",
              gap: 2,
            }}
          >
            {bars.map((h, i) => (
              <div
                key={i}
                style={{
                  width: 3,
                  borderRadius: 2,
                  background: "rgba(255,255,255,0.55)",
                  height: h,
                  animation: `waveBar ${0.6 + (i % 5) * 0.12}s ease-in-out infinite alternate`,
                  animationDelay: `${i * 0.04}s`,
                }}
              />
            ))}
          </div>
        )}
      </div>

      {/* Bottom control bar — single pill row matching reference */}
      <div style={{ background: "#000", padding: "16px 12px 32px" }}>
        <div
          style={{
            background: "rgba(35,35,35,0.95)",
            borderRadius: 50,
            padding: "12px 16px",
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
          }}
        >
          {/* More */}
          <button
            style={{
              width: 52,
              height: 52,
              borderRadius: 26,
              background: "rgba(255,255,255,0.1)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <circle cx="5.5" cy="11" r="1.8" fill="white" opacity="0.8" />
              <circle cx="11" cy="11" r="1.8" fill="white" opacity="0.8" />
              <circle cx="16.5" cy="11" r="1.8" fill="white" opacity="0.8" />
            </svg>
          </button>
          {/* Video toggle */}
          <button
            onClick={() => setCamOff((c) => !c)}
            style={{
              width: 52,
              height: 52,
              borderRadius: 26,
              background: "rgba(255,255,255,0.1)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <rect
                x="1"
                y="5"
                width="13"
                height="12"
                rx="2.5"
                fill="white"
                opacity={camOff ? 0.35 : 0.9}
              />
              <path
                d="M14 9l7-4v12l-7-4V9Z"
                fill="white"
                opacity={camOff ? 0.35 : 0.9}
              />
              {camOff && (
                <line
                  x1="1"
                  y1="21"
                  x2="21"
                  y2="1"
                  stroke="white"
                  strokeWidth="2"
                  strokeLinecap="round"
                />
              )}
            </svg>
          </button>
          {/* Speaker — white (active) circle */}
          <button
            onClick={() => setSpeaker((s) => !s)}
            style={{
              width: 52,
              height: 52,
              borderRadius: 26,
              background: speaker ? "white" : "rgba(255,255,255,0.1)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <path
                d="M3 8H7L13 3v16L7 14H3V8Z"
                fill={speaker ? "#111" : "white"}
                opacity={speaker ? 1 : 0.8}
              />
              <path
                d="M16 8C17.5 9.5 17.5 12.5 16 14"
                stroke={speaker ? "#111" : "white"}
                strokeWidth="1.7"
                strokeLinecap="round"
                opacity={speaker ? 1 : 0.5}
              />
              <path
                d="M19 5C22 7.5 22 14.5 19 17"
                stroke={speaker ? "#111" : "white"}
                strokeWidth="1.7"
                strokeLinecap="round"
                opacity={speaker ? 1 : 0.35}
              />
            </svg>
          </button>
          {/* Mute */}
          <button
            onClick={() => setMuted((m) => !m)}
            style={{
              width: 52,
              height: 52,
              borderRadius: 26,
              background: "rgba(255,255,255,0.1)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <rect
                x="7.5"
                y="2"
                width="7"
                height="12"
                rx="3.5"
                fill="white"
                opacity={muted ? 0.35 : 0.9}
              />
              <path
                d="M4 11C4 15.4 7.1 19 11 19C14.9 19 18 15.4 18 11"
                stroke="white"
                strokeWidth="1.7"
                strokeLinecap="round"
                opacity={muted ? 0.35 : 0.9}
              />
              <line
                x1="11"
                y1="19"
                x2="11"
                y2="21"
                stroke="white"
                strokeWidth="1.7"
                strokeLinecap="round"
                opacity={muted ? 0.35 : 0.9}
              />
              {muted && (
                <line
                  x1="2"
                  y1="2"
                  x2="20"
                  y2="20"
                  stroke="white"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                />
              )}
            </svg>
          </button>
          {/* End — red */}
          <button
            onClick={onEnd}
            style={{
              width: 52,
              height: 52,
              borderRadius: 26,
              background: "#EF4444",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              boxShadow: "0 2px 16px rgba(239,68,68,0.6)",
            }}
          >
            <HangupIcon />
          </button>
        </div>
      </div>
    </div>
  )
}

// ─── Chat Profile Screen ───────────────────────────────────────────────────────
// ─── Chat Info Sub-screens ─────────────────────────────────────────────────────

const CHAT_THEMES = [
  {
    label: "Default",
    bg: "#FFFFFF",
    grad: "linear-gradient(135deg,#8B5CF6,#EC4899)",
    preview: ["#8B5CF6", "#EC4899"],
  },
  {
    label: "Midnight",
    bg: "#0f0f1a",
    grad: "linear-gradient(135deg,#1a1a3e,#6D28D9)",
    preview: ["#1a1a3e", "#6D28D9"],
  },
  {
    label: "Sunset",
    bg: "#fff5f0",
    grad: "linear-gradient(135deg,#F97316,#EC4899)",
    preview: ["#F97316", "#EC4899"],
  },
  {
    label: "Forest",
    bg: "#f0fdf4",
    grad: "linear-gradient(135deg,#059669,#10B981)",
    preview: ["#059669", "#10B981"],
  },
  {
    label: "Ocean",
    bg: "#f0f9ff",
    grad: "linear-gradient(135deg,#0284C7,#38BDF8)",
    preview: ["#0284C7", "#38BDF8"],
  },
  {
    label: "Rose",
    bg: "#fff1f2",
    grad: "linear-gradient(135deg,#F43F5E,#FB7185)",
    preview: ["#F43F5E", "#FB7185"],
  },
  {
    label: "Gold",
    bg: "#fffbeb",
    grad: "linear-gradient(135deg,#D97706,#F59E0B)",
    preview: ["#D97706", "#F59E0B"],
  },
  {
    label: "Lavender",
    bg: "#faf5ff",
    grad: "linear-gradient(135deg,#7C3AED,#A78BFA)",
    preview: ["#7C3AED", "#A78BFA"],
  },
  {
    label: "Slate",
    bg: "#f8fafc",
    grad: "linear-gradient(135deg,#475569,#94A3B8)",
    preview: ["#475569", "#94A3B8"],
  },
]

function SearchChatScreen({
  chat,
  onBack,
}: {
  chat: ChatEntry
  onBack: () => void
}) {
  const [query, setQuery] = useState("")
  const allMsgs = chat.isGroup ? GROUP_MESSAGES : DUMMY_MESSAGES
  const results =
    query.trim().length > 0
      ? allMsgs.filter((m) =>
          m.text.toLowerCase().includes(query.toLowerCase()),
        )
      : []
  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 105,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Search bar as header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 10,
          padding: "12px 14px",
          borderBottom: "1px solid #EBEBEB",
        }}
      >
        <button
          onClick={onBack}
          style={{
            background: "none",
            border: "none",
            cursor: "pointer",
            padding: 4,
            flexShrink: 0,
          }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M14 4L7 11l7 7"
              stroke="#111"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <div
          style={{
            flex: 1,
            display: "flex",
            alignItems: "center",
            gap: 8,
            background: "#F5F5F5",
            borderRadius: 12,
            padding: "9px 14px",
          }}
        >
          <svg width="15" height="15" viewBox="0 0 15 15" fill="none">
            <circle cx="6" cy="6" r="5" stroke="#888" strokeWidth="1.4" />
            <path
              d="M10 10L14 14"
              stroke="#888"
              strokeWidth="1.4"
              strokeLinecap="round"
            />
          </svg>
          <input
            autoFocus
            placeholder="Search in conversation…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            style={{
              background: "none",
              border: "none",
              outline: "none",
              flex: 1,
              fontFamily: "'Outfit',sans-serif",
              fontSize: 14,
              color: "#111",
            }}
          />
          {query && (
            <button
              onClick={() => setQuery("")}
              style={{
                background: "none",
                border: "none",
                cursor: "pointer",
                color: "#888",
                fontSize: 18,
                lineHeight: 1,
              }}
            >
              ×
            </button>
          )}
        </div>
      </div>
      {/* Results */}
      <div style={{ flex: 1, overflowY: "auto" }}>
        {query.trim() === "" && (
          <div
            style={{
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              justifyContent: "center",
              height: "60%",
              gap: 12,
              opacity: 0.45,
            }}
          >
            <svg width="48" height="48" viewBox="0 0 48 48" fill="none">
              <circle cx="20" cy="20" r="14" stroke="#888" strokeWidth="2" />
              <path
                d="M30 30L44 44"
                stroke="#888"
                strokeWidth="2.5"
                strokeLinecap="round"
              />
            </svg>
            <span style={{ fontSize: 14, color: "#888" }}>
              Type to search messages
            </span>
          </div>
        )}
        {query.trim() !== "" && results.length === 0 && (
          <div
            style={{
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              justifyContent: "center",
              height: "60%",
              gap: 10,
              opacity: 0.45,
            }}
          >
            <span style={{ fontSize: 28 }}>🔍</span>
            <span style={{ fontSize: 14, color: "#888" }}>
              No results for "{query}"
            </span>
          </div>
        )}
        {results.map((msg, i) => {
          const isMe = msg.from === "me"
          const hi = (txt: string) => {
            const idx = txt.toLowerCase().indexOf(query.toLowerCase())
            if (idx === -1) return <span>{txt}</span>
            return (
              <span>
                {txt.slice(0, idx)}
                <mark
                  style={{
                    background: "#FDE68A",
                    borderRadius: 2,
                    padding: "0 1px",
                  }}
                >
                  {txt.slice(idx, idx + query.length)}
                </mark>
                {txt.slice(idx + query.length)}
              </span>
            )
          }
          return (
            <div
              key={i}
              style={{
                display: "flex",
                alignItems: "center",
                gap: 12,
                padding: "13px 16px",
                borderBottom: "1px solid #F5F5F5",
                cursor: "pointer",
              }}
            >
              <div
                style={{
                  width: 42,
                  height: 42,
                  borderRadius: 21,
                  background: isMe ? "#8B5CF6" : chat.color,
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  fontSize: 13,
                  fontWeight: 700,
                  color: "white",
                  flexShrink: 0,
                }}
              >
                {isMe ? "ME" : chat.initials}
              </div>
              <div style={{ flex: 1, minWidth: 0 }}>
                <div
                  style={{
                    display: "flex",
                    justifyContent: "space-between",
                    marginBottom: 2,
                  }}
                >
                  <span
                    style={{ fontWeight: 700, fontSize: 13, color: "#111" }}
                  >
                    {isMe ? "You" : chat.name}
                  </span>
                  <span style={{ fontSize: 11, color: "#BBB" }}>
                    {msg.time}
                  </span>
                </div>
                <div
                  style={{
                    fontSize: 13,
                    color: "#555",
                    overflow: "hidden",
                    textOverflow: "ellipsis",
                    whiteSpace: "nowrap",
                  }}
                >
                  {hi(msg.text)}
                </div>
              </div>
              <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                <path
                  d="M5 3l4 4-4 4"
                  stroke="#CCC"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            </div>
          )
        })}
      </div>
    </div>
  )
}

function ThemePickerScreen({
  current,
  onSelect,
  onBack,
}: {
  current: number
  onSelect: (i: number) => void
  onBack: () => void
}) {
  const [sel, setSel] = useState(current)
  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 105,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 12,
          padding: "12px 16px",
          borderBottom: "1px solid #EBEBEB",
        }}
      >
        <button
          onClick={onBack}
          style={{ background: "none", border: "none", cursor: "pointer" }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M14 4L7 11l7 7"
              stroke="#111"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <span
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
            fontSize: 16,
            color: "#111",
          }}
        >
          Chat Theme
        </span>
      </div>
      {/* Preview of selected theme */}
      <div style={{ padding: "20px 16px 12px" }}>
        <div
          style={{
            borderRadius: 16,
            overflow: "hidden",
            height: 140,
            background: CHAT_THEMES[sel].bg,
            display: "flex",
            flexDirection: "column",
            justifyContent: "flex-end",
            padding: 12,
            gap: 8,
            boxShadow: "0 2px 16px rgba(0,0,0,0.08)",
          }}
        >
          <div
            style={{
              alignSelf: "flex-end",
              background: CHAT_THEMES[sel].grad,
              borderRadius: "14px 14px 4px 14px",
              padding: "8px 13px",
              color: "white",
              fontSize: 13,
              maxWidth: "70%",
            }}
          >
            Hey, looking great! 👋
          </div>
          <div
            style={{
              alignSelf: "flex-start",
              background:
                CHAT_THEMES[sel].bg === "#fff" ||
                CHAT_THEMES[sel].bg === "#FFFFFF"
                  ? "#F0F0F0"
                  : "rgba(255,255,255,0.2)",
              borderRadius: "14px 14px 14px 4px",
              padding: "8px 13px",
              color: CHAT_THEMES[sel].bg.startsWith("#0") ? "white" : "#111",
              fontSize: 13,
              maxWidth: "70%",
              border: CHAT_THEMES[sel].bg.startsWith("#0")
                ? "none"
                : "1px solid #E5E5E5",
            }}
          >
            Love the new theme 🎨
          </div>
        </div>
        <div
          style={{
            textAlign: "center",
            marginTop: 8,
            fontSize: 13,
            fontWeight: 600,
            color: "#8B5CF6",
          }}
        >
          {CHAT_THEMES[sel].label}
        </div>
      </div>
      {/* Grid of themes */}
      <div style={{ flex: 1, overflowY: "auto", padding: "8px 16px 24px" }}>
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr 1fr",
            gap: 14,
          }}
        >
          {CHAT_THEMES.map((t, i) => (
            <button
              key={t.label}
              onClick={() => {
                setSel(i)
                onSelect(i)
              }}
              style={{
                background: "none",
                border: "none",
                cursor: "pointer",
                display: "flex",
                flexDirection: "column",
                alignItems: "center",
                gap: 6,
              }}
            >
              <div
                style={{
                  width: "100%",
                  aspectRatio: "1",
                  borderRadius: 14,
                  background: t.grad,
                  border:
                    sel === i ? "3px solid #111" : "3px solid transparent",
                  boxShadow:
                    sel === i ? "0 0 0 1px #111" : "0 2px 8px rgba(0,0,0,0.1)",
                  position: "relative",
                  overflow: "hidden",
                }}
              >
                {sel === i && (
                  <div
                    style={{
                      position: "absolute",
                      bottom: 6,
                      right: 6,
                      width: 20,
                      height: 20,
                      borderRadius: 10,
                      background: "white",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                    }}
                  >
                    <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
                      <path
                        d="M2 6l3 3 5-5"
                        stroke="#111"
                        strokeWidth="1.8"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      />
                    </svg>
                  </div>
                )}
              </div>
              <span
                style={{
                  fontSize: 11,
                  color: sel === i ? "#111" : "#888",
                  fontWeight: sel === i ? 700 : 400,
                }}
              >
                {t.label}
              </span>
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}

function NicknamesScreen({
  chat,
  nicknames,
  onSave,
  onBack,
}: {
  chat: ChatEntry
  nicknames: Record<string, string>
  onSave: (n: Record<string, string>) => void
  onBack: () => void
}) {
  const isGroup = !!chat.isGroup
  const members = isGroup
    ? [
        {
          name: "Marcus B.",
          handle: "@marcus_dance",
          initials: "MB",
          color: "#7C3AED",
        },
        {
          name: "Maya L.",
          handle: "@maya_creates",
          initials: "ML",
          color: "#EC4899",
        },
        {
          name: "Leo M.",
          handle: "@leo_street",
          initials: "LM",
          color: "#10B981",
        },
      ]
    : [
        {
          name: chat.name,
          handle: chat.handle,
          initials: chat.initials,
          color: chat.color,
        },
      ]
  const allMembers = [
    ...members,
    { name: "You", handle: "me", initials: "ME", color: "#8B5CF6" },
  ]

  const [localNicks, setLocalNicks] = useState(nicknames)
  const [editing, setEditing] = useState<string | null>(null)
  const [draft, setDraft] = useState("")
  const inputRef = useRef<HTMLInputElement>(null)

  function openSheet(handle: string) {
    setEditing(handle)
    setDraft(localNicks[handle] || "")
    setTimeout(() => inputRef.current?.focus(), 80)
  }
  function saveNick() {
    if (editing) {
      const next = { ...localNicks, [editing]: draft.trim() }
      if (!draft.trim()) delete next[editing]
      setLocalNicks(next)
      onSave(next)
    }
    setEditing(null)
  }

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 105,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 12,
          padding: "12px 16px",
          borderBottom: "1px solid #EBEBEB",
        }}
      >
        <button
          onClick={onBack}
          style={{ background: "none", border: "none", cursor: "pointer" }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M14 4L7 11l7 7"
              stroke="#111"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <span
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
            fontSize: 16,
            color: "#111",
          }}
        >
          Nicknames
        </span>
      </div>
      <div style={{ padding: "12px 16px 4px" }}>
        <p style={{ fontSize: 12, color: "#888", margin: 0 }}>
          Set a nickname for anyone in this chat. Only you can see it.
        </p>
      </div>
      <div style={{ flex: 1, overflowY: "auto" }}>
        {allMembers.map((m) => (
          <button
            key={m.handle}
            onClick={() => openSheet(m.handle)}
            style={{
              width: "100%",
              display: "flex",
              alignItems: "center",
              gap: 14,
              padding: "14px 16px",
              background: "none",
              border: "none",
              borderBottom: "1px solid #F5F5F5",
              cursor: "pointer",
              textAlign: "left",
            }}
          >
            <div
              style={{
                width: 44,
                height: 44,
                borderRadius: 22,
                background: m.color,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                fontSize: 14,
                fontWeight: 700,
                color: "white",
                flexShrink: 0,
              }}
            >
              {m.initials}
            </div>
            <div style={{ flex: 1, minWidth: 0 }}>
              <div style={{ fontWeight: 600, fontSize: 14, color: "#111" }}>
                {m.name}
              </div>
              <div
                style={{
                  fontSize: 12,
                  color: localNicks[m.handle] ? "#8B5CF6" : "#BBB",
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  whiteSpace: "nowrap",
                }}
              >
                {localNicks[m.handle] || "Add nickname"}
              </div>
            </div>
            <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
              <path
                d="M5 3l4 4-4 4"
                stroke="#CCC"
                strokeWidth="1.5"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </button>
        ))}
      </div>

      {/* Bottom sheet for nickname editing */}
      {editing !== null && (
        <div
          style={{
            position: "absolute",
            inset: 0,
            zIndex: 120,
            display: "flex",
            flexDirection: "column",
            justifyContent: "flex-end",
          }}
        >
          <div
            style={{
              position: "absolute",
              inset: 0,
              background: "rgba(0,0,0,0.35)",
            }}
            onClick={() => setEditing(null)}
          />
          <div
            style={{
              position: "relative",
              background: "#fff",
              borderRadius: "20px 20px 0 0",
              padding: "20px 20px 36px",
              animation: "slideUpSheet 0.25s cubic-bezier(0.22,1,0.36,1)",
            }}
          >
            <div
              style={{
                width: 36,
                height: 4,
                borderRadius: 2,
                background: "#E0E0E0",
                margin: "0 auto 20px",
              }}
            />
            {(() => {
              const m = allMembers.find((x) => x.handle === editing)
              return m ? (
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 12,
                    marginBottom: 20,
                  }}
                >
                  <div
                    style={{
                      width: 48,
                      height: 48,
                      borderRadius: 24,
                      background: m.color,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      fontSize: 15,
                      fontWeight: 700,
                      color: "white",
                    }}
                  >
                    {m.initials}
                  </div>
                  <div>
                    <div
                      style={{ fontWeight: 700, fontSize: 15, color: "#111" }}
                    >
                      {m.name}
                    </div>
                    <div style={{ fontSize: 12, color: "#888" }}>
                      Set a nickname
                    </div>
                  </div>
                </div>
              ) : null
            })()}
            <div
              style={{
                background: "#F5F5F5",
                borderRadius: 12,
                padding: "12px 16px",
                marginBottom: 14,
              }}
            >
              <input
                ref={inputRef}
                value={draft}
                onChange={(e) => setDraft(e.target.value)}
                maxLength={30}
                placeholder="Enter nickname…"
                onKeyDown={(e) => e.key === "Enter" && saveNick()}
                style={{
                  background: "none",
                  border: "none",
                  outline: "none",
                  width: "100%",
                  fontFamily: "'Outfit',sans-serif",
                  fontSize: 16,
                  color: "#111",
                }}
              />
            </div>
            <div style={{ display: "flex", gap: 10 }}>
              <button
                onClick={() => setEditing(null)}
                style={{
                  flex: 1,
                  height: 46,
                  borderRadius: 12,
                  background: "#F0F0F0",
                  border: "none",
                  cursor: "pointer",
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 600,
                  fontSize: 14,
                  color: "#555",
                }}
              >
                Cancel
              </button>
              <button
                onClick={saveNick}
                style={{
                  flex: 1,
                  height: 46,
                  borderRadius: 12,
                  background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  border: "none",
                  cursor: "pointer",
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 700,
                  fontSize: 14,
                  color: "white",
                }}
              >
                Save
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function DisappearingMsgScreen({
  current,
  onSelect,
  onBack,
}: {
  current: "off" | "seen" | "24h" | "7d"
  onSelect: (v: "off" | "seen" | "24h" | "7d") => void
  onBack: () => void
}) {
  const [sel, setSel] = useState(current)
  const opts: {
    value: "off" | "seen" | "24h" | "7d"
    label: string
    sub: string
  }[] = [
    { value: "off", label: "Off", sub: "Messages will stay in the chat" },
    {
      value: "seen",
      label: "Once they're seen",
      sub: "Disappear after being viewed",
    },
    { value: "24h", label: "24 hours", sub: "Disappear 24 hours after sent" },
    { value: "7d", label: "7 days", sub: "Disappear 7 days after sent" },
  ]
  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 105,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 12,
          padding: "12px 16px",
          borderBottom: "1px solid #EBEBEB",
        }}
      >
        <button
          onClick={onBack}
          style={{ background: "none", border: "none", cursor: "pointer" }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M14 4L7 11l7 7"
              stroke="#111"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <span
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
            fontSize: 16,
            color: "#111",
          }}
        >
          Disappearing Messages
        </span>
      </div>
      {/* Illustration */}
      <div
        style={{
          display: "flex",
          justifyContent: "center",
          padding: "24px 0 8px",
        }}
      >
        <svg width="100" height="100" viewBox="0 0 100 100" fill="none">
          <circle cx="50" cy="50" r="38" fill="#DCFCE7" />
          <circle cx="50" cy="50" r="28" fill="#86EFAC" />
          <circle cx="44" cy="38" r="5" fill="#166534" />
          <circle cx="44" cy="38" r="2" fill="#DCFCE7" />
          <ellipse
            cx="50"
            cy="66"
            rx="12"
            ry="6"
            fill="#166534"
            opacity="0.3"
          />
          <path
            d="M34 62c3-8 10-14 16-14s13 6 16 14"
            stroke="#166534"
            strokeWidth="2.5"
            strokeLinecap="round"
          />
          <circle
            cx="72"
            cy="34"
            r="10"
            fill="#F0FFF4"
            stroke="#86EFAC"
            strokeWidth="1.5"
          />
          <path
            d="M68 34h8M72 30v8"
            stroke="#166534"
            strokeWidth="1.8"
            strokeLinecap="round"
          />
          <circle
            cx="26"
            cy="70"
            r="6"
            fill="#F0FFF4"
            stroke="#86EFAC"
            strokeWidth="1.5"
            opacity="0.8"
          />
          <circle
            cx="22"
            cy="70"
            r="2"
            fill="#F0FFF4"
            stroke="#86EFAC"
            strokeWidth="1"
          />
        </svg>
      </div>
      <div style={{ padding: "0 24px 20px", textAlign: "center" }}>
        <div
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
            fontSize: 17,
            color: "#111",
            marginBottom: 6,
          }}
        >
          Make messages disappear
        </div>
        <div style={{ fontSize: 13, color: "#666", lineHeight: 1.5 }}>
          New messages will disappear from this chat after the selected
          duration. Anyone in the chat can change this setting.
        </div>
      </div>
      {/* Radio options */}
      <div style={{ borderTop: "1px solid #F0F0F0", padding: "8px 0" }}>
        <div
          style={{
            padding: "4px 20px 6px",
            fontSize: 11,
            fontWeight: 700,
            color: "#888",
            letterSpacing: 0.5,
            textTransform: "uppercase",
          }}
        >
          Message timer
        </div>
        {opts.map((opt) => (
          <button
            key={opt.value}
            onClick={() => {
              setSel(opt.value)
              onSelect(opt.value)
            }}
            style={{
              width: "100%",
              display: "flex",
              alignItems: "center",
              gap: 16,
              padding: "14px 20px",
              background: "none",
              border: "none",
              borderBottom: "1px solid #F5F5F5",
              cursor: "pointer",
              textAlign: "left",
            }}
          >
            {/* Radio circle */}
            <div
              style={{
                width: 22,
                height: 22,
                borderRadius: 11,
                border: `2px solid ${sel === opt.value ? "#8B5CF6" : "#CCC"}`,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                flexShrink: 0,
                transition: "border-color 0.15s",
              }}
            >
              {sel === opt.value && (
                <div
                  style={{
                    width: 11,
                    height: 11,
                    borderRadius: 6,
                    background: "#8B5CF6",
                  }}
                />
              )}
            </div>
            <div>
              <div style={{ fontWeight: 600, fontSize: 14, color: "#111" }}>
                {opt.label}
              </div>
              <div style={{ fontSize: 12, color: "#888" }}>{opt.sub}</div>
            </div>
          </button>
        ))}
      </div>
      <div style={{ padding: "12px 20px", borderTop: "1px solid #F0F0F0" }}>
        <span style={{ fontSize: 12, color: "#888" }}>
          Update your{" "}
          <span style={{ color: "#8B5CF6", fontWeight: 600 }}>
            default message timer
          </span>{" "}
          in Settings
        </span>
      </div>
    </div>
  )
}

function ChatProfileScreen({
  chat,
  onBack,
  onGroupChat,
}: {
  chat: ChatEntry
  onBack: () => void
  onGroupChat: () => void
}) {
  const isGroup = !!chat.isGroup
  const [subScreen, setSubScreen] =
    useState<"main" | "search" | "theme" | "nicknames" | "disappearing">("main")
  const [showOptions, setShowOptions] = useState(false)
  const [muted, setMuted] = useState(false)
  const [chatBg, setChatBg] = useState(0)
  const [disappearing, setDisappearing] =
    useState<"off" | "seen" | "24h" | "7d">("off")
  const [nicknames, setNicknames] = useState<Record<string, string>>({})
  const [mediaVisibility, setMediaVisibility] = useState(true)

  const disappearLabel = {
    off: "Off",
    seen: "Once seen",
    "24h": "24 hours",
    "7d": "7 days",
  }[disappearing]

  if (subScreen === "search")
    return <SearchChatScreen chat={chat} onBack={() => setSubScreen("main")} />
  if (subScreen === "theme")
    return (
      <ThemePickerScreen
        current={chatBg}
        onSelect={(i) => setChatBg(i)}
        onBack={() => setSubScreen("main")}
      />
    )
  if (subScreen === "nicknames")
    return (
      <NicknamesScreen
        chat={chat}
        nicknames={nicknames}
        onSave={(n) => setNicknames(n)}
        onBack={() => setSubScreen("main")}
      />
    )
  if (subScreen === "disappearing")
    return (
      <DisappearingMsgScreen
        current={disappearing}
        onSelect={(v) => setDisappearing(v)}
        onBack={() => setSubScreen("main")}
      />
    )

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 100,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
        overflow: "hidden",
      }}
    >
      {/* Options menu — anchored to top-right, below header */}
      {showOptions && (
        <div
          style={{ position: "absolute", inset: 0, zIndex: 120 }}
          onClick={() => setShowOptions(false)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            style={{
              position: "absolute",
              top: 54,
              right: 12,
              background: "#fff",
              borderRadius: 16,
              minWidth: 200,
              boxShadow: "0 8px 32px rgba(0,0,0,0.16)",
              border: "1px solid #EBEBEB",
              overflow: "hidden",
              animation: "scaleIn 0.15s cubic-bezier(0.22,1,0.36,1)",
            }}
          >
            {[
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <circle
                      cx="9"
                      cy="9"
                      r="7"
                      stroke="#555"
                      strokeWidth="1.4"
                    />
                    <line
                      x1="3"
                      y1="3"
                      x2="15"
                      y2="15"
                      stroke="#555"
                      strokeWidth="1.4"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Restrict",
                color: "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <circle
                      cx="9"
                      cy="9"
                      r="7"
                      stroke="#555"
                      strokeWidth="1.4"
                    />
                    <path
                      d="M6 6h6M6 9h6M6 12h4"
                      stroke="#555"
                      strokeWidth="1.3"
                      strokeLinecap="round"
                    />
                    <line
                      x1="3"
                      y1="3"
                      x2="15"
                      y2="15"
                      stroke="#555"
                      strokeWidth="1.4"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Block",
                color: "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M9 3v6"
                      stroke="#EF4444"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                    <circle cx="9" cy="13" r="1.2" fill="#EF4444" />
                    <path
                      d="M3 16L9 3l6 13H3z"
                      stroke="#EF4444"
                      strokeWidth="1.4"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "Report",
                color: "#EF4444",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M3 13V15H15V13"
                      stroke="#555"
                      strokeWidth="1.4"
                      strokeLinecap="round"
                    />
                    <path
                      d="M9 3v9M6 6l3-3 3 3"
                      stroke="#555"
                      strokeWidth="1.4"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "Share Profile",
                color: "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <rect
                      x="2"
                      y="3"
                      width="14"
                      height="12"
                      rx="2"
                      stroke="#555"
                      strokeWidth="1.4"
                    />
                    <path
                      d="M6 7h6M6 10h4"
                      stroke="#555"
                      strokeWidth="1.3"
                      strokeLinecap="round"
                    />
                    <path
                      d="M12 10v4M10 12l2 2 2-2"
                      stroke="#555"
                      strokeWidth="1.3"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "Export Chat",
                color: "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M3 4h12M5 4V3h8v1M4 4l1 11h8L14 4"
                      stroke="#EF4444"
                      strokeWidth="1.4"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                    <path
                      d="M7 8v4M11 8v4"
                      stroke="#EF4444"
                      strokeWidth="1.3"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Clear Chat",
                color: "#EF4444",
              },
            ].map((item, i, arr) => (
              <button
                key={item.label}
                onClick={() => setShowOptions(false)}
                style={{
                  width: "100%",
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                  padding: "13px 16px",
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  borderBottom:
                    i < arr.length - 1 ? "1px solid #F5F5F5" : "none",
                }}
              >
                {item.svg}
                <span
                  style={{
                    fontSize: 14,
                    color: item.color,
                    fontFamily: "'Outfit',sans-serif",
                    fontWeight: 600,
                  }}
                >
                  {item.label}
                </span>
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "12px 16px",
          borderBottom: "1px solid #EBEBEB",
        }}
      >
        <button
          onClick={onBack}
          style={{ background: "none", border: "none", cursor: "pointer" }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M14 4L7 11l7 7"
              stroke="#111"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <span
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
            fontSize: 16,
            color: "#111",
          }}
        >
          Chat Info
        </span>
        <button
          onClick={() => setShowOptions((s) => !s)}
          style={{
            background: "none",
            border: "none",
            cursor: "pointer",
            padding: 4,
          }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <circle cx="11" cy="5" r="1.6" fill="#444" />
            <circle cx="11" cy="11" r="1.6" fill="#444" />
            <circle cx="11" cy="17" r="1.6" fill="#444" />
          </svg>
        </button>
      </div>

      <div style={{ flex: 1, overflowY: "auto" }}>
        {/* Avatar + name */}
        <div
          style={{
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            padding: "24px 20px 16px",
            gap: 10,
          }}
        >
          <div
            style={{
              width: 90,
              height: 90,
              borderRadius: isGroup ? 28 : 45,
              background: chat.color,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 30,
              fontWeight: 700,
              color: "white",
            }}
          >
            {chat.initials}
          </div>
          <div
            style={{
              fontFamily: "'Outfit',sans-serif",
              fontSize: 22,
              fontWeight: 700,
              color: "#111",
            }}
          >
            {chat.name}
          </div>
          {!isGroup && (
            <div style={{ fontSize: 13, color: "#888" }}>{chat.handle}</div>
          )}
          {isGroup && (
            <div style={{ fontSize: 13, color: "#888" }}>Group · 3 members</div>
          )}
        </div>

        {/* 4 icon buttons */}
        <div
          style={{
            display: "flex",
            justifyContent: "space-around",
            padding: "0 16px 20px",
            borderBottom: "1px solid #F0F0F0",
          }}
        >
          {[
            {
              icon: (
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <circle
                    cx="11"
                    cy="8"
                    r="4"
                    stroke="#111"
                    strokeWidth="1.6"
                  />
                  <path
                    d="M3 20C3 16.5 6.6 14 11 14s8 2.5 8 6"
                    stroke="#111"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                  />
                </svg>
              ),
              label: "Profile",
              action: () => {},
              danger: false,
            },
            {
              icon: (
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <circle cx="9" cy="9" r="6" stroke="#111" strokeWidth="1.6" />
                  <path
                    d="M15 15L20 20"
                    stroke="#111"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                  />
                </svg>
              ),
              label: "Search",
              action: () => setSubScreen("search"),
              danger: false,
            },
            {
              icon: (
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <path
                    d="M11 3C7 3 4 5.7 4 9v5l-2 2.5h18L18 14V9C18 5.7 15 3 11 3z"
                    stroke={muted ? "#EF4444" : "#111"}
                    strokeWidth="1.6"
                    strokeLinejoin="round"
                  />
                  <path
                    d="M9 19a2 2 0 004 0"
                    stroke={muted ? "#EF4444" : "#111"}
                    strokeWidth="1.6"
                  />
                  {muted && (
                    <line
                      x1="3"
                      y1="3"
                      x2="19"
                      y2="19"
                      stroke="#EF4444"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                  )}
                </svg>
              ),
              label: muted ? "Unmute" : "Mute",
              action: () => setMuted((m) => !m),
              danger: muted,
            },
            {
              icon: (
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <circle cx="6" cy="11" r="1.6" fill="#444" />
                  <circle cx="11" cy="11" r="1.6" fill="#444" />
                  <circle cx="16" cy="11" r="1.6" fill="#444" />
                </svg>
              ),
              label: "Options",
              action: () => setShowOptions((s) => !s),
              danger: false,
            },
          ].map((item) => (
            <button
              key={item.label}
              onClick={item.action}
              style={{
                background: "none",
                border: "none",
                cursor: "pointer",
                display: "flex",
                flexDirection: "column",
                alignItems: "center",
                gap: 5,
              }}
            >
              <div
                style={{
                  width: 52,
                  height: 52,
                  borderRadius: 26,
                  background: item.danger ? "#FFF0F0" : "#F5F5F5",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                {item.icon}
              </div>
              <span
                style={{
                  fontSize: 11,
                  color: item.danger ? "#EF4444" : "#555",
                  fontWeight: 500,
                }}
              >
                {item.label}
              </span>
            </button>
          ))}
        </div>

        {/* Rows */}
        {[
          {
            icon: (
              <div
                style={{
                  width: 38,
                  height: 38,
                  borderRadius: 19,
                  background: CHAT_THEMES[chatBg].grad,
                  flexShrink: 0,
                }}
              />
            ),
            label: "Theme",
            sub: CHAT_THEMES[chatBg].label,
            action: () => setSubScreen("theme"),
            chevron: true,
          },
          {
            icon: (
              <div
                style={{
                  width: 38,
                  height: 38,
                  borderRadius: 19,
                  background: "#F0EEFF",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  flexShrink: 0,
                }}
              >
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <path
                    d="M13 3l2 2-8 8H5v-2L13 3z"
                    stroke="#8B5CF6"
                    strokeWidth="1.4"
                    strokeLinejoin="round"
                  />
                  <path
                    d="M2 15h14"
                    stroke="#8B5CF6"
                    strokeWidth="1.3"
                    strokeLinecap="round"
                  />
                </svg>
              </div>
            ),
            label: "Nicknames",
            sub: "Set nicknames for members",
            action: () => setSubScreen("nicknames"),
            chevron: true,
          },
          {
            icon: (
              <div
                style={{
                  width: 38,
                  height: 38,
                  borderRadius: 19,
                  background: "#FFF7ED",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  flexShrink: 0,
                }}
              >
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <circle
                    cx="9"
                    cy="9"
                    r="7"
                    stroke="#F97316"
                    strokeWidth="1.4"
                  />
                  <path
                    d="M9 5v4l2.5 2.5"
                    stroke="#F97316"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                  />
                </svg>
              </div>
            ),
            label: "Disappearing Messages",
            sub: disappearLabel,
            action: () => setSubScreen("disappearing"),
            chevron: true,
          },
        ].map((row) => (
          <button
            key={row.label}
            onClick={row.action}
            style={{
              width: "100%",
              display: "flex",
              alignItems: "center",
              gap: 14,
              padding: "13px 16px",
              background: "none",
              border: "none",
              borderBottom: "1px solid #F5F5F5",
              cursor: "pointer",
              textAlign: "left",
            }}
          >
            {row.icon}
            <div style={{ flex: 1 }}>
              <div style={{ fontWeight: 600, fontSize: 14, color: "#111" }}>
                {row.label}
              </div>
              <div style={{ fontSize: 12, color: "#888" }}>{row.sub}</div>
            </div>
            {row.chevron && (
              <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                <path
                  d="M5 3l4 4-4 4"
                  stroke="#CCC"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            )}
          </button>
        ))}

        {/* Media Visibility toggle */}
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 14,
            padding: "13px 16px",
            borderBottom: "1px solid #F5F5F5",
          }}
        >
          <div
            style={{
              width: 38,
              height: 38,
              borderRadius: 19,
              background: "#F0FFF4",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              flexShrink: 0,
            }}
          >
            <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
              <rect
                x="2"
                y="4"
                width="14"
                height="11"
                rx="2"
                stroke="#10B981"
                strokeWidth="1.4"
              />
              <path
                d="M2 8l5 4 3-3 4 4"
                stroke="#10B981"
                strokeWidth="1.3"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
              <circle cx="6" cy="7" r="1.2" fill="#10B981" />
            </svg>
          </div>
          <div style={{ flex: 1 }}>
            <div style={{ fontWeight: 600, fontSize: 14, color: "#111" }}>
              Media Visibility
            </div>
            <div style={{ fontSize: 12, color: "#888" }}>
              {mediaVisibility
                ? "Saving media to gallery"
                : "Not saving to gallery"}
            </div>
          </div>
          {/* Toggle */}
          <button
            onClick={() => setMediaVisibility((v) => !v)}
            style={{
              width: 44,
              height: 26,
              borderRadius: 13,
              background: mediaVisibility ? "#10B981" : "#D1D5DB",
              border: "none",
              cursor: "pointer",
              position: "relative",
              transition: "background 0.2s",
              flexShrink: 0,
            }}
          >
            <div
              style={{
                position: "absolute",
                top: 3,
                left: mediaVisibility ? 21 : 3,
                width: 20,
                height: 20,
                borderRadius: 10,
                background: "white",
                boxShadow: "0 1px 4px rgba(0,0,0,0.2)",
                transition: "left 0.2s",
              }}
            />
          </button>
        </div>

        {/* Create group chat */}
        <button
          onClick={onGroupChat}
          style={{
            width: "100%",
            display: "flex",
            alignItems: "center",
            gap: 14,
            padding: "13px 16px",
            background: "none",
            border: "none",
            borderBottom: "1px solid #F5F5F5",
            cursor: "pointer",
            textAlign: "left",
          }}
        >
          <div
            style={{
              width: 38,
              height: 38,
              borderRadius: 19,
              background: "#F0FFF4",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              flexShrink: 0,
            }}
          >
            <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
              <circle cx="7" cy="7" r="3" stroke="#10B981" strokeWidth="1.5" />
              <circle
                cx="14"
                cy="7"
                r="2.5"
                stroke="#10B981"
                strokeWidth="1.3"
              />
              <path
                d="M1 17c0-3 2.7-5 6-5s6 2 6 5"
                stroke="#10B981"
                strokeWidth="1.5"
                strokeLinecap="round"
              />
              <path
                d="M14 10c2 .5 4 1.8 4 4.5"
                stroke="#10B981"
                strokeWidth="1.3"
                strokeLinecap="round"
              />
              <path
                d="M17 7v4M15 9h4"
                stroke="#10B981"
                strokeWidth="1.3"
                strokeLinecap="round"
              />
            </svg>
          </div>
          <div style={{ flex: 1 }}>
            <div style={{ fontWeight: 600, fontSize: 14, color: "#111" }}>
              Create a group chat
            </div>
            <div style={{ fontSize: 12, color: "#888" }}>
              Add {chat.name} and others
            </div>
          </div>
          <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
            <path
              d="M5 3l4 4-4 4"
              stroke="#CCC"
              strokeWidth="1.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>

        {/* Shared media */}
        <SharedMediaTabs />
      </div>
    </div>
  )
}

function SharedMediaTabs() {
  const [tab, setTab] = useState<"media" | "reels">("media")
  const mediaImgs = [
    "https://images.unsplash.com/photo-1508700929628-666bc8bd84ea?w=120&h=120&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1536129808005-fae894214c73?w=120&h=120&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1542648870-438579cbd0ba?w=120&h=120&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1576967402682-19976eb930f2?w=120&h=120&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1583795484071-3c453e3a7c71?w=120&h=120&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1618244965061-1d27b208d6e8?w=120&h=120&fit=crop&auto=format",
  ]
  return (
    <div>
      <div style={{ display: "flex", borderBottom: "1px solid #F0F0F0" }}>
        {(["media", "reels"] as const).map((t) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            style={{
              flex: 1,
              height: 44,
              background: "none",
              border: "none",
              cursor: "pointer",
              borderBottom:
                tab === t ? "2px solid #8B5CF6" : "2px solid transparent",
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
              fontSize: 13,
              color: tab === t ? "#8B5CF6" : "#888",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              gap: 6,
            }}
          >
            {t === "media" ? (
              <>
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <rect
                    x="1"
                    y="1"
                    width="6"
                    height="6"
                    rx="1"
                    stroke="currentColor"
                    strokeWidth="1.3"
                  />
                  <rect
                    x="9"
                    y="1"
                    width="6"
                    height="6"
                    rx="1"
                    stroke="currentColor"
                    strokeWidth="1.3"
                  />
                  <rect
                    x="1"
                    y="9"
                    width="6"
                    height="6"
                    rx="1"
                    stroke="currentColor"
                    strokeWidth="1.3"
                  />
                  <rect
                    x="9"
                    y="9"
                    width="6"
                    height="6"
                    rx="1"
                    stroke="currentColor"
                    strokeWidth="1.3"
                  />
                </svg>
                Images
              </>
            ) : (
              <>
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <rect
                    x="1"
                    y="2"
                    width="14"
                    height="12"
                    rx="2"
                    stroke="currentColor"
                    strokeWidth="1.3"
                  />
                  <path d="M6 6l5 2.5L6 11V6z" fill="currentColor" />
                </svg>
                Reels
              </>
            )}
          </button>
        ))}
      </div>
      {tab === "media" && (
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr 1fr",
            gap: 2,
            padding: "2px 0",
          }}
        >
          {mediaImgs.map((src, i) => (
            <div
              key={i}
              style={{
                aspectRatio: "1",
                overflow: "hidden",
                background: "#F0F0F0",
                cursor: "pointer",
              }}
            >
              <img
                src={src}
                alt=""
                style={{ width: "100%", height: "100%", objectFit: "cover" }}
              />
            </div>
          ))}
        </div>
      )}
      {tab === "reels" && (
        <div
          style={{
            display: "grid",
            gridTemplateColumns: "1fr 1fr",
            gap: 2,
            padding: "2px 0",
          }}
        >
          {mediaImgs.slice(0, 4).map((src, i) => (
            <div
              key={i}
              style={{
                position: "relative",
                aspectRatio: "9/14",
                overflow: "hidden",
                background: "#F0F0F0",
                cursor: "pointer",
              }}
            >
              <img
                src={src}
                alt=""
                style={{ width: "100%", height: "100%", objectFit: "cover" }}
              />
              <div
                style={{
                  position: "absolute",
                  inset: 0,
                  background: "rgba(0,0,0,0.25)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <div
                  style={{
                    width: 36,
                    height: 36,
                    borderRadius: 18,
                    background: "rgba(255,255,255,0.85)",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                  }}
                >
                  <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                    <polygon points="3,1 13,7 3,13" fill="#111" />
                  </svg>
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

// ─── Chat View ─────────────────────────────────────────────────────────────────
const MEDIA_URLS = [
  "https://images.unsplash.com/photo-1506905925346-21bda4d32df4?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1531746020798-e6953c6e8e04?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1518020382113-a7e8fc38eac9?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1540553016722-983e48a2cd10?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1470770903676-69b98201ea1c?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1519125323398-675f0ddb6308?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1500462918059-b1a0cb512f1d?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1487017159836-4e23ece2e4cf?w=200&h=200&fit=crop",
  "https://images.unsplash.com/photo-1476514525535-07fb3b4ae5f1?w=200&h=200&fit=crop",
]

function ChatMediaScreen({
  chat,
  msgs,
  onBack,
}: {
  chat: ChatEntry
  msgs: any[]
  onBack: () => void
}) {
  const [tab, setTab] = useState<"media" | "docs" | "links">("media")
  const chatMedia = msgs.filter((m) => m.type === "image" || m.type === "video")
  // Pad with extras if few
  const allMedia = [
    ...chatMedia.map((m) => ({ url: m.mediaUrl, video: m.type === "video" })),
    ...MEDIA_URLS.slice(chatMedia.length).map((url) => ({ url, video: false })),
  ]

  const DOCS = [
    { name: "Project_Brief.pdf", size: "2.4 MB", date: "Today" },
    { name: "Design_Assets.zip", size: "18.1 MB", date: "Yesterday" },
    { name: "Meeting_Notes.docx", size: "340 KB", date: "Mon" },
    { name: "Budget_2026.xlsx", size: "1.2 MB", date: "Last week" },
  ]
  const LINKS = [
    {
      title: "Figma Design System",
      url: "figma.com/file/xani-ds",
      date: "Today",
    },
    {
      title: "Xani App Roadmap",
      url: "notion.so/xani/roadmap",
      date: "Yesterday",
    },
    { title: "Dance Trend Reference", url: "tiktok.com/@trend", date: "Mon" },
    { title: "Unsplash Free Photos", url: "unsplash.com", date: "Last week" },
  ]

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 95,
        background: "#fff",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 12,
          padding: "12px 16px",
          borderBottom: "1px solid #EBEBEB",
          flexShrink: 0,
        }}
      >
        <button
          onClick={onBack}
          style={{
            background: "none",
            border: "none",
            cursor: "pointer",
            padding: 4,
          }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M14 4L7 11l7 7"
              stroke="#111"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <div style={{ flex: 1 }}>
          <div
            style={{
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
              fontSize: 16,
              color: "#111",
            }}
          >
            Media, Links & Docs
          </div>
          <div
            style={{
              fontFamily: "'Outfit',sans-serif",
              fontSize: 12,
              color: "#888",
            }}
          >
            {chat.name}
          </div>
        </div>
      </div>
      {/* Tabs */}
      <div
        style={{
          display: "flex",
          borderBottom: "1px solid #EBEBEB",
          flexShrink: 0,
        }}
      >
        {(["media", "docs", "links"] as const).map((t) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            style={{
              flex: 1,
              padding: "12px 0",
              background: "none",
              border: "none",
              cursor: "pointer",
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
              fontSize: 13,
              color: tab === t ? "#8B5CF6" : "#999",
              borderBottom: `2px solid ${
                tab === t ? "#8B5CF6" : "transparent"
              }`,
              textTransform: "capitalize",
            }}
          >
            {t === "media" ? "Media" : t === "docs" ? "Docs" : "Links"}
          </button>
        ))}
      </div>
      {/* Content */}
      <div style={{ flex: 1, overflowY: "auto" }}>
        {tab === "media" && (
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "1fr 1fr 1fr",
              gap: 2,
              padding: 2,
            }}
          >
            {allMedia.map((item, i) => (
              <div
                key={i}
                style={{
                  position: "relative",
                  aspectRatio: "1",
                  overflow: "hidden",
                }}
              >
                <img
                  src={item.url}
                  alt=""
                  style={{
                    width: "100%",
                    height: "100%",
                    objectFit: "cover",
                    display: "block",
                  }}
                />
                {item.video && (
                  <div
                    style={{
                      position: "absolute",
                      inset: 0,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      background: "rgba(0,0,0,0.2)",
                    }}
                  >
                    <div
                      style={{
                        width: 30,
                        height: 30,
                        borderRadius: 15,
                        background: "rgba(255,255,255,0.85)",
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                      }}
                    >
                      <svg
                        width="11"
                        height="11"
                        viewBox="0 0 11 11"
                        fill="none"
                      >
                        <polygon points="2,1 10,5.5 2,10" fill="#111" />
                      </svg>
                    </div>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
        {tab === "docs" && (
          <div style={{ padding: "8px 0" }}>
            {DOCS.map((doc, i) => (
              <div
                key={i}
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 14,
                  padding: "14px 18px",
                  borderBottom: "1px solid #F5F5F5",
                }}
              >
                <div
                  style={{
                    width: 44,
                    height: 44,
                    borderRadius: 10,
                    background: "#FEF3C7",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    flexShrink: 0,
                  }}
                >
                  <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                    <rect
                      x="4"
                      y="2"
                      width="14"
                      height="18"
                      rx="2"
                      fill="#F59E0B"
                      opacity="0.3"
                    />
                    <path
                      d="M4 2h9l5 5v13a2 2 0 01-2 2H5a2 2 0 01-2-2V4a2 2 0 012-2z"
                      stroke="#F59E0B"
                      strokeWidth="1.4"
                    />
                    <path
                      d="M13 2v5h5"
                      stroke="#F59E0B"
                      strokeWidth="1.4"
                      strokeLinecap="round"
                    />
                    <path
                      d="M7 12h8M7 15h5"
                      stroke="#F59E0B"
                      strokeWidth="1.3"
                      strokeLinecap="round"
                    />
                  </svg>
                </div>
                <div style={{ flex: 1 }}>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 600,
                      fontSize: 14,
                      color: "#111",
                    }}
                  >
                    {doc.name}
                  </div>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontSize: 12,
                      color: "#888",
                      marginTop: 2,
                    }}
                  >
                    {doc.size} · {doc.date}
                  </div>
                </div>
                <button
                  style={{
                    background: "none",
                    border: "none",
                    cursor: "pointer",
                    padding: 6,
                  }}
                >
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M9 3v9M6 9l3 3 3-3"
                      stroke="#8B5CF6"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                    <path
                      d="M3 15h12"
                      stroke="#8B5CF6"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                    />
                  </svg>
                </button>
              </div>
            ))}
          </div>
        )}
        {tab === "links" && (
          <div style={{ padding: "8px 0" }}>
            {LINKS.map((link, i) => (
              <div
                key={i}
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 14,
                  padding: "14px 18px",
                  borderBottom: "1px solid #F5F5F5",
                }}
              >
                <div
                  style={{
                    width: 44,
                    height: 44,
                    borderRadius: 10,
                    background: "#EDE9FE",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    flexShrink: 0,
                  }}
                >
                  <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                    <path
                      d="M10 13a5 5 0 007.54.54l3-3a5 5 0 00-7.07-7.07l-1.72 1.71"
                      stroke="#8B5CF6"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                    <path
                      d="M14 11a5 5 0 00-7.54-.54l-3 3a5 5 0 007.07 7.07l1.71-1.71"
                      stroke="#8B5CF6"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                </div>
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 600,
                      fontSize: 14,
                      color: "#111",
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {link.title}
                  </div>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontSize: 12,
                      color: "#8B5CF6",
                      marginTop: 2,
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {link.url}
                  </div>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontSize: 11,
                      color: "#aaa",
                      marginTop: 1,
                    }}
                  >
                    {link.date}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}

function ChatView({ chat, onBack }: { chat: ChatEntry onBack: () => void }) {
  const isGroup = !!chat.isGroup
  const messages = isGroup ? GROUP_MESSAGES : DUMMY_MESSAGES
  const [input, setInput] = useState("")
  const [localMsgs, setLocalMsgs] = useState(messages)
  const [showAttach, setShowAttach] = useState(false)
  const [screen, setScreen] =
    useState<"chat" | "profile" | "audioCall" | "videoCall" | "media">("chat")
  const [isRecording, setIsRecording] = useState(false)
  const [isPaused, setIsPaused] = useState(false)
  const [recordSecs, setRecordSecs] = useState(0)
  const [showChatMenu, setShowChatMenu] = useState(false)
  const [readReceipts, setReadReceipts] = useState(true)
  // Long-press / reactions
  const [longPressId, setLongPressId] = useState<number | null>(null)
  const longPressTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [reactedMsgs, setReactedMsgs] = useState<Record<number, string>>({})
  const [showEmojiSheet, setShowEmojiSheet] = useState(false)
  const [emojiSheetMsgId, setEmojiSheetMsgId] = useState<number | null>(null)
  const [emojiSearch, setEmojiSearch] = useState("")
  const [emojiCategory, setEmojiCategory] = useState(0)
  // Reply
  const [replyTo, setReplyTo] = useState<{
    id: number
    from: string
    text: string
  } | null>(null)
  // Share Profile sheet
  const [showShareProfile, setShowShareProfile] = useState(false)
  const [shareSearch, setShareSearch] = useState("")
  const [shareSelected, setShareSelected] = useState<Set<number>>(new Set())
  const [shareNote, setShareNote] = useState("")
  // Forward sheet
  const [forwardMsg, setForwardMsg] = useState<{
    id: number
    text: string
  } | null>(null)
  const [fwdSearch, setFwdSearch] = useState("")
  const [fwdSelected, setFwdSelected] = useState<Set<number>>(new Set())
  const [fwdNote, setFwdNote] = useState("")
  // Pin
  const [pinnedMsgId, setPinnedMsgId] = useState<number | null>(null)
  const [highlightId, setHighlightId] = useState<number | null>(null)
  // Long-press Y for popup positioning
  const [longPressY, setLongPressY] = useState(300)
  // Message info
  const [infoMsg, setInfoMsg] = useState<any | null>(null)
  const messagesEnd = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const msgRefs = useRef<Record<number, HTMLDivElement | null>>({})

  useEffect(() => {
    if (!isRecording || isPaused) return
    const t = setInterval(() => setRecordSecs((s) => s + 1), 1000)
    return () => clearInterval(t)
  }, [isRecording, isPaused])

  function startRecording() {
    setIsRecording(true)
    setIsPaused(false)
    setRecordSecs(0)
    setShowAttach(false)
  }
  function cancelRecording() {
    setIsRecording(false)
    setIsPaused(false)
    setRecordSecs(0)
  }
  function sendRecording() {
    setLocalMsgs((m) => [
      ...m,
      {
        id: Date.now(),
        from: "me",
        text: `🎤 Voice message · ${String(Math.floor(recordSecs / 60)).padStart(2, "0")}:${String(recordSecs % 60).padStart(2, "0")}`,
        time: new Date().toLocaleTimeString("en-US", {
          hour: "2-digit",
          minute: "2-digit",
        }),
        initials: "ME",
        color: "#8B5CF6",
      },
    ])
    cancelRecording()
    setTimeout(
      () => messagesEnd.current?.scrollIntoView({ behavior: "smooth" }),
      60,
    )
  }
  const recFmt = (s: number) =>
    `${String(Math.floor(s / 60)).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}`
  const waveBars = [
    14, 22, 10, 28, 18, 32, 12, 26, 20, 16, 30, 8, 24, 34, 14, 20, 28, 10, 18,
    24,
  ]

  // ── Vanish mode (swipe-up with progress ring) ──
  const [vanish, setVanish] = useState(false)
  const [swipeProgress, setSwipeProgress] = useState(0) // 0..1
  const touchStartY = useRef(0)

  function onMsgsTouchStart(e: React.TouchEvent) {
    touchStartY.current = e.touches[0].clientY
    setSwipeProgress(0)
  }
  function onMsgsTouchMove(e: React.TouchEvent) {
    const dy = touchStartY.current - e.touches[0].clientY
    setSwipeProgress(Math.min(Math.max(dy / 90, 0), 1))
  }
  function onMsgsTouchEnd(e: React.TouchEvent) {
    const dy = touchStartY.current - e.changedTouches[0].clientY
    if (dy >= 90) {
      setVanish((v) => !v)
    }
    // animate ring back to 0
    setSwipeProgress(0)
  }

  // theme tokens based on vanish mode
  const V = vanish
    ? {
        bg: "#0d0d12",
        headerBg: "#0d0d12",
        headerBorder: "rgba(255,255,255,0.06)",
        headerChevron: "rgba(255,255,255,0.8)",
        nameColor: "#fff",
        subtitleColor: "#34D399",
        callBtnBg: "rgba(255,255,255,0.08)",
        callBtnIcon: "rgba(255,255,255,0.7)",
        datePillBg: "rgba(255,255,255,0.08)",
        datePillColor: "rgba(255,255,255,0.4)",
        msgsBg: "#0d0d12",
        theirBubble: "rgba(255,255,255,0.08)",
        theirText: "rgba(255,255,255,0.9)",
        inputBg: "rgba(255,255,255,0.07)",
        inputBorder: "rgba(255,255,255,0.1)",
        inputFieldBg: "rgba(255,255,255,0.06)",
        inputPlaceholder: "rgba(255,255,255,0.3)",
        inputText: "#fff",
        attachIcon: "rgba(255,255,255,0.5)",
      }
    : {
        bg: "#fff",
        headerBg: "#fff",
        headerBorder: "#EBEBEB",
        headerChevron: "#111",
        nameColor: "#111",
        subtitleColor: "#10B981",
        callBtnBg: "#F5F5F5",
        callBtnIcon: "#555",
        datePillBg: "#F0F0F0",
        datePillColor: "#888",
        msgsBg: "#fff",
        theirBubble: "#F0F0F0",
        theirText: "#111",
        inputBg: "#fff",
        inputBorder: "#EBEBEB",
        inputFieldBg: "#F0F0F0",
        inputPlaceholder: "#aaa",
        inputText: "#111",
        attachIcon: "#888",
      }

  function startLongPress(id: number, y: number) {
    longPressTimer.current = setTimeout(() => {
      setLongPressId(id)
      setLongPressY(y)
    }, 420)
  }
  function cancelLongPress() {
    if (longPressTimer.current) clearTimeout(longPressTimer.current)
  }
  function dismissLongPress() {
    setLongPressId(null)
  }
  function scrollToMsg(id: number) {
    const el = msgRefs.current[id]
    if (el) {
      el.scrollIntoView({ behavior: "smooth", block: "center" })
    }
    setHighlightId(id)
    setTimeout(() => setHighlightId(null), 900)
  }

  function send() {
    if (!input.trim()) return
    const newMsg: any = {
      id: Date.now(),
      from: "me",
      text: input.trim(),
      time: new Date().toLocaleTimeString("en-US", {
        hour: "2-digit",
        minute: "2-digit",
      }),
      initials: "ME",
      color: "#8B5CF6",
    }
    if (replyTo) newMsg.replyTo = replyTo
    setLocalMsgs((m) => [...m, newMsg])
    setInput("")
    setReplyTo(null)
    setTimeout(
      () => messagesEnd.current?.scrollIntoView({ behavior: "smooth" }),
      60,
    )
  }

  if (screen === "audioCall")
    return <AudioCallScreen chat={chat} onEnd={() => setScreen("chat")} />
  if (screen === "videoCall")
    return <VideoCallScreen chat={chat} onEnd={() => setScreen("chat")} />
  if (screen === "profile")
    return (
      <ChatProfileScreen
        chat={chat}
        onBack={() => setScreen("chat")}
        onGroupChat={() => setScreen("chat")}
      />
    )
  if (screen === "media")
    return (
      <ChatMediaScreen
        chat={chat}
        msgs={localMsgs}
        onBack={() => setScreen("chat")}
      />
    )

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 95,
        background: V.bg,
        display: "flex",
        flexDirection: "column",
        transition: "background 0.4s ease",
      }}
    >
      {/* Vanish mode active banner */}
      {vanish && (
        <div
          style={{
            background: "linear-gradient(90deg,#8B5CF6,#EC4899)",
            padding: "6px 16px",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            gap: 8,
            flexShrink: 0,
          }}
        >
          <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
            <path
              d="M7 1l1.5 3L12 5l-2.5 2.4.6 3.4L7 9.2 3.9 10.8l.6-3.4L2 5l3.5-.9L7 1Z"
              fill="white"
            />
          </svg>
          <span
            style={{
              fontSize: 12,
              fontWeight: 700,
              color: "white",
              fontFamily: "'Outfit',sans-serif",
              letterSpacing: 0.3,
            }}
          >
            Vanish Mode · Messages disappear after seen
          </span>
        </div>
      )}

      {/* Header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 8,
          padding: "10px 12px",
          borderBottom: `1px solid ${V.headerBorder}`,
          background: V.headerBg,
          transition: "background 0.4s ease, border-color 0.4s ease",
        }}
      >
        <button
          onClick={onBack}
          style={{
            background: "none",
            border: "none",
            cursor: "pointer",
            padding: 4,
            flexShrink: 0,
          }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M14 4L7 11l7 7"
              stroke={V.headerChevron}
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <button
          onClick={() => setScreen("profile")}
          style={{
            display: "flex",
            alignItems: "center",
            gap: 10,
            flex: 1,
            background: "none",
            border: "none",
            cursor: "pointer",
            textAlign: "left",
            minWidth: 0,
          }}
        >
          <div
            style={{
              width: 40,
              height: 40,
              borderRadius: isGroup ? 12 : 20,
              background: chat.color,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              fontSize: 13,
              fontWeight: 700,
              color: "white",
              flexShrink: 0,
              boxShadow: vanish ? `0 0 0 2px ${chat.color}60` : "none",
              transition: "box-shadow 0.3s",
            }}
          >
            {isGroup ? (
              <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                <circle cx="7" cy="7" r="3" fill="white" opacity="0.9" />
                <circle cx="14" cy="7" r="2.5" fill="white" opacity="0.7" />
                <path
                  d="M1 17c0-3 2.7-5 6-5s6 2 6 5"
                  stroke="white"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  opacity="0.9"
                />
                <path
                  d="M14 10c2 .5 4 1.8 4 4.5"
                  stroke="white"
                  strokeWidth="1.3"
                  strokeLinecap="round"
                  opacity="0.7"
                />
              </svg>
            ) : (
              chat.initials
            )}
          </div>
          <div style={{ minWidth: 0 }}>
            <div
              style={{
                fontWeight: 700,
                fontSize: 15,
                color: V.nameColor,
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
                transition: "color 0.3s",
              }}
            >
              {chat.name}
            </div>
            <div
              style={{
                fontSize: 11,
                color: V.subtitleColor,
                fontWeight: 600,
                transition: "color 0.3s",
              }}
            >
              {isGroup
                ? `${chat.members?.length ?? 3} members`
                : vanish
                  ? "✨ Vanish mode on"
                  : "Online"}
            </div>
          </div>
        </button>
        <button
          onClick={() => setScreen("audioCall")}
          style={{
            width: 36,
            height: 36,
            borderRadius: 18,
            background: V.callBtnBg,
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            flexShrink: 0,
            transition: "background 0.3s",
          }}
        >
          <svg width="19" height="19" viewBox="0 0 19 19" fill="none">
            <path
              d="M3.5 3.5C3.5 3.5 5 2 6.5 3.5L8 5c.7.7.7 1.8 0 2.5L7 8.5C7.8 9.8 9.2 11.2 10.5 12l1-.9c.7-.7 1.8-.7 2.5 0l1.5 1.5c1.5 1.5 0 3 0 3C8 19.5 -.5 11 3.5 3.5z"
              fill={V.callBtnIcon}
            />
          </svg>
        </button>
        <button
          onClick={() => setScreen("videoCall")}
          style={{
            width: 36,
            height: 36,
            borderRadius: 18,
            background: V.callBtnBg,
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            flexShrink: 0,
            transition: "background 0.3s",
          }}
        >
          <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
            <rect
              x="1"
              y="5"
              width="12"
              height="10"
              rx="2.5"
              fill={V.callBtnIcon}
            />
            <path d="M13 8.5l5.5-3v9L13 11.5V8.5z" fill={V.callBtnIcon} />
          </svg>
        </button>
        {/* Three-dot menu */}
        <button
          onClick={() => setShowChatMenu((s) => !s)}
          style={{
            width: 36,
            height: 36,
            borderRadius: 18,
            background: V.callBtnBg,
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            flexShrink: 0,
            transition: "background 0.3s",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <circle cx="9" cy="3.5" r="1.5" fill={V.callBtnIcon} />
            <circle cx="9" cy="9" r="1.5" fill={V.callBtnIcon} />
            <circle cx="9" cy="14.5" r="1.5" fill={V.callBtnIcon} />
          </svg>
        </button>
      </div>

      {/* Chat header dropdown menu */}
      {showChatMenu && (
        <div
          style={{ position: "absolute", inset: 0, zIndex: 96 }}
          onClick={() => setShowChatMenu(false)}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            style={{
              position: "absolute",
              top: 58,
              right: 10,
              background: vanish ? "#1a1a2e" : "#fff",
              borderRadius: 16,
              minWidth: 210,
              boxShadow: "0 8px 32px rgba(0,0,0,0.18)",
              border: vanish
                ? "1px solid rgba(255,255,255,0.08)"
                : "1px solid #EBEBEB",
              overflow: "hidden",
              animation: "scaleIn 0.15s cubic-bezier(0.22,1,0.36,1)",
              zIndex: 97,
            }}
          >
            {/* Read Receipts toggle row */}
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 12,
                padding: "13px 16px",
                borderBottom: `1px solid ${
                  vanish ? "rgba(255,255,255,0.06)" : "#F5F5F5"
                }`,
              }}
            >
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                <path
                  d="M2 9l4 4L10 9M7 9l4 4 5-8"
                  stroke={
                    readReceipts
                      ? "#3B82F6"
                      : vanish
                        ? "rgba(255,255,255,0.5)"
                        : "#555"
                  }
                  strokeWidth="1.6"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
              <span
                style={{
                  fontSize: 14,
                  color: vanish ? "#fff" : "#111",
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 600,
                  flex: 1,
                }}
              >
                Read Receipts
              </span>
              <div
                onClick={() => setReadReceipts((r) => !r)}
                style={{
                  width: 42,
                  height: 24,
                  borderRadius: 12,
                  background: readReceipts
                    ? "#3B82F6"
                    : vanish
                      ? "rgba(255,255,255,0.15)"
                      : "#D1D5DB",
                  cursor: "pointer",
                  position: "relative",
                  transition: "background 0.2s",
                  flexShrink: 0,
                }}
              >
                <div
                  style={{
                    position: "absolute",
                    top: 3,
                    left: readReceipts ? 20 : 3,
                    width: 18,
                    height: 18,
                    borderRadius: 9,
                    background: "#fff",
                    boxShadow: "0 1px 3px rgba(0,0,0,0.25)",
                    transition: "left 0.2s",
                  }}
                />
              </div>
            </div>
            {[
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <rect
                      x="2"
                      y="2"
                      width="6"
                      height="6"
                      rx="1.5"
                      fill={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                    />
                    <rect
                      x="10"
                      y="2"
                      width="6"
                      height="6"
                      rx="1.5"
                      fill={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                    />
                    <rect
                      x="2"
                      y="10"
                      width="6"
                      height="6"
                      rx="1.5"
                      fill={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                    />
                    <path
                      d="M10 13h6M13 10v6"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.5"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Media, Links & Docs",
                action: () => {
                  setShowChatMenu(false)
                  setScreen("media")
                },
                color: vanish ? "#fff" : "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <circle
                      cx="9"
                      cy="9"
                      r="6"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.4"
                    />
                    <path
                      d="M6 9l2 2 4-4"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.4"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "Mark as Read",
                action: () => setShowChatMenu(false),
                color: vanish ? "#fff" : "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M9 2C5.7 2 3 4.7 3 8v4l-2 2h16l-2-2V8C15 4.7 12.3 2 9 2z"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.4"
                      strokeLinejoin="round"
                    />
                    <path
                      d="M7 14a2 2 0 004 0"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.4"
                    />
                  </svg>
                ),
                label: "Mute Notifications",
                action: () => setShowChatMenu(false),
                color: vanish ? "#fff" : "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M3 13V15H15V13"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.4"
                      strokeLinecap="round"
                    />
                    <path
                      d="M9 3v9M6 6l3-3 3 3"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.4"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "Share Profile",
                action: () => {
                  setShowChatMenu(false)
                  setShowShareProfile(true)
                },
                color: vanish ? "#fff" : "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <rect
                      x="2"
                      y="3"
                      width="14"
                      height="12"
                      rx="2"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.4"
                    />
                    <path
                      d="M6 7h6M6 10h4"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.3"
                      strokeLinecap="round"
                    />
                    <path
                      d="M12 10v4M10 12l2 2 2-2"
                      stroke={vanish ? "rgba(255,255,255,0.6)" : "#555"}
                      strokeWidth="1.3"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "Export Chat",
                action: () => setShowChatMenu(false),
                color: vanish ? "#fff" : "#111",
              },
              {
                svg: (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M3 4h12M5 4V3h8v1M4 4l1 11h8L14 4"
                      stroke="#EF4444"
                      strokeWidth="1.4"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                    <path
                      d="M7 8v4M11 8v4"
                      stroke="#EF4444"
                      strokeWidth="1.3"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Clear Chat",
                action: () => {
                  setLocalMsgs([])
                  setShowChatMenu(false)
                },
                color: "#EF4444",
              },
            ].map((item, i, arr) => (
              <button
                key={item.label}
                onClick={item.action}
                style={{
                  width: "100%",
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                  padding: "13px 16px",
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  borderBottom:
                    i < arr.length - 1
                      ? `1px solid ${
                          vanish ? "rgba(255,255,255,0.06)" : "#F5F5F5"
                        }`
                      : "none",
                }}
              >
                {item.svg}
                <span
                  style={{
                    fontSize: 14,
                    color: item.color,
                    fontFamily: "'Outfit',sans-serif",
                    fontWeight: 600,
                  }}
                >
                  {item.label}
                </span>
              </button>
            ))}
          </div>
        </div>
      )}

      {/* Pinned message banner */}
      {pinnedMsgId !== null &&
        (() => {
          const pm = localMsgs.find((m) => m.id === pinnedMsgId)
          if (!pm) return null
          const preview =
            (pm as any).type === "image"
              ? "📷 Photo"
              : (pm as any).type === "video"
                ? "🎥 Video"
                : pm.text
          return (
            <div
              onClick={() => scrollToMsg(pinnedMsgId)}
              style={{
                display: "flex",
                alignItems: "center",
                gap: 10,
                padding: "7px 14px",
                background: vanish ? "rgba(139,92,246,0.15)" : "#F8F5FF",
                borderBottom: `1px solid ${
                  vanish ? "rgba(139,92,246,0.2)" : "#EDE9FE"
                }`,
                flexShrink: 0,
                cursor: "pointer",
                width: "100%",
              }}
            >
              <div
                style={{
                  width: 3,
                  height: 28,
                  borderRadius: 2,
                  background: "linear-gradient(#8B5CF6,#EC4899)",
                  flexShrink: 0,
                }}
              />
              <div style={{ flex: 1, minWidth: 0 }}>
                <div
                  style={{
                    fontSize: 10,
                    fontWeight: 700,
                    color: "#8B5CF6",
                    fontFamily: "'Outfit',sans-serif",
                    letterSpacing: 0.3,
                  }}
                >
                  📌 Pinned Message
                </div>
                <div
                  style={{
                    fontSize: 12,
                    color: vanish ? "rgba(255,255,255,0.7)" : "#555",
                    fontFamily: "'Outfit',sans-serif",
                    overflow: "hidden",
                    textOverflow: "ellipsis",
                    whiteSpace: "nowrap",
                  }}
                >
                  {preview.length > 50 ? preview.slice(0, 50) + "…" : preview}
                </div>
              </div>
              <button
                onClick={(e) => {
                  e.stopPropagation()
                  setPinnedMsgId(null)
                }}
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  padding: 4,
                  flexShrink: 0,
                }}
              >
                <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                  <path
                    d="M3 3l8 8M11 3L3 11"
                    stroke="#9CA3AF"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                  />
                </svg>
              </button>
            </div>
          )
        })()}

      {/* Date pill */}
      <div
        style={{
          display: "flex",
          justifyContent: "center",
          padding: "10px 0 4px",
          flexShrink: 0,
        }}
      >
        <span
          style={{
            background: V.datePillBg,
            borderRadius: 20,
            padding: "3px 12px",
            fontSize: 11,
            color: V.datePillColor,
            fontWeight: 500,
            transition: "background 0.3s, color 0.3s",
          }}
        >
          Today
        </span>
      </div>

      {/* Messages — swipe-up gesture target */}
      <div
        onTouchStart={onMsgsTouchStart}
        onTouchMove={onMsgsTouchMove}
        onTouchEnd={onMsgsTouchEnd}
        style={{
          flex: 1,
          overflowY: "auto",
          padding: "4px 16px 8px",
          display: "flex",
          flexDirection: "column",
          gap: 6,
          background: V.msgsBg,
          transition: "background 0.4s ease",
          position: "relative",
        }}
      >
        {/* Long-press overlay backdrop */}
        {longPressId !== null && (
          <div
            style={{
              position: "fixed",
              inset: 0,
              zIndex: 200,
              background: "rgba(0,0,0,0.45)",
            }}
            onClick={dismissLongPress}
          />
        )}

        {localMsgs.map((msg, i) => {
          const isMe = msg.from === "me"
          const showAvatar =
            !isMe && isGroup && (i === 0 || localMsgs[i - 1].from !== msg.from)
          const showName = !isMe && isGroup && showAvatar
          const isLast = i === localMsgs.length - 1
          const isLongPressed = longPressId === msg.id
          const reaction = reactedMsgs[msg.id]
          const msgReplyTo = (msg as any).replyTo
          const msgType = (msg as any).type // "image" | "video" | undefined
          const mediaUrl = (msg as any).mediaUrl
          const isMedia = msgType === "image" || msgType === "video"
          const isHighlighted = highlightId === msg.id
          const isRead = isLast && readReceipts
          // popup opens above for bottom msgs, below for top msgs (i <= 1)
          const popupAbove = i > 1

          const contextActions = [
            {
              icon: (
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <path
                    d="M3 14l1.5-4L12 3l3 3-7.5 7.5L3 14z"
                    stroke="#333"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                  <path
                    d="M10 5l3 3"
                    stroke="#333"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                  />
                </svg>
              ),
              label: "Reply",
              action: () => {
                setReplyTo({
                  id: msg.id,
                  from: isMe ? "You" : msg.from,
                  text: isMedia
                    ? msgType === "video"
                      ? "🎥 Video"
                      : "📷 Photo"
                    : msg.text,
                })
                dismissLongPress()
                setTimeout(() => inputRef.current?.focus(), 100)
              },
            },
            {
              icon: (
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <path
                    d="M2 9l5-5v3c4 0 8 2.5 9 8-2-3.5-5-5-9-5v3L2 9z"
                    stroke="#333"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              ),
              label: "Forward",
              action: () => {
                setForwardMsg({
                  id: msg.id,
                  text: isMedia
                    ? msgType === "video"
                      ? "🎥 Video"
                      : "📷 Photo"
                    : msg.text,
                })
                dismissLongPress()
              },
            },
            {
              icon: (
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <rect
                    x="3"
                    y="3"
                    width="12"
                    height="12"
                    rx="2"
                    stroke="#333"
                    strokeWidth="1.4"
                  />
                  <path
                    d="M6 7h6M6 10h4"
                    stroke="#333"
                    strokeWidth="1.3"
                    strokeLinecap="round"
                  />
                </svg>
              ),
              label: "Copy",
              action: () => {
                navigator.clipboard?.writeText(msg.text)
                dismissLongPress()
              },
            },
            ...(isMedia
              ? [
                  {
                    icon: (
                      <svg
                        width="18"
                        height="18"
                        viewBox="0 0 18 18"
                        fill="none"
                      >
                        <path
                          d="M9 3v9M6 9l3 3 3-3"
                          stroke="#333"
                          strokeWidth="1.4"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                        <path
                          d="M3 15h12"
                          stroke="#333"
                          strokeWidth="1.4"
                          strokeLinecap="round"
                        />
                      </svg>
                    ),
                    label: "Download",
                    action: dismissLongPress,
                  },
                ]
              : []),
            {
              icon:
                pinnedMsgId === msg.id ? (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M10.5 2.5l5 5-1.5 1.5-1-1L10 11l.5 5.5L9 18l-1.5-1.5.5-5.5L4.5 8l-1 1L2 7.5l8-6z"
                      fill="#8B5CF6"
                    />
                    <path
                      d="M2 16l4-4"
                      stroke="#8B5CF6"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                    />
                  </svg>
                ) : (
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M10.5 2.5l5 5-1.5 1.5-1-1L10 11l.5 5.5L9 18l-1.5-1.5.5-5.5L4.5 8l-1 1L2 7.5l8-6z"
                      stroke="#333"
                      strokeWidth="1.3"
                      strokeLinejoin="round"
                    />
                    <path
                      d="M2 16l4-4"
                      stroke="#333"
                      strokeWidth="1.3"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
              label: pinnedMsgId === msg.id ? "Unpin" : "Pin",
              action: () => {
                setPinnedMsgId((p) => (p === msg.id ? null : msg.id))
                dismissLongPress()
              },
            },
            {
              icon: (
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <circle cx="9" cy="9" r="7" stroke="#333" strokeWidth="1.4" />
                  <path
                    d="M9 8v5M9 6v.5"
                    stroke="#333"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                  />
                </svg>
              ),
              label: "Info",
              action: () => {
                setInfoMsg(msg)
                dismissLongPress()
              },
            },
            {
              icon: (
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <rect
                    x="2"
                    y="3"
                    width="14"
                    height="12"
                    rx="2"
                    stroke="#333"
                    strokeWidth="1.4"
                  />
                  <path
                    d="M6 8h2l1.5 4L11 6l1.5 6H15"
                    stroke="#333"
                    strokeWidth="1.2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              ),
              label: "Translate",
              action: dismissLongPress,
            },
            {
              icon: (
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <path
                    d="M9 5v5M9 13v.5"
                    stroke="#EF4444"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                  />
                  <path
                    d="M3.5 15.5h11l-5.5-12-5.5 12z"
                    stroke="#EF4444"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              ),
              label: "Report",
              action: dismissLongPress,
              red: true,
            },
          ]

          return (
            <div
              key={msg.id}
              ref={(el) => {
                msgRefs.current[msg.id] = el
              }}
              style={{
                display: "flex",
                flexDirection: "column",
                alignItems: isMe ? "flex-end" : "flex-start",
                position: "relative",
                zIndex: isLongPressed ? 201 : 1,
                borderRadius: 12,
                animation: isHighlighted ? "msgBlink 0.85s ease" : "none",
              }}
            >
              {/* Reaction + context menu popup */}
              {isLongPressed &&
                (() => {
                  // Clamp popup so it's fully visible: emoji bar ~56px + menu ~(actions×44)px
                  const popupH = 56 + contextActions.length * 44 + 16
                  const safeTop = Math.min(
                    Math.max(longPressY - popupH / 2, 60),
                    844 - popupH - 16,
                  )
                  return (
                    <div
                      style={{
                        position: "fixed",
                        top: safeTop,
                        [isMe ? "right" : "left"]: 10,
                        zIndex: 202,
                        display: "flex",
                        flexDirection: "column",
                        alignItems: isMe ? "flex-end" : "flex-start",
                        gap: 6,
                        maxWidth: 280,
                      }}
                    >
                      {/* Emoji reaction bar */}
                      <div
                        style={{
                          background: "rgba(255,255,255,0.97)",
                          backdropFilter: "blur(20px)",
                          borderRadius: 40,
                          padding: "4px 6px",
                          display: "flex",
                          gap: 2,
                          boxShadow: "0 6px 28px rgba(0,0,0,0.22)",
                          alignItems: "center",
                        }}
                      >
                        {["❤️", "😂", "😮", "😢", "😡", "👍"].map((em) => {
                          const isSel = reactedMsgs[msg.id] === em
                          return (
                            <button
                              key={em}
                              onClick={() => {
                                setReactedMsgs((r) => ({
                                  ...r,
                                  [msg.id]: r[msg.id] === em ? "" : em,
                                }))
                                dismissLongPress()
                              }}
                              style={{
                                fontSize: 28,
                                background: isSel ? "#F3E8FF" : "none",
                                border: "none",
                                cursor: "pointer",
                                padding: "6px",
                                borderRadius: 28,
                                lineHeight: 1,
                                transform: isSel ? "scale(1.18)" : "scale(1)",
                                transition: "transform 0.15s",
                              }}
                            >
                              {em}
                            </button>
                          )
                        })}
                        <button
                          onClick={() => {
                            setEmojiSheetMsgId(msg.id)
                            setShowEmojiSheet(true)
                            setEmojiSearch("")
                            setEmojiCategory(0)
                          }}
                          style={{
                            width: 40,
                            height: 40,
                            borderRadius: 20,
                            background: "#F0F0F0",
                            border: "none",
                            cursor: "pointer",
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                          }}
                        >
                          <svg
                            width="18"
                            height="18"
                            viewBox="0 0 18 18"
                            fill="none"
                          >
                            <path
                              d="M9 3v12M3 9h12"
                              stroke="#555"
                              strokeWidth="2"
                              strokeLinecap="round"
                            />
                          </svg>
                        </button>
                      </div>
                      {/* Context menu */}
                      <div
                        style={{
                          background: "#fff",
                          borderRadius: 16,
                          minWidth: 210,
                          boxShadow: "0 4px 24px rgba(0,0,0,0.18)",
                          overflow: "hidden",
                        }}
                      >
                        {contextActions.map((act, ai) => (
                          <button
                            key={act.label}
                            onClick={act.action}
                            style={{
                              width: "100%",
                              display: "flex",
                              alignItems: "center",
                              gap: 12,
                              padding: "12px 16px",
                              background: "none",
                              border: "none",
                              cursor: "pointer",
                              borderBottom:
                                ai < contextActions.length - 1
                                  ? "1px solid #F5F5F5"
                                  : "none",
                            }}
                          >
                            {act.icon}
                            <span
                              style={{
                                fontSize: 14,
                                color: (act as any).red ? "#EF4444" : "#111",
                                fontFamily: "'Outfit',sans-serif",
                                fontWeight: 600,
                              }}
                            >
                              {act.label}
                            </span>
                          </button>
                        ))}
                      </div>
                    </div>
                  )
                })()}

              {showName && (
                <span
                  style={{
                    fontSize: 11,
                    color: (msg as any).color ?? "#888",
                    fontWeight: 700,
                    marginLeft: 44,
                    marginBottom: 2,
                  }}
                >
                  {msg.from}
                </span>
              )}
              <div
                style={{
                  display: "flex",
                  alignItems: "flex-end",
                  gap: 8,
                  flexDirection: isMe ? "row-reverse" : "row",
                }}
              >
                {!isMe && isGroup && (
                  <div
                    style={{
                      width: 30,
                      height: 30,
                      borderRadius: 15,
                      background: (msg as any).color ?? "#888",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      fontSize: 10,
                      fontWeight: 700,
                      color: "white",
                      flexShrink: 0,
                      opacity: showAvatar ? 1 : 0,
                    }}
                  >
                    {(msg as any).initials ?? msg.from[0]}
                  </div>
                )}
                {/* Media message bubble */}
                {isMedia ? (
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      gap: 8,
                      flexDirection: isMe ? "row-reverse" : "row",
                    }}
                  >
                    <div
                      onMouseDown={(e) => startLongPress(msg.id, e.clientY)}
                      onMouseUp={cancelLongPress}
                      onTouchStart={(e) =>
                        startLongPress(msg.id, e.touches[0].clientY)
                      }
                      onTouchEnd={cancelLongPress}
                      style={{
                        position: "relative",
                        borderRadius: 16,
                        overflow: "hidden",
                        maxWidth: 220,
                        cursor: "default",
                        userSelect: "none",
                        boxShadow: "0 2px 12px rgba(0,0,0,0.15)",
                      }}
                    >
                      <img
                        src={mediaUrl}
                        alt={msgType}
                        style={{
                          width: 220,
                          height: 160,
                          objectFit: "cover",
                          display: "block",
                        }}
                      />
                      {msgType === "video" && (
                        <div
                          style={{
                            position: "absolute",
                            inset: 0,
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                            background: "rgba(0,0,0,0.25)",
                          }}
                        >
                          <div
                            style={{
                              width: 48,
                              height: 48,
                              borderRadius: 24,
                              background: "rgba(255,255,255,0.9)",
                              display: "flex",
                              alignItems: "center",
                              justifyContent: "center",
                            }}
                          >
                            <svg
                              width="18"
                              height="18"
                              viewBox="0 0 18 18"
                              fill="none"
                            >
                              <polygon points="4,2 16,9 4,16" fill="#111" />
                            </svg>
                          </div>
                        </div>
                      )}
                      {/* Time overlay on media */}
                      <div
                        style={{
                          position: "absolute",
                          bottom: 6,
                          right: 8,
                          display: "flex",
                          alignItems: "center",
                          gap: 3,
                        }}
                      >
                        <span
                          style={{
                            fontSize: 10,
                            color: "rgba(255,255,255,0.9)",
                            fontFamily: "'Outfit',sans-serif",
                            textShadow: "0 1px 3px rgba(0,0,0,0.5)",
                          }}
                        >
                          {msg.time}
                        </span>
                        {isMe && (
                          <svg
                            width="16"
                            height="10"
                            viewBox="0 0 16 10"
                            fill="none"
                          >
                            {isRead ? (
                              <>
                                <path
                                  d="M1 5l3 3 5-7"
                                  stroke="#fff"
                                  strokeWidth="1.5"
                                  strokeLinecap="round"
                                  strokeLinejoin="round"
                                />
                                <path
                                  d="M5 5l3 3 5-7"
                                  stroke="#fff"
                                  strokeWidth="1.5"
                                  strokeLinecap="round"
                                  strokeLinejoin="round"
                                />
                              </>
                            ) : (
                              <>
                                <path
                                  d="M1 5l3 3 5-7"
                                  stroke="rgba(255,255,255,0.7)"
                                  strokeWidth="1.5"
                                  strokeLinecap="round"
                                  strokeLinejoin="round"
                                />
                                <path
                                  d="M5 5l3 3 5-7"
                                  stroke="rgba(255,255,255,0.7)"
                                  strokeWidth="1.5"
                                  strokeLinecap="round"
                                  strokeLinejoin="round"
                                />
                              </>
                            )}
                          </svg>
                        )}
                      </div>
                    </div>
                    {/* Forward icon floating to the side */}
                    <button
                      onClick={() => {
                        setForwardMsg({
                          id: msg.id,
                          text: msgType === "video" ? "🎥 Video" : "📷 Photo",
                        })
                      }}
                      style={{
                        width: 34,
                        height: 34,
                        borderRadius: 17,
                        background: "rgba(0,0,0,0.38)",
                        border: "none",
                        cursor: "pointer",
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                        backdropFilter: "blur(10px)",
                        flexShrink: 0,
                      }}
                    >
                      <svg
                        width="17"
                        height="17"
                        viewBox="0 0 17 17"
                        fill="none"
                      >
                        <path
                          d="M2.5 8.5L7 4v3c5 0 7.5 3 7.5 7.5C12.5 11 10 9.5 7 9.5v3L2.5 8.5z"
                          fill="white"
                        />
                      </svg>
                    </button>
                  </div>
                ) : (
                  /* Text bubble */
                  <div
                    onMouseDown={(e) => startLongPress(msg.id, e.clientY)}
                    onMouseUp={cancelLongPress}
                    onTouchStart={(e) =>
                      startLongPress(msg.id, e.touches[0].clientY)
                    }
                    onTouchEnd={cancelLongPress}
                    style={{
                      maxWidth: "72%",
                      padding: "9px 13px",
                      borderRadius: isMe
                        ? "18px 18px 4px 18px"
                        : "18px 18px 18px 4px",
                      background: isMe
                        ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                        : V.theirBubble,
                      color: isMe ? "white" : V.theirText,
                      fontFamily: "'Outfit',sans-serif",
                      fontSize: 14,
                      lineHeight: 1.45,
                      transition: "background 0.3s, color 0.3s",
                      border:
                        vanish && !isMe
                          ? "1px solid rgba(255,255,255,0.08)"
                          : "none",
                      cursor: "default",
                      userSelect: "none",
                    }}
                  >
                    {msgReplyTo && (
                      <div
                        style={{
                          borderLeft: "3px solid rgba(255,255,255,0.5)",
                          paddingLeft: 8,
                          marginBottom: 6,
                          opacity: 0.75,
                          fontSize: 12,
                        }}
                      >
                        <div style={{ fontWeight: 700, marginBottom: 1 }}>
                          {msgReplyTo.from}
                        </div>
                        <div
                          style={{
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                            maxWidth: 180,
                          }}
                        >
                          {msgReplyTo.text}
                        </div>
                      </div>
                    )}
                    {msg.text}
                    {vanish && (
                      <span
                        style={{ fontSize: 9, marginLeft: 6, opacity: 0.5 }}
                      >
                        👁 once
                      </span>
                    )}
                  </div>
                )}
              </div>
              {/* Reaction badge */}
              {reaction && (
                <div
                  style={{
                    fontSize: 16,
                    marginTop: -6,
                    marginLeft: isMe ? 0 : isGroup ? 44 : 0,
                    marginRight: isMe ? 4 : 0,
                  }}
                >
                  {reaction}
                </div>
              )}
              {/* Time + ticks (text messages only — media shows time inline) */}
              {!isMedia && (
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 3,
                    marginTop: 2,
                    paddingLeft: !isMe && isGroup ? 44 : 0,
                  }}
                >
                  <span
                    style={{
                      fontSize: 10,
                      color: vanish ? "rgba(255,255,255,0.3)" : "#BBBBBB",
                      transition: "color 0.3s",
                    }}
                  >
                    {msg.time}
                  </span>
                  {isMe && (
                    <svg width="16" height="10" viewBox="0 0 16 10" fill="none">
                      {isRead ? (
                        <>
                          <path
                            d="M1 5l3 3 5-7"
                            stroke="#3B82F6"
                            strokeWidth="1.5"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                          />
                          <path
                            d="M5 5l3 3 5-7"
                            stroke="#3B82F6"
                            strokeWidth="1.5"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                          />
                        </>
                      ) : (
                        <>
                          <path
                            d="M1 5l3 3 5-7"
                            stroke="#9CA3AF"
                            strokeWidth="1.5"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                          />
                          <path
                            d="M5 5l3 3 5-7"
                            stroke="#9CA3AF"
                            strokeWidth="1.5"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                          />
                        </>
                      )}
                    </svg>
                  )}
                </div>
              )}
            </div>
          )
        })}
        <div ref={messagesEnd} />

        {/* Swipe-up progress ring hint */}
        <div
          style={{
            position: "sticky",
            bottom: 0,
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            gap: 8,
            padding: "16px 0 8px",
            pointerEvents: "none",
          }}
        >
          {(() => {
            const r = 16
            const circ = 2 * Math.PI * r
            const accent = vanish ? "#EC4899" : "#8B5CF6"
            const trackColor = vanish
              ? "rgba(255,255,255,0.12)"
              : "rgba(0,0,0,0.1)"
            return (
              <>
                <svg
                  width="40"
                  height="40"
                  viewBox="0 0 40 40"
                  style={{
                    filter:
                      swipeProgress > 0
                        ? `drop-shadow(0 0 6px ${accent}80)`
                        : "none",
                    transition: "filter 0.2s",
                  }}
                >
                  <circle
                    cx="20"
                    cy="20"
                    r={r}
                    stroke={trackColor}
                    strokeWidth="3"
                    fill="none"
                  />
                  <circle
                    cx="20"
                    cy="20"
                    r={r}
                    stroke={accent}
                    strokeWidth="3"
                    fill="none"
                    strokeDasharray={circ}
                    strokeDashoffset={circ * (1 - swipeProgress)}
                    strokeLinecap="round"
                    style={{
                      transformOrigin: "20px 20px",
                      transform: "rotate(-90deg)",
                      transition:
                        swipeProgress === 0
                          ? "stroke-dashoffset 0.35s ease"
                          : "none",
                    }}
                  />
                  {swipeProgress >= 1 ? (
                    <path
                      d="M13 20l4 4 10-8"
                      stroke={accent}
                      strokeWidth="2"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  ) : (
                    <path
                      d="M20 24V16M16 20l4-4 4 4"
                      stroke={swipeProgress > 0 ? accent : trackColor}
                      strokeWidth="1.8"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      style={{ transition: "stroke 0.2s" }}
                    />
                  )}
                </svg>
                <span
                  style={{
                    fontSize: 11,
                    color: vanish
                      ? "rgba(255,255,255,0.45)"
                      : "rgba(0,0,0,0.35)",
                    fontFamily: "'Outfit',sans-serif",
                    fontWeight: 500,
                  }}
                >
                  {vanish
                    ? "Swipe up to turn off disappearing messages"
                    : "Swipe up to turn on disappearing messages"}
                </span>
              </>
            )
          })()}
        </div>
      </div>

      {/* Reply banner */}
      {replyTo && (
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 10,
            padding: "8px 14px",
            background: vanish ? "#1a1a2e" : "#F8F8FF",
            borderTop: `1px solid ${V.inputBorder}`,
            flexShrink: 0,
          }}
        >
          <div
            style={{
              width: 3,
              height: 32,
              borderRadius: 2,
              background: "linear-gradient(#8B5CF6,#EC4899)",
              flexShrink: 0,
            }}
          />
          <div style={{ flex: 1, minWidth: 0 }}>
            <div
              style={{
                fontSize: 12,
                fontWeight: 700,
                color: "#8B5CF6",
                fontFamily: "'Outfit',sans-serif",
              }}
            >
              {replyTo.from}
            </div>
            <div
              style={{
                fontSize: 12,
                color: vanish ? "rgba(255,255,255,0.5)" : "#888",
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
                fontFamily: "'Outfit',sans-serif",
              }}
            >
              {replyTo.text}
            </div>
          </div>
          <button
            onClick={() => setReplyTo(null)}
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              padding: 4,
            }}
          >
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
              <path
                d="M4 4l8 8M12 4l-8 8"
                stroke={vanish ? "rgba(255,255,255,0.5)" : "#999"}
                strokeWidth="1.5"
                strokeLinecap="round"
              />
            </svg>
          </button>
        </div>
      )}

      {/* Voice recording UI — replaces input bar while recording */}
      {isRecording ? (
        <div
          style={{
            background: V.inputBg,
            borderTop: `1px solid ${V.inputBorder}`,
            flexShrink: 0,
            transition: "background 0.4s",
          }}
        >
          {/* Waveform row */}
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 10,
              padding: "14px 16px 8px",
            }}
          >
            {isPaused ? (
              /* Paused: play icon + dot + static waveform + timer */
              <>
                <button
                  onClick={() => setIsPaused(false)}
                  style={{
                    background: "none",
                    border: "none",
                    cursor: "pointer",
                    flexShrink: 0,
                  }}
                >
                  <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                    <polygon points="4,2 20,11 4,20" fill="#111" />
                  </svg>
                </button>
                <div
                  style={{
                    width: 8,
                    height: 8,
                    borderRadius: 4,
                    background: "#8B5CF6",
                    flexShrink: 0,
                  }}
                />
                <div
                  style={{
                    flex: 1,
                    display: "flex",
                    alignItems: "center",
                    gap: 1.5,
                  }}
                >
                  {waveBars.map((h, i) => (
                    <div
                      key={i}
                      style={{
                        width: 3,
                        borderRadius: 2,
                        background: i < 10 ? "#8B5CF6" : "#D1D5DB",
                        height: h * 0.7,
                      }}
                    />
                  ))}
                </div>
                <span
                  style={{
                    fontSize: 14,
                    color: "#111",
                    fontWeight: 600,
                    flexShrink: 0,
                    fontFamily: "'Outfit',sans-serif",
                  }}
                >
                  {recFmt(recordSecs)}
                </span>
              </>
            ) : (
              /* Recording: timer + animated waveform + speed icon */
              <>
                <span
                  style={{
                    fontSize: 14,
                    color: "#111",
                    fontWeight: 600,
                    flexShrink: 0,
                    fontFamily: "'Outfit',sans-serif",
                  }}
                >
                  {recFmt(recordSecs)}
                </span>
                <div
                  style={{
                    flex: 1,
                    display: "flex",
                    alignItems: "center",
                    gap: 1.5,
                  }}
                >
                  {waveBars.map((h, i) => (
                    <div
                      key={i}
                      style={{
                        width: 3,
                        borderRadius: 2,
                        background: "#8B5CF6",
                        height: h,
                        animation: `waveBar ${0.5 + (i % 5) * 0.1}s ease-in-out infinite alternate`,
                        animationDelay: `${i * 0.05}s`,
                      }}
                    />
                  ))}
                </div>
                <div
                  style={{
                    width: 26,
                    height: 26,
                    borderRadius: 13,
                    border: "1.5px solid #888",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    flexShrink: 0,
                  }}
                >
                  <span
                    style={{ fontSize: 10, fontWeight: 700, color: "#888" }}
                  >
                    1×
                  </span>
                </div>
              </>
            )}
          </div>
          {/* Action row */}
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              padding: "4px 20px 18px",
            }}
          >
            {/* Delete */}
            <button
              onClick={cancelRecording}
              style={{
                width: 52,
                height: 52,
                borderRadius: 26,
                background: "#FEE2E2",
                border: "none",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                <path
                  d="M4 6h14M9 6V4h4v2M8 10v7M14 10v7M5 6l1 13h10L17 6"
                  stroke="#EF4444"
                  strokeWidth="1.7"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            </button>
            {/* Pause / Resume */}
            <button
              onClick={() => setIsPaused((p) => !p)}
              style={{
                flex: 1,
                height: 46,
                borderRadius: 23,
                background: "#F5F5F5",
                border: "none",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                gap: 8,
                margin: "0 14px",
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 700,
                fontSize: 15,
                color: "#111",
              }}
            >
              {isPaused ? (
                <>
                  <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                    <rect
                      x="7"
                      y="3"
                      width="6"
                      height="12"
                      rx="3"
                      stroke="#111"
                      strokeWidth="1.6"
                    />
                    <path
                      d="M3 10C3 13.9 6.1 17 10 17C13.9 17 17 13.9 17 10"
                      stroke="#111"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                    <line
                      x1="10"
                      y1="17"
                      x2="10"
                      y2="19"
                      stroke="#111"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                  </svg>
                  Resume
                </>
              ) : (
                <>
                  <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                    <rect
                      x="4"
                      y="3"
                      width="4"
                      height="14"
                      rx="1.5"
                      fill="#111"
                    />
                    <rect
                      x="12"
                      y="3"
                      width="4"
                      height="14"
                      rx="1.5"
                      fill="#111"
                    />
                  </svg>
                  Pause
                </>
              )}
            </button>
            {/* Send */}
            <button
              onClick={sendRecording}
              style={{
                width: 52,
                height: 52,
                borderRadius: 26,
                background: "#111",
                border: "none",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                <polygon points="5,3 19,11 5,19" fill="white" />
              </svg>
            </button>
          </div>
        </div>
      ) : (
        /* WhatsApp-style input bar — always above the sheet */
        <div
          style={{
            background: V.inputBg,
            borderTop: `1px solid ${V.inputBorder}`,
            padding: "8px 10px 10px",
            flexShrink: 0,
            transition: "background 0.4s, border-color 0.4s",
          }}
        >
          <div style={{ display: "flex", alignItems: "flex-end", gap: 8 }}>
            <div
              style={{
                flex: 1,
                display: "flex",
                alignItems: "center",
                background: V.inputFieldBg,
                borderRadius: 26,
                padding: "8px 10px 8px 14px",
                gap: 6,
                transition: "background 0.4s",
              }}
            >
              <button
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  padding: 0,
                  flexShrink: 0,
                  display: "flex",
                  alignItems: "center",
                }}
              >
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <circle
                    cx="11"
                    cy="11"
                    r="9"
                    stroke={V.attachIcon}
                    strokeWidth="1.5"
                  />
                  <path
                    d="M7.5 13c.8 1.2 2 2 3.5 2s2.7-.8 3.5-2"
                    stroke={V.attachIcon}
                    strokeWidth="1.4"
                    strokeLinecap="round"
                  />
                  <circle cx="8" cy="9" r="1.1" fill={V.attachIcon} />
                  <circle cx="14" cy="9" r="1.1" fill={V.attachIcon} />
                </svg>
              </button>
              <input
                ref={inputRef}
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && send()}
                placeholder="Message"
                style={{
                  background: "none",
                  border: "none",
                  outline: "none",
                  flex: 1,
                  fontFamily: "'Outfit',sans-serif",
                  fontSize: 15,
                  color: V.inputText,
                  minWidth: 0,
                }}
              />
              <button
                onClick={() => {
                  setShowAttach((s) => !s)
                }}
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  padding: 0,
                  flexShrink: 0,
                  display: "flex",
                  alignItems: "center",
                }}
              >
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <path
                    d="M18 11.5L10 19.5C7.8 21.7 4.3 21.7 2 19.5C-.2 17.3-.2 13.8 2 11.5L11 2.5C12.5 1 14.8 1 16.3 2.5C17.8 4 17.8 6.3 16.3 7.8L8.3 15.8C7.5 16.6 6.3 16.6 5.5 15.8C4.7 15 4.7 13.8 5.5 13L12.5 6"
                    stroke={showAttach ? "#8B5CF6" : V.attachIcon}
                    strokeWidth="1.5"
                    strokeLinecap="round"
                  />
                </svg>
              </button>
              {!input.trim() && (
                <button
                  style={{
                    background: "none",
                    border: "none",
                    cursor: "pointer",
                    padding: 0,
                    flexShrink: 0,
                    display: "flex",
                    alignItems: "center",
                  }}
                >
                  <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                    <path
                      d="M3 7h16a1 1 0 011 1v10a1 1 0 01-1 1H3a1 1 0 01-1-1V8a1 1 0 011-1z"
                      stroke={V.attachIcon}
                      strokeWidth="1.5"
                    />
                    <circle
                      cx="11"
                      cy="13"
                      r="3"
                      stroke={V.attachIcon}
                      strokeWidth="1.4"
                    />
                    <path
                      d="M8 7l1.5-2h3L14 7"
                      stroke={V.attachIcon}
                      strokeWidth="1.4"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                </button>
              )}
            </div>
            {input.trim() ? (
              <button
                onClick={send}
                style={{
                  width: 46,
                  height: 46,
                  borderRadius: 23,
                  background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  border: "none",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  flexShrink: 0,
                  boxShadow: "0 2px 10px rgba(139,92,246,0.4)",
                }}
              >
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <path d="M2 9L16 2l-4.5 13.5L9 9 2 9z" fill="white" />
                </svg>
              </button>
            ) : (
              <button
                onClick={startRecording}
                style={{
                  width: 46,
                  height: 46,
                  borderRadius: 23,
                  background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  border: "none",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  flexShrink: 0,
                  boxShadow: "0 2px 10px rgba(139,92,246,0.35)",
                }}
              >
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <rect x="8" y="2" width="6" height="12" rx="3" fill="white" />
                  <path
                    d="M4 11C4 15.4 7.1 19 11 19C14.9 19 18 15.4 18 11"
                    stroke="white"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                  />
                  <line
                    x1="11"
                    y1="19"
                    x2="11"
                    y2="21"
                    stroke="white"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                  />
                </svg>
              </button>
            )}
          </div>
        </div>
      )}

      {/* Message Info sheet */}
      {infoMsg && (
        <div
          style={{
            position: "absolute",
            inset: 0,
            zIndex: 215,
            display: "flex",
            flexDirection: "column",
          }}
        >
          <div
            style={{
              background: vanish ? "#0d0d12" : "#F0F0F0",
              flex: 1,
              display: "flex",
              flexDirection: "column",
            }}
          >
            {/* Header */}
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 12,
                padding: "14px 16px",
                background: vanish ? "#0d0d12" : "#fff",
                borderBottom: "1px solid #EBEBEB",
              }}
            >
              <button
                onClick={() => setInfoMsg(null)}
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  padding: 4,
                }}
              >
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <path
                    d="M14 4L7 11l7 7"
                    stroke="#111"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </button>
              <span
                style={{
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 700,
                  fontSize: 17,
                  color: "#111",
                }}
              >
                Message info
              </span>
            </div>
            {/* Message preview with green border */}
            <div
              style={{
                margin: "20px 16px 12px",
                border: "2px solid #22C55E",
                borderRadius: 16,
                overflow: "hidden",
                background: "#fff",
              }}
            >
              <div style={{ padding: "12px 14px" }}>
                {infoMsg.type === "image" || infoMsg.type === "video" ? (
                  <div
                    style={{
                      position: "relative",
                      borderRadius: 10,
                      overflow: "hidden",
                    }}
                  >
                    <img
                      src={infoMsg.mediaUrl}
                      alt=""
                      style={{
                        width: "100%",
                        height: 160,
                        objectFit: "cover",
                        display: "block",
                      }}
                    />
                    {infoMsg.type === "video" && (
                      <div
                        style={{
                          position: "absolute",
                          inset: 0,
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                          background: "rgba(0,0,0,0.3)",
                        }}
                      >
                        <div
                          style={{
                            width: 44,
                            height: 44,
                            borderRadius: 22,
                            background: "rgba(255,255,255,0.9)",
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                          }}
                        >
                          <svg
                            width="16"
                            height="16"
                            viewBox="0 0 16 16"
                            fill="none"
                          >
                            <polygon points="3,1 15,8 3,15" fill="#111" />
                          </svg>
                        </div>
                      </div>
                    )}
                    <div style={{ position: "absolute", bottom: 6, right: 8 }}>
                      <span
                        style={{
                          fontSize: 11,
                          color: "rgba(255,255,255,0.9)",
                          fontFamily: "'Outfit',sans-serif",
                        }}
                      >
                        {infoMsg.time}
                      </span>
                    </div>
                  </div>
                ) : (
                  <div
                    style={{
                      background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                      borderRadius: 14,
                      padding: "10px 14px",
                      display: "inline-block",
                      maxWidth: "85%",
                    }}
                  >
                    <span
                      style={{
                        fontFamily: "'Outfit',sans-serif",
                        fontSize: 14,
                        color: "#fff",
                        lineHeight: 1.5,
                      }}
                    >
                      {infoMsg.text}
                    </span>
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 4,
                        marginTop: 4,
                        justifyContent: "flex-end",
                      }}
                    >
                      <span
                        style={{
                          fontSize: 10,
                          color: "rgba(255,255,255,0.7)",
                          fontFamily: "'Outfit',sans-serif",
                        }}
                      >
                        {infoMsg.time}
                      </span>
                      <svg
                        width="16"
                        height="10"
                        viewBox="0 0 16 10"
                        fill="none"
                      >
                        <path
                          d="M1 5l3 3 5-7"
                          stroke="#3B82F6"
                          strokeWidth="1.5"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                        <path
                          d="M5 5l3 3 5-7"
                          stroke="#3B82F6"
                          strokeWidth="1.5"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                      </svg>
                    </div>
                  </div>
                )}
              </div>
            </div>
            {/* Seen / Delivered info */}
            <div
              style={{
                margin: "0 16px",
                background: "#fff",
                borderRadius: 16,
                overflow: "hidden",
              }}
            >
              <div
                style={{
                  padding: "16px 18px",
                  borderBottom: "1px solid #F0F0F0",
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                }}
              >
                <svg width="22" height="14" viewBox="0 0 22 14" fill="none">
                  <path
                    d="M1 7l4 4 7-9"
                    stroke="#3B82F6"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                  <path
                    d="M7 7l4 4 7-9"
                    stroke="#3B82F6"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
                <div>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 700,
                      fontSize: 15,
                      color: "#111",
                    }}
                  >
                    Seen
                  </div>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontSize: 12,
                      color: "#888",
                      marginTop: 1,
                    }}
                  >
                    Just now
                  </div>
                </div>
              </div>
              <div
                style={{
                  padding: "16px 18px",
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                }}
              >
                <svg width="22" height="14" viewBox="0 0 22 14" fill="none">
                  <path
                    d="M1 7l4 4 7-9"
                    stroke="#9CA3AF"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                  <path
                    d="M7 7l4 4 7-9"
                    stroke="#9CA3AF"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
                <div>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 700,
                      fontSize: 15,
                      color: "#111",
                    }}
                  >
                    Delivered
                  </div>
                  <div
                    style={{
                      fontFamily: "'Outfit',sans-serif",
                      fontSize: 12,
                      color: "#888",
                      marginTop: 1,
                    }}
                  >
                    4 minutes ago
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Full Emoji Picker Sheet */}
      {showEmojiSheet &&
        emojiSheetMsgId !== null &&
        (() => {
          const QUICK = ["❤️", "😂", "😮", "😢", "😡", "👍"]
          const RECENT = [
            "🤔",
            "😏",
            "🤢",
            "🙌",
            "🙏",
            "🐱",
            "🫶",
            "😎",
            "🤩",
            "💀",
            "😢",
            "🥹",
          ]
          const SMILEYS = [
            "😀",
            "😃",
            "😄",
            "😁",
            "😆",
            "😅",
            "🤣",
            "😂",
            "🙂",
            "😊",
            "😍",
            "🥰",
            "😘",
            "🤩",
            "🥳",
            "😏",
            "😒",
            "😞",
            "😔",
            "😢",
            "😭",
            "😤",
            "😠",
            "😡",
            "🤯",
            "😳",
            "😱",
            "😨",
            "🤗",
            "🤔",
            "😴",
            "🤤",
            "🤢",
            "🤮",
            "😷",
            "🤒",
            "🤠",
            "😈",
            "👿",
            "💀",
            "☠️",
            "👻",
            "👽",
            "🤖",
          ]
          const GESTURES = [
            "👋",
            "🤚",
            "🖐",
            "✋",
            "🤙",
            "👌",
            "🤌",
            "🤏",
            "✌️",
            "🤞",
            "🤟",
            "🤘",
            "👈",
            "👉",
            "👆",
            "👇",
            "☝️",
            "👍",
            "👎",
            "✊",
            "👊",
            "🤛",
            "🤜",
            "👏",
            "🙌",
            "🫶",
            "🤝",
            "🙏",
            "✍️",
            "💅",
            "🫰",
            "🫵",
            "💪",
            "🦵",
            "🦶",
            "👂",
            "🦻",
            "👃",
            "🫀",
            "🫁",
            "🧠",
            "🦷",
            "👅",
            "👁",
            "👀",
          ]
          const FOOD = [
            "🍕",
            "🍔",
            "🍟",
            "🌭",
            "🍿",
            "🧂",
            "🥓",
            "🥚",
            "🍳",
            "🧇",
            "🥞",
            "🧈",
            "🍞",
            "🥐",
            "🥖",
            "🥨",
            "🧀",
            "🥗",
            "🥙",
            "🌮",
            "🌯",
            "🫔",
            "🥫",
            "🍱",
            "🍘",
            "🍙",
            "🍚",
            "🍛",
            "🍜",
            "🍝",
            "🍠",
            "🍢",
            "🍣",
            "🍤",
            "🍥",
            "🥮",
            "🍡",
            "🥟",
            "🥠",
            "🥡",
            "🦀",
            "🦞",
            "🦐",
            "🦑",
            "🦪",
            "🍦",
            "🍧",
            "🍨",
            "🍩",
            "🍪",
            "🎂",
            "🍰",
            "🧁",
            "🥧",
            "🍫",
            "🍬",
            "🍭",
            "🍮",
            "🍯",
            "🍎",
            "🍊",
            "🍋",
            "🍇",
            "🍓",
          ]
          const SPORTS = [
            "⚽",
            "🏀",
            "🏈",
            "⚾",
            "🥎",
            "🎾",
            "🏐",
            "🏉",
            "🥏",
            "🎱",
            "🪀",
            "🏓",
            "🏸",
            "🥊",
            "🥋",
            "⛳",
            "🪁",
            "🎣",
            "🤿",
            "🎽",
            "🎿",
            "🛷",
            "🥌",
            "🎯",
            "🪃",
            "🏹",
            "🎖",
            "🏆",
            "🥇",
            "🥈",
            "🥉",
            "🏅",
            "🎗",
            "🎫",
            "🎟",
            "🎪",
            "🤸",
            "🏋️",
            "⛹️",
            "🤺",
            "🏊",
            "🏄",
            "🚴",
            "🧗",
            "🤼",
            "🤾",
            "🏇",
            "⛷️",
            "🏌️",
            "🚵",
          ]
          const TRAVEL = [
            "🚗",
            "🚕",
            "🚙",
            "🚌",
            "🚎",
            "🏎",
            "🚓",
            "🚑",
            "🚒",
            "🚐",
            "🛻",
            "🚚",
            "🚛",
            "🚜",
            "🏍",
            "🛵",
            "🚲",
            "🛴",
            "🛺",
            "🚨",
            "🚔",
            "🚍",
            "🚘",
            "🚖",
            "🚡",
            "🚠",
            "🚟",
            "🚃",
            "🚋",
            "🚞",
            "🚝",
            "🚄",
            "🚅",
            "🚈",
            "🚂",
            "🚆",
            "🚇",
            "🚊",
            "🚉",
            "✈️",
            "🛫",
            "🛬",
            "🛩",
            "💺",
            "🛸",
            "🚀",
            "🛶",
            "⛵",
            "🚤",
            "🛥",
            "🛳",
            "⛴",
            "🚢",
          ]
          const OBJECTS = [
            "💡",
            "🔦",
            "🕯",
            "🪔",
            "🧱",
            "💰",
            "💴",
            "💵",
            "💶",
            "💷",
            "💸",
            "💳",
            "🪙",
            "💹",
            "📈",
            "📉",
            "📊",
            "📋",
            "📌",
            "📍",
            "✂️",
            "🗃",
            "🗳",
            "🗂",
            "📁",
            "📂",
            "🗄",
            "📊",
            "📉",
            "📈",
            "📋",
            "🗒",
            "📓",
            "📔",
            "📒",
            "📕",
            "📗",
            "📘",
            "📙",
            "📚",
            "📖",
            "🔖",
            "🏷",
            "🔗",
            "📎",
            "🖇",
            "📐",
            "📏",
            "🧮",
            "📌",
            "📍",
            "✂️",
            "🖊",
            "🖋",
            "✒️",
            "🖌",
            "🖍",
            "📝",
            "✏️",
            "🔍",
            "🔎",
            "🔒",
            "🔓",
            "🔑",
            "🗝",
            "🔨",
            "🪓",
            "⛏",
            "⚒",
            "🛠",
            "🗡",
            "⚔️",
            "🛡",
            "🪚",
            "🔧",
            "🪛",
            "🔩",
            "⚙️",
            "🗜",
            "⛓",
            "🪤",
            "🧲",
            "🔫",
            "💣",
            "🪃",
            "🏹",
            "🛡",
            "🪝",
            "🧰",
            "🪜",
            "🧲",
          ]
          const allCategories = [
            RECENT,
            SMILEYS,
            GESTURES,
            FOOD,
            SPORTS,
            TRAVEL,
            OBJECTS,
          ]
          const catLabels = ["🕐", "😊", "🤟", "🍕", "🏀", "🚗", "💡"]
          const catTitles = [
            "Recent",
            "Smileys & People",
            "Gestures",
            "Food & Drink",
            "Sports",
            "Travel",
            "Objects",
          ]
          const currentEmojis = allCategories[emojiCategory]
          const filtered = emojiSearch
            ? [
                ...QUICK,
                ...RECENT,
                ...SMILEYS,
                ...GESTURES,
                ...FOOD,
                ...SPORTS,
                ...TRAVEL,
                ...OBJECTS,
              ].filter((e, i, a) => a.indexOf(e) === i)
            : currentEmojis

          return (
            <div
              style={{
                position: "absolute",
                inset: 0,
                zIndex: 220,
                display: "flex",
                flexDirection: "column",
                overflow: "hidden",
              }}
            >
              <div
                style={{
                  flex: 1,
                  background: "rgba(0,0,0,0.5)",
                  animation: "fadeIn 0.2s ease",
                }}
                onClick={() => {
                  setShowEmojiSheet(false)
                  setEmojiSheetMsgId(null)
                  dismissLongPress()
                }}
              />
              <div
                style={{
                  background: "#fff",
                  borderRadius: "24px 24px 0 0",
                  animation: "slideUpSheet 0.38s cubic-bezier(0.16,1,0.3,1)",
                  display: "flex",
                  flexDirection: "column",
                  maxHeight: "72%",
                  minHeight: "60%",
                }}
              >
                {/* Handle */}
                <div
                  style={{
                    display: "flex",
                    justifyContent: "center",
                    padding: "10px 0 6px",
                  }}
                >
                  <div
                    style={{
                      width: 40,
                      height: 4,
                      borderRadius: 2,
                      background: "#E0E0E0",
                    }}
                  />
                </div>
                {/* Search bar */}
                <div style={{ padding: "0 16px 10px" }}>
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      background: "#F3F4F6",
                      borderRadius: 20,
                      padding: "9px 14px",
                      gap: 8,
                    }}
                  >
                    <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                      <circle
                        cx="7"
                        cy="7"
                        r="5"
                        stroke="#9CA3AF"
                        strokeWidth="1.5"
                      />
                      <path
                        d="M11 11l3 3"
                        stroke="#9CA3AF"
                        strokeWidth="1.5"
                        strokeLinecap="round"
                      />
                    </svg>
                    <input
                      value={emojiSearch}
                      onChange={(e) => setEmojiSearch(e.target.value)}
                      placeholder="Search"
                      autoFocus
                      style={{
                        background: "none",
                        border: "none",
                        outline: "none",
                        flex: 1,
                        fontFamily: "'Outfit',sans-serif",
                        fontSize: 15,
                        color: "#111",
                      }}
                    />
                  </div>
                </div>
                {/* Content */}
                <div style={{ flex: 1, overflowY: "auto", padding: "0 16px" }}>
                  {!emojiSearch && (
                    <>
                      {/* Your reactions */}
                      <div
                        style={{
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "space-between",
                          marginBottom: 10,
                        }}
                      >
                        <span
                          style={{
                            fontWeight: 700,
                            fontSize: 15,
                            color: "#111",
                            fontFamily: "'Outfit',sans-serif",
                          }}
                        >
                          Your reactions
                        </span>
                        <span
                          style={{
                            fontSize: 13,
                            color: "#3B82F6",
                            fontWeight: 600,
                            cursor: "pointer",
                            fontFamily: "'Outfit',sans-serif",
                          }}
                        >
                          Customize
                        </span>
                      </div>
                      <div
                        style={{ display: "flex", gap: 8, marginBottom: 20 }}
                      >
                        {QUICK.map((em) => (
                          <button
                            key={em}
                            onClick={() => {
                              setReactedMsgs((r) => ({
                                ...r,
                                [emojiSheetMsgId!]:
                                  r[emojiSheetMsgId!] === em ? "" : em,
                              }))
                              setShowEmojiSheet(false)
                              dismissLongPress()
                            }}
                            style={{
                              fontSize: 32,
                              background:
                                reactedMsgs[emojiSheetMsgId!] === em
                                  ? "#F3E8FF"
                                  : "#F9FAFB",
                              border: "none",
                              cursor: "pointer",
                              padding: 8,
                              borderRadius: 16,
                              lineHeight: 1,
                              transition: "transform 0.12s",
                              flex: 1,
                            }}
                          >
                            {em}
                          </button>
                        ))}
                      </div>
                      <div
                        style={{
                          fontWeight: 700,
                          fontSize: 15,
                          color: "#111",
                          fontFamily: "'Outfit',sans-serif",
                          marginBottom: 10,
                        }}
                      >
                        {catTitles[emojiCategory]}
                      </div>
                    </>
                  )}
                  {/* Emoji grid */}
                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns: "repeat(6,1fr)",
                      gap: 4,
                    }}
                  >
                    {filtered.map((em, i) => (
                      <button
                        key={i}
                        onClick={() => {
                          setReactedMsgs((r) => ({
                            ...r,
                            [emojiSheetMsgId!]:
                              r[emojiSheetMsgId!] === em ? "" : em,
                          }))
                          setShowEmojiSheet(false)
                          dismissLongPress()
                        }}
                        style={{
                          fontSize: 28,
                          background: "none",
                          border: "none",
                          cursor: "pointer",
                          padding: "6px 4px",
                          borderRadius: 10,
                          lineHeight: 1,
                          textAlign: "center",
                        }}
                      >
                        {em}
                      </button>
                    ))}
                  </div>
                  <div style={{ height: 12 }} />
                </div>
                {/* Category tabs */}
                <div
                  style={{
                    borderTop: "1px solid #F0F0F0",
                    display: "flex",
                    padding: "6px 0 10px",
                  }}
                >
                  {catLabels.map((lbl, ci) => (
                    <button
                      key={ci}
                      onClick={() => {
                        setEmojiCategory(ci)
                        setEmojiSearch("")
                      }}
                      style={{
                        flex: 1,
                        background: "none",
                        border: "none",
                        cursor: "pointer",
                        padding: "6px 0",
                        display: "flex",
                        flexDirection: "column",
                        alignItems: "center",
                        gap: 3,
                      }}
                    >
                      <span style={{ fontSize: 20 }}>{lbl}</span>
                      <div
                        style={{
                          width: 20,
                          height: 2,
                          borderRadius: 1,
                          background:
                            emojiCategory === ci && !emojiSearch
                              ? "#8B5CF6"
                              : "transparent",
                          transition: "background 0.15s",
                        }}
                      />
                    </button>
                  ))}
                </div>
              </div>
            </div>
          )
        })()}

      {/* Share Profile sheet */}
      {showShareProfile && (
        <div
          style={{
            position: "absolute",
            inset: 0,
            zIndex: 210,
            display: "flex",
            flexDirection: "column",
            overflow: "hidden",
          }}
        >
          <div
            style={{
              flex: 1,
              background: "rgba(0,0,0,0.45)",
              animation: "fadeIn 0.2s ease",
            }}
            onClick={() => {
              setShowShareProfile(false)
              setShareSelected(new Set())
              setShareSearch("")
              setShareNote("")
            }}
          />
          <div
            style={{
              background: "#fff",
              borderRadius: "24px 24px 0 0",
              animation: "slideUpSheet 0.38s cubic-bezier(0.16,1,0.3,1)",
              display: "flex",
              flexDirection: "column",
              maxHeight: "78%",
            }}
          >
            <div
              style={{
                display: "flex",
                justifyContent: "center",
                padding: "10px 0 0",
              }}
            >
              <div
                style={{
                  width: 40,
                  height: 4,
                  borderRadius: 2,
                  background: "#E0E0E0",
                }}
              />
            </div>
            <div
              style={{
                padding: "12px 16px 8px",
                display: "flex",
                gap: 10,
                alignItems: "center",
              }}
            >
              <div
                style={{
                  flex: 1,
                  display: "flex",
                  alignItems: "center",
                  background: "#F3F4F6",
                  borderRadius: 20,
                  padding: "8px 14px",
                  gap: 8,
                }}
              >
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <circle cx="7" cy="7" r="5" stroke="#888" strokeWidth="1.5" />
                  <path
                    d="M11 11l3 3"
                    stroke="#888"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                  />
                </svg>
                <input
                  value={shareSearch}
                  onChange={(e) => setShareSearch(e.target.value)}
                  placeholder="Search"
                  style={{
                    background: "none",
                    border: "none",
                    outline: "none",
                    flex: 1,
                    fontFamily: "'Outfit',sans-serif",
                    fontSize: 14,
                    color: "#111",
                  }}
                />
              </div>
              <div
                style={{
                  width: 36,
                  height: 36,
                  borderRadius: 18,
                  background: "#F3F4F6",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <circle cx="6" cy="7" r="3" stroke="#555" strokeWidth="1.3" />
                  <circle
                    cx="13"
                    cy="7"
                    r="2.5"
                    stroke="#555"
                    strokeWidth="1.3"
                  />
                  <path
                    d="M1 15c0-2.5 2.2-4 5-4s5 1.5 5 4"
                    stroke="#555"
                    strokeWidth="1.3"
                    strokeLinecap="round"
                  />
                  <path
                    d="M14 11c2 .5 3 1.7 3 3.5"
                    stroke="#555"
                    strokeWidth="1.2"
                    strokeLinecap="round"
                  />
                  <path
                    d="M11 6l2 2"
                    stroke="#8B5CF6"
                    strokeWidth="1.3"
                    strokeLinecap="round"
                  />
                  <path
                    d="M13 4v4"
                    stroke="#8B5CF6"
                    strokeWidth="1.3"
                    strokeLinecap="round"
                  />
                </svg>
              </div>
            </div>
            <div
              style={{ flex: 1, overflowY: "auto", padding: "4px 16px 8px" }}
            >
              <div
                style={{
                  display: "grid",
                  gridTemplateColumns: "1fr 1fr 1fr",
                  gap: "16px 8px",
                }}
              >
                {[
                  { id: 1, name: "Alex Kim", color: "#8B5CF6", initials: "AK" },
                  { id: 2, name: "Sara Lee", color: "#EC4899", initials: "SL" },
                  { id: 3, name: "Jay Park", color: "#10B981", initials: "JP" },
                  { id: 4, name: "Mia Chen", color: "#F59E0B", initials: "MC" },
                  { id: 5, name: "Tom Wu", color: "#3B82F6", initials: "TW" },
                  { id: 6, name: "Zara Ali", color: "#EF4444", initials: "ZA" },
                  { id: 7, name: "Dev Roy", color: "#6366F1", initials: "DR" },
                  { id: 8, name: "Nina Fox", color: "#14B8A6", initials: "NF" },
                  { id: 9, name: "Max Sun", color: "#F97316", initials: "MS" },
                ]
                  .filter((c) =>
                    c.name.toLowerCase().includes(shareSearch.toLowerCase()),
                  )
                  .map((c) => (
                    <button
                      key={c.id}
                      onClick={() =>
                        setShareSelected((s) => {
                          const n = new Set(s)
                          n.has(c.id) ? n.delete(c.id) : n.add(c.id)
                          return n
                        })
                      }
                      style={{
                        display: "flex",
                        flexDirection: "column",
                        alignItems: "center",
                        gap: 6,
                        background: "none",
                        border: "none",
                        cursor: "pointer",
                      }}
                    >
                      <div style={{ position: "relative" }}>
                        <div
                          style={{
                            width: 64,
                            height: 64,
                            borderRadius: 32,
                            background: c.color,
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                            fontSize: 18,
                            fontWeight: 700,
                            color: "white",
                            border: shareSelected.has(c.id)
                              ? `3px solid ${c.color}`
                              : "3px solid transparent",
                            boxShadow: shareSelected.has(c.id)
                              ? `0 0 0 2px ${c.color}40`
                              : "none",
                            transition: "border 0.15s",
                          }}
                        >
                          {c.initials}
                        </div>
                        {shareSelected.has(c.id) && (
                          <div
                            style={{
                              position: "absolute",
                              bottom: 0,
                              right: 0,
                              width: 20,
                              height: 20,
                              borderRadius: 10,
                              background: "#3B82F6",
                              border: "2px solid #fff",
                              display: "flex",
                              alignItems: "center",
                              justifyContent: "center",
                            }}
                          >
                            <svg
                              width="10"
                              height="8"
                              viewBox="0 0 10 8"
                              fill="none"
                            >
                              <path
                                d="M1 4l3 3 5-6"
                                stroke="white"
                                strokeWidth="1.5"
                                strokeLinecap="round"
                                strokeLinejoin="round"
                              />
                            </svg>
                          </div>
                        )}
                      </div>
                      <span
                        style={{
                          fontSize: 11,
                          color: "#333",
                          fontFamily: "'Outfit',sans-serif",
                          fontWeight: 600,
                          textAlign: "center",
                          lineHeight: 1.3,
                        }}
                      >
                        {c.name}
                      </span>
                    </button>
                  ))}
              </div>
            </div>
            <div
              style={{
                padding: "10px 16px 20px",
                borderTop: "1px solid #F0F0F0",
              }}
            >
              <input
                value={shareNote}
                onChange={(e) => setShareNote(e.target.value)}
                placeholder="Write a message..."
                style={{
                  width: "100%",
                  background: "#F3F4F6",
                  border: "none",
                  borderRadius: 12,
                  padding: "10px 14px",
                  fontFamily: "'Outfit',sans-serif",
                  fontSize: 14,
                  color: "#111",
                  outline: "none",
                  marginBottom: 10,
                }}
              />
              <button
                onClick={() => {
                  setShowShareProfile(false)
                  setShareSelected(new Set())
                  setShareSearch("")
                  setShareNote("")
                }}
                style={{
                  width: "100%",
                  height: 48,
                  borderRadius: 24,
                  background:
                    shareSelected.size > 0
                      ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                      : "#E5E7EB",
                  border: "none",
                  cursor: shareSelected.size > 0 ? "pointer" : "default",
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 700,
                  fontSize: 16,
                  color: shareSelected.size > 0 ? "#fff" : "#9CA3AF",
                }}
              >
                Send{shareSelected.size > 0 ? ` (${shareSelected.size})` : ""}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Forward message sheet */}
      {forwardMsg && (
        <div
          style={{
            position: "absolute",
            inset: 0,
            zIndex: 210,
            display: "flex",
            flexDirection: "column",
            overflow: "hidden",
          }}
        >
          <div
            style={{
              flex: 1,
              background: "rgba(0,0,0,0.45)",
              animation: "fadeIn 0.2s ease",
            }}
            onClick={() => {
              setForwardMsg(null)
              setFwdSelected(new Set())
              setFwdSearch("")
              setFwdNote("")
            }}
          />
          <div
            style={{
              background: "#fff",
              borderRadius: "24px 24px 0 0",
              animation: "slideUpSheet 0.38s cubic-bezier(0.16,1,0.3,1)",
              display: "flex",
              flexDirection: "column",
              maxHeight: "78%",
            }}
          >
            <div
              style={{
                display: "flex",
                justifyContent: "center",
                padding: "10px 0 0",
              }}
            >
              <div
                style={{
                  width: 40,
                  height: 4,
                  borderRadius: 2,
                  background: "#E0E0E0",
                }}
              />
            </div>
            <div
              style={{
                padding: "4px 16px 8px",
                display: "flex",
                gap: 10,
                alignItems: "center",
              }}
            >
              <span
                style={{
                  flex: 1,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 700,
                  fontSize: 16,
                  color: "#111",
                }}
              >
                Forward message
              </span>
              <button
                onClick={() => {
                  setForwardMsg(null)
                  setFwdSelected(new Set())
                }}
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                }}
              >
                <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                  <path
                    d="M5 5l10 10M15 5L5 15"
                    stroke="#999"
                    strokeWidth="1.6"
                    strokeLinecap="round"
                  />
                </svg>
              </button>
            </div>
            {/* Forwarded message preview */}
            <div
              style={{
                margin: "0 16px 10px",
                background: "#F8F8FF",
                borderRadius: 12,
                padding: "10px 12px",
                borderLeft: "3px solid #8B5CF6",
              }}
            >
              <div
                style={{
                  fontSize: 12,
                  color: "#8B5CF6",
                  fontWeight: 700,
                  marginBottom: 2,
                  fontFamily: "'Outfit',sans-serif",
                }}
              >
                Forwarding
              </div>
              <div
                style={{
                  fontSize: 13,
                  color: "#555",
                  fontFamily: "'Outfit',sans-serif",
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  whiteSpace: "nowrap",
                }}
              >
                {forwardMsg.text}
              </div>
            </div>
            <div
              style={{
                padding: "0 16px 8px",
                display: "flex",
                gap: 10,
                alignItems: "center",
              }}
            >
              <div
                style={{
                  flex: 1,
                  display: "flex",
                  alignItems: "center",
                  background: "#F3F4F6",
                  borderRadius: 20,
                  padding: "8px 14px",
                  gap: 8,
                }}
              >
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <circle cx="7" cy="7" r="5" stroke="#888" strokeWidth="1.5" />
                  <path
                    d="M11 11l3 3"
                    stroke="#888"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                  />
                </svg>
                <input
                  value={fwdSearch}
                  onChange={(e) => setFwdSearch(e.target.value)}
                  placeholder="Search"
                  style={{
                    background: "none",
                    border: "none",
                    outline: "none",
                    flex: 1,
                    fontFamily: "'Outfit',sans-serif",
                    fontSize: 14,
                    color: "#111",
                  }}
                />
              </div>
            </div>
            <div
              style={{ flex: 1, overflowY: "auto", padding: "4px 16px 8px" }}
            >
              <div
                style={{
                  display: "grid",
                  gridTemplateColumns: "1fr 1fr 1fr",
                  gap: "16px 8px",
                }}
              >
                {[
                  { id: 1, name: "Alex Kim", color: "#8B5CF6", initials: "AK" },
                  { id: 2, name: "Sara Lee", color: "#EC4899", initials: "SL" },
                  { id: 3, name: "Jay Park", color: "#10B981", initials: "JP" },
                  { id: 4, name: "Mia Chen", color: "#F59E0B", initials: "MC" },
                  { id: 5, name: "Tom Wu", color: "#3B82F6", initials: "TW" },
                  { id: 6, name: "Zara Ali", color: "#EF4444", initials: "ZA" },
                  { id: 7, name: "Dev Roy", color: "#6366F1", initials: "DR" },
                  { id: 8, name: "Nina Fox", color: "#14B8A6", initials: "NF" },
                  { id: 9, name: "Max Sun", color: "#F97316", initials: "MS" },
                ]
                  .filter((c) =>
                    c.name.toLowerCase().includes(fwdSearch.toLowerCase()),
                  )
                  .map((c) => (
                    <button
                      key={c.id}
                      onClick={() =>
                        setFwdSelected((s) => {
                          const n = new Set(s)
                          n.has(c.id) ? n.delete(c.id) : n.add(c.id)
                          return n
                        })
                      }
                      style={{
                        display: "flex",
                        flexDirection: "column",
                        alignItems: "center",
                        gap: 6,
                        background: "none",
                        border: "none",
                        cursor: "pointer",
                      }}
                    >
                      <div style={{ position: "relative" }}>
                        <div
                          style={{
                            width: 64,
                            height: 64,
                            borderRadius: 32,
                            background: c.color,
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                            fontSize: 18,
                            fontWeight: 700,
                            color: "white",
                            border: fwdSelected.has(c.id)
                              ? `3px solid ${c.color}`
                              : "3px solid transparent",
                            boxShadow: fwdSelected.has(c.id)
                              ? `0 0 0 2px ${c.color}40`
                              : "none",
                            transition: "border 0.15s",
                          }}
                        >
                          {c.initials}
                        </div>
                        {fwdSelected.has(c.id) && (
                          <div
                            style={{
                              position: "absolute",
                              bottom: 0,
                              right: 0,
                              width: 20,
                              height: 20,
                              borderRadius: 10,
                              background: "#3B82F6",
                              border: "2px solid #fff",
                              display: "flex",
                              alignItems: "center",
                              justifyContent: "center",
                            }}
                          >
                            <svg
                              width="10"
                              height="8"
                              viewBox="0 0 10 8"
                              fill="none"
                            >
                              <path
                                d="M1 4l3 3 5-6"
                                stroke="white"
                                strokeWidth="1.5"
                                strokeLinecap="round"
                                strokeLinejoin="round"
                              />
                            </svg>
                          </div>
                        )}
                      </div>
                      <span
                        style={{
                          fontSize: 11,
                          color: "#333",
                          fontFamily: "'Outfit',sans-serif",
                          fontWeight: 600,
                          textAlign: "center",
                          lineHeight: 1.3,
                        }}
                      >
                        {c.name}
                      </span>
                    </button>
                  ))}
              </div>
            </div>
            <div
              style={{
                padding: "10px 16px 20px",
                borderTop: "1px solid #F0F0F0",
              }}
            >
              <input
                value={fwdNote}
                onChange={(e) => setFwdNote(e.target.value)}
                placeholder="Write a message..."
                style={{
                  width: "100%",
                  background: "#F3F4F6",
                  border: "none",
                  borderRadius: 12,
                  padding: "10px 14px",
                  fontFamily: "'Outfit',sans-serif",
                  fontSize: 14,
                  color: "#111",
                  outline: "none",
                  marginBottom: 10,
                }}
              />
              <button
                onClick={() => {
                  setForwardMsg(null)
                  setFwdSelected(new Set())
                  setFwdSearch("")
                  setFwdNote("")
                }}
                style={{
                  width: "100%",
                  height: 48,
                  borderRadius: 24,
                  background:
                    fwdSelected.size > 0
                      ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                      : "#E5E7EB",
                  border: "none",
                  cursor: fwdSelected.size > 0 ? "pointer" : "default",
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 700,
                  fontSize: 16,
                  color: fwdSelected.size > 0 ? "#fff" : "#9CA3AF",
                }}
              >
                Send{fwdSelected.size > 0 ? ` (${fwdSelected.size})` : ""}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Attachment panel — inline below input, pushes messages up */}
      {showAttach && (
        <div
          style={{
            background: "#fff",
            borderTop: "1px solid #F0F0F0",
            flexShrink: 0,
            animation: "slideUpSheet 0.22s cubic-bezier(0.22,1,0.36,1)",
          }}
        >
          {/* Drag handle */}
          <div
            style={{
              display: "flex",
              justifyContent: "center",
              padding: "8px 0 4px",
            }}
          >
            <div
              style={{
                width: 36,
                height: 4,
                borderRadius: 2,
                background: "#E0E0E0",
              }}
            />
          </div>
          {/* Action buttons row */}
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "1fr 1fr 1fr 1fr",
              padding: "8px 16px 12px",
              gap: "4px 0",
            }}
          >
            {[
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <rect
                      x="2"
                      y="4"
                      width="22"
                      height="18"
                      rx="3"
                      fill="#4F46E5"
                    />
                    <path
                      d="M2 12l7 5 5-4 5 5 5-3"
                      stroke="white"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                    <circle cx="8" cy="9" r="2" fill="white" opacity="0.8" />
                  </svg>
                ),
                label: "Gallery",
              },
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <rect
                      x="2"
                      y="5"
                      width="22"
                      height="17"
                      rx="3"
                      fill="#EC4899"
                    />
                    <circle
                      cx="13"
                      cy="13.5"
                      r="4.5"
                      stroke="white"
                      strokeWidth="1.8"
                    />
                    <circle
                      cx="13"
                      cy="13.5"
                      r="2"
                      fill="white"
                      opacity="0.5"
                    />
                    <path
                      d="M8 6l2-2h6l2 2"
                      stroke="white"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "Camera",
              },
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <circle cx="13" cy="13" r="11" fill="#10B981" />
                    <circle
                      cx="13"
                      cy="10"
                      r="3.5"
                      stroke="white"
                      strokeWidth="1.5"
                    />
                    <path
                      d="M6 22c0-3.5 3.1-6 7-6s7 2.5 7 6"
                      stroke="white"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Contact",
              },
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <circle
                      cx="13"
                      cy="11"
                      r="7"
                      stroke="#EF4444"
                      strokeWidth="1.8"
                      fill="#FEE2E2"
                    />
                    <circle cx="13" cy="11" r="2.5" fill="#EF4444" />
                    <path d="M13 18l-3 5h6l-3-5z" fill="#EF4444" />
                  </svg>
                ),
                label: "Location",
              },
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <rect
                      x="4"
                      y="3"
                      width="18"
                      height="20"
                      rx="3"
                      fill="#F97316"
                    />
                    <path
                      d="M8 9h10M8 13h10M8 17h6"
                      stroke="white"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Document",
              },
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <rect
                      x="3"
                      y="5"
                      width="20"
                      height="16"
                      rx="3"
                      fill="#8B5CF6"
                    />
                    <path
                      d="M8 11h10M8 15h6"
                      stroke="white"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                    <circle cx="6" cy="11" r="1.5" fill="white" />
                    <circle cx="6" cy="15" r="1.5" fill="white" />
                  </svg>
                ),
                label: "Poll",
              },
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <rect
                      x="3"
                      y="3"
                      width="20"
                      height="20"
                      rx="3"
                      fill="#EF4444"
                    />
                    <rect
                      x="7"
                      y="6"
                      width="12"
                      height="3"
                      rx="1"
                      fill="white"
                    />
                    <circle cx="9" cy="5" r="1.5" fill="white" />
                    <circle cx="17" cy="5" r="1.5" fill="white" />
                    <path
                      d="M7 13h12M7 17h8"
                      stroke="white"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                    />
                  </svg>
                ),
                label: "Event",
              },
              {
                icon: (
                  <svg width="26" height="26" viewBox="0 0 26 26" fill="none">
                    <rect
                      x="3"
                      y="3"
                      width="20"
                      height="20"
                      rx="3"
                      fill="#06B6D4"
                    />
                    <path
                      d="M8 13l3 3 7-7"
                      stroke="white"
                      strokeWidth="2"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                ),
                label: "AI Images",
              },
            ].map((item) => (
              <button
                key={item.label}
                onClick={() => setShowAttach(false)}
                style={{
                  display: "flex",
                  flexDirection: "column",
                  alignItems: "center",
                  gap: 6,
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  padding: "4px 0",
                }}
              >
                <div
                  style={{
                    width: 52,
                    height: 52,
                    borderRadius: 26,
                    background: "#F5F5F5",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                  }}
                >
                  {item.icon}
                </div>
                <span style={{ fontSize: 11, color: "#444", fontWeight: 500 }}>
                  {item.label}
                </span>
              </button>
            ))}
          </div>
          {/* Recent media strip */}
          <div style={{ borderTop: "1px solid #F0F0F0" }}>
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "center",
                padding: "8px 16px 4px",
              }}
            >
              <span
                style={{
                  fontSize: 12,
                  fontWeight: 700,
                  color: "#555",
                  letterSpacing: 0.2,
                }}
              >
                Recents
              </span>
              <button
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  fontSize: 12,
                  color: "#8B5CF6",
                  fontWeight: 600,
                }}
              >
                See all
              </button>
            </div>
            <div
              style={{
                display: "flex",
                gap: 2,
                padding: "0 0 4px",
                overflowX: "auto",
              }}
            >
              {[
                {
                  url: "https://images.unsplash.com/photo-1506905925346-21bda4d32df4?w=80&h=80&fit=crop",
                  video: false,
                },
                {
                  url: "https://images.unsplash.com/photo-1531746020798-e6953c6e8e04?w=80&h=80&fit=crop",
                  video: true,
                },
                {
                  url: "https://images.unsplash.com/photo-1518020382113-a7e8fc38eac9?w=80&h=80&fit=crop",
                  video: false,
                },
                {
                  url: "https://images.unsplash.com/photo-1540553016722-983e48a2cd10?w=80&h=80&fit=crop",
                  video: false,
                },
                {
                  url: "https://images.unsplash.com/photo-1500462918059-b1a0cb512f1d?w=80&h=80&fit=crop",
                  video: true,
                },
                {
                  url: "https://images.unsplash.com/photo-1470770903676-69b98201ea1c?w=80&h=80&fit=crop",
                  video: false,
                },
                {
                  url: "https://images.unsplash.com/photo-1519125323398-675f0ddb6308?w=80&h=80&fit=crop",
                  video: false,
                },
              ].map((item, i) => (
                <button
                  key={i}
                  onClick={() => setShowAttach(false)}
                  style={{
                    position: "relative",
                    width: 72,
                    height: 72,
                    flexShrink: 0,
                    background: "none",
                    border: "none",
                    cursor: "pointer",
                    padding: 0,
                  }}
                >
                  <img
                    src={item.url}
                    alt=""
                    style={{
                      width: 72,
                      height: 72,
                      objectFit: "cover",
                      display: "block",
                    }}
                  />
                  {item.video && (
                    <div
                      style={{
                        position: "absolute",
                        inset: 0,
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                        background: "rgba(0,0,0,0.25)",
                      }}
                    >
                      <div
                        style={{
                          width: 24,
                          height: 24,
                          borderRadius: 12,
                          background: "rgba(255,255,255,0.85)",
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                        }}
                      >
                        <svg
                          width="10"
                          height="10"
                          viewBox="0 0 10 10"
                          fill="none"
                        >
                          <polygon points="2,1 9,5 2,9" fill="#111" />
                        </svg>
                      </div>
                    </div>
                  )}
                </button>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function ChatContextMenu({
  chat,
  onClose,
  pinnedIds,
  setPinnedIds,
  mutedIds,
  setMutedIds,
  archivedIds,
  setArchivedIds,
}: {
  chat: ChatEntry
  onClose: () => void
  pinnedIds: Set<number>
  setPinnedIds: (s: Set<number>) => void
  mutedIds: Set<number>
  setMutedIds: (s: Set<number>) => void
  archivedIds: Set<number>
  setArchivedIds: (s: Set<number>) => void
}) {
  const isPinned = pinnedIds.has(chat.id)
  const isMuted = mutedIds.has(chat.id)
  const isArchived = archivedIds.has(chat.id)
  const items = [
    {
      label: isPinned ? "Unpin Chat" : "Pin Chat",
      icon: "📌",
      action: () => {
        const n = new Set(pinnedIds)
        isPinned ? n.delete(chat.id) : n.add(chat.id)
        setPinnedIds(n)
        onClose()
      },
    },
    {
      label: isMuted ? "Unmute" : "Mute",
      icon: isMuted ? "🔔" : "🔕",
      action: () => {
        const n = new Set(mutedIds)
        isMuted ? n.delete(chat.id) : n.add(chat.id)
        setMutedIds(n)
        onClose()
      },
    },
    {
      label: isArchived ? "Unarchive" : "Archive",
      icon: "🗃️",
      action: () => {
        const n = new Set(archivedIds)
        isArchived ? n.delete(chat.id) : n.add(chat.id)
        setArchivedIds(n)
        onClose()
      },
    },
    { label: "Notification Settings", icon: "⚙️", action: onClose },
    { label: "Delete Chat", icon: "🗑️", action: onClose },
  ]
  return (
    <div
      style={{ position: "absolute", inset: 0, zIndex: 99 }}
      onClick={onClose}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        style={{
          position: "absolute",
          bottom: 80,
          right: 20,
          background: "#ffffff",
          borderRadius: 14,
          border: "1px solid #EBEBEB",
          overflow: "hidden",
          minWidth: 190,
          boxShadow: "0 8px 32px rgba(0,0,0,0.12)",
          animation: "scaleIn 0.15s ease",
        }}
      >
        <div
          style={{
            padding: "12px 16px 8px",
            borderBottom: "1px solid #EBEBEB",
          }}
        >
          <div style={{ fontWeight: 700, fontSize: 13, color: "#111" }}>
            {chat.name}
          </div>
          <div style={{ fontSize: 11, color: "#888" }}>{chat.handle}</div>
        </div>
        {items.map((item) => (
          <button
            key={item.label}
            onClick={item.action}
            style={{
              width: "100%",
              display: "flex",
              alignItems: "center",
              gap: 10,
              padding: "11px 16px",
              background: "none",
              border: "none",
              cursor: "pointer",
              textAlign: "left",
            }}
          >
            <span style={{ fontSize: 15 }}>{item.icon}</span>
            <span
              style={{
                fontSize: 14,
                color: item.label.includes("Delete") ? "#EF4444" : "#111",
                fontFamily: "'Outfit',sans-serif",
              }}
            >
              {item.label}
            </span>
          </button>
        ))}
      </div>
    </div>
  )
}

function InboxPage() {
  const [activeTab, setActiveTab] = useState<InboxTab>("Chats")
  const [showSearch, setShowSearch] = useState(false)
  const [search, setSearch] = useState("")
  const [showGroupModal, setShowGroupModal] = useState(false)
  const [groupSearch, setGroupSearch] = useState("")
  const [selectedMembers, setSelectedMembers] = useState<Set<number>>(new Set())
  const [contextMenu, setContextMenu] = useState<ChatEntry | null>(null)
  const [openChat, setOpenChat] = useState<ChatEntry | null>(null)
  const [pinnedIds, setPinnedIds] = useState<Set<number>>(new Set([4]))
  const [mutedIds, setMutedIds] = useState<Set<number>>(new Set())
  const [archivedIds, setArchivedIds] = useState<Set<number>>(new Set())
  const [showArchived, setShowArchived] = useState(false)
  const allChats: ChatEntry[] = [...INBOX_CHATS, ...GROUP_CHATS]
  const [showStoryCreator, setShowStoryCreator] = useState(false)
  const [storyType, setStoryType] = useState<"photo" | "text" | "video" | null>(
    null,
  )
  const [storyText, setStoryText] = useState("")
  const [storyBg, setStoryBg] = useState(0)
  const storyBgs = [
    "linear-gradient(135deg,#8B5CF6,#EC4899)",
    "linear-gradient(135deg,#0EA5E9,#6366F1)",
    "linear-gradient(135deg,#F59E0B,#EF4444)",
    "linear-gradient(135deg,#10B981,#0EA5E9)",
    "linear-gradient(135deg,#EC4899,#F59E0B)",
    "linear-gradient(135deg,#111,#374151)",
  ]

  const filtered = allChats.filter(
    (c) =>
      !archivedIds.has(c.id) &&
      (c.name.toLowerCase().includes(search.toLowerCase()) ||
        c.handle.includes(search.toLowerCase())),
  )
  const archived = allChats.filter((c) => archivedIds.has(c.id))

  function activityIcon(type: string) {
    if (type === "like")
      return (
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
          <path
            d="M8 13S2 9 2 5.5A3 3 0 018 4a3 3 0 016 1.5C14 9 8 13 8 13z"
            fill="#EC4899"
          />
        </svg>
      )
    if (type === "follow")
      return (
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
          <circle cx="7" cy="5" r="3" stroke="#A78BFA" strokeWidth="1.4" />
          <path
            d="M2 14c0-3 2.3-5 5-5s5 2 5 5"
            stroke="#A78BFA"
            strokeWidth="1.4"
            strokeLinecap="round"
          />
          <path
            d="M13 7l1.5 1.5L17 6"
            stroke="#10B981"
            strokeWidth="1.4"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      )
    if (type === "comment")
      return (
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
          <path
            d="M2 2h12v9H9.5l-2 2.5L5.5 11H2V2z"
            stroke="#38BDF8"
            strokeWidth="1.4"
            strokeLinejoin="round"
          />
        </svg>
      )
    if (type === "save")
      return (
        <svg width="14" height="16" viewBox="0 0 14 16" fill="none">
          <path d="M2 2h10v12l-5-3-5 3V2z" fill="#FBBF24" />
        </svg>
      )
    if (type === "profile")
      return (
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="6" r="3" stroke="#34D399" strokeWidth="1.4" />
          <path
            d="M2 14c0-3 2.7-4.5 6-4.5s6 1.5 6 4.5"
            stroke="#34D399"
            strokeWidth="1.4"
            strokeLinecap="round"
          />
        </svg>
      )
    return (
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
        <circle cx="8" cy="8" r="6" fill="#8B5CF6" opacity="0.3" />
        <circle cx="8" cy="8" r="2.5" fill="#8B5CF6" />
      </svg>
    )
  }

  // Light theme tokens
  const L = {
    bg: "#FFFFFF",
    bg2: "#F7F7F7",
    bg3: "#F0F0F0",
    text: "#111111",
    sub: "#888888",
    muted: "#BBBBBB",
    border: "#EBEBEB",
    borderStrong: "#DBDBDB",
    pill: "rgba(139,92,246,0.10)",
    pillText: "#7C3AED",
  }

  return (
    <div
      style={{
        flex: 1,
        display: "flex",
        flexDirection: "column",
        background: L.bg,
        overflow: "hidden",
        position: "relative",
      }}
    >
      {/* Group create modal */}
      {showGroupModal && (
        <div
          style={{
            position: "absolute",
            inset: 0,
            zIndex: 80,
            background: L.bg,
            display: "flex",
            flexDirection: "column",
          }}
        >
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 12,
              padding: "14px 20px",
              borderBottom: `1px solid ${L.border}`,
            }}
          >
            <button
              onClick={() => {
                setShowGroupModal(false)
                setSelectedMembers(new Set())
                setGroupSearch("")
              }}
              style={{
                background: "none",
                border: "none",
                cursor: "pointer",
                color: "#8B5CF6",
                fontSize: 14,
                fontWeight: 600,
              }}
            >
              Cancel
            </button>
            <span
              style={{
                flex: 1,
                textAlign: "center",
                fontFamily: "'Outfit',sans-serif",
                fontSize: 16,
                fontWeight: 700,
                color: L.text,
              }}
            >
              New Group
            </span>
            <button
              onClick={() => {
                setShowGroupModal(false)
                setSelectedMembers(new Set())
                setGroupSearch("")
              }}
              style={{
                background:
                  selectedMembers.size > 0
                    ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                    : L.bg3,
                border: "none",
                borderRadius: 20,
                padding: "6px 14px",
                color: selectedMembers.size > 0 ? "white" : L.muted,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 700,
                fontSize: 13,
                cursor: "pointer",
              }}
            >
              Create
            </button>
          </div>
          {selectedMembers.size > 0 && (
            <div
              style={{
                display: "flex",
                gap: 10,
                padding: "10px 20px",
                overflowX: "auto",
                borderBottom: `1px solid ${L.border}`,
              }}
            >
              {INBOX_CHATS.filter((c) => selectedMembers.has(c.id)).map((c) => (
                <div
                  key={c.id}
                  style={{
                    display: "flex",
                    flexDirection: "column",
                    alignItems: "center",
                    gap: 4,
                    flexShrink: 0,
                    position: "relative",
                  }}
                >
                  <div
                    style={{
                      width: 44,
                      height: 44,
                      borderRadius: 22,
                      background: c.color,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      fontSize: 13,
                      fontWeight: 700,
                      color: "white",
                    }}
                  >
                    {c.initials}
                  </div>
                  <button
                    onClick={() => {
                      const n = new Set(selectedMembers)
                      n.delete(c.id)
                      setSelectedMembers(n)
                    }}
                    style={{
                      position: "absolute",
                      top: -4,
                      right: -4,
                      width: 16,
                      height: 16,
                      borderRadius: 8,
                      background: "#888",
                      border: "none",
                      cursor: "pointer",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      fontSize: 10,
                      color: "white",
                    }}
                  >
                    ×
                  </button>
                  <span style={{ fontSize: 9, color: L.sub }}>
                    {c.name.split(" ")[0]}
                  </span>
                </div>
              ))}
            </div>
          )}
          <div style={{ padding: "10px 20px" }}>
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 10,
                background: L.bg2,
                borderRadius: 12,
                padding: "10px 14px",
                border: `1px solid ${L.border}`,
              }}
            >
              <svg width="15" height="15" viewBox="0 0 15 15" fill="none">
                <circle
                  cx="6"
                  cy="6"
                  r="4.5"
                  stroke="#AAAAAA"
                  strokeWidth="1.3"
                />
                <path
                  d="M10 10L14 14"
                  stroke="#AAAAAA"
                  strokeWidth="1.3"
                  strokeLinecap="round"
                />
              </svg>
              <input
                autoFocus
                placeholder="Search by name or username"
                value={groupSearch}
                onChange={(e) => setGroupSearch(e.target.value)}
                style={{
                  background: "none",
                  border: "none",
                  outline: "none",
                  color: L.text,
                  fontFamily: "'Outfit',sans-serif",
                  fontSize: 14,
                  flex: 1,
                }}
              />
            </div>
          </div>
          <div style={{ flex: 1, overflowY: "auto" }}>
            {INBOX_CHATS.filter(
              (c) =>
                c.name.toLowerCase().includes(groupSearch.toLowerCase()) ||
                c.handle.includes(groupSearch.toLowerCase()),
            ).map((chat) => {
              const sel = selectedMembers.has(chat.id)
              return (
                <div
                  key={chat.id}
                  onClick={() => {
                    const n = new Set(selectedMembers)
                    sel ? n.delete(chat.id) : n.add(chat.id)
                    setSelectedMembers(n)
                  }}
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 14,
                    padding: "12px 20px",
                    cursor: "pointer",
                  }}
                >
                  <div
                    style={{
                      width: 46,
                      height: 46,
                      borderRadius: 23,
                      background: chat.color,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      fontSize: 15,
                      fontWeight: 700,
                      color: "white",
                    }}
                  >
                    {chat.initials}
                  </div>
                  <div style={{ flex: 1 }}>
                    <div
                      style={{ fontSize: 14, fontWeight: 600, color: L.text }}
                    >
                      {chat.name}
                    </div>
                    <div style={{ fontSize: 12, color: L.sub }}>
                      {chat.handle}
                    </div>
                  </div>
                  <div
                    style={{
                      width: 22,
                      height: 22,
                      borderRadius: 11,
                      border: `2px solid ${sel ? "#8B5CF6" : L.borderStrong}`,
                      background: sel ? "#8B5CF6" : "transparent",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                    }}
                  >
                    {sel && (
                      <svg
                        width="11"
                        height="11"
                        viewBox="0 0 11 11"
                        fill="none"
                      >
                        <path
                          d="M2 5.5l2.5 2.5 4.5-5"
                          stroke="white"
                          strokeWidth="1.5"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                      </svg>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}

      {/* Context menu */}
      {contextMenu && (
        <ChatContextMenu
          chat={contextMenu}
          onClose={() => setContextMenu(null)}
          pinnedIds={pinnedIds}
          setPinnedIds={setPinnedIds}
          mutedIds={mutedIds}
          setMutedIds={setMutedIds}
          archivedIds={archivedIds}
          setArchivedIds={setArchivedIds}
        />
      )}
      {openChat && (
        <ChatView chat={openChat} onBack={() => setOpenChat(null)} />
      )}

      {/* Header */}
      <div
        style={{
          padding: "14px 20px 0",
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        <span
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontSize: 22,
            fontWeight: 700,
            color: L.text,
          }}
        >
          Inbox
        </span>
        <div style={{ display: "flex", gap: 10, alignItems: "center" }}>
          <button
            onClick={() => {
              setShowSearch((s) => !s)
              if (showSearch) setSearch("")
            }}
            style={{
              width: 36,
              height: 36,
              borderRadius: 18,
              background: showSearch ? "rgba(139,92,246,0.1)" : L.bg2,
              border: `1px solid ${L.border}`,
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="17" height="17" viewBox="0 0 17 17" fill="none">
              <circle
                cx="7"
                cy="7"
                r="5.5"
                stroke={showSearch ? "#8B5CF6" : "#AAAAAA"}
                strokeWidth="1.5"
              />
              <path
                d="M12 12L16 16"
                stroke={showSearch ? "#8B5CF6" : "#AAAAAA"}
                strokeWidth="1.5"
                strokeLinecap="round"
              />
            </svg>
          </button>
        </div>
      </div>

      {/* Search bar (expandable) */}
      {showSearch && (
        <div style={{ padding: "10px 20px 0" }}>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 10,
              background: L.bg2,
              borderRadius: 12,
              padding: "10px 14px",
              border: `1px solid ${L.borderStrong}`,
            }}
          >
            <svg width="15" height="15" viewBox="0 0 15 15" fill="none">
              <circle
                cx="6"
                cy="6"
                r="4.5"
                stroke="#8B5CF6"
                strokeWidth="1.3"
              />
              <path
                d="M10 10L14 14"
                stroke="#8B5CF6"
                strokeWidth="1.3"
                strokeLinecap="round"
              />
            </svg>
            <input
              autoFocus
              placeholder="Search users, sounds, videos…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              style={{
                background: "none",
                border: "none",
                outline: "none",
                color: L.text,
                fontFamily: "'Outfit',sans-serif",
                fontSize: 14,
                flex: 1,
              }}
            />
            {search && (
              <button
                onClick={() => setSearch("")}
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  color: L.muted,
                  fontSize: 16,
                }}
              >
                ×
              </button>
            )}
          </div>
        </div>
      )}

      {/* Tabs */}
      <div style={{ display: "flex", padding: "10px 20px 0", gap: 6 }}>
        {INBOX_TABS.map((tab) => (
          <button
            key={tab}
            onClick={() => setActiveTab(tab)}
            style={{
              flex: 1,
              height: 32,
              borderRadius: 20,
              background:
                activeTab === tab
                  ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                  : L.bg2,
              border: `1px solid ${
                activeTab === tab ? "transparent" : L.border
              }`,
              cursor: "pointer",
              fontFamily: "'Outfit',sans-serif",
              fontSize: 12,
              fontWeight: 600,
              color: activeTab === tab ? "white" : L.sub,
            }}
          >
            {tab}
          </button>
        ))}
      </div>

      {/* Chats tab */}
      {activeTab === "Chats" && (
        <>
          {/* Story Creator Modal */}
          {showStoryCreator && (
            <div
              style={{
                position: "absolute",
                inset: 0,
                zIndex: 90,
                display: "flex",
                flexDirection: "column",
              }}
            >
              {/* If no type chosen → pick type screen */}
              {!storyType && (
                <div
                  style={{
                    flex: 1,
                    background: "#fff",
                    display: "flex",
                    flexDirection: "column",
                  }}
                >
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      padding: "14px 20px",
                      borderBottom: `1px solid ${L.border}`,
                    }}
                  >
                    <button
                      onClick={() => setShowStoryCreator(false)}
                      style={{
                        background: "none",
                        border: "none",
                        cursor: "pointer",
                        marginRight: 12,
                      }}
                    >
                      <svg
                        width="22"
                        height="22"
                        viewBox="0 0 22 22"
                        fill="none"
                      >
                        <path
                          d="M14 4L7 11l7 7"
                          stroke="#111"
                          strokeWidth="2"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                      </svg>
                    </button>
                    <span
                      style={{
                        fontFamily: "'Outfit',sans-serif",
                        fontSize: 17,
                        fontWeight: 700,
                        color: "#111",
                      }}
                    >
                      Create Story
                    </span>
                  </div>

                  {/* Preview area */}
                  <div
                    style={{
                      margin: "20px 20px 0",
                      borderRadius: 20,
                      overflow: "hidden",
                      background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                      height: 200,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      position: "relative",
                    }}
                  >
                    <div style={{ textAlign: "center" }}>
                      <div style={{ fontSize: 40, marginBottom: 8 }}>✨</div>
                      <span
                        style={{
                          color: "white",
                          fontFamily: "'Outfit',sans-serif",
                          fontWeight: 600,
                          fontSize: 15,
                          opacity: 0.9,
                        }}
                      >
                        Your story goes here
                      </span>
                    </div>
                    <div
                      style={{
                        position: "absolute",
                        top: 10,
                        right: 10,
                        background: "rgba(0,0,0,0.3)",
                        borderRadius: 20,
                        padding: "4px 10px",
                      }}
                    >
                      <span
                        style={{
                          color: "white",
                          fontSize: 11,
                          fontWeight: 600,
                        }}
                      >
                        24h
                      </span>
                    </div>
                  </div>

                  {/* Story type options */}
                  <div style={{ padding: "20px 20px 0" }}>
                    <div
                      style={{
                        fontSize: 12,
                        color: L.muted,
                        fontWeight: 600,
                        letterSpacing: "0.05em",
                        marginBottom: 12,
                      }}
                    >
                      CHOOSE TYPE
                    </div>
                    <div
                      style={{
                        display: "grid",
                        gridTemplateColumns: "1fr 1fr 1fr",
                        gap: 10,
                      }}
                    >
                      {[
                        {
                          type: "photo" as const,
                          icon: "📷",
                          label: "Photo",
                          sub: "Camera / Gallery",
                        },
                        {
                          type: "video" as const,
                          icon: "🎬",
                          label: "Video",
                          sub: "Up to 30s",
                        },
                        {
                          type: "text" as const,
                          icon: "✍️",
                          label: "Text",
                          sub: "Write anything",
                        },
                      ].map((opt) => (
                        <button
                          key={opt.type}
                          onClick={() => setStoryType(opt.type)}
                          style={{
                            background: L.bg2,
                            border: `1px solid ${L.border}`,
                            borderRadius: 16,
                            padding: "14px 8px",
                            cursor: "pointer",
                            display: "flex",
                            flexDirection: "column",
                            alignItems: "center",
                            gap: 6,
                          }}
                        >
                          <span style={{ fontSize: 28 }}>{opt.icon}</span>
                          <span
                            style={{
                              fontFamily: "'Outfit',sans-serif",
                              fontWeight: 700,
                              fontSize: 13,
                              color: "#111",
                            }}
                          >
                            {opt.label}
                          </span>
                          <span style={{ fontSize: 10, color: L.sub }}>
                            {opt.sub}
                          </span>
                        </button>
                      ))}
                    </div>
                  </div>

                  {/* Audience */}
                  <div style={{ padding: "20px 20px 0" }}>
                    <div
                      style={{
                        fontSize: 12,
                        color: L.muted,
                        fontWeight: 600,
                        letterSpacing: "0.05em",
                        marginBottom: 10,
                      }}
                    >
                      AUDIENCE
                    </div>
                    <div style={{ display: "flex", gap: 8 }}>
                      {["Everyone", "Friends", "Only me"].map((aud, i) => (
                        <button
                          key={aud}
                          style={{
                            flex: 1,
                            padding: "8px 0",
                            borderRadius: 20,
                            border: `1px solid ${
                              i === 0 ? "#8B5CF6" : L.borderStrong
                            }`,
                            background:
                              i === 0 ? "rgba(139,92,246,0.08)" : "none",
                            color: i === 0 ? "#7C3AED" : L.sub,
                            fontFamily: "'Outfit',sans-serif",
                            fontWeight: 600,
                            fontSize: 12,
                            cursor: "pointer",
                          }}
                        >
                          {aud}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>
              )}

              {/* Text story editor */}
              {storyType === "text" && (
                <div
                  style={{ flex: 1, display: "flex", flexDirection: "column" }}
                >
                  {/* Canvas */}
                  <div
                    style={{
                      flex: 1,
                      background: storyBgs[storyBg],
                      display: "flex",
                      flexDirection: "column",
                      alignItems: "center",
                      justifyContent: "center",
                      position: "relative",
                      padding: 24,
                    }}
                  >
                    {/* Top bar */}
                    <div
                      style={{
                        position: "absolute",
                        top: 0,
                        left: 0,
                        right: 0,
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "space-between",
                        padding: "14px 16px",
                      }}
                    >
                      <button
                        onClick={() => setStoryType(null)}
                        style={{
                          background: "rgba(0,0,0,0.3)",
                          border: "none",
                          borderRadius: 20,
                          padding: "6px 12px",
                          color: "white",
                          cursor: "pointer",
                          fontSize: 13,
                          fontWeight: 600,
                        }}
                      >
                        ← Back
                      </button>
                      <button
                        onClick={() => {
                          setShowStoryCreator(false)
                          setStoryType(null)
                          setStoryText("")
                        }}
                        style={{
                          background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                          border: "none",
                          borderRadius: 20,
                          padding: "6px 16px",
                          color: "white",
                          cursor: "pointer",
                          fontSize: 13,
                          fontWeight: 700,
                        }}
                      >
                        Share Story
                      </button>
                    </div>
                    {/* Text input on canvas */}
                    <textarea
                      value={storyText}
                      onChange={(e) => setStoryText(e.target.value)}
                      placeholder="Type something…"
                      style={{
                        background: "none",
                        border: "none",
                        outline: "none",
                        color: "white",
                        fontFamily: "'Outfit',sans-serif",
                        fontSize: 22,
                        fontWeight: 700,
                        textAlign: "center",
                        width: "100%",
                        resize: "none",
                        lineHeight: 1.4,
                        minHeight: 120,
                        caretColor: "white",
                      }}
                    />
                    {/* Emoji row */}
                    <div
                      style={{
                        position: "absolute",
                        bottom: 16,
                        left: 0,
                        right: 0,
                        display: "flex",
                        justifyContent: "center",
                        gap: 12,
                      }}
                    >
                      {["😍", "🔥", "✨", "💜", "🎉", "🌙", "👑"].map((e) => (
                        <button
                          key={e}
                          onClick={() => setStoryText((t) => t + e)}
                          style={{
                            background: "rgba(255,255,255,0.2)",
                            border: "none",
                            borderRadius: 20,
                            width: 36,
                            height: 36,
                            cursor: "pointer",
                            fontSize: 18,
                          }}
                        >
                          {e}
                        </button>
                      ))}
                    </div>
                  </div>
                  {/* Bg picker */}
                  <div
                    style={{
                      background: "#fff",
                      padding: "12px 20px",
                      display: "flex",
                      gap: 10,
                      alignItems: "center",
                      borderTop: `1px solid ${L.border}`,
                    }}
                  >
                    <span
                      style={{
                        fontSize: 12,
                        color: L.sub,
                        fontWeight: 600,
                        marginRight: 4,
                      }}
                    >
                      Background
                    </span>
                    {storyBgs.map((bg, i) => (
                      <button
                        key={i}
                        onClick={() => setStoryBg(i)}
                        style={{
                          width: 30,
                          height: 30,
                          borderRadius: 15,
                          background: bg,
                          border:
                            storyBg === i
                              ? "3px solid #8B5CF6"
                              : "3px solid transparent",
                          cursor: "pointer",
                          padding: 0,
                          outline: "none",
                        }}
                      />
                    ))}
                  </div>
                </div>
              )}

              {/* Photo / Video story */}
              {(storyType === "photo" || storyType === "video") && (
                <div
                  style={{
                    flex: 1,
                    background: "#111",
                    display: "flex",
                    flexDirection: "column",
                  }}
                >
                  {/* Top bar */}
                  <div
                    style={{
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "space-between",
                      padding: "14px 16px",
                    }}
                  >
                    <button
                      onClick={() => setStoryType(null)}
                      style={{
                        background: "rgba(255,255,255,0.15)",
                        border: "none",
                        borderRadius: 20,
                        padding: "6px 12px",
                        color: "white",
                        cursor: "pointer",
                        fontSize: 13,
                        fontWeight: 600,
                      }}
                    >
                      ← Back
                    </button>
                    <span
                      style={{
                        color: "white",
                        fontFamily: "'Outfit',sans-serif",
                        fontWeight: 700,
                        fontSize: 15,
                      }}
                    >
                      {storyType === "photo" ? "Photo Story" : "Video Story"}
                    </span>
                    <button
                      style={{
                        background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                        border: "none",
                        borderRadius: 20,
                        padding: "6px 16px",
                        color: "white",
                        cursor: "pointer",
                        fontSize: 13,
                        fontWeight: 700,
                      }}
                      onClick={() => {
                        setShowStoryCreator(false)
                        setStoryType(null)
                      }}
                    >
                      Share
                    </button>
                  </div>
                  {/* Viewfinder placeholder */}
                  <div
                    style={{
                      flex: 1,
                      display: "flex",
                      flexDirection: "column",
                      alignItems: "center",
                      justifyContent: "center",
                      gap: 16,
                    }}
                  >
                    <div
                      style={{
                        width: 80,
                        height: 80,
                        borderRadius: 40,
                        background: "rgba(255,255,255,0.1)",
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                        fontSize: 36,
                      }}
                    >
                      {storyType === "photo" ? "📷" : "🎬"}
                    </div>
                    <span
                      style={{ color: "rgba(255,255,255,0.5)", fontSize: 14 }}
                    >
                      Tap to{" "}
                      {storyType === "photo" ? "take a photo" : "record video"}
                    </span>
                    <button
                      style={{
                        padding: "10px 28px",
                        borderRadius: 24,
                        background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                        border: "none",
                        color: "white",
                        fontWeight: 700,
                        fontSize: 14,
                        cursor: "pointer",
                      }}
                    >
                      Open Camera
                    </button>
                    <div
                      style={{ display: "flex", alignItems: "center", gap: 8 }}
                    >
                      <div
                        style={{
                          width: 1,
                          height: 20,
                          background: "rgba(255,255,255,0.2)",
                        }}
                      />
                      <span
                        style={{ color: "rgba(255,255,255,0.4)", fontSize: 13 }}
                      >
                        or
                      </span>
                      <div
                        style={{
                          width: 1,
                          height: 20,
                          background: "rgba(255,255,255,0.2)",
                        }}
                      />
                    </div>
                    <button
                      style={{
                        padding: "10px 28px",
                        borderRadius: 24,
                        background: "rgba(255,255,255,0.12)",
                        border: "1px solid rgba(255,255,255,0.2)",
                        color: "white",
                        fontWeight: 600,
                        fontSize: 14,
                        cursor: "pointer",
                      }}
                    >
                      Choose from Gallery
                    </button>
                  </div>
                  {/* Flash + flip */}
                  <div
                    style={{
                      display: "flex",
                      justifyContent: "space-around",
                      padding: "16px 40px",
                      borderTop: "1px solid rgba(255,255,255,0.1)",
                    }}
                  >
                    {[
                      ["⚡", "Flash"],
                      ["🔄", "Flip"],
                      ["⏱️", "Timer"],
                      ["🎨", "Filter"],
                    ].map(([icon, lbl]) => (
                      <button
                        key={lbl as string}
                        style={{
                          background: "none",
                          border: "none",
                          cursor: "pointer",
                          display: "flex",
                          flexDirection: "column",
                          alignItems: "center",
                          gap: 4,
                        }}
                      >
                        <span style={{ fontSize: 22 }}>{icon}</span>
                        <span
                          style={{
                            fontSize: 10,
                            color: "rgba(255,255,255,0.5)",
                          }}
                        >
                          {lbl}
                        </span>
                      </button>
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}

          {/* Stories row */}
          <div
            style={{
              padding: "12px 20px 10px",
              display: "flex",
              gap: 12,
              overflowX: "auto",
              borderBottom: `1px solid ${L.border}`,
            }}
          >
            <div
              onClick={() => setShowStoryCreator(true)}
              style={{
                display: "flex",
                flexDirection: "column",
                alignItems: "center",
                gap: 4,
                flexShrink: 0,
                cursor: "pointer",
              }}
            >
              <div
                style={{
                  width: 52,
                  height: 52,
                  borderRadius: 26,
                  background: "rgba(139,92,246,0.08)",
                  border: "2px dashed rgba(139,92,246,0.35)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <span style={{ fontSize: 22, color: "#8B5CF6" }}>+</span>
              </div>
              <span style={{ fontSize: 10, color: L.sub }}>My story</span>
            </div>
            {INBOX_CHATS.slice(0, 4).map((c) => (
              <div
                key={c.id}
                style={{
                  display: "flex",
                  flexDirection: "column",
                  alignItems: "center",
                  gap: 4,
                  flexShrink: 0,
                }}
              >
                <div
                  style={{
                    padding: 2.5,
                    borderRadius: 28,
                    background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  }}
                >
                  <div
                    style={{
                      width: 47,
                      height: 47,
                      borderRadius: 24,
                      background: c.color,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      border: "2px solid white",
                      fontSize: 13,
                      fontWeight: 700,
                      color: "white",
                    }}
                  >
                    {c.initials}
                  </div>
                </div>
                <span
                  style={{
                    fontSize: 10,
                    color: L.sub,
                    maxWidth: 52,
                    textOverflow: "ellipsis",
                    overflow: "hidden",
                    whiteSpace: "nowrap",
                  }}
                >
                  {c.name.split(" ")[0]}
                </span>
              </div>
            ))}
          </div>

          {/* Pinned label */}
          {pinnedIds.size > 0 && (
            <div
              style={{
                padding: "8px 20px 4px",
                fontSize: 11,
                color: L.muted,
                fontWeight: 600,
                letterSpacing: "0.05em",
              }}
            >
              PINNED
            </div>
          )}

          {/* Chat list */}
          <div style={{ flex: 1, overflowY: "auto" }}>
            {[...filtered]
              .sort(
                (a, b) =>
                  (pinnedIds.has(b.id) ? 1 : 0) - (pinnedIds.has(a.id) ? 1 : 0),
              )
              .map((chat, idx, arr) => {
                const isPinned = pinnedIds.has(chat.id)
                const prevPinned = idx > 0 && pinnedIds.has(arr[idx - 1].id)
                const showDivider = !isPinned && prevPinned
                return (
                  <div key={chat.id}>
                    {showDivider && (
                      <div
                        style={{
                          padding: "8px 20px 4px",
                          fontSize: 11,
                          color: L.muted,
                          fontWeight: 600,
                          letterSpacing: "0.05em",
                        }}
                      >
                        ALL MESSAGES
                      </div>
                    )}
                    <div
                      onClick={() => setOpenChat(chat)}
                      onContextMenu={(e) => {
                        e.preventDefault()
                        setContextMenu(chat)
                      }}
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 14,
                        padding: "11px 20px",
                        cursor: "pointer",
                        position: "relative",
                      }}
                      onMouseEnter={(e) =>
                        ((e.currentTarget as HTMLElement).style.background =
                          L.bg2)
                      }
                      onMouseLeave={(e) =>
                        ((e.currentTarget as HTMLElement).style.background =
                          "transparent")
                      }
                    >
                      <div style={{ position: "relative", flexShrink: 0 }}>
                        <div
                          style={{
                            width: 50,
                            height: 50,
                            borderRadius: chat.isGroup ? 16 : 25,
                            background: chat.color,
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                            fontSize: 16,
                            fontWeight: 700,
                            color: "white",
                            opacity: mutedIds.has(chat.id) ? 0.45 : 1,
                          }}
                        >
                          {chat.isGroup ? (
                            <svg
                              width="22"
                              height="22"
                              viewBox="0 0 22 22"
                              fill="none"
                            >
                              <circle
                                cx="8"
                                cy="8"
                                r="3.5"
                                fill="white"
                                opacity="0.9"
                              />
                              <circle
                                cx="15"
                                cy="8"
                                r="3"
                                fill="white"
                                opacity="0.7"
                              />
                              <path
                                d="M1 19c0-3.5 3-5.5 7-5.5s7 2 7 5.5"
                                stroke="white"
                                strokeWidth="1.5"
                                strokeLinecap="round"
                                opacity="0.9"
                              />
                              <path
                                d="M15 12c2.5.5 5 2 5 5"
                                stroke="white"
                                strokeWidth="1.5"
                                strokeLinecap="round"
                                opacity="0.7"
                              />
                            </svg>
                          ) : (
                            chat.initials
                          )}
                        </div>
                        {chat.unread > 0 && !mutedIds.has(chat.id) && (
                          <div
                            style={{
                              position: "absolute",
                              bottom: 0,
                              right: 0,
                              width: 14,
                              height: 14,
                              borderRadius: 7,
                              background: "#EC4899",
                              border: "2px solid white",
                            }}
                          />
                        )}
                      </div>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div
                          style={{
                            display: "flex",
                            justifyContent: "space-between",
                            alignItems: "center",
                            marginBottom: 3,
                          }}
                        >
                          <div
                            style={{
                              display: "flex",
                              alignItems: "center",
                              gap: 5,
                            }}
                          >
                            <span
                              style={{
                                fontWeight: chat.unread ? 700 : 500,
                                fontSize: 14,
                                color: L.text,
                              }}
                            >
                              {chat.name}
                            </span>
                            {isPinned && (
                              <span style={{ fontSize: 10 }}>📌</span>
                            )}
                            {mutedIds.has(chat.id) && (
                              <span style={{ fontSize: 10 }}>🔕</span>
                            )}
                          </div>
                          <span style={{ fontSize: 11, color: L.muted }}>
                            {chat.time}
                          </span>
                        </div>
                        <span
                          style={{
                            fontSize: 13,
                            color:
                              chat.unread && !mutedIds.has(chat.id)
                                ? "#7C3AED"
                                : L.sub,
                            display: "block",
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                          }}
                        >
                          {chat.msg}
                        </span>
                      </div>
                      {chat.unread > 0 && !mutedIds.has(chat.id) && (
                        <div
                          style={{
                            width: 20,
                            height: 20,
                            borderRadius: 10,
                            background:
                              "linear-gradient(135deg,#8B5CF6,#EC4899)",
                            display: "flex",
                            alignItems: "center",
                            justifyContent: "center",
                            flexShrink: 0,
                          }}
                        >
                          <span
                            style={{
                              fontSize: 10,
                              fontWeight: 700,
                              color: "white",
                            }}
                          >
                            {chat.unread}
                          </span>
                        </div>
                      )}
                    </div>
                  </div>
                )
              })}

            {/* Archived section */}
            {archived.length > 0 && (
              <div>
                <button
                  onClick={() => setShowArchived((s) => !s)}
                  style={{
                    width: "100%",
                    display: "flex",
                    alignItems: "center",
                    gap: 12,
                    padding: "12px 20px",
                    background: "none",
                    border: "none",
                    borderTop: `1px solid ${L.border}`,
                    cursor: "pointer",
                    textAlign: "left",
                  }}
                >
                  <div
                    style={{
                      width: 44,
                      height: 44,
                      borderRadius: 22,
                      background: L.bg2,
                      border: `1px solid ${L.border}`,
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                    }}
                  >
                    <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                      <rect
                        x="2"
                        y="5"
                        width="14"
                        height="10"
                        rx="2"
                        stroke="#888"
                        strokeWidth="1.4"
                      />
                      <path d="M2 7h14" stroke="#888" strokeWidth="1.2" />
                      <rect
                        x="6"
                        y="3"
                        width="6"
                        height="2"
                        rx="1"
                        stroke="#888"
                        strokeWidth="1.2"
                      />
                    </svg>
                  </div>
                  <div style={{ flex: 1 }}>
                    <div
                      style={{ fontWeight: 600, fontSize: 14, color: L.text }}
                    >
                      Archived
                    </div>
                    <div style={{ fontSize: 12, color: L.sub }}>
                      {archived.length} chat{archived.length > 1 ? "s" : ""}
                    </div>
                  </div>
                  <svg
                    width="16"
                    height="16"
                    viewBox="0 0 16 16"
                    fill="none"
                    style={{
                      transform: showArchived ? "rotate(180deg)" : "none",
                      transition: "transform 0.2s",
                    }}
                  >
                    <path
                      d="M4 6l4 4 4-4"
                      stroke="#888"
                      strokeWidth="1.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                </button>
                {showArchived &&
                  archived.map((chat) => (
                    <div
                      key={chat.id}
                      onClick={() => setOpenChat(chat)}
                      onContextMenu={(e) => {
                        e.preventDefault()
                        setContextMenu(chat)
                      }}
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 14,
                        padding: "11px 20px",
                        cursor: "pointer",
                        background: L.bg2,
                      }}
                      onMouseEnter={(e) =>
                        ((e.currentTarget as HTMLElement).style.background =
                          L.bg3)
                      }
                      onMouseLeave={(e) =>
                        ((e.currentTarget as HTMLElement).style.background =
                          L.bg2)
                      }
                    >
                      <div
                        style={{
                          width: 50,
                          height: 50,
                          borderRadius: chat.isGroup ? 16 : 25,
                          background: chat.color,
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                          fontSize: 15,
                          fontWeight: 700,
                          color: "white",
                          opacity: 0.6,
                        }}
                      >
                        {chat.initials}
                      </div>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div
                          style={{
                            display: "flex",
                            justifyContent: "space-between",
                            marginBottom: 3,
                          }}
                        >
                          <span
                            style={{
                              fontWeight: 500,
                              fontSize: 14,
                              color: L.sub,
                            }}
                          >
                            {chat.name}
                          </span>
                          <span style={{ fontSize: 11, color: L.muted }}>
                            {chat.time}
                          </span>
                        </div>
                        <span
                          style={{
                            fontSize: 13,
                            color: L.muted,
                            display: "block",
                            overflow: "hidden",
                            textOverflow: "ellipsis",
                            whiteSpace: "nowrap",
                          }}
                        >
                          {chat.msg}
                        </span>
                      </div>
                      <span
                        style={{
                          fontSize: 10,
                          color: "#8B5CF6",
                          fontWeight: 600,
                        }}
                      >
                        🗃️
                      </span>
                    </div>
                  ))}
              </div>
            )}
          </div>

          {/* FAB: Create group */}
          <div
            style={{ position: "absolute", bottom: 12, right: 16, zIndex: 40 }}
          >
            <button
              onClick={() => setShowGroupModal(true)}
              style={{
                width: 52,
                height: 52,
                borderRadius: 26,
                background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                border: "none",
                cursor: "pointer",
                boxShadow: "0 4px 18px rgba(139,92,246,0.35)",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                <circle cx="7" cy="8" r="3" stroke="white" strokeWidth="1.6" />
                <circle cx="15" cy="8" r="3" stroke="white" strokeWidth="1.6" />
                <path
                  d="M1 18c0-3 2.7-5 6-5"
                  stroke="white"
                  strokeWidth="1.6"
                  strokeLinecap="round"
                />
                <path
                  d="M21 18c0-3-2.7-5-6-5"
                  stroke="white"
                  strokeWidth="1.6"
                  strokeLinecap="round"
                />
                <path
                  d="M11 13v6M8 16h6"
                  stroke="white"
                  strokeWidth="1.6"
                  strokeLinecap="round"
                />
              </svg>
            </button>
          </div>
        </>
      )}

      {/* Notifications tab */}
      {activeTab === "Notifications" && (
        <div style={{ flex: 1, overflowY: "auto", padding: "8px 0" }}>
          <div
            style={{
              padding: "6px 20px 10px",
              fontSize: 11,
              color: L.muted,
              fontWeight: 600,
              letterSpacing: "0.05em",
            }}
          >
            NEW FOLLOWERS
          </div>
          {[
            {
              name: "SoulSinger",
              handle: "@soul_singer",
              initials: "SS",
              color: "#EC4899",
              time: "5m",
            },
            {
              name: "FitWithAli",
              handle: "@fit_ali",
              initials: "FA",
              color: "#10B981",
              time: "22m",
            },
          ].map((u) => (
            <div
              key={u.handle}
              style={{
                display: "flex",
                alignItems: "center",
                gap: 12,
                padding: "10px 20px",
              }}
            >
              <div
                style={{
                  width: 44,
                  height: 44,
                  borderRadius: 22,
                  background: u.color,
                  flexShrink: 0,
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  fontSize: 13,
                  fontWeight: 700,
                  color: "white",
                }}
              >
                {u.initials}
              </div>
              <div style={{ flex: 1 }}>
                <span style={{ fontWeight: 700, fontSize: 13, color: L.text }}>
                  {u.name}
                </span>
                <span style={{ fontSize: 13, color: L.sub }}>
                  {" "}
                  started following you · {u.time}
                </span>
              </div>
              <button
                style={{
                  padding: "6px 14px",
                  borderRadius: 20,
                  background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  border: "none",
                  color: "white",
                  fontWeight: 700,
                  fontSize: 12,
                  cursor: "pointer",
                }}
              >
                Follow
              </button>
            </div>
          ))}
          <div
            style={{
              padding: "12px 20px 10px",
              fontSize: 11,
              color: L.muted,
              fontWeight: 600,
              letterSpacing: "0.05em",
              borderTop: `1px solid ${L.border}`,
              marginTop: 6,
            }}
          >
            SYSTEM
          </div>
          {[
            {
              icon: "⏱️",
              title: "Weekly screen time",
              msg: "You spent 4h 32m on Xani this week.",
              time: "1d",
            },
            {
              icon: "📢",
              title: "Xani Update",
              msg: "New filters & effects are now available in Create!",
              time: "2d",
            },
            {
              icon: "🚩",
              title: "Report update",
              msg: "We reviewed content you reported. Thank you.",
              time: "3d",
            },
          ].map((n) => (
            <div
              key={n.title}
              style={{
                display: "flex",
                alignItems: "flex-start",
                gap: 12,
                padding: "10px 20px",
              }}
            >
              <div
                style={{
                  width: 40,
                  height: 40,
                  borderRadius: 20,
                  background: "rgba(139,92,246,0.08)",
                  flexShrink: 0,
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  fontSize: 18,
                }}
              >
                {n.icon}
              </div>
              <div style={{ flex: 1 }}>
                <div
                  style={{
                    fontWeight: 600,
                    fontSize: 13,
                    color: L.text,
                    marginBottom: 2,
                  }}
                >
                  {n.title}
                </div>
                <div style={{ fontSize: 12, color: L.sub, lineHeight: 1.4 }}>
                  {n.msg}
                </div>
              </div>
              <span style={{ fontSize: 11, color: L.muted, flexShrink: 0 }}>
                {n.time}
              </span>
            </div>
          ))}
        </div>
      )}

      {/* Activity tab */}
      {activeTab === "Activity" && (
        <div style={{ flex: 1, overflowY: "auto", padding: "8px 0" }}>
          {ACTIVITY_ITEMS.map((item) => (
            <div
              key={item.id}
              style={{
                display: "flex",
                alignItems: "flex-start",
                gap: 12,
                padding: "11px 20px",
              }}
            >
              <div style={{ position: "relative", flexShrink: 0 }}>
                <div
                  style={{
                    width: 44,
                    height: 44,
                    borderRadius: 22,
                    background: item.color,
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    fontSize: 13,
                    fontWeight: 700,
                    color: "white",
                  }}
                >
                  {item.initials}
                </div>
                <div
                  style={{
                    position: "absolute",
                    bottom: -2,
                    right: -2,
                    width: 18,
                    height: 18,
                    borderRadius: 9,
                    background: "white",
                    border: `2px solid ${L.bg2}`,
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                  }}
                >
                  {activityIcon(item.type)}
                </div>
              </div>
              <div style={{ flex: 1 }}>
                <div style={{ fontSize: 13, color: L.text, lineHeight: 1.5 }}>
                  <span style={{ fontWeight: 700 }}>{item.user}</span>{" "}
                  <span style={{ color: L.sub }}>{item.msg}</span>
                </div>
                <div style={{ fontSize: 11, color: L.muted, marginTop: 2 }}>
                  {item.time}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

function ProfilePage() {
  const [activeFilter, setActiveFilter] =
    useState<"posts" | "private" | "saved" | "liked">("posts")
  const [showSearch, setShowSearch] = useState(false)
  const [searchQuery, setSearchQuery] = useState("")
  const [postSort, setPostSort] = useState<"latest" | "popular">("latest")
  const [status, setStatus] = useState("✨ Living the moment")
  const [editingStatus, setEditingStatus] = useState(false)
  const [draftStatus, setDraftStatus] = useState(status)

  const postImgs = [
    "https://images.unsplash.com/photo-1508700929628-666bc8bd84ea?w=200&h=200&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1536129808005-fae894214c73?w=200&h=200&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1542648870-438579cbd0ba?w=200&h=200&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1576967402682-19976eb930f2?w=200&h=200&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1583795484071-3c453e3a7c71?w=200&h=200&fit=crop&auto=format",
    "https://images.unsplash.com/photo-1618244965061-1d27b208d6e8?w=200&h=200&fit=crop&auto=format",
  ]
  const views = ["24.3K", "18.1K", "41.2K", "9.7K", "32.8K", "15.5K"]
  const sorted =
    postSort === "popular"
      ? [...postImgs.map((src, i) => ({ src, v: views[i] }))].sort(
          (a, b) => parseFloat(b.v) - parseFloat(a.v),
        )
      : postImgs.map((src, i) => ({ src, v: views[i] }))

  const P = {
    bg: "#FFFFFF",
    bg2: "#F7F7F7",
    bg3: "#F0F0F0",
    text: "#111111",
    sub: "#888888",
    muted: "#BBBBBB",
    border: "#EBEBEB",
    borderStrong: "#DBDBDB",
  }

  return (
    <div
      style={{
        flex: 1,
        overflowY: "auto",
        background: P.bg,
        position: "relative",
      }}
    >
      {/* Header */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "14px 20px 0",
        }}
      >
        <button
          style={{ background: "none", border: "none", cursor: "pointer" }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <rect x="2" y="5" width="18" height="2" rx="1" fill="#111" />
            <rect x="2" y="10" width="18" height="2" rx="1" fill="#111" />
            <rect x="2" y="15" width="18" height="2" rx="1" fill="#111" />
          </svg>
        </button>
        <span
          style={{
            fontFamily: "'Outfit',sans-serif",
            fontSize: 16,
            fontWeight: 700,
            color: P.text,
          }}
        >
          @you_xani
        </span>
        <div style={{ display: "flex", gap: 8 }}>
          <button
            onClick={() => {
              setShowSearch((s) => !s)
              if (showSearch) setSearchQuery("")
            }}
            style={{
              width: 34,
              height: 34,
              borderRadius: 17,
              background: showSearch ? "rgba(139,92,246,0.1)" : P.bg2,
              border: `1px solid ${P.border}`,
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
              <circle
                cx="6.5"
                cy="6.5"
                r="5"
                stroke={showSearch ? "#8B5CF6" : "#AAAAAA"}
                strokeWidth="1.4"
              />
              <path
                d="M11 11L15 15"
                stroke={showSearch ? "#8B5CF6" : "#AAAAAA"}
                strokeWidth="1.4"
                strokeLinecap="round"
              />
            </svg>
          </button>
          <button
            style={{ background: "none", border: "none", cursor: "pointer" }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <circle cx="7" cy="11" r="1.5" fill="#111" />
              <circle cx="11" cy="11" r="1.5" fill="#111" />
              <circle cx="15" cy="11" r="1.5" fill="#111" />
            </svg>
          </button>
        </div>
      </div>

      {/* Search bar */}
      {showSearch && (
        <div style={{ padding: "10px 20px 0" }}>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              gap: 10,
              background: P.bg2,
              borderRadius: 12,
              padding: "10px 14px",
              border: `1px solid ${P.borderStrong}`,
            }}
          >
            <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
              <circle
                cx="5.5"
                cy="5.5"
                r="4.5"
                stroke="#8B5CF6"
                strokeWidth="1.3"
              />
              <path
                d="M9 9L13 13"
                stroke="#8B5CF6"
                strokeWidth="1.3"
                strokeLinecap="round"
              />
            </svg>
            <input
              autoFocus
              placeholder="Search profile, posts, sounds…"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              style={{
                background: "none",
                border: "none",
                outline: "none",
                color: P.text,
                fontFamily: "'Outfit',sans-serif",
                fontSize: 14,
                flex: 1,
              }}
            />
            {searchQuery && (
              <button
                onClick={() => setSearchQuery("")}
                style={{
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  color: P.muted,
                  fontSize: 16,
                  lineHeight: 1,
                }}
              >
                ×
              </button>
            )}
          </div>
        </div>
      )}

      {/* Avatar + stats */}
      <div
        style={{
          padding: "18px 24px 0",
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          gap: 12,
        }}
      >
        <div style={{ position: "relative" }}>
          <div
            style={{
              padding: 3,
              borderRadius: 50,
              background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
            }}
          >
            <div
              style={{
                width: 84,
                height: 84,
                borderRadius: 42,
                background: "#F0EEFF",
                border: "3px solid white",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              <XaniMark size={44} />
            </div>
          </div>
          <div
            style={{
              position: "absolute",
              bottom: 4,
              right: 4,
              width: 14,
              height: 14,
              borderRadius: 7,
              background: "#10B981",
              border: "2.5px solid white",
            }}
          />
        </div>

        {/* Name + verified + status */}
        <div style={{ textAlign: "center" }}>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              gap: 6,
              marginBottom: 4,
            }}
          >
            <span
              style={{
                fontFamily: "'Outfit',sans-serif",
                fontSize: 20,
                fontWeight: 700,
                color: P.text,
              }}
            >
              Your Name
            </span>
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 3,
                background: "rgba(139,92,246,0.1)",
                border: "1px solid rgba(139,92,246,0.25)",
                borderRadius: 20,
                padding: "2px 8px",
              }}
            >
              <svg width="11" height="11" viewBox="0 0 11 11" fill="none">
                <circle cx="5.5" cy="5.5" r="5.5" fill="#8B5CF6" />
                <path
                  d="M3 5.5l1.8 1.8 3.2-3.6"
                  stroke="white"
                  strokeWidth="1.5"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
              <span style={{ fontSize: 10, fontWeight: 700, color: "#7C3AED" }}>
                Verified
              </span>
            </div>
          </div>
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              gap: 6,
              marginBottom: 6,
            }}
          >
            <span style={{ fontSize: 13, color: P.sub }}>@you_xani</span>
            <button
              style={{
                background: "rgba(139,92,246,0.08)",
                border: "none",
                borderRadius: 10,
                padding: "2px 8px",
                cursor: "pointer",
              }}
            >
              <span style={{ fontSize: 11, color: "#7C3AED", fontWeight: 600 }}>
                Copy
              </span>
            </button>
          </div>
          {editingStatus ? (
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 6,
                justifyContent: "center",
              }}
            >
              <input
                autoFocus
                value={draftStatus}
                onChange={(e) => setDraftStatus(e.target.value)}
                maxLength={40}
                style={{
                  background: P.bg2,
                  border: `1px solid ${P.borderStrong}`,
                  borderRadius: 20,
                  padding: "4px 10px",
                  color: P.text,
                  fontFamily: "'Outfit',sans-serif",
                  fontSize: 12,
                  outline: "none",
                  textAlign: "center",
                  width: 180,
                }}
              />
              <button
                onClick={() => {
                  setStatus(draftStatus)
                  setEditingStatus(false)
                }}
                style={{
                  background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  border: "none",
                  borderRadius: 10,
                  padding: "4px 10px",
                  color: "white",
                  fontSize: 11,
                  fontWeight: 700,
                  cursor: "pointer",
                }}
              >
                Save
              </button>
            </div>
          ) : (
            <button
              onClick={() => {
                setDraftStatus(status)
                setEditingStatus(true)
              }}
              style={{
                background: P.bg2,
                border: `1px dashed ${P.borderStrong}`,
                borderRadius: 20,
                padding: "4px 12px",
                cursor: "pointer",
              }}
            >
              <span style={{ fontSize: 12, color: P.sub }}>{status} ✏️</span>
            </button>
          )}
        </div>

        {/* Stats */}
        <div
          style={{
            display: "flex",
            gap: 0,
            width: "100%",
            marginTop: 2,
            borderTop: `1px solid ${P.border}`,
            borderBottom: `1px solid ${P.border}`,
          }}
        >
          {[
            ["247", "Following"],
            ["18.4K", "Followers"],
            ["1.2M", "Likes"],
          ].map(([n, l], i) => (
            <div
              key={l}
              style={{
                flex: 1,
                textAlign: "center",
                borderRight: i < 2 ? `1px solid ${P.border}` : "none",
                padding: "10px 0",
              }}
            >
              <div
                style={{
                  fontFamily: "'Outfit',sans-serif",
                  fontSize: 18,
                  fontWeight: 700,
                  color: P.text,
                }}
              >
                {n}
              </div>
              <div style={{ fontSize: 11, color: P.sub }}>{l}</div>
            </div>
          ))}
        </div>

        {/* Coins & Diamonds */}
        <div style={{ display: "flex", gap: 10, width: "100%" }}>
          {[
            ["🪙", "12,450", "Coins"],
            ["💎", "3,200", "Diamonds"],
          ].map(([icon, val, lbl]) => (
            <div
              key={lbl as string}
              style={{
                flex: 1,
                background: P.bg2,
                border: `1px solid ${P.border}`,
                borderRadius: 12,
                padding: "10px 0",
                textAlign: "center",
              }}
            >
              <div style={{ fontSize: 18 }}>{icon}</div>
              <div style={{ fontWeight: 700, fontSize: 14, color: P.text }}>
                {val}
              </div>
              <div style={{ fontSize: 10, color: P.sub }}>{lbl}</div>
            </div>
          ))}
        </div>

        {/* Bio */}
        <div
          style={{
            width: "100%",
            padding: "10px 14px",
            background: P.bg2,
            borderRadius: 12,
            border: `1px solid ${P.border}`,
          }}
        >
          <p
            style={{ margin: 0, fontSize: 13, color: P.sub, lineHeight: 1.55 }}
          >
            ✨ Creator · Dancer · Dreamer
            <br />📍 Los Angeles, CA
            <br />🔗 xani.app/you
          </p>
        </div>

        {/* Action buttons */}
        <div style={{ display: "flex", gap: 8, width: "100%" }}>
          <button
            style={{
              flex: 1,
              height: 38,
              borderRadius: 10,
              background: P.bg2,
              border: `1px solid ${P.borderStrong}`,
              color: P.text,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
              fontSize: 13,
              cursor: "pointer",
            }}
          >
            Edit Profile
          </button>
          <button
            style={{
              flex: 1,
              height: 38,
              borderRadius: 10,
              background: P.bg2,
              border: `1px solid ${P.borderStrong}`,
              color: P.text,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
              fontSize: 13,
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              gap: 5,
            }}
          >
            <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
              <circle cx="10" cy="2" r="2" stroke="#111" strokeWidth="1.3" />
              <circle cx="2" cy="7" r="2" stroke="#111" strokeWidth="1.3" />
              <circle cx="10" cy="12" r="2" stroke="#111" strokeWidth="1.3" />
              <path
                d="M4 6l4-3M4 8l4 3"
                stroke="#111"
                strokeWidth="1.3"
                strokeLinecap="round"
              />
            </svg>
            Share
          </button>
          <button
            style={{
              width: 38,
              height: 38,
              borderRadius: 10,
              background: P.bg2,
              border: `1px solid ${P.borderStrong}`,
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
              <rect
                x="1"
                y="1"
                width="5"
                height="5"
                rx="1"
                stroke="#111"
                strokeWidth="1.3"
              />
              <rect
                x="1"
                y="10"
                width="5"
                height="5"
                rx="1"
                stroke="#111"
                strokeWidth="1.3"
              />
              <rect
                x="10"
                y="1"
                width="5"
                height="5"
                rx="1"
                stroke="#111"
                strokeWidth="1.3"
              />
              <rect
                x="10"
                y="10"
                width="5"
                height="5"
                rx="1"
                stroke="#111"
                strokeWidth="1.3"
              />
              <rect x="2.5" y="2.5" width="2" height="2" fill="#111" />
              <rect x="2.5" y="11.5" width="2" height="2" fill="#111" />
              <rect x="11.5" y="2.5" width="2" height="2" fill="#111" />
            </svg>
          </button>
        </div>
      </div>

      {/* Filter tabs */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          borderBottom: `1px solid ${P.border}`,
          margin: "14px 0 0",
        }}
      >
        {(["posts", "private", "saved", "liked"] as const).map((f) => (
          <button
            key={f}
            onClick={() => setActiveFilter(f)}
            style={{
              flex: 1,
              height: 40,
              background: "none",
              border: "none",
              cursor: "pointer",
              borderBottom:
                activeFilter === f
                  ? "2px solid #8B5CF6"
                  : "2px solid transparent",
              color: activeFilter === f ? "#8B5CF6" : P.muted,
              fontSize: 12,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            {f === "posts" ? (
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                <rect
                  x="2"
                  y="2"
                  width="6"
                  height="6"
                  rx="1"
                  stroke="currentColor"
                  strokeWidth="1.4"
                />
                <rect
                  x="10"
                  y="2"
                  width="6"
                  height="6"
                  rx="1"
                  stroke="currentColor"
                  strokeWidth="1.4"
                />
                <rect
                  x="2"
                  y="10"
                  width="6"
                  height="6"
                  rx="1"
                  stroke="currentColor"
                  strokeWidth="1.4"
                />
                <rect
                  x="10"
                  y="10"
                  width="6"
                  height="6"
                  rx="1"
                  stroke="currentColor"
                  strokeWidth="1.4"
                />
              </svg>
            ) : f === "private" ? (
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                <rect
                  x="5"
                  y="8"
                  width="8"
                  height="8"
                  rx="2"
                  stroke="currentColor"
                  strokeWidth="1.4"
                />
                <path
                  d="M7 8V6a2 2 0 014 0v2"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinecap="round"
                />
              </svg>
            ) : f === "saved" ? (
              <svg width="16" height="18" viewBox="0 0 16 18" fill="none">
                <path
                  d="M2 2h12v14l-6-4-6 4V2z"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinejoin="round"
                />
              </svg>
            ) : (
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                <path
                  d="M9 15s-7-4.5-7-9A4 4 0 019 4.6 4 4 0 0116 6c0 4.5-7 9-7 9z"
                  stroke="currentColor"
                  strokeWidth="1.4"
                  strokeLinejoin="round"
                />
              </svg>
            )}
          </button>
        ))}
      </div>

      {/* Sort */}
      {activeFilter === "posts" && (
        <div
          style={{
            display: "flex",
            padding: "8px 16px",
            gap: 8,
            borderBottom: `1px solid ${P.border}`,
          }}
        >
          {(["latest", "popular"] as const).map((s) => (
            <button
              key={s}
              onClick={() => setPostSort(s)}
              style={{
                padding: "4px 14px",
                borderRadius: 20,
                border: `1px solid ${
                  postSort === s ? "#8B5CF6" : P.borderStrong
                }`,
                background: postSort === s ? "rgba(139,92,246,0.08)" : "none",
                color: postSort === s ? "#7C3AED" : P.sub,
                fontSize: 12,
                fontWeight: 600,
                cursor: "pointer",
                fontFamily: "'Outfit',sans-serif",
              }}
            >
              {s === "latest" ? "Latest" : "Popular"}
            </button>
          ))}
        </div>
      )}

      {/* Grid */}
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "1fr 1fr 1fr",
          gap: 2,
          padding: "2px 0 20px",
        }}
      >
        {sorted.map((item, i) => (
          <div
            key={i}
            style={{
              position: "relative",
              aspectRatio: "9/14",
              overflow: "hidden",
              background: P.bg3,
              cursor: "pointer",
            }}
          >
            <img
              src={item.src}
              alt=""
              style={{ width: "100%", height: "100%", objectFit: "cover" }}
            />
            <div
              style={{
                position: "absolute",
                bottom: 4,
                left: 4,
                display: "flex",
                alignItems: "center",
                gap: 3,
              }}
            >
              <svg width="10" height="10" viewBox="0 0 10 10" fill="white">
                <polygon points="2,1 9,5 2,9" />
              </svg>
              <span
                style={{
                  fontSize: 10,
                  fontWeight: 600,
                  color: "white",
                  textShadow: "0 1px 3px rgba(0,0,0,0.8)",
                }}
              >
                {item.v}
              </span>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}

// ─── Main Home Screen ─────────────────────────────────────────────────────────

function HomeScreen() {
  const [activeTab, setActiveTab] = useState<"foryou" | "following" | "live">(
    "foryou",
  )
  const [activeNav, setActiveNav] =
    useState<"home" | "games" | "create" | "inbox" | "profile">("home")
  const [postIndex, setPostIndex] = useState(0)
  const [liked, setLiked] = useState<Set<number>>(new Set())
  const [saved, setSaved] = useState<Set<number>>(new Set())
  const [followed, setFollowed] = useState<Set<string>>(
    new Set(["@maya_creates", "@leo_street"]),
  )
  const [muted, setMuted] = useState(false)
  const [showCreate, setShowCreate] = useState(false)
  const [heartKey, setHeartKey] = useState(0)
  const touchY = useRef(0)

  const feedPosts =
    activeTab === "following"
      ? FEED_POSTS.filter((p) => followed.has(p.creator.handle))
      : FEED_POSTS
  const safeIdx = Math.min(postIndex, Math.max(0, feedPosts.length - 1))
  const post = feedPosts[safeIdx] ?? FEED_POSTS[0]

  function nextPost() {
    setPostIndex((i) => Math.min(i + 1, feedPosts.length - 1))
  }
  function prevPost() {
    setPostIndex((i) => Math.max(i - 1, 0))
  }

  function toggleLike() {
    setLiked((s) => {
      const n = new Set(s)
      if (!n.has(post.id)) {
        setHeartKey((k) => k + 1)
      }
      n.has(post.id) ? n.delete(post.id) : n.add(post.id)
      return n
    })
  }

  const isLiked = liked.has(post.id)
  const isSaved = saved.has(post.id)
  const isFollowed = followed.has(post.creator.handle)

  // Bottom nav + content area layout
  const bottomNav = (
    <div
      style={{
        height: 76,
        background: "rgba(7,7,15,0.96)",
        borderTop: "1px solid rgba(255,255,255,0.07)",
        display: "flex",
        alignItems: "center",
        justifyContent: "space-around",
        padding: "0 6px 8px",
        backdropFilter: "blur(16px)",
        flexShrink: 0,
      }}
    >
      <NavItem
        active={activeNav === "home"}
        onClick={() => setActiveNav("home")}
        label="Home"
        icon={
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none">
            <path
              d="M3 12L12 4L21 12V21H15V16H9V21H3V12Z"
              stroke={activeNav === "home" ? "white" : "rgba(255,255,255,0.4)"}
              strokeWidth={activeNav === "home" ? 2 : 1.5}
              strokeLinejoin="round"
              fill={activeNav === "home" ? "white" : "none"}
            />
          </svg>
        }
      />
      <NavItem
        active={activeNav === "games"}
        onClick={() => setActiveNav("games")}
        label="Games"
        icon={
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none">
            <rect
              x="2"
              y="7"
              width="20"
              height="12"
              rx="4"
              stroke={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
              strokeWidth="1.5"
            />
            <path
              d="M9 11v4M7 13h4"
              stroke={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
              strokeWidth="1.5"
              strokeLinecap="round"
            />
            <circle
              cx="15"
              cy="13"
              r="1.2"
              fill={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
            />
            <circle
              cx="17.5"
              cy="11"
              r="1"
              fill={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
            />
          </svg>
        }
      />
      {/* Create */}
      <button
        onClick={() => setShowCreate(true)}
        style={{
          background: "none",
          border: "none",
          cursor: "pointer",
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          gap: 3,
          padding: "4px 0",
        }}
      >
        <div style={{ position: "relative", width: 50, height: 34 }}>
          <div
            style={{
              position: "absolute",
              inset: 0,
              left: 0,
              right: 5,
              borderRadius: 10,
              background: "#8B5CF6",
            }}
          />
          <div
            style={{
              position: "absolute",
              inset: 0,
              left: 5,
              right: 0,
              borderRadius: 10,
              background: "#EC4899",
            }}
          />
          <div
            style={{
              position: "absolute",
              inset: 0,
              left: 3,
              right: 3,
              borderRadius: 8,
              background: "white",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <span
              style={{
                fontSize: 20,
                fontWeight: 300,
                color: "#111",
                lineHeight: 1,
              }}
            >
              +
            </span>
          </div>
        </div>
        <span
          style={{
            fontSize: 10,
            color: "rgba(255,255,255,0.4)",
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 500,
          }}
        >
          Create
        </span>
      </button>
      <NavItem
        active={activeNav === "inbox"}
        onClick={() => setActiveNav("inbox")}
        label="Inbox"
        badge={4}
        icon={
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none">
            <path
              d="M4 4h16v12H4z"
              stroke={activeNav === "inbox" ? "white" : "rgba(255,255,255,0.4)"}
              strokeWidth="1.5"
              strokeLinejoin="round"
            />
            <path
              d="M4 4l8 8 8-8"
              stroke={activeNav === "inbox" ? "white" : "rgba(255,255,255,0.4)"}
              strokeWidth="1.5"
            />
          </svg>
        }
      />
      <NavItem
        active={activeNav === "profile"}
        onClick={() => setActiveNav("profile")}
        label="Profile"
        icon={
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none">
            <circle
              cx="12"
              cy="8"
              r="4"
              stroke={
                activeNav === "profile" ? "white" : "rgba(255,255,255,0.4)"
              }
              strokeWidth="1.5"
            />
            <path
              d="M4 20C4 16.7 7.6 14 12 14s8 2.7 8 6"
              stroke={
                activeNav === "profile" ? "white" : "rgba(255,255,255,0.4)"
              }
              strokeWidth="1.5"
              strokeLinecap="round"
            />
          </svg>
        }
      />
    </div>
  )

  // Non-feed pages
  if (activeNav !== "home") {
    return (
      <div
        style={{
          position: "absolute",
          inset: 0,
          display: "flex",
          flexDirection: "column",
        }}
      >
        {activeNav === "games" && <GamesPage />}
        {activeNav === "inbox" && <InboxPage />}
        {activeNav === "profile" && <ProfilePage />}
        {bottomNav}
      </div>
    )
  }

  // Home feed
  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#000",
        overflow: "hidden",
      }}
    >
      {/* Full-screen video bg */}
      <div
        style={{ position: "absolute", inset: 0 }}
        onTouchStart={(e) => {
          touchY.current = e.touches[0].clientY
        }}
        onTouchEnd={(e) => {
          const d = touchY.current - e.changedTouches[0].clientY
          if (d > 60) nextPost()
          else if (d < -60) prevPost()
        }}
      >
        <img
          key={post.id}
          src={post.img}
          alt=""
          style={{
            width: "100%",
            height: "100%",
            objectFit: "cover",
            transition: "opacity 0.3s ease",
          }}
        />
        {/* Gradients */}
        <div
          style={{
            position: "absolute",
            top: 0,
            inset: "0 0 auto",
            height: 180,
            background:
              "linear-gradient(180deg,rgba(0,0,0,0.72) 0%,transparent 100%)",
          }}
        />
        <div
          style={{
            position: "absolute",
            bottom: 0,
            inset: "auto 0 0",
            height: 340,
            background:
              "linear-gradient(0deg,rgba(0,0,0,0.88) 0%,rgba(0,0,0,0.4) 55%,transparent 100%)",
          }}
        />
      </div>

      {/* Top bar */}
      <div
        style={{
          position: "absolute",
          top: 44,
          left: 0,
          right: 0,
          zIndex: 20,
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          padding: "6px 0 8px",
        }}
      >
        <button
          style={{
            position: "absolute",
            left: 14,
            background: "none",
            border: "none",
            cursor: "pointer",
          }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <circle cx="9.5" cy="9.5" r="7" stroke="white" strokeWidth="1.8" />
            <path
              d="M15 15L20 20"
              stroke="white"
              strokeWidth="1.8"
              strokeLinecap="round"
            />
          </svg>
        </button>
        {(["following", "foryou", "live"] as const).map((tab) => (
          <button
            key={tab}
            onClick={() => {
              setActiveTab(tab)
              setPostIndex(0)
            }}
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              position: "relative",
              padding: "6px 14px",
              fontFamily: "'Outfit',sans-serif",
              fontWeight: activeTab === tab ? 700 : 500,
              fontSize: activeTab === tab ? 16 : 14,
              color: activeTab === tab ? "white" : "rgba(255,255,255,0.5)",
              transition: "all 0.2s",
              display: "flex",
              alignItems: "center",
              gap: 5,
            }}
          >
            {tab === "live" && (
              <div
                style={{
                  width: 6,
                  height: 6,
                  borderRadius: 3,
                  background: "#EC4899",
                }}
              />
            )}
            {tab === "foryou"
              ? "For You"
              : tab === "following"
                ? "Following"
                : "Live"}
            {activeTab === tab && (
              <div
                style={{
                  position: "absolute",
                  bottom: -1,
                  left: "50%",
                  transform: "translateX(-50%)",
                  width: 22,
                  height: 2.5,
                  borderRadius: 2,
                  background: "white",
                }}
              />
            )}
          </button>
        ))}
        <button
          style={{
            position: "absolute",
            right: 14,
            background: "none",
            border: "none",
            cursor: "pointer",
          }}
        >
          <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
            <path
              d="M11 3C7.5 3 4.5 5.7 4.5 9v4.5L2.5 16h17l-2-2.5V9C17.5 5.7 14.5 3 11 3z"
              stroke="white"
              strokeWidth="1.8"
              strokeLinejoin="round"
            />
            <path d="M9 17.5a2 2 0 004 0" stroke="white" strokeWidth="1.8" />
          </svg>
        </button>
      </div>

      {/* LIVE tab: grid */}
      {activeTab === "live" && (
        <div
          style={{
            position: "absolute",
            top: 104,
            bottom: 76,
            left: 0,
            right: 0,
            overflowY: "auto",
            display: "grid",
            gridTemplateColumns: "1fr 1fr",
            gap: 3,
            padding: "8px 3px",
          }}
        >
          {LIVE_STREAMS.map((s) => (
            <div
              key={s.id}
              style={{
                position: "relative",
                borderRadius: 10,
                overflow: "hidden",
                aspectRatio: "9/14",
                cursor: "pointer",
              }}
            >
              <img
                src={s.img}
                alt={s.name}
                style={{ width: "100%", height: "100%", objectFit: "cover" }}
              />
              <div
                style={{
                  position: "absolute",
                  inset: 0,
                  background:
                    "linear-gradient(0deg,rgba(0,0,0,0.75) 0%,transparent 55%)",
                }}
              />
              <div
                style={{
                  position: "absolute",
                  top: 8,
                  left: 8,
                  background: "#EC4899",
                  borderRadius: 5,
                  padding: "2px 7px",
                  fontSize: 10,
                  fontWeight: 700,
                  color: "white",
                }}
              >
                LIVE
              </div>
              <div
                style={{
                  position: "absolute",
                  top: 8,
                  right: 8,
                  background: "rgba(0,0,0,0.55)",
                  borderRadius: 10,
                  padding: "2px 7px",
                  fontSize: 10,
                  color: "white",
                }}
              >
                👁 {s.viewers}
              </div>
              <div
                style={{ position: "absolute", bottom: 8, left: 8, right: 8 }}
              >
                <div style={{ fontSize: 13, fontWeight: 700, color: "white" }}>
                  {s.name}
                </div>
                <div
                  style={{
                    fontSize: 11,
                    color: "rgba(255,255,255,0.65)",
                    marginTop: 1,
                  }}
                >
                  {s.category}
                </div>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Feed content */}
      {activeTab !== "live" && (
        <>
          {/* Empty following state */}
          {activeTab === "following" && feedPosts.length === 0 && (
            <div
              style={{
                position: "absolute",
                inset: 0,
                display: "flex",
                flexDirection: "column",
                alignItems: "center",
                justifyContent: "center",
                gap: 12,
              }}
            >
              <svg width="56" height="56" viewBox="0 0 56 56" fill="none">
                <circle
                  cx="28"
                  cy="20"
                  r="12"
                  stroke="rgba(255,255,255,0.3)"
                  strokeWidth="2"
                />
                <path
                  d="M8 48C8 38 17 32 28 32s20 6 20 16"
                  stroke="rgba(255,255,255,0.3)"
                  strokeWidth="2"
                  strokeLinecap="round"
                />
              </svg>
              <p
                style={{
                  color: "rgba(255,255,255,0.5)",
                  fontSize: 15,
                  textAlign: "center",
                  maxWidth: 220,
                }}
              >
                Follow creators to see their videos
              </p>
            </div>
          )}

          {/* Mute */}
          <button
            onClick={() => setMuted((m) => !m)}
            style={{
              position: "absolute",
              top: 108,
              right: 14,
              zIndex: 20,
              width: 34,
              height: 34,
              borderRadius: 17,
              background: "rgba(0,0,0,0.45)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            {muted ? (
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                <path
                  d="M8 2.5L4 6H1v4h3l4 3.5V2.5z"
                  stroke="white"
                  strokeWidth="1.4"
                  strokeLinejoin="round"
                />
                <line
                  x1="12"
                  y1="5"
                  x2="15"
                  y2="11"
                  stroke="white"
                  strokeWidth="1.4"
                  strokeLinecap="round"
                />
                <line
                  x1="15"
                  y1="5"
                  x2="12"
                  y2="11"
                  stroke="white"
                  strokeWidth="1.4"
                  strokeLinecap="round"
                />
              </svg>
            ) : (
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                <path
                  d="M8 2.5L4 6H1v4h3l4 3.5V2.5z"
                  stroke="white"
                  strokeWidth="1.4"
                  strokeLinejoin="round"
                />
                <path
                  d="M11 5.5C12 6.5 12.5 7.2 12.5 8s-.5 1.5-1.5 2.5M13 3.5C15 5.5 15.5 6.7 15.5 8S15 10.5 13 12.5"
                  stroke="white"
                  strokeWidth="1.4"
                  strokeLinecap="round"
                />
              </svg>
            )}
          </button>

          {/* Right action bar */}
          {feedPosts.length > 0 && (
            <div
              style={{
                position: "absolute",
                right: 10,
                bottom: 100,
                zIndex: 20,
                display: "flex",
                flexDirection: "column",
                alignItems: "center",
                gap: 20,
              }}
            >
              {/* Creator avatar + follow */}
              <div style={{ position: "relative", marginBottom: 4 }}>
                <div
                  style={{
                    width: 48,
                    height: 48,
                    borderRadius: 24,
                    background: post.creator.color,
                    border: "2px solid white",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    fontSize: 15,
                    fontWeight: 700,
                    color: "white",
                  }}
                >
                  {post.creator.initials}
                </div>
                <button
                  onClick={() =>
                    setFollowed((s) => {
                      const n = new Set(s)
                      n.has(post.creator.handle)
                        ? n.delete(post.creator.handle)
                        : n.add(post.creator.handle)
                      return n
                    })
                  }
                  style={{
                    position: "absolute",
                    bottom: -8,
                    left: "50%",
                    transform: "translateX(-50%)",
                    width: 20,
                    height: 20,
                    borderRadius: 10,
                    background: isFollowed ? "#8B5CF6" : "#EC4899",
                    border: "2px solid #000",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    cursor: "pointer",
                    fontSize: 12,
                    color: "white",
                    fontWeight: 700,
                  }}
                >
                  {isFollowed ? "✓" : "+"}
                </button>
              </div>

              {/* Like */}
              <ActionBtn
                label={post.likes}
                active={isLiked}
                activeColor="#EC4899"
                onClick={toggleLike}
                icon={
                  <svg
                    key={heartKey}
                    width="32"
                    height="32"
                    viewBox="0 0 32 32"
                    fill="none"
                    className={isLiked ? "heart-pop" : ""}
                  >
                    <path
                      d="M16 27S5 20 5 12.5C5 9.4 7.5 7 10.5 7c1.8 0 3.5.9 4.6 2.3a2 2 0 002.8 0C18.5 8 20.2 7 22 7c3 0 5.5 2.4 5.5 5.5C27.5 20 16 27 16 27z"
                      fill={isLiked ? "#EC4899" : "none"}
                      stroke={isLiked ? "#EC4899" : "white"}
                      strokeWidth="1.8"
                    />
                  </svg>
                }
              />

              {/* Comment */}
              <ActionBtn
                label={post.comments}
                icon={
                  <svg width="30" height="30" viewBox="0 0 30 30" fill="none">
                    <path
                      d="M4 4h22v18H17l-4 4-4-4H4V4z"
                      stroke="white"
                      strokeWidth="1.8"
                      strokeLinejoin="round"
                    />
                  </svg>
                }
              />

              {/* Bookmark */}
              <ActionBtn
                label={post.saves}
                active={isSaved}
                activeColor="#FBBF24"
                onClick={() =>
                  setSaved((s) => {
                    const n = new Set(s)
                    n.has(post.id) ? n.delete(post.id) : n.add(post.id)
                    return n
                  })
                }
                icon={
                  <svg width="26" height="30" viewBox="0 0 26 30" fill="none">
                    <path
                      d="M3 3h20v24l-10-7L3 27V3z"
                      fill={isSaved ? "#FBBF24" : "none"}
                      stroke={isSaved ? "#FBBF24" : "white"}
                      strokeWidth="1.8"
                      strokeLinejoin="round"
                    />
                  </svg>
                }
              />

              {/* Share */}
              <ActionBtn
                label={post.shares}
                icon={
                  <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
                    <circle
                      cx="20"
                      cy="5"
                      r="3"
                      stroke="white"
                      strokeWidth="1.8"
                    />
                    <circle
                      cx="6"
                      cy="14"
                      r="3"
                      stroke="white"
                      strokeWidth="1.8"
                    />
                    <circle
                      cx="20"
                      cy="23"
                      r="3"
                      stroke="white"
                      strokeWidth="1.8"
                    />
                    <path
                      d="M9 12.5l8-6M9 15.5l8 6"
                      stroke="white"
                      strokeWidth="1.8"
                      strokeLinecap="round"
                    />
                  </svg>
                }
              />

              {/* Music disc */}
              <div
                style={{
                  width: 46,
                  height: 46,
                  borderRadius: 23,
                  background: "linear-gradient(135deg,#1a1a2e,#7C3AED)",
                  border: "3px solid rgba(255,255,255,0.12)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
                className={muted ? "" : "disc-spin"}
              >
                <div
                  style={{
                    width: 14,
                    height: 14,
                    borderRadius: 7,
                    background: "#0D0D1A",
                    border: "2px solid rgba(255,255,255,0.25)",
                  }}
                />
              </div>
            </div>
          )}

          {/* Bottom post info */}
          {feedPosts.length > 0 && (
            <div
              style={{
                position: "absolute",
                bottom: 86,
                left: 0,
                right: 68,
                zIndex: 20,
                padding: "0 14px",
              }}
            >
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 6,
                  marginBottom: 5,
                }}
              >
                <span
                  style={{
                    fontSize: 15,
                    fontWeight: 700,
                    color: "white",
                    textShadow: "0 1px 4px rgba(0,0,0,0.5)",
                  }}
                >
                  {post.creator.handle}
                </span>
                {post.creator.verified && (
                  <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                    <circle cx="7" cy="7" r="7" fill="#8B5CF6" />
                    <path
                      d="M4 7l2 2 4-4"
                      stroke="white"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                  </svg>
                )}
              </div>
              <p
                style={{
                  fontSize: 13,
                  color: "rgba(255,255,255,0.88)",
                  lineHeight: 1.45,
                  margin: "0 0 10px",
                  fontWeight: 300,
                }}
              >
                {post.description.length > 90
                  ? post.description.slice(0, 90) + "…"
                  : post.description}
              </p>
              {/* Sound ticker */}
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 8,
                  overflow: "hidden",
                }}
              >
                <svg
                  width="14"
                  height="14"
                  viewBox="0 0 14 14"
                  fill="none"
                  style={{ flexShrink: 0 }}
                >
                  <circle
                    cx="7"
                    cy="7"
                    r="5"
                    stroke="white"
                    strokeWidth="1.2"
                    opacity="0.7"
                  />
                  <circle cx="7" cy="7" r="2" fill="white" opacity="0.7" />
                </svg>
                <div style={{ overflow: "hidden", flex: 1 }}>
                  <span
                    className="ticker-scroll"
                    style={{
                      display: "inline-block",
                      whiteSpace: "nowrap",
                      fontSize: 12,
                      color: "rgba(255,255,255,0.75)",
                      fontWeight: 500,
                    }}
                  >
                    {post.sound}&nbsp;&nbsp;&nbsp;♪&nbsp;&nbsp;&nbsp;
                    {post.sound}&nbsp;&nbsp;&nbsp;♪&nbsp;&nbsp;&nbsp;
                  </span>
                </div>
              </div>
            </div>
          )}

          {/* Scroll indicator dots */}
          {feedPosts.length > 1 && (
            <div
              style={{
                position: "absolute",
                right: 6,
                top: "50%",
                transform: "translateY(-50%)",
                zIndex: 20,
                display: "flex",
                flexDirection: "column",
                gap: 4,
              }}
            >
              {feedPosts.map((_, i) => (
                <div
                  key={i}
                  style={{
                    width: 3,
                    height: i === safeIdx ? 16 : 4,
                    borderRadius: 2,
                    background:
                      i === safeIdx ? "white" : "rgba(255,255,255,0.3)",
                    transition: "all 0.3s",
                  }}
                />
              ))}
            </div>
          )}
        </>
      )}

      {/* Bottom nav */}
      <div
        style={{
          position: "absolute",
          bottom: 0,
          left: 0,
          right: 0,
          zIndex: 30,
        }}
      >
        {bottomNav}
      </div>

      {/* Create bottom sheet */}
      {showCreate && (
        <div style={{ position: "absolute", inset: 0, zIndex: 50 }}>
          <div
            onClick={() => setShowCreate(false)}
            style={{
              position: "absolute",
              inset: 0,
              background: "rgba(0,0,0,0.65)",
            }}
          />
          <div
            style={{
              position: "absolute",
              bottom: 0,
              left: 0,
              right: 0,
              background: "#111124",
              borderRadius: "24px 24px 0 0",
              padding: "16px 20px 52px",
              animation: "slideUpSheet 0.3s cubic-bezier(0.22,1,0.36,1)",
            }}
          >
            <div
              style={{
                width: 36,
                height: 4,
                borderRadius: 2,
                background: "rgba(255,255,255,0.12)",
                margin: "0 auto 18px",
              }}
            />
            <div
              style={{
                fontSize: 17,
                fontWeight: 700,
                color: "#F0EEFF",
                marginBottom: 16,
              }}
            >
              Create
            </div>
            {[
              { icon: "📷", label: "Photo", sub: "Capture a moment" },
              { icon: "✍️", label: "Text post", sub: "Share your thoughts" },
              { icon: "⚡", label: "15s video", sub: "Quick clip" },
              { icon: "🎬", label: "60s video", sub: "Short form" },
              { icon: "🎥", label: "10 min video", sub: "Long form" },
            ].map((item) => (
              <button
                key={item.label}
                style={{
                  width: "100%",
                  display: "flex",
                  alignItems: "center",
                  gap: 14,
                  padding: "13px 12px",
                  borderRadius: 14,
                  background: "none",
                  border: "none",
                  cursor: "pointer",
                  textAlign: "left",
                  marginBottom: 2,
                }}
                onMouseEnter={(e) =>
                  ((e.currentTarget as HTMLElement).style.background =
                    "rgba(255,255,255,0.05)")
                }
                onMouseLeave={(e) =>
                  ((e.currentTarget as HTMLElement).style.background = "none")
                }
              >
                <span style={{ fontSize: 26, lineHeight: 1 }}>{item.icon}</span>
                <div>
                  <div
                    style={{
                      color: "#F0EEFF",
                      fontWeight: 600,
                      fontSize: 15,
                      fontFamily: "'Outfit',sans-serif",
                    }}
                  >
                    {item.label}
                  </div>
                  <div
                    style={{
                      color: "#7C7CA8",
                      fontSize: 12,
                      fontFamily: "'Outfit',sans-serif",
                    }}
                  >
                    {item.sub}
                  </div>
                </div>
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

// ─── App Shell ───────────────────────────────────────────────────────────────

export default function App() {
  const [screen, setScreen] = useState<Screen>("splash")

  return (
    <div
      style={{
        width: "100vw",
        height: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        background: "#02020A",
      }}
    >
      {/* Mobile viewport */}
      <div
        style={{
          position: "relative",
          overflow: "hidden",
          width: "min(390px, 100vw)",
          height: "min(844px, 100vh)",
          background: "#07070F",
          borderRadius: "clamp(0px, calc((100vw - 390px) * 99), 40px)",
          boxShadow:
            "0 0 0 1px rgba(139,92,246,0.1), 0 40px 100px rgba(0,0,0,0.85)",
        }}
      >
        {screen === "splash" && (
          <SplashScreen onDone={() => setScreen("onboarding")} />
        )}
        {screen === "onboarding" && (
          <OnboardingScreen onDone={() => setScreen("auth-choice")} />
        )}
        {screen === "auth-choice" && (
          <AuthChoiceScreen
            onSignup={() => setScreen("signup")}
            onLogin={() => setScreen("login")}
          />
        )}
        {screen === "signup" && (
          <SignupScreen
            onBack={() => setScreen("auth-choice")}
            onVerify={() => setScreen("verify-otp")}
          />
        )}
        {screen === "login" && (
          <LoginScreen
            onBack={() => setScreen("auth-choice")}
            onSuccess={() => setScreen("verify-otp")}
          />
        )}
        {screen === "verify-otp" && (
          <OtpScreen onDone={() => setScreen("home")} />
        )}
        {screen === "home" && <HomeScreen />}

        {/* Status bar */}
        {screen !== "splash" && (
          <div
            style={{
              position: "absolute",
              top: 0,
              left: 0,
              right: 0,
              height: 44,
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              padding: "0 24px",
              pointerEvents: "none",
              zIndex: 100,
            }}
          >
            <span
              style={{
                fontSize: 12,
                fontWeight: 700,
                color: "rgba(240,238,255,0.6)",
              }}
            >
              9:41
            </span>
            <div
              style={{
                display: "flex",
                alignItems: "center",
                gap: 5,
                opacity: 0.6,
              }}
            >
              <svg width="17" height="11" viewBox="0 0 17 11" fill="none">
                <rect x="0" y="5" width="3" height="6" rx="1" fill="#F0EEFF" />
                <rect x="5" y="3" width="3" height="8" rx="1" fill="#F0EEFF" />
                <rect
                  x="10"
                  y="1"
                  width="3"
                  height="10"
                  rx="1"
                  fill="#F0EEFF"
                />
                <rect
                  x="15"
                  y="0"
                  width="2"
                  height="11"
                  rx="1"
                  fill="#F0EEFF"
                  opacity="0.3"
                />
              </svg>
              <svg width="16" height="12" viewBox="0 0 16 12" fill="none">
                <path
                  d="M8 3.5C9.8 3.5 11.4 4.2 12.5 5.3L14 3.9C12.5 2.4 10.4 1.5 8 1.5C5.6 1.5 3.5 2.4 2 3.9L3.5 5.3C4.6 4.2 6.2 3.5 8 3.5Z"
                  fill="#F0EEFF"
                />
                <path
                  d="M8 6.5C9 6.5 9.9 6.9 10.5 7.5L12 6.1C11 5.2 9.6 4.5 8 4.5C6.4 4.5 5 5.2 4 6.1L5.5 7.5C6.1 6.9 7 6.5 8 6.5Z"
                  fill="#F0EEFF"
                />
                <circle cx="8" cy="10" r="1.5" fill="#F0EEFF" />
              </svg>
              <svg width="26" height="13" viewBox="0 0 26 13" fill="none">
                <rect
                  x="0.5"
                  y="0.5"
                  width="22"
                  height="12"
                  rx="3.5"
                  stroke="#F0EEFF"
                  strokeOpacity="0.3"
                />
                <rect x="2" y="2" width="17" height="9" rx="2" fill="#F0EEFF" />
                <path d="M24 4.5v4a2 2 0 000-4z" fill="#F0EEFF" opacity="0.4" />
              </svg>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
