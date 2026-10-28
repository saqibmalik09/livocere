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
     * Low-light denoiser ("3DNR" — two SPATIAL dimensions, one TIME
     * dimension, same term OEM night modes use):
     *
     *  1. Spatial: a 4-neighbour edge-aware average of THIS frame alone,
     *     weighted down near a real brightness edge (same bilateral idea as
     *     the existing beauty smooth pass) so detail is not smeared. This is
     *     the piece a purely-temporal filter is missing — grain between
     *     NEIGHBOURING pixels in a single still frame cannot be removed by
     *     comparing a pixel only to its own past.
     *  2. Temporal: the spatially-cleaned frame is then blended against the
     *     PREVIOUS OUTPUT of this same pass. Sensor noise flickers frame to
     *     frame while the real image does not, so the delta tells noise from
     *     real motion — pre-cleaning step 1 also makes that delta itself
     *     less noisy, so the motion/noise call is more accurate. `uTemporalMin`
     *     floors the current-frame weight so the output is never fully frozen.
     *
     * Anti-ghost clamp (TAA-style): before the temporal blend, the history
     * pixel is clamped into the min/max range of the current frame's own
     * 5-sample neighbourhood (± GHOST_BAND of noise margin). The per-pixel
     * luma delta alone cannot tell a moving face from grain when the face
     * and whatever is behind it have similar brightness — deltas sit below
     * `uMotionLo`, the blend keeps reusing history, and the old pose stays
     * printed on screen for the length of the IIR tail ("face shadow trails
     * every move in a dim room"). Chroma was worse: the motion test never
     * looked at colour at all, so skin sliding across an equal-luma wall
     * ghosted fully in colour. Clamping makes a ghost structurally
     * impossible — history may only contribute values that could plausibly
     * be THIS frame's content — while flat noisy areas still average exactly
     * as before, because at rest the converged history mean always sits
     * inside the neighbourhood's noise spread. Costs no extra texture
     * fetches: all five current-frame samples are already read for stage 1.
     *
     * Colour (chroma) gets a flat (non-edge-aware) version of the same
     * two-stage treatment — colour noise has no edges worth protecting, and
     * the eye is far less sensitive to soft colour than to soft luma detail.
     */
    const val FRAG_DENOISE = """#version 300 es
precision highp float;
uniform sampler2D uCur;
uniform sampler2D uHist;
uniform vec2 uTexel;
uniform float uSpatial;
uniform float uSpatialEdge;
uniform float uTemporalMin;
uniform float uMotionLo;
uniform float uMotionHi;
uniform float uChroma;
in vec2 vTex;
out vec4 o;
const vec3 LUMA = vec3(0.299, 0.587, 0.114);
// Noise margin added around the neighbourhood min/max before clamping the
// history pixel. Wide enough that at rest the converged history mean never
// gets clipped by one unlucky sample set (which would re-admit grain), small
// enough that a real structure from a previous pose is always expelled.
const float GHOST_BAND = 0.02;
vec2 cbcrOf(vec3 c, float y) {
    return vec2(0.564 * (c.b - y) + 0.5, 0.713 * (c.r - y) + 0.5);
}
vec3 ycbcrToRgb(float y, vec2 cbcr) {
    float cb = cbcr.x - 0.5;
    float cr = cbcr.y - 0.5;
    return vec3(y + 1.402 * cr, y - 0.344136 * cb - 0.714136 * cr, y + 1.772 * cb);
}
void main() {
    vec3 cur = texture(uCur, vTex).rgb;
    vec3 hist = texture(uHist, vTex).rgb;
    float yCurRaw = dot(cur, LUMA);
    float yHist = dot(hist, LUMA);

    vec3 n0 = texture(uCur, vTex + vec2(uTexel.x, 0.0)).rgb;
    vec3 n1 = texture(uCur, vTex - vec2(uTexel.x, 0.0)).rgb;
    vec3 n2 = texture(uCur, vTex + vec2(0.0, uTexel.y)).rgb;
    vec3 n3 = texture(uCur, vTex - vec2(0.0, uTexel.y)).rgb;
    float yN0 = dot(n0, LUMA);
    float yN1 = dot(n1, LUMA);
    float yN2 = dot(n2, LUMA);
    float yN3 = dot(n3, LUMA);

    // Stage 1 — spatial (within this one frame).
    float w0 = exp(-(yN0 - yCurRaw) * (yN0 - yCurRaw) * uSpatialEdge);
    float w1 = exp(-(yN1 - yCurRaw) * (yN1 - yCurRaw) * uSpatialEdge);
    float w2 = exp(-(yN2 - yCurRaw) * (yN2 - yCurRaw) * uSpatialEdge);
    float w3 = exp(-(yN3 - yCurRaw) * (yN3 - yCurRaw) * uSpatialEdge);
    float wSum = 1.0 + w0 + w1 + w2 + w3;
    float ySpatial = (yCurRaw + yN0 * w0 + yN1 * w1 + yN2 * w2 + yN3 * w3) / wSum;
    float yCur = mix(yCurRaw, ySpatial, uSpatial);

    // Anti-ghost clamp (see the pass doc): history may only contribute values
    // that could plausibly be this frame's content at this spot. Anything a
    // previous pose left behind sits outside the current neighbourhood range
    // and is clipped away here, whatever the motion metric below decides.
    float yLo = min(yCurRaw, min(min(yN0, yN1), min(yN2, yN3))) - GHOST_BAND;
    float yHi = max(yCurRaw, max(max(yN0, yN1), max(yN2, yN3))) + GHOST_BAND;
    float yHistC = clamp(yHist, yLo, yHi);

    // Stage 2 — temporal (across frames), on the already spatially-cleaned
    // value, against the clamped history: once a ghost cannot survive the
    // clamp, a low k only ever deepens noise averaging, never trailing.
    float dl = abs(yCur - yHistC);
    float k = clamp((dl - uMotionLo) / max(uMotionHi - uMotionLo, 1e-4), 0.0, 1.0);
    k = max(k, uTemporalMin);
    float y = mix(yHistC, yCur, k);

    // Chroma: flat spatial average, same temporal treatment, same clamp —
    // the luma-only motion metric is fully blind to colour movement, so an
    // unclamped chroma history ghosted skin tones across equal-luma areas.
    vec2 c0 = cbcrOf(n0, yN0);
    vec2 c1 = cbcrOf(n1, yN1);
    vec2 c2 = cbcrOf(n2, yN2);
    vec2 c3 = cbcrOf(n3, yN3);
    vec2 cc = cbcrOf(cur, yCurRaw);
    vec2 cbcrCur = mix(cc, (c0 + c1 + c2 + c3) * 0.25, uChroma);
    vec2 cLo = min(cc, min(min(c0, c1), min(c2, c3))) - GHOST_BAND;
    vec2 cHi = max(cc, max(max(c0, c1), max(c2, c3))) + GHOST_BAND;
    vec2 cbcrHistC = clamp(cbcrOf(hist, yHist), cLo, cHi);
    vec2 cbcr = mix(cbcrHistC, cbcrCur, k);

    o = vec4(ycbcrToRgb(y, cbcr), 1.0);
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
     * 9-tap box mean along one axis (`uDir` = texel × axis × spacing), run
     * twice for a separable wide box. Feeds the glam pass: GPUPixel's beauty
     * uses a box mean (radius 4, spacing 4) rather than a gaussian, and the
     * variance gate below is tuned to that exact footprint.
     */
    const val FRAG_BOXMEAN = """#version 300 es
precision mediump float;
uniform sampler2D uTex;
uniform vec2 uDir;
in vec2 vTex;
out vec4 o;
void main() {
    vec3 sum = vec3(0.0);
    for (int i = -4; i <= 4; i++) {
        sum += texture(uTex, vTex + uDir * float(i)).rgb;
    }
    o = vec4(sum / 9.0, 1.0);
}
"""

    /**
     * "Glam" stage — a faithful port of GPUPixel's BeautyFaceUnitFilter
     * (github.com/pixpark/gpupixel, Apache-2.0): variance-guided skin
     * smoothing plus the multi-LUT whitening grade (gray tone curve → origin
     * LUT → skin LUT → whitening LUT). This is the strong fair-skin look of
     * the big live apps; colour-driven, no landmarks, so it can never trail a
     * moving face. Runs on the source frame before our own composite — at
     * uWhiten = uBlurAlpha = 0 the pass is skipped entirely upstream.
     * GPUPixel feeds variance in as a texture; here it is the same
     * per-pixel `((src − mean) × 7.07)²` computed inline, one pass saved.
     */
    const val FRAG_GLAM = """#version 300 es
precision highp float;
uniform sampler2D uSrc;
uniform sampler2D uMean;
uniform sampler2D uLutGray;
uniform sampler2D uLutOrigin;
uniform sampler2D uLutSkin;
uniform sampler2D uLutCustom;
uniform sampler2D uTone;
uniform sampler2D uSkinMask;
// Semantic (hair, body/face-skin) confidence from Google's free multiclass
// selfie segmenter — r = skin, g = hair, both 0..1. Only trusted while
// uHasSem > 0.5 (model present, loaded, and this device's tier runs it);
// otherwise the gates below fall back to the colour-only heuristics.
uniform sampler2D uSemMask;
uniform float uHasSem;
// How much the semantic mask can be trusted on THIS frame, 0..1. The mask is
// async ML and lands a few rounds behind the frame on screen — stale labels
// on a moving face whiten the background where the face was and cut
// brightness where it is now (a ghost "print", worst in low light where the
// analyzer cadence drops). The pipeline fades this to 0 with face motion
// since the shown round, so the same-frame fallback gates take over mid-move
// and the full semantic gates return the moment the mask catches up.
uniform float uSemTrust;
uniform vec2 uTexel;
uniform vec2 uSize;
uniform float uSharpen;
uniform float uBlurAlpha;
uniform float uWhiten;
uniform float uHasTone;
uniform float uGlamBody;
uniform int uFaceCount;
uniform vec2 uEyeL[3];
uniform vec2 uEyeR[3];
in vec2 vTex;
out vec4 o;
const float levelRangeInv = 1.02657;
const float levelBlack = 0.0258820;
const float alpha = 0.7;
const vec3 LUMA = vec3(0.299, 0.587, 0.114);

vec2 glamAsp() { return vec2(uSize.x / uSize.y, 1.0); }

// Loose under/above-eye ellipse (same footprint as the composite's eyeArea):
// used only to relax the darkness guard below, never to touch warp/position.
// Landmarks are in this same un-warped frame space (glam runs pre-warp), so
// vTex compares directly against uEyeL/uEyeR with no offset.
float glamEyeArea() {
    float area = 0.0;
    for (int i = 0; i < 3; i++) {
        if (i >= uFaceCount) break;
        float ie = distance(uEyeL[i] * glamAsp(), uEyeR[i] * glamAsp());
        // Much taller than wide (1.0 vertical): the under-brow shadow and lid
        // crease sit 0.4–0.7 inter-eye above the eye centre — at the old 0.80
        // they fell on the falloff and kept most of the strict darkness band,
        // reading as a black stripe between whitened forehead and cheek.
        // Extending down the cheek is harmless: the relax only affects pixels
        // DARKER than local tone, and normal cheek skin isn't.
        vec2 er2 = max(vec2(ie * 0.70, ie * 1.00), vec2(1e-4));
        vec2 dl = (vTex - uEyeL[i]) * glamAsp() / er2;
        vec2 dr = (vTex - uEyeR[i]) * glamAsp() / er2;
        // Falloff spans most of the ellipse (0.30–1.30): the old tighter ramp
        // was visible as a contour around the sockets at high whitening — a
        // "cut-out" ring where full grade met the relaxed zone.
        area = max(area, 1.0 - smoothstep(0.30, 1.30, min(length(dl), length(dr))));
    }
    return area;
}

vec3 lut4(sampler2D lut, vec3 texel) {
    float blueColor = texel.b * 15.0;
    vec2 quad1;
    quad1.y = floor(floor(blueColor) * 0.25);
    quad1.x = floor(blueColor) - (quad1.y * 4.0);
    vec2 quad2;
    quad2.y = floor(ceil(blueColor) * 0.25);
    quad2.x = ceil(blueColor) - (quad2.y * 4.0);
    vec2 texPos2 = texel.rg * 0.234375 + 0.0078125;
    vec2 texPos1 = quad1 * 0.25 + texPos2;
    texPos2 = quad2 * 0.25 + texPos2;
    return mix(texture(lut, texPos1).rgb, texture(lut, texPos2).rgb, fract(blueColor));
}

vec3 lut8(sampler2D lut, vec3 c) {
    float blueColor = c.b * 63.0;
    vec2 quad1;
    quad1.y = floor(floor(blueColor) / 8.0);
    quad1.x = floor(blueColor) - (quad1.y * 8.0);
    vec2 quad2;
    quad2.y = floor(ceil(blueColor) / 8.0);
    quad2.x = ceil(blueColor) - (quad2.y * 8.0);
    vec2 texPos1 = quad1 / 8.0 + 0.5 / 512.0 + ((1.0 / 8.0 - 1.0 / 512.0) * c.rg);
    vec2 texPos2 = quad2 / 8.0 + 0.5 / 512.0 + ((1.0 / 8.0 - 1.0 / 512.0) * c.rg);
    return mix(texture(lut, texPos1).rgb, texture(lut, texPos2).rgb, fract(blueColor));
}

void main() {
    vec4 iColor = texture(uSrc, vTex);
    vec3 meanColor = texture(uMean, vTex).rgb;
    vec3 diffC = (iColor.rgb - meanColor) * 7.07;
    vec3 varColor = min(diffC * diffC, vec3(1.0));
    vec3 color = iColor.rgb;

    if (uBlurAlpha > 0.0) {
        float theta = 0.1;
        float p = clamp((min(iColor.r, meanColor.r - 0.1) - 0.2) * 4.0, 0.0, 1.0);
        float meanVar = (varColor.r + varColor.g + varColor.b) / 3.0;
        float kMin = (1.0 - meanVar / (meanVar + theta)) * p * uBlurAlpha;
        kMin = clamp(kMin, 0.0, 1.0);
        vec3 resultColor = mix(iColor.rgb, meanColor, kMin);

        vec3 sum = 0.25 * iColor.rgb;
        sum += 0.125 * texture(uSrc, vTex + vec2(-uTexel.x, 0.0)).rgb;
        sum += 0.125 * texture(uSrc, vTex + vec2(uTexel.x, 0.0)).rgb;
        sum += 0.125 * texture(uSrc, vTex + vec2(0.0, -uTexel.y)).rgb;
        sum += 0.125 * texture(uSrc, vTex + vec2(0.0, uTexel.y)).rgb;
        sum += 0.0625 * texture(uSrc, vTex + uTexel).rgb;
        sum += 0.0625 * texture(uSrc, vTex - uTexel).rgb;
        sum += 0.0625 * texture(uSrc, vTex + vec2(-uTexel.x, uTexel.y)).rgb;
        sum += 0.0625 * texture(uSrc, vTex + vec2(uTexel.x, -uTexel.y)).rgb;

        vec3 hPass = iColor.rgb - sum;
        color = resultColor + uSharpen * hPass * 2.0;
    }

    if (uWhiten > 0.0) {
        // Whitening is skin-only. GPUPixel grades the whole frame, which
        // washed walls and trees toward white and fringed the beard line.
        // Two gates multiply: the per-pixel skin mask (personal chroma,
        // blurred) keeps the grade off the background and hair entirely,
        // and the tone-relative guard cuts it on anything clearly darker
        // than the skin around it — brows, beard, hairline — so the line
        // where the face ends is the real luma boundary, with soft falloff.
        float yIn = dot(color, LUMA);
        float guard;
        float skinW;
        // Hair confidence from the semantic model, 0 (none) without it —
        // multiplied into the final weight below, on top of whichever gate
        // sets guard/skinW. Real per-pixel hair labels are what plain colour
        // heuristics cannot derive: a thin wisp against a bright wall is
        // indistinguishable from skin by colour alone.
        float hairW = 0.0;
        vec4 tone = texture(uTone, vTex);
        // Darkness guard relative to the local (blurred) skin tone, shared by
        // every branch below — independent of where skinW/hairW come from.
        // uHasTone (not a bare tone.r check) gates the tone-relative formula:
        // when the tone map isn't built this frame, uTone is bound to a 1×1
        // white dummy, whose tone.r/.g would otherwise look "confident" and
        // silently swap in the wrong band. Inside the loose under/above-eye
        // ellipse the band drops: lids and under-eye are skin but read
        // darker than the cheeks the tone map averages over, so the plain
        // band blacked them out next to whitened cheeks. Brows sit far
        // enough below even the relaxed floor that they stay excluded — this
        // only widens who counts as "skin enough", it never disables the guard.
        float eyeArea = glamEyeArea();
        float loEdge = mix(0.44, 0.14, eyeArea);
        float hiEdge = mix(0.66, 0.34, eyeArea);
        guard = uHasTone > 0.5
            ? (tone.r > 0.05
                ? smoothstep(loEdge, hiEdge, yIn / max(tone.g / tone.r, 1e-3))
                : smoothstep(0.22, 0.42, yIn))
            : smoothstep(0.22, 0.42, yIn);
        // Same-frame fallback confidence first, always — it is computed from
        // the frame being drawn, so it can never trail a moving face. The
        // semantic labels below blend OVER it by uSemTrust, never replace it
        // outright: an async mask used as an absolute positional gate is
        // exactly what printed a whitened ghost behind the head in motion.
        // conf = skin confidence 0..1, bodyW = body-fade factor; kept apart
        // so the no-mask path (glam-only sliders, no face yet) is not killed
        // by a zero body fade.
        float conf;
        float bodyW;
        if (uHasTone > 0.5) {
            // Steeper curve than a plain ×1.25 scale: a confident mask value
            // (lit cheek) still reaches full weight, but a weak/ambiguous one
            // (thin hair wisp blended with a bright wall) is pushed toward 0
            // instead of scaled up into "whiten it a bit" territory.
            float maskRaw = texture(uSkinMask, vTex).r;
            conf = smoothstep(0.35, 0.80, maskRaw);
            bodyW = uGlamBody;
        } else {
            // No tone/mask yet (the 2–4 s until the face tracker lands, or
            // glam-only with no face). GPUPixel's red-channel estimate used
            // to grade the WHOLE face here, which is the held-still chalk
            // flash that then "ends" the moment the real gates arrive.
            // Smoothing above still runs; the LUT does not.
            conf = 0.0;
            bodyW = 0.0;
        }
        if (uHasSem > 0.5) {
            // Hair is a CUT only. Never replace same-frame skin confidence
            // with the async semantic skin label: that swap is what made
            // coverage jump (chalk on, then off) when the first round landed.
            vec2 sem = texture(uSemMask, vTex).rg;
            // Dilated hair, but NOT inside the eye ellipse: the 256-res hair
            // class bleeds from brow/lash across the whole socket and was
            // zeroing whitening on lids, under-brow and dark circles.
            hairW = smoothstep(0.06, 0.40, sem.g) * uSemTrust * (1.0 - eyeArea);
        }
        // Fine-strand protect, every path: an individual hair (brow strand,
        // moustache line, stubble, lash) is high-variance against the box
        // mean, while real lit skin at that variance always carries near-full
        // confidence. The semantic model is too coarse (256px) to resolve
        // single strands, so without this cut they inherit the surrounding
        // "skin" label and bleach white.
        float meanVarW = (varColor.r + varColor.g + varColor.b) / 3.0;
        conf *= 1.0 - smoothstep(0.09, 0.30, meanVarW) * (1.0 - smoothstep(0.60, 0.88, conf));
        skinW = conf * bodyW;
        vec3 preWhiten = color;
        vec3 colorEPM = color;
        color = clamp((colorEPM - vec3(levelBlack)) * levelRangeInv, 0.0, 1.0);
        vec3 texel = vec3(texture(uLutGray, vec2(color.r, 0.5)).r,
                          texture(uLutGray, vec2(color.g, 0.5)).g,
                          texture(uLutGray, vec2(color.b, 0.5)).b);
        texel = mix(color, texel, 0.5);
        texel = mix(colorEPM, texel, alpha);

        texel = clamp(texel, 0.0, 1.0);
        vec3 colorOrigin = lut4(uLutOrigin, texel);
        texel = mix(colorOrigin, color, alpha);

        texel = clamp(texel, 0.0, 1.0);
        color = clamp(lut4(uLutSkin, texel), 0.0, 1.0);

        vec3 colorCustom = lut8(uLutCustom, color);
        color = mix(color, colorCustom, uWhiten);
        color = mix(preWhiten, color, guard * skinW * (1.0 - hairW));
    }

    o = vec4(clamp(color, 0.0, 1.0), iColor.a);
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
     * Two-channel version of [FRAG_MIX] for the semantic (skin, hair) mask:
     * same temporal blend, one RG8 target instead of two R8 passes.
     */
    const val FRAG_MIX2 = """#version 300 es
precision mediump float;
uniform sampler2D uPrev;
uniform sampler2D uNext;
uniform float uMix;
uniform int uFlipNext;
in vec2 vTex;
out vec4 o;
void main() {
    vec2 n = uFlipNext == 1 ? vec2(vTex.x, 1.0 - vTex.y) : vTex;
    vec2 a = texture(uPrev, vTex).rg;
    vec2 b = texture(uNext, n).rg;
    o = vec4(mix(a, b, uMix), 0.0, 1.0);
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
// Same semantic (skin, hair) confidence as the glam pass — see FRAG_GLAM.
// Only the hair channel is used here, to keep the in-house brighteners off
// real hair the same way glam's own gate does. uSemTrust fades it with face
// motion since the shown round: a stale hair label over skin that has moved
// into its place read as a dark shadow trailing the head.
uniform sampler2D uSemMask;
uniform float uHasSem;
uniform float uSemTrust;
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
// Glam (GPUPixel stage, run before this pass) already brightened cheeks more
// than the shadowed under-eye it correctly excludes — see shader-eye — so by
// the time this pass runs, uSrc's cheeks sit above the pre-glam tone map this
// evenness fix was keyed to. 1 + 0.30 × glam approximates how much the local
// reference should rise to track that, so the gap it measures (and lifts)
// stays correct instead of under-firing post-glam. 1 (no-op) when glam is off.
uniform float uGlamGain;
// Scene-adaptive low-light assist, 0..1 (eased on the CPU from the mean luma
// of the analysis readback). Applied to the whole frame, not just skin: the
// ask is "see the person in a dim room", not "glow the face against a black
// background". Kept gentle and luma-shaped so it never clips or flattens.
uniform float uLowLift;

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

// Concealer lift: 85% along the pixel's own colour direction, 15% flat.
// liftLuma's 45% flat-grey share is invisible on the small global lifts it
// serves, but the evenness channel applies the LARGEST lift on the face to
// the most saturated region (brown/purple sockets) — there the flat term
// desaturated exactly proportionally to the concealing, which is the
// chalk-white eye patch every report circled. Mostly-multiplicative keeps
// lifted brown skin reading as brighter skin; the floored denominator still
// prevents the deep-shadow blow-up the liftLuma comment warns about.
vec3 liftSkin(vec3 c, float dy) {
    float y = dot(c, LUMA);
    return c + dy * (0.15 + 0.85 * c / max(y, 0.15));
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
        vec4 tone = texture(uTone, uv);
        // Soft under/above-eye zone from the eye landmarks (same loose-ellipse
        // pattern as the mouth area for lips). Computed before the guard: the
        // guard itself must relax here. Taller than wide (0.80 vertical) so
        // the upper lid and crease are inside. Zero with no face tracked.
        float eyeArea = 0.0;
        for (int i = 0; i < 3; i++) {
            if (i >= uFaceCount) break;
            float ie = distance(uEyeL[i] * asp(), uEyeR[i] * asp());
            // 1.0 vertical, matching glamEyeArea: the under-brow shadow and
            // lid crease are inside, not on the falloff (see shader-eye note).
            vec2 er2 = max(vec2(ie * 0.70, ie * 1.00), vec2(1e-4));
            vec2 dl = (uv - uEyeL[i]) * asp() / er2;
            vec2 dr = (uv - uEyeR[i]) * asp() / er2;
            // Wide falloff matching glamEyeArea — see the contour note there.
            eyeArea = max(eyeArea, 1.0 - smoothstep(0.30, 1.30, min(length(dl), length(dr))));
        }
        // Hair guard for the brightening terms: beard, moustache, brows and
        // hairline are far darker than the blurred skin tone around them
        // (rel below ~0.4), while shadowed under/over-eye skin sits higher
        // and keeps its lift. The chroma skin mask alone lets brown facial
        // hair through, which whitened beards grey. 1 until the tone map is
        // ready so the first frames match the old behaviour.
        // Inside the eye zone the band drops hard: the socket reads ~0.3–0.5
        // of cheek tone, which the plain band cut from EVERY brightener —
        // cheeks got the full lift while the sockets got none, so dark
        // circles read darker the stronger the beauty ("raccoon" contrast).
        // Lashes/liner stay: they sit below even the relaxed floor.
        float liftGuard = 1.0;
        if (tone.r > 0.04) {
            float relG = dot(sm, LUMA) / max(tone.g / tone.r, 1e-3);
            liftGuard = smoothstep(mix(0.34, 0.10, eyeArea), mix(0.58, 0.30, eyeArea), relG);
        }
        // Real hair label, when the semantic model is present: tightens the
        // same boundary the tone-relative test above only approximates by
        // colour, so brighteners stay off hair at the actual edge instead of
        // wherever the luma heuristic happened to read "dark enough".
        // Faded by uSemTrust — a stale label must never darken skin that
        // moved into the old hair position (the trailing-shadow report).
        // Dilated curve (not the raw label): the 256-res mask upscales to a
        // mixed band at the beard line / hairline, so even partial hair
        // confidence must count as hair — otherwise the transition pixels
        // get half the lift and read as a bright fringe along the boundary.
        if (uHasSem > 0.5) {
            // Same dilated hair cut as glam, and the same eye-ellipse hole:
            // brow/lash labels must not veto lids, under-brow or dark circles.
            float hairW = smoothstep(0.06, 0.40, texture(uSemMask, uv).g) * (1.0 - eyeArea);
            liftGuard *= 1.0 - hairW * uSemTrust;
        }
        vec3 hp = src - sm;
        // Smooth curve capped lower (~1.3 mix) with more fine high-pass
        // restored: 100% Face Smooth stays skin, not wax, and the face keeps
        // its structure instead of reading flattened/distorted.
        float smAmt = min(1.0, uSmoothAmt * 1.30);
        col = mix(src, sm, smAmt * skin);
        col += hp * ((0.34 - 0.14 * uSmoothAmt) * skin);
        // Clarity: restores fine texture on skin only, so walls and clothes
        // never get sharpened.
        col += hp * (uSharpen * 0.60 * skin);
        // Marks: a distinct dark spot the edge-preserving bilateral kept
        // (mole, acne, scar) reads clearly darker than the smoothed layer
        // while the smoothed layer itself still reads as skin, so pulling it
        // to the smoothed colour conceals it. Large dark features (beard,
        // brows, nostrils) have a dark smoothed layer too and fall out via
        // liftGuard; the eye zone is excluded so lashes and eyeliner stay.
        // Band starts at 0.022 (was 0.035): faint spots and pigmentation sat
        // under the old floor and never concealed — the "marks stay" report.
        float spotW = smoothstep(0.022, 0.09, dot(sm, LUMA) - dot(src, LUMA))
                    * skin * liftGuard * min(1.0, uSmoothAmt * 1.4)
                    * (1.0 - 0.75 * eyeArea);
        col = mix(col, sm, spotW * 0.92);
        // Brightness: luminous midtone lift. Skin only, never facial hair.
        // Both brighteners back off as the low-light toe lift ramps in: the
        // lift already raises the whole frame, and stacking full-strength
        // brighteners on top is what blew dark-room faces out to white.
        float liftScale = 1.0 - 0.30 * uLowLift;
        float yB = dot(col, LUMA);
        float brightLift = uBrightness * 0.26 * smoothstep(0.10, 0.50, yB) * (1.0 - smoothstep(0.70, 0.96, yB));
        col = liftLuma(col, brightLift * liftScale * skin * liftGuard);
        // Lightening: fairer, even complexion. Peaks in the lower midtones so
        // shadowed skin (under/over eye) is lifted more than cheeks, but it
        // tapers to zero in deep shadow so eyes, brows and beard keep depth.
        float yL = dot(col, LUMA);
        float lightLift = uLightening * 0.28 * smoothstep(0.12, 0.38, yL) * (1.0 - smoothstep(0.60, 0.92, yL));
        col = liftLuma(col, lightLift * liftScale * skin * liftGuard);
        // Evenness: skin darker than the skin around it (under-eye circles,
        // upper lid, under-brow shadow) is lifted toward that local tone and
        // its brown/purple cast pulled toward local skin colour. Same-frame,
        // no landmarks, so it cannot trail motion. Local shading that matches
        // its neighbours (jaw, nose, neck) is left alone.
        if (uEven > 0.0 && tone.r > 0.04) {
            // Glam-adjusted local reference: the tone map was built pre-glam,
            // but ys below is read from the post-glam frame, so the raw
            // comparison drifts low the moment glam is on (see uGlamGain
            // above). Chroma pull keeps the true hue target, unscaled.
            // Eye-zone tone is sampled toward the face centre (cheeks): the
            // local map is a wide blur, so at the socket it has averaged in
            // the dark circle itself and evenness had nothing to lift toward.
            vec2 cheekUv = uv;
            if (uFaceCount > 0) {
                cheekUv = mix(uv, uFace[0].xy, 0.40 * eyeArea);
            }
            vec4 cheekTone = texture(uTone, cheekUv);
            float cheekY = cheekTone.g / max(cheekTone.r, 1e-3);
            float localY = mix(tone.g / max(tone.r, 1e-3), cheekY, eyeArea) * uGlamGain;
            vec2 localC = mix(tone.ba / max(tone.r, 1e-3), cheekTone.ba / max(cheekTone.r, 1e-3), eyeArea);
            // Raw (pre-lift) smoothed luma vs raw local skin luma.
            float ys = dot(sm, LUMA);
            float rel = ys / max(localY, 1e-3);
            // Wide, smooth gate: pupils, lashes, brows, beard (rel below ~0.3)
            // untouched; lid / under-brow / under-eye full. Inside the eye
            // zone the gate reaches much deeper (0.08 floor): true dark
            // circles sit at 0.15–0.3 of cheek tone and the old 0.18 floor
            // left the worst of them outside the lift entirely.
            float gate = max(smoothstep(0.30, 0.66, rel),
                             eyeArea * smoothstep(0.04, 0.30, rel));
            // Lids and under-brow skin is often weak in the per-pixel mask
            // (shadow shifts its colour); the blurred map says it sits inside
            // skin, so it counts here too.
            float area = max(skin, smoothstep(0.30, 0.65, tone.r) * clamp(uBodyFade, 0.0, 1.0));
            // Patch-scale marks (pigmentation, scars bigger than the bilateral
            // kernel): clearly darker than local tone (rel 0.55–0.90) but far
            // above feature darkness. Boost the pull toward local tone there —
            // this is what actually conceals a mark instead of dimming it a
            // little. Bounded: the lift still cannot exceed the gap to tone.
            float markW = smoothstep(0.55, 0.72, rel) * (1.0 - smoothstep(0.90, 0.97, rel));
            // Concealer-grade magnitude: close a FRACTION of the measured gap,
            // never all of it. The old form multiplied the gap by stacked
            // boosts (eye 2.3x, marks 1.8x — up to ~4x combined), so sockets
            // could be lifted PAST cheek luma: the brighter-than-skin white
            // patches around the eyes in the reports. The gap itself is also
            // capped at a realistic dark-circle depth (0.18) so a mis-read —
            // beard edge, deep shadow against a bright cheek sample — cannot
            // request a huge lift. A concealed socket always lands slightly
            // deeper than cheek, which is what real skin looks like.
            float gap = clamp(localY - ys, 0.0, 0.18);
            float closure = min(uEven * (0.55 + 0.75 * eyeArea + 0.45 * markW),
                                0.60 + 0.15 * eyeArea);
            float dy = gap * closure * area * gate;
            // Hue-preserving lift: lifted brown skin reads as brighter skin,
            // not grey (see liftSkin vs liftLuma).
            col = liftSkin(col, dy);
            // Cast correction, not colour replacement: the old weight reached
            // 0.9, repainting the socket with the blurred tone-map colour —
            // which near the eyes is contaminated by sclera/background at the
            // map's low resolution. That repaint was the pale wash. Bounded
            // low it still neutralises the brown/purple circle cast, because
            // the cast is a small chroma offset, not a different colour.
            float k = min(dy * 2.0, 0.30 + 0.10 * eyeArea);
            col = mix(col, ycbcrToRgb(dot(col, LUMA), localC), k);
        }
        // Legacy whiten (Create presets) — milder than lightening.
        float y0 = dot(col, LUMA);
        float lift = uWhiten * 0.18 * smoothstep(0.12, 0.48, y0) * (1.0 - smoothstep(0.70, 0.96, y0));
        col = liftLuma(col, lift * skin * liftGuard);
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
        col += skin * liftGuard * uGlow * 0.14 * smoothstep(0.45, 0.88, lum) * (1.0 - smoothstep(0.88, 1.0, lum))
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
            // Redder than skin; not the dark mouth interior / beard; not teeth
            // (teeth fail the redness test). The luma floor sits low enough
            // that the naturally darker upper lip qualifies — the old 0.35
            // floor tinted only the bright lower lip.
            float lipColor = smoothstep(0.010, 0.040, crS - localCr)
                           * smoothstep(0.16, 0.42, yS / max(localY, 1e-3));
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

    // ── low light ───────────────────────────────────────────────────────────
    // Gentle toe/midtone lift when the scene itself is dark. Shaped to fade
    // out by ~0.7 luma so highlights never clip, and purely luma-based (no
    // warp, no per-face term) so the face cannot distort. A touch of
    // saturation rides along — lifted shadows read grey without it.
    if (uLowLift > 0.0) {
        // Halved from the first cut (0.14): the camera AE handles most of a
        // dim room itself — this only tops up what it can't reach, and a
        // bigger lift stacked white on top of the AE's own brightening.
        float yl = dot(col, LUMA);
        float lift = uLowLift * 0.07 * smoothstep(0.02, 0.30, yl) * (1.0 - smoothstep(0.45, 0.75, yl));
        col = liftLuma(col, lift);
        col = mix(vec3(dot(col, LUMA)), col, 1.0 + uLowLift * 0.05);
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
