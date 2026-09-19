import { useState, useEffect, useRef, useCallback, createContext, useContext } from "react"

type Screen = "splash" | "onboarding" | "auth-choice" | "signup" | "login" | "verify-otp" | "home"
type ThemeMode = "light" | "dark"

// ─── Theme Context ───────────────────────────────────────────────────────────
const ThemeContext = createContext<{ theme: ThemeMode; toggleTheme: () => void }>({
  theme: "light",
  toggleTheme: () => {},
})
function useTheme() { return useContext(ThemeContext) }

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
    flag: "🇺🇸",
    country: "US",
    diamonds: "48.2K",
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
    flag: "🇬🇧",
    country: "UK",
    diamonds: "31.5K",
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
    flag: "🇦🇪",
    country: "AE",
    diamonds: "19.8K",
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
    flag: "🇫🇷",
    country: "FR",
    diamonds: "11.2K",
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
    flag: "🇧🇷",
    country: "BR",
    diamonds: "9.4K",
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
    flag: "🇩🇪",
    country: "DE",
    diamonds: "6.7K",
  },
  {
    id: 6,
    host: "@tokyo_beats",
    name: "TokyoBeats",
    viewers: "4.3K",
    category: "🎧 DJ",
    initials: "TB",
    color: "#F43F5E",
    img: "https://images.unsplash.com/photo-1470225620780-dba8ba36b745?w=200&h=320&fit=crop&auto=format",
    flag: "🇯🇵",
    country: "JP",
    diamonds: "22.1K",
  },
  {
    id: 7,
    host: "@mia_dance",
    name: "MiaDance",
    viewers: "6.6K",
    category: "💃 Dance",
    initials: "MD",
    color: "#8B5CF6",
    img: "https://images.unsplash.com/photo-1506905925346-21bda4d32df4?w=200&h=320&fit=crop&auto=format",
    flag: "🇮🇳",
    country: "IN",
    diamonds: "27.3K",
  },
]

const COUNTRY_FLAGS = [
  { code: "ALL", flag: "🌍", label: "All" },
  { code: "US", flag: "🇺🇸", label: "USA" },
  { code: "UK", flag: "🇬🇧", label: "UK" },
  { code: "AE", flag: "🇦🇪", label: "UAE" },
  { code: "FR", flag: "🇫🇷", label: "France" },
  { code: "BR", flag: "🇧🇷", label: "Brazil" },
  { code: "DE", flag: "🇩🇪", label: "Germany" },
  { code: "JP", flag: "🇯🇵", label: "Japan" },
  { code: "IN", flag: "🇮🇳", label: "India" },
  { code: "KR", flag: "🇰🇷", label: "Korea" },
  { code: "NG", flag: "🇳🇬", label: "Nigeria" },
  { code: "MX", flag: "🇲🇽", label: "Mexico" },
  { code: "CA", flag: "🇨🇦", label: "Canada" },
  { code: "AU", flag: "🇦🇺", label: "Australia" },
  { code: "SA", flag: "🇸🇦", label: "Saudi" },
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
  const [statsPanel, setStatsPanel] = useState<null|"following"|"followers"|"receiving">(null)
  const [statsPanelIn, setStatsPanelIn] = useState(false)
  const [receivingPeriod, setReceivingPeriod] = useState<"daily"|"weekly"|"monthly">("daily")
  const [showDrawer, setShowDrawer] = useState(false)
  const [drawerIn, setDrawerIn] = useState(false)
  const [showEditProfile, setShowEditProfile] = useState(false)
  const [showSettings, setShowSettings] = useState(false)
  const [editName, setEditName] = useState("You Xani")
  const [editUsername, setEditUsername] = useState("you_xani")
  const [editBio, setEditBio] = useState("✨ Living the moment • Content creator")
  const [editGender, setEditGender] = useState<"male"|"female"|"prefer_not">("prefer_not")
  const [showGenderSheet, setShowGenderSheet] = useState(false)
  const [copied, setCopied] = useState(false)

  function openDrawer() {
    setShowDrawer(true)
    requestAnimationFrame(() => requestAnimationFrame(() => setDrawerIn(true)))
  }
  function closeDrawer() {
    setDrawerIn(false)
    setTimeout(() => setShowDrawer(false), 300)
  }
  function openEditProfile() {
    closeDrawer()
    setTimeout(() => setShowEditProfile(true), 310)
  }
  function openSettings() {
    closeDrawer()
    setTimeout(() => setShowSettings(true), 310)
  }
  function handleCopyLink() {
    navigator.clipboard?.writeText(`xani.app/@${editUsername}`).catch(() => {})
    setCopied(true)
    setTimeout(() => setCopied(false), 1800)
  }

  function openStatsPanel(panel: "following"|"followers"|"receiving") {
    setStatsPanel(panel)
    requestAnimationFrame(() => requestAnimationFrame(() => setStatsPanelIn(true)))
  }
  function closeStatsPanel() {
    setStatsPanelIn(false)
    setTimeout(() => setStatsPanel(null), 340)
  }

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
        {/* Foot icon — left */}
        <button style={{ background: "none", border: "none", cursor: "pointer", padding: 4 }}>
          <svg width="22" height="22" viewBox="0 0 24 24" fill="none">
            {/* heel pad */}
            <ellipse cx="12" cy="19" rx="5.5" ry="3.5" fill="#111" opacity="0.85"/>
            {/* big toe */}
            <ellipse cx="7.5" cy="11.5" rx="2.2" ry="2.8" fill="#111" opacity="0.85"/>
            {/* second toe */}
            <ellipse cx="10.8" cy="9.5" rx="1.7" ry="2.4" fill="#111" opacity="0.85"/>
            {/* third toe */}
            <ellipse cx="13.8" cy="9.8" rx="1.5" ry="2.1" fill="#111" opacity="0.85"/>
            {/* fourth toe */}
            <ellipse cx="16.4" cy="11" rx="1.3" ry="1.9" fill="#111" opacity="0.85"/>
            {/* pinky toe */}
            <ellipse cx="18.2" cy="12.8" rx="1.1" ry="1.6" fill="#111" opacity="0.85"/>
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
        <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
          <button
            style={{
              width: 34,
              height: 34,
              borderRadius: 17,
              background: P.bg2,
              border: `1px solid ${P.border}`,
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none">
              <circle cx="18" cy="5" r="3" stroke="#111" strokeWidth="1.8"/>
              <circle cx="6" cy="12" r="3" stroke="#111" strokeWidth="1.8"/>
              <circle cx="18" cy="19" r="3" stroke="#111" strokeWidth="1.8"/>
              <path d="M8.59 13.51l6.83 3.98M15.41 6.51l-6.82 3.98" stroke="#111" strokeWidth="1.8"/>
            </svg>
          </button>
          <button
            onClick={openDrawer}
            style={{ background: "none", border: "none", cursor: "pointer", padding: 4 }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <rect x="2" y="5" width="18" height="2" rx="1" fill="#111" />
              <rect x="2" y="10" width="18" height="2" rx="1" fill="#111" />
              <rect x="2" y="15" width="18" height="2" rx="1" fill="#111" />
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
          {([
            ["247", "Following", "following"],
            ["18.4K", "Followers", "followers"],
            ["3.2K", "Receiving", "receiving"],
          ] as [string, string, "following"|"followers"|"receiving"][]).map(([n, l, key], i) => (
            <button
              key={l}
              onClick={() => openStatsPanel(key)}
              style={{
                flex: 1,
                textAlign: "center",
                padding: "10px 0",
                background: "none",
                border: "none",
                borderRight: i < 2 ? `1px solid ${P.border}` : "none",
                cursor: "pointer",
              }}
            >
              <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 18, fontWeight: 700, color: P.text }}>{n}</div>
              <div style={{ fontSize: 11, color: "#7C3AED", fontWeight: 600 }}>{l} ›</div>
            </button>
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

      {/* ── Stats swipe panel ── */}
      {statsPanel && (
        <div style={{ position: "absolute", inset: 0, zIndex: 50, background: P.bg }}>
          {/* Header */}
          <div style={{ display: "flex", alignItems: "center", gap: 12, padding: "18px 20px 12px", borderBottom: `1px solid ${P.border}` }}>
            <button onClick={closeStatsPanel} style={{ background: "none", border: "none", cursor: "pointer", width: 32, height: 32, borderRadius: 16, background: P.bg2, display: "flex", alignItems: "center", justifyContent: "center" }}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="#111" strokeWidth="2.2" strokeLinecap="round"><polyline points="15 18 9 12 15 6"/></svg>
            </button>
            <span style={{ fontFamily: "'Outfit',sans-serif", fontSize: 17, fontWeight: 700, color: P.text, textTransform: "capitalize" }}>{statsPanel}</span>
          </div>

          {/* Period selector for Receiving */}
          {statsPanel === "receiving" && (
            <div style={{ display: "flex", gap: 8, padding: "14px 20px", borderBottom: `1px solid ${P.border}` }}>
              {(["daily","weekly","monthly"] as const).map((p) => (
                <button key={p} onClick={() => setReceivingPeriod(p)}
                  style={{ flex: 1, height: 32, borderRadius: 16, border: `1px solid ${receivingPeriod===p ? "#7C3AED" : P.border}`, background: receivingPeriod===p ? "rgba(109,40,217,0.1)" : P.bg2, color: receivingPeriod===p ? "#7C3AED" : P.sub, fontFamily: "'Outfit',sans-serif", fontSize: 12, fontWeight: 700, cursor: "pointer", textTransform: "capitalize" }}>
                  {p}
                </button>
              ))}
            </div>
          )}

          {/* List content */}
          <div style={{ overflowY: "auto", flex: 1, height: "calc(100% - 130px)" }}>
            {statsPanel === "receiving" ? (
              <div>
                {/* Summary card */}
                <div style={{ margin: "16px 20px", padding: "16px", background: "linear-gradient(135deg,rgba(109,40,217,0.08),rgba(219,39,119,0.06))", border: `1px solid rgba(109,40,217,0.15)`, borderRadius: 16, display: "flex", gap: 16 }}>
                  {[["💎", receivingPeriod==="daily"?"340":"weekly"?"2.1K":"8.4K", "Diamonds"],["🪙", receivingPeriod==="daily"?"1,240":"weekly"?"7.8K":"31K", "Coins"],["🎁", receivingPeriod==="daily"?"18":"weekly"?"112":"448", "Gifts"]].map(([ic,val,lbl]) => (
                    <div key={lbl as string} style={{ flex: 1, textAlign: "center" }}>
                      <div style={{ fontSize: 20 }}>{ic}</div>
                      <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 16, fontWeight: 800, color: "#7C3AED" }}>{val}</div>
                      <div style={{ fontSize: 10, color: P.sub }}>{lbl}</div>
                    </div>
                  ))}
                </div>
                {/* Top senders */}
                <div style={{ padding: "0 20px" }}>
                  <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 13, fontWeight: 700, color: P.sub, marginBottom: 10 }}>Top Senders</div>
                  {[
                    { name: "alex_k", handle: "@alex_k", diamonds: receivingPeriod==="daily"?"124":"weekly"?"840":"3.2K", color: "linear-gradient(135deg,#8B5CF6,#EC4899)", initials: "AK" },
                    { name: "leo99", handle: "@leo99", diamonds: receivingPeriod==="daily"?"98":"weekly"?"612":"2.4K", color: "linear-gradient(135deg,#F59E0B,#EF4444)", initials: "LO" },
                    { name: "zara_w", handle: "@zara_w", diamonds: receivingPeriod==="daily"?"62":"weekly"?"388":"1.5K", color: "linear-gradient(135deg,#10B981,#3B82F6)", initials: "ZW" },
                    { name: "sky_9", handle: "@sky_9", diamonds: receivingPeriod==="daily"?"44":"weekly"?"210":"840", color: "linear-gradient(135deg,#EC4899,#F59E0B)", initials: "S9" },
                    { name: "mika_v", handle: "@mika_v", diamonds: receivingPeriod==="daily"?"12":"weekly"?"78":"312", color: "linear-gradient(135deg,#06B6D4,#8B5CF6)", initials: "MV" },
                  ].map((u, i) => (
                    <div key={i} style={{ display: "flex", alignItems: "center", gap: 12, padding: "12px 0", borderBottom: i < 4 ? `1px solid ${P.border}` : "none" }}>
                      <div style={{ width: 34, height: 34, borderRadius: 17, background: "linear-gradient(135deg,#8B5CF6,#EC4899)", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                        <span style={{ color: "white", fontSize: 11, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>#{i+1}</span>
                      </div>
                      <div style={{ width: 40, height: 40, borderRadius: 20, background: u.color, display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                        <span style={{ color: "white", fontSize: 12, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>{u.initials}</span>
                      </div>
                      <div style={{ flex: 1 }}>
                        <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 700, color: P.text }}>{u.name}</div>
                        <div style={{ fontSize: 11, color: P.sub }}>{u.handle}</div>
                      </div>
                      <div style={{ textAlign: "right" }}>
                        <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                          <span style={{ fontSize: 13 }}>💎</span>
                          <span style={{ fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 700, color: "#7C3AED" }}>{u.diamonds}</span>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            ) : (
              <div style={{ padding: "16px 20px" }}>
                {[
                  { name: "alex_k", handle: "@alex_k", color: "linear-gradient(135deg,#8B5CF6,#EC4899)", initials: "AK", mutual: true },
                  { name: "zara_w", handle: "@zara_w", color: "linear-gradient(135deg,#10B981,#3B82F6)", initials: "ZW", mutual: true },
                  { name: "leo99", handle: "@leo99", color: "linear-gradient(135deg,#F59E0B,#EF4444)", initials: "LO", mutual: false },
                  { name: "mika_v", handle: "@mika_v", color: "linear-gradient(135deg,#06B6D4,#8B5CF6)", initials: "MV", mutual: false },
                  { name: "sky_9", handle: "@sky_9", color: "linear-gradient(135deg,#EC4899,#F59E0B)", initials: "S9", mutual: true },
                  { name: "pure_", handle: "@pure_", color: "linear-gradient(135deg,#34D399,#60A5FA)", initials: "PU", mutual: false },
                ].map((u, i) => (
                  <div key={i} style={{ display: "flex", alignItems: "center", gap: 12, padding: "12px 0", borderBottom: i < 5 ? `1px solid ${P.border}` : "none" }}>
                    <div style={{ width: 46, height: 46, borderRadius: 23, background: u.color, display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                      <span style={{ color: "white", fontSize: 14, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>{u.initials}</span>
                    </div>
                    <div style={{ flex: 1 }}>
                      <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 700, color: P.text }}>{u.name}</div>
                      <div style={{ fontSize: 11, color: P.sub }}>{u.handle}{u.mutual ? " · Mutual" : ""}</div>
                    </div>
                    <button style={{ background: u.mutual ? P.bg2 : "linear-gradient(135deg,#8B5CF6,#EC4899)", border: u.mutual ? `1px solid ${P.borderStrong}` : "none", borderRadius: 20, padding: "7px 16px", color: u.mutual ? P.text : "white", fontFamily: "'Outfit',sans-serif", fontSize: 12, fontWeight: 700, cursor: "pointer" }}>
                      {statsPanel === "following" ? (u.mutual ? "Unfollow" : "Following") : (u.mutual ? "Follow Back" : "Follow")}
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* ── Right-side Drawer ── */}
      {showDrawer && (
        <div
          onClick={closeDrawer}
          style={{
            position: "absolute", inset: 0, zIndex: 200,
            background: drawerIn ? "rgba(0,0,0,0.4)" : "rgba(0,0,0,0)",
            transition: "background 0.3s",
          }}
        >
          <div
            onClick={(e) => e.stopPropagation()}
            style={{
              position: "absolute", top: 0, right: 0, bottom: 0,
              width: "78%",
              background: "#fff",
              boxShadow: "-12px 0 40px rgba(0,0,0,0.18)",
              transform: drawerIn ? "translateX(0)" : "translateX(100%)",
              transition: "transform 0.32s cubic-bezier(0.22,1,0.36,1)",
              display: "flex",
              flexDirection: "column",
            }}
          >
            {/* Drawer profile mini-header */}
            <div style={{ padding: "52px 20px 18px", borderBottom: "1px solid #f0f0f0", display: "flex", alignItems: "center", gap: 12 }}>
              <img src="https://i.pravatar.cc/150?img=47" alt="" style={{ width: 46, height: 46, borderRadius: 23, objectFit: "cover" }} />
              <div style={{ flex: 1 }}>
                <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 15, fontWeight: 700, color: "#111" }}>{editName}</div>
                <div style={{ fontSize: 12, color: "#888", fontFamily: "'Outfit',sans-serif" }}>@{editUsername}</div>
              </div>
              <button onClick={closeDrawer} style={{ background: "none", border: "none", cursor: "pointer", padding: 4 }}>
                <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                  <path d="M4 4l12 12M16 4L4 16" stroke="#999" strokeWidth="1.8" strokeLinecap="round"/>
                </svg>
              </button>
            </div>
            {/* Edit Profile row */}
            <button onClick={openEditProfile} style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "13px 20px", background: "none", border: "none", cursor: "pointer", borderBottom: "1px solid #f5f5f5" }}>
              <div style={{ width: 38, height: 38, borderRadius: 12, background: "rgba(139,92,246,0.08)", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" stroke="#8B5CF6" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"/></svg>
              </div>
              <span style={{ flex: 1, fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 600, color: "#111", textAlign: "left" }}>Edit Profile</span>
              <svg width="15" height="15" viewBox="0 0 15 15" fill="none"><path d="M5 3l5 4.5L5 12" stroke="#ccc" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
            </button>

            {/* Scrollable menu */}
            <div style={{ flex: 1, overflowY: "auto", paddingBottom: 32 }}>

              {/* Account section */}
              <div style={{ padding: "18px 20px 6px" }}>
                <span style={{ fontSize: 11, fontWeight: 700, color: "#aaa", letterSpacing: "0.08em", fontFamily: "'Outfit',sans-serif", textTransform: "uppercase" }}>Account</span>
              </div>
              {[
                { label: "Balance", sub: "1,240 coins", icon: "M12 8c-1.657 0-3 .895-3 2s1.343 2 3 2 3 .895 3 2-1.343 2-3 2m0-8c1.11 0 2.08.402 2.599 1M12 8V7m0 1v8m0 0v1m0-1c-1.11 0-2.08-.402-2.599-1M21 12a9 9 0 11-18 0 9 9 0 0118 0z" },
                { label: "Wallet / Coins", sub: "", icon: "M3 10h18M7 15h1m4 0h1m-7 4h12a3 3 0 003-3V8a3 3 0 00-3-3H6a3 3 0 00-3 3v8a3 3 0 003 3z" },
                { label: "Diamonds", sub: "320 ♦", icon: "M12 3l9 7-9 11L3 10z" },
                { label: "Transaction History", sub: "", icon: "M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2" },
              ].map((item, i) => (
                <button key={i} style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "13px 20px", background: "none", border: "none", cursor: "pointer" }}>
                  <div style={{ width: 38, height: 38, borderRadius: 12, background: "#f5f5f5", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d={item.icon} stroke="#555" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"/></svg>
                  </div>
                  <div style={{ flex: 1, textAlign: "left" }}>
                    <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 600, color: "#111" }}>{item.label}</div>
                    {item.sub && <div style={{ fontSize: 12, color: "#888", marginTop: 1 }}>{item.sub}</div>}
                  </div>
                  <svg width="15" height="15" viewBox="0 0 15 15" fill="none"><path d="M5 3l5 4.5L5 12" stroke="#ccc" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
                </button>
              ))}

              {/* Creator section */}
              <div style={{ padding: "14px 20px 6px", marginTop: 4, borderTop: "1px solid #f5f5f5" }}>
                <span style={{ fontSize: 11, fontWeight: 700, color: "#aaa", letterSpacing: "0.08em", fontFamily: "'Outfit',sans-serif", textTransform: "uppercase" }}>Creator</span>
              </div>
              {[
                { label: "Creator Tools", icon: "M11 4H4a2 2 0 00-2 2v14a2 2 0 002 2h14a2 2 0 002-2v-7" },
                { label: "Analytics", icon: "M9 19v-6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2a2 2 0 002-2zm0 0V9a2 2 0 012-2h2a2 2 0 012 2v10m-6 0a2 2 0 002 2h2a2 2 0 002-2m0 0V5a2 2 0 012-2h2a2 2 0 012 2v14a2 2 0 01-2 2h-2a2 2 0 01-2-2z" },
                { label: "LIVE Center", icon: "M15 10l4.553-2.069A1 1 0 0121 8.845v6.31a1 1 0 01-1.447.894L15 14M5 18h8a2 2 0 002-2V8a2 2 0 00-2-2H5a2 2 0 00-2 2v8a2 2 0 002 2z" },
              ].map((item, i) => (
                <button key={i} style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "13px 20px", background: "none", border: "none", cursor: "pointer" }}>
                  <div style={{ width: 38, height: 38, borderRadius: 12, background: "rgba(139,92,246,0.08)", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d={item.icon} stroke="#8B5CF6" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"/></svg>
                  </div>
                  <span style={{ flex: 1, fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 600, color: "#111", textAlign: "left" }}>{item.label}</span>
                  <svg width="15" height="15" viewBox="0 0 15 15" fill="none"><path d="M5 3l5 4.5L5 12" stroke="#ccc" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
                </button>
              ))}

              {/* Settings section */}
              <div style={{ padding: "14px 20px 6px", marginTop: 4, borderTop: "1px solid #f5f5f5" }}>
                <span style={{ fontSize: 11, fontWeight: 700, color: "#aaa", letterSpacing: "0.08em", fontFamily: "'Outfit',sans-serif", textTransform: "uppercase" }}>Settings</span>
              </div>
              <button onClick={openSettings} style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "13px 20px", background: "none", border: "none", cursor: "pointer" }}>
                <div style={{ width: 38, height: 38, borderRadius: 12, background: "#f5f5f5", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065zM15 12a3 3 0 11-6 0 3 3 0 016 0z" stroke="#555" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"/></svg>
                </div>
                <span style={{ flex: 1, fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 600, color: "#111", textAlign: "left" }}>Settings</span>
                <svg width="15" height="15" viewBox="0 0 15 15" fill="none"><path d="M5 3l5 4.5L5 12" stroke="#ccc" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
              </button>

              {/* Support section */}
              <div style={{ padding: "14px 20px 6px", marginTop: 4, borderTop: "1px solid #f5f5f5" }}>
                <span style={{ fontSize: 11, fontWeight: 700, color: "#aaa", letterSpacing: "0.08em", fontFamily: "'Outfit',sans-serif", textTransform: "uppercase" }}>Support</span>
              </div>
              {[
                { label: "Help Centre", icon: "M8.228 9c.549-1.165 2.03-2 3.772-2 2.21 0 4 1.343 4 3 0 1.4-1.278 2.575-3.006 2.907-.542.104-.994.54-.994 1.093m0 3h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z" },
                { label: "Report a Problem", icon: "M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" },
              ].map((item, i) => (
                <button key={i} style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "13px 20px", background: "none", border: "none", cursor: "pointer" }}>
                  <div style={{ width: 38, height: 38, borderRadius: 12, background: "#f5f5f5", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d={item.icon} stroke="#555" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"/></svg>
                  </div>
                  <span style={{ flex: 1, fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 600, color: "#111", textAlign: "left" }}>{item.label}</span>
                  <svg width="15" height="15" viewBox="0 0 15 15" fill="none"><path d="M5 3l5 4.5L5 12" stroke="#ccc" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
                </button>
              ))}

              {/* Legal section */}
              <div style={{ padding: "14px 20px 6px", marginTop: 4, borderTop: "1px solid #f5f5f5" }}>
                <span style={{ fontSize: 11, fontWeight: 700, color: "#aaa", letterSpacing: "0.08em", fontFamily: "'Outfit',sans-serif", textTransform: "uppercase" }}>Legal</span>
              </div>
              <button style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "13px 20px", background: "none", border: "none", cursor: "pointer" }}>
                <div style={{ width: 38, height: 38, borderRadius: 12, background: "#f5f5f5", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" stroke="#555" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"/></svg>
                </div>
                <span style={{ flex: 1, fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 600, color: "#111", textAlign: "left" }}>Terms & Policies</span>
                <svg width="15" height="15" viewBox="0 0 15 15" fill="none"><path d="M5 3l5 4.5L5 12" stroke="#ccc" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
              </button>

              {/* Log Out */}
              <div style={{ margin: "20px 20px 0", borderTop: "1px solid #f5f5f5", paddingTop: 16 }}>
                <button style={{ width: "100%", padding: "14px 0", borderRadius: 14, background: "rgba(239,68,68,0.06)", border: "none", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center", gap: 10 }}>
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d="M17 16l4-4m0 0l-4-4m4 4H7m6 4v1a3 3 0 01-3 3H6a3 3 0 01-3-3V7a3 3 0 013-3h4a3 3 0 013 3v1" stroke="#EF4444" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round"/></svg>
                  <span style={{ fontFamily: "'Outfit',sans-serif", fontSize: 15, fontWeight: 700, color: "#EF4444" }}>Log Out</span>
                </button>
              </div>
            </div>

            {/* Version footer */}
            <div style={{ padding: "12px 20px 36px", borderTop: "1px solid #f0f0f0" }}>
              <span style={{ fontSize: 11, color: "#ccc", fontFamily: "'Outfit',sans-serif" }}>xani v1.0.0</span>
            </div>
          </div>
        </div>
      )}

      {/* ── Edit Profile Screen ── */}
      {showEditProfile && (
        <div style={{ position: "absolute", inset: 0, zIndex: 210, background: "#fff", display: "flex", flexDirection: "column", animation: "slideUp 0.3s cubic-bezier(0.22,1,0.36,1)" }}>
          {/* Header */}
          <div style={{ display: "flex", alignItems: "center", gap: 10, padding: "52px 20px 16px", borderBottom: "1px solid #f0f0f0" }}>
            <button onClick={() => setShowEditProfile(false)} style={{ background: "none", border: "none", cursor: "pointer", padding: 4 }}>
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none"><path d="M14 4L7 11l7 7" stroke="#111" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/></svg>
            </button>
            <span style={{ flex: 1, fontFamily: "'Outfit',sans-serif", fontSize: 17, fontWeight: 800, color: "#111" }}>Edit profile</span>
          </div>

          <div style={{ flex: 1, overflowY: "auto" }}>
            {/* Avatar */}
            <div style={{ display: "flex", flexDirection: "column", alignItems: "center", padding: "28px 0 24px" }}>
              <div style={{ position: "relative" }}>
                <img src="https://i.pravatar.cc/150?img=47" alt="" style={{ width: 90, height: 90, borderRadius: 45, objectFit: "cover", border: "3px solid #f0f0f0" }} />
                <div style={{ position: "absolute", bottom: 0, right: 0, width: 28, height: 28, borderRadius: 14, background: "#111", display: "flex", alignItems: "center", justifyContent: "center", border: "2px solid #fff" }}>
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none"><path d="M23 19a2 2 0 01-2 2H3a2 2 0 01-2-2V8a2 2 0 012-2h4l2-3h6l2 3h4a2 2 0 012 2z" stroke="white" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/><circle cx="12" cy="13" r="4" stroke="white" strokeWidth="1.8"/></svg>
                </div>
              </div>
              <button style={{ marginTop: 10, background: "none", border: "none", cursor: "pointer", fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 700, color: "#8B5CF6" }}>Change photo</button>
            </div>

            {/* Fields */}
            <div style={{ padding: "0 20px 32px", display: "flex", flexDirection: "column", gap: 20 }}>

              {/* Name */}
              <div>
                <label style={{ display: "block", fontFamily: "'Outfit',sans-serif", fontSize: 12, fontWeight: 700, color: "#888", textTransform: "uppercase", letterSpacing: "0.07em", marginBottom: 8 }}>Name</label>
                <input
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                  style={{ width: "100%", padding: "13px 16px", borderRadius: 12, border: "1.5px solid #e8e8e8", fontFamily: "'Outfit',sans-serif", fontSize: 15, color: "#111", outline: "none", boxSizing: "border-box" }}
                />
              </div>

              {/* Username */}
              <div>
                <label style={{ display: "block", fontFamily: "'Outfit',sans-serif", fontSize: 12, fontWeight: 700, color: "#888", textTransform: "uppercase", letterSpacing: "0.07em", marginBottom: 8 }}>Username</label>
                <div style={{ position: "relative" }}>
                  <span style={{ position: "absolute", left: 16, top: "50%", transform: "translateY(-50%)", color: "#aaa", fontFamily: "'Outfit',sans-serif", fontSize: 15 }}>@</span>
                  <input
                    value={editUsername}
                    onChange={(e) => setEditUsername(e.target.value.replace(/[^a-z0-9_.]/g, ""))}
                    style={{ width: "100%", padding: "13px 16px 13px 30px", borderRadius: 12, border: "1.5px solid #e8e8e8", fontFamily: "'Outfit',sans-serif", fontSize: 15, color: "#111", outline: "none", boxSizing: "border-box" }}
                  />
                </div>
                {/* Username link */}
                <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginTop: 8, padding: "10px 14px", background: "#f7f7f7", borderRadius: 10 }}>
                  <span style={{ fontFamily: "'Outfit',sans-serif", fontSize: 13, color: "#888" }}>xani.app/@{editUsername}</span>
                  <button onClick={handleCopyLink} style={{ background: "none", border: "none", cursor: "pointer", padding: 4 }}>
                    {copied
                      ? <svg width="16" height="16" viewBox="0 0 24 24" fill="none"><path d="M5 13l4 4L19 7" stroke="#22C55E" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/></svg>
                      : <svg width="16" height="16" viewBox="0 0 24 24" fill="none"><rect x="9" y="9" width="13" height="13" rx="2" stroke="#888" strokeWidth="1.7"/><path d="M5 15H4a2 2 0 01-2-2V4a2 2 0 012-2h9a2 2 0 012 2v1" stroke="#888" strokeWidth="1.7" strokeLinecap="round"/></svg>
                    }
                  </button>
                </div>
              </div>

              {/* Gender */}
              <div>
                <label style={{ display: "block", fontFamily: "'Outfit',sans-serif", fontSize: 12, fontWeight: 700, color: "#888", textTransform: "uppercase", letterSpacing: "0.07em", marginBottom: 8 }}>Gender</label>
                <button
                  onClick={() => setShowGenderSheet(true)}
                  style={{ width: "100%", padding: "13px 16px", borderRadius: 12, border: "1.5px solid #e8e8e8", background: "#fff", fontFamily: "'Outfit',sans-serif", fontSize: 15, color: "#111", display: "flex", alignItems: "center", justifyContent: "space-between", cursor: "pointer", boxSizing: "border-box" }}
                >
                  <span>{{ male: "Male", female: "Female", prefer_not: "Prefer not to say" }[editGender]}</span>
                  <svg width="16" height="16" viewBox="0 0 16 16" fill="none"><path d="M4 6l4 4 4-4" stroke="#aaa" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
                </button>
              </div>

              {/* Bio */}
              <div>
                <label style={{ display: "block", fontFamily: "'Outfit',sans-serif", fontSize: 12, fontWeight: 700, color: "#888", textTransform: "uppercase", letterSpacing: "0.07em", marginBottom: 8 }}>Bio</label>
                <textarea
                  value={editBio}
                  onChange={(e) => setEditBio(e.target.value)}
                  rows={4}
                  style={{ width: "100%", padding: "13px 16px", borderRadius: 12, border: "1.5px solid #e8e8e8", fontFamily: "'Outfit',sans-serif", fontSize: 15, color: "#111", outline: "none", resize: "none", boxSizing: "border-box", lineHeight: 1.5 }}
                />
                <div style={{ textAlign: "right", marginTop: 4, fontSize: 12, color: "#ccc", fontFamily: "'Outfit',sans-serif" }}>{editBio.length}/150</div>
              </div>
            </div>
          </div>

          {/* Save button */}
          <div style={{ padding: "12px 20px 36px", borderTop: "1px solid #f0f0f0" }}>
            <button
              onClick={() => setShowEditProfile(false)}
              style={{ width: "100%", padding: "15px 0", borderRadius: 14, background: "linear-gradient(135deg,#8B5CF6,#EC4899)", border: "none", cursor: "pointer", fontFamily: "'Outfit',sans-serif", fontSize: 16, fontWeight: 800, color: "white" }}
            >
              Save
            </button>
          </div>

          {/* Gender bottom sheet */}
          {showGenderSheet && (
            <div onClick={() => setShowGenderSheet(false)} style={{ position: "absolute", inset: 0, background: "rgba(0,0,0,0.35)", zIndex: 10, display: "flex", alignItems: "flex-end" }}>
              <div onClick={(e) => e.stopPropagation()} style={{ width: "100%", background: "#fff", borderRadius: "20px 20px 0 0", padding: "20px 0 40px" }}>
                <div style={{ width: 36, height: 4, borderRadius: 2, background: "#e0e0e0", margin: "0 auto 20px" }} />
                <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 16, fontWeight: 800, color: "#111", padding: "0 20px 16px", borderBottom: "1px solid #f0f0f0" }}>Gender</div>
                {(["male", "female", "prefer_not"] as const).map((g) => {
                  const label = { male: "Male", female: "Female", prefer_not: "Prefer not to say" }[g]
                  return (
                    <button key={g} onClick={() => { setEditGender(g); setShowGenderSheet(false) }} style={{ width: "100%", display: "flex", alignItems: "center", justifyContent: "space-between", padding: "16px 20px", background: "none", border: "none", cursor: "pointer", borderBottom: g !== "prefer_not" ? "1px solid #f5f5f5" : "none" }}>
                      <span style={{ fontFamily: "'Outfit',sans-serif", fontSize: 15, fontWeight: editGender === g ? 700 : 500, color: editGender === g ? "#8B5CF6" : "#111" }}>{label}</span>
                      {editGender === g && <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d="M5 13l4 4L19 7" stroke="#8B5CF6" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round"/></svg>}
                    </button>
                  )
                })}
              </div>
            </div>
          )}
        </div>
      )}

      {/* ── Settings Screen ── */}
      {showSettings && (
        <div style={{ position: "absolute", inset: 0, zIndex: 210, background: "#f7f7f7", display: "flex", flexDirection: "column", animation: "slideUp 0.3s cubic-bezier(0.22,1,0.36,1)" }}>
          {/* Header */}
          <div style={{ display: "flex", alignItems: "center", gap: 10, padding: "52px 20px 16px", background: "#fff", borderBottom: "1px solid #f0f0f0" }}>
            <button onClick={() => setShowSettings(false)} style={{ background: "none", border: "none", cursor: "pointer", padding: 4 }}>
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none"><path d="M14 4L7 11l7 7" stroke="#111" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/></svg>
            </button>
            <span style={{ fontFamily: "'Outfit',sans-serif", fontSize: 17, fontWeight: 800, color: "#111" }}>Settings</span>
          </div>

          <div style={{ flex: 1, overflowY: "auto", paddingBottom: 40 }}>
            {[
              {
                group: "Account",
                items: ["Switch accounts", "Account settings"],
              },
              {
                group: "Privacy & Safety",
                items: ["Privacy", "Direct messages", "Blocked accounts", "Safe mode"],
              },
              {
                group: "Content & Display",
                items: ["Display", "Language", "Translation"],
              },
              {
                group: "Notifications",
                items: ["Notifications"],
              },
              {
                group: "Support & Legal",
                items: ["Help Centre", "Terms & Policies", "Location & Contacts"],
              },
            ].map((section, si) => (
              <div key={si} style={{ marginTop: 24 }}>
                <div style={{ padding: "0 20px 8px" }}>
                  <span style={{ fontSize: 12, fontWeight: 700, color: "#aaa", letterSpacing: "0.07em", fontFamily: "'Outfit',sans-serif", textTransform: "uppercase" }}>{section.group}</span>
                </div>
                <div style={{ background: "#fff", borderRadius: 16, marginLeft: 16, marginRight: 16, overflow: "hidden", boxShadow: "0 1px 4px rgba(0,0,0,0.06)" }}>
                  {section.items.map((item, ii) => (
                    <button key={ii} style={{ width: "100%", display: "flex", alignItems: "center", justifyContent: "space-between", padding: "15px 18px", background: "none", border: "none", cursor: "pointer", borderBottom: ii < section.items.length - 1 ? "1px solid #f5f5f5" : "none" }}>
                      <span style={{ fontFamily: "'Outfit',sans-serif", fontSize: 15, fontWeight: 500, color: "#111" }}>{item}</span>
                      <svg width="16" height="16" viewBox="0 0 16 16" fill="none"><path d="M6 4l4 4-4 4" stroke="#ccc" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"/></svg>
                    </button>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

// ─── Main Home Screen ─────────────────────────────────────────────────────────

// ─── Add Details Screen ───────────────────────────────────────────────────────
// Simulated video frames for the thumbnail picker (8 gradient "frames")
const THUMB_FRAMES = [
  "linear-gradient(160deg,#1a0533 0%,#07070F 60%,#1a0020 100%)",
  "linear-gradient(160deg,#0a1a33 0%,#07070F 60%,#001a20 100%)",
  "linear-gradient(160deg,#330a1a 0%,#07070F 60%,#200010 100%)",
  "linear-gradient(160deg,#1a330a 0%,#07070F 60%,#102000 100%)",
  "linear-gradient(160deg,#1a1a33 0%,#07070F 60%,#100020 100%)",
  "linear-gradient(160deg,#33180a 0%,#07070F 60%,#201000 100%)",
  "linear-gradient(160deg,#0a3318 0%,#07070F 60%,#002010 100%)",
  "linear-gradient(160deg,#331a0a 0%,#07070F 60%,#201000 100%)",
]

function ThumbnailPickerScreen({
  onBack,
  onSave,
}: {
  onBack: () => void
  onSave: (frameIdx: number) => void
}) {
  const [selected, setSelected] = useState(0)
  const dragStart = useRef<{ x: number frame: number } | null>(null)
  const containerRef = useRef<HTMLDivElement>(null)

  function getFrameFromDrag(
    startX: number,
    startFrame: number,
    currentX: number,
  ): number {
    if (!containerRef.current) return startFrame
    const width = containerRef.current.getBoundingClientRect().width
    // Each frame spans width / THUMB_FRAMES.length px
    const pxPerFrame = width / THUMB_FRAMES.length
    const delta = Math.round((currentX - startX) / pxPerFrame)
    return Math.max(0, Math.min(THUMB_FRAMES.length - 1, startFrame - delta))
  }

  return (
    <div
      ref={containerRef}
      style={{
        position: "absolute",
        inset: 0,
        background: "#000",
        zIndex: 80,
        cursor: "ew-resize",
        touchAction: "none",
      }}
      onPointerDown={(e) => {
        ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
        dragStart.current = { x: e.clientX, frame: selected }
      }}
      onPointerMove={(e) => {
        if (!dragStart.current) return
        setSelected(
          getFrameFromDrag(
            dragStart.current.x,
            dragStart.current.frame,
            e.clientX,
          ),
        )
      }}
      onPointerUp={() => {
        dragStart.current = null
      }}
    >
      {/* Full-screen frame preview */}
      <div
        style={{
          position: "absolute",
          inset: 0,
          background: THUMB_FRAMES[selected],
          transition: "background 0.08s",
        }}
      >
        <div
          style={{
            position: "absolute",
            inset: 0,
            background:
              "radial-gradient(ellipse 70% 60% at 50% 40%, rgba(139,92,246,0.22) 0%, transparent 70%)",
            pointerEvents: "none",
          }}
        />
      </div>

      {/* Top bar */}
      <div
        style={{
          position: "absolute",
          top: 0,
          left: 0,
          right: 0,
          padding: "52px 16px 16px",
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          zIndex: 10,
        }}
      >
        <button
          onClick={onBack}
          style={{
            width: 36,
            height: 36,
            borderRadius: 18,
            background: "rgba(0,0,0,0.55)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <path
              d="M2 2l14 14M16 2L2 16"
              stroke="white"
              strokeWidth="2.2"
              strokeLinecap="round"
            />
          </svg>
        </button>
        <span
          style={{
            color: "rgba(255,255,255,0.85)",
            fontSize: 15,
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
          }}
        >
          Select Thumbnail
        </span>
        <button
          onClick={() => onSave(selected)}
          style={{
            background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
            border: "none",
            borderRadius: 20,
            padding: "8px 18px",
            cursor: "pointer",
          }}
        >
          <span
            style={{
              color: "white",
              fontSize: 14,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
            }}
          >
            Save
          </span>
        </button>
      </div>

      {/* Drag hint — shown initially */}
      <div
        style={{
          position: "absolute",
          bottom: 56,
          left: 0,
          right: 0,
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          gap: 8,
          pointerEvents: "none",
        }}
      >
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 10,
            background: "rgba(0,0,0,0.5)",
            borderRadius: 24,
            padding: "8px 20px",
            backdropFilter: "blur(10px)",
          }}
        >
          <svg width="18" height="14" viewBox="0 0 18 14" fill="none">
            <path
              d="M4 7h10M1 7l4-4M1 7l4 4"
              stroke="rgba(255,255,255,0.6)"
              strokeWidth="1.6"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            <path
              d="M14 3l4 4-4 4"
              stroke="rgba(255,255,255,0.6)"
              strokeWidth="1.6"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
          <span
            style={{
              color: "rgba(255,255,255,0.65)",
              fontSize: 13,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 500,
            }}
          >
            Drag left or right to pick a frame
          </span>
        </div>
      </div>

      {/* Frame progress dots */}
      <div
        style={{
          position: "absolute",
          bottom: 24,
          left: 0,
          right: 0,
          display: "flex",
          justifyContent: "center",
          gap: 5,
          pointerEvents: "none",
        }}
      >
        {THUMB_FRAMES.map((_, i) => (
          <div
            key={i}
            style={{
              width: i === selected ? 18 : 6,
              height: 6,
              borderRadius: 3,
              background: i === selected ? "white" : "rgba(255,255,255,0.25)",
              transition: "all 0.15s",
            }}
          />
        ))}
      </div>
    </div>
  )
}

function AddDetailsScreen({
  isVideo,
  onBack,
  onPost,
}: {
  isVideo: boolean
  onBack: () => void
  onPost: () => void
}) {
  const [title, setTitle] = useState("")
  const [description, setDescription] = useState("")
  const [visibility, setVisibility] =
    useState<"private" | "unlisted" | "public">("private")
  const [scheduleDateTime, setScheduleDateTime] = useState("")
  const [location, setLocation] = useState("")
  const [thumbFrame, setThumbFrame] = useState(0)
  const [showThumbPicker, setShowThumbPicker] = useState(false)

  const charCount = title.length
  const descWordCount =
    description.trim() === "" ? 0 : description.trim().split(/\s+/).length
  const showSchedule = visibility === "private" || visibility === "unlisted"

  const minDateTime = new Date()
  minDateTime.setMinutes(minDateTime.getMinutes() + 1)
  const minDT = minDateTime.toISOString().slice(0, 16)

  if (showThumbPicker) {
    return (
      <ThumbnailPickerScreen
        onBack={() => setShowThumbPicker(false)}
        onSave={(idx) => {
          setThumbFrame(idx)
          setShowThumbPicker(false)
        }}
      />
    )
  }

  const VOPTS: {
    key: "public" | "unlisted" | "private"
    label: string
    desc: string
    icon: React.ReactNode
  }[] = [
    {
      key: "public",
      label: "Public",
      desc: "Anyone can search & view",
      icon: (
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
          <circle cx="9" cy="9" r="7" stroke="currentColor" strokeWidth="1.5" />
          <path
            d="M9 2c0 0-3 3.5-3 7s3 7 3 7"
            stroke="currentColor"
            strokeWidth="1.3"
          />
          <path
            d="M9 2c0 0 3 3.5 3 7s-3 7-3 7"
            stroke="currentColor"
            strokeWidth="1.3"
          />
          <path d="M2 9h14" stroke="currentColor" strokeWidth="1.3" />
        </svg>
      ),
    },
    {
      key: "unlisted",
      label: "Unlisted",
      desc: "Anyone with the link can view",
      icon: (
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
          <path
            d="M2 9s2.5-5 7-5 7 5 7 5-2.5 5-7 5-7-5-7-5Z"
            stroke="currentColor"
            strokeWidth="1.5"
          />
          <circle
            cx="9"
            cy="9"
            r="2.5"
            stroke="currentColor"
            strokeWidth="1.5"
          />
          <line
            x1="2"
            y1="16"
            x2="16"
            y2="2"
            stroke="currentColor"
            strokeWidth="1.4"
            strokeLinecap="round"
          />
        </svg>
      ),
    },
    {
      key: "private",
      label: "Private",
      desc: "Only friends can view",
      icon: (
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
          <rect
            x="3"
            y="8"
            width="12"
            height="9"
            rx="2.5"
            stroke="currentColor"
            strokeWidth="1.5"
          />
          <path
            d="M6 8V6a3 3 0 0 1 6 0v2"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
          />
          <circle cx="9" cy="12.5" r="1.2" fill="currentColor" />
        </svg>
      ),
    },
  ]

  const schedInvalid =
    scheduleDateTime !== "" && new Date(scheduleDateTime) <= new Date()

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#07070F",
        zIndex: 70,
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
          padding: "52px 20px 16px",
          borderBottom: "1px solid rgba(139,92,246,0.12)",
          flexShrink: 0,
        }}
      >
        <button
          onClick={onBack}
          style={{
            width: 36,
            height: 36,
            borderRadius: 18,
            background: "rgba(255,255,255,0.06)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <path
              d="M12 3L6 9l6 6"
              stroke="white"
              strokeWidth="2.2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <span
          style={{
            flex: 1,
            color: "white",
            fontSize: 17,
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 700,
          }}
        >
          Add Details
        </span>
        <button
          onClick={onPost}
          disabled={schedInvalid}
          style={{
            background: schedInvalid
              ? "rgba(255,255,255,0.1)"
              : "linear-gradient(135deg,#8B5CF6,#EC4899)",
            border: "none",
            borderRadius: 20,
            padding: "8px 18px",
            cursor: schedInvalid ? "default" : "pointer",
            opacity: schedInvalid ? 0.5 : 1,
          }}
        >
          <span
            style={{
              color: "white",
              fontSize: 14,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
            }}
          >
            Post
          </span>
        </button>
      </div>

      <div
        style={{
          flex: 1,
          overflowY: "auto",
          display: "flex",
          flexDirection: "column",
          gap: 0,
        }}
      >
        {/* Thumbnail + Title */}
        <div style={{ display: "flex", gap: 14, padding: "20px 20px 0" }}>
          {/* Thumbnail — clicking opens picker (video only) */}
          <button
            onClick={() => isVideo && setShowThumbPicker(true)}
            style={{
              position: "relative",
              width: 72,
              height: 90,
              borderRadius: 10,
              overflow: "hidden",
              flexShrink: 0,
              background: THUMB_FRAMES[thumbFrame],
              border: "none",
              padding: 0,
              cursor: isVideo ? "pointer" : "default",
            }}
          >
            <div
              style={{
                position: "absolute",
                inset: 0,
                background:
                  "radial-gradient(ellipse 80% 70% at 50% 40%, rgba(139,92,246,0.25) 0%, transparent 70%)",
              }}
            />
            {!isVideo && (
              <div
                style={{
                  position: "absolute",
                  inset: 0,
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                  <rect
                    x="2"
                    y="4"
                    width="18"
                    height="14"
                    rx="2.5"
                    stroke="rgba(255,255,255,0.6)"
                    strokeWidth="1.5"
                  />
                  <circle
                    cx="8"
                    cy="9"
                    r="2"
                    stroke="rgba(255,255,255,0.6)"
                    strokeWidth="1.4"
                  />
                  <path
                    d="M2 15l5-4 4 4 3-3 6 6"
                    stroke="rgba(255,255,255,0.6)"
                    strokeWidth="1.3"
                    strokeLinejoin="round"
                  />
                </svg>
              </div>
            )}
            {/* Edit badge */}
            {isVideo && (
              <div
                style={{
                  position: "absolute",
                  top: 4,
                  right: 4,
                  width: 22,
                  height: 22,
                  borderRadius: 11,
                  background: "rgba(0,0,0,0.7)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <svg width="11" height="11" viewBox="0 0 12 12" fill="none">
                  <path
                    d="M8 1l3 3-7 7H1V8L8 1Z"
                    stroke="white"
                    strokeWidth="1.2"
                    strokeLinejoin="round"
                  />
                </svg>
              </div>
            )}
          </button>

          {/* Title */}
          <div
            style={{
              flex: 1,
              display: "flex",
              flexDirection: "column",
              gap: 6,
            }}
          >
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "baseline",
              }}
            >
              <span
                style={{
                  color: "rgba(255,255,255,0.5)",
                  fontSize: 11,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 600,
                  textTransform: "uppercase",
                  letterSpacing: 0.8,
                }}
              >
                Title
              </span>
              <span
                style={{
                  color: charCount > 90 ? "#EC4899" : "rgba(255,255,255,0.35)",
                  fontSize: 11,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 600,
                }}
              >
                {charCount}/100
              </span>
            </div>
            <textarea
              value={title}
              maxLength={100}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Write a title that grabs attention…"
              rows={3}
              style={{
                width: "100%",
                background: "rgba(255,255,255,0.05)",
                border: `1px solid ${
                  charCount >= 100 ? "#EC4899" : "rgba(139,92,246,0.2)"
                }`,
                borderRadius: 12,
                padding: "10px 12px",
                color: "#F0EEFF",
                fontSize: 14,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 400,
                outline: "none",
                resize: "none",
                lineHeight: 1.5,
              }}
            />
          </div>
        </div>

        {/* Description */}
        <div style={{ padding: "16px 20px 0" }}>
          <div
            style={{
              display: "flex",
              justifyContent: "space-between",
              alignItems: "baseline",
              marginBottom: 8,
            }}
          >
            <span
              style={{
                color: "rgba(255,255,255,0.5)",
                fontSize: 11,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 600,
                textTransform: "uppercase",
                letterSpacing: 0.8,
              }}
            >
              Description
            </span>
            <span
              style={{
                color:
                  descWordCount > 450 ? "#EC4899" : "rgba(255,255,255,0.35)",
                fontSize: 11,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 600,
              }}
            >
              {descWordCount}/500 words
            </span>
          </div>
          <textarea
            value={description}
            onChange={(e) => {
              const words =
                e.target.value.trim() === ""
                  ? []
                  : e.target.value.trim().split(/\s+/)
              if (words.length <= 500) setDescription(e.target.value)
            }}
            placeholder="Describe your post…"
            rows={4}
            style={{
              width: "100%",
              background: "rgba(255,255,255,0.05)",
              border: `1px solid ${
                descWordCount >= 500 ? "#EC4899" : "rgba(139,92,246,0.15)"
              }`,
              borderRadius: 12,
              padding: "10px 14px",
              color: "#F0EEFF",
              fontSize: 14,
              fontFamily: "'Outfit',sans-serif",
              outline: "none",
              resize: "none",
              lineHeight: 1.5,
            }}
          />
        </div>

        {/* Visibility */}
        <div style={{ padding: "16px 20px 0" }}>
          <span
            style={{
              color: "rgba(255,255,255,0.5)",
              fontSize: 11,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
              textTransform: "uppercase",
              letterSpacing: 0.8,
              display: "block",
              marginBottom: 10,
            }}
          >
            Visibility
          </span>
          <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
            {VOPTS.map((opt) => (
              <button
                key={opt.key}
                onClick={() => setVisibility(opt.key)}
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                  padding: "12px 14px",
                  background:
                    visibility === opt.key
                      ? "rgba(139,92,246,0.15)"
                      : "rgba(255,255,255,0.04)",
                  border:
                    visibility === opt.key
                      ? "1.5px solid rgba(139,92,246,0.5)"
                      : "1.5px solid rgba(255,255,255,0.08)",
                  borderRadius: 12,
                  cursor: "pointer",
                  textAlign: "left",
                  transition: "all 0.15s",
                }}
              >
                <span
                  style={{
                    color:
                      visibility === opt.key
                        ? "#A78BFA"
                        : "rgba(255,255,255,0.4)",
                  }}
                >
                  {opt.icon}
                </span>
                <div style={{ flex: 1 }}>
                  <div
                    style={{
                      color:
                        visibility === opt.key
                          ? "white"
                          : "rgba(255,255,255,0.7)",
                      fontSize: 14,
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 600,
                    }}
                  >
                    {opt.label}
                  </div>
                  <div
                    style={{
                      color: "rgba(255,255,255,0.35)",
                      fontSize: 12,
                      fontFamily: "'Outfit',sans-serif",
                      marginTop: 1,
                    }}
                  >
                    {opt.desc}
                  </div>
                </div>
                <div
                  style={{
                    width: 18,
                    height: 18,
                    borderRadius: 9,
                    border:
                      visibility === opt.key
                        ? "none"
                        : "1.5px solid rgba(255,255,255,0.25)",
                    background:
                      visibility === opt.key
                        ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                        : "transparent",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    flexShrink: 0,
                  }}
                >
                  {visibility === opt.key && (
                    <div
                      style={{
                        width: 6,
                        height: 6,
                        borderRadius: 3,
                        background: "white",
                      }}
                    />
                  )}
                </div>
              </button>
            ))}
          </div>
        </div>

        {/* Schedule — single datetime picker, only private/unlisted */}
        {showSchedule && (
          <div style={{ padding: "16px 20px 0" }}>
            <span
              style={{
                color: "rgba(255,255,255,0.5)",
                fontSize: 11,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 600,
                textTransform: "uppercase",
                letterSpacing: 0.8,
                display: "block",
                marginBottom: 8,
              }}
            >
              Schedule (optional)
            </span>
            <div style={{ position: "relative" }}>
              <div
                style={{
                  position: "absolute",
                  left: 13,
                  top: "50%",
                  transform: "translateY(-50%)",
                  pointerEvents: "none",
                }}
              >
                <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                  <rect
                    x="1.5"
                    y="2.5"
                    width="13"
                    height="12"
                    rx="2"
                    stroke="rgba(139,92,246,0.6)"
                    strokeWidth="1.4"
                  />
                  <path
                    d="M5 1v3M11 1v3M1.5 6h13"
                    stroke="rgba(139,92,246,0.6)"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                  />
                  <circle cx="8" cy="10" r="1.2" fill="rgba(139,92,246,0.7)" />
                </svg>
              </div>
              <input
                type="datetime-local"
                value={scheduleDateTime}
                min={minDT}
                onChange={(e) => setScheduleDateTime(e.target.value)}
                style={{
                  width: "100%",
                  background: "rgba(255,255,255,0.05)",
                  border: `1px solid ${
                    schedInvalid ? "#EC4899" : "rgba(139,92,246,0.2)"
                  }`,
                  borderRadius: 12,
                  padding: "12px 14px 12px 40px",
                  color: scheduleDateTime ? "#F0EEFF" : "rgba(255,255,255,0.3)",
                  fontSize: 14,
                  fontFamily: "'Outfit',sans-serif",
                  outline: "none",
                  colorScheme: "dark",
                }}
              />
            </div>
            {schedInvalid && (
              <p
                style={{
                  color: "#EC4899",
                  fontSize: 12,
                  fontFamily: "'Outfit',sans-serif",
                  marginTop: 6,
                  marginBottom: 0,
                }}
              >
                Please choose a future date & time.
              </p>
            )}
          </div>
        )}

        {/* Location */}
        <div style={{ padding: "16px 20px 32px" }}>
          <span
            style={{
              color: "rgba(255,255,255,0.5)",
              fontSize: 11,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
              textTransform: "uppercase",
              letterSpacing: 0.8,
              display: "block",
              marginBottom: 8,
            }}
          >
            Location (optional)
          </span>
          <div style={{ position: "relative" }}>
            <svg
              width="16"
              height="16"
              viewBox="0 0 16 16"
              fill="none"
              style={{
                position: "absolute",
                left: 13,
                top: "50%",
                transform: "translateY(-50%)",
                pointerEvents: "none",
              }}
            >
              <path
                d="M8 1.5A4.5 4.5 0 0 1 12.5 6c0 3-4.5 8.5-4.5 8.5S3.5 9 3.5 6A4.5 4.5 0 0 1 8 1.5Z"
                stroke="rgba(255,255,255,0.35)"
                strokeWidth="1.4"
              />
              <circle
                cx="8"
                cy="6"
                r="1.5"
                stroke="rgba(255,255,255,0.35)"
                strokeWidth="1.3"
              />
            </svg>
            <input
              value={location}
              onChange={(e) => setLocation(e.target.value)}
              placeholder="Add a location…"
              style={{
                width: "100%",
                background: "rgba(255,255,255,0.05)",
                border: "1px solid rgba(139,92,246,0.15)",
                borderRadius: 12,
                padding: "12px 14px 12px 40px",
                color: "#F0EEFF",
                fontSize: 14,
                fontFamily: "'Outfit',sans-serif",
                outline: "none",
              }}
            />
          </div>
        </div>
      </div>
    </div>
  )
}

// ─── Sound Picker Screen ─────────────────────────────────────────────────────
const SOUND_SUGGESTIONS = [
  {
    id: 1,
    title: "Blinding Lights",
    artist: "The Weeknd",
    duration: "3:20",
    genre: "Pop",
  },
  {
    id: 2,
    title: "As It Was",
    artist: "Harry Styles",
    duration: "2:37",
    genre: "Pop",
  },
  {
    id: 3,
    title: "Levitating",
    artist: "Dua Lipa",
    duration: "3:23",
    genre: "Dance",
  },
  {
    id: 4,
    title: "Stay",
    artist: "The Kid LAROI & Justin Bieber",
    duration: "2:21",
    genre: "Pop",
  },
  {
    id: 5,
    title: "Industry Baby",
    artist: "Lil Nas X",
    duration: "3:32",
    genre: "Hip-Hop",
  },
  {
    id: 6,
    title: "Good 4 U",
    artist: "Olivia Rodrigo",
    duration: "2:58",
    genre: "Alt-Pop",
  },
  {
    id: 7,
    title: "Peaches",
    artist: "Justin Bieber ft. Daniel Caesar",
    duration: "3:18",
    genre: "R&B",
  },
  {
    id: 8,
    title: "Montero",
    artist: "Lil Nas X",
    duration: "2:17",
    genre: "Pop Rap",
  },
  {
    id: 9,
    title: "Bad Habits",
    artist: "Ed Sheeran",
    duration: "3:51",
    genre: "Dance Pop",
  },
  {
    id: 10,
    title: "Kiss Me More",
    artist: "Doja Cat ft. SZA",
    duration: "3:34",
    genre: "R&B",
  },
  { id: 11, title: "Butter", artist: "BTS", duration: "2:44", genre: "K-Pop" },
  {
    id: 12,
    title: "Heat Waves",
    artist: "Glass Animals",
    duration: "3:59",
    genre: "Indie",
  },
]
const SOUND_COLORS = [
  "#8B5CF6",
  "#EC4899",
  "#3B82F6",
  "#10B981",
  "#F59E0B",
  "#EF4444",
]

function SoundPickerScreen({
  onBack,
  onSave,
}: {
  onBack: () => void
  onSave: (track: { id: number title: string artist: string } | null) => void
}) {
  const [query, setQuery] = useState("")
  const [selected, setSelected] = useState<number | null>(null)
  const [playing, setPlaying] = useState<number | null>(null)

  const filtered = query.trim()
    ? SOUND_SUGGESTIONS.filter(
        (s) =>
          s.title.toLowerCase().includes(query.toLowerCase()) ||
          s.artist.toLowerCase().includes(query.toLowerCase()),
      )
    : SOUND_SUGGESTIONS

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#07070F",
        zIndex: 90,
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Header */}
      <div style={{ padding: "50px 16px 12px", flexShrink: 0 }}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 12,
            marginBottom: 14,
          }}
        >
          <button
            onClick={onBack}
            style={{
              width: 36,
              height: 36,
              borderRadius: 18,
              background: "rgba(255,255,255,0.07)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
              <path
                d="M12 3L6 9l6 6"
                stroke="white"
                strokeWidth="2.2"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </button>
          <span
            style={{
              flex: 1,
              color: "white",
              fontSize: 17,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
            }}
          >
            Add Sound
          </span>
          <button
            onClick={() => {
              const t = selected
                ? (SOUND_SUGGESTIONS.find((s) => s.id === selected) ?? null)
                : null
              onSave(t)
            }}
            style={{
              background: selected
                ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                : "rgba(255,255,255,0.08)",
              border: "none",
              borderRadius: 20,
              padding: "8px 18px",
              cursor: selected ? "pointer" : "default",
              transition: "background 0.2s",
            }}
          >
            <span
              style={{
                color: selected ? "white" : "rgba(255,255,255,0.35)",
                fontSize: 14,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 700,
              }}
            >
              Save
            </span>
          </button>
        </div>
        {/* Search bar */}
        <div style={{ position: "relative" }}>
          <svg
            width="16"
            height="16"
            viewBox="0 0 16 16"
            fill="none"
            style={{
              position: "absolute",
              left: 13,
              top: "50%",
              transform: "translateY(-50%)",
              pointerEvents: "none",
            }}
          >
            <circle
              cx="7"
              cy="7"
              r="5"
              stroke="rgba(255,255,255,0.35)"
              strokeWidth="1.5"
            />
            <path
              d="M11 11l3 3"
              stroke="rgba(255,255,255,0.35)"
              strokeWidth="1.5"
              strokeLinecap="round"
            />
          </svg>
          <input
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search songs, artists…"
            style={{
              width: "100%",
              background: "rgba(255,255,255,0.07)",
              border: "1px solid rgba(139,92,246,0.2)",
              borderRadius: 12,
              padding: "11px 14px 11px 38px",
              color: "#F0EEFF",
              fontSize: 14,
              fontFamily: "'Outfit',sans-serif",
              outline: "none",
              boxSizing: "border-box",
            }}
          />
          {query.length > 0 && (
            <button
              onClick={() => setQuery("")}
              style={{
                position: "absolute",
                right: 12,
                top: "50%",
                transform: "translateY(-50%)",
                background: "none",
                border: "none",
                cursor: "pointer",
                padding: 4,
                display: "flex",
                alignItems: "center",
              }}
            >
              <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                <path
                  d="M2 2l10 10M12 2L2 12"
                  stroke="rgba(255,255,255,0.4)"
                  strokeWidth="1.8"
                  strokeLinecap="round"
                />
              </svg>
            </button>
          )}
        </div>
      </div>

      {/* Remove sound option */}
      {selected !== null && (
        <button
          onClick={() => setSelected(null)}
          style={{
            margin: "0 16px 10px",
            display: "flex",
            alignItems: "center",
            gap: 10,
            padding: "10px 14px",
            background: "rgba(239,68,68,0.1)",
            border: "1px solid rgba(239,68,68,0.25)",
            borderRadius: 12,
            cursor: "pointer",
            flexShrink: 0,
          }}
        >
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
            <path
              d="M2 2l12 12M14 2L2 14"
              stroke="#EF4444"
              strokeWidth="1.8"
              strokeLinecap="round"
            />
          </svg>
          <span
            style={{
              color: "#EF4444",
              fontSize: 13,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
            }}
          >
            Remove sound
          </span>
        </button>
      )}

      {/* Section label */}
      <div style={{ padding: "0 16px 8px", flexShrink: 0 }}>
        <span
          style={{
            color: "rgba(255,255,255,0.4)",
            fontSize: 11,
            fontFamily: "'Outfit',sans-serif",
            fontWeight: 600,
            textTransform: "uppercase",
            letterSpacing: 0.8,
          }}
        >
          {query
            ? `${filtered.length} result${filtered.length !== 1 ? "s" : ""}`
            : "Trending Now"}
        </span>
      </div>

      {/* Track list */}
      <div style={{ flex: 1, overflowY: "auto" }}>
        {filtered.length === 0 ? (
          <div
            style={{
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              justifyContent: "center",
              height: 200,
              gap: 10,
            }}
          >
            <svg width="40" height="40" viewBox="0 0 40 40" fill="none">
              <circle
                cx="20"
                cy="20"
                r="18"
                stroke="rgba(255,255,255,0.1)"
                strokeWidth="2"
              />
              <path d="M16 14v12l10-6-10-6Z" fill="rgba(255,255,255,0.15)" />
            </svg>
            <span
              style={{
                color: "rgba(255,255,255,0.35)",
                fontSize: 14,
                fontFamily: "'Outfit',sans-serif",
              }}
            >
              No results for "{query}"
            </span>
          </div>
        ) : (
          filtered.map((track, i) => {
            const isSelected = selected === track.id
            const isPlaying = playing === track.id
            const color = SOUND_COLORS[i % SOUND_COLORS.length]
            return (
              <button
                key={track.id}
                onClick={() => setSelected(isSelected ? null : track.id)}
                style={{
                  width: "100%",
                  display: "flex",
                  alignItems: "center",
                  gap: 12,
                  padding: "11px 16px",
                  background: isSelected
                    ? "rgba(139,92,246,0.12)"
                    : "transparent",
                  border: "none",
                  borderBottom: "1px solid rgba(255,255,255,0.05)",
                  cursor: "pointer",
                  textAlign: "left",
                  transition: "background 0.12s",
                }}
              >
                {/* Album art placeholder */}
                <div
                  style={{
                    width: 46,
                    height: 46,
                    borderRadius: 10,
                    background: `linear-gradient(135deg,${color}88,${color}44)`,
                    border: `1px solid ${color}44`,
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    flexShrink: 0,
                    position: "relative",
                  }}
                >
                  <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                    <path
                      d="M7 13V6l9-2v7"
                      stroke={color}
                      strokeWidth="1.5"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                    />
                    <circle cx="5" cy="13" r="2" fill={color} />
                    <circle cx="14" cy="11" r="2" fill={color} />
                  </svg>
                  {isPlaying && (
                    <div
                      style={{
                        position: "absolute",
                        inset: 0,
                        borderRadius: 10,
                        border: `1.5px solid ${color}`,
                        animation: "pulseRing 1s ease-in-out infinite",
                      }}
                    />
                  )}
                </div>
                {/* Info */}
                <div style={{ flex: 1, minWidth: 0 }}>
                  <div
                    style={{
                      color: isSelected ? "white" : "rgba(255,255,255,0.85)",
                      fontSize: 14,
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 600,
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {track.title}
                  </div>
                  <div
                    style={{
                      color: "rgba(255,255,255,0.4)",
                      fontSize: 12,
                      fontFamily: "'Outfit',sans-serif",
                      marginTop: 2,
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      whiteSpace: "nowrap",
                    }}
                  >
                    {track.artist} · {track.genre}
                  </div>
                </div>
                {/* Duration + play + check */}
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 10,
                    flexShrink: 0,
                  }}
                >
                  <span
                    style={{
                      color: "rgba(255,255,255,0.3)",
                      fontSize: 12,
                      fontFamily: "'Outfit',sans-serif",
                    }}
                  >
                    {track.duration}
                  </span>
                  <button
                    onClick={(e) => {
                      e.stopPropagation()
                      setPlaying(isPlaying ? null : track.id)
                    }}
                    style={{
                      width: 32,
                      height: 32,
                      borderRadius: 16,
                      background: `rgba(${
                        isPlaying ? "139,92,246" : "255,255,255"
                      },0.1)`,
                      border: "none",
                      cursor: "pointer",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                    }}
                  >
                    {isPlaying ? (
                      <svg
                        width="12"
                        height="12"
                        viewBox="0 0 12 12"
                        fill="none"
                      >
                        <rect
                          x="1"
                          y="1"
                          width="4"
                          height="10"
                          rx="1"
                          fill="white"
                        />
                        <rect
                          x="7"
                          y="1"
                          width="4"
                          height="10"
                          rx="1"
                          fill="white"
                        />
                      </svg>
                    ) : (
                      <svg
                        width="12"
                        height="12"
                        viewBox="0 0 12 12"
                        fill="none"
                      >
                        <path d="M2 1l9 5-9 5V1Z" fill="white" />
                      </svg>
                    )}
                  </button>
                  <div
                    style={{
                      width: 22,
                      height: 22,
                      borderRadius: 11,
                      background: isSelected
                        ? "linear-gradient(135deg,#8B5CF6,#EC4899)"
                        : "rgba(255,255,255,0.08)",
                      border: isSelected
                        ? "none"
                        : "1.5px solid rgba(255,255,255,0.2)",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      flexShrink: 0,
                      transition: "all 0.15s",
                    }}
                  >
                    {isSelected && (
                      <svg
                        width="10"
                        height="10"
                        viewBox="0 0 10 10"
                        fill="none"
                      >
                        <path
                          d="M1 5l3 3 5-6"
                          stroke="white"
                          strokeWidth="1.8"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                        />
                      </svg>
                    )}
                  </div>
                </div>
              </button>
            )
          })
        )}
        <div style={{ height: 40 }} />
      </div>
    </div>
  )
}

// ─── Preview Screen ───────────────────────────────────────────────────────────
type TextItem = { id: number text: string color: string x: number y: number }

function PreviewScreen({
  mode,
  elapsed,
  onRetake,
  onPost,
}: {
  mode: string
  elapsed: number
  onRetake: () => void
  onPost: () => void
}) {
  const isVideo = mode !== "photo"
  const [showDetails, setShowDetails] = useState(false)
  const [showSound, setShowSound] = useState(false)
  const [selectedSound, setSelectedSound] = useState<{
    id: number
    title: string
    artist: string
  } | null>(null)
  const [showCrop, setShowCrop] = useState(false)
  const [cropStart, setCropStart] = useState(0)
  const [cropEnd, setCropEnd] = useState(1)
  const [tool, setTool] = useState<"none" | "text" | "draw">("none")
  const [drawColor, setDrawColor] = useState("#ffffff")
  const [muted, setMuted] = useState(false)

  // Text items on canvas
  const [texts, setTexts] = useState<TextItem[]>([])
  const [typing, setTyping] = useState(false)
  const [draftText, setDraftText] = useState("")
  const [draftColor, setDraftColor] = useState("#ffffff")
  const [draftPos, setDraftPos] = useState({ x: 50, y: 45 })

  // Drag state
  const [draggingId, setDraggingId] = useState<number | null>(null)
  const [overBin, setOverBin] = useState(false)
  const dragOrigin = useRef<{
    mx: number
    my: number
    ox: number
    oy: number
  } | null>(null)
  const canvasRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const nextId = useRef(1)

  // Draw undo/redo — store stroke lists
  const [drawStrokes, setDrawStrokes] = useState<{ x: number y: number }[][]>(
    [],
  )
  const [redoStack, setRedoStack] = useState<{ x: number y: number }[][]>([])
  const currentStroke = useRef<{ x: number y: number }[]>([])
  const svgRef = useRef<SVGSVGElement>(null)
  const isDrawing = useRef(false)

  const COLORS = [
    "#ffffff",
    "#000000",
    "#FF3B3B",
    "#FF9F0A",
    "#FFD60A",
    "#34C759",
    "#0A84FF",
    "#BF5AF2",
    "#FF2D55",
    "#AC8E68",
  ]

  // Place text on canvas tap
  function onCanvasTap(e: React.PointerEvent) {
    if (tool !== "text" || typing) return
    const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
    setDraftPos({
      x: ((e.clientX - rect.left) / rect.width) * 100,
      y: ((e.clientY - rect.top) / rect.height) * 100,
    })
    setDraftText("")
    setTyping(true)
    setTimeout(() => inputRef.current?.focus(), 30)
  }

  function commitText() {
    if (draftText.trim()) {
      setTexts((ts) => [
        ...ts,
        {
          id: nextId.current++,
          text: draftText.trim(),
          color: draftColor,
          x: draftPos.x,
          y: draftPos.y,
        },
      ])
    }
    setTyping(false)
    setDraftText("")
  }

  // Drag text items
  function onItemPointerDown(e: React.PointerEvent, id: number) {
    e.stopPropagation()
    const item = texts.find((t) => t.id === id)!
    dragOrigin.current = {
      mx: e.clientX,
      my: e.clientY,
      ox: item.x,
      oy: item.y,
    }
    setDraggingId(id)
    ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  }
  function onItemPointerMove(e: React.PointerEvent) {
    if (draggingId === null || !dragOrigin.current || !canvasRef.current) return
    const rect = canvasRef.current.getBoundingClientRect()
    const nx = Math.max(
      5,
      Math.min(
        95,
        dragOrigin.current.ox +
          ((e.clientX - dragOrigin.current.mx) / rect.width) * 100,
      ),
    )
    const ny = Math.max(
      5,
      Math.min(
        95,
        dragOrigin.current.oy +
          ((e.clientY - dragOrigin.current.my) / rect.height) * 100,
      ),
    )
    setTexts((ts) =>
      ts.map((t) => (t.id === draggingId ? { ...t, x: nx, y: ny } : t)),
    )
    // Check if over bin zone (bottom center)
    const binY = rect.bottom - 80
    const binX = rect.left + rect.width / 2
    setOverBin(e.clientY > binY && Math.abs(e.clientX - binX) < 50)
  }
  function onItemPointerUp() {
    if (overBin && draggingId !== null)
      setTexts((ts) => ts.filter((t) => t.id !== draggingId))
    setDraggingId(null)
    setOverBin(false)
    dragOrigin.current = null
  }

  // Draw on SVG
  function getCanvasXY(e: React.PointerEvent) {
    const rect = svgRef.current!.getBoundingClientRect()
    return { x: e.clientX - rect.left, y: e.clientY - rect.top }
  }
  function onDrawStart(e: React.PointerEvent) {
    if (tool !== "draw") return
    isDrawing.current = true
    currentStroke.current = [getCanvasXY(e)]
    ;(e.currentTarget as Element).setPointerCapture(e.pointerId)
  }
  function onDrawMove(e: React.PointerEvent) {
    if (!isDrawing.current || tool !== "draw") return
    currentStroke.current = [...currentStroke.current, getCanvasXY(e)]
    setDrawStrokes((s) => [...s.slice(0, -1), currentStroke.current]) // live update last stroke
  }
  function onDrawEnd() {
    if (!isDrawing.current) return
    isDrawing.current = false
    if (currentStroke.current.length > 1) {
      setDrawStrokes((s) => {
        const last = s[s.length - 1]
        if (last === currentStroke.current) return s
        return [...s, currentStroke.current]
      })
      setRedoStack([])
    }
    currentStroke.current = []
  }
  function strokeToD(pts: { x: number y: number }[]) {
    if (pts.length < 2) return ""
    return pts
      .map(
        (p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`,
      )
      .join(" ")
  }

  if (showDetails)
    return (
      <AddDetailsScreen
        isVideo={isVideo}
        onBack={() => setShowDetails(false)}
        onPost={onPost}
      />
    )
  if (showSound)
    return (
      <SoundPickerScreen
        onBack={() => setShowSound(false)}
        onSave={(t) => {
          setSelectedSound(t)
          setShowSound(false)
        }}
      />
    )

  const activeColor = tool === "draw" ? drawColor : draftColor
  const setActiveColor = tool === "draw" ? setDrawColor : setDraftColor

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#000",
        zIndex: 60,
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* ── Canvas ── */}
      <div
        ref={canvasRef}
        onPointerDown={(e) => {
          onCanvasTap(e)
          onDrawStart(e)
        }}
        onPointerMove={(e) => {
          onItemPointerMove(e)
          onDrawMove(e)
        }}
        onPointerUp={(e) => {
          onItemPointerUp()
          onDrawEnd()
        }}
        style={{
          flex: 1,
          position: "relative",
          background:
            "linear-gradient(160deg,#1a0533 0%,#07070F 55%,#12002a 100%)",
          overflow: "hidden",
          cursor:
            tool === "text"
              ? "crosshair"
              : tool === "draw"
                ? "crosshair"
                : "default",
          touchAction: "none",
        }}
      >
        {/* Media fill */}
        <div
          style={{
            position: "absolute",
            inset: 0,
            background:
              "radial-gradient(ellipse 80% 70% at 50% 40%, rgba(139,92,246,0.18) 0%, transparent 70%)",
            pointerEvents: "none",
          }}
        />

        {/* Video play icon */}
        {isVideo && tool === "none" && (
          <div
            style={{
              position: "absolute",
              inset: 0,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              pointerEvents: "none",
            }}
          >
            <div
              style={{
                width: 64,
                height: 64,
                borderRadius: 32,
                background: "rgba(255,255,255,0.13)",
                border: "2px solid rgba(255,255,255,0.3)",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              <svg width="24" height="24" viewBox="0 0 24 24" fill="none">
                <path d="M7 5l13 7-13 7V5Z" fill="white" />
              </svg>
            </div>
          </div>
        )}

        {/* Draw SVG layer */}
        <svg
          ref={svgRef}
          style={{
            position: "absolute",
            inset: 0,
            width: "100%",
            height: "100%",
            pointerEvents: tool === "draw" ? "all" : "none",
          }}
        >
          {drawStrokes.map((pts, i) => (
            <path
              key={i}
              d={strokeToD(pts)}
              stroke={drawColor}
              strokeWidth="3.5"
              fill="none"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          ))}
        </svg>

        {/* Text items */}
        {texts.map((item) => (
          <div
            key={item.id}
            onPointerDown={(e) => onItemPointerDown(e, item.id)}
            onPointerMove={onItemPointerMove}
            onPointerUp={onItemPointerUp}
            style={{
              position: "absolute",
              left: `${item.x}%`,
              top: `${item.y}%`,
              transform: "translate(-50%,-50%)",
              color: item.color,
              fontSize: 22,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
              textShadow: "0 1px 8px rgba(0,0,0,0.85)",
              cursor: "grab",
              userSelect: "none",
              whiteSpace: "pre-wrap",
              textAlign: "center",
              maxWidth: "80%",
              padding: "4px 8px",
              borderRadius: 6,
              background:
                draggingId === item.id
                  ? "rgba(255,255,255,0.1)"
                  : "transparent",
              outline:
                draggingId === item.id
                  ? "1.5px dashed rgba(255,255,255,0.4)"
                  : "none",
              zIndex: 10,
            }}
          >
            {item.text}
          </div>
        ))}

        {/* In-place text cursor / input — appears center when typing */}
        {typing && (
          <div
            style={{
              position: "absolute",
              left: `${draftPos.x}%`,
              top: `${draftPos.y}%`,
              transform: "translate(-50%,-50%)",
              zIndex: 20,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <input
              ref={inputRef}
              value={draftText}
              onChange={(e) => setDraftText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") commitText()
                if (e.key === "Escape") {
                  setTyping(false)
                  setDraftText("")
                }
              }}
              onBlur={commitText}
              placeholder="| Type here…"
              style={{
                background: "transparent",
                border: "none",
                outline: "none",
                color: draftColor,
                fontSize: 22,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 700,
                textShadow: "0 1px 8px rgba(0,0,0,0.85)",
                textAlign: "center",
                caretColor: draftColor,
                minWidth: 160,
                width: "auto",
              }}
            />
          </div>
        )}

        {/* Bin zone — shows when dragging a text item */}
        {draggingId !== null && (
          <div
            style={{
              position: "absolute",
              bottom: 24,
              left: "50%",
              transform: "translateX(-50%)",
              width: 56,
              height: 56,
              borderRadius: 28,
              background: overBin ? "rgba(239,68,68,0.75)" : "rgba(0,0,0,0.55)",
              border: overBin
                ? "2px solid #EF4444"
                : "2px solid rgba(255,255,255,0.25)",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              transition: "background 0.12s, border 0.12s",
              backdropFilter: "blur(10px)",
              pointerEvents: "none",
              zIndex: 30,
            }}
          >
            <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
              <path
                d="M4 6h14M8 6V4h6v2M9 10v6M13 10v6M5 6l1 12h10L17 6"
                stroke={overBin ? "white" : "rgba(255,255,255,0.7)"}
                strokeWidth="1.7"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </div>
        )}

        {/* ── Top bar: back left, tool-specific controls center/right ── */}
        <div
          style={{
            position: "absolute",
            top: 0,
            left: 0,
            right: 0,
            padding: "50px 14px 12px",
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            zIndex: 20,
          }}
        >
          {/* Left — back or Done */}
          {tool !== "none" ? (
            <button
              onClick={() => {
                setTool("none")
                setTyping(false)
              }}
              style={{
                background: "rgba(0,0,0,0.5)",
                border: "none",
                borderRadius: 20,
                padding: "7px 14px",
                cursor: "pointer",
                backdropFilter: "blur(8px)",
              }}
            >
              <span
                style={{
                  color: "white",
                  fontSize: 14,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 600,
                }}
              >
                Done
              </span>
            </button>
          ) : (
            <button
              onClick={onRetake}
              style={{
                width: 36,
                height: 36,
                borderRadius: 18,
                background: "rgba(0,0,0,0.5)",
                border: "none",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                backdropFilter: "blur(8px)",
              }}
            >
              <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                <path
                  d="M2 2l14 14M16 2L2 16"
                  stroke="white"
                  strokeWidth="2.2"
                  strokeLinecap="round"
                />
              </svg>
            </button>
          )}

          {/* Center — undo/redo shown in draw mode */}
          {tool === "draw" && (
            <div style={{ display: "flex", gap: 10 }}>
              <button
                onClick={() => {
                  if (drawStrokes.length === 0) return
                  setRedoStack((r) => [
                    drawStrokes[drawStrokes.length - 1],
                    ...r,
                  ])
                  setDrawStrokes((s) => s.slice(0, -1))
                }}
                style={{
                  width: 38,
                  height: 38,
                  borderRadius: 19,
                  background: "rgba(0,0,0,0.5)",
                  border: "none",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  backdropFilter: "blur(8px)",
                  opacity: drawStrokes.length ? 1 : 0.35,
                }}
              >
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <path
                    d="M3 8a6 6 0 1 1 1.5 4"
                    stroke="white"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                  />
                  <path
                    d="M3 4v4h4"
                    stroke="white"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </button>
              <button
                onClick={() => {
                  if (redoStack.length === 0) return
                  setDrawStrokes((s) => [...s, redoStack[0]])
                  setRedoStack((r) => r.slice(1))
                }}
                style={{
                  width: 38,
                  height: 38,
                  borderRadius: 19,
                  background: "rgba(0,0,0,0.5)",
                  border: "none",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  backdropFilter: "blur(8px)",
                  opacity: redoStack.length ? 1 : 0.35,
                }}
              >
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <path
                    d="M15 8a6 6 0 1 0-1.5 4"
                    stroke="white"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                  />
                  <path
                    d="M15 4v4h-4"
                    stroke="white"
                    strokeWidth="1.8"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  />
                </svg>
              </button>
            </div>
          )}

          {/* Right — tool buttons (hide T and mute when draw active; hide pencil/mute when text active) */}
          <div style={{ display: "flex", gap: 10, alignItems: "center" }}>
            {tool !== "draw" && (
              <button
                onClick={() => {
                  setTool((t) => (t === "text" ? "none" : "text"))
                  setTyping(false)
                }}
                style={{
                  width: 42,
                  height: 42,
                  borderRadius: 21,
                  background:
                    tool === "text"
                      ? "rgba(139,92,246,0.6)"
                      : "rgba(0,0,0,0.5)",
                  border: tool === "text" ? "1.5px solid #8B5CF6" : "none",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  backdropFilter: "blur(10px)",
                }}
              >
                <span
                  style={{
                    color: "white",
                    fontSize: 19,
                    fontFamily: "'Outfit',sans-serif",
                    fontWeight: 800,
                    lineHeight: 1,
                  }}
                >
                  T
                </span>
              </button>
            )}
            <button
              onClick={() => setTool((t) => (t === "draw" ? "none" : "draw"))}
              style={{
                width: 42,
                height: 42,
                borderRadius: 21,
                background:
                  tool === "draw" ? "rgba(139,92,246,0.6)" : "rgba(0,0,0,0.5)",
                border: tool === "draw" ? "1.5px solid #8B5CF6" : "none",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                backdropFilter: "blur(10px)",
              }}
            >
              <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                <path
                  d="M14 2l4 4-10 12H4v-4L14 2Z"
                  stroke="white"
                  strokeWidth="1.5"
                  strokeLinejoin="round"
                />
                <path d="M12 4l4 4" stroke="white" strokeWidth="1.3" />
              </svg>
            </button>
            {tool !== "draw" && isVideo && (
              <button
                onClick={() => setMuted((m) => !m)}
                style={{
                  width: 42,
                  height: 42,
                  borderRadius: 21,
                  background: "rgba(0,0,0,0.5)",
                  border: "none",
                  cursor: "pointer",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  backdropFilter: "blur(10px)",
                }}
              >
                {muted ? (
                  <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                    <path d="M6 8H3v6h3l5 4V4L6 8Z" fill="white" />
                    <line
                      x1="15"
                      y1="8"
                      x2="21"
                      y2="14"
                      stroke="white"
                      strokeWidth="2"
                      strokeLinecap="round"
                    />
                    <line
                      x1="21"
                      y1="8"
                      x2="15"
                      y2="14"
                      stroke="white"
                      strokeWidth="2"
                      strokeLinecap="round"
                    />
                  </svg>
                ) : (
                  <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                    <path d="M6 8H3v6h3l5 4V4L6 8Z" fill="white" />
                    <path
                      d="M15 8a4 4 0 0 1 0 6"
                      stroke="white"
                      strokeWidth="1.8"
                      strokeLinecap="round"
                    />
                    <path
                      d="M17.5 6a7 7 0 0 1 0 10"
                      stroke="white"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                  </svg>
                )}
              </button>
            )}
          </div>
        </div>

        {/* ── Color picker strip — shown when text or draw tool active ── */}
        {tool !== "none" && (
          <div
            style={{
              position: "absolute",
              left: "50%",
              transform: "translateX(-50%)",
              bottom: tool === "text" ? 80 : 24,
              display: "flex",
              gap: 8,
              background: "rgba(0,0,0,0.5)",
              borderRadius: 28,
              padding: "8px 12px",
              backdropFilter: "blur(12px)",
              zIndex: 20,
            }}
          >
            {COLORS.map((c) => (
              <button
                key={c}
                onClick={() => setActiveColor(c)}
                style={{
                  width: 28,
                  height: 28,
                  borderRadius: 14,
                  background: c,
                  border:
                    activeColor === c
                      ? "3px solid white"
                      : "2px solid rgba(255,255,255,0.2)",
                  cursor: "pointer",
                  padding: 0,
                  flexShrink: 0,
                  transform: activeColor === c ? "scale(1.18)" : "scale(1)",
                  transition: "transform 0.12s, border 0.12s",
                }}
              />
            ))}
          </div>
        )}

        {/* ── Add Sound — shown only in default mode ── */}
        {tool === "none" && (
          <div
            style={{
              position: "absolute",
              bottom: 16,
              left: "50%",
              transform: "translateX(-50%)",
            }}
          >
            <button
              onClick={() => setShowSound(true)}
              style={{
                display: "flex",
                alignItems: "center",
                gap: 7,
                background: selectedSound
                  ? "rgba(139,92,246,0.45)"
                  : "rgba(0,0,0,0.48)",
                borderRadius: 24,
                padding: "9px 20px",
                border: selectedSound
                  ? "1px solid rgba(139,92,246,0.6)"
                  : "1px solid rgba(255,255,255,0.14)",
                cursor: "pointer",
                backdropFilter: "blur(10px)",
                whiteSpace: "nowrap",
                maxWidth: 240,
                transition: "all 0.2s",
              }}
            >
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                <path
                  d="M6 12V4l8-2v8"
                  stroke="white"
                  strokeWidth="1.6"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
                <circle cx="4" cy="12" r="2" fill="white" />
                <circle cx="12" cy="10" r="2" fill="white" />
              </svg>
              <span
                style={{
                  color: "white",
                  fontSize: 13,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 600,
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  whiteSpace: "nowrap",
                }}
              >
                {selectedSound
                  ? `${selectedSound.title} · ${selectedSound.artist}`
                  : "Add Sound"}
              </span>
              {selectedSound && (
                <button
                  onClick={(e) => {
                    e.stopPropagation()
                    setSelectedSound(null)
                  }}
                  style={{
                    background: "none",
                    border: "none",
                    cursor: "pointer",
                    padding: 0,
                    display: "flex",
                    alignItems: "center",
                    marginLeft: 2,
                  }}
                >
                  <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
                    <path
                      d="M1 1l10 10M11 1L1 11"
                      stroke="rgba(255,255,255,0.6)"
                      strokeWidth="1.6"
                      strokeLinecap="round"
                    />
                  </svg>
                </button>
              )}
            </button>
          </div>
        )}

        {/* Mode badge */}
        <div
          style={{
            position: "absolute",
            top: 110,
            left: 14,
            background: "rgba(0,0,0,0.5)",
            borderRadius: 8,
            padding: "4px 10px",
            backdropFilter: "blur(8px)",
          }}
        >
          <span
            style={{
              color: "rgba(255,255,255,0.7)",
              fontSize: 11,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
            }}
          >
            {mode === "photo" ? "📷 Photo" : `🎬 ${elapsed}s`}
          </span>
        </div>
      </div>

      {/* ── Bottom bar ── */}
      <div
        style={{
          background: "#07070F",
          padding: "12px 20px 40px",
          flexShrink: 0,
        }}
      >
        {/* Crop panel — video only */}
        {isVideo && showCrop && (
          <div style={{ marginBottom: 14 }}>
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "center",
                marginBottom: 8,
              }}
            >
              <span
                style={{
                  color: "rgba(255,255,255,0.55)",
                  fontSize: 12,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 600,
                  textTransform: "uppercase",
                  letterSpacing: 0.8,
                }}
              >
                Trim Video
              </span>
              <div style={{ display: "flex", gap: 8 }}>
                <span
                  style={{
                    color: "#A78BFA",
                    fontSize: 12,
                    fontFamily: "'Outfit',sans-serif",
                    fontWeight: 600,
                  }}
                >
                  {(cropStart * elapsed).toFixed(1)}s
                </span>
                <span
                  style={{
                    color: "rgba(255,255,255,0.3)",
                    fontSize: 12,
                    fontFamily: "'Outfit',sans-serif",
                  }}
                >
                  →
                </span>
                <span
                  style={{
                    color: "#A78BFA",
                    fontSize: 12,
                    fontFamily: "'Outfit',sans-serif",
                    fontWeight: 600,
                  }}
                >
                  {(cropEnd * elapsed).toFixed(1)}s
                </span>
              </div>
            </div>
            {/* Timeline bar with two handles */}
            <div
              style={{
                position: "relative",
                height: 44,
                display: "flex",
                alignItems: "center",
              }}
            >
              {/* Track background */}
              <div
                style={{
                  position: "absolute",
                  left: 0,
                  right: 0,
                  height: 6,
                  borderRadius: 3,
                  background: "rgba(255,255,255,0.1)",
                }}
              />
              {/* Selected range highlight */}
              <div
                style={{
                  position: "absolute",
                  left: `${cropStart * 100}%`,
                  right: `${(1 - cropEnd) * 100}%`,
                  height: 6,
                  borderRadius: 3,
                  background: "linear-gradient(90deg,#8B5CF6,#EC4899)",
                }}
              />
              {/* Left handle */}
              <input
                type="range"
                min={0}
                max={100}
                value={Math.round(cropStart * 100)}
                onChange={(e) => {
                  const v = Math.min(
                    Number(e.target.value) / 100,
                    cropEnd - 0.05,
                  )
                  setCropStart(v)
                }}
                style={{
                  position: "absolute",
                  left: 0,
                  right: 0,
                  width: "100%",
                  opacity: 0,
                  cursor: "ew-resize",
                  height: 44,
                  zIndex: 2,
                }}
              />
              {/* Left thumb */}
              <div
                style={{
                  position: "absolute",
                  left: `${cropStart * 100}%`,
                  transform: "translateX(-50%)",
                  width: 22,
                  height: 36,
                  borderRadius: 6,
                  background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  pointerEvents: "none",
                  zIndex: 1,
                  boxShadow: "0 2px 8px rgba(139,92,246,0.5)",
                }}
              >
                <svg width="8" height="14" viewBox="0 0 8 14" fill="none">
                  <path
                    d="M3 1v12M5 1v12"
                    stroke="white"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                  />
                </svg>
              </div>
              {/* Right handle */}
              <input
                type="range"
                min={0}
                max={100}
                value={Math.round(cropEnd * 100)}
                onChange={(e) => {
                  const v = Math.max(
                    Number(e.target.value) / 100,
                    cropStart + 0.05,
                  )
                  setCropEnd(v)
                }}
                style={{
                  position: "absolute",
                  left: 0,
                  right: 0,
                  width: "100%",
                  opacity: 0,
                  cursor: "ew-resize",
                  height: 44,
                  zIndex: 3,
                }}
              />
              {/* Right thumb */}
              <div
                style={{
                  position: "absolute",
                  left: `${cropEnd * 100}%`,
                  transform: "translateX(-50%)",
                  width: 22,
                  height: 36,
                  borderRadius: 6,
                  background: "linear-gradient(135deg,#8B5CF6,#EC4899)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  pointerEvents: "none",
                  zIndex: 1,
                  boxShadow: "0 2px 8px rgba(139,92,246,0.5)",
                }}
              >
                <svg width="8" height="14" viewBox="0 0 8 14" fill="none">
                  <path
                    d="M3 1v12M5 1v12"
                    stroke="white"
                    strokeWidth="1.4"
                    strokeLinecap="round"
                  />
                </svg>
              </div>
            </div>
          </div>
        )}

        <div style={{ display: "flex", gap: 10, alignItems: "center" }}>
          <button
            onClick={onRetake}
            style={{
              flex: 1,
              padding: "14px 0",
              borderRadius: 14,
              background: "rgba(255,255,255,0.08)",
              border: "1px solid rgba(255,255,255,0.12)",
              color: "white",
              fontSize: 15,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
              cursor: "pointer",
            }}
          >
            Retake
          </button>

          {/* Crop icon — video only */}
          {isVideo && (
            <button
              onClick={() => setShowCrop((c) => !c)}
              style={{
                width: 50,
                height: 50,
                borderRadius: 14,
                background: showCrop
                  ? "rgba(139,92,246,0.35)"
                  : "rgba(255,255,255,0.08)",
                border: showCrop
                  ? "1.5px solid #8B5CF6"
                  : "1px solid rgba(255,255,255,0.12)",
                cursor: "pointer",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                flexShrink: 0,
              }}
            >
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                <path
                  d="M5 1v16h16"
                  stroke={showCrop ? "#A78BFA" : "rgba(255,255,255,0.7)"}
                  strokeWidth="1.8"
                  strokeLinecap="round"
                />
                <path
                  d="M1 5h16v16"
                  stroke={showCrop ? "#EC4899" : "rgba(255,255,255,0.7)"}
                  strokeWidth="1.8"
                  strokeLinecap="round"
                />
              </svg>
            </button>
          )}

          <button
            onClick={() => setShowDetails(true)}
            style={{
              flex: 2,
              padding: "14px 0",
              borderRadius: 14,
              background: "linear-gradient(135deg,#8B5CF6 0%,#EC4899 100%)",
              border: "none",
              color: "white",
              fontSize: 15,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              gap: 6,
            }}
          >
            Next{" "}
            <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
              <path
                d="M6 3l5 5-5 5"
                stroke="white"
                strokeWidth="2.2"
                strokeLinecap="round"
                strokeLinejoin="round"
              />
            </svg>
          </button>
        </div>
      </div>
    </div>
  )
}

// ─── Live Setup Screen ────────────────────────────────────────────────────────
// Shown when user taps "Live" tab in the Create camera bar.

const ALL_TITLE_SUGGESTIONS = [
  "Vibing with good music 🎵",
  "Late night talk sesh 🌙",
  "Let's chat & chill ☕",
  "Gaming with the squad 🎮",
  "Cooking something special 🍳",
  "Dance battle time 💃",
  "Story time! 📖",
  "Q&A — ask me anything",
  "Workout with me 💪",
  "Art session live 🎨",
  "Road trip vibes 🚗",
  "Study with me 📚",
  "Reacting to everything 😂",
  "Behind the scenes 🎬",
  "Morning routine live ☀️",
  "Night out stream 🌃",
  "Music production live 🎹",
  "Freestyle rap session 🎤",
  "Book club live 📕",
  "Travel diary live ✈️",
  "Comedy hour 😆",
  "Fashion haul stream 👗",
  "Tech talk & reviews 💻",
  "Meditation & relaxation 🧘",
  "Just hanging out 👋",
  "Fan appreciation stream 💜",
  "Big announcement coming…",
  "Surprise stream!",
]

function pickRandomSuggestions(n = 5) {
  const shuffled = [...ALL_TITLE_SUGGESTIONS].sort(() => Math.random() - 0.5)
  return shuffled.slice(0, n)
}

const LIVE_BANNERS = [
  "https://images.unsplash.com/photo-1516450360452-9312f5e86fc7?w=500&h=280&fit=crop",
  "https://images.unsplash.com/photo-1493225457124-a3eb161ffa5f?w=500&h=280&fit=crop",
  "https://images.unsplash.com/photo-1598488035139-bdbb2231ce04?w=500&h=280&fit=crop",
  "https://images.unsplash.com/photo-1470225620780-dba8ba36b745?w=500&h=280&fit=crop",
  "https://images.unsplash.com/photo-1511671782779-c97d3d27a1d4?w=500&h=280&fit=crop",
  "https://images.unsplash.com/photo-1540575467063-178a50c2df87?w=500&h=280&fit=crop",
]

// ─── Seat Arrangement Screen ───────────────────────────────────────────────────
type SeatPos = { id: number x: number y: number }
type LayoutKey = "rows" | "circle" | "arc" | "grid"

const SEAT_D = 54
const SEAT_R = SEAT_D / 2
const CANVAS_W = 320 // fallback; actual width passed per call

function calcSeatLayout(
  layout: LayoutKey,
  count: number,
  canvasW = CANVAS_W,
): { seats: SeatPos[] canvasH: number } {
  if (layout === "rows" || layout === "grid") {
    const cols = count <= 3 ? count : count <= 24 ? 4 : 5
    const padH = 16
    const usableW = canvasW - padH * 2
    const cellW = usableW / cols
    const rowH = SEAT_D + 16 // reduced gap
    const startY = 28
    return {
      seats: Array.from({ length: count }, (_, i) => ({
        id: i,
        x: padH + (i % cols) * cellW + cellW / 2,
        y: startY + SEAT_R + Math.floor(i / cols) * rowH,
      })),
      canvasH: startY + Math.ceil(count / cols) * rowH + 24,
    }
  }

  if (layout === "circle") {
    // Concentric rings: center + ring 1 (6) + ring 2 (12) + ring 3 (18) + ring 4 (24)
    const RING_CAP = [1, 6, 12, 18, 24]
    const RING_R = [0, 78, 148, 220, 292]
    const cx = CANVAS_W / 2
    const seats: SeatPos[] = []
    let id = 0
    let remaining = count
    let maxR = 0
    for (let r = 0; r < RING_CAP.length && remaining > 0; r++) {
      const n = Math.min(remaining, RING_CAP[r])
      const R = RING_R[r]
      maxR = Math.max(maxR, R)
      if (r === 0) {
        seats.push({ id: id++, x: cx, y: 0 })
      } else {
        for (let j = 0; j < n; j++) {
          const a = (j / n) * 2 * Math.PI - Math.PI / 2
          seats.push({ id: id++, x: cx + R * Math.cos(a), y: R * Math.sin(a) })
        }
      }
      remaining -= n
    }
    const pad = SEAT_R + 32
    seats.forEach((s) => {
      s.y += maxR + pad
    })
    return { seats, canvasH: maxR * 2 + pad * 2 }
  }

  if (layout === "arc") {
    // Fan: host at top center, seats fan downward in expanding arcs
    const cx = CANVAS_W / 2
    const hostY = SEAT_R + 20
    const seats: SeatPos[] = [{ id: 0, x: cx, y: hostY }]
    let id = 1
    let remaining = count - 1
    let arcIdx = 0
    while (remaining > 0) {
      const inArc = Math.min(remaining, 5 + arcIdx * 2)
      const R = 88 + arcIdx * 76
      const span = Math.min(1.55, 0.85 + arcIdx * 0.18)
      for (let j = 0; j < inArc; j++) {
        const t = inArc === 1 ? 0 : (j / (inArc - 1)) * 2 - 1
        const angle = t * span
        seats.push({
          id: id++,
          x: cx + R * Math.sin(angle),
          y: hostY + R * Math.cos(angle) * 0.68,
        })
        remaining--
      }
      arcIdx++
    }
    const maxY = Math.max(...seats.map((s) => s.y))
    return { seats, canvasH: maxY + SEAT_R + 36 }
  }

  return { seats: [], canvasH: 300 }
}

type LiveRoomData = {
  layout: LayoutKey
  totalSeats: number
  hostId: number
  isVideo: boolean
  title: string
}

function SeatArrangeScreen({
  totalSeats,
  onBack,
  onGoLive,
}: {
  totalSeats: number
  onBack: () => void
  onGoLive: (d: LiveRoomData) => void
}) {
  const N = Math.max(1, Math.min(totalSeats, 35))
  const cw = typeof window !== "undefined" ? window.innerWidth : CANVAS_W
  const initLayout = calcSeatLayout("rows", N, cw)
  const [positions, setPositions] = useState<SeatPos[]>(initLayout.seats)
  const [canvasH] = useState(initLayout.canvasH)
  const [hostId, setHostId] = useState(0)
  const dragInfo = useRef<{
    seatId: number
    startPx: number
    startPy: number
    origX: number
    origY: number
  } | null>(null)
  const [draggingId, setDraggingId] = useState<number | null>(null)

  function onSeatPointerDown(
    e: React.PointerEvent<HTMLDivElement>,
    seatId: number,
  ) {
    e.preventDefault()
    e.stopPropagation()
    ;(e.currentTarget as HTMLDivElement).setPointerCapture(e.pointerId)
    const pos = positions.find((p) => p.id === seatId)!
    dragInfo.current = {
      seatId,
      startPx: e.clientX,
      startPy: e.clientY,
      origX: pos.x,
      origY: pos.y,
    }
    setDraggingId(seatId)
  }

  function onSeatPointerMove(e: React.PointerEvent<HTMLDivElement>) {
    if (!dragInfo.current) return
    const { seatId, startPx, startPy, origX, origY } = dragInfo.current
    const dx = e.clientX - startPx
    const dy = e.clientY - startPy
    setPositions((prev) =>
      prev.map((p) =>
        p.id === seatId
          ? {
              ...p,
              x: Math.max(SEAT_R + 4, Math.min(cw - SEAT_R - 4, origX + dx)),
              y: Math.max(SEAT_R + 4, origY + dy),
            }
          : p,
      ),
    )
  }

  function onSeatPointerUp(
    e: React.PointerEvent<HTMLDivElement>,
    seatId: number,
  ) {
    const moved = dragInfo.current
      ? Math.abs(e.clientX - dragInfo.current.startPx) < 6 &&
        Math.abs(e.clientY - dragInfo.current.startPy) < 6
      : false
    if (moved) setHostId(seatId)
    dragInfo.current = null
    setDraggingId(null)
  }

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background:
          "linear-gradient(170deg,#0B0818 0%,#110D25 55%,#080810 100%)",
        zIndex: 80,
        display: "flex",
        flexDirection: "column",
      }}
    >
      <div
        style={{
          position: "absolute",
          top: -40,
          left: "50%",
          transform: "translateX(-50%)",
          width: 320,
          height: 320,
          background:
            "radial-gradient(circle,rgba(139,92,246,0.13) 0%,transparent 65%)",
          pointerEvents: "none",
        }}
      />

      {/* Header */}
      <div
        style={{
          position: "relative",
          zIndex: 2,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "52px 18px 10px",
          flexShrink: 0,
        }}
      >
        <button
          onClick={onBack}
          style={{
            width: 40,
            height: 40,
            borderRadius: 20,
            background: "rgba(255,255,255,0.07)",
            border: "1px solid rgba(255,255,255,0.09)",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <path
              d="M11 4L6 9l5 5"
              stroke="white"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
        <div style={{ textAlign: "center" }}>
          <div
            style={{
              color: "white",
              fontSize: 17,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
            }}
          >
            Arrange Room
          </div>
          <div
            style={{
              color: "rgba(255,255,255,0.35)",
              fontSize: 12,
              fontFamily: "'Outfit',sans-serif",
              marginTop: 2,
            }}
          >
            {N} seats · tap a seat to claim it as host · drag to reorder
          </div>
        </div>
        <div style={{ width: 40 }} />
      </div>

      {/* Scrollable canvas */}
      <div
        style={{
          flex: 1,
          overflowY: "auto",
          scrollbarWidth: "none",
          position: "relative",
        }}
      >
        <div
          style={{
            position: "relative",
            width: "100%",
            height: canvasH,
            minHeight: canvasH,
            overflow: "hidden",
          }}
        >
          {positions.map((pos) => {
            const isHost = pos.id === hostId
            const isDragging = draggingId === pos.id
            return (
              <div
                key={pos.id}
                onPointerDown={(e) => onSeatPointerDown(e, pos.id)}
                onPointerMove={onSeatPointerMove}
                onPointerUp={(e) => onSeatPointerUp(e, pos.id)}
                onPointerCancel={() => {
                  dragInfo.current = null
                  setDraggingId(null)
                }}
                style={{
                  position: "absolute",
                  left: pos.x - SEAT_R,
                  top: pos.y - SEAT_R,
                  width: SEAT_D,
                  height: SEAT_D,
                  borderRadius: SEAT_R,
                  background: isHost
                    ? "rgba(139,92,246,0.22)"
                    : "rgba(255,255,255,0.05)",
                  border: `2px ${
                    isHost ? "solid #8B5CF6" : "dashed rgba(255,255,255,0.2)"
                  }`,
                  boxShadow: isHost
                    ? "0 0 20px rgba(139,92,246,0.45)"
                    : isDragging
                      ? "0 4px 16px rgba(0,0,0,0.5)"
                      : "none",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  cursor: isDragging ? "grabbing" : "grab",
                  touchAction: "none",
                  userSelect: "none",
                  zIndex: isDragging ? 10 : 1,
                  transition: isDragging ? "none" : "box-shadow 0.15s",
                }}
              >
                <svg width="20" height="20" viewBox="0 0 20 20" fill="none">
                  <circle
                    cx="10"
                    cy="7"
                    r="3.5"
                    stroke={isHost ? "#A78BFA" : "rgba(255,255,255,0.28)"}
                    strokeWidth="1.5"
                  />
                  <path
                    d="M3 18c0-3.5 3.1-6 7-6s7 2.5 7 6"
                    stroke={isHost ? "#A78BFA" : "rgba(255,255,255,0.28)"}
                    strokeWidth="1.5"
                    strokeLinecap="round"
                  />
                </svg>
                {isHost && (
                  <div
                    style={{
                      position: "absolute",
                      top: -22,
                      left: "50%",
                      transform: "translateX(-50%)",
                      background: "#7C3AED",
                      borderRadius: 6,
                      padding: "2px 8px",
                      whiteSpace: "nowrap",
                    }}
                  >
                    <span
                      style={{
                        color: "white",
                        fontSize: 9,
                        fontFamily: "'Outfit',sans-serif",
                        fontWeight: 800,
                        letterSpacing: 0.7,
                      }}
                    >
                      HOST
                    </span>
                  </div>
                )}
                <div
                  style={{
                    position: "absolute",
                    bottom: -18,
                    left: "50%",
                    transform: "translateX(-50%)",
                    whiteSpace: "nowrap",
                  }}
                >
                  <span
                    style={{
                      color: isHost
                        ? "rgba(167,139,250,0.75)"
                        : "rgba(255,255,255,0.18)",
                      fontSize: 9,
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 600,
                    }}
                  >
                    #{pos.id + 1}
                  </span>
                </div>
              </div>
            )
          })}
        </div>
      </div>

      {/* CTA */}
      <div style={{ padding: "10px 18px 44px", flexShrink: 0 }}>
        <button
          onClick={() =>
            onGoLive({
              layout: "rows",
              totalSeats: N,
              hostId,
              isVideo: false,
              title: "",
            })
          }
          style={{
            width: "100%",
            height: 54,
            borderRadius: 27,
            background: "linear-gradient(90deg,#8B5CF6 0%,#EC4899 100%)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            gap: 10,
            boxShadow: "0 6px 28px rgba(139,92,246,0.45)",
          }}
        >
          <div style={{ position: "relative", width: 10, height: 10 }}>
            <div
              style={{
                position: "absolute",
                inset: 0,
                borderRadius: 5,
                background: "rgba(255,255,255,0.4)",
                animation: "pulseRing 1.1s ease-out infinite",
              }}
            />
            <div
              style={{
                position: "absolute",
                inset: 2,
                borderRadius: 3,
                background: "white",
              }}
            />
          </div>
          <span
            style={{
              color: "white",
              fontSize: 16,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 800,
            }}
          >
            Start Audio Room
          </span>
        </button>
      </div>
    </div>
  )
}

const MOCK_SEAT_USERS = [
  { name: "You", diamonds: "12.4K", color: "#8B5CF6", initials: "Y" },
  { name: "zara", diamonds: "450", color: "#F472B6", initials: "Z" },
  { name: "devk", diamonds: "1.2K", color: "#A78BFA", initials: "D" },
  { name: "lena", diamonds: "89", color: "#34D399", initials: "L" },
  { name: "rob", diamonds: "0", color: "#60A5FA", initials: "R" },
  { name: "nina", diamonds: "5", color: "#FBBF24", initials: "N" },
  { name: "max", diamonds: "230", color: "#F87171", initials: "M" },
  { name: "poly", diamonds: "12", color: "#C084FC", initials: "P" },
]

// ─── Live Room Constants ────────────────────────────────────────────────────────
const GIFTS_DATA = [
  { emoji: "🌹", name: "Rose", coins: 1 },
  { emoji: "🍭", name: "Candy", coins: 5 },
  { emoji: "🎂", name: "Cake", coins: 19 },
  { emoji: "💎", name: "Diamond", coins: 99 },
  { emoji: "🏆", name: "Trophy", coins: 199 },
  { emoji: "🚀", name: "Rocket", coins: 499 },
  { emoji: "👑", name: "Crown", coins: 999 },
  { emoji: "🌟", name: "Star Blast", coins: 1999 },
]
const GAMES_DATA = [
  { icon: "🎲", name: "Lucky Draw", desc: "Spin to win coins" },
  { icon: "🎯", name: "Bullseye", desc: "Hit the target" },
  { icon: "🃏", name: "Card Flip", desc: "Match & earn" },
  { icon: "🏀", name: "Shoot Hoop", desc: "Score points" },
  { icon: "🎳", name: "Strike!", desc: "Bowl a perfect game" },
]
const MOCK_MESSAGES = [
  { id: 1, user: "alex_v", text: "Hey! Just joined 👋", color: "#A78BFA" },
  { id: 2, user: "moon_r", text: "This is fire 🔥", color: "#F472B6" },
  { id: 3, user: "jey", text: "Love the vibe!", color: "#34D399" },
  { id: 4, user: "sara.k", text: "💎💎💎", color: "#60A5FA" },
  { id: 5, user: "tiko", text: "First time here, amazing!", color: "#FBBF24" },
]
const MORE_TOOLS = [
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8"></path>
        <polyline points="16 6 12 2 8 6"></polyline>
        <line x1="12" y1="2" x2="12" y2="15"></line>
      </svg>
    ),
    label: "Share",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"></path>
        <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"></path>
      </svg>
    ),
    label: "Invite Link",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"></path>
        <path d="M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z"></path>
      </svg>
    ),
    label: "Announce",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M9 18V5l12-2v13"></path>
        <circle cx="6" cy="18" r="3"></circle>
        <circle cx="18" cy="16" r="3"></circle>
      </svg>
    ),
    label: "Music",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <circle cx="12" cy="12" r="3"></circle>
        <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z"></path>
      </svg>
    ),
    label: "Settings",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <line x1="18" y1="20" x2="18" y2="10"></line>
        <line x1="12" y1="20" x2="12" y2="4"></line>
        <line x1="6" y1="20" x2="6" y2="14"></line>
      </svg>
    ),
    label: "Stats",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <polygon points="12 2 2 7 12 12 22 7 12 2"></polygon>
        <polyline points="2 17 12 22 22 17"></polyline>
        <polyline points="2 12 12 17 22 12"></polyline>
      </svg>
    ),
    label: "Effects",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path>
      </svg>
    ),
    label: "Mod Tools",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <line x1="12" y1="17" x2="12" y2="22"></line>
        <path d="M5 17h14v-1.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.68V6a3 3 0 1 0-6 0v4.68a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24Z"></path>
      </svg>
    ),
    label: "Pin Msg",
  },
  {
    icon: (
      <svg
        width="22"
        height="22"
        viewBox="0 0 24 24"
        fill="none"
        stroke="#F87171"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <line x1="18" y1="6" x2="6" y2="18"></line>
        <line x1="6" y1="6" x2="18" y2="18"></line>
      </svg>
    ),
    label: "End Live",
  },
]
const EXTRA_MSGS = [
  { user: "zara", text: "omg this layout 😍", color: "#F472B6" },
  { user: "devk", text: "sending gifts rn 🚀", color: "#A78BFA" },
  { user: "lena", text: "can u hear me?", color: "#34D399" },
  { user: "rob", text: "🎂🎂🎂", color: "#60A5FA" },
  { user: "nina", text: "hello everyone!", color: "#FBBF24" },
  { user: "max", text: "first time watching live", color: "#F87171" },
  { user: "poly", text: "this is so cool 👏", color: "#C084FC" },
  { user: "kira", text: "💎 x10 incoming", color: "#22D3EE" },
]

type GiftAnim = { id: number emoji: string x: number }
type HeartAnim = { id: number x: number hue: number }
type ChatMsg = {
  id: number
  user: string
  text: string
  color: string
  type?: "join" | "gift" | "msg"
}

const QUICK_EMOJIS = ["❤️", "🔥", "😍", "😂", "👏", "💯", "🚀", "🎉"]
const TOP_VIEWERS = [
  { init: "A", color: "#8B5CF6" },
  { init: "Z", color: "#EC4899" },
  { init: "K", color: "#34D399" },
  { init: "R", color: "#60A5FA" },
  { init: "N", color: "#FBBF24" },
]

// ─── Live Room Screen ───────────────────────────────────────────────────────────
function LiveRoomScreen({
  data,
  onEnd,
}: {
  data: LiveRoomData
  onEnd: () => void
}) {
  const [elapsed, setElapsed] = useState(0)
  const [viewers, setViewers] = useState(143)
  const [messages, setMessages] = useState<ChatMsg[]>(
    MOCK_MESSAGES.map((m) => ({ ...m })),
  )
  const [chatInput, setChatInput] = useState("")
  const [micOn, setMicOn] = useState(true)
  const [camOn, setCamOn] = useState(true)
  const [beautyOn, setBeautyOn] = useState(false)
  const [activeTab, setActiveTab] =
    useState<"chat" | "gifts" | "games" | "more">("chat")
  const [giftAnims, setGiftAnims] = useState<GiftAnim[]>([])
  const [heartAnims, setHeartAnims] = useState<HeartAnim[]>([])
  const [coins, setCoins] = useState(1240)
  const [likedMsgs, setLikedMsgs] = useState<Set<number>>(new Set())
  const [pinnedMsg] = useState("Welcome to the room! Be respectful 💜")
  const [showMoreSheet, setShowMoreSheet] = useState(false)
  const [sheetDragY, setSheetDragY] = useState(0)
  const [sheetSettled, setSheetSettled] = useState(false)
  const [sheetClosing, setSheetClosing] = useState(false)
  const [showGiftSheet, setShowGiftSheet] = useState(false)
  const [giftSheetDragY, setGiftSheetDragY] = useState(0)
  const [giftSheetSettled, setGiftSheetSettled] = useState(false)
  const [giftSheetClosing, setGiftSheetClosing] = useState(false)
  const [giftCategory, setGiftCategory] = useState<"popular"|"special"|"lucky">("popular")
  const [showGamesSheet, setShowGamesSheet] = useState(false)
  const [gamesSheetDragY, setGamesSheetDragY] = useState(0)
  const [gamesSheetSettled, setGamesSheetSettled] = useState(false)
  const [gamesSheetClosing, setGamesSheetClosing] = useState(false)
  const gamesSheetDragStartY = useRef(0)
  const isGamesSheetDragging = useRef(false)
  const [joinStrips, setJoinStrips] = useState<{id:number;name:string}[]>([])
  const [showViewersSheet, setShowViewersSheet] = useState(false)
  const [viewersSheetDragY, setViewersSheetDragY] = useState(0)
  const [viewersSheetSettled, setViewersSheetSettled] = useState(false)
  const [viewersSheetClosing, setViewersSheetClosing] = useState(false)
  const dragStartY = useRef(0)
  const isDragging = useRef(false)
  const giftDragStartY = useRef(0)
  const isGiftDragging = useRef(false)
  const viewersDragStartY = useRef(0)
  const isViewersDragging = useRef(false)
  const animId = useRef(0)
  const heartId = useRef(0)
  const msgId = useRef(100)
  const chatEndRef = useRef<HTMLDivElement>(null)

  const lrCw = typeof window !== "undefined" ? window.innerWidth : CANVAS_W
  const { seats, canvasH } = calcSeatLayout(data.layout, data.totalSeats, lrCw)
  const HOST_D = 70
  const SEAT_D = 54
  const { theme: appTheme, toggleTheme } = useTheme()
  const [showHostProfile, setShowHostProfile] = useState(false)
  const [hostProfileDragY, setHostProfileDragY] = useState(0)
  const [hostProfileSettled, setHostProfileSettled] = useState(false)
  const [hostProfileClosing, setHostProfileClosing] = useState(false)
  const hostProfileDragStartY = useRef(0)
  const isHostProfileDragging = useRef(false)

  // light theme for broadcast UI
  const lrLight = appTheme === "light"
  const lrBg = lrLight
    ? "linear-gradient(160deg,#F0EEFF 0%,#F7F5FF 40%,#EEF2FF 70%,#F5F4FF 100%)"
    : "#06000f"
  // Overlay controls always use dark semi-transparent style — readable on any camera/video bg
  const lrText = "white"
  const lrSubtext = "rgba(255,255,255,0.65)"
  const lrPill = "rgba(0,0,0,0.52)"
  const lrPillBorder = "rgba(255,255,255,0.14)"
  const lrMsgBg = "rgba(0,0,0,0.52)"
  const lrMsgText = "rgba(255,255,255,0.92)"
  const lrMsgNameAlpha = 1
  const lrIconStroke = "rgba(255,255,255,0.9)"
  const lrSheetBg = lrLight
    ? "linear-gradient(180deg,#F0EEFF 0%,#F5F4FF 100%)"
    : "linear-gradient(180deg,#160b2e 0%,#0a0519 100%)"
  const lrSheetBorder = lrLight ? "rgba(109,40,217,0.18)" : "rgba(139,92,246,0.22)"
  const lrSheetText = lrLight ? "#1E0A50" : "white"
  const lrSheetSub = lrLight ? "rgba(30,10,80,0.45)" : "rgba(255,255,255,0.4)"
  const lrBtnBg = "rgba(0,0,0,0.48)"
  const lrBtnBorder = "rgba(255,255,255,0.18)"
  const lrBtnText = "rgba(255,255,255,0.55)"
  const lrDivider = lrLight ? "rgba(109,40,217,0.08)" : "rgba(255,255,255,0.06)"

  useEffect(() => {
    const t = setInterval(() => setElapsed((e) => e + 1), 1000)
    return () => clearInterval(t)
  }, [])

  useEffect(() => {
    const t = setInterval(() => {
      setViewers((v) =>
        Math.max(10, v + Math.floor((Math.random() - 0.38) * 9)),
      )
    }, 3500)
    return () => clearInterval(t)
  }, [])

  useEffect(() => {
    const t = setInterval(() => {
      const roll = Math.random()
      msgId.current++
      if (roll < 0.15) {
        const joinNames = ["sky_9", "leo99", "pure", "dani", "mika_v"]
        const name = joinNames[Math.floor(Math.random() * joinNames.length)]
        const stripId = msgId.current
        setJoinStrips((js) => [...js, { id: stripId, name }])
        setTimeout(() => setJoinStrips((js) => js.filter((j) => j.id !== stripId)), 2800)
        setMessages((ms) => [
          ...ms.slice(-50),
          {
            id: msgId.current,
            user: name,
            text: "joined the room 🎉",
            color: "#34D399",
            type: "join",
          },
        ])
      } else if (roll < 0.22) {
        const g = GIFTS_DATA[Math.floor(Math.random() * GIFTS_DATA.length)]
        const giftUsers = ["alex", "zara", "dev"]
        const name = giftUsers[Math.floor(Math.random() * giftUsers.length)]
        setMessages((ms) => [
          ...ms.slice(-50),
          {
            id: msgId.current,
            user: name,
            text: `sent ${g.emoji} ${g.name}!`,
            color: "#FBBF24",
            type: "gift",
          },
        ])
        sendGift(g.emoji)
      } else {
        const m = EXTRA_MSGS[Math.floor(Math.random() * EXTRA_MSGS.length)]
        setMessages((ms) => [
          ...ms.slice(-50),
          { ...m, id: msgId.current, type: "msg" },
        ])
      }
    }, 2800)
    return () => clearInterval(t)
  }, [])

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: "smooth" })
  }, [messages])

  const sendGift = useCallback((emoji: string) => {
    const id = ++animId.current
    const x = 20 + Math.random() * 180
    setGiftAnims((a) => [...a, { id, emoji, x }])
    setTimeout(() => setGiftAnims((a) => a.filter((g) => g.id !== id)), 2600)
  }, [])

  const spawnHeart = useCallback(() => {
    const id = ++heartId.current
    setHeartAnims((a) => [
      ...a,
      { id, x: 10 + Math.random() * 30, hue: Math.floor(Math.random() * 60) },
    ])
    setTimeout(() => setHeartAnims((a) => a.filter((h) => h.id !== id)), 2200)
  }, [])

  const sendChat = () => {
    if (!chatInput.trim()) return
    msgId.current++
    setMessages((ms) => [
      ...ms.slice(-50),
      {
        id: msgId.current,
        user: "You",
        text: chatInput.trim(),
        color: "#A78BFA",
        type: "msg",
      },
    ])
    setChatInput("")
  }

  const sendQuickEmoji = (emoji: string) => {
    msgId.current++
    setMessages((ms) => [
      ...ms.slice(-50),
      {
        id: msgId.current,
        user: "You",
        text: emoji,
        color: "#A78BFA",
        type: "msg",
      },
    ])
    spawnHeart()
  }

  const buyGift = (g: typeof GIFTS_DATA[0]) => {
    if (coins < g.coins) return
    setCoins((c) => c - g.coins)
    sendGift(g.emoji)
    msgId.current++
    setMessages((ms) => [
      ...ms.slice(-50),
      {
        id: msgId.current,
        user: "You",
        text: `sent ${g.emoji} ${g.name}!`,
        color: "#FBBF24",
        type: "gift",
      },
    ])
  }

  const mm = String(Math.floor(elapsed / 60)).padStart(2, "0")
  const ss = String(elapsed % 60).padStart(2, "0")

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 90,
        display: "flex",
        flexDirection: "column",
        background: lrBg,
        overflow: "hidden",
        transition: "background 0.4s",
      }}
    >
      {/* ── Floating gift animations ── */}
      <div
        style={{
          position: "absolute",
          inset: 0,
          pointerEvents: "none",
          zIndex: 96,
        }}
      >
        {giftAnims.map((g) => (
          <div
            key={g.id}
            style={{
              position: "absolute",
              bottom: 380,
              left: g.x,
              fontSize: 40,
              animation: "lrGiftFloat 2.6s ease-out forwards",
            }}
          >
            {g.emoji}
          </div>
        ))}
      </div>

      {/* ── Floating hearts (right side) ── */}
      <div
        style={{
          position: "absolute",
          right: 14,
          bottom: 380,
          width: 40,
          pointerEvents: "none",
          zIndex: 96,
        }}
      >
        {heartAnims.map((h) => (
          <div
            key={h.id}
            style={{
              position: "absolute",
              bottom: h.x,
              right: 0,
              fontSize: 22,
              animation: "lrHeartFloat 2.2s ease-out forwards",
              filter: `hue-rotate(${h.hue}deg)`,
            }}
          >
            ❤️
          </div>
        ))}
      </div>

      {/* ── VIDEO: fullscreen bg ── */}
      {data.isVideo && (
        <div style={{ position: "absolute", inset: 0, zIndex: 0 }}>
          {camOn ? (
            <>
              <div
                style={{
                  width: "100%",
                  height: "100%",
                  background: lrLight
                    ? "linear-gradient(170deg,#EDE9FF 0%,#F5F3FF 50%,#EEF0FF 100%)"
                    : "linear-gradient(170deg,#1a0535 0%,#0c001f 50%,#1a0030 100%)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                }}
              >
                <span
                  style={{
                    fontSize: 90,
                    filter: beautyOn
                      ? "brightness(1.15) saturate(1.3)"
                      : "none",
                  }}
                >
                  🎥
                </span>
              </div>
              {beautyOn && (
                <div
                  style={{
                    position: "absolute",
                    inset: 0,
                    background: "rgba(255,180,220,0.06)",
                    backdropFilter: "blur(0.5px)",
                  }}
                />
              )}
            </>
          ) : (
            <div
              style={{
                width: "100%",
                height: "100%",
                background: lrLight ? "#F3F0FF" : "#08000f",
                display: "flex",
                flexDirection: "column",
                alignItems: "center",
                justifyContent: "center",
                gap: 10,
              }}
            >
              <span style={{ fontSize: 52 }}>📷</span>
              <span
                style={{
                  color: "rgba(255,255,255,0.35)",
                  fontSize: 13,
                  fontFamily: "'Outfit',sans-serif",
                }}
              >
                Camera off
              </span>
            </div>
          )}
          <div
            style={{
              position: "absolute",
              inset: 0,
              background:
                "linear-gradient(180deg,rgba(0,0,0,0.55) 0%,transparent 30%,transparent 40%,rgba(0,0,0,0.7) 100%)",
            }}
          />
        </div>
      )}

      {/* ── AUDIO: seat canvas ── */}
      {!data.isVideo && (
        <div
          style={{
            position: "absolute",
            inset: 0,
            zIndex: 0,
            overflowY: "auto",
            background: "linear-gradient(160deg,#140825 0%,#08000f 100%)",
          }}
        >
          <div
            style={{
              position: "absolute",
              top: -60,
              left: "50%",
              transform: "translateX(-50%)",
              width: 340,
              height: 340,
              background:
                "radial-gradient(circle,rgba(139,92,246,0.15) 0%,transparent 65%)",
              pointerEvents: "none",
            }}
          />
          <div
            style={{
              position: "relative",
              width: "100%",
              height: canvasH + 120,
              paddingTop: 160,
            }}
          >
            {seats.map((seat, index) => {
              const isHost = seat.id === data.hostId
              const d = isHost ? HOST_D : SEAT_D
              const r = d / 2
              const u = MOCK_SEAT_USERS[index % MOCK_SEAT_USERS.length]
              return (
                <div
                  key={seat.id}
                  style={{
                    position: "absolute",
                    left: seat.x - r,
                    top: seat.y - r + 100,
                    width: d,
                    height: d,
                    display: "flex",
                    flexDirection: "column",
                    alignItems: "center",
                  }}
                >
                  {/* Animated ring frame */}
                  <div style={{ position: "absolute", inset: isHost ? -6 : -4, borderRadius: r + (isHost ? 6 : 4), border: isHost ? "2px solid rgba(139,92,246,0.6)" : "1.5px solid rgba(255,255,255,0.22)", animation: isHost ? "pulseRing 2s ease-in-out infinite" : undefined, pointerEvents: "none" }} />
                  <div
                    style={{
                      width: d,
                      height: d,
                      borderRadius: r,
                      background: isHost
                        ? "linear-gradient(135deg,#7C3AED,#EC4899)"
                        : u.color,
                      border: isHost
                        ? "3px solid rgba(255,255,255,0.9)"
                        : "2px solid rgba(255,255,255,0.3)",
                      display: "flex",
                      alignItems: "center",
                      justifyContent: "center",
                      boxShadow: isHost
                        ? "0 0 0 4px rgba(139,92,246,0.25), 0 0 24px rgba(139,92,246,0.55)"
                        : `0 4px 12px rgba(0,0,0,0.3)`,
                      color: "white",
                      fontWeight: 800,
                      fontSize: isHost ? 24 : 18,
                      fontFamily: "'Outfit',sans-serif",
                    }}
                  >
                    {isHost ? (
                      <svg
                        width="24"
                        height="24"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="white"
                        strokeWidth="2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      >
                        <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"></polygon>
                      </svg>
                    ) : (
                      u.initials
                    )}
                  </div>
                  {isHost && (
                    <div
                      style={{
                        position: "absolute",
                        bottom: -8,
                        left: "50%",
                        transform: "translateX(-50%)",
                        background: "linear-gradient(90deg,#8B5CF6,#EC4899)",
                        borderRadius: 6,
                        padding: "2px 8px",
                        whiteSpace: "nowrap",
                        border: "1px solid rgba(255,255,255,0.2)",
                      }}
                    >
                      <span
                        style={{
                          color: "white",
                          fontSize: 9,
                          fontFamily: "'Outfit',sans-serif",
                          fontWeight: 800,
                          letterSpacing: 0.6,
                        }}
                      >
                        HOST
                      </span>
                    </div>
                  )}

                  <div
                    style={{
                      marginTop: 8,
                      display: "flex",
                      flexDirection: "column",
                      alignItems: "center",
                      gap: 2,
                    }}
                  >
                    <div
                      style={{
                        fontSize: 10,
                        color: isHost ? "#c4b5fd" : "white",
                        fontFamily: "'Outfit',sans-serif",
                        fontWeight: 700,
                      }}
                    >
                      {isHost ? "You" : u.name}
                    </div>
                    <div
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 3,
                        background: "rgba(0,0,0,0.4)",
                        borderRadius: 8,
                        padding: "2px 6px",
                      }}
                    >
                      <span style={{ fontSize: 8 }}>💎</span>
                      <span
                        style={{
                          color: "#FBBF24",
                          fontSize: 9,
                          fontFamily: "'Outfit',sans-serif",
                          fontWeight: 700,
                        }}
                      >
                        {isHost ? "12.4K" : u.diamonds}
                      </span>
                    </div>
                  </div>
                </div>
              )
            })}
          </div>
        </div>
      )}

      {/* ── Top HUD ── */}
      <div
        style={{
          position: "relative",
          zIndex: 10,
          padding: "50px 14px 0",
          display: "flex",
          alignItems: "flex-start",
          gap: 8,
        }}
      >
        {/* Host pill — tap to open profile */}
        <button
          onClick={() => { setHostProfileDragY(0); setHostProfileSettled(false); setHostProfileClosing(false); setShowHostProfile(true) }}
          style={{
            display: "flex", alignItems: "center", gap: 8,
            background: lrPill, backdropFilter: "blur(12px)",
            border: `1px solid ${lrPillBorder}`,
            borderRadius: 24, padding: "5px 12px 5px 5px",
            flex: 1, cursor: "pointer",
          }}
        >
          <div style={{ width: 34, height: 34, borderRadius: 17, background: "linear-gradient(135deg,#7C3AED,#EC4899)", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/>
            </svg>
          </div>
          <div style={{ flex: 1, minWidth: 0, textAlign: "left" }}>
            <div style={{ color: lrText, fontSize: 12, fontWeight: 700, fontFamily: "'Outfit',sans-serif", lineHeight: 1.2 }}>Xani Live</div>
            <div style={{ color: lrSubtext, fontSize: 10, fontFamily: "'Outfit',sans-serif" }}>{mm}:{ss}</div>
          </div>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke={lrSubtext} strokeWidth="2" strokeLinecap="round">
            <polyline points="9 18 15 12 9 6"/>
          </svg>
        </button>
        {/* Coins */}
        <div style={{ display: "flex", alignItems: "center", gap: 4, background: lrPill, border: `1px solid ${lrPillBorder}`, backdropFilter: "blur(10px)", borderRadius: 20, padding: "6px 10px" }}>
          <span style={{ fontSize: 12 }}>🪙</span>
          <span style={{ color: "#D97706", fontSize: 12, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{coins.toLocaleString()}</span>
        </div>
        {/* Close */}
        <button onClick={onEnd} style={{ width: 36, height: 36, borderRadius: 18, background: lrPill, border: `1px solid ${lrPillBorder}`, cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke={lrText} strokeWidth="2.2" strokeLinecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
        </button>
      </div>

      {/* ── Top viewers + co-hosts row ── */}
      <div
        style={{
          position: "relative",
          zIndex: 10,
          padding: "8px 14px 0",
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
        }}
      >
        {/* Viewer count pill */}
        <button
          onClick={() => { setViewersSheetDragY(0); setViewersSheetSettled(false); setViewersSheetClosing(false); setShowViewersSheet(true) }}
          style={{
            display: "flex", alignItems: "center", gap: 5,
            background: lrPill, border: `1px solid ${lrPillBorder}`,
            borderRadius: 14, padding: "5px 11px",
            backdropFilter: "blur(12px)", cursor: "pointer",
          }}
        >
          <svg width="13" height="13" viewBox="0 0 24 24" fill="none">
            <path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" stroke={lrIconStroke} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
            <circle cx="9" cy="7" r="4" stroke={lrIconStroke} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
            <path d="M23 21v-2a4 4 0 0 0-3-3.87" stroke={lrSubtext} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
            <path d="M16 3.13a4 4 0 0 1 0 7.75" stroke={lrSubtext} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
          </svg>
          <span style={{ color: lrText, fontSize: 11, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>
            {viewers >= 1000 ? `${(viewers / 1000).toFixed(1)}K` : viewers}
          </span>
          <svg width="8" height="8" viewBox="0 0 24 24" fill="none" stroke={lrSubtext} strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round">
            <polyline points="6 9 12 15 18 9"/>
          </svg>
        </button>

        {/* Co-host avatars (right side) */}
        <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {/* Co-host label */}
          <span style={{ color: lrSubtext, fontSize: 10, fontFamily: "'Outfit',sans-serif", fontWeight: 600, letterSpacing: 0.4 }}>Co-hosts</span>
          {/* Stacked avatars */}
          <div style={{ display: "flex", alignItems: "center" }}>
            {[
              { bg: "linear-gradient(135deg,#F59E0B,#EF4444)", initials: "AK" },
              { bg: "linear-gradient(135deg,#10B981,#3B82F6)", initials: "SL" },
            ].map((ch, i) => (
              <div
                key={i}
                style={{
                  width: 30,
                  height: 30,
                  borderRadius: 15,
                  background: ch.bg,
                  border: `2px solid ${lrLight ? "rgba(255,255,255,0.9)" : "rgba(0,0,0,0.6)"}`,
                  marginLeft: i === 0 ? 0 : -8,
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  zIndex: 2 - i,
                  position: "relative",
                }}
              >
                <span style={{ color: "white", fontSize: 9, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>{ch.initials}</span>
              </div>
            ))}
            {/* + Add co-host button */}
            <div
              style={{
                width: 30,
                height: 30,
                borderRadius: 15,
                background: lrBtnBg,
                border: `2px dashed ${lrBtnBorder}`,
                marginLeft: -8,
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
                cursor: "pointer",
                position: "relative",
                zIndex: 0,
              }}
            >
              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke={lrIconStroke} strokeWidth="2.5" strokeLinecap="round">
                <line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/>
              </svg>
            </div>
          </div>
        </div>
      </div>


      {/* ── Overlaid chat (just above bottom bar) ── */}
      <div
        style={{
          position: "absolute",
          left: 0,
          right: "45%",
          bottom: 80,
          zIndex: 11,
          padding: "0 14px",
          pointerEvents: "none",
          maxHeight: 160,
          overflow: "hidden",
          display: "flex",
          flexDirection: "column",
          justifyContent: "flex-end",
        }}
      >
        {messages.slice(-5).map((msg) => (
          <div
            key={msg.id}
            style={{
              marginBottom: 5,
              display: "inline-flex",
              gap: 5,
              alignItems: "center",
              background: lrMsgBg,
              border: "1px solid rgba(255,255,255,0.1)",
              borderRadius: 14,
              padding: "3px 10px 3px 6px",
              maxWidth: "90%",
            }}
          >
            {msg.type === "join" && <span style={{ fontSize: 10 }}>🟢</span>}
            {msg.type === "gift" && <span style={{ fontSize: 10 }}>🎁</span>}
            <span
              style={{
                color: msg.color,
                fontSize: 11,
                fontWeight: 700,
                fontFamily: "'Outfit',sans-serif",
              }}
            >
              {msg.user}
            </span>
            <span style={{ color: lrMsgText, fontSize: 11, fontFamily: "'Outfit',sans-serif" }}>
              {msg.text}
            </span>
          </div>
        ))}
      </div>

      {/* ── Join strips ── */}
      <div style={{ position: "absolute", top: 100, left: 0, right: 0, zIndex: 30, display: "flex", flexDirection: "column", alignItems: "center", gap: 6, pointerEvents: "none" }}>
        {joinStrips.map((strip) => (
          <div key={strip.id} className="join-strip" style={{ display: "flex", alignItems: "center", gap: 7, background: "rgba(0,0,0,0.58)", backdropFilter: "blur(16px)", border: "1px solid rgba(255,255,255,0.14)", borderRadius: 22, padding: "6px 14px 6px 8px" }}>
            <div style={{ width: 26, height: 26, borderRadius: 13, background: "linear-gradient(135deg,#8B5CF6,#EC4899)", display: "flex", alignItems: "center", justifyContent: "center" }}>
              <span style={{ fontSize: 12 }}>🙋</span>
            </div>
            <span style={{ color: "rgba(255,255,255,0.95)", fontSize: 12, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{strip.name}</span>
            <span style={{ color: "rgba(255,255,255,0.6)", fontSize: 11, fontFamily: "'Outfit',sans-serif" }}>joined the room 🎉</span>
          </div>
        ))}
      </div>

      {/* ── Spacer ── */}
      <div style={{ flex: 1 }} />

      {/* ── Bottom controls bar ── */}
      <div style={{ position: "absolute", bottom: 24, left: 14, right: 14, zIndex: 20, display: "flex", alignItems: "center", gap: 9 }}>
        {/* Say something pill */}
        <button
          style={{
            flex: 1, height: 40,
            background: lrBtnBg,
            border: `1px solid ${lrBtnBorder}`,
            borderRadius: 22,
            display: "flex", alignItems: "center", gap: 8, padding: "0 14px",
            cursor: "pointer", backdropFilter: "blur(16px)", minWidth: 0,
          }}
        >
          {/* Chat bubble icon */}
          <svg width="15" height="15" viewBox="0 0 24 24" fill="none">
            <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" fill="rgba(255,255,255,0.75)"/>
          </svg>
          <span style={{ color: lrBtnText, fontSize: 12, fontFamily: "'Outfit',sans-serif", fontWeight: 500, overflow: "hidden", whiteSpace: "nowrap", textOverflow: "ellipsis" }}>Say something…</span>
        </button>

        {/* Icon buttons */}
        {([
          {
            key: "emoji",
            bg: "rgba(255,200,0,0.15)",
            border: "rgba(255,200,0,0.28)",
            svg: (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <circle cx="12" cy="12" r="10" fill="rgba(255,200,0,0.25)" stroke="rgba(255,200,0,0.9)" strokeWidth="1.6"/>
                <circle cx="9" cy="10" r="1.2" fill="rgba(255,200,0,0.9)"/>
                <circle cx="15" cy="10" r="1.2" fill="rgba(255,200,0,0.9)"/>
                <path d="M8.5 14.5c1 1.5 5.5 1.5 7 0" stroke="rgba(255,200,0,0.9)" strokeWidth="1.6" strokeLinecap="round"/>
              </svg>
            ),
            action: () => sendQuickEmoji("😍"),
          },
          {
            key: "gifts",
            bg: "rgba(236,72,153,0.15)",
            border: "rgba(236,72,153,0.32)",
            svg: (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <rect x="3" y="8" width="18" height="4" rx="1.5" fill="rgba(236,72,153,0.3)" stroke="rgba(236,72,153,0.9)" strokeWidth="1.6"/>
                <rect x="5" y="12" width="14" height="8" rx="1.5" fill="rgba(236,72,153,0.2)" stroke="rgba(236,72,153,0.9)" strokeWidth="1.6"/>
                <line x1="12" y1="8" x2="12" y2="20" stroke="rgba(236,72,153,0.9)" strokeWidth="1.6"/>
                <path d="M12 8c0 0-1-5 2.5-5S17 6 12 8z" fill="rgba(236,72,153,0.5)" stroke="rgba(236,72,153,0.9)" strokeWidth="1.4"/>
                <path d="M12 8c0 0 1-5-2.5-5S7 6 12 8z" fill="rgba(236,72,153,0.5)" stroke="rgba(236,72,153,0.9)" strokeWidth="1.4"/>
              </svg>
            ),
            action: () => { setGiftSheetDragY(0); setGiftSheetSettled(false); setGiftSheetClosing(false); setShowGiftSheet(true) },
          },
          {
            key: "mic",
            bg: micOn ? "rgba(139,92,246,0.15)" : "rgba(239,68,68,0.18)",
            border: micOn ? "rgba(139,92,246,0.4)" : "rgba(239,68,68,0.5)",
            svg: micOn ? (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <rect x="9" y="2" width="6" height="11" rx="3" fill="rgba(139,92,246,0.35)" stroke="#c4b5fd" strokeWidth="1.6"/>
                <path d="M5 10v1a7 7 0 0 0 14 0v-1" stroke="#c4b5fd" strokeWidth="1.6" strokeLinecap="round"/>
                <line x1="12" y1="18" x2="12" y2="22" stroke="#c4b5fd" strokeWidth="1.6" strokeLinecap="round"/>
                <line x1="9" y1="22" x2="15" y2="22" stroke="#c4b5fd" strokeWidth="1.6" strokeLinecap="round"/>
              </svg>
            ) : (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <rect x="9" y="2" width="6" height="11" rx="3" fill="rgba(239,68,68,0.2)" stroke="#f87171" strokeWidth="1.6"/>
                <line x1="3" y1="3" x2="21" y2="21" stroke="#f87171" strokeWidth="1.8" strokeLinecap="round"/>
                <path d="M5 10v1a7 7 0 0 0 11.9 5.1" stroke="#f87171" strokeWidth="1.6" strokeLinecap="round"/>
              </svg>
            ),
            action: () => setMicOn((m) => !m),
          },
          {
            key: "games",
            bg: "rgba(16,185,129,0.14)",
            border: "rgba(16,185,129,0.32)",
            svg: (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <rect x="2" y="7" width="20" height="12" rx="3" fill="rgba(16,185,129,0.2)" stroke="rgba(16,185,129,0.9)" strokeWidth="1.6"/>
                <line x1="6.5" y1="13" x2="9.5" y2="13" stroke="rgba(16,185,129,0.9)" strokeWidth="1.8" strokeLinecap="round"/>
                <line x1="8" y1="11.5" x2="8" y2="14.5" stroke="rgba(16,185,129,0.9)" strokeWidth="1.8" strokeLinecap="round"/>
                <circle cx="15.5" cy="11.5" r="1.2" fill="rgba(16,185,129,0.9)"/>
                <circle cx="17.5" cy="14" r="1.2" fill="rgba(16,185,129,0.9)"/>
              </svg>
            ),
            action: () => { setGamesSheetDragY(0); setGamesSheetSettled(false); setGamesSheetClosing(false); setShowGamesSheet(true) },
          },
          {
            key: "more",
            bg: lrBtnBg,
            border: lrBtnBorder,
            svg: (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <circle cx="5" cy="12" r="1.8" fill={lrIconStroke}/>
                <circle cx="12" cy="12" r="1.8" fill={lrIconStroke}/>
                <circle cx="19" cy="12" r="1.8" fill={lrIconStroke}/>
              </svg>
            ),
            action: () => { setSheetDragY(0); setSheetSettled(false); setSheetClosing(false); setShowMoreSheet(true) },
          },
        ] as { key: string; bg: string; border: string; svg: React.ReactNode; action: () => void }[]).map((btn) => (
          <button
            key={btn.key}
            onClick={btn.action}
            style={{
              width: 40, height: 40, borderRadius: 20, flexShrink: 0,
              background: btn.bg,
              border: `1.5px solid ${btn.border}`,
              display: "flex", alignItems: "center", justifyContent: "center",
              cursor: "pointer", backdropFilter: "blur(16px)",
            }}
          >
            {btn.svg}
          </button>
        ))}
      </div>

      {/* ── Viewers bottom sheet ── */}
      {showViewersSheet && (
        <div
          style={{ position: "absolute", inset: 0, zIndex: 100 }}
          onClick={(e) => { if (e.target === e.currentTarget) { setViewersSheetClosing(true); setTimeout(() => setShowViewersSheet(false), 340) } }}
        >
          <div style={{ position: "absolute", inset: 0, background: viewersSheetClosing ? "transparent" : "rgba(0,0,0,0.5)", transition: "background 0.3s", backdropFilter: "blur(3px)" }} />
          <div
            style={{
              position: "absolute", bottom: 0, left: 0, right: 0, height: "62%",
              background: lrSheetBg,
              borderRadius: "24px 24px 0 0",
              border: `1px solid ${lrSheetBorder}`, borderBottom: "none",
              transform: `translateY(${viewersSheetClosing ? "100%" : `${Math.max(0, viewersSheetDragY)}px`})`,
              transition: isViewersDragging.current ? "none" : viewersSheetClosing ? "transform 0.34s cubic-bezier(0.4,0,1,1)" : viewersSheetSettled ? "none" : "transform 0.42s cubic-bezier(0.22,1,0.36,1)",
              willChange: "transform",
              display: "flex", flexDirection: "column", overflow: "hidden",
            }}
            onPointerDown={(e) => { isViewersDragging.current = true; viewersDragStartY.current = e.clientY - viewersSheetDragY; e.currentTarget.setPointerCapture(e.pointerId) }}
            onPointerMove={(e) => { if (!isViewersDragging.current) return; setViewersSheetDragY(Math.max(0, e.clientY - viewersDragStartY.current)) }}
            onPointerUp={() => {
              isViewersDragging.current = false
              if (viewersSheetDragY > 80) { setViewersSheetClosing(true); setTimeout(() => setShowViewersSheet(false), 340) }
              else setViewersSheetDragY(0)
            }}
            onAnimationEnd={() => { if (!viewersSheetClosing) setViewersSheetSettled(true) }}
          >
            {/* Handle */}
            <div style={{ display: "flex", justifyContent: "center", paddingTop: 12, paddingBottom: 6, flexShrink: 0 }}>
              <div style={{ width: 36, height: 4, borderRadius: 2, background: "rgba(255,255,255,0.18)" }} />
            </div>

            {/* Header */}
            <div style={{ padding: "8px 20px 14px", display: "flex", alignItems: "center", justifyContent: "space-between", flexShrink: 0 }}>
              <div>
                <span style={{ color: lrSheetText, fontSize: 16, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>Watching</span>
                <span style={{ color: lrSheetSub, fontSize: 13, fontFamily: "'Outfit',sans-serif", fontWeight: 500, marginLeft: 8 }}>{viewers.toLocaleString()}</span>
              </div>
              <button onClick={() => { setViewersSheetClosing(true); setTimeout(() => setShowViewersSheet(false), 340) }}
                style={{ width: 30, height: 30, borderRadius: 15, background: "rgba(255,255,255,0.1)", border: "none", display: "flex", alignItems: "center", justifyContent: "center", cursor: "pointer", color: "rgba(255,255,255,0.6)", fontSize: 14 }}>✕</button>
            </div>

            {/* User list */}
            <div style={{ flex: 1, overflowY: "auto", padding: "0 16px" }}>
              {[
                { name: "alex_k", handle: "@alex_k", level: 28, diamonds: "4.2K", color: "linear-gradient(135deg,#8B5CF6,#EC4899)", initials: "AK", online: true },
                { name: "zara_w", handle: "@zara_w", level: 15, diamonds: "1.8K", color: "linear-gradient(135deg,#10B981,#3B82F6)", initials: "ZW", online: true },
                { name: "leo99", handle: "@leo99", level: 42, diamonds: "12.4K", color: "linear-gradient(135deg,#F59E0B,#EF4444)", initials: "LO", online: true },
                { name: "mika_v", handle: "@mika_v", level: 7, diamonds: "340", color: "linear-gradient(135deg,#06B6D4,#8B5CF6)", initials: "MV", online: false },
                { name: "sky_9", handle: "@sky_9", level: 33, diamonds: "8.1K", color: "linear-gradient(135deg,#EC4899,#F59E0B)", initials: "S9", online: true },
                { name: "pure_", handle: "@pure_", level: 19, diamonds: "2.9K", color: "linear-gradient(135deg,#34D399,#60A5FA)", initials: "PU", online: false },
                { name: "dev_z", handle: "@dev_z", level: 51, diamonds: "31K", color: "linear-gradient(135deg,#A78BFA,#F472B6)", initials: "DZ", online: true },
                { name: "dani_x", handle: "@dani_x", level: 11, diamonds: "820", color: "linear-gradient(135deg,#F87171,#FB923C)", initials: "DX", online: true },
              ].map((u, i) => (
                <div
                  key={i}
                  style={{
                    display: "flex", alignItems: "center", gap: 12,
                    padding: "10px 0",
                    borderBottom: i < 7 ? `1px solid ${lrDivider}` : "none",
                  }}
                >
                  {/* Avatar */}
                  <div style={{ position: "relative", flexShrink: 0 }}>
                    <div style={{ width: 42, height: 42, borderRadius: 21, background: u.color, display: "flex", alignItems: "center", justifyContent: "center" }}>
                      <span style={{ color: "white", fontSize: 13, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>{u.initials}</span>
                    </div>
                    {u.online && <div style={{ position: "absolute", bottom: 1, right: 1, width: 10, height: 10, borderRadius: 5, background: "#22C55E", border: `2px solid ${lrLight ? "#F5F4FF" : "#0a0519"}` }} />}
                  </div>
                  {/* Info */}
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                      <span style={{ color: lrSheetText, fontSize: 13, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{u.name}</span>
                      <div style={{ background: "linear-gradient(90deg,#7C3AED,#EC4899)", borderRadius: 8, padding: "1px 7px" }}>
                        <span style={{ color: "white", fontSize: 9, fontWeight: 800, fontFamily: "'Outfit',sans-serif", letterSpacing: 0.3 }}>Lv.{u.level}</span>
                      </div>
                    </div>
                    <span style={{ color: lrSheetSub, fontSize: 11, fontFamily: "'Outfit',sans-serif" }}>{u.handle}</span>
                  </div>
                  {/* Diamonds */}
                  <div style={{ display: "flex", alignItems: "center", gap: 4, flexShrink: 0 }}>
                    <span style={{ fontSize: 12 }}>💎</span>
                    <span style={{ color: lrLight ? "#6D28D9" : "#93C5FD", fontSize: 12, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{u.diamonds}</span>
                  </div>
                </div>
              ))}
            </div>
            <div style={{ height: 16 }} />
          </div>
        </div>
      )}

      {/* ── Gift bottom sheet ── */}
      {showGiftSheet && (
        <div
          style={{ position: "absolute", inset: 0, zIndex: 100 }}
          onClick={(e) => {
            if (e.target === e.currentTarget) {
              setGiftSheetClosing(true)
              setTimeout(() => setShowGiftSheet(false), 340)
            }
          }}
        >
          <div style={{ position: "absolute", inset: 0, background: giftSheetClosing ? "transparent" : "rgba(0,0,0,0.5)", transition: "background 0.3s", backdropFilter: "blur(3px)" }} />
          <div
            style={{
              position: "absolute",
              bottom: 0,
              left: 0,
              right: 0,
              height: "52%",
              background: lrSheetBg,
              borderRadius: "22px 22px 0 0",
              border: `1px solid ${lrLight ? "rgba(219,39,119,0.16)" : "rgba(236,72,153,0.2)"}`,
              borderBottom: "none",
              transform: `translateY(${giftSheetClosing ? "100%" : `${Math.max(0, giftSheetDragY)}px`})`,
              transition: isGiftDragging.current ? "none" : giftSheetClosing ? "transform 0.34s cubic-bezier(0.4,0,1,1)" : giftSheetSettled ? "none" : "transform 0.42s cubic-bezier(0.22,1,0.36,1)",
              willChange: "transform",
              display: "flex",
              flexDirection: "column",
              overflow: "hidden",
            }}
            onPointerDown={(e) => {
              isGiftDragging.current = true
              giftDragStartY.current = e.clientY - giftSheetDragY
              e.currentTarget.setPointerCapture(e.pointerId)
            }}
            onPointerMove={(e) => {
              if (!isGiftDragging.current) return
              setGiftSheetDragY(Math.max(0, e.clientY - giftDragStartY.current))
            }}
            onPointerUp={() => {
              isGiftDragging.current = false
              if (giftSheetDragY > 80) {
                setGiftSheetClosing(true)
                setTimeout(() => setShowGiftSheet(false), 340)
              } else {
                setGiftSheetDragY(0)
              }
            }}
            onAnimationEnd={() => { if (!giftSheetClosing) setGiftSheetSettled(true) }}
          >
            {/* Handle */}
            <div style={{ display: "flex", justifyContent: "center", paddingTop: 12, paddingBottom: 4, flexShrink: 0 }}>
              <div style={{ width: 36, height: 4, borderRadius: 2, background: lrLight ? "rgba(109,40,217,0.18)" : "rgba(255,255,255,0.18)" }} />
            </div>

            {/* Header */}
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", padding: "8px 20px 10px", flexShrink: 0 }}>
              <span style={{ color: lrSheetText, fontSize: 15, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>Send a Gift</span>
              <div style={{ display: "flex", alignItems: "center", gap: 5, background: "rgba(251,191,36,0.15)", border: "1px solid rgba(251,191,36,0.3)", borderRadius: 20, padding: "4px 10px" }}>
                <span style={{ fontSize: 13 }}>🪙</span>
                <span style={{ color: "#FBBF24", fontSize: 12, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{coins.toLocaleString()}</span>
              </div>
            </div>

            {/* Category tabs */}
            <div style={{ display: "flex", gap: 6, padding: "0 16px 10px", flexShrink: 0 }}>
              {(["popular","special","lucky"] as const).map((cat) => (
                <button key={cat} onClick={() => setGiftCategory(cat)}
                  style={{ flex: 1, height: 30, borderRadius: 15, border: `1px solid ${giftCategory===cat ? "rgba(236,72,153,0.5)" : lrBtnBorder}`, background: giftCategory===cat ? "rgba(236,72,153,0.18)" : lrBtnBg, color: giftCategory===cat ? "#EC4899" : lrSheetSub, fontFamily: "'Outfit',sans-serif", fontSize: 11, fontWeight: 700, cursor: "pointer", textTransform: "capitalize" }}>
                  {cat === "popular" ? "🔥 Popular" : cat === "special" ? "✨ Special" : "🍀 Lucky"}
                </button>
              ))}
            </div>

            {/* Gift grid */}
            {giftCategory !== "lucky" ? (
              <div style={{ display: "grid", gridTemplateColumns: "repeat(4,1fr)", gap: "8px 6px", padding: "0 14px", overflowY: "auto", flex: 1 }}>
                {(giftCategory === "popular" ? GIFTS_DATA.slice(0, 8) : GIFTS_DATA.slice(0, 8).reverse()).map((g, gi) => (
                  <button key={gi}
                    onClick={() => { sendGift(g.emoji); buyGift(g); setGiftSheetClosing(true); setTimeout(() => setShowGiftSheet(false), 340) }}
                    style={{ display: "flex", flexDirection: "column", alignItems: "center", gap: 5, background: lrLight ? "rgba(109,40,217,0.07)" : "rgba(255,255,255,0.06)", border: `1px solid ${lrLight ? "rgba(109,40,217,0.12)" : "rgba(255,255,255,0.08)"}`, borderRadius: 14, padding: "12px 4px 8px", cursor: "pointer" }}
                  >
                    <span style={{ fontSize: 24 }}>{g.emoji}</span>
                    <span style={{ color: lrSheetSub, fontSize: 10, fontFamily: "'Outfit',sans-serif", fontWeight: 600, textAlign: "center" }}>{g.name}</span>
                    <div style={{ display: "flex", alignItems: "center", gap: 2 }}>
                      <span style={{ fontSize: 9 }}>🪙</span>
                      <span style={{ color: "#FBBF24", fontSize: 10, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{g.coins}</span>
                    </div>
                  </button>
                ))}
              </div>
            ) : (
              <div style={{ flex: 1, display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", padding: "0 20px" }}>
                <div style={{ width: 120, height: 120, borderRadius: 60, background: "linear-gradient(135deg,rgba(236,72,153,0.2),rgba(139,92,246,0.2))", border: "2px dashed rgba(236,72,153,0.4)", display: "flex", alignItems: "center", justifyContent: "center", marginBottom: 14 }}>
                  <span style={{ fontSize: 48 }}>🍀</span>
                </div>
                <div style={{ color: lrSheetText, fontSize: 15, fontWeight: 700, fontFamily: "'Outfit',sans-serif", marginBottom: 6 }}>Lucky Spin</div>
                <div style={{ color: lrSheetSub, fontSize: 12, fontFamily: "'Outfit',sans-serif", textAlign: "center", marginBottom: 18, lineHeight: 1.5 }}>Spin to win rare gifts!{"\n"}You might get something special 🎁</div>
                <button onClick={() => { if (coins >= 50) { setCoins((c) => c - 50); sendGift(["💎","🚀","🎭","👑","🌟"][Math.floor(Math.random()*5)]) } }} style={{ background: "linear-gradient(135deg,#EC4899,#8B5CF6)", border: "none", borderRadius: 22, padding: "12px 36px", color: "white", fontSize: 14, fontWeight: 700, fontFamily: "'Outfit',sans-serif", cursor: "pointer" }}>
                  Spin for 🪙 50
                </button>
              </div>
            )}
            <div style={{ height: 16, flexShrink: 0 }} />
          </div>
        </div>
      )}

      {/* ── More bottom sheet ── */}
      {showMoreSheet && (
        <div
          style={{ position: "absolute", inset: 0, zIndex: 100 }}
          onClick={(e) => {
            if (e.target === e.currentTarget) {
              setSheetClosing(true)
              setTimeout(() => setShowMoreSheet(false), 340)
            }
          }}
        >
          {/* Scrim */}
          <div
            style={{
              position: "absolute",
              inset: 0,
              background: sheetClosing ? "transparent" : "rgba(0,0,0,0.45)",
              transition: "background 0.3s",
              backdropFilter: "blur(2px)",
            }}
          />

          {/* Sheet panel */}
          <div
            style={{
              position: "absolute",
              bottom: 0,
              left: 0,
              right: 0,
              height: "54%",
              background: lrSheetBg,
              borderRadius: "22px 22px 0 0",
              border: `1px solid ${lrSheetBorder}`,
              borderBottom: "none",
              transform: `translateY(${sheetClosing ? "100%" : `${Math.max(0, sheetDragY)}px`})`,
              transition: isDragging.current ? "none" : sheetClosing ? "transform 0.34s cubic-bezier(0.4,0,1,1)" : sheetSettled ? "none" : "transform 0.42s cubic-bezier(0.22,1,0.36,1)",
              willChange: "transform",
              display: "flex",
              flexDirection: "column",
              overflow: "hidden",
            }}
            onAnimationEnd={() => { if (!sheetClosing) setSheetSettled(true) }}
            onPointerDown={(e) => {
              isDragging.current = true
              dragStartY.current = e.clientY - sheetDragY
              e.currentTarget.setPointerCapture(e.pointerId)
            }}
            onPointerMove={(e) => {
              if (!isDragging.current) return
              const dy = e.clientY - dragStartY.current
              setSheetDragY(Math.max(0, dy))
            }}
            onPointerUp={() => {
              isDragging.current = false
              if (sheetDragY > 80) {
                setSheetClosing(true)
                setTimeout(() => setShowMoreSheet(false), 340)
              } else {
                setSheetDragY(0)
              }
            }}
          >
            {/* Drag handle */}
            <div style={{ display: "flex", justifyContent: "center", paddingTop: 12, paddingBottom: 8, flexShrink: 0 }}>
              <div style={{ width: 36, height: 4, borderRadius: 2, background: "rgba(255,255,255,0.2)" }} />
            </div>

            {/* Sheet title */}
            <div style={{ paddingLeft: 20, paddingRight: 20, paddingBottom: 16 }}>
              <span style={{ color: lrSheetSub, fontSize: 12, fontFamily: "'Outfit',sans-serif", fontWeight: 600, letterSpacing: 1, textTransform: "uppercase" }}>Controls</span>
            </div>

            {/* Grid of controls */}
            <div style={{ display: "grid", gridTemplateColumns: "repeat(4,1fr)", gap: "14px 8px", padding: "0 16px", overflowY: "auto", flex: 1 }}>
              {([
                {
                  label: camOn ? "Cam On" : "Cam Off",
                  active: camOn,
                  action: () => setCamOn((c) => !c),
                  svg: camOn ? (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M23 7l-7 5 7 5V7z"/><rect x="1" y="5" width="15" height="14" rx="2"/>
                    </svg>
                  ) : (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <line x1="1" y1="1" x2="23" y2="23"/><path d="M21 21H3a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h3m3-3h6l2 3h4a2 2 0 0 1 2 2v9.34"/>
                    </svg>
                  ),
                },
                {
                  label: "Beauty",
                  active: beautyOn,
                  action: () => setBeautyOn((b) => !b),
                  svg: (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2z"/>
                      <path d="M8 14s1.5 2 4 2 4-2 4-2"/>
                      <line x1="9" y1="9" x2="9.01" y2="9"/><line x1="15" y1="9" x2="15.01" y2="9"/>
                    </svg>
                  ),
                },
                {
                  label: "Flip Cam",
                  active: false,
                  action: () => {},
                  svg: (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <polyline points="1 4 1 10 7 10"/><polyline points="23 20 23 14 17 14"/>
                      <path d="M20.49 9A9 9 0 0 0 5.64 5.64L1 10m22 4l-4.64 4.36A9 9 0 0 1 3.51 15"/>
                    </svg>
                  ),
                },
                {
                  label: "Share",
                  active: false,
                  action: () => {},
                  svg: (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/>
                      <line x1="8.59" y1="13.51" x2="15.42" y2="17.49"/><line x1="15.41" y1="6.51" x2="8.59" y2="10.49"/>
                    </svg>
                  ),
                },
                {
                  label: "Analytics",
                  active: false,
                  action: () => {},
                  svg: (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/>
                      <line x1="6" y1="20" x2="6" y2="14"/><line x1="2" y1="20" x2="22" y2="20"/>
                    </svg>
                  ),
                },
                {
                  label: "Shield",
                  active: false,
                  action: () => {},
                  svg: (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
                    </svg>
                  ),
                },
                {
                  label: "Music",
                  active: false,
                  action: () => {},
                  svg: (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>
                    </svg>
                  ),
                },
                {
                  label: appTheme === "dark" ? "Light Mode" : "Dark Mode",
                  active: false,
                  action: toggleTheme,
                  svg: appTheme === "dark" ? (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <circle cx="12" cy="12" r="5"/>
                      <line x1="12" y1="1" x2="12" y2="3"/><line x1="12" y1="21" x2="12" y2="23"/>
                      <line x1="4.22" y1="4.22" x2="5.64" y2="5.64"/><line x1="18.36" y1="18.36" x2="19.78" y2="19.78"/>
                      <line x1="1" y1="12" x2="3" y2="12"/><line x1="21" y1="12" x2="23" y2="12"/>
                      <line x1="4.22" y1="19.78" x2="5.64" y2="18.36"/><line x1="18.36" y1="5.64" x2="19.78" y2="4.22"/>
                    </svg>
                  ) : (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>
                    </svg>
                  ),
                },
                {
                  label: "Settings",
                  active: false,
                  action: () => {},
                  svg: (
                    <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                      <circle cx="12" cy="12" r="3"/>
                      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>
                    </svg>
                  ),
                },
              ] as { label: string; active: boolean; action: () => void; svg: React.ReactNode }[]).map((item, i) => (
                <button
                  key={i}
                  onClick={item.action}
                  style={{
                    display: "flex", flexDirection: "column", alignItems: "center", gap: 9,
                    background: item.active
                      ? (lrLight ? "rgba(109,40,217,0.14)" : "rgba(139,92,246,0.22)")
                      : (lrLight ? "rgba(109,40,217,0.06)" : "rgba(255,255,255,0.06)"),
                    border: item.active
                      ? `1px solid ${lrLight ? "rgba(109,40,217,0.4)" : "rgba(139,92,246,0.5)"}`
                      : `1px solid ${lrLight ? "rgba(109,40,217,0.1)" : "rgba(255,255,255,0.08)"}`,
                    borderRadius: 16, padding: "16px 6px 12px", cursor: "pointer", transition: "background 0.15s",
                  }}
                >
                  <div style={{ color: item.active ? (lrLight ? "#6D28D9" : "#c4b5fd") : (lrLight ? "#7C3AED" : "rgba(255,255,255,0.8)"), display: "flex" }}>{item.svg}</div>
                  <span style={{ color: item.active ? (lrLight ? "#6D28D9" : "#c4b5fd") : lrSheetSub, fontSize: 10, fontFamily: "'Outfit',sans-serif", fontWeight: 600, textAlign: "center", lineHeight: 1.2 }}>{item.label}</span>
                </button>
              ))}
            </div>

            {/* Settings row with theme toggle */}
            <div style={{ margin: "12px 16px 0", borderTop: `1px solid ${lrDivider}`, paddingTop: 14, display: "flex", alignItems: "center", justifyContent: "space-between" }}>
              <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
                <div style={{ width: 36, height: 36, borderRadius: 10, background: lrLight ? "rgba(109,40,217,0.08)" : "rgba(255,255,255,0.07)", border: `1px solid ${lrLight ? "rgba(109,40,217,0.12)" : "rgba(255,255,255,0.1)"}`, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke={lrLight ? "#7C3AED" : "rgba(255,255,255,0.75)"} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
                    <circle cx="12" cy="12" r="3"/>
                    <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>
                  </svg>
                </div>
                <span style={{ color: lrSheetText, fontSize: 14, fontFamily: "'Outfit',sans-serif", fontWeight: 600 }}>Settings</span>
              </div>
              {/* Theme toggle on right */}
              <button
                onClick={toggleTheme}
                style={{
                  display: "flex", alignItems: "center", gap: 7,
                  background: lrLight ? "rgba(109,40,217,0.1)" : "rgba(167,139,250,0.15)",
                  border: `1px solid ${lrLight ? "rgba(109,40,217,0.25)" : "rgba(167,139,250,0.3)"}`,
                  borderRadius: 20, padding: "6px 14px 6px 10px", cursor: "pointer",
                }}
              >
                {lrLight ? (
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="#7C3AED" strokeWidth="2" strokeLinecap="round"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>
                ) : (
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="#c4b5fd" strokeWidth="2" strokeLinecap="round">
                    <circle cx="12" cy="12" r="5"/><line x1="12" y1="1" x2="12" y2="3"/><line x1="12" y1="21" x2="12" y2="23"/>
                    <line x1="4.22" y1="4.22" x2="5.64" y2="5.64"/><line x1="18.36" y1="18.36" x2="19.78" y2="19.78"/>
                    <line x1="1" y1="12" x2="3" y2="12"/><line x1="21" y1="12" x2="23" y2="12"/>
                    <line x1="4.22" y1="19.78" x2="5.64" y2="18.36"/><line x1="18.36" y1="5.64" x2="19.78" y2="4.22"/>
                  </svg>
                )}
                <span style={{ color: lrLight ? "#6D28D9" : "#c4b5fd", fontSize: 12, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>
                  {lrLight ? "Dark" : "Light"}
                </span>
              </button>
            </div>

            {/* Bottom safe area */}
            <div style={{ height: 20 }} />
          </div>
        </div>
      )}

      {/* ── Games sheet ── */}
      {showGamesSheet && (
        <div style={{ position: "absolute", inset: 0, zIndex: 100 }}
          onClick={(e) => { if (e.target === e.currentTarget) { setGamesSheetClosing(true); setTimeout(() => setShowGamesSheet(false), 340) } }}>
          <div style={{ position: "absolute", inset: 0, background: gamesSheetClosing ? "transparent" : "rgba(0,0,0,0.5)", transition: "background 0.3s", backdropFilter: "blur(3px)" }} />
          <div
            style={{
              position: "absolute", bottom: 0, left: 0, right: 0, height: "68%",
              background: lrSheetBg, borderRadius: "24px 24px 0 0",
              border: `1px solid ${lrLight ? "rgba(16,185,129,0.18)" : "rgba(16,185,129,0.22)"}`, borderBottom: "none",
              transform: `translateY(${gamesSheetClosing ? "100%" : `${Math.max(0, gamesSheetDragY)}px`})`,
              transition: isGamesSheetDragging.current ? "none" : gamesSheetClosing ? "transform 0.34s cubic-bezier(0.4,0,1,1)" : gamesSheetSettled ? "none" : "transform 0.42s cubic-bezier(0.22,1,0.36,1)",
              willChange: "transform", display: "flex", flexDirection: "column", overflow: "hidden",
            }}
            onPointerDown={(e) => { isGamesSheetDragging.current = true; gamesSheetDragStartY.current = e.clientY - gamesSheetDragY; e.currentTarget.setPointerCapture(e.pointerId) }}
            onPointerMove={(e) => { if (!isGamesSheetDragging.current) return; setGamesSheetDragY(Math.max(0, e.clientY - gamesSheetDragStartY.current)) }}
            onPointerUp={() => { isGamesSheetDragging.current = false; if (gamesSheetDragY > 80) { setGamesSheetClosing(true); setTimeout(() => setShowGamesSheet(false), 340) } else setGamesSheetDragY(0) }}
            onAnimationEnd={() => { if (!gamesSheetClosing) setGamesSheetSettled(true) }}
          >
            <div style={{ display: "flex", justifyContent: "center", paddingTop: 12, paddingBottom: 4, flexShrink: 0 }}>
              <div style={{ width: 36, height: 4, borderRadius: 2, background: lrLight ? "rgba(109,40,217,0.18)" : "rgba(255,255,255,0.18)" }} />
            </div>
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", padding: "8px 20px 14px", flexShrink: 0 }}>
              <div>
                <div style={{ color: lrSheetText, fontSize: 16, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>Live Games</div>
                <div style={{ color: lrSheetSub, fontSize: 12, fontFamily: "'Outfit',sans-serif" }}>Play together with your viewers</div>
              </div>
              <button onClick={() => { setGamesSheetClosing(true); setTimeout(() => setShowGamesSheet(false), 340) }}
                style={{ width: 30, height: 30, borderRadius: 15, background: lrBtnBg, border: `1px solid ${lrBtnBorder}`, display: "flex", alignItems: "center", justifyContent: "center", cursor: "pointer" }}>
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke={lrText} strokeWidth="2.2" strokeLinecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>
              </button>
            </div>
            <div style={{ flex: 1, overflowY: "auto", padding: "0 16px 16px" }}>
              {[
                { name: "Lucky Wheel", desc: "Spin to win prizes!", emoji: "🎡", players: "2.1K playing", color: "rgba(251,191,36,0.15)", border: "rgba(251,191,36,0.3)", tag: "HOT" },
                { name: "Guess the Song", desc: "Musical challenge with viewers", emoji: "🎵", players: "850 playing", color: "rgba(139,92,246,0.15)", border: "rgba(139,92,246,0.3)", tag: "NEW" },
                { name: "Trivia Blitz", desc: "Fast questions, big scores", emoji: "⚡", players: "1.4K playing", color: "rgba(16,185,129,0.15)", border: "rgba(16,185,129,0.3)", tag: "" },
                { name: "Battle Royale", desc: "Compete live against all viewers", emoji: "⚔️", players: "3.7K playing", color: "rgba(239,68,68,0.15)", border: "rgba(239,68,68,0.3)", tag: "LIVE" },
                { name: "Word Storm", desc: "Fast-paced word game", emoji: "📝", players: "620 playing", color: "rgba(59,130,246,0.15)", border: "rgba(59,130,246,0.3)", tag: "" },
                { name: "Emoji Decode", desc: "Guess the phrase from emojis", emoji: "😂", players: "990 playing", color: "rgba(236,72,153,0.15)", border: "rgba(236,72,153,0.3)", tag: "" },
              ].map((game, i) => (
                <div key={i} style={{ display: "flex", alignItems: "center", gap: 14, padding: "12px 14px", background: game.color, border: `1px solid ${game.border}`, borderRadius: 16, marginBottom: 10, cursor: "pointer" }}>
                  <div style={{ width: 52, height: 52, borderRadius: 14, background: game.color, border: `1.5px solid ${game.border}`, display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                    <span style={{ fontSize: 28 }}>{game.emoji}</span>
                  </div>
                  <div style={{ flex: 1, minWidth: 0 }}>
                    <div style={{ display: "flex", alignItems: "center", gap: 7 }}>
                      <span style={{ color: lrSheetText, fontSize: 14, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>{game.name}</span>
                      {game.tag && <div style={{ background: game.tag === "HOT" ? "rgba(251,191,36,0.25)" : game.tag === "NEW" ? "rgba(139,92,246,0.25)" : "rgba(239,68,68,0.25)", border: `1px solid ${game.tag === "HOT" ? "rgba(251,191,36,0.5)" : game.tag === "NEW" ? "rgba(139,92,246,0.5)" : "rgba(239,68,68,0.5)"}`, borderRadius: 8, padding: "1px 6px" }}>
                        <span style={{ fontSize: 9, fontWeight: 800, color: game.tag === "HOT" ? "#FBBF24" : game.tag === "NEW" ? "#A78BFA" : "#F87171", fontFamily: "'Outfit',sans-serif" }}>{game.tag}</span>
                      </div>}
                    </div>
                    <div style={{ color: lrSheetSub, fontSize: 11, fontFamily: "'Outfit',sans-serif", marginTop: 2 }}>{game.desc}</div>
                    <div style={{ color: lrSheetSub, fontSize: 10, fontFamily: "'Outfit',sans-serif", marginTop: 3, display: "flex", alignItems: "center", gap: 4 }}>
                      <span style={{ width: 6, height: 6, borderRadius: 3, background: "#22C55E", display: "inline-block" }} />
                      {game.players}
                    </div>
                  </div>
                  <button style={{ flexShrink: 0, background: "linear-gradient(135deg,#10B981,#3B82F6)", border: "none", borderRadius: 20, padding: "7px 16px", color: "white", fontSize: 12, fontWeight: 700, fontFamily: "'Outfit',sans-serif", cursor: "pointer" }}>Play</button>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {/* ── Host Profile sheet ── */}
      {showHostProfile && (
        <div
          style={{ position: "absolute", inset: 0, zIndex: 101 }}
          onClick={(e) => { if (e.target === e.currentTarget) { setHostProfileClosing(true); setTimeout(() => setShowHostProfile(false), 340) } }}
        >
          <div style={{ position: "absolute", inset: 0, background: hostProfileClosing ? "transparent" : "rgba(0,0,0,0.5)", transition: "background 0.3s", backdropFilter: "blur(4px)" }} />
          <div
            style={{
              position: "absolute", bottom: 0, left: 0, right: 0, height: "72%",
              background: lrSheetBg,
              borderRadius: "26px 26px 0 0",
              border: `1px solid ${lrSheetBorder}`, borderBottom: "none",
              transform: `translateY(${hostProfileClosing ? "100%" : `${Math.max(0, hostProfileDragY)}px`})`,
              transition: isHostProfileDragging.current ? "none" : hostProfileClosing ? "transform 0.34s cubic-bezier(0.4,0,1,1)" : hostProfileSettled ? "none" : "transform 0.42s cubic-bezier(0.22,1,0.36,1)",
              willChange: "transform", display: "flex", flexDirection: "column", overflow: "hidden",
            }}
            onPointerDown={(e) => { isHostProfileDragging.current = true; hostProfileDragStartY.current = e.clientY - hostProfileDragY; e.currentTarget.setPointerCapture(e.pointerId) }}
            onPointerMove={(e) => { if (!isHostProfileDragging.current) return; setHostProfileDragY(Math.max(0, e.clientY - hostProfileDragStartY.current)) }}
            onPointerUp={() => {
              isHostProfileDragging.current = false
              if (hostProfileDragY > 100) { setHostProfileClosing(true); setTimeout(() => setShowHostProfile(false), 340) }
              else setHostProfileDragY(0)
            }}
            onAnimationEnd={() => { if (!hostProfileClosing) setHostProfileSettled(true) }}
          >
            {/* Handle */}
            <div style={{ display: "flex", justifyContent: "center", paddingTop: 12, paddingBottom: 4, flexShrink: 0 }}>
              <div style={{ width: 36, height: 4, borderRadius: 2, background: lrLight ? "rgba(109,40,217,0.18)" : "rgba(255,255,255,0.18)" }} />
            </div>

            {/* Cover banner */}
            <div style={{ height: 80, background: "linear-gradient(135deg,#7C3AED 0%,#EC4899 100%)", margin: "8px 16px 0", borderRadius: 16, flexShrink: 0, display: "flex", alignItems: "flex-end", padding: "0 16px 12px" }}>
              <span style={{ color: "rgba(255,255,255,0.7)", fontSize: 11, fontFamily: "'Outfit',sans-serif" }}>🌟 Top Creator · Verified Host</span>
            </div>

            {/* Avatar + name row */}
            <div style={{ padding: "0 20px", flexShrink: 0 }}>
              <div style={{ display: "flex", alignItems: "flex-end", justifyContent: "space-between", marginTop: -24 }}>
                <div style={{ width: 60, height: 60, borderRadius: 30, background: "linear-gradient(135deg,#7C3AED,#EC4899)", border: `3px solid ${lrLight ? "#F5F4FF" : "#0a0519"}`, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                    <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/>
                  </svg>
                </div>
                <button style={{ background: "linear-gradient(135deg,#7C3AED,#EC4899)", border: "none", borderRadius: 20, padding: "8px 20px", color: "white", fontSize: 13, fontFamily: "'Outfit',sans-serif", fontWeight: 700, cursor: "pointer" }}>
                  Follow
                </button>
              </div>

              <div style={{ marginTop: 10 }}>
                <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                  <span style={{ color: lrSheetText, fontSize: 18, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>Xani Live</span>
                  <div style={{ background: "linear-gradient(90deg,#7C3AED,#EC4899)", borderRadius: 8, padding: "2px 8px" }}>
                    <span style={{ color: "white", fontSize: 10, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>Lv. 72</span>
                  </div>
                </div>
                <span style={{ color: lrSheetSub, fontSize: 12, fontFamily: "'Outfit',sans-serif" }}>@xani_live · Host</span>
              </div>
            </div>

            {/* Stats row */}
            <div style={{ display: "flex", gap: 0, margin: "14px 20px 0", background: lrLight ? "rgba(109,40,217,0.06)" : "rgba(255,255,255,0.05)", borderRadius: 14, border: `1px solid ${lrDivider}`, overflow: "hidden", flexShrink: 0 }}>
              {[
                { label: "Followers", value: "84.2K" },
                { label: "Following", value: "312" },
                { label: "💎 Received", value: "2.1M" },
              ].map((s, i) => (
                <div key={i} style={{ flex: 1, display: "flex", flexDirection: "column", alignItems: "center", padding: "12px 6px", borderLeft: i > 0 ? `1px solid ${lrDivider}` : "none" }}>
                  <span style={{ color: lrSheetText, fontSize: 15, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>{s.value}</span>
                  <span style={{ color: lrSheetSub, fontSize: 10, fontFamily: "'Outfit',sans-serif", marginTop: 2 }}>{s.label}</span>
                </div>
              ))}
            </div>

            {/* Bio */}
            <div style={{ margin: "14px 20px 0", flexShrink: 0 }}>
              <p style={{ margin: 0, color: lrSheetSub, fontSize: 13, fontFamily: "'Outfit',sans-serif", lineHeight: 1.6 }}>
                Creating vibes daily ✨ Music, art & good energy. Live every day at 8PM! 🎵
              </p>
            </div>

            {/* Recent live stats */}
            <div style={{ margin: "14px 20px 0", display: "flex", gap: 10, flexShrink: 0 }}>
              {[
                { icon: "👁", label: "Avg. viewers", val: "1.4K" },
                { icon: "⏱", label: "Avg. duration", val: "2h 15m" },
                { icon: "🎁", label: "Gifts today", val: "48" },
              ].map((s, i) => (
                <div key={i} style={{ flex: 1, background: lrLight ? "rgba(109,40,217,0.06)" : "rgba(255,255,255,0.05)", border: `1px solid ${lrDivider}`, borderRadius: 12, padding: "10px 8px", display: "flex", flexDirection: "column", alignItems: "center", gap: 4 }}>
                  <span style={{ fontSize: 16 }}>{s.icon}</span>
                  <span style={{ color: lrSheetText, fontSize: 13, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{s.val}</span>
                  <span style={{ color: lrSheetSub, fontSize: 9, fontFamily: "'Outfit',sans-serif", textAlign: "center" }}>{s.label}</span>
                </div>
              ))}
            </div>

            <div style={{ height: 24 }} />
          </div>
        </div>
      )}

      <style>{`
        @keyframes lrGiftFloat {
          0%   { transform: translateY(0) scale(1);   opacity: 1; }
          80%  { opacity: 0.8; }
          100% { transform: translateY(-220px) scale(1.5); opacity: 0; }
        }
        @keyframes lrHeartFloat {
          0%   { transform: translateY(0) scale(0.8); opacity: 1; }
          100% { transform: translateY(-160px) scale(1.3); opacity: 0; }
        }
      `}</style>
    </div>
  )
}

// ─── Live Setup Screen ─────────────────────────────────────────────────────────
function LiveSetupScreen({
  onClose,
  onGoLive,
}: {
  onClose: () => void
  onGoLive: () => void
}) {
  const [title, setTitle] = useState("")
  const [broadcastType, setBroadcastType] = useState<"video" | "audio">("video")
  const [slideDir, setSlideDir] = useState<"left" | "right" | null>(null)
  const [animKey, setAnimKey] = useState(0)
  const [privacy, setPrivacy] = useState<"public" | "friends" | "private">(
    "public",
  )
  const [password, setPassword] = useState("")
  const [flipped, setFlipped] = useState(false)
  const [bannerUrl, setBannerUrl] = useState<string | null>(null)
  const bannerFileRef = useRef<HTMLInputElement>(null)
  const [seats, setSeats] = useState<number | "custom" | null>(null)
  const [customSeats, setCustomSeats] = useState("")
  const [showSeatArrange, setShowSeatArrange] = useState(false)
  const [suggestions] = useState(() => pickRandomSuggestions(5))
  const [liveRoomData, setLiveRoomData] = useState<LiveRoomData | null>(null)

  const [closing, setClosing] = useState(false)

  function handleClose() {
    setClosing(true)
    setTimeout(() => onClose(), 440)
  }

  const isVideo = broadcastType === "video"
  const resolvedSeats =
    seats === "custom"
      ? Math.min(Math.max(1, parseInt(customSeats || "1", 10)), 35)
      : typeof seats === "number"
        ? seats
        : 0
  const canProceed = !isVideo
    ? seats !== null && (seats !== "custom" || parseInt(customSeats || "0") > 0)
    : true

  if (liveRoomData) {
    return <LiveRoomScreen data={liveRoomData} onEnd={onGoLive} />
  }

  if (showSeatArrange && !isVideo) {
    return (
      <SeatArrangeScreen
        totalSeats={resolvedSeats}
        onBack={() => setShowSeatArrange(false)}
        onGoLive={(d) => setLiveRoomData({ ...d, title })}
      />
    )
  }

  // Section label style
  const SL = {
    color: "rgba(80,60,130,0.55)",
    fontSize: 11,
    fontFamily: "'Outfit',sans-serif",
    fontWeight: 700,
    letterSpacing: 1.1,
    textTransform: "uppercase" as const,
    marginBottom: 10,
    display: "block",
  }

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        zIndex: 70,
        display: "flex",
        flexDirection: "column",
        overflow: "hidden",
        background: "#F5F4FF",
        animation: closing
          ? "slideOutRight 0.44s cubic-bezier(0.22,1,0.36,1) forwards"
          : `slideInLeft 0.38s cubic-bezier(0.22,1,0.36,1) forwards`,
      }}
    >
      <style>{`
        @keyframes slideInLeft  { from { transform:translateX(100%); opacity:0.6; } to { transform:translateX(0); opacity:1; } }
        @keyframes slideOutRight{ from { transform:translateX(0);    opacity:1; } to { transform:translateX(100%); opacity:0; } }
        @keyframes slideInFromLeft { from { transform:translateX(-100%); opacity:0.6; } to { transform:translateX(0); opacity:1; } }
        @keyframes slideOutLeft { from { transform: translateX(0); opacity:1; } to { transform:translateX(-100%); opacity:0; } }
        @keyframes tabSlideLeft  { from { transform:translateX(60px);  opacity:0; } to { transform:translateX(0); opacity:1; } }
        @keyframes tabSlideRight { from { transform:translateX(-60px); opacity:0; } to { transform:translateX(0); opacity:1; } }
        .live-setup-input::placeholder { color: rgba(100,90,140,0.45); }
        .live-chip:active { transform: scale(0.94); }
        .live-btn-primary:active { transform: scale(0.97); box-shadow: 0 2px 14px rgba(124,58,237,0.35) !important; }
      `}</style>

      {/* ── Background — light lavender with subtle gradient ── */}
      <div style={{ position: "absolute", inset: 0, background: "linear-gradient(160deg,#F0EEFF 0%,#F7F5FF 40%,#EEF2FF 70%,#F5F4FF 100%)", pointerEvents: "none" }} />
      <div style={{ position: "absolute", top: -120, right: -80, width: 340, height: 340, background: "radial-gradient(circle,rgba(124,58,237,0.12) 0%,transparent 65%)", pointerEvents: "none" }} />
      <div style={{ position: "absolute", bottom: -80, left: -60, width: 280, height: 280, background: "radial-gradient(circle,rgba(236,72,153,0.09) 0%,transparent 65%)", pointerEvents: "none" }} />

      {/* ── Top bar ── */}
      <div
        style={{
          position: "relative",
          zIndex: 2,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "52px 18px 14px",
        }}
      >
        <button
          onClick={handleClose}
          style={{
            width: 40, height: 40, borderRadius: 20,
            background: "rgba(124,58,237,0.1)",
            border: "1px solid rgba(124,58,237,0.15)",
            cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center",
            transition: "background 0.15s",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <path d="M4 4l10 10M14 4L4 14" stroke="#7C3AED" strokeWidth="2" strokeLinecap="round" />
          </svg>
        </button>

        {/* Video / Audio pill */}
        <div style={{ display: "flex", background: "rgba(124,58,237,0.08)", borderRadius: 24, padding: 3, gap: 2, border: "1px solid rgba(124,58,237,0.15)" }}>
          {(["video", "audio"] as const).map((t) => (
            <button
              key={t}
              onClick={() => {
                if (t === broadcastType) return
                setSlideDir(t === "audio" ? "left" : "right")
                setAnimKey((k) => k + 1)
                setBroadcastType(t)
              }}
              style={{
                padding: "8px 22px", borderRadius: 20, border: "none", cursor: "pointer",
                background: broadcastType === t ? "#7C3AED" : "transparent",
                color: broadcastType === t ? "white" : "rgba(100,80,160,0.65)",
                fontSize: 13, fontFamily: "'Outfit',sans-serif", fontWeight: 700,
                transition: "all 0.22s cubic-bezier(0.22,1,0.36,1)",
                boxShadow: broadcastType === t ? "0 2px 10px rgba(124,58,237,0.35)" : "none",
              }}
            >
              {t === "video" ? "Video" : "Audio"}
            </button>
          ))}
        </div>

        {isVideo ? (
          <button
            onClick={() => setFlipped((f) => !f)}
            style={{
              width: 40, height: 40, borderRadius: 20,
              background: "rgba(124,58,237,0.1)",
              border: "1px solid rgba(124,58,237,0.15)",
              cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center",
              transition: "background 0.15s",
            }}
          >
            <svg width="19" height="19" viewBox="0 0 20 20" fill="none">
              <path d="M3 7a7 7 0 0 1 13.5-1.5" stroke="#7C3AED" strokeWidth="1.6" strokeLinecap="round" />
              <path d="M17 13A7 7 0 0 1 3.5 14.5" stroke="#7C3AED" strokeWidth="1.6" strokeLinecap="round" />
              <path d="M14.5 5l2-2 2 2M5.5 15l-2 2-2-2" stroke="#7C3AED" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
            </svg>
          </button>
        ) : (
          <div style={{ width: 40 }} />
        )}
      </div>

      {/* ── Page title ── */}
      <div
        key={`title-${animKey}`}
        style={{
          position: "relative", zIndex: 2, padding: "0 18px 4px",
          animation: slideDir ? `${slideDir === "left" ? "tabSlideLeft" : "tabSlideRight"} 0.32s cubic-bezier(0.22,1,0.36,1) both` : "none",
        }}
      >
        <h2 style={{ margin: 0, fontSize: 22, fontFamily: "'Outfit',sans-serif", fontWeight: 800, color: "#1E0A50", letterSpacing: -0.4 }}>
          {isVideo ? "Start a Video Live" : "Start an Audio Room"}
        </h2>
        <p style={{ margin: "3px 0 0", fontSize: 13, fontFamily: "'Outfit',sans-serif", fontWeight: 400, color: "rgba(100,80,160,0.6)" }}>
          {isVideo ? "You'll be visible on camera." : "Listeners join to hear you speak."}
        </p>
      </div>

      {/* ── Audio header ── */}
      {!isVideo && (
        <div style={{ position: "relative", zIndex: 2, display: "flex", alignItems: "center", gap: 14, padding: "12px 18px 4px" }}>
          <div style={{ width: 52, height: 52, borderRadius: 26, background: "linear-gradient(135deg,#7C3AED,#EC4899)", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0, boxShadow: "0 4px 16px rgba(124,58,237,0.3)" }}>
            <svg width="24" height="24" viewBox="0 0 26 26" fill="none">
              <rect x="9" y="2" width="8" height="14" rx="4" stroke="white" strokeWidth="1.8" />
              <path d="M4 13c0 5 4 9 9 9s9-4 9-9" stroke="white" strokeWidth="1.8" strokeLinecap="round" />
              <line x1="13" y1="22" x2="13" y2="25" stroke="white" strokeWidth="1.8" strokeLinecap="round" />
            </svg>
          </div>
          <div>
            <div style={{ color: "#1E0A50", fontSize: 15, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>Audio Room</div>
            <div style={{ color: "rgba(100,80,160,0.55)", fontSize: 12, fontFamily: "'Outfit',sans-serif", marginTop: 1 }}>Live voice with speakers &amp; audience</div>
          </div>
        </div>
      )}

      {/* ── Scrollable form (slides on tab change) ── */}
      <div
        key={`form-${animKey}`}
        style={{
          position: "relative", zIndex: 2, flex: 1, overflowY: "auto",
          scrollbarWidth: "none", paddingBottom: 120,
          animation: slideDir ? `${slideDir === "left" ? "tabSlideLeft" : "tabSlideRight"} 0.32s cubic-bezier(0.22,1,0.36,1) both` : "none",
        }}
      >
        <div style={{ display: "flex", flexDirection: "column", gap: 20, padding: "12px 18px 0" }}>

          {/* Listing Banner */}
          <div>
            <span style={SL}>Listing Banner{!isVideo && <span style={{ fontWeight: 400, textTransform: "none", letterSpacing: 0, opacity: 0.55 }}> — optional</span>}</span>
            <input ref={bannerFileRef} type="file" accept="image/*" style={{ display: "none" }}
              onChange={(e) => { const file = e.target.files?.[0]; if (file) setBannerUrl(URL.createObjectURL(file)); if (bannerFileRef.current) bannerFileRef.current.value = "" }}
            />
            {bannerUrl && (
              <div style={{ position: "relative", borderRadius: 14, overflow: "hidden", height: 110, marginBottom: 10 }}>
                <img src={bannerUrl} alt="" style={{ width: "100%", height: "100%", objectFit: "cover" }} />
                <button onClick={() => setBannerUrl(null)} style={{ position: "absolute", top: 8, right: 8, width: 26, height: 26, borderRadius: 13, background: "rgba(0,0,0,0.5)", border: "none", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <svg width="11" height="11" viewBox="0 0 12 12" fill="none"><path d="M2 2l8 8M10 2L2 10" stroke="white" strokeWidth="1.6" strokeLinecap="round" /></svg>
                </button>
              </div>
            )}
            <div style={{ display: "flex", gap: 8, overflowX: "auto", scrollbarWidth: "none" }}>
              <button onClick={() => bannerFileRef.current?.click()} style={{ flexShrink: 0, width: 68, height: 54, borderRadius: 12, background: "rgba(124,58,237,0.08)", border: "1.5px dashed rgba(124,58,237,0.35)", cursor: "pointer", display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", gap: 3 }}>
                <svg width="16" height="16" viewBox="0 0 18 18" fill="none"><rect x="2" y="4" width="14" height="11" rx="2.5" stroke="#7C3AED" strokeWidth="1.4" /><circle cx="6.5" cy="8.5" r="1.5" stroke="#7C3AED" strokeWidth="1.2" /><path d="M2 13l4-3.5 3 3 2.5-2.5L16 13" stroke="#7C3AED" strokeWidth="1.3" strokeLinejoin="round" /><path d="M13 1v5M10.5 3.5L13 1l2.5 2.5" stroke="#7C3AED" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" /></svg>
                <span style={{ color: "#7C3AED", fontSize: 8, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>Upload</span>
              </button>
              {LIVE_BANNERS.map((src, i) => (
                <button key={i} onClick={() => setBannerUrl(src)} style={{ flexShrink: 0, width: 88, height: 54, borderRadius: 12, overflow: "hidden", padding: 0, cursor: "pointer", border: `2px solid ${bannerUrl === src ? "#7C3AED" : "rgba(124,58,237,0.12)"}`, boxShadow: bannerUrl === src ? "0 0 0 2px rgba(124,58,237,0.2)" : "none", opacity: bannerUrl !== null && bannerUrl !== src ? 0.5 : 1, transition: "all 0.15s" }}>
                  <img src={src} alt="" style={{ width: "100%", height: "100%", objectFit: "cover" }} />
                </button>
              ))}
            </div>
          </div>

          {/* Title */}
          <div>
            <span style={SL}>Title</span>
            <div style={{ background: "white", border: "1.5px solid rgba(124,58,237,0.2)", borderRadius: 14, padding: "12px 14px", display: "flex", alignItems: "center", gap: 8, boxShadow: "0 2px 12px rgba(124,58,237,0.07)" }}>
              <input
                className="live-setup-input"
                placeholder="What's your live about?"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                style={{ flex: 1, background: "transparent", border: "none", outline: "none", color: "#1E0A50", fontSize: 15, fontFamily: "'Outfit',sans-serif", fontWeight: 500 }}
              />
              {title.length > 0 && (
                <button onClick={() => setTitle("")} style={{ background: "none", border: "none", cursor: "pointer", padding: 0, opacity: 0.35, display: "flex" }}>
                  <svg width="14" height="14" viewBox="0 0 14 14" fill="none"><path d="M2 2l10 10M12 2L2 12" stroke="#1E0A50" strokeWidth="1.8" strokeLinecap="round" /></svg>
                </button>
              )}
            </div>
            {/* Suggestion chips — horizontal scroll, icon prefix */}
            <div style={{ display: "flex", gap: 7, marginTop: 10, overflowX: "auto", scrollbarWidth: "none", paddingBottom: 2 }}>
              {suggestions.map((s, i) => (
                <button
                  key={i}
                  className="live-chip"
                  onClick={() => setTitle(s)}
                  style={{
                    flexShrink: 0,
                    padding: "7px 14px",
                    borderRadius: 22,
                    cursor: "pointer",
                    border: `1.5px solid ${title === s ? "#7C3AED" : "rgba(124,58,237,0.18)"}`,
                    background: title === s ? "#7C3AED" : "white",
                    color: title === s ? "white" : "#5B21B6",
                    fontSize: 12.5,
                    fontFamily: "'Outfit',sans-serif",
                    fontWeight: 600,
                    transition: "all 0.16s cubic-bezier(0.22,1,0.36,1)",
                    boxShadow: title === s ? "0 2px 10px rgba(124,58,237,0.3)" : "0 1px 4px rgba(124,58,237,0.08)",
                    whiteSpace: "nowrap",
                  }}
                >
                  {s}
                </button>
              ))}
            </div>
          </div>

          {/* Seats (audio only) */}
          {!isVideo && (
            <div>
              <span style={SL}>Speaker Seats</span>
              <div style={{ display: "flex", gap: 8 }}>
                {([4, 6, 8, 10, "custom"] as const).map((n) => {
                  const active = seats === n
                  return (
                    <button key={String(n)} onClick={() => setSeats(n)} style={{ flex: 1, padding: "13px 0", borderRadius: 12, background: active ? "#7C3AED" : "white", border: `1.5px solid ${active ? "#7C3AED" : "rgba(124,58,237,0.15)"}`, color: active ? "white" : "#5B21B6", fontSize: n === "custom" ? 11 : 14, fontFamily: "'Outfit',sans-serif", fontWeight: active ? 700 : 500, cursor: "pointer", transition: "all 0.15s", boxShadow: active ? "0 2px 10px rgba(124,58,237,0.3)" : "none" }}>
                      {n === "custom" ? "Custom" : String(n)}
                    </button>
                  )
                })}
              </div>
              {seats === "custom" && (
                <div style={{ marginTop: 10, background: "white", border: "1.5px solid rgba(124,58,237,0.2)", borderRadius: 12, padding: "12px 16px", display: "flex", alignItems: "center", gap: 10 }}>
                  <input
                    className="live-setup-input"
                    placeholder="Enter number (max 35)"
                    value={customSeats}
                    onChange={(e) => { const v = e.target.value.replace(/\D/g, ""); setCustomSeats(v ? String(Math.min(parseInt(v), 35)) : "") }}
                    inputMode="numeric"
                    style={{ flex: 1, background: "transparent", border: "none", outline: "none", color: "#1E0A50", fontSize: 15, fontFamily: "'Outfit',sans-serif", fontWeight: 600 }}
                  />
                  <span style={{ color: "rgba(100,80,160,0.4)", fontSize: 12, fontFamily: "'Outfit',sans-serif", flexShrink: 0 }}>max 35</span>
                </div>
              )}
            </div>
          )}

          {/* Audience / Privacy */}
          <div>
            <span style={SL}>Audience</span>
            <div style={{ display: "flex", gap: 8 }}>
              {[
                { key: "public" as const, label: "Public", sub: "Everyone" },
                { key: "friends" as const, label: "Friends", sub: "Following" },
                { key: "private" as const, label: "Private", sub: "Password" },
              ].map(({ key, label, sub }) => {
                const active = privacy === key
                return (
                  <button key={key} onClick={() => setPrivacy(key)} style={{ flex: 1, padding: "13px 6px 11px", borderRadius: 14, background: active ? "#7C3AED" : "white", border: `1.5px solid ${active ? "#7C3AED" : "rgba(124,58,237,0.15)"}`, cursor: "pointer", display: "flex", flexDirection: "column", alignItems: "center", gap: 4, transition: "all 0.16s cubic-bezier(0.22,1,0.36,1)", boxShadow: active ? "0 2px 10px rgba(124,58,237,0.3)" : "0 1px 4px rgba(124,58,237,0.06)" }}>
                    <span style={{ color: active ? "white" : "#5B21B6", fontSize: 13, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>{label}</span>
                    <span style={{ color: active ? "rgba(255,255,255,0.65)" : "rgba(100,80,160,0.45)", fontSize: 10, fontFamily: "'Outfit',sans-serif" }}>{sub}</span>
                  </button>
                )
              })}
            </div>
            {privacy === "private" && (
              <div style={{ marginTop: 10, display: "flex", alignItems: "center", gap: 10, background: "white", border: "1.5px solid rgba(124,58,237,0.25)", borderRadius: 14, padding: "12px 14px", boxShadow: "0 2px 10px rgba(124,58,237,0.08)", overflow: "hidden" }}>
                <svg width="15" height="15" viewBox="0 0 16 16" fill="none" style={{ flexShrink: 0, opacity: 0.5 }}>
                  <rect x="2" y="7" width="12" height="8" rx="2" stroke="#7C3AED" strokeWidth="1.4" />
                  <path d="M5 7V5a3 3 0 0 1 6 0v2" stroke="#7C3AED" strokeWidth="1.4" strokeLinecap="round" />
                </svg>
                <input
                  className="live-setup-input"
                  type="password"
                  placeholder="Set a room password…"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  style={{ flex: 1, minWidth: 0, background: "transparent", border: "none", outline: "none", color: "#1E0A50", fontSize: 14, fontFamily: "'Outfit',sans-serif", fontWeight: 500 }}
                />
              </div>
            )}
          </div>

        </div>
      </div>

      {/* ── CTA ── */}
      <div style={{ position: "absolute", bottom: 0, left: 0, right: 0, zIndex: 3, padding: "14px 18px 44px", background: "linear-gradient(0deg,#F5F4FF 60%,transparent 100%)" }}>
        {!isVideo && canProceed ? (
          <button
            className="live-btn-primary"
            onClick={() => setShowSeatArrange(true)}
            style={{ width: "100%", height: 56, borderRadius: 28, background: "linear-gradient(90deg,#7C3AED 0%,#EC4899 100%)", border: "none", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center", gap: 10, boxShadow: "0 6px 24px rgba(124,58,237,0.4)", transition: "all 0.18s" }}
          >
            <span style={{ color: "white", fontSize: 16, fontFamily: "'Outfit',sans-serif", fontWeight: 800 }}>Next — Review Seats</span>
            <svg width="18" height="18" viewBox="0 0 18 18" fill="none"><path d="M5 9h8M10 5l4 4-4 4" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" /></svg>
          </button>
        ) : (
          <button
            className={canProceed ? "live-btn-primary" : ""}
            onClick={canProceed ? () => setLiveRoomData({ layout: "rows", totalSeats: 0, hostId: 0, isVideo: true, title }) : undefined}
            style={{ width: "100%", height: 56, borderRadius: 28, background: canProceed ? "linear-gradient(90deg,#7C3AED 0%,#EC4899 100%)" : "rgba(124,58,237,0.12)", border: "none", cursor: canProceed ? "pointer" : "default", display: "flex", alignItems: "center", justifyContent: "center", gap: 10, boxShadow: canProceed ? "0 6px 24px rgba(124,58,237,0.4)" : "none", transition: "all 0.2s" }}
          >
            <span style={{ color: canProceed ? "white" : "rgba(100,80,160,0.4)", fontSize: 16, fontFamily: "'Outfit',sans-serif", fontWeight: 800 }}>
              {!isVideo && !canProceed ? "Select seats to continue" : "Go Live"}
            </span>
          </button>
        )}
      </div>
    </div>
  )
}

// ─── Text-to-Image Post Screen ────────────────────────────────────────────────
// Shown when mode === "text" and user taps the capture button.

const TEXT_FONTS = [
  { label: "Aa", family: "'Outfit',sans-serif", weight: 700 },
  { label: "Aa", family: "'Fraunces',Georgia,serif", weight: 400 },
  { label: "Aa", family: "monospace", weight: 500 },
  { label: "Aa", family: "'Georgia',serif", weight: 700 },
  { label: "Aa", family: "'Arial Narrow',Arial,sans-serif", weight: 800 },
]

function TextPostScreen({
  onClose,
  onPost,
}: {
  onClose: () => void
  onPost: () => void
}) {
  const [text, setText] = useState("")
  const [fontIdx, setFontIdx] = useState(0)
  const [bold, setBold] = useState(false)
  const [showDetails, setShowDetails] = useState(false)
  const textareaRef = useRef<HTMLTextAreaElement>(null)
  const font = TEXT_FONTS[fontIdx]

  const PALETTES = [
    { bg: "linear-gradient(135deg,#7C3AED 0%,#EC4899 100%)", dark: false },
    { bg: "linear-gradient(135deg,#F97316 0%,#EF4444 100%)", dark: false },
    { bg: "linear-gradient(135deg,#06B6D4 0%,#3B82F6 100%)", dark: false },
    { bg: "linear-gradient(135deg,#10B981 0%,#059669 100%)", dark: false },
    { bg: "linear-gradient(135deg,#F59E0B 0%,#EF4444 100%)", dark: false },
    { bg: "linear-gradient(135deg,#1a0533 0%,#07070F 100%)", dark: true },
    { bg: "linear-gradient(135deg,#0f2027 0%,#2c5364 100%)", dark: true },
    { bg: "linear-gradient(135deg,#111 0%,#333 100%)", dark: true },
    { bg: "#fff", dark: false },
    { bg: "linear-gradient(135deg,#FDE68A 0%,#FCA5A5 100%)", dark: false },
  ]
  const [palette, setPalette] = useState(0)
  const current = PALETTES[palette]
  const textColor = current.bg === "#fff" ? "#111" : current.dark ? "rgba(255,255,255,0.92)" : "white"
  const placeholderColor = current.bg === "#fff" ? "rgba(0,0,0,0.25)" : "rgba(255,255,255,0.3)"

  useEffect(() => {
    setTimeout(() => textareaRef.current?.focus(), 80)
  }, [])

  const fontSize = text.length > 120 ? 16 : text.length > 60 ? 20 : text.length > 30 ? 26 : 32
  const [closing, setClosing] = useState(false)
  // settled becomes true after the enter animation completes so re-renders don't replay it
  const [settled, setSettled] = useState(false)

  function handleClose() {
    setClosing(true)
    setTimeout(() => onClose(), 420)
  }

  if (showDetails)
    return <AddDetailsScreen isVideo={false} onBack={() => setShowDetails(false)} onPost={onPost} />

  const animStyle = closing
    ? { animation: "tpSlideOut 0.42s cubic-bezier(0.22,1,0.36,1) forwards" }
    : settled
      ? { transform: "translateX(0)" }
      : { animation: "tpSlideIn 0.38s cubic-bezier(0.22,1,0.36,1) forwards" }

  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#000",
        zIndex: 70,
        display: "flex",
        flexDirection: "column",
        willChange: "transform",
        ...animStyle,
      }}
      onAnimationEnd={() => { if (!closing) setSettled(true) }}
    >
      <style>{`
        @keyframes tpSlideIn  { from { transform:translateX(100%); opacity:0.85; } to { transform:translateX(0); opacity:1; } }
        @keyframes tpSlideOut { from { transform:translateX(0); opacity:1; } to { transform:translateX(100%); opacity:0.85; } }
      `}</style>
      {/* Top bar */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "52px 20px 12px",
          position: "relative",
          zIndex: 10,
        }}
      >
        <button
          onClick={handleClose}
          style={{
            width: 40,
            height: 40,
            borderRadius: 20,
            background: "rgba(255,255,255,0.1)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <path d="M2 2l14 14M16 2L2 16" stroke="white" strokeWidth="2.2" strokeLinecap="round" />
          </svg>
        </button>
        <span style={{ color: "white", fontSize: 16, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>
          Share your thoughts
        </span>
        {/* B bold + Aa font cycle */}
        <div style={{ display: "flex", gap: 6 }}>
          <button
            onClick={() => setBold((b) => !b)}
            style={{
              width: 38,
              height: 38,
              borderRadius: 10,
              background: bold ? "rgba(139,92,246,0.35)" : "rgba(255,255,255,0.1)",
              border: bold ? "1.5px solid #8B5CF6" : "1.5px solid transparent",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <span style={{ color: "white", fontSize: 15, fontFamily: "'Outfit',sans-serif", fontWeight: 800 }}>B</span>
          </button>
          <button
            onClick={() => setFontIdx((i) => (i + 1) % TEXT_FONTS.length)}
            style={{
              minWidth: 44,
              height: 38,
              borderRadius: 10,
              background: "rgba(255,255,255,0.1)",
              border: "none",
              cursor: "pointer",
              padding: "0 10px",
            }}
          >
            <span
              style={{
                color: "white",
                fontSize: 13,
                fontFamily: font.family,
                fontWeight: font.weight,
              }}
            >
              Aa
            </span>
          </button>
        </div>
      </div>

      {/* Card — textarea sits directly on it */}
      <div
        style={{
          flex: 1,
          position: "relative",
          margin: "0 16px",
          borderRadius: 20,
          overflow: "hidden",
          background: current.bg,
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          padding: 28,
          transition: "background 0.3s ease",
        }}
        onClick={() => textareaRef.current?.focus()}
      >
        <textarea
          ref={textareaRef}
          className="text-post-ta"
          value={text}
          onChange={(e) => { if (e.target.value.length <= 300) setText(e.target.value) }}
          placeholder="Type something…"
          maxLength={300}
          style={{
            width: "100%",
            background: "transparent",
            border: "none",
            outline: "none",
            resize: "none",
            color: textColor,
            fontSize,
            fontFamily: font.family,
            fontWeight: bold ? 800 : font.weight,
            lineHeight: 1.45,
            textAlign: "center",
            caretColor: textColor,
            overflow: "hidden",
            transition: "font-size 0.15s ease, font-family 0.1s ease",
          }}
          rows={6}
        />
        <style>{`.text-post-ta::placeholder { color: ${placeholderColor}; }`}</style>
        {text.length > 0 && (
          <span
            style={{
              position: "absolute",
              bottom: 14,
              right: 16,
              fontSize: 11,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 500,
              color: textColor,
              opacity: 0.4,
            }}
          >
            {text.length}/300
          </span>
        )}
      </div>

      {/* Color swatches */}
      <div style={{ display: "flex", justifyContent: "center", gap: 8, padding: "14px 16px 10px", overflowX: "auto" }}>
        {PALETTES.map((p, i) => (
          <button
            key={i}
            onClick={() => setPalette(i)}
            style={{
              width: 28,
              height: 28,
              borderRadius: "50%",
              background: p.bg,
              border: i === palette ? "3px solid white" : "2px solid rgba(255,255,255,0.18)",
              cursor: "pointer",
              padding: 0,
              flexShrink: 0,
              boxShadow: i === palette ? "0 0 0 2px #8B5CF6" : "none",
              transition: "all 0.18s",
            }}
          />
        ))}
      </div>

      {/* Next button */}
      <div style={{ padding: "6px 16px 44px" }}>
        <button
          onClick={() => { if (text.trim()) setShowDetails(true) }}
          disabled={!text.trim()}
          style={{
            width: "100%",
            padding: "15px 0",
            borderRadius: 14,
            background: text.trim()
              ? "linear-gradient(135deg,#8B5CF6 0%,#EC4899 100%)"
              : "rgba(255,255,255,0.07)",
            border: "none",
            cursor: text.trim() ? "pointer" : "default",
            transition: "all 0.25s",
          }}
        >
          <span style={{ color: text.trim() ? "white" : "rgba(255,255,255,0.25)", fontSize: 16, fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>
            Next
          </span>
        </button>
      </div>
    </div>
  )
}

// ─── Create Screen ────────────────────────────────────────────────────────────
// TikTok-style camera UI with mode switcher, record button, and preview screen.

type CreateMode = "5m" | "60s" | "15s" | "photo" | "text"
type CreatePhase = "camera" | "recording" | "preview"

// Simulated gallery items (photo/video mix)
const GALLERY_ITEMS = [
  {
    id: 1,
    type: "photo" as const,
    url: "https://images.unsplash.com/photo-1513151233558-d860c5398176?w=300&h=300&fit=crop",
  },
  {
    id: 2,
    type: "video" as const,
    dur: 12,
    url: "https://images.unsplash.com/photo-1506905925346-21bda4d32df4?w=300&h=300&fit=crop",
  },
  {
    id: 3,
    type: "photo" as const,
    url: "https://images.unsplash.com/photo-1518791841217-8f162f1912da?w=300&h=300&fit=crop",
  },
  {
    id: 4,
    type: "video" as const,
    dur: 28,
    url: "https://images.unsplash.com/photo-1542751371-adc38448a05e?w=300&h=300&fit=crop",
  },
  {
    id: 5,
    type: "photo" as const,
    url: "https://images.unsplash.com/photo-1529665253569-6d01c0eaf7b6?w=300&h=300&fit=crop",
  },
  {
    id: 6,
    type: "video" as const,
    dur: 45,
    url: "https://images.unsplash.com/photo-1478737270239-2f02b77fc618?w=300&h=300&fit=crop",
  },
  {
    id: 7,
    type: "photo" as const,
    url: "https://images.unsplash.com/photo-1516321318423-f06f85e504b3?w=300&h=300&fit=crop",
  },
  {
    id: 8,
    type: "photo" as const,
    url: "https://images.unsplash.com/photo-1494790108377-be9c29b29330?w=300&h=300&fit=crop",
  },
  {
    id: 9,
    type: "video" as const,
    dur: 17,
    url: "https://images.unsplash.com/photo-1507003211169-0a1dd7228f2d?w=300&h=300&fit=crop",
  },
]

function CreateScreen({ onClose }: { onClose: () => void }) {
  const [mode, setMode] = useState<CreateMode>("15s")
  const [phase, setPhase] = useState<CreatePhase>("camera")
  const [elapsed, setElapsed] = useState(0)
  const [flashOn, setFlashOn] = useState(false)
  const [showLiveSetup, setShowLiveSetup] = useState(false)
  const [showTextPost, setShowTextPost] = useState(false)
  const [showGrid, setShowGrid] = useState(false)
  const [locked, setLocked] = useState(true)
  const [showGallery, setShowGallery] = useState(false)
  const [galleryItem, setGalleryItem] = useState<{
    type: "photo" | "video"
    dur?: number
  } | null>(null)
  const [showCameraSound, setShowCameraSound] = useState(false)
  const holdRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const timerRef = useRef<ReturnType<typeof setInterval> | null>(null)
  const isHolding = useRef(false)
  const lockBtnRef = useRef<HTMLButtonElement>(null)
  const [csSettled, setCsSettled] = useState(false)
  const [csClosing, setCsClosing] = useState(false)
  function handleCsClose() {
    setCsClosing(true)
    setTimeout(() => onClose(), 440)
  }

  const maxDuration: Record<CreateMode, number> = {
    "15s": 15,
    "60s": 60,
    "5m": 300,
    photo: 0,
    text: 0,
  }
  const maxDurRef = useRef(maxDuration)
  maxDurRef.current = maxDuration

  const isVideoMode = mode === "15s" || mode === "60s" || mode === "5m"

  function startRecording() {
    if (mode === "photo") {
      setPhase("preview")
      return
    }
    setPhase("recording")
    setElapsed(0)
    timerRef.current = setInterval(() => {
      setElapsed((prev) => {
        const next = prev + 1
        if (next >= maxDurRef.current[mode]) {
          stopRecording()
          return prev
        }
        return next
      })
    }, 1000)
  }

  function stopRecording() {
    if (timerRef.current) clearInterval(timerRef.current)
    timerRef.current = null
    isHolding.current = false
    setPhase("preview")
  }

  function resetCamera() {
    if (timerRef.current) clearInterval(timerRef.current)
    if (holdRef.current) clearTimeout(holdRef.current)
    timerRef.current = null
    holdRef.current = null
    isHolding.current = false
    setLocked(false)
    setPhase("camera")
    setElapsed(0)
  }

  const maxSec = maxDuration[mode] || 1
  // Progress arc for the record button (0–1)
  const progress = phase === "recording" ? elapsed / maxSec : 0
  // SVG arc for circular progress ring around record button
  const R = 42 // radius of progress ring
  const CIRC = 2 * Math.PI * R
  const dash = progress * CIRC

  // Right-side tool icons
  const rightTools: {
    label: string
    icon: React.ReactNode
    onClick?: () => void
  }[] = [
    {
      label: flashOn ? "Flash On" : "Flash Off",
      onClick: () => setFlashOn((f) => !f),
      icon: flashOn ? (
        // Lightning bolt — flash on
        <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
          <path d="M16 3L8 16h7l-3 9 11-13h-7L16 3Z" fill="white" />
        </svg>
      ) : (
        // Lightning with slash — flash off
        <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
          <path
            d="M16 3L8 16h7l-3 9 11-13h-7L16 3Z"
            stroke="white"
            strokeWidth="1.8"
            strokeLinejoin="round"
          />
          <line
            x1="4"
            y1="24"
            x2="24"
            y2="4"
            stroke="white"
            strokeWidth="1.8"
            strokeLinecap="round"
          />
        </svg>
      ),
    },
    {
      label: "Timer",
      icon: (
        // Timer / countdown clock
        <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
          <circle cx="14" cy="15" r="9" stroke="white" strokeWidth="1.8" />
          <path
            d="M14 10v5l3 3"
            stroke="white"
            strokeWidth="1.8"
            strokeLinecap="round"
          />
          <path
            d="M11 4h6M14 4v2"
            stroke="white"
            strokeWidth="1.8"
            strokeLinecap="round"
          />
        </svg>
      ),
    },
  ]

  // ── Sub-screens ──
  if (showCameraSound)
    return (
      <SoundPickerScreen
        onBack={() => setShowCameraSound(false)}
        onSave={() => setShowCameraSound(false)}
      />
    )
  if (showLiveSetup)
    return (
      <LiveSetupScreen
        onClose={() => setShowLiveSetup(false)}
        onGoLive={onClose}
      />
    )
  if (showTextPost)
    return (
      <TextPostScreen onClose={() => setShowTextPost(false)} onPost={onClose} />
    )

  // Gallery picker overlay
  if (showGallery)
    return (
      <div
        style={{
          position: "absolute",
          inset: 0,
          background: "#07070F",
          zIndex: 60,
          display: "flex",
          flexDirection: "column",
        }}
      >
        <div
          style={{
            display: "flex",
            alignItems: "center",
            gap: 12,
            padding: "52px 20px 16px",
            borderBottom: "1px solid rgba(255,255,255,0.07)",
            flexShrink: 0,
          }}
        >
          <button
            onClick={() => setShowGallery(false)}
            style={{
              width: 36,
              height: 36,
              borderRadius: 18,
              background: "rgba(255,255,255,0.07)",
              border: "none",
              cursor: "pointer",
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
              <path
                d="M2 2l14 14M16 2L2 16"
                stroke="white"
                strokeWidth="2.2"
                strokeLinecap="round"
              />
            </svg>
          </button>
          <span
            style={{
              color: "white",
              fontSize: 17,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 700,
            }}
          >
            Gallery
          </span>
        </div>
        <div
          style={{
            flex: 1,
            overflowY: "auto",
            display: "grid",
            gridTemplateColumns: "repeat(3,1fr)",
            gap: 2,
            padding: 2,
          }}
        >
          {GALLERY_ITEMS.map((item) => (
            <button
              key={item.id}
              onClick={() => {
                setGalleryItem({
                  type: item.type,
                  dur: item.type === "video" ? item.dur : undefined,
                })
                setShowGallery(false)
                setPhase("preview")
              }}
              style={{
                position: "relative",
                aspectRatio: "1",
                background: "none",
                border: "none",
                padding: 0,
                cursor: "pointer",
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
              {item.type === "video" && (
                <div
                  style={{
                    position: "absolute",
                    bottom: 5,
                    right: 6,
                    display: "flex",
                    alignItems: "center",
                    gap: 3,
                  }}
                >
                  <svg width="10" height="10" viewBox="0 0 10 10" fill="none">
                    <path d="M2 1l7 4-7 4V1Z" fill="white" />
                  </svg>
                  <span
                    style={{
                      color: "white",
                      fontSize: 10,
                      fontFamily: "'Outfit',sans-serif",
                      fontWeight: 700,
                      textShadow: "0 1px 3px rgba(0,0,0,0.9)",
                    }}
                  >
                    {item.dur}s
                  </span>
                </div>
              )}
            </button>
          ))}
        </div>
      </div>
    )

  // Gallery item → go to preview with the right mode
  if (galleryItem && phase === "preview") {
    const galMode = galleryItem.type === "photo" ? "photo" : "60s"
    const galElapsed = galleryItem.dur ?? 0
    return (
      <PreviewScreen
        mode={galMode}
        elapsed={galElapsed}
        onRetake={() => {
          setGalleryItem(null)
          setPhase("camera")
        }}
        onPost={onClose}
      />
    )
  }

  // ── Preview screen after recording/photo ──
  if (phase === "preview") {
    return (
      <PreviewScreen
        mode={mode}
        elapsed={elapsed}
        onRetake={resetCamera}
        onPost={onClose}
      />
    )
  }

  // ── Camera / recording screen ──
  return (
    <div
      style={{
        position: "absolute",
        inset: 0,
        background: "#000",
        zIndex: 60,
        display: "flex",
        flexDirection: "column",
        ...(csClosing
          ? { animation: "csSlideOut 0.44s cubic-bezier(0.22,1,0.36,1) forwards" }
          : csSettled ? {} : { animation: "csSlideIn 0.38s cubic-bezier(0.22,1,0.36,1) both" }),
      }}
      onAnimationEnd={() => { if (!csClosing) setCsSettled(true) }}
    >
      <style>{`
        @keyframes csSlideIn  { from { transform:translateX(100%); opacity:0.9; } to { transform:translateX(0); opacity:1; } }
        @keyframes csSlideOut { from { transform:translateX(0); opacity:1; } to { transform:translateX(100%); opacity:0.9; } }
      `}</style>
      {/* Simulated camera viewfinder — starts below top bar, rounded top corners */}
      <div
        style={{
          position: "absolute",
          top: 104,
          left: 0,
          right: 0,
          bottom: 0,
          background: "linear-gradient(180deg,#0a0a1a 0%,#050510 100%)",
          borderRadius: "20px 20px 0 0",
          overflow: "hidden",
        }}
      >
        {/* Grid overlay — rule-of-thirds, toggled by showGrid */}
        {showGrid &&
          [1, 2].map((n) => (
            <div
              key={`h${n}`}
              style={{
                position: "absolute",
                left: 0,
                right: 0,
                top: `${(n / 3) * 100}%`,
                height: 1,
                background: "rgba(255,255,255,0.18)",
              }}
            />
          ))}
        {showGrid &&
          [1, 2].map((n) => (
            <div
              key={`v${n}`}
              style={{
                position: "absolute",
                top: 0,
                bottom: 0,
                left: `${(n / 3) * 100}%`,
                width: 1,
                background: "rgba(255,255,255,0.18)",
              }}
            />
          ))}
      </div>

      {/* ── Top bar ── */}
      <div
        style={{
          position: "relative",
          zIndex: 10,
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "52px 20px 12px",
          background: "rgba(0,0,0,0.55)",
          backdropFilter: "blur(12px)",
        }}
      >
        {/* Close X */}
        <button
          onClick={handleCsClose}
          style={{
            width: 40,
            height: 40,
            borderRadius: 20,
            background: "rgba(0,0,0,0.4)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            backdropFilter: "blur(8px)",
          }}
        >
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
            <path
              d="M2 2l14 14M16 2L2 16"
              stroke="white"
              strokeWidth="2.2"
              strokeLinecap="round"
            />
          </svg>
        </button>

        {/* Add Sound pill */}
        <button
          onClick={() => setShowCameraSound(true)}
          style={{
            display: "flex",
            alignItems: "center",
            gap: 7,
            background: "rgba(0,0,0,0.55)",
            borderRadius: 24,
            padding: "9px 18px",
            border: "none",
            cursor: "pointer",
            backdropFilter: "blur(10px)",
          }}
        >
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
            <path
              d="M6 12V4l8-2v8"
              stroke="white"
              strokeWidth="1.6"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            <circle cx="4" cy="12" r="2" fill="white" />
            <circle cx="12" cy="10" r="2" fill="white" />
          </svg>
          <span
            style={{
              color: "white",
              fontSize: 14,
              fontFamily: "'Outfit',sans-serif",
              fontWeight: 600,
            }}
          >
            Add sound
          </span>
        </button>

        {/* Flip camera — top right corner */}
        <button
          style={{
            width: 44,
            height: 44,
            borderRadius: 22,
            background: "rgba(0,0,0,0.35)",
            border: "none",
            cursor: "pointer",
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            backdropFilter: "blur(10px)",
          }}
        >
          <svg width="26" height="26" viewBox="0 0 30 30" fill="none">
            <rect
              x="3"
              y="9"
              width="18"
              height="13"
              rx="3.5"
              stroke="white"
              strokeWidth="1.8"
            />
            <circle
              cx="12"
              cy="15.5"
              r="3.8"
              stroke="white"
              strokeWidth="1.8"
            />
            <circle cx="12" cy="15.5" r="1.4" fill="white" opacity="0.6" />
            <path
              d="M8 9V7.5C8 7 8.6 6.5 9.2 6.5h4.6c.6 0 1.2.5 1.2 1V9"
              stroke="white"
              strokeWidth="1.6"
              strokeLinejoin="round"
            />
            <path
              d="M23 7c1.4 1 2.2 2.5 2.2 4.2"
              stroke="white"
              strokeWidth="1.6"
              strokeLinecap="round"
            />
            <path
              d="M23 7l-2 2.2 2.5.8"
              stroke="white"
              strokeWidth="1.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
            <path
              d="M23 19c1.4-1 2.2-2.5 2.2-4.2"
              stroke="white"
              strokeWidth="1.6"
              strokeLinecap="round"
            />
            <path
              d="M23 19l-2-2.2 2.5-.8"
              stroke="white"
              strokeWidth="1.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            />
          </svg>
        </button>
      </div>

      {/* ── Right tools sidebar — hidden while recording, shows Flash / Timer / Grid ── */}
      {phase !== "recording" && (
        <div
          style={{
            position: "absolute",
            right: 14,
            top: 116,
            zIndex: 10,
            display: "flex",
            flexDirection: "column",
            alignItems: "center",
            gap: 22,
          }}
        >
          {rightTools.map((tool) => (
            <button
              key={tool.label}
              onClick={tool.onClick}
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
              {tool.icon}
              <span
                style={{
                  color: "rgba(255,255,255,0.75)",
                  fontSize: 10,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 500,
                  letterSpacing: 0.2,
                }}
              >
                {tool.label}
              </span>
            </button>
          ))}
          {/* Grid toggle */}
          <button
            onClick={() => setShowGrid((g) => !g)}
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
            <svg width="28" height="28" viewBox="0 0 28 28" fill="none">
              <rect
                x="3"
                y="3"
                width="22"
                height="22"
                rx="2"
                stroke={showGrid ? "white" : "rgba(255,255,255,0.4)"}
                strokeWidth="1.6"
              />
              <line
                x1="10.3"
                y1="3"
                x2="10.3"
                y2="25"
                stroke={showGrid ? "white" : "rgba(255,255,255,0.4)"}
                strokeWidth="1.2"
              />
              <line
                x1="17.7"
                y1="3"
                x2="17.7"
                y2="25"
                stroke={showGrid ? "white" : "rgba(255,255,255,0.4)"}
                strokeWidth="1.2"
              />
              <line
                x1="3"
                y1="10.3"
                x2="25"
                y2="10.3"
                stroke={showGrid ? "white" : "rgba(255,255,255,0.4)"}
                strokeWidth="1.2"
              />
              <line
                x1="3"
                y1="17.7"
                x2="25"
                y2="17.7"
                stroke={showGrid ? "white" : "rgba(255,255,255,0.4)"}
                strokeWidth="1.2"
              />
            </svg>
            <span
              style={{
                color: showGrid ? "white" : "rgba(255,255,255,0.45)",
                fontSize: 10,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 500,
                letterSpacing: 0.2,
              }}
            >
              Grid
            </span>
          </button>
        </div>
      )}

      {/* ── Bottom controls ── */}
      <div
        style={{
          position: "absolute",
          bottom: 0,
          left: 0,
          right: 0,
          zIndex: 10,
        }}
      >
        {/* Recording timer — elapsed only, centered */}
        {phase === "recording" && (
          <div
            style={{
              position: "absolute",
              top: 112,
              left: 0,
              right: 0,
              display: "flex",
              justifyContent: "center",
              pointerEvents: "none",
              zIndex: 20,
            }}
          >
            <div
              style={{
                background: "rgba(0,0,0,0.45)",
                backdropFilter: "blur(10px)",
                borderRadius: 22,
                padding: "6px 18px",
                display: "flex",
                alignItems: "center",
                gap: 10,
              }}
            >
              <span
                style={{
                  color: "white",
                  fontSize: 16,
                  fontFamily: "'Outfit',sans-serif",
                  fontWeight: 700,
                  letterSpacing: 1,
                  fontVariantNumeric: "tabular-nums",
                }}
              >
                {String(Math.floor(elapsed / 60)).padStart(2, "0")}:
                {String(elapsed % 60).padStart(2, "0")}
              </span>
            </div>
          </div>
        )}

        {/* Mode selector strip — hidden while recording */}
        {phase !== "recording" && (
          <div
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              gap: 4,
              paddingBottom: 14,
              paddingTop: 4,
            }}
          >
            {(["5m", "60s", "15s", "photo", "text"] as CreateMode[]).map(
              (m) => {
                const label =
                  m === "photo" ? "Photo" : m === "text" ? "Text" : m
                const isActive = mode === m
                return (
                  <button
                    key={m}
                    onClick={() => {
                      if (m === "text") {
                        setShowTextPost(true)
                        return
                      }
                      setMode(m)
                    }}
                    style={{
                      background: isActive
                        ? "rgba(255,255,255,0.92)"
                        : "transparent",
                      border: "none",
                      borderRadius: 20,
                      padding: isActive ? "5px 14px" : "5px 10px",
                      cursor: "pointer",
                      transition: "all 0.18s cubic-bezier(0.22,1,0.36,1)",
                    }}
                  >
                    <span
                      style={{
                        color: isActive ? "#000" : "rgba(255,255,255,0.72)",
                        fontSize: isActive ? 15 : 14,
                        fontFamily: "'Outfit',sans-serif",
                        fontWeight: isActive ? 700 : 500,
                        letterSpacing: 0.1,
                        lineHeight: 1,
                      }}
                    >
                      {label}
                    </span>
                  </button>
                )
              },
            )}
          </div>
        )}

        {/* Record row — always centered */}
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            padding: "0 28px 90px",
            position: "relative",
            gap: 0,
          }}
        >
          {/* Gallery — idle only, absolutely positioned left so capture stays centered */}
          {phase !== "recording" && (
            <button
              onClick={() => setShowGallery(true)}
              style={{
                position: "absolute",
                left: 28,
                width: 56,
                height: 56,
                borderRadius: 28,
                overflow: "hidden",
                border: "2.5px solid rgba(255,255,255,0.55)",
                cursor: "pointer",
                background: "none",
                padding: 0,
                boxShadow: "0 2px 12px rgba(0,0,0,0.4)",
              }}
            >
              <img
                src={GALLERY_ITEMS[0].url}
                alt="Gallery"
                style={{
                  width: "100%",
                  height: "100%",
                  objectFit: "cover",
                  display: "block",
                }}
              />
            </button>
          )}


          {/* Capture ring — always centered */}
          <div
            style={{
              position: "relative",
              width: 92,
              height: 92,
              flexShrink: 0,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
            }}
          >
            {/* Circular progress arc inside button corner */}
            {phase === "recording" && (
              <svg
                width="92"
                height="92"
                viewBox="0 0 92 92"
                style={{
                  position: "absolute",
                  inset: 0,
                  transform: "rotate(-90deg)",
                  pointerEvents: "none",
                }}
              >
                {/* Track */}
                <circle
                  cx="46"
                  cy="46"
                  r="40"
                  stroke="rgba(255,255,255,0.2)"
                  strokeWidth="3.5"
                  fill="none"
                />
                {/* Fill arc */}
                <circle
                  cx="46"
                  cy="46"
                  r="40"
                  stroke="rgba(255,255,255,0.65)"
                  strokeWidth="3.5"
                  fill="none"
                  strokeDasharray={`${(elapsed / (maxDuration[mode] || 1)) * 251} 251`}
                  strokeLinecap="round"
                  style={{ transition: "stroke-dasharray 0.5s linear" }}
                />
              </svg>
            )}

            {/* The button itself */}
            <button
              onClick={() => {
                if (isVideoMode) {
                  // Video modes: tap to start, tap again to stop
                  if (phase === "recording") {
                    stopRecording()
                  } else {
                    startRecording()
                  }
                } else {
                  // Photo: tap = capture
                  setPhase("preview")
                }
              }}
              style={{
                width: 80,
                height: 80,
                borderRadius: 40,
                background:
                  phase === "recording"
                    ? "linear-gradient(135deg,#8B5CF6 0%,#EC4899 100%)"
                    : "transparent",
                border:
                  phase === "recording"
                    ? "none"
                    : mode === "photo"
                      ? "8px solid white"
                      : "6px solid white",
                cursor: "pointer",
                transition: "all 0.25s cubic-bezier(0.22,1,0.36,1)",
                boxShadow:
                  phase === "recording"
                    ? "0 0 32px rgba(139,92,246,0.5), 0 0 0 6px rgba(236,72,153,0.2)"
                    : mode !== "photo"
                      ? "0 0 0 0 rgba(239,68,68,0)"
                      : "0 4px 24px rgba(0,0,0,0.4)",
                display: "flex",
                alignItems: "center",
                justifyContent: "center",
              }}
            >
              {/* Red record dot — shown for video modes at idle */}
              {phase !== "recording" && mode !== "photo" && (
                <div
                  style={{
                    width: 44,
                    height: 44,
                    borderRadius: 22,
                    background: "#EF4444",
                    boxShadow: "0 0 16px rgba(239,68,68,0.7)",
                    transition: "all 0.25s cubic-bezier(0.22,1,0.36,1)",
                  }}
                />
              )}
              {/* Stop square shown while recording video */}
              {phase === "recording" && isVideoMode && (
                <div
                  style={{
                    width: 22,
                    height: 22,
                    borderRadius: 5,
                    background: "white",
                    opacity: 0.9,
                  }}
                />
              )}
            </button>
          </div>
        </div>
        {/* end record row */}

        {/* POST / LIVE tab strip — invisible while recording but holds its space */}
        <div
          style={{
            display: "flex",
            justifyContent: "center",
            gap: 36,
            paddingBottom: 12,
            borderTop:
              phase !== "recording"
                ? "1px solid rgba(255,255,255,0.07)"
                : "1px solid transparent",
            paddingTop: 10,
            visibility: phase === "recording" ? "hidden" : "visible",
          }}
        >
          {/* Post — active tab, larger */}
          <button
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              padding: "4px 8px",
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              gap: 3,
            }}
          >
            <span
              style={{
                color: "white",
                fontSize: 17,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 700,
                letterSpacing: 0.1,
              }}
            >
              Post
            </span>
            <div
              style={{
                width: 20,
                height: 2.5,
                borderRadius: 2,
                background: "white",
              }}
            />
          </button>
          {/* Live — taps to LiveSetupScreen */}
          <button
            onClick={() => setShowLiveSetup(true)}
            style={{
              background: "none",
              border: "none",
              cursor: "pointer",
              padding: "4px 8px",
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              gap: 3,
            }}
          >
            <span
              style={{
                color: "rgba(255,255,255,0.45)",
                fontSize: 17,
                fontFamily: "'Outfit',sans-serif",
                fontWeight: 500,
                letterSpacing: 0.1,
              }}
            >
              Live
            </span>
            <div
              style={{
                width: 20,
                height: 2.5,
                borderRadius: 2,
                background: "transparent",
              }}
            />
          </button>
        </div>
      </div>
    </div>
  )
}

// ─── Live Browse Pane ─────────────────────────────────────────────────────────

const LIVE_CATEGORIES = [
  { id: "explore", label: "Explore", icon: "✦" },
  { id: "live", label: "Live", icon: "●" },
  { id: "pk", label: "PK Battle", icon: "⚔" },
  { id: "audio", label: "Audio", icon: "🎙" },
]

const ALL_COUNTRIES = [
  { code: "ALL", flag: "🌍", label: "Worldwide" },
  { code: "US", flag: "🇺🇸", label: "USA" },
  { code: "UK", flag: "🇬🇧", label: "UK" },
  { code: "AE", flag: "🇦🇪", label: "UAE" },
  { code: "SA", flag: "🇸🇦", label: "Saudi" },
  { code: "FR", flag: "🇫🇷", label: "France" },
  { code: "DE", flag: "🇩🇪", label: "Germany" },
  { code: "BR", flag: "🇧🇷", label: "Brazil" },
  { code: "IN", flag: "🇮🇳", label: "India" },
  { code: "JP", flag: "🇯🇵", label: "Japan" },
  { code: "KR", flag: "🇰🇷", label: "Korea" },
  { code: "NG", flag: "🇳🇬", label: "Nigeria" },
  { code: "MX", flag: "🇲🇽", label: "Mexico" },
  { code: "CA", flag: "🇨🇦", label: "Canada" },
  { code: "AU", flag: "🇦🇺", label: "Australia" },
  { code: "TR", flag: "🇹🇷", label: "Turkey" },
  { code: "PK", flag: "🇵🇰", label: "Pakistan" },
  { code: "EG", flag: "🇪🇬", label: "Egypt" },
  { code: "ID", flag: "🇮🇩", label: "Indonesia" },
  { code: "PH", flag: "🇵🇭", label: "Philippines" },
  { code: "TH", flag: "🇹🇭", label: "Thailand" },
  { code: "IT", flag: "🇮🇹", label: "Italy" },
  { code: "ES", flag: "🇪🇸", label: "Spain" },
  { code: "RU", flag: "🇷🇺", label: "Russia" },
  { code: "ZA", flag: "🇿🇦", label: "S. Africa" },
]

type LiveStream = typeof LIVE_STREAMS[0]

function LiveViewerScreen({
  stream,
  transitioning,
  onClose,
}: {
  stream: LiveStream | null
  transitioning: boolean
  onClose: () => void
}) {
  const [chatMsgs, setChatMsgs] = useState([
    { id: 1, user: "alex99", text: "fire stream 🔥", color: "#F472B6" },
    { id: 2, user: "zara_k", text: "omg I love this!", color: "#34D399" },
    { id: 3, user: "dev_mm", text: "sending gifts 💎", color: "#A78BFA" },
    { id: 4, user: "mia_j", text: "first time here!", color: "#60A5FA" },
  ])
  const [chatInput, setChatInput] = useState("")
  const [hearts, setHearts] = useState<{id:number,x:number}[]>([])
  const heartId = useRef(0)
  const msgId = useRef(10)

  useEffect(() => {
    const names = ["sky", "leo", "nova", "maya", "rex", "zoe"]
    const texts = ["love this 💜", "so good!", "🔥🔥", "slay!", "amazing!!", "💎💎", "let's go!!"]
    const colors = ["#F472B6","#34D399","#A78BFA","#60A5FA","#FBBF24","#F87171"]
    const t = setInterval(() => {
      msgId.current++
      setChatMsgs(ms => [...ms.slice(-20), {
        id: msgId.current,
        user: names[Math.floor(Math.random()*names.length)],
        text: texts[Math.floor(Math.random()*texts.length)],
        color: colors[Math.floor(Math.random()*colors.length)],
      }])
    }, 2200)
    return () => clearInterval(t)
  }, [])

  function spawnHeart() {
    const id = ++heartId.current
    setHearts(h => [...h, { id, x: 15 + Math.random() * 30 }])
    setTimeout(() => setHearts(h => h.filter(x => x.id !== id)), 2000)
  }

  const slidePx = transitioning ? "100%" : "0%"

  return (
    <div style={{
      position: "absolute", inset: 0, zIndex: 50,
      transform: `translateX(${slidePx})`,
      transition: "transform 0.35s cubic-bezier(0.22,1,0.36,1)",
      background: "#07070F",
      display: "flex", flexDirection: "column",
    }}>
      {stream && (
        <>
          {/* Full background thumbnail with blur vignette */}
          <div style={{ position: "absolute", inset: 0, overflow: "hidden" }}>
            <img
              src={stream.img.replace("w=200&h=320", "w=480&h=852")}
              alt=""
              style={{ width: "100%", height: "100%", objectFit: "cover", filter: "brightness(0.65)" }}
            />
            {/* Multi-layer gradients for clarity */}
            <div style={{ position: "absolute", inset: 0, background: "linear-gradient(180deg, rgba(7,7,15,0.72) 0%, rgba(7,7,15,0) 22%, rgba(7,7,15,0) 55%, rgba(7,7,15,0.95) 100%)" }} />
          </div>

          {/* ── TOP BAR ── */}
          <div style={{ position: "relative", zIndex: 2, padding: "52px 14px 0", display: "flex", alignItems: "center", gap: 10 }}>
            <button onClick={onClose} style={{ width: 36, height: 36, borderRadius: 18, background: "rgba(0,0,0,0.5)", border: "1px solid rgba(255,255,255,0.12)", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center", backdropFilter: "blur(12px)" }}>
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                <path d="M10 3L5 8L10 13" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            </button>

            {/* Host info pill */}
            <div style={{ flex: 1, display: "flex", alignItems: "center", gap: 10, background: "rgba(0,0,0,0.42)", backdropFilter: "blur(16px)", borderRadius: 28, padding: "6px 14px 6px 6px", border: "1px solid rgba(255,255,255,0.1)" }}>
              <div style={{ position: "relative" }}>
                <div style={{ width: 36, height: 36, borderRadius: 18, background: stream.color, display: "flex", alignItems: "center", justifyContent: "center", fontSize: 13, fontWeight: 800, color: "white", fontFamily: "'Outfit',sans-serif", border: "2px solid rgba(255,255,255,0.25)" }}>
                  {stream.initials}
                </div>
                <div style={{ position: "absolute", bottom: -1, right: -1, width: 12, height: 12, borderRadius: 6, background: "#10B981", border: "2px solid #07070F" }} />
              </div>
              <div style={{ flex: 1, minWidth: 0 }}>
                <div style={{ display: "flex", alignItems: "center", gap: 5 }}>
                  <span style={{ fontSize: 13, fontWeight: 700, color: "white", fontFamily: "'Outfit',sans-serif" }}>{stream.name}</span>
                  <span style={{ fontSize: 14 }}>{stream.flag}</span>
                </div>
                <div style={{ fontSize: 10, color: "rgba(255,255,255,0.5)", fontFamily: "'Outfit',sans-serif" }}>{stream.host}</div>
              </div>
              <div style={{ display: "flex", alignItems: "center", gap: 6 }}>
                <div style={{ background: "#EC4899", borderRadius: 5, padding: "3px 8px", display: "flex", alignItems: "center", gap: 4, fontSize: 10, fontWeight: 800, color: "white", fontFamily: "'Outfit',sans-serif", letterSpacing: 0.5 }}>
                  <div style={{ width: 4, height: 4, borderRadius: 2, background: "rgba(255,255,255,0.8)", animation: "pulse 1s ease-in-out infinite" }} />
                  LIVE
                </div>
              </div>
            </div>

            {/* Share + Menu */}
            <button style={{ width: 36, height: 36, borderRadius: 18, background: "rgba(0,0,0,0.5)", border: "1px solid rgba(255,255,255,0.12)", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center", backdropFilter: "blur(12px)" }}>
              <svg width="16" height="16" viewBox="0 0 16 16" fill="none">
                <circle cx="3" cy="8" r="1.5" fill="rgba(255,255,255,0.8)" />
                <circle cx="8" cy="8" r="1.5" fill="rgba(255,255,255,0.8)" />
                <circle cx="13" cy="8" r="1.5" fill="rgba(255,255,255,0.8)" />
              </svg>
            </button>
          </div>

          {/* ── STATS ROW ── */}
          <div style={{ position: "relative", zIndex: 2, display: "flex", gap: 8, padding: "10px 14px 0" }}>
            <div style={{ display: "flex", alignItems: "center", gap: 5, background: "rgba(0,0,0,0.42)", backdropFilter: "blur(12px)", borderRadius: 20, padding: "5px 12px", border: "1px solid rgba(255,255,255,0.08)" }}>
              <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
                <path d="M1 6C2.5 3 9.5 3 11 6c-1.5 3-8.5 3-10 0Z" stroke="white" strokeWidth="1.2" />
                <circle cx="6" cy="6" r="1.5" fill="white" />
              </svg>
              <span style={{ fontSize: 11, fontWeight: 700, color: "white", fontFamily: "'Outfit',sans-serif" }}>{stream.viewers}</span>
            </div>
            <div style={{ display: "flex", alignItems: "center", gap: 5, background: "rgba(0,0,0,0.42)", backdropFilter: "blur(12px)", borderRadius: 20, padding: "5px 12px", border: "1px solid rgba(139,92,246,0.25)" }}>
              <span style={{ fontSize: 13 }}>💎</span>
              <span style={{ fontSize: 11, fontWeight: 700, color: "#C4B5FD", fontFamily: "'Outfit',sans-serif" }}>{stream.diamonds}</span>
            </div>
            <div style={{ display: "flex", alignItems: "center", gap: 5, background: "rgba(0,0,0,0.42)", backdropFilter: "blur(12px)", borderRadius: 20, padding: "5px 12px", border: "1px solid rgba(255,255,255,0.08)" }}>
              <span style={{ fontSize: 11 }}>{stream.flag}</span>
              <span style={{ fontSize: 11, fontWeight: 600, color: "rgba(255,255,255,0.75)", fontFamily: "'Outfit',sans-serif" }}>{stream.country}</span>
            </div>
            <div style={{ marginLeft: "auto", display: "flex", alignItems: "center", gap: 5, background: "rgba(0,0,0,0.42)", backdropFilter: "blur(12px)", borderRadius: 20, padding: "5px 12px", border: "1px solid rgba(255,255,255,0.08)" }}>
              <span style={{ fontSize: 10, color: "rgba(255,255,255,0.55)", fontFamily: "'Outfit',sans-serif" }}>{stream.category}</span>
            </div>
          </div>

          {/* ── FLOATING HEARTS ── */}
          <div style={{ position: "absolute", bottom: 220, left: 0, right: 0, height: 200, pointerEvents: "none", overflow: "hidden", zIndex: 3 }}>
            {hearts.map(h => (
              <div key={h.id} style={{ position: "absolute", bottom: 0, left: `${h.x}%`, animation: "floatHeart 2s ease-out forwards", fontSize: 22 }}>❤️</div>
            ))}
          </div>

          {/* ── CHAT + BOTTOM ── */}
          <div style={{ position: "absolute", bottom: 0, left: 0, right: 0, zIndex: 2 }}>
            {/* Chat messages */}
            <div style={{ padding: "0 14px 12px", display: "flex", flexDirection: "column", gap: 6, maxHeight: 160, overflow: "hidden", maskImage: "linear-gradient(transparent 0%, black 30%)" }}>
              {chatMsgs.slice(-6).map(m => (
                <div key={m.id} style={{ display: "inline-flex", alignItems: "flex-start", gap: 5, maxWidth: "82%" }}>
                  <span style={{ fontSize: 11, fontWeight: 700, color: m.color, fontFamily: "'Outfit',sans-serif", whiteSpace: "nowrap" }}>{m.user}</span>
                  <span style={{ fontSize: 12, color: "rgba(255,255,255,0.88)", fontFamily: "'Outfit',sans-serif", lineHeight: 1.4 }}>{m.text}</span>
                </div>
              ))}
            </div>

            {/* Action bar */}
            <div style={{ display: "flex", alignItems: "center", gap: 10, padding: "10px 14px", background: "rgba(7,7,15,0.72)", backdropFilter: "blur(20px)", borderTop: "1px solid rgba(255,255,255,0.06)" }}>
              <div style={{ flex: 1, display: "flex", alignItems: "center", gap: 8, background: "rgba(255,255,255,0.08)", borderRadius: 22, padding: "9px 14px", border: "1px solid rgba(255,255,255,0.1)" }}>
                <input
                  value={chatInput}
                  onChange={e => setChatInput(e.target.value)}
                  onKeyDown={e => {
                    if (e.key === "Enter" && chatInput.trim()) {
                      msgId.current++
                      setChatMsgs(ms => [...ms.slice(-20), { id: msgId.current, user: "You", text: chatInput.trim(), color: "#A78BFA" }])
                      setChatInput("")
                    }
                  }}
                  placeholder="Say something..."
                  style={{ flex: 1, background: "none", border: "none", outline: "none", color: "white", fontSize: 13, fontFamily: "'Outfit',sans-serif" }}
                />
              </div>
              <button onClick={spawnHeart} style={{ width: 44, height: 44, borderRadius: 22, background: "rgba(236,72,153,0.2)", border: "1px solid rgba(236,72,153,0.4)", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 20 }}>❤️</button>
              <button style={{ width: 44, height: 44, borderRadius: 22, background: "linear-gradient(135deg,#8B5CF6,#EC4899)", border: "none", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 18 }}>💎</button>
              <button style={{ width: 44, height: 44, borderRadius: 22, background: "rgba(255,255,255,0.08)", border: "1px solid rgba(255,255,255,0.12)", cursor: "pointer", display: "flex", alignItems: "center", justifyContent: "center" }}>
                <svg width="18" height="18" viewBox="0 0 18 18" fill="none">
                  <circle cx="6" cy="9" r="2" fill="rgba(255,255,255,0.7)" />
                  <circle cx="12" cy="5" r="2" fill="rgba(255,255,255,0.7)" />
                  <circle cx="12" cy="13" r="2" fill="rgba(255,255,255,0.7)" />
                  <path d="M8 8L11 6M8 10L11 12" stroke="rgba(255,255,255,0.5)" strokeWidth="1.3" />
                </svg>
              </button>
            </div>

            {/* Follow row */}
            <div style={{ display: "flex", gap: 10, padding: "10px 14px 36px", background: "rgba(7,7,15,0.85)" }}>
              <button style={{ flex: 1, height: 42, borderRadius: 21, background: "linear-gradient(135deg,#8B5CF6,#EC4899)", border: "none", cursor: "pointer", color: "white", fontSize: 14, fontWeight: 700, fontFamily: "'Outfit',sans-serif", display: "flex", alignItems: "center", justifyContent: "center", gap: 6 }}>
                <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                  <path d="M7 2v10M2 7h10" stroke="white" strokeWidth="2" strokeLinecap="round" />
                </svg>
                Follow
              </button>
              <button style={{ flex: 1, height: 42, borderRadius: 21, background: "rgba(255,255,255,0.08)", border: "1px solid rgba(255,255,255,0.15)", cursor: "pointer", color: "white", fontSize: 13, fontWeight: 600, fontFamily: "'Outfit',sans-serif", display: "flex", alignItems: "center", justifyContent: "center", gap: 6 }}>
                <span style={{ fontSize: 16 }}>💎</span>
                Send Gift
              </button>
            </div>
          </div>
        </>
      )}
    </div>
  )
}

function LiveBrowsePane({
  streams,
  bannerIdx,
  setBannerIdx,
  countryFilter,
  setCountryFilter,
  searchOpen,
  setSearchOpen,
  searchQuery,
  setSearchQuery,
  onOpenStream,
}: {
  streams: LiveStream[]
  bannerIdx: number
  setBannerIdx: (i: number) => void
  countryFilter: string
  setCountryFilter: (c: string) => void
  searchOpen: boolean
  setSearchOpen: (v: boolean) => void
  searchQuery: string
  setSearchQuery: (v: string) => void
  onOpenStream: (s: LiveStream) => void
}) {
  const [activeCategory, setActiveCategory] = useState("explore")
  const [mediaFilter, setMediaFilter] = useState<"all" | "video" | "audio">("all")
  const [showCountryDropdown, setShowCountryDropdown] = useState(false)
  const [countrySearchQ, setCountrySearchQ] = useState("")

  const selectedCountry = ALL_COUNTRIES.find(c => c.code === countryFilter) ?? ALL_COUNTRIES[0]
  const filteredCountries = ALL_COUNTRIES.filter(c =>
    c.label.toLowerCase().includes(countrySearchQ.toLowerCase()) ||
    c.code.toLowerCase().includes(countrySearchQ.toLowerCase())
  )

  const filteredStreams = streams.filter(s => countryFilter === "ALL" || s.country === countryFilter)

  return (
    <div style={{ position: "absolute", top: 96, bottom: 76, left: 0, right: 0, background: "#07070F", display: "flex", flexDirection: "column", overflow: "hidden" }}>

      {/* ── CATEGORY TABS ── */}
      <div style={{ flexShrink: 0, display: "flex", alignItems: "center", overflowX: "auto", scrollbarWidth: "none", paddingLeft: 14, paddingRight: 8, borderBottom: "1px solid rgba(255,255,255,0.06)" }}>
        {LIVE_CATEGORIES.map(cat => (
          <button
            key={cat.id}
            onClick={() => setActiveCategory(cat.id)}
            style={{
              flexShrink: 0,
              display: "flex", alignItems: "center", gap: 5,
              padding: "10px 14px",
              background: "none", border: "none", cursor: "pointer",
              position: "relative",
              borderBottom: activeCategory === cat.id ? "2px solid #8B5CF6" : "2px solid transparent",
              marginBottom: -1,
            }}
          >
            <span style={{ fontSize: cat.id === "explore" || cat.id === "live" || cat.id === "pk" || cat.id === "multi" ? 11 : 14 }}>{cat.icon}</span>
            <span style={{
              fontSize: 13,
              fontWeight: activeCategory === cat.id ? 700 : 500,
              color: activeCategory === cat.id ? "white" : "rgba(255,255,255,0.42)",
              fontFamily: "'Outfit',sans-serif",
              whiteSpace: "nowrap",
            }}>{cat.label}</span>
          </button>
        ))}
      </div>

      {/* ── FILTERS ROW: media type + country dropdown ── */}
      <div style={{ flexShrink: 0, display: "flex", alignItems: "center", gap: 8, padding: "10px 14px 8px" }}>
        {/* Media type pills */}
        <div style={{ display: "flex", gap: 6 }}>
          {([
            { k: "all", label: "All", icon: "⊞" },
            { k: "video", label: "Video", icon: "▶" },
            { k: "audio", label: "Audio", icon: "♪" },
          ] as const).map(opt => (
            <button
              key={opt.k}
              onClick={() => setMediaFilter(opt.k)}
              style={{
                display: "flex", alignItems: "center", gap: 4,
                padding: "5px 12px",
                borderRadius: 20,
                background: mediaFilter === opt.k ? "rgba(139,92,246,0.28)" : "rgba(255,255,255,0.06)",
                border: mediaFilter === opt.k ? "1px solid rgba(139,92,246,0.55)" : "1px solid rgba(255,255,255,0.1)",
                cursor: "pointer",
                transition: "all 0.18s ease",
              }}
            >
              <span style={{ fontSize: 10, color: mediaFilter === opt.k ? "#C4B5FD" : "rgba(255,255,255,0.45)" }}>{opt.icon}</span>
              <span style={{ fontSize: 12, fontWeight: mediaFilter === opt.k ? 700 : 500, color: mediaFilter === opt.k ? "white" : "rgba(255,255,255,0.45)", fontFamily: "'Outfit',sans-serif" }}>{opt.label}</span>
            </button>
          ))}
        </div>

        <div style={{ flex: 1 }} />

        {/* Country dropdown trigger */}
        <button
          onClick={() => setShowCountryDropdown(v => !v)}
          style={{
            display: "flex", alignItems: "center", gap: 6,
            padding: "6px 12px",
            borderRadius: 20,
            background: countryFilter !== "ALL" ? "rgba(139,92,246,0.22)" : "rgba(255,255,255,0.07)",
            border: countryFilter !== "ALL" ? "1px solid rgba(139,92,246,0.5)" : "1px solid rgba(255,255,255,0.12)",
            cursor: "pointer",
          }}
        >
          <span style={{ fontSize: 16 }}>{selectedCountry.flag}</span>
          <span style={{ fontSize: 12, fontWeight: 600, color: countryFilter !== "ALL" ? "white" : "rgba(255,255,255,0.6)", fontFamily: "'Outfit',sans-serif", maxWidth: 52, overflow: "hidden", whiteSpace: "nowrap", textOverflow: "ellipsis" }}>{selectedCountry.label}</span>
          <svg width="10" height="10" viewBox="0 0 10 10" fill="none" style={{ transform: showCountryDropdown ? "rotate(180deg)" : "none", transition: "transform 0.2s" }}>
            <path d="M2 4L5 7L8 4" stroke="rgba(255,255,255,0.5)" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </button>
      </div>

      {/* ── COUNTRY DROPDOWN ── */}
      {showCountryDropdown && (
        <div style={{
          position: "absolute", top: 132, right: 14, left: 14, zIndex: 30,
          background: "rgba(18,12,35,0.97)", backdropFilter: "blur(24px)",
          borderRadius: 18, border: "1px solid rgba(139,92,246,0.25)",
          boxShadow: "0 20px 60px rgba(0,0,0,0.7)",
          overflow: "hidden",
          maxHeight: 340,
        }}>
          {/* Search */}
          <div style={{ display: "flex", alignItems: "center", gap: 10, padding: "12px 16px", borderBottom: "1px solid rgba(255,255,255,0.07)" }}>
            <svg width="14" height="14" viewBox="0 0 16 16" fill="none">
              <circle cx="7" cy="7" r="5" stroke="rgba(255,255,255,0.4)" strokeWidth="1.5" />
              <path d="M11 11L14 14" stroke="rgba(255,255,255,0.4)" strokeWidth="1.5" strokeLinecap="round" />
            </svg>
            <input
              autoFocus
              value={countrySearchQ}
              onChange={e => setCountrySearchQ(e.target.value)}
              placeholder="Search country..."
              style={{ flex: 1, background: "none", border: "none", outline: "none", color: "white", fontSize: 13, fontFamily: "'Outfit',sans-serif" }}
            />
            {countrySearchQ.length > 0 && (
              <button onClick={() => setCountrySearchQ("")} style={{ background: "none", border: "none", cursor: "pointer", color: "rgba(255,255,255,0.4)", fontSize: 16, lineHeight: 1, padding: 0 }}>✕</button>
            )}
          </div>
          {/* Country list */}
          <div style={{ overflowY: "auto", maxHeight: 272 }}>
            {filteredCountries.map(c => (
              <button
                key={c.code}
                onClick={() => { setCountryFilter(c.code); setShowCountryDropdown(false); setCountrySearchQ("") }}
                style={{
                  display: "flex", alignItems: "center", gap: 12, width: "100%",
                  padding: "11px 18px", background: "none", border: "none", cursor: "pointer",
                  borderBottom: "1px solid rgba(255,255,255,0.04)",
                  transition: "background 0.15s",
                }}
                onMouseEnter={e => (e.currentTarget.style.background = "rgba(139,92,246,0.12)")}
                onMouseLeave={e => (e.currentTarget.style.background = "none")}
              >
                <span style={{ fontSize: 22 }}>{c.flag}</span>
                <span style={{ fontSize: 14, color: countryFilter === c.code ? "white" : "rgba(255,255,255,0.72)", fontFamily: "'Outfit',sans-serif", fontWeight: countryFilter === c.code ? 700 : 400, flex: 1, textAlign: "left" }}>{c.label}</span>
                {countryFilter === c.code && (
                  <svg width="14" height="14" viewBox="0 0 14 14" fill="none">
                    <path d="M2 7L5.5 10.5L12 4" stroke="#8B5CF6" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
                  </svg>
                )}
              </button>
            ))}
            {filteredCountries.length === 0 && (
              <div style={{ padding: "24px 18px", textAlign: "center", color: "rgba(255,255,255,0.35)", fontSize: 13, fontFamily: "'Outfit',sans-serif" }}>No countries found</div>
            )}
          </div>
        </div>
      )}

      {/* Clickable overlay to close dropdown */}
      {showCountryDropdown && (
        <div style={{ position: "absolute", inset: 0, zIndex: 29 }} onClick={() => { setShowCountryDropdown(false); setCountrySearchQ("") }} />
      )}

      <div style={{ flex: 1, overflowY: "auto", scrollbarWidth: "none" }}>
        {/* ── BANNER CAROUSEL ── */}
        <div style={{ position: "relative", margin: "10px 14px 0", borderRadius: 18, overflow: "hidden", height: 150, background: "#1a0a2e" }}>
          {LIVE_BANNERS.map((src, i) => (
            <img
              key={i}
              src={src}
              alt=""
              style={{
                position: "absolute", inset: 0, width: "100%", height: "100%",
                objectFit: "cover",
                opacity: i === bannerIdx ? 1 : 0,
                transition: "opacity 0.7s ease",
              }}
            />
          ))}
          <div style={{ position: "absolute", inset: 0, background: "linear-gradient(135deg, rgba(139,92,246,0.6) 0%, transparent 50%, rgba(236,72,153,0.4) 100%)", mixBlendMode: "multiply" }} />
          <div style={{ position: "absolute", inset: 0, background: "linear-gradient(180deg, rgba(0,0,0,0.1) 0%, rgba(0,0,0,0.5) 100%)" }} />
          <div style={{ position: "absolute", bottom: 14, left: 16, right: 16, display: "flex", alignItems: "flex-end", justifyContent: "space-between" }}>
            <div>
              <div style={{ display: "inline-flex", alignItems: "center", gap: 5, background: "rgba(236,72,153,0.9)", borderRadius: 6, padding: "3px 9px", marginBottom: 6 }}>
                <div style={{ width: 5, height: 5, borderRadius: 3, background: "white" }} />
                <span style={{ fontSize: 10, fontWeight: 800, color: "white", fontFamily: "'Outfit',sans-serif", letterSpacing: 0.8 }}>LIVE EVENT</span>
              </div>
              <div style={{ fontSize: 14, fontWeight: 700, color: "white", fontFamily: "'Outfit',sans-serif", textShadow: "0 1px 6px rgba(0,0,0,0.7)" }}>🔥 Top Featured Streams</div>
              <div style={{ fontSize: 11, color: "rgba(255,255,255,0.7)", fontFamily: "'Outfit',sans-serif", marginTop: 2 }}>Tap to join a live now</div>
            </div>
            {/* Dots */}
            <div style={{ display: "flex", gap: 5, alignItems: "center" }}>
              {LIVE_BANNERS.map((_, i) => (
                <button key={i} onClick={() => setBannerIdx(i)} style={{ background: "none", border: "none", padding: 3, cursor: "pointer" }}>
                  <div style={{ width: i === bannerIdx ? 18 : 6, height: 6, borderRadius: 3, background: i === bannerIdx ? "white" : "rgba(255,255,255,0.38)", transition: "all 0.3s ease" }} />
                </button>
              ))}
            </div>
          </div>
        </div>

        {/* ── SECTION HEADER ── */}
        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", padding: "16px 16px 6px" }}>
          <span style={{ fontSize: 15, fontWeight: 700, color: "white", fontFamily: "'Outfit',sans-serif" }}>
            {activeCategory === "explore" ? "Trending Now" : activeCategory === "pk" ? "PK Battles" : "Live Now"}
          </span>
          <span style={{ fontSize: 12, color: "#8B5CF6", fontFamily: "'Outfit',sans-serif", fontWeight: 600 }}>{filteredStreams.length} live</span>
        </div>

        {/* ── LIVE GRID ── */}
        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 10, padding: "0 12px 20px" }}>
          {filteredStreams.map(s => (
            <div
              key={s.id}
              onClick={() => onOpenStream(s)}
              style={{ borderRadius: 16, overflow: "hidden", background: "#110c22", cursor: "pointer", boxShadow: "0 4px 20px rgba(0,0,0,0.5)", border: "1px solid rgba(255,255,255,0.06)", transition: "transform 0.18s ease, box-shadow 0.18s ease" }}
              onMouseDown={e => (e.currentTarget.style.transform = "scale(0.97)")}
              onMouseUp={e => (e.currentTarget.style.transform = "scale(1)")}
              onTouchStart={e => (e.currentTarget.style.transform = "scale(0.97)")}
              onTouchEnd={e => (e.currentTarget.style.transform = "scale(1)")}
            >
              {/* Thumbnail */}
              <div style={{ position: "relative", aspectRatio: "3/4" }}>
                <img src={s.img} alt={s.name} style={{ width: "100%", height: "100%", objectFit: "cover", display: "block" }} />
                {/* Gradient overlay */}
                <div style={{ position: "absolute", inset: 0, background: "linear-gradient(0deg, rgba(10,5,20,0.9) 0%, rgba(10,5,20,0.1) 45%, transparent 100%)" }} />
                {/* LIVE pill + flag */}
                <div style={{ position: "absolute", top: 8, left: 8, right: 8, display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                  <div style={{ display: "flex", alignItems: "center", gap: 4, background: "rgba(236,72,153,0.9)", borderRadius: 6, padding: "3px 8px" }}>
                    <div style={{ width: 4, height: 4, borderRadius: 2, background: "rgba(255,255,255,0.85)" }} />
                    <span style={{ fontSize: 9, fontWeight: 800, color: "white", fontFamily: "'Outfit',sans-serif", letterSpacing: 0.6 }}>LIVE</span>
                  </div>
                  <div style={{ display: "flex", alignItems: "center", gap: 3, background: "rgba(0,0,0,0.55)", borderRadius: 10, padding: "3px 7px", backdropFilter: "blur(8px)" }}>
                    <span style={{ fontSize: 13 }}>{s.flag}</span>
                  </div>
                </div>
                {/* Viewer count overlay */}
                <div style={{ position: "absolute", bottom: 8, left: 8, display: "flex", alignItems: "center", gap: 3, background: "rgba(0,0,0,0.5)", borderRadius: 10, padding: "3px 7px", backdropFilter: "blur(6px)" }}>
                  <svg width="9" height="9" viewBox="0 0 10 10" fill="none">
                    <path d="M1 5C2.5 2.5 7.5 2.5 9 5c-1.5 2.5-6.5 2.5-8 0Z" stroke="white" strokeWidth="1" />
                    <circle cx="5" cy="5" r="1.2" fill="white" />
                  </svg>
                  <span style={{ fontSize: 9, fontWeight: 600, color: "white", fontFamily: "'Outfit',sans-serif" }}>{s.viewers}</span>
                </div>
                {/* PK indicator for pk category */}
                {activeCategory === "pk" && (
                  <div style={{ position: "absolute", top: "50%", left: "50%", transform: "translate(-50%,-50%)", background: "linear-gradient(135deg,#8B5CF6,#EC4899)", borderRadius: 12, padding: "4px 10px", fontSize: 11, fontWeight: 800, color: "white", fontFamily: "'Outfit',sans-serif" }}>⚔ PK</div>
                )}
              </div>

              {/* Card info below thumbnail */}
              <div style={{ padding: "10px 10px 10px" }}>
                <div style={{ display: "flex", alignItems: "center", gap: 6, marginBottom: 5 }}>
                  <div style={{ width: 26, height: 26, borderRadius: 13, background: s.color, display: "flex", alignItems: "center", justifyContent: "center", fontSize: 10, fontWeight: 800, color: "white", fontFamily: "'Outfit',sans-serif", flexShrink: 0 }}>
                    {s.initials}
                  </div>
                  <div style={{ minWidth: 0 }}>
                    <div style={{ fontSize: 12, fontWeight: 700, color: "white", fontFamily: "'Outfit',sans-serif", overflow: "hidden", whiteSpace: "nowrap", textOverflow: "ellipsis" }}>{s.name}</div>
                    <div style={{ fontSize: 10, color: "rgba(255,255,255,0.4)", fontFamily: "'Outfit',sans-serif" }}>{s.host}</div>
                  </div>
                </div>
                <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                  <span style={{ fontSize: 10, color: "rgba(255,255,255,0.5)", fontFamily: "'Outfit',sans-serif", background: "rgba(255,255,255,0.07)", borderRadius: 6, padding: "2px 7px" }}>{s.category}</span>
                  <div style={{ display: "flex", alignItems: "center", gap: 3 }}>
                    <span style={{ fontSize: 11 }}>💎</span>
                    <span style={{ fontSize: 10, color: "#C4B5FD", fontFamily: "'Outfit',sans-serif", fontWeight: 700 }}>{s.diamonds}</span>
                  </div>
                </div>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}

// ─── Home Screen ──────────────────────────────────────────────────────────────

function HomeScreen() {
  const [activeTab, setActiveTab] = useState<"foryou" | "following" | "live">(
    "live",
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
  const [feedPaused, setFeedPaused] = useState(false)
  const [showPauseIcon, setShowPauseIcon] = useState(false)
  const pauseIconTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [activeHeart, setActiveHeart] = useState<{id:number;x:number;y:number;g:[string,string];dur:number;delay:number;floatPx:number}|null>(null)
  const lastTouchStartAt = useRef(0)
  const lastTouchStartPos = useRef({x:0,y:0})
  const pendingDoubleTap = useRef(false)
  const dtHeartId = useRef(0)
  const heartBirth = useRef(0)
  const heartDur = useRef(1150)
  const heartFloatPx = useRef(130)
  const heartCleanup = useRef<ReturnType<typeof setTimeout>|null>(null)
  const singleTapTimer = useRef<ReturnType<typeof setTimeout>|null>(null)
  const [isHolding, setIsHolding] = useState(false)
  const holdTimer = useRef<ReturnType<typeof setTimeout>|null>(null)
  const [showSoundPage, setShowSoundPage] = useState(false)
  const [showSearchPage, setShowSearchPage] = useState(false)
  const [showComments, setShowComments] = useState(false)
  const [commentsReady, setCommentsReady] = useState(false)
  const [commentsScroll, setCommentsScroll] = useState(0)
  const [commentSort, setCommentSort] = useState<"top"|"newest"|"media">("top")
  const [showSortMenu, setShowSortMenu] = useState(false)
  const [expandedReplies, setExpandedReplies] = useState<Set<number>>(new Set())
  const [likedComments, setLikedComments] = useState<Set<number>>(new Set())
  const [dislikedComments, setDislikedComments] = useState<Set<number>>(new Set())
  const [commentsDragY, setCommentsDragY] = useState(0)
  const commentsDragStart = useRef(0)
  const commentsDragging = useRef(false)
  const [viewingStream, setViewingStream] = useState<typeof LIVE_STREAMS[0] | null>(null)
  const [streamSlideIn, setStreamSlideIn] = useState(false)
  const [minimizedStream, setMinimizedStream] = useState<typeof LIVE_STREAMS[0] | null>(null)
  const [pipPos, setPipPos] = useState({ x: 0, y: 0 })
  const pipDragStart = useRef({ px: 0, py: 0, ex: 0, ey: 0 })
  const isPipDragging = useRef(false)
  const [showExitSheet, setShowExitSheet] = useState(false)
  const [streamSwipeY, setStreamSwipeY] = useState(0)
  const [streamSwipeDir, setStreamSwipeDir] = useState<"up"|"down"|null>(null)
  const streamSwipeStartY = useRef(0)
  const isStreamSwiping = useRef(false)
  const [liveCountryFilter, setLiveCountryFilter] = useState("ALL")
  const [liveSearchOpen, setLiveSearchOpen] = useState(false)
  const [liveSearchQuery, setLiveSearchQuery] = useState("")
  const [liveBannerIdx, setLiveBannerIdx] = useState(0)

  const [heartKey, setHeartKey] = useState(0)
  const touchY = useRef(0)

  // Auto-advance banner carousel
  useEffect(() => {
    if (activeTab !== "live") return
    const t = setInterval(() => setLiveBannerIdx((i) => (i + 1) % LIVE_BANNERS.length), 3200)
    return () => clearInterval(t)
  }, [activeTab])

  function openStream(s: typeof LIVE_STREAMS[0]) {
    setMinimizedStream(null)
    setViewingStream(s)
    setStreamSwipeY(0)
    setStreamSwipeDir(null)
    requestAnimationFrame(() => requestAnimationFrame(() => setStreamSlideIn(true)))
  }

  function closeStream() {
    setStreamSlideIn(false)
    setShowExitSheet(false)
    setTimeout(() => { setViewingStream(null); setStreamSwipeY(0) }, 340)
  }

  function minimizeStream() {
    if (viewingStream) setMinimizedStream(viewingStream)
    setPipPos({ x: 0, y: 0 })
    setShowExitSheet(false)
    closeStream()
  }

  function navigateStream(dir: "up"|"down") {
    if (!viewingStream) return
    const idx = LIVE_STREAMS.findIndex((s) => s.id === viewingStream.id)
    const nextIdx = dir === "up"
      ? (idx + 1) % LIVE_STREAMS.length
      : (idx - 1 + LIVE_STREAMS.length) % LIVE_STREAMS.length
    setStreamSwipeDir(dir)
    setStreamSwipeY(dir === "up" ? -60 : 60)
    setTimeout(() => {
      setViewingStream(LIVE_STREAMS[nextIdx])
      setStreamSwipeY(0)
      setStreamSwipeDir(null)
    }, 320)
  }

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

  const feedContainerRef = useRef<HTMLDivElement>(null)

  const DT_GRADS: [string,string][] = [
    ["#A855F7","#EC4899"],["#FF3CAC","#784BA0"],["#FF6B6B","#FF4FD8"],
    ["#FE0944","#FEAE96"],["#FC466B","#3F5EFB"],["#12C2E9","#C471ED"],
    ["#F64F59","#C471ED"],["#FF9A3C","#FF4FD8"],["#F953C6","#B91D73"],
    ["#FFB347","#FF3CAC"],
  ]

  function spawnHeart(tapX: number, tapY: number) {
    const id = ++dtHeartId.current
    const dur = 1150, fpx = 130
    if (heartCleanup.current) clearTimeout(heartCleanup.current)
    heartBirth.current = Date.now()
    heartDur.current = dur
    heartFloatPx.current = fpx
    const g = DT_GRADS[Math.floor(Math.random() * DT_GRADS.length)]
    heartCleanup.current = setTimeout(() => setActiveHeart(null), dur)
    setActiveHeart({id, x: tapX, y: tapY, g, dur, delay: 0, floatPx: fpx})
  }

  function toggleLike() {
    setLiked((s) => {
      const n = new Set(s)
      if (!n.has(post.id)) {
        setHeartKey((k) => k + 1)
        // spawn centered heart animation
        const el = feedContainerRef.current
        const cx = el ? el.clientWidth / 2 : 200
        const cy = el ? el.clientHeight / 2 : 350
        spawnHeart(cx, cy)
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
        background: "rgba(5,3,16,0.97)",
        borderTop: "1px solid rgba(109,40,217,0.18)",
        display: "flex",
        alignItems: "center",
        justifyContent: "space-around",
        padding: "0 6px 8px",
        backdropFilter: "blur(24px)",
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
              x="1"
              y="5"
              width="22"
              height="14"
              rx="5"
              stroke={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
              strokeWidth="1.5"
            />
            <path
              d="M8.5 9.5v5M6 12h5"
              stroke={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
              strokeWidth="1.75"
              strokeLinecap="round"
            />
            <circle
              cx="16"
              cy="12"
              r="1.4"
              fill={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
            />
            <circle
              cx="19"
              cy="9.5"
              r="1.2"
              fill={activeNav === "games" ? "white" : "rgba(255,255,255,0.4)"}
            />
          </svg>
        }
      />
      {/* Create */}
      <button
        onClick={() => setActiveNav("create")}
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

  // Create screen (full-screen, no bottom nav)
  if (activeNav === "create") {
    return <CreateScreen onClose={() => setActiveNav("home")} />
  }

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
      ref={feedContainerRef}
      style={{
        position: "absolute",
        inset: 0,
        background: "#050310",
        overflow: "hidden",
      }}
    >
      {/* Full-screen video bg */}
      <div
        style={{ position: "absolute", inset: 0 }}
        onTouchStart={(e) => {
          const touch = e.touches[0]
          touchY.current = touch.clientY

          // hold-to-speed: start timer
          if (holdTimer.current) clearTimeout(holdTimer.current)
          holdTimer.current = setTimeout(() => setIsHolding(true), 300)

          // double-tap detection: fire AT touchstart of second tap
          const now = Date.now()
          const dt = now - lastTouchStartAt.current
          const dx = Math.abs(touch.clientX - lastTouchStartPos.current.x)
          const dy = Math.abs(touch.clientY - lastTouchStartPos.current.y)
          lastTouchStartAt.current = now
          lastTouchStartPos.current = {x: touch.clientX, y: touch.clientY}

          if (dt < 350 && dx < 80 && dy < 80) {
            pendingDoubleTap.current = true
          } else {
            pendingDoubleTap.current = false
          }
        }}
        onTouchEnd={(e) => {
          // cancel hold
          if (holdTimer.current) clearTimeout(holdTimer.current)
          if (isHolding) { setIsHolding(false); return }

          const touch = e.changedTouches[0]
          const swipeDist = touchY.current - touch.clientY
          if (Math.abs(swipeDist) > 50) {
            pendingDoubleTap.current = false
            if (singleTapTimer.current) clearTimeout(singleTapTimer.current)
            if (swipeDist > 50) nextPost(); else prevPost()
            return
          }

          if (pendingDoubleTap.current) {
            // ── confirmed double-tap → like ──
            pendingDoubleTap.current = false
            if (singleTapTimer.current) clearTimeout(singleTapTimer.current)
            const rect = e.currentTarget.getBoundingClientRect()
            const tapX = touch.clientX - rect.left
            const tapY = touch.clientY - rect.top
            const id = ++dtHeartId.current
            setActiveHeart(prev => {
              if (!prev) {
                const dur = 1150, fpx = 130
                if (heartCleanup.current) clearTimeout(heartCleanup.current)
                heartBirth.current = Date.now()
                heartDur.current = dur
                heartFloatPx.current = fpx
                const g = DT_GRADS[Math.floor(Math.random() * DT_GRADS.length)]
                heartCleanup.current = setTimeout(() => setActiveHeart(null), dur)
                return {id, x: tapX, y: tapY, g, dur, delay: 0, floatPx: fpx}
              } else {
                const elapsed = Date.now() - heartBirth.current
                const prevDur = heartDur.current
                const progress = Math.min(elapsed / prevDur, 0.92)
                const remaining = (1 - progress) * prevDur
                const newRemaining = Math.max(remaining * 0.50, 250)
                const newDur = elapsed + newRemaining
                const newDelay = -Math.round(newDur * progress)
                const newFloatPx = Math.max(heartFloatPx.current * (newRemaining / 1150), 35)
                if (heartCleanup.current) clearTimeout(heartCleanup.current)
                heartDur.current = newDur
                heartFloatPx.current = newFloatPx
                heartCleanup.current = setTimeout(() => setActiveHeart(null), newRemaining)
                return {...prev, id, dur: newDur, delay: newDelay, floatPx: newFloatPx}
              }
            })
          } else {
            // ── single tap → debounce pause (can be cancelled by second tap) ──
            if (singleTapTimer.current) clearTimeout(singleTapTimer.current)
            singleTapTimer.current = setTimeout(() => {
              setFeedPaused(p => {
                const nowPaused = !p
                setShowPauseIcon(true)
                if (pauseIconTimer.current) clearTimeout(pauseIconTimer.current)
                if (!nowPaused) pauseIconTimer.current = setTimeout(() => setShowPauseIcon(false), 550)
                return nowPaused
              })
            }, 360)
          }
        }}
        onClick={() => {
          // desktop only — touch is fully handled above
          if ('ontouchstart' in window) return
          setFeedPaused(p => {
            const nowPaused = !p
            setShowPauseIcon(true)
            if (pauseIconTimer.current) clearTimeout(pauseIconTimer.current)
            if (!nowPaused) pauseIconTimer.current = setTimeout(() => setShowPauseIcon(false), 550)
            return nowPaused
          })
        }}
      >
        <img
          key={post.id}
          src={post.img}
          alt=""
          style={{ width: "100%", height: "100%", objectFit: "cover", transition: "filter 0.3s ease", filter: feedPaused ? "brightness(0.72)" : "none" }}
        />
        {/* Top gradient */}
        <div style={{ position: "absolute", top: 0, inset: "0 0 auto", height: 200, background: "linear-gradient(180deg,rgba(5,3,16,0.85) 0%,rgba(5,3,16,0.3) 65%,transparent 100%)", pointerEvents: "none" }} />
        {/* Bottom gradient */}
        <div style={{ position: "absolute", bottom: 0, inset: "auto 0 0", height: 380, background: "linear-gradient(0deg,rgba(5,3,16,0.97) 0%,rgba(5,3,16,0.65) 45%,rgba(5,3,16,0.1) 75%,transparent 100%)", pointerEvents: "none" }} />
        {/* Purple edge glow */}
        <div style={{ position: "absolute", inset: 0, background: "radial-gradient(ellipse 80% 40% at 50% 100%, rgba(109,40,217,0.18) 0%, transparent 70%)", pointerEvents: "none" }} />

        {/* Center overlay — sound + play/pause icons, stay visible while paused */}
        <div
          style={{
            position: "absolute", inset: 0,
            display: "flex", alignItems: "center", justifyContent: "center",
            flexDirection: "column", gap: 14,
            opacity: isHolding ? 0 : (showPauseIcon || feedPaused) ? 1 : 0,
            transition: (showPauseIcon || feedPaused) ? "opacity 0.2s ease" : "opacity 0.4s ease",
            pointerEvents: (isHolding || !(showPauseIcon || feedPaused)) ? "none" : "auto",
          }}
        >
          {/* Sound/mute — tap toggles mute only, never unpauses */}
          <div
            onClick={(e) => { e.stopPropagation(); setMuted((m) => !m) }}
            style={{
              width: 46, height: 46, borderRadius: 23,
              background: "rgba(0,0,0,0.42)", backdropFilter: "blur(14px)",
              border: "1px solid rgba(255,255,255,0.2)",
              display: "flex", alignItems: "center", justifyContent: "center",
              cursor: "pointer",
            }}
          >
            {muted ? (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <path d="M11 5L6 9H2v6h4l5 4V5z" fill="rgba(255,255,255,0.9)"/>
                <line x1="23" y1="9" x2="17" y2="15" stroke="rgba(255,255,255,0.9)" strokeWidth="2.2" strokeLinecap="round"/>
                <line x1="17" y1="9" x2="23" y2="15" stroke="rgba(255,255,255,0.9)" strokeWidth="2.2" strokeLinecap="round"/>
              </svg>
            ) : (
              <svg width="19" height="19" viewBox="0 0 24 24" fill="none">
                <path d="M11 5L6 9H2v6h4l5 4V5z" fill="rgba(255,255,255,0.9)"/>
                <path d="M15.54 8.46a5 5 0 0 1 0 7.07" stroke="rgba(255,255,255,0.9)" strokeWidth="2" strokeLinecap="round"/>
                <path d="M19.07 4.93a10 10 0 0 1 0 14.14" stroke="rgba(255,255,255,0.55)" strokeWidth="2" strokeLinecap="round"/>
              </svg>
            )}
          </div>

          {/* Play/pause — pointerEvents none so tapping goes through to video */}
          <div
            style={{
              width: 66, height: 66, borderRadius: 33,
              background: "rgba(0,0,0,0.42)", backdropFilter: "blur(14px)",
              border: "1px solid rgba(255,255,255,0.2)",
              display: "flex", alignItems: "center", justifyContent: "center",
              pointerEvents: "none",
            }}
          >
            {feedPaused ? (
              <svg width="26" height="26" viewBox="0 0 24 24" fill="white">
                <polygon points="5 3 19 12 5 21 5 3"/>
              </svg>
            ) : (
              <svg width="26" height="26" viewBox="0 0 24 24" fill="white">
                <rect x="6" y="4" width="4" height="16" rx="1.5"/>
                <rect x="14" y="4" width="4" height="16" rx="1.5"/>
              </svg>
            )}
          </div>

        {/* Double-tap like heart — one at a time, extra taps speed it up */}
        {activeHeart && (() => {
          const dur = `${activeHeart.dur}ms`
          const delay = `${activeHeart.delay}ms`
          const timing = "cubic-bezier(0.22,1,0.36,1)"
          return (
            <div key={activeHeart.id} style={{
              position: "absolute",
              left: activeHeart.x - 55,
              top: activeHeart.y - 55,
              width: 110, height: 110,
              pointerEvents: "none",
              zIndex: 60,
              "--float-dist": `-${activeHeart.floatPx}px`,
              /* outer: handles float upward only */
              animationName: "dtHeartFloat",
              animationDuration: dur,
              animationDelay: delay,
              animationTimingFunction: "ease-out",
              animationFillMode: "forwards",
            } as React.CSSProperties}>
              <div style={{
                width: "100%", height: "100%",
                /* inner: handles pop scale + pendulum wobble only */
                animationName: "dtHeartWobble",
                animationDuration: dur,
                animationDelay: delay,
                animationTimingFunction: timing,
                animationFillMode: "forwards",
              }}>
                <svg viewBox="0 0 110 110" width="110" height="110" overflow="visible">
                  <defs>
                    <linearGradient id={`dtg-${activeHeart.id}`} x1="0%" y1="0%" x2="100%" y2="100%">
                      <stop offset="0%" stopColor={activeHeart.g[0]}/>
                      <stop offset="100%" stopColor={activeHeart.g[1]}/>
                    </linearGradient>
                    <filter id={`dtf-${activeHeart.id}`} x="-30%" y="-30%" width="160%" height="160%">
                      <feGaussianBlur stdDeviation="3.5" result="blur"/>
                      <feFlood floodColor={activeHeart.g[1]} floodOpacity="0.5" result="color"/>
                      <feComposite in="color" in2="blur" operator="in" result="glow"/>
                      <feMerge><feMergeNode in="glow"/><feMergeNode in="SourceGraphic"/></feMerge>
                    </filter>
                  </defs>
                  <path
                    d="M55 90 C55 90 14 62 14 36 C14 22 24 13 35 13 C43 13 50 18 55 26 C60 18 67 13 75 13 C86 13 96 22 96 36 C96 62 55 90 55 90 Z"
                    fill={`url(#dtg-${activeHeart.id})`}
                    filter={`url(#dtf-${activeHeart.id})`}
                  />
                </svg>
              </div>
            </div>
          )
        })()}
        </div>
      </div>

      {/* Hold-to-2x badge */}
      {isHolding && (
        <div style={{
          position: "absolute", top: "50%", left: "50%",
          transform: "translate(-50%, -50%)",
          background: "rgba(0,0,0,0.62)", backdropFilter: "blur(12px)",
          border: "1px solid rgba(255,255,255,0.2)",
          borderRadius: 14, padding: "10px 22px",
          color: "white", fontSize: 17, fontWeight: 700, letterSpacing: 0.5,
          pointerEvents: "none", zIndex: 80,
        }}>2×</div>
      )}

      {/* Top bar */}
      <div
        style={{
          position: "absolute",
          top: 44,
          left: 0,
          opacity: isHolding ? 0 : 1,
          transition: "opacity 0.18s ease",
          pointerEvents: isHolding ? "none" : "auto",
          right: 0,
          zIndex: 20,
          display: "flex",
          alignItems: "center",
          justifyContent: "center",
          padding: "6px 0 10px",
        }}
      >
        {(["live", "following", "foryou"] as const).map((tab) => (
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
              fontWeight: activeTab === tab ? 700 : 400,
              fontSize: 15,
              color: activeTab === tab ? "white" : "rgba(255,255,255,0.42)",
              transition: "all 0.2s",
              display: "flex",
              alignItems: "center",
              gap: 5,
              letterSpacing: activeTab === tab ? "-0.01em" : "0",
            }}
          >
            {tab === "live" && (
              <div
                style={{
                  width: 6,
                  height: 6,
                  borderRadius: 3,
                  background: "#EC4899",
                  boxShadow: "0 0 8px #EC4899",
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
                  width: 28,
                  height: 2.5,
                  borderRadius: 2,
                  background: "linear-gradient(90deg,#8B5CF6,#EC4899)",
                }}
              />
            )}
          </button>
        ))}
        {/* Right icons: search (non-Live) or notification (Live) */}
        <div style={{ position:"absolute", right:14, display:"flex", alignItems:"center", gap:10 }}>
          {activeTab !== "live" ? (
            <button onClick={() => setShowSearchPage(true)} style={{ background:"none", border:"none", cursor:"pointer", padding:0 }}>
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                <circle cx="9.5" cy="9.5" r="7" stroke="white" strokeWidth="1.8"/>
                <path d="M15 15L20 20" stroke="white" strokeWidth="1.8" strokeLinecap="round"/>
              </svg>
            </button>
          ) : (
            <button style={{ background:"none", border:"none", cursor:"pointer", padding:0 }}>
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                <path d="M11 3C7.5 3 4.5 5.7 4.5 9v4.5L2.5 16h17l-2-2.5V9C17.5 5.7 14.5 3 11 3z" stroke="white" strokeWidth="1.8" strokeLinejoin="round"/>
                <path d="M9 17.5a2 2 0 004 0" stroke="white" strokeWidth="1.8"/>
              </svg>
            </button>
          )}
          {activeTab === "live" && (
            <button style={{ background:"none", border:"none", cursor:"pointer", padding:0 }}>
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none">
                <path d="M11 3C7.5 3 4.5 5.7 4.5 9v4.5L2.5 16h17l-2-2.5V9C17.5 5.7 14.5 3 11 3z" stroke="white" strokeWidth="1.8" strokeLinejoin="round"/>
                <path d="M9 17.5a2 2 0 004 0" stroke="white" strokeWidth="1.8"/>
              </svg>
            </button>
          )}
        </div>
      </div>

      {/* LIVE tab: full premium redesign */}
      {activeTab === "live" && (
        <>
          {/* Viewer live screen overlay */}
          {viewingStream && (
            <div
              style={{
                position: "absolute",
                inset: 0,
                zIndex: 60,
                transform: streamSlideIn ? `translateX(0) translateY(${streamSwipeY}px)` : "translateX(100%)",
                transition: streamSwipeDir ? "transform 0.32s cubic-bezier(0.22,1,0.36,1), opacity 0.32s" : "transform 0.36s cubic-bezier(0.22,1,0.36,1)",
                opacity: streamSwipeDir ? Math.max(0.3, 1 - Math.abs(streamSwipeY) / 120) : 1,
              }}
            >
              <ThemeContext.Provider value={{ theme: "light", toggleTheme: () => {} }}>
                <LiveRoomScreen
                  data={{ layout: "rows", totalSeats: 6, hostId: 0, isVideo: true, title: viewingStream.name + " · " + viewingStream.category }}
                  onEnd={() => setShowExitSheet(true)}
                />
              </ThemeContext.Provider>

              {/* Swipe zone — covers video canvas (right 40% of screen, middle height) leaving chat/buttons free */}
              {streamSlideIn && !showExitSheet && (
                <div
                  style={{ position: "absolute", top: 90, right: 0, width: "42%", bottom: 160, zIndex: 25, cursor: "ns-resize" }}
                  onPointerDown={(e) => { isStreamSwiping.current = true; streamSwipeStartY.current = e.clientY; setStreamSwipeY(0); e.currentTarget.setPointerCapture(e.pointerId) }}
                  onPointerMove={(e) => { if (!isStreamSwiping.current) return; const dy = e.clientY - streamSwipeStartY.current; setStreamSwipeY(dy * 0.38) }}
                  onPointerUp={(e) => {
                    isStreamSwiping.current = false
                    const dy = e.clientY - streamSwipeStartY.current
                    if (dy < -55) navigateStream("up")
                    else if (dy > 55) navigateStream("down")
                    else setStreamSwipeY(0)
                  }}
                >
                  {/* Hint arrows */}
                  <div style={{ position: "absolute", top: "30%", left: "50%", transform: "translateX(-50%)", display: "flex", flexDirection: "column", alignItems: "center", gap: 2, opacity: Math.abs(streamSwipeY) > 20 ? Math.min(0.85, Math.abs(streamSwipeY) / 55) : 0.18, transition: "opacity 0.12s", pointerEvents: "none" }}>
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="white" strokeWidth="2.5" strokeLinecap="round"><polyline points="18 15 12 9 6 15"/></svg>
                    <div style={{ width: 1, height: 18, background: "rgba(255,255,255,0.3)" }} />
                    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="white" strokeWidth="2.5" strokeLinecap="round"><polyline points="6 9 12 15 18 9"/></svg>
                  </div>
                </div>
              )}

              {/* Exit sheet */}
              {showExitSheet && (
                <div style={{ position: "absolute", inset: 0, zIndex: 200, display: "flex", flexDirection: "column", justifyContent: "flex-end" }}
                  onClick={(e) => { if (e.target === e.currentTarget) setShowExitSheet(false) }}>
                  <div style={{ position: "absolute", inset: 0, background: "rgba(0,0,0,0.55)", backdropFilter: "blur(4px)" }} />
                  <div style={{ position: "relative", background: "linear-gradient(180deg,#F0EEFF 0%,#F5F4FF 100%)", borderRadius: "24px 24px 0 0", padding: "20px 20px 36px", animation: "slideUpSheet 0.38s cubic-bezier(0.22,1,0.36,1)" }}>
                    <div style={{ display: "flex", justifyContent: "center", marginBottom: 16 }}>
                      <div style={{ width: 36, height: 4, borderRadius: 2, background: "rgba(109,40,217,0.18)" }} />
                    </div>

                    {/* Stream card preview */}
                    <div style={{ display: "flex", alignItems: "center", gap: 12, padding: "12px 14px", background: "rgba(109,40,217,0.07)", border: "1px solid rgba(109,40,217,0.12)", borderRadius: 16, marginBottom: 20 }}>
                      <div style={{ width: 46, height: 46, borderRadius: 12, background: `linear-gradient(135deg,${viewingStream.color},#EC4899)`, display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                        <span style={{ color: "white", fontSize: 14, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>{viewingStream.initials}</span>
                      </div>
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 700, color: "#1E0A50" }}>{viewingStream.name}</div>
                        <div style={{ fontSize: 12, color: "rgba(30,10,80,0.5)", fontFamily: "'Outfit',sans-serif" }}>{viewingStream.flag} · {viewingStream.category}</div>
                      </div>
                      <div style={{ display: "flex", alignItems: "center", gap: 4 }}>
                        <span style={{ fontSize: 11 }}>👁</span>
                        <span style={{ color: "#5B21B6", fontSize: 12, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{viewingStream.viewers}</span>
                      </div>
                    </div>

                    <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 15, fontWeight: 700, color: "#1E0A50", textAlign: "center", marginBottom: 18 }}>Leave this broadcast?</div>

                    {/* Minimize option */}
                    <button onClick={minimizeStream}
                      style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "16px 18px", background: "rgba(109,40,217,0.07)", border: "1px solid rgba(109,40,217,0.16)", borderRadius: 16, cursor: "pointer", marginBottom: 10, textAlign: "left" }}>
                      <div style={{ width: 44, height: 44, borderRadius: 12, background: "linear-gradient(135deg,rgba(109,40,217,0.15),rgba(219,39,119,0.1))", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#6D28D9" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                          <path d="M8 3H5a2 2 0 0 0-2 2v3m18 0V5a2 2 0 0 0-2-2h-3m0 18h3a2 2 0 0 0 2-2v-3M3 16v3a2 2 0 0 0 2 2h3"/>
                        </svg>
                      </div>
                      <div>
                        <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 700, color: "#1E0A50" }}>Minimize</div>
                        <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 12, color: "rgba(30,10,80,0.5)", marginTop: 2 }}>Keep watching in mini player</div>
                      </div>
                      <div style={{ marginLeft: "auto", background: "rgba(109,40,217,0.1)", borderRadius: 20, padding: "4px 10px" }}>
                        <span style={{ fontSize: 10, color: "#6D28D9", fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>PiP</span>
                      </div>
                    </button>

                    {/* Close option */}
                    <button onClick={closeStream}
                      style={{ width: "100%", display: "flex", alignItems: "center", gap: 14, padding: "16px 18px", background: "rgba(239,68,68,0.05)", border: "1px solid rgba(239,68,68,0.14)", borderRadius: 16, cursor: "pointer", textAlign: "left" }}>
                      <div style={{ width: 44, height: 44, borderRadius: 12, background: "rgba(239,68,68,0.1)", display: "flex", alignItems: "center", justifyContent: "center", flexShrink: 0 }}>
                        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#EF4444" strokeWidth="2" strokeLinecap="round">
                          <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
                        </svg>
                      </div>
                      <div>
                        <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 700, color: "#EF4444" }}>Close</div>
                        <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 12, color: "rgba(30,10,80,0.5)", marginTop: 2 }}>Leave this stream</div>
                      </div>
                    </button>

                    {/* Cancel */}
                    <button onClick={() => setShowExitSheet(false)}
                      style={{ width: "100%", marginTop: 10, height: 44, background: "none", border: "none", cursor: "pointer", fontFamily: "'Outfit',sans-serif", fontSize: 14, fontWeight: 600, color: "rgba(30,10,80,0.45)" }}>
                      Cancel, stay in stream
                    </button>
                  </div>
                </div>
              )}
            </div>
          )}

          {/* Mini-player (PiP) — draggable, bottom-right corner */}
          {minimizedStream && !viewingStream && (
            <div
              style={{
                position: "absolute",
                bottom: 90 - pipPos.y,
                right: 14 - pipPos.x,
                zIndex: 55,
                width: 140,
                animation: "scaleIn 0.3s cubic-bezier(0.22,1,0.36,1)",
                touchAction: "none",
                userSelect: "none",
              }}
              onPointerDown={(e) => {
                isPipDragging.current = true
                pipDragStart.current = { px: pipPos.x, py: pipPos.y, ex: e.clientX, ey: e.clientY }
                e.currentTarget.setPointerCapture(e.pointerId)
              }}
              onPointerMove={(e) => {
                if (!isPipDragging.current) return
                const dx = e.clientX - pipDragStart.current.ex
                const dy = e.clientY - pipDragStart.current.ey
                setPipPos({ x: pipDragStart.current.px + dx, y: pipDragStart.current.py + dy })
              }}
              onPointerUp={(e) => {
                const dx = Math.abs(e.clientX - pipDragStart.current.ex)
                const dy = Math.abs(e.clientY - pipDragStart.current.ey)
                isPipDragging.current = false
                if (dx < 6 && dy < 6) openStream(minimizedStream)
              }}
            >
              {/* Card */}
              <div style={{
                background: "linear-gradient(145deg,#1a0836,#2d0f5c)",
                borderRadius: 14,
                overflow: "hidden",
                boxShadow: "0 8px 28px rgba(109,40,217,0.45), 0 2px 8px rgba(0,0,0,0.35)",
                border: "1.5px solid rgba(139,92,246,0.35)",
              }}>
                {/* Fake stream preview */}
                <div style={{ height: 80, background: `linear-gradient(135deg,${minimizedStream.color}88,#EC489966)`, display: "flex", alignItems: "center", justifyContent: "center", position: "relative" }}>
                  <div style={{ width: 38, height: 38, borderRadius: 10, background: `linear-gradient(135deg,${minimizedStream.color},#EC4899)`, display: "flex", alignItems: "center", justifyContent: "center", border: "2px solid rgba(255,255,255,0.4)" }}>
                    <span style={{ color: "white", fontSize: 12, fontWeight: 800, fontFamily: "'Outfit',sans-serif" }}>{minimizedStream.initials}</span>
                  </div>
                  {/* Dismiss ✕ */}
                  <div
                    onClick={(e) => { e.stopPropagation(); setMinimizedStream(null) }}
                    style={{ position: "absolute", top: 6, right: 6, width: 22, height: 22, borderRadius: 6, background: "rgba(0,0,0,0.5)", display: "flex", alignItems: "center", justifyContent: "center", cursor: "pointer" }}
                  >
                    <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="rgba(255,255,255,0.85)" strokeWidth="2.8" strokeLinecap="round">
                      <line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
                    </svg>
                  </div>
                  {/* Viewer count */}
                  <div style={{ position: "absolute", bottom: 5, left: 7, display: "flex", alignItems: "center", gap: 3, background: "rgba(0,0,0,0.45)", borderRadius: 8, padding: "2px 6px" }}>
                    <span style={{ fontSize: 9 }}>👁</span>
                    <span style={{ color: "white", fontSize: 9, fontWeight: 700, fontFamily: "'Outfit',sans-serif" }}>{minimizedStream.viewers}</span>
                  </div>
                </div>
                {/* Name row */}
                <div style={{ padding: "6px 8px 8px" }}>
                  <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 11, fontWeight: 700, color: "white", whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{minimizedStream.name}</div>
                  <div style={{ fontFamily: "'Outfit',sans-serif", fontSize: 10, color: "rgba(255,255,255,0.5)", marginTop: 1, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{minimizedStream.flag} {minimizedStream.category}</div>
                </div>
              </div>
            </div>
          )}

          <LiveBrowsePane
            streams={LIVE_STREAMS}
            bannerIdx={liveBannerIdx}
            setBannerIdx={setLiveBannerIdx}
            countryFilter={liveCountryFilter}
            setCountryFilter={setLiveCountryFilter}
            searchOpen={liveSearchOpen}
            setSearchOpen={setLiveSearchOpen}
            searchQuery={liveSearchQuery}
            setSearchQuery={setLiveSearchQuery}
            onOpenStream={openStream}
          />
        </>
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
                opacity: isHolding ? 0 : 1,
                transition: "opacity 0.18s ease",
                pointerEvents: isHolding ? "none" : "auto",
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
                onClick={() => {
                  setShowComments(true)
                  setCommentsReady(false)
                  setCommentsScroll(0)
                  requestAnimationFrame(() => requestAnimationFrame(() => setCommentsReady(true)))
                }}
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
                onClick={() => setShowSoundPage(true)}
                style={{
                  width: 46,
                  height: 46,
                  borderRadius: 23,
                  background: "linear-gradient(135deg,#1a1a2e,#7C3AED)",
                  border: "3px solid rgba(255,255,255,0.12)",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "center",
                  cursor: "pointer",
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
                opacity: isHolding ? 0 : 1,
                transition: "opacity 0.18s ease",
                pointerEvents: isHolding ? "none" : "auto",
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
                onClick={() => setShowSoundPage(true)}
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 8,
                  overflow: "hidden",
                  cursor: "pointer",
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
          opacity: isHolding ? 0 : 1,
          transition: "opacity 0.18s ease",
          pointerEvents: isHolding ? "none" : "auto",
        }}
      >
        {bottomNav}
      </div>

      {/* ── Comments Sheet ── */}
      {showComments && (() => {
        const MOCK_COMMENTS = [
          { id:1, user:"alexjordan", avatar:"https://i.pravatar.cc/150?img=11", text:"This is absolutely incredible, never seen anything like it before 🔥", time:"2d", likes:1240, replies:[
            { id:101, user:"sam_waves", avatar:"https://i.pravatar.cc/150?img=22", text:"Totally agree, mind-blowing content!", time:"1d", likes:87 },
            { id:102, user:"priya.k", avatar:"https://i.pravatar.cc/150?img=33", text:"Same, been watching on repeat 😂", time:"22h", likes:34 },
          ]},
          { id:2, user:"marina_vibe", avatar:"https://i.pravatar.cc/150?img=44", text:"POV: you found this at 3am and now you can't sleep", time:"1d", likes:892, replies:[
            { id:103, user:"nightowl99", avatar:"https://i.pravatar.cc/150?img=55", text:"Every single time 💀", time:"20h", likes:215 },
          ]},
          { id:3, user:"_dakarai_", avatar:"https://i.pravatar.cc/150?img=66", text:"The way it just comes together at the end... chef's kiss", time:"22h", likes:589, replies:[] },
          { id:4, user:"tomasz.w", avatar:"https://i.pravatar.cc/150?img=77", text:"Okay but can we talk about the background music? What's the song?", time:"18h", likes:324, replies:[
            { id:104, user:"alexjordan", avatar:"https://i.pravatar.cc/150?img=11", text:"It's in the description!", time:"17h", likes:44 },
            { id:105, user:"dj_lena", avatar:"https://i.pravatar.cc/150?img=88", text:"Shazam'd it — it's 'Blinding Lights' remix", time:"15h", likes:92 },
            { id:106, user:"tomasz.w", avatar:"https://i.pravatar.cc/150?img=77", text:"Thanks everyone!", time:"14h", likes:12 },
          ]},
          { id:5, user:"zara_official", avatar:"https://i.pravatar.cc/150?img=12", text:"Sending this to everyone I know rn", time:"15h", likes:203, replies:[] },
          { id:6, user:"ben_hacks", avatar:"https://i.pravatar.cc/150?img=23", text:"Algorithm really said 'trust me bro' and delivered", time:"12h", likes:178, replies:[
            { id:107, user:"chloe_dee", avatar:"https://i.pravatar.cc/150?img=34", text:"Algorithm understood the assignment 😭", time:"11h", likes:56 },
          ]},
          { id:7, user:"nadia_arts", avatar:"https://i.pravatar.cc/150?img=45", text:"The editing on this is next level, what software did you use?", time:"10h", likes:145, replies:[] },
          { id:8, user:"jay_creates", avatar:"https://i.pravatar.cc/150?img=56", text:"Came here from another video and I'm staying forever", time:"8h", likes:98, replies:[] },
          { id:9, user:"luke_fx", avatar:"https://i.pravatar.cc/150?img=67", text:"Not me watching this for the 12th time today", time:"6h", likes:76, replies:[] },
          { id:10, user:"mia.photos", avatar:"https://i.pravatar.cc/150?img=78", text:"Please tell me there's a part 2 coming soon 🙏", time:"4h", likes:54, replies:[] },
        ]

        // video stays fixed at 38% while sheet is open
        const sortLabels: Record<string,string> = { top:"Top", newest:"Newest", media:"With Media" }

        const sheetDragHandlers = {
          onPointerDown(e: React.PointerEvent) {
            commentsDragging.current = true
            commentsDragStart.current = e.clientY
            setCommentsDragY(0);
            (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
          },
          onPointerMove(e: React.PointerEvent) {
            if (!commentsDragging.current) return
            setCommentsDragY(Math.max(0, e.clientY - commentsDragStart.current))
          },
          onPointerUp(e: React.PointerEvent) {
            commentsDragging.current = false
            const dy = e.clientY - commentsDragStart.current
            if (dy > 80) {
              // animate out: slide video back to full, sheet back down
              setCommentsReady(false)
              setTimeout(() => setShowComments(false), 420)
            }
            setCommentsDragY(0)
          },
        }

        const isReady = commentsReady
        const sheetOffsetY = commentsDragY + (isReady ? 0 : 800)

        return (
          <div style={{ position:"absolute", inset:0, zIndex:100, display:"flex", flexDirection:"column", overflow:"hidden" }}>
            {/* Video — shrinks from 100% → 38% as sheet enters */}
            <div style={{
              height: isReady ? "38%" : "100%",
              position:"relative", overflow:"hidden", flexShrink:0,
              transition:"height 0.42s cubic-bezier(0.22,1,0.36,1)",
            }}>
              <img src={post.img} alt="" style={{ width:"100%", height:"100%", objectFit:"cover" }} />
              <div style={{ position:"absolute", inset:0, background:"linear-gradient(180deg,rgba(0,0,0,0.35) 0%,transparent 55%,rgba(0,0,0,0.5) 100%)" }} />
            </div>

            {/* Comments sheet — slides up from below as video shrinks */}
            <div style={{
              flex:1, background:"#fff", borderRadius:"20px 20px 0 0",
              display:"flex", flexDirection:"column", overflow:"hidden",
              boxShadow:"0 -6px 40px rgba(0,0,0,0.22)",
              transform: `translateY(${sheetOffsetY}px)`,
              transition: commentsDragging.current ? "none" : "transform 0.42s cubic-bezier(0.22,1,0.36,1)",
              touchAction:"none",
            }}>
              {/* ── Unified drag zone: pill + header row — drag anywhere here to dismiss ── */}
              <div
                {...sheetDragHandlers}
                style={{ flexShrink:0, cursor:"grab", userSelect:"none", touchAction:"none" }}
              >
                {/* Pill */}
                <div style={{ display:"flex", justifyContent:"center", paddingTop:10, paddingBottom:8 }}>
                  <div style={{ width:40, height:4, borderRadius:2, background:"#ddd" }} />
                </div>
                {/* Header row */}
                <div style={{ display:"flex", alignItems:"center", padding:"0 18px 12px", borderBottom:"1px solid #f0f0f0" }}>
                  <span style={{ fontWeight:700, fontSize:15, color:"#111", flex:1 }}>1,456 comments</span>
                  <button
                    onPointerDown={e => e.stopPropagation()}
                    onClick={() => setShowSortMenu(s => !s)}
                    style={{ background:"none", border:"none", cursor:"pointer", padding:"4px 6px", fontSize:20, color:"#555", lineHeight:1 }}
                  >≡</button>
                  {showSortMenu && (
                    <div style={{ position:"absolute", top:110, right:14, background:"white", borderRadius:14, boxShadow:"0 4px 24px rgba(0,0,0,0.16)", padding:"6px 0", zIndex:20, minWidth:150 }}>
                      {(["top","newest","media"] as const).map(s => (
                        <button key={s} onPointerDown={e=>e.stopPropagation()} onClick={() => { setCommentSort(s); setShowSortMenu(false) }} style={{
                          display:"block", width:"100%", padding:"12px 18px", background:"none", border:"none",
                          textAlign:"left", fontSize:14, fontWeight: commentSort === s ? 700 : 400,
                          color: commentSort === s ? "#7C3AED" : "#333", cursor:"pointer",
                        }}>{sortLabels[s]}</button>
                      ))}
                    </div>
                  )}
                </div>
              </div>

              {/* Scrollable comments — completely independent from sheet drag */}
              <div
                style={{ flex:1, overflowY:"auto", padding:"0 0 16px", overscrollBehavior:"contain" }}
              >
                {MOCK_COMMENTS.map(c => {
                  const isLiked = likedComments.has(c.id)
                  const isDisliked = dislikedComments.has(c.id)
                  const repliesOpen = expandedReplies.has(c.id)
                  return (
                    <div key={c.id} style={{ padding:"14px 16px 0" }}>
                      <div style={{ display:"flex", gap:10 }}>
                        {/* Avatar */}
                        <img src={c.avatar} alt="" style={{ width:38, height:38, borderRadius:19, objectFit:"cover", flexShrink:0, marginTop:2 }} />
                        {/* Body */}
                        <div style={{ flex:1, minWidth:0 }}>
                          <div style={{ fontWeight:600, fontSize:13, color:"#888", marginBottom:3 }}>{c.user}</div>
                          <div style={{ fontSize:14, color:"#111", lineHeight:1.45, marginBottom:7 }}>{c.text}</div>
                          {/* Meta row */}
                          <div style={{ display:"flex", alignItems:"center", justifyContent:"space-between" }}>
                            <div style={{ display:"flex", gap:14, alignItems:"center" }}>
                              <span style={{ fontSize:12, color:"#aaa" }}>{c.time}</span>
                              <button style={{ background:"none", border:"none", fontSize:12, color:"#888", fontWeight:600, cursor:"pointer", padding:0 }}>Reply</button>
                            </div>
                            {/* Like / dislike */}
                            <div style={{ display:"flex", alignItems:"center", gap:10 }}>
                              <button
                                onClick={() => setLikedComments(s => { const n=new Set(s); isLiked ? n.delete(c.id) : n.add(c.id); if(!isLiked) { setDislikedComments(d=>{const m=new Set(d);m.delete(c.id);return m}) } return n })}
                                style={{ background:"none", border:"none", cursor:"pointer", display:"flex", alignItems:"center", gap:3, padding:0 }}
                              >
                                <svg width="16" height="16" viewBox="0 0 24 24" fill={isLiked ? "#EC4899" : "none"} stroke={isLiked ? "#EC4899" : "#aaa"} strokeWidth="1.8">
                                  <path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z"/>
                                </svg>
                                <span style={{ fontSize:12, color: isLiked ? "#EC4899" : "#aaa", minWidth:20 }}>{isLiked ? c.likes+1 : c.likes}</span>
                              </button>
                              <button
                                onClick={() => setDislikedComments(s => { const n=new Set(s); isDisliked ? n.delete(c.id) : n.add(c.id); if(!isDisliked) { setLikedComments(l=>{const m=new Set(l);m.delete(c.id);return m}) } return n })}
                                style={{ background:"none", border:"none", cursor:"pointer", padding:0 }}
                              >
                                <svg width="16" height="16" viewBox="0 0 24 24" fill={isDisliked ? "#6366f1" : "none"} stroke={isDisliked ? "#6366f1" : "#aaa"} strokeWidth="1.8">
                                  <path d="M10 15v4a3 3 0 003 3l4-9V2H5.72a2 2 0 00-2 1.7l-1.38 9a2 2 0 002 2.3H10z"/>
                                  <path d="M17 2h2.67A2.31 2.31 0 0122 4v7a2.31 2.31 0 01-2.33 2H17"/>
                                </svg>
                              </button>
                            </div>
                          </div>

                          {/* View replies */}
                          {c.replies.length > 0 && (
                            <button
                              onClick={() => setExpandedReplies(s => { const n=new Set(s); repliesOpen ? n.delete(c.id) : n.add(c.id); return n })}
                              style={{ display:"flex", alignItems:"center", gap:5, background:"none", border:"none", cursor:"pointer", padding:"8px 0 0", color:"#7C3AED", fontSize:13, fontWeight:600 }}
                            >
                              <div style={{ width:24, height:1, background:"#ddd", marginRight:4 }} />
                              View {c.replies.length} repl{c.replies.length===1?"y":"ies"} {repliesOpen ? "▲" : "▾"}
                            </button>
                          )}

                          {/* Expanded replies */}
                          {repliesOpen && c.replies.map(r => (
                            <div key={r.id} style={{ display:"flex", gap:8, marginTop:12, paddingLeft:4 }}>
                              <img src={r.avatar} alt="" style={{ width:28, height:28, borderRadius:14, objectFit:"cover", flexShrink:0, marginTop:2 }} />
                              <div style={{ flex:1 }}>
                                <div style={{ fontWeight:600, fontSize:12, color:"#888", marginBottom:2 }}>{r.user}</div>
                                <div style={{ fontSize:13, color:"#111", lineHeight:1.4, marginBottom:5 }}>{r.text}</div>
                                <div style={{ display:"flex", alignItems:"center", justifyContent:"space-between" }}>
                                  <div style={{ display:"flex", gap:10, alignItems:"center" }}>
                                    <span style={{ fontSize:11, color:"#bbb" }}>{r.time}</span>
                                    <button style={{ background:"none", border:"none", fontSize:11, color:"#999", fontWeight:600, cursor:"pointer", padding:0 }}>Reply</button>
                                  </div>
                                  <div style={{ display:"flex", alignItems:"center", gap:6 }}>
                                    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="#bbb" strokeWidth="1.8"><path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z"/></svg>
                                    <span style={{ fontSize:11, color:"#bbb" }}>{r.likes}</span>
                                  </div>
                                </div>
                              </div>
                            </div>
                          ))}
                        </div>
                      </div>
                      <div style={{ height:1, background:"#f5f5f5", marginTop:14, marginLeft:48 }} />
                    </div>
                  )
                })}
              </div>

              {/* Add comment input */}
              <div style={{
                display:"flex", alignItems:"center", gap:10, padding:"10px 14px 24px",
                borderTop:"1px solid #f0f0f0", background:"white", flexShrink:0,
              }}>
                <img src="https://i.pravatar.cc/150?img=5" alt="" style={{ width:34, height:34, borderRadius:17, objectFit:"cover", flexShrink:0 }} />
                <div style={{ flex:1, background:"#f5f5f5", borderRadius:22, padding:"10px 14px", fontSize:14, color:"#aaa", cursor:"text" }}>
                  Add comment...
                </div>
                <div style={{ display:"flex", gap:14, alignItems:"center" }}>
                  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#888" strokeWidth="1.8"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1.5"/><polyline points="21 15 16 10 5 21"/></svg>
                  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#888" strokeWidth="1.8"><circle cx="12" cy="12" r="10"/><path d="M8 13s1.5 2 4 2 4-2 4-2"/><line x1="9" y1="9" x2="9.01" y2="9"/><line x1="15" y1="9" x2="15.01" y2="9"/></svg>
                  <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="#888" strokeWidth="1.8"><text x="4" y="18" fontSize="16" fontWeight="bold" fill="#888">@</text></svg>
                </div>
              </div>
            </div>
          </div>
        )
      })()}

      {/* ── Sound Page ── */}
      {showSoundPage && (
        <div style={{ position:"absolute", inset:0, zIndex:120, background:"#fff", display:"flex", flexDirection:"column", animation:"slideUp 0.32s cubic-bezier(0.22,1,0.36,1)" }}>
          {/* Top bar */}
          <div style={{ display:"flex", alignItems:"center", gap:10, padding:"52px 14px 12px", borderBottom:"1px solid rgba(0,0,0,0.08)" }}>
            <button onClick={() => setShowSoundPage(false)} style={{ background:"none", border:"none", cursor:"pointer", padding:4, flexShrink:0 }}>
              <svg width="22" height="22" viewBox="0 0 22 22" fill="none"><path d="M14 4L7 11l7 7" stroke="#111" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/></svg>
            </button>
            <div style={{ flex:1, background:"#f3f3f3", borderRadius:22, display:"flex", alignItems:"center", gap:8, padding:"9px 14px" }}>
              <svg width="15" height="15" viewBox="0 0 22 22" fill="none"><circle cx="9.5" cy="9.5" r="7" stroke="#888" strokeWidth="1.8"/><path d="M15 15L20 20" stroke="#888" strokeWidth="1.8" strokeLinecap="round"/></svg>
              <span style={{ fontSize:14, color:"#888" }}>Find related content</span>
            </div>
            {/* Share icon — forward/export style */}
            <button style={{ background:"none", border:"none", cursor:"pointer", padding:4, flexShrink:0 }}>
              <svg width="22" height="22" viewBox="0 0 24 24" fill="none">
                <circle cx="18" cy="5" r="3" stroke="#111" strokeWidth="1.8"/>
                <circle cx="6" cy="12" r="3" stroke="#111" strokeWidth="1.8"/>
                <circle cx="18" cy="19" r="3" stroke="#111" strokeWidth="1.8"/>
                <path d="M8.59 13.51l6.83 3.98M15.41 6.51l-6.82 3.98" stroke="#111" strokeWidth="1.8"/>
              </svg>
            </button>
          </div>

          {/* Scrollable content */}
          <div style={{ flex:1, overflowY:"auto" }}>
            {/* Sound info header */}
            <div style={{ padding:"20px 18px 16px", display:"flex", gap:16, alignItems:"center" }}>
              <div style={{ position:"relative", flexShrink:0 }}>
                <div style={{ width:80, height:80, borderRadius:40, background:"linear-gradient(135deg,#7C3AED,#EC4899)", border:"3px solid #8B5CF6", display:"flex", alignItems:"center", justifyContent:"center", overflow:"hidden" }}>
                  <img src={post.creator.avatar} alt="" style={{ width:"100%", height:"100%", objectFit:"cover" }} />
                </div>
                <div style={{ position:"absolute", inset:"-4px", borderRadius:44, border:"2px solid #8B5CF6", pointerEvents:"none" }} />
              </div>
              <div style={{ flex:1 }}>
                <div style={{ display:"flex", alignItems:"center", gap:8, marginBottom:4 }}>
                  <span style={{ fontWeight:800, fontSize:18, color:"#111" }}>Original Sound</span>
                  <div style={{ width:28, height:28, borderRadius:14, background:"#7C3AED", display:"flex", alignItems:"center", justifyContent:"center" }}>
                    <svg width="12" height="12" viewBox="0 0 12 12" fill="white"><polygon points="3,1 11,6 3,11"/></svg>
                  </div>
                </div>
                <button style={{ background:"none", border:"none", cursor:"pointer", padding:0, display:"flex", alignItems:"center", gap:4, marginBottom:6 }}>
                  <span style={{ fontSize:14, fontWeight:600, color:"#111" }}>{post.creator.handle}</span>
                  <svg width="14" height="14" viewBox="0 0 14 14" fill="none"><path d="M5 3l4 4-4 4" stroke="#888" strokeWidth="1.8" strokeLinecap="round"/></svg>
                </button>
                <span style={{ fontSize:13, color:"#888" }}>20 posts</span>
              </div>
            </div>

            {/* Save button */}
            <div style={{ padding:"0 18px 20px" }}>
              <button style={{ width:"100%", padding:"13px 0", borderRadius:12, background:"#f3f3f3", border:"none", cursor:"pointer", display:"flex", alignItems:"center", justifyContent:"center", gap:8 }}>
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none"><path d="M19 21l-7-5-7 5V5a2 2 0 012-2h10a2 2 0 012 2z" stroke="#111" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/></svg>
                <span style={{ fontWeight:700, fontSize:15, color:"#111" }}>Save</span>
              </button>
            </div>

            {/* Videos grid */}
            <div style={{ display:"grid", gridTemplateColumns:"repeat(3,1fr)", gap:2, padding:"0 0 120px" }}>
              {[...Array(9)].map((_, i) => {
                const imgs = ["https://picsum.photos/seed/s1/200/280","https://picsum.photos/seed/s2/200/280","https://picsum.photos/seed/s3/200/280","https://picsum.photos/seed/s4/200/280","https://picsum.photos/seed/s5/200/280","https://picsum.photos/seed/s6/200/280","https://picsum.photos/seed/s7/200/280","https://picsum.photos/seed/s8/200/280","https://picsum.photos/seed/s9/200/280"]
                return (
                  <div key={i} style={{ position:"relative", aspectRatio:"9/16", overflow:"hidden", background:"#111" }}>
                    <img src={imgs[i]} alt="" style={{ width:"100%", height:"100%", objectFit:"cover" }} />
                    {i === 0 && (
                      <div style={{ position:"absolute", top:6, left:6, background:"#FF3B30", borderRadius:6, padding:"2px 7px" }}>
                        <span style={{ fontSize:11, fontWeight:700, color:"white" }}>Original</span>
                      </div>
                    )}
                    <div style={{ position:"absolute", bottom:0, inset:"auto 0 0", background:"linear-gradient(transparent,rgba(0,0,0,0.55))", padding:"16px 6px 6px" }}>
                      <span style={{ fontSize:11, color:"white", fontWeight:600 }}>{Math.floor(Math.random()*900+100)}K</span>
                    </div>
                  </div>
                )
              })}
            </div>
          </div>

          {/* Bottom CTA */}
          <div style={{ position:"absolute", bottom:0, left:0, right:0, padding:"12px 16px 32px", background:"#fff", borderTop:"1px solid rgba(0,0,0,0.08)", display:"flex", gap:10 }}>
            <button style={{ flex:1, padding:"13px 0", borderRadius:12, background:"#f3f3f3", border:"none", cursor:"pointer", display:"flex", alignItems:"center", justifyContent:"center", gap:8 }}>
              <img src={post.creator.avatar} alt="" style={{ width:22, height:22, borderRadius:11, objectFit:"cover" }} />
              <span style={{ fontWeight:700, fontSize:14, color:"#111" }}>Post to Story</span>
            </button>
            <button style={{ flex:2, padding:"13px 0", borderRadius:12, background:"linear-gradient(135deg,#EC4899,#8B5CF6)", border:"none", cursor:"pointer", display:"flex", alignItems:"center", justifyContent:"center", gap:8 }}>
              <svg width="18" height="18" viewBox="0 0 24 24" fill="white"><circle cx="12" cy="12" r="3"/><path d="M2 12h3m14 0h3M12 2v3m0 14v3" stroke="white" strokeWidth="2" strokeLinecap="round"/></svg>
              <span style={{ fontWeight:700, fontSize:15, color:"white" }}>Use sound</span>
            </button>
          </div>
        </div>
      )}

      {/* ── Search Page ── */}
      {showSearchPage && (() => {
        const RECENTS = [
          { id:1, text:"trending dance challenge", thumb:null },
          { id:2, text:"cooking with asmr", thumb:null },
          { id:3, text:"", thumb:"https://i.pravatar.cc/150?img=10" },
          { id:4, text:"viral cat videos funny", thumb:null },
          { id:5, text:"", thumb:"https://i.pravatar.cc/150?img=22" },
          { id:6, text:"", thumb:"https://i.pravatar.cc/150?img=35" },
        ]
        const YOU_MAY_LIKE = [
          { text:"trending sounds this week", sub:"Related to your search", hot:true },
          { text:"funny fails compilation", sub:"Just watched", hot:true },
          { text:"morning routine aesthetic", sub:"", hot:false },
          { text:"street food pakistan", sub:"", hot:false },
          { text:"diy home decor ideas", sub:"Related to your search", hot:false },
          { text:"satisfying videos compilation", sub:"", hot:false },
          { text:"cricket highlights today", sub:"", hot:false },
          { text:"study with me lofi", sub:"Related to your search", hot:false },
        ]
        return (
          <div style={{ position:"absolute", inset:0, zIndex:120, background:"#fff", display:"flex", flexDirection:"column", animation:"slideUp 0.28s cubic-bezier(0.22,1,0.36,1)" }}>
            {/* Search bar */}
            <div style={{ display:"flex", alignItems:"center", gap:10, padding:"52px 14px 12px" }}>
              <button onClick={() => setShowSearchPage(false)} style={{ background:"none", border:"none", cursor:"pointer", padding:4, flexShrink:0 }}>
                <svg width="22" height="22" viewBox="0 0 22 22" fill="none"><path d="M14 4L7 11l7 7" stroke="#111" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/></svg>
              </button>
              <div style={{ flex:1, background:"#f3f3f3", borderRadius:22, display:"flex", alignItems:"center", gap:8, padding:"10px 14px" }}>
                <svg width="15" height="15" viewBox="0 0 22 22" fill="none"><circle cx="9.5" cy="9.5" r="7" stroke="#888" strokeWidth="1.8"/><path d="M15 15L20 20" stroke="#888" strokeWidth="1.8" strokeLinecap="round"/></svg>
                <input autoFocus placeholder="Search..." style={{ flex:1, background:"none", border:"none", outline:"none", fontSize:15, color:"#111", fontFamily:"'Outfit',sans-serif" }} />
              </div>
              <button style={{ background:"none", border:"none", cursor:"pointer", padding:4, flexShrink:0 }}>
                <span style={{ fontSize:14, fontWeight:700, color:"#7C3AED" }}>Search</span>
              </button>
            </div>

            <div style={{ flex:1, overflowY:"auto" }}>
              {/* Recent searches */}
              <div style={{ padding:"4px 0 0" }}>
                {RECENTS.map(r => (
                  <div key={r.id} style={{ display:"flex", alignItems:"center", gap:12, padding:"11px 18px" }}>
                    <div style={{ width:32, height:32, borderRadius: r.thumb ? 8 : 16, background:"#f3f3f3", display:"flex", alignItems:"center", justifyContent:"center", flexShrink:0, overflow:"hidden" }}>
                      {r.thumb ? <img src={r.thumb} alt="" style={{ width:"100%", height:"100%", objectFit:"cover" }} /> : (
                        <svg width="16" height="16" viewBox="0 0 24 24" fill="none"><circle cx="12" cy="12" r="9" stroke="#888" strokeWidth="1.6"/><path d="M12 7v5l3 3" stroke="#888" strokeWidth="1.6" strokeLinecap="round"/></svg>
                      )}
                    </div>
                    <span style={{ flex:1, fontSize:15, color:"#111", fontWeight:400 }}>{r.text || "Recent video"}</span>
                    <button style={{ background:"none", border:"none", cursor:"pointer", padding:4, color:"#888", fontSize:18, lineHeight:1 }}>×</button>
                  </div>
                ))}
                <button style={{ width:"100%", padding:"10px 18px", background:"none", border:"none", cursor:"pointer", textAlign:"center", fontSize:14, color:"#888", display:"flex", alignItems:"center", justifyContent:"center", gap:4 }}>
                  See more <svg width="12" height="12" viewBox="0 0 12 12" fill="none"><path d="M2 4l4 4 4-4" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round"/></svg>
                </button>
              </div>

              {/* You may like */}
              <div style={{ padding:"6px 0 40px" }}>
                <div style={{ display:"flex", alignItems:"center", justifyContent:"space-between", padding:"10px 18px 6px" }}>
                  <span style={{ fontWeight:800, fontSize:16, color:"#111" }}>You may like</span>
                  <div style={{ display:"flex", alignItems:"center", gap:12 }}>
                    <button style={{ background:"none", border:"none", cursor:"pointer", display:"flex", alignItems:"center", gap:4, fontSize:13, color:"#888", fontWeight:600 }}>
                      <svg width="14" height="14" viewBox="0 0 24 24" fill="none"><path d="M23 4a1 1 0 01-1 1H2a1 1 0 110-2h20a1 1 0 011 1zM4 9a1 1 0 000 2h16a1 1 0 100-2H4zM7 14a1 1 0 100 2h10a1 1 0 100-2H7z" fill="currentColor" opacity=".4"/><path d="M12 16a1 1 0 00-1 1v4.586l-1.293-1.293a1 1 0 00-1.414 1.414l3 3a1 1 0 001.414 0l3-3a1 1 0 00-1.414-1.414L13 21.586V17a1 1 0 00-1-1z" fill="currentColor"/></svg>
                      Refresh
                    </button>
                    <button style={{ background:"none", border:"none", cursor:"pointer", fontSize:20, color:"#888", lineHeight:1 }}>⋮</button>
                  </div>
                </div>
                {YOU_MAY_LIKE.map((item, i) => (
                  <div key={i} style={{ display:"flex", alignItems:"flex-start", gap:14, padding:"11px 18px" }}>
                    <div style={{ width:8, height:8, borderRadius:4, background: item.hot ? "#EC4899" : "#ccc", marginTop:6, flexShrink:0 }} />
                    <div style={{ flex:1 }}>
                      <div style={{ fontSize:15, fontWeight: item.hot ? 600 : 400, color: item.hot ? "#EC4899" : "#111" }}>{item.text}</div>
                      {item.sub && <div style={{ fontSize:12, color:"#888", marginTop:2 }}>{item.sub}</div>}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )
      })()}
    </div>
  )
}

// ─── App Shell ───────────────────────────────────────────────────────────────

export default function App() {
  const [screen, setScreen] = useState<Screen>("splash")

  // ── Theme: init from localStorage → prefers-color-scheme → light default ──
  const [theme, setTheme] = useState<ThemeMode>(() => {
    try {
      const s = localStorage.getItem("xani-theme") as ThemeMode | null
      if (s === "light" || s === "dark") return s
    } catch {}
    if (typeof window !== "undefined" && window.matchMedia("(prefers-color-scheme: dark)").matches) return "dark"
    return "light"
  })

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    try { localStorage.setItem("xani-theme", theme) } catch {}
  }, [theme])

  useEffect(() => {
    const mq = window.matchMedia("(prefers-color-scheme: dark)")
    const handler = (e: MediaQueryListEvent) => {
      try { if (!localStorage.getItem("xani-theme")) setTheme(e.matches ? "dark" : "light") } catch {}
    }
    mq.addEventListener("change", handler)
    return () => mq.removeEventListener("change", handler)
  }, [])

  const toggleTheme = () => setTheme(t => t === "dark" ? "light" : "dark")
  const isDark = theme === "dark"

  const phoneBg = isDark ? "#07060F" : "#F8F6FF"
  const outerBg = isDark ? "#02010A" : "#DDD7FF"
  const ringColor = isDark ? "rgba(167,139,250,0.15)" : "rgba(109,40,217,0.14)"
  const shadowColor = isDark ? "rgba(0,0,0,0.85)" : "rgba(109,40,217,0.22)"
  const statusColor = isDark ? "rgba(237,233,255,0.55)" : "rgba(24,8,67,0.45)"
  const statusIconFill = isDark ? "#EDE9FF" : "#180843"

  return (
    <ThemeContext.Provider value={{ theme, toggleTheme }}>
      <div style={{ width: "100vw", height: "100vh", display: "flex", alignItems: "center", justifyContent: "center", background: outerBg, transition: "background 0.35s" }}>
        {/* Mobile viewport */}
        <div
          style={{
            position: "relative",
            overflow: "hidden",
            width: "min(390px, 100vw)",
            height: "min(844px, 100vh)",
            background: phoneBg,
            borderRadius: "clamp(0px, calc((100vw - 390px) * 99), 40px)",
            boxShadow: `0 0 0 1px ${ringColor}, 0 40px 100px ${shadowColor}`,
            transition: "background 0.35s, box-shadow 0.35s",
          }}
        >
          {screen === "splash" && <SplashScreen onDone={() => setScreen("onboarding")} />}
          {screen === "onboarding" && <OnboardingScreen onDone={() => setScreen("auth-choice")} />}
          {screen === "auth-choice" && <AuthChoiceScreen onSignup={() => setScreen("signup")} onLogin={() => setScreen("login")} />}
          {screen === "signup" && <SignupScreen onBack={() => setScreen("auth-choice")} onVerify={() => setScreen("verify-otp")} />}
          {screen === "login" && <LoginScreen onBack={() => setScreen("auth-choice")} onSuccess={() => setScreen("verify-otp")} />}
          {screen === "verify-otp" && <OtpScreen onDone={() => setScreen("home")} />}
          {screen === "home" && <HomeScreen />}

          {/* Status bar */}
          {screen !== "splash" && (
            <div style={{ position: "absolute", top: 0, left: 0, right: 0, height: 44, display: "flex", alignItems: "center", justifyContent: "space-between", padding: "0 24px", pointerEvents: "none", zIndex: 100 }}>
              <span style={{ fontSize: 12, fontWeight: 700, color: statusColor }}>9:41</span>
              <div style={{ display: "flex", alignItems: "center", gap: 5, opacity: 0.75 }}>
                <svg width="17" height="11" viewBox="0 0 17 11" fill="none">
                  <rect x="0" y="5" width="3" height="6" rx="1" fill={statusIconFill} />
                  <rect x="5" y="3" width="3" height="8" rx="1" fill={statusIconFill} />
                  <rect x="10" y="1" width="3" height="10" rx="1" fill={statusIconFill} />
                  <rect x="15" y="0" width="2" height="11" rx="1" fill={statusIconFill} opacity="0.3" />
                </svg>
                <svg width="16" height="12" viewBox="0 0 16 12" fill="none">
                  <path d="M8 3.5C9.8 3.5 11.4 4.2 12.5 5.3L14 3.9C12.5 2.4 10.4 1.5 8 1.5C5.6 1.5 3.5 2.4 2 3.9L3.5 5.3C4.6 4.2 6.2 3.5 8 3.5Z" fill={statusIconFill} />
                  <path d="M8 6.5C9 6.5 9.9 6.9 10.5 7.5L12 6.1C11 5.2 9.6 4.5 8 4.5C6.4 4.5 5 5.2 4 6.1L5.5 7.5C6.1 6.9 7 6.5 8 6.5Z" fill={statusIconFill} />
                  <circle cx="8" cy="10" r="1.5" fill={statusIconFill} />
                </svg>
                <svg width="26" height="13" viewBox="0 0 26 13" fill="none">
                  <rect x="0.5" y="0.5" width="22" height="12" rx="3.5" stroke={statusIconFill} strokeOpacity="0.3" />
                  <rect x="2" y="2" width="17" height="9" rx="2" fill={statusIconFill} />
                  <path d="M24 4.5v4a2 2 0 000-4z" fill={statusIconFill} opacity="0.4" />
                </svg>
              </div>
            </div>
          )}
        </div>
      </div>
    </ThemeContext.Provider>
  )
}
