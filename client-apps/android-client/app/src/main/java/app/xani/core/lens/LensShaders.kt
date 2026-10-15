package app.xani.core.lens

/**
 * GLSL ES 3.00 sources. Texture coordinates are bottom-left origin; every
 * pass that samples the camera frame goes through `uTexMatrix`, which carries
 * the SurfaceTexture transform plus our crop / rotate / mirror.
 */
internal object LensShaders {
    const val VERT = """#version 300 es
in vec2 aPos;
in vec2 aTex;
uniform mat4 uTexMatrix;
out vec2 vTex;
void main() {
    gl_Position = vec4(aPos, 0.0, 1.0);
    vTex = (uTexMatrix * vec4(aTex, 0.0, 1.0)).xy;
}
"""

    const val FRAG_OES = """#version 300 es
#extension GL_OES_EGL_image_external_essl3 : require
precision mediump float;
uniform samplerExternalOES uTex;
in vec2 vTex;
out vec4 o;
void main() { o = texture(uTex, vTex); }
"""

    const val FRAG_2D = """#version 300 es
precision mediump float;
uniform sampler2D uTex;
in vec2 vTex;
out vec4 o;
void main() { o = texture(uTex, vTex); }
"""

    /** 7×7 bilateral on the half-resolution frame: the skin "smooth" layer. */
    const val FRAG_BILATERAL = """#version 300 es
precision highp float;
uniform sampler2D uTex;
uniform vec2 uTexel;
uniform float uRange;
in vec2 vTex;
out vec4 o;
const vec3 LUMA = vec3(0.299, 0.587, 0.114);
void main() {
    vec3 c = texture(uTex, vTex).rgb;
    float lc = dot(c, LUMA);
    vec3 sum = vec3(0.0);
    float wsum = 0.0;
    float inv2r = 1.0 / (2.0 * uRange * uRange);
    for (int y = -3; y <= 3; y++) {
        for (int x = -3; x <= 3; x++) {
            vec2 off = vec2(float(x), float(y)) * uTexel * 1.5;
            vec3 s = texture(uTex, vTex + off).rgb;
            float d = dot(s, LUMA) - lc;
            float w = exp(-float(x * x + y * y) / 18.0) * exp(-(d * d) * inv2r);
            sum += s * w;
            wsum += w;
        }
    }
    o = vec4(sum / max(wsum, 1e-4), 1.0);
}
"""

    /**
     * 9-tap gaussian, one direction per pass (`uDir` = texel × axis). Blurs
     * all four channels: the background path stores colour premultiplied by
     * the background weight in rgb and the weight itself in alpha, so the
     * composite can renormalise and get a blur with no person bleed.
     */
    const val FRAG_BLUR = """#version 300 es
precision mediump float;
uniform sampler2D uTex;
uniform vec2 uDir;
in vec2 vTex;
out vec4 o;
void main() {
    vec4 c = texture(uTex, vTex) * 0.2270270270;
    c += texture(uTex, vTex + uDir * 1.3846153846) * 0.3162162162;
    c += texture(uTex, vTex - uDir * 1.3846153846) * 0.3162162162;
    c += texture(uTex, vTex + uDir * 3.2307692308) * 0.0702702703;
    c += texture(uTex, vTex - uDir * 3.2307692308) * 0.0702702703;
    o = c;
}
"""

    /**
     * Prepares the frame for the portrait blur: person knocked out, colour
     * premultiplied by the background weight (weight kept in alpha). Blurring
     * this instead of the raw frame is what removes the colour halo the
     * person would otherwise smear around their own silhouette.
     */
    const val FRAG_BGPREP = """#version 300 es
precision mediump float;
uniform sampler2D uTex;
uniform sampler2D uSeg;
in vec2 vTex;
out vec4 o;
void main() {
    float person = smoothstep(0.30, 0.62, texture(uSeg, vTex).r);
    float w = 1.0 - person;
    o = vec4(texture(uTex, vTex).rgb * w, w);
}
"""

    /** Temporal blend of the segmentation mask: prev × (1-k) + new × k. */
    const val FRAG_MIX = """#version 300 es
precision mediump float;
uniform sampler2D uPrev;
uniform sampler2D uNext;
uniform float uMix;
uniform int uFlipNext;
in vec2 vTex;
out vec4 o;
void main() {
    vec2 n = uFlipNext == 1 ? vec2(vTex.x, 1.0 - vTex.y) : vTex;
    float a = texture(uPrev, vTex).r;
    float b = texture(uNext, n).r;
    o = vec4(vec3(mix(a, b, uMix)), 1.0);
}
"""

    /**
     * Same-frame skin probability at quarter res. Uses a personal Cb/Cr
     * reference when available so arms/neck/chest match the face without
     * brightening walls or clothes. Falls back to a wide YCbCr gate.
     * Output alpha carries data, so this target must be drawn with blending off.
     */
    const val FRAG_SKIN = """#version 300 es
precision mediump float;
uniform sampler2D uTex;
uniform vec2 uSkinRef;
uniform float uSkinTol;
uniform float uHasRef;
in vec2 vTex;
out vec4 o;
const vec3 LUMA = vec3(0.299, 0.587, 0.114);
void main() {
    vec3 c = texture(uTex, vTex).rgb;
    float y = dot(c, LUMA);
    float cb = 0.564 * (c.b - y) + 0.5;
    float cr = 0.713 * (c.r - y) + 0.5;
    float m;
    if (uHasRef > 0.5) {
        float dcb = (cb - uSkinRef.x) / max(uSkinTol, 1e-3);
        float dcr = (cr - uSkinRef.y) / max(uSkinTol * 1.05, 1e-3);
        float d = dcb * dcb + dcr * dcr;
        // Soft falloff: shadowed under/over-eye skin drifts in chroma and
        // must still count partially, or it stays dark next to whitened cheeks.
        m = exp(-d * 0.95);
        // Low luma floor so shadowed skin is included; deep black (pupils,
        // beard) still falls out gradually.
        m *= smoothstep(0.05, 0.16, y) * (1.0 - smoothstep(0.93, 0.99, y));
    } else {
        m = smoothstep(0.27, 0.36, cb) * (1.0 - smoothstep(0.52, 0.60, cb))
          * smoothstep(0.49, 0.54, cr) * (1.0 - smoothstep(0.69, 0.77, cr));
        m = clamp(m * 1.55, 0.0, 1.0);
        m *= smoothstep(0.10, 0.20, y) * (1.0 - smoothstep(0.92, 0.99, y));
    }
    m = clamp(m, 0.0, 1.0);
    // r = mask; gba = luma / chroma weighted by mask. Blurred wide, gba / r
    // is the local skin tone around each pixel (used to even out eye areas).
    o = vec4(m, m * y, m * cb, m * cr);
}
"""

    /** Face-anchored art, premultiplied alpha. */
    const val VERT_STICKER = """#version 300 es
in vec2 aPos;
in vec2 aTex;
out vec2 vTex;
void main() {
    gl_Position = vec4(aPos, 0.0, 1.0);
    vTex = aTex;
}
"""

    const val FRAG_STICKER = """#version 300 es
precision mediump float;
uniform sampler2D uTex;
uniform float uAlpha;
in vec2 vTex;
out vec4 o;
void main() { o = texture(uTex, vTex) * uAlpha; }
"""

    /**
     * The main pass: reshape → skin → background → colour grade, in one
     * fragment program so the frame is read once at full resolution.
     *
     * Tone / smooth use the same-frame uSkinMask (full visible skin: face,
     * neck, arms, chest). Face landmarks only drive warp + eye brightening,
     * so motion cannot leave an un-beautified edge on the body.
     */
    const val FRAG_BEAUTY = """#version 300 es
precision highp float;
in vec2 vTex;
out vec4 o;

uniform sampler2D uSrc;
uniform sampler2D uSmooth;
uniform sampler2D uSeg;
uniform sampler2D uBg;
uniform sampler2D uSkinMask;
uniform sampler2D uTone;
uniform vec2 uSize;

uniform float uSmoothAmt;
uniform float uWhiten;
uniform float uSharpen;
uniform float uEyes;
uniform float uSlim;
uniform float uGlow;
uniform float uBrightness;
uniform float uLightening;
uniform float uRedness;
uniform float uPinkness;
uniform float uFaceContrast;
uniform float uBodyFade;
uniform float uEven;
uniform float uLips;

uniform int uFaceCount;
uniform vec4 uFace[3];
uniform vec2 uEyeL[3];
uniform vec2 uEyeR[3];
uniform vec2 uChin[3];
uniform vec2 uMouth[3];

uniform int uBgMode;
uniform vec3 uBgTop;
uniform vec3 uBgBottom;
uniform vec4 uBgRect;
uniform float uBgEdge;

uniform float uExposure;
uniform float uContrast;
uniform float uSaturation;
uniform float uTemp;
uniform float uTint;
uniform float uFade;
uniform float uVignette;
uniform float uHue;
uniform float uSplit;
uniform float uMono;
uniform float uGrain;
uniform float uTime;
uniform vec3 uShadow;
uniform vec3 uHigh;

const vec3 LUMA = vec3(0.299, 0.587, 0.114);

vec2 asp() { return vec2(uSize.x / uSize.y, 1.0); }

vec2 bulge(vec2 p, vec2 c, float radius, float k) {
    vec2 a = asp();
    vec2 d = (p - c) * a;
    float r = length(d) / max(radius, 1e-4);
    if (r >= 1.0) return p;
    float f = 1.0 - k * (1.0 - r) * (1.0 - r);
    return c + d * f / a;
}

vec2 push(vec2 p, vec2 from, vec2 toward, float radius, float k) {
    vec2 a = asp();
    vec2 d = (p - from) * a;
    float w = exp(-dot(d, d) / max(radius * radius, 1e-5));
    return p + (from - toward) * w * k;
}

vec2 warp(vec2 uv) {
    vec2 p = uv;
    for (int i = 0; i < 3; i++) {
        if (i >= uFaceCount) break;
        vec2 el = uEyeL[i];
        vec2 er = uEyeR[i];
        float ie = distance(el * asp(), er * asp());
        if (uEyes > 0.0) {
            p = bulge(p, el, ie * 0.46, uEyes);
            p = bulge(p, er, ie * 0.46, uEyes);
        }
        if (uSlim > 0.0) {
            vec2 c = uFace[i].xy;
            vec2 chin = uChin[i];
            vec2 across = (el - er) * 0.62;
            vec2 lift = (c - chin) * 0.38;
            vec2 jawL = chin + across + lift;
            vec2 jawR = chin - across + lift;
            p = push(p, jawL, c, ie * 0.95, uSlim * 0.55);
            p = push(p, jawR, c, ie * 0.95, uSlim * 0.55);
        }
    }
    return p;
}

float hash(vec2 p) {
    return fract(sin(dot(p, vec2(12.9898, 78.233))) * 43758.5453);
}

// Raise luma by dy without blowing up colour in dark pixels: half additive
// grey, half hue-preserving scale with a floored denominator. A pure
// col * (y2 / y) ratio multiplies shadows several times and posterizes them.
vec3 liftLuma(vec3 c, float dy) {
    float y = dot(c, LUMA);
    return c + dy * (0.45 + 0.55 * c / max(y, 0.20));
}

vec3 ycbcrToRgb(float y, vec2 cbcr) {
    float cb = cbcr.x - 0.5;
    float cr = cbcr.y - 0.5;
    return vec3(y + 1.402 * cr, y - 0.344136 * cb - 0.714136 * cr, y + 1.772 * cb);
}

// Joint-bilateral upsample of the low-res person mask, guided by the full-res
// image: each mask tap only counts where the image luma matches the centre
// pixel, so the mask edge snaps to the real hair/shoulder edge instead of
// being a blurry 256-px stair step scaled up.
float segGuided(vec2 uv, vec3 ref) {
    vec2 texel = 1.0 / vec2(textureSize(uSeg, 0));
    float lr = dot(ref, LUMA);
    float sum = 0.0;
    float wsum = 0.0;
    for (int y = -1; y <= 1; y++) {
        for (int x = -1; x <= 1; x++) {
            vec2 off = vec2(float(x), float(y)) * texel;
            float s = texture(uSeg, uv + off).r;
            float l = dot(texture(uSrc, uv + off).rgb, LUMA);
            float w = exp(-float(x * x + y * y) * 0.4 - abs(l - lr) * 12.0);
            sum += s * w;
            wsum += w;
        }
    }
    return sum / max(wsum, 1e-4);
}

vec3 hueRotate(vec3 c, float h) {
    float a = h * 6.2831853;
    float cs = cos(a), sn = sin(a);
    mat3 toYIQ = mat3(0.299, 0.596, 0.211, 0.587, -0.274, -0.523, 0.114, -0.322, 0.312);
    mat3 toRGB = mat3(1.0, 1.0, 1.0, 0.956, -0.272, -1.106, 0.621, -0.647, 1.703);
    vec3 yiq = toYIQ * c;
    yiq.yz = mat2(cs, -sn, sn, cs) * yiq.yz;
    return toRGB * yiq;
}

void main() {
    vec2 uv = warp(vTex);
    vec3 src = texture(uSrc, uv).rgb;
    vec3 col = src;

    bool beautyOn = uSmoothAmt > 0.0 || uSharpen > 0.0 || uWhiten > 0.0 || uGlow > 0.0
                 || uBrightness > 0.0 || uLightening > 0.0 || uRedness > 0.0
                 || uPinkness > 0.0 || uFaceContrast > 0.0 || uLips > 0.0;
    if (beautyOn) {
        // Widen the bilateral's reach with four diagonal taps of the half-res
        // smooth layer: blotches larger than the 7×7 kernel used to survive
        // every slider position, which read as "the filter is weak". Four
        // half-res fetches, only while beauty is on.
        vec2 st = 1.5 / vec2(textureSize(uSmooth, 0));
        vec3 sm = texture(uSmooth, uv).rgb * 0.4
                + (texture(uSmooth, uv + vec2( st.x,  st.y)).rgb
                 + texture(uSmooth, uv + vec2(-st.x,  st.y)).rgb
                 + texture(uSmooth, uv + vec2( st.x, -st.y)).rgb
                 + texture(uSmooth, uv + vec2(-st.x, -st.y)).rgb) * 0.15;
        // Whole-body skin from the same-frame mask only. No landmark zones in
        // tone: anything driven by async ML trails motion and leaves patches.
        // The mask is low-res and blurred, so every adjustment below varies
        // smoothly across the face: no per-pixel on/off edges to posterize.
        float skin = texture(uSkinMask, uv).r * clamp(uBodyFade, 0.0, 1.0);
        vec3 hp = src - sm;
        // Stronger smooth curve (up to ~1.55 mix) while restoring fine high-pass
        // so 100% Face Smooth is clear, not wax.
        float smAmt = min(1.0, uSmoothAmt * 1.55);
        col = mix(src, sm, smAmt * skin);
        col += hp * ((0.30 - 0.14 * uSmoothAmt) * skin);
        // Clarity: restores fine texture on skin only, so walls and clothes
        // never get sharpened.
        col += hp * (uSharpen * 0.60 * skin);
        // Brightness: luminous midtone lift.
        float yB = dot(col, LUMA);
        float brightLift = uBrightness * 0.26 * smoothstep(0.10, 0.50, yB) * (1.0 - smoothstep(0.70, 0.96, yB));
        col = liftLuma(col, brightLift * skin);
        // Lightening: fairer, even complexion. Peaks in the lower midtones so
        // shadowed skin (under/over eye) is lifted more than cheeks, but it
        // tapers to zero in deep shadow so eyes, brows and beard keep depth.
        float yL = dot(col, LUMA);
        float lightLift = uLightening * 0.28 * smoothstep(0.12, 0.38, yL) * (1.0 - smoothstep(0.60, 0.92, yL));
        col = liftLuma(col, lightLift * skin);
        // Evenness: skin darker than the skin around it (under-eye circles,
        // upper lid, under-brow shadow) is lifted toward that local tone and
        // its brown/purple cast pulled toward local skin colour. Same-frame,
        // no landmarks, so it cannot trail motion. Local shading that matches
        // its neighbours (jaw, nose, neck) is left alone.
        vec4 tone = texture(uTone, uv);
        if (uEven > 0.0 && tone.r > 0.04) {
            float localY = tone.g / tone.r;
            vec2 localC = tone.ba / tone.r;
            // Raw (pre-lift) smoothed luma vs raw local skin luma.
            float ys = dot(sm, LUMA);
            float rel = ys / max(localY, 1e-3);
            // Wide, smooth gate: pupils, lashes, brows, beard (rel below ~0.4)
            // untouched; lid / under-brow / under-eye (rel 0.55..0.95) full.
            float gate = smoothstep(0.38, 0.72, rel);
            // Lids and under-brow skin is often weak in the per-pixel mask
            // (shadow shifts its colour); the blurred map says it sits inside
            // skin, so it counts here too.
            float area = max(skin, smoothstep(0.30, 0.65, tone.r) * clamp(uBodyFade, 0.0, 1.0));
            float dy = clamp(localY - ys, 0.0, 0.50) * uEven * area * gate;
            col = liftLuma(col, dy);
            float k = clamp(dy * 4.0, 0.0, 0.6);
            col = mix(col, ycbcrToRgb(dot(col, LUMA), localC), k);
        }
        // Legacy whiten (Create presets) — milder than lightening.
        float y0 = dot(col, LUMA);
        float lift = uWhiten * 0.18 * smoothstep(0.12, 0.48, y0) * (1.0 - smoothstep(0.70, 0.96, y0));
        col = liftLuma(col, lift * skin);
        // Redness: pull Cr toward neutral on skin (not green push / full desat).
        float yR = dot(col, LUMA);
        float cr = 0.713 * (col.r - yR) + 0.5;
        float redW = uRedness * skin * smoothstep(0.54, 0.62, cr);
        col = mix(col, vec3(yR) * 0.15 + col * 0.85 * vec3(0.92, 1.0, 1.02), redW * 0.45);
        // Pinkness: tiny warm blush; auto-throttled if still very red.
        float yP = dot(col, LUMA);
        float crP = 0.713 * (col.r - yP) + 0.5;
        float pinkW = uPinkness * skin * smoothstep(0.18, 0.55, yP)
                    * (1.0 - smoothstep(0.78, 0.98, yP)) * (1.0 - smoothstep(0.62, 0.72, crP));
        col += vec3(0.045, 0.018, 0.022) * pinkW;
        float lum = dot(col, LUMA);
        col += skin * uGlow * 0.14 * smoothstep(0.45, 0.88, lum) * (1.0 - smoothstep(0.88, 1.0, lum))
             * vec3(1.0, 0.94, 0.88);
        // Skin contrast: gentle S-curve, capped so 100% never crushes shadows.
        if (uFaceContrast > 0.0) {
            vec3 x = clamp(col, 0.0, 1.0);
            col = mix(col, x * x * (3.0 - 2.0 * x), min(uFaceContrast * 0.45, 0.40) * skin);
        }
        // Lip Pink: lips are found by colour in this frame (clearly redder
        // than the surrounding skin), inside a loose mouth area that only
        // rules out cheeks and clothes. The colour test sets the real edge,
        // so tracking delay cannot shift the tint. Nothing else is touched.
        if (uLips > 0.0 && tone.r > 0.04) {
            float mouthArea = 0.0;
            for (int i = 0; i < 3; i++) {
                if (i >= uFaceCount) break;
                float ie = distance(uEyeL[i] * asp(), uEyeR[i] * asp());
                vec2 c = uMouth[i] + vec2(0.0, ie * 0.10);
                vec2 d = (uv - c) * asp() / max(vec2(ie * 0.95, ie * 0.60), vec2(1e-4));
                mouthArea = max(mouthArea, 1.0 - smoothstep(0.75, 1.25, length(d)));
            }
            float yS = dot(src, LUMA);
            float crS = 0.713 * (src.r - yS) + 0.5;
            float localCr = tone.a / tone.r;
            float localY = tone.g / tone.r;
            // Redder than skin; not the dark mouth interior / beard; not teeth.
            float lipColor = smoothstep(0.010, 0.040, crS - localCr)
                           * smoothstep(0.35, 0.60, yS / max(localY, 1e-3));
            float lipW = lipColor * mouthArea * uLips;
            if (lipW > 0.0) {
                float yL = dot(col, LUMA);
                vec3 pink = ycbcrToRgb(clamp(yL + 0.03, 0.0, 1.0), vec2(0.515, 0.630));
                col = mix(col, pink, clamp(lipW * 0.65, 0.0, 0.65));
            }
        }
        col = clamp(col, 0.0, 1.0);
    }

    if (uBgMode > 0) {
        // Threshold centred below 0.5: a borderline pixel stays with the
        // person, so the replacement sits behind the body, never on it.
        float a = segGuided(uv, src);
        a = smoothstep(0.42 - uBgEdge, 0.42 + uBgEdge, a);
        vec3 bg;
        if (uBgMode == 1) {
            vec4 bb = texture(uBg, uv);
            bg = bb.rgb / max(bb.a, 0.04);
        } else if (uBgMode == 2) {
            bg = mix(uBgBottom, uBgTop, uv.y);
            bg += (hash(uv * uSize) - 0.5) / 160.0;
        } else {
            vec2 b = uv * uBgRect.xy + uBgRect.zw;
            bg = texture(uBg, vec2(b.x, 1.0 - b.y)).rgb;
        }
        if (uBgMode != 1) {
            // Soft contact shadow cast down-left of the person grounds the
            // cutout in the replaced scene instead of floating on a print.
            float sh = texture(uSeg, uv + vec2(0.030, 0.070)).r;
            bg *= 1.0 - 0.22 * sh;
        }
        col = mix(bg, col, a);
    }

    // ── grade ───────────────────────────────────────────────────────────────
    // Exposure first, with headroom kept above 1.0 so a bright window is
    // rolled off at the end instead of flat-clipping to white here.
    col = max(col, vec3(0.0)) * exp2(uExposure * 1.6);

    // White balance as a channel gain, not an offset: an offset tints the
    // blacks and milks the shadows, a gain leaves neutrals neutral.
    col *= vec3(1.0 + uTemp * 0.16 + uTint * 0.05,
                1.0 - uTint * 0.09,
                1.0 - uTemp * 0.16 + uTint * 0.05);

    // Contrast on an S-curve. A straight (x-0.5)*k slams highlights into
    // white and crushes shadows; the cubic keeps the shoulder and the toe,
    // which is most of the difference between "filter" and "grade".
    if (uContrast > 0.0) {
        vec3 x = clamp(col, 0.0, 1.0);
        col = mix(col, x * x * (3.0 - 2.0 * x), min(uContrast * 1.6, 1.0));
    } else if (uContrast < 0.0) {
        col = mix(col, col * 0.62 + 0.19, min(-uContrast * 1.6, 1.0));
    }

    if (uHue != 0.0) col = hueRotate(col, uHue);

    // Vibrance, not saturation: pixels that are already vivid get pushed
    // less, so colour comes up without turning lips and sky into neon.
    if (uSaturation != 0.0) {
        float mx = max(max(col.r, col.g), col.b);
        float mn = min(min(col.r, col.g), col.b);
        float chroma = clamp(mx - mn, 0.0, 1.0);
        float amt = uSaturation * (uSaturation > 0.0 ? 1.0 - chroma * 0.55 : 1.0);
        col = mix(vec3(dot(col, LUMA)), col, 1.0 + amt);
    }

    col = mix(col, vec3(dot(col, LUMA)), uMono);

    // Split toning weighted to the ends of the range: squaring the weights
    // keeps the tone out of the midtones, which is where skin lives.
    if (uSplit > 0.0) {
        float l = clamp(dot(col, LUMA), 0.0, 1.0);
        float lo = (1.0 - l) * (1.0 - l);
        float hi = l * l;
        col += uSplit * (uShadow - 0.5) * 0.95 * lo;
        col += uSplit * (uHigh - 0.5) * 0.95 * hi;
    }

    // Matte film: lift the toe and pull the shoulder in together.
    if (uFade > 0.0) col = mix(col, col * 0.80 + 0.105, uFade);

    if (uVignette > 0.0) {
        vec2 d = (uv - 0.5) * vec2(max(uSize.x / uSize.y, 1.0), max(uSize.y / uSize.x, 1.0));
        float v = length(d) * 1.41421356;
        col *= 1.0 - uVignette * smoothstep(0.30, 1.05, v) * 0.8;
    }

    // Grain lives in the midtones on film; spraying it into blacks reads as
    // sensor noise, which is the opposite of the intended look.
    if (uGrain > 0.0) {
        float lg = clamp(dot(col, LUMA), 0.0, 1.0);
        float shape = 1.0 - abs(lg * 2.0 - 1.0);
        col += (hash(uv * uSize + uTime) - 0.5) * uGrain * 0.16 * shape;
    }

    // Highlight rolloff: whatever exposure and grading pushed above 1.0 is
    // compressed back in, so bright skin keeps its shading.
    col = max(col, vec3(0.0));
    col = col / (1.0 + max(vec3(0.0), col - 1.0));
    o = vec4(clamp(col, 0.0, 1.0), 1.0);
}
"""
}
