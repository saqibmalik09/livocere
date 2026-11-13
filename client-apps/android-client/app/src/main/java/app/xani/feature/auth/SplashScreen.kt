package app.xani.feature.auth

import android.os.SystemClock
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.xani.core.media.RemoteImage
import app.xani.core.net.MediaConfig
import app.xani.ui.brand.BrandStore
import app.xani.ui.brand.LaunchTiming
import app.xani.ui.brand.LocalBrand
import app.xani.ui.brand.PromoBannerStore
import app.xani.ui.brand.SplashBannerStore
import app.xani.ui.components.AuthScaffold
import app.xani.ui.components.DarkGlow
import app.xani.ui.components.XaniMark
import app.xani.ui.components.XaniText
import app.xani.ui.theme.Dark
import app.xani.ui.theme.SystemBarIcons
import app.xani.ui.theme.Type
import app.xani.ui.theme.WordmarkGradient
import app.xani.ui.theme.rdp
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

private val Ease = CubicBezierEasing(0.22f, 1f, 0.36f, 1f)

private const val MarkAt = 0L
private const val WordmarkAt = 180L
private const val TaglineAt = 380L

/**
 * How long the splash will hold for the dashboard brand on a cold install.
 * First launch has no prefs cache, so `/v1/config` must land before the
 * mark / wordmark animate — otherwise the build's local name and logo flash
 * and only the second open looks right. Warm starts return immediately from
 * [BrandStore.awaitFromServer] once prefs have already published the brand.
 */
private const val BrandWaitMs = 4_000L

/** Wordmark size in sp for a name of this length, so long names still fit. */
private fun wordmarkSize(name: String): Float = when {
    name.length <= 8 -> 50f
    name.length <= 12 -> 40f
    name.length <= 18 -> 32f
    else -> 26f
}

@Composable
fun SplashScreen(onDone: () -> Unit) {
    SystemBarIcons(lightBackground = false)

    val brand = LocalBrand.current
    var phase by remember { mutableIntStateOf(0) }

    LaunchedEffect(Unit) {
        val startedAt = SystemClock.uptimeMillis()
        // Wait BEFORE the mark / wordmark animate. Previously phase 1 painted
        // the build's geometric logo immediately, then awaited the dashboard
        // brand — on a fresh install that meant the local name and logo were
        // on screen for the whole wait, and only the next cold start (prefs
        // cache) looked correct. Blank splash until the brand is known (or
        // the budget runs out) is better than a wrong first impression.
        //
        // Same budget covers the splash cover and the pre-sign-in promo fetch;
        // all three calls run in parallel from Xani.init, so they are awaited
        // concurrently here too — joining them one at a time would let each
        // additional store add its own timeout to the worst case instead of
        // sharing one BrandWaitMs budget. AuthFlow's Onboarding routing reads
        // PromoBannerStore right after onDone, so it must be settled by then —
        // a cold start that is still mid-fetch would otherwise skip straight
        // past the promo screen to Get Started / Home.
        coroutineScope {
            launch { BrandStore.awaitFromServer(BrandWaitMs) }
            launch { SplashBannerStore.awaitFromServer(BrandWaitMs) }
            launch { PromoBannerStore.awaitFromServer(BrandWaitMs) }
        }
        phase = 1
        delay(WordmarkAt - MarkAt)
        phase = 2
        delay(TaglineAt - WordmarkAt)
        phase = 3
        // Pad to the minimum against the clock, not by summing the steps: a
        // launch that spent its budget waiting for the brand does not then sit
        // on a finished splash.
        val remaining = LaunchTiming.splashMinMillis - (SystemClock.uptimeMillis() - startedAt)
        if (remaining > 0) delay(remaining)
        onDone()
    }

    // Dashboard-configured splash cover (Settings → Banners, placement =
    // splash). Non-empty here means an image is both known and already
    // warmed into ImageLoader by SplashBannerStore.prefetch, so the branch
    // below renders it without a blank frame. Empty = fall through to the
    // existing mark + wordmark layout; nothing else about the splash
    // changes, so a deployment with no cover looks exactly as before.
    val coverKey by SplashBannerStore.imageKey.collectAsState()
    val coverUrl = remember(coverKey) { if (coverKey.isEmpty()) "" else MediaConfig.url(coverKey) }

    val mark by animateFloatAsState(
        targetValue = if (phase >= 1) 1f else 0f,
        animationSpec = tween(380, easing = Ease),
        label = "mark",
    )
    val wordmark by animateFloatAsState(
        targetValue = if (phase >= 2) 1f else 0f,
        animationSpec = tween(300, easing = Ease),
        label = "wordmark",
    )
    val tagline by animateFloatAsState(
        targetValue = if (phase >= 3) 1f else 0f,
        animationSpec = tween(260),
        label = "tagline",
    )

    AuthScaffold(background = Dark.Background, glow = DarkGlow, scrollable = false) {
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            if (coverUrl.isNotEmpty()) {
                // Cover takes the whole screen, aspect-preserving so a vertical
                // phone and a tablet both show the full image without clipping
                // the brand off the edge. One fade in — no three-phase stagger.
                RemoteImage(
                    url = coverUrl,
                    modifier = Modifier
                        .fillMaxSize()
                        .graphicsLayer {
                            alpha = mark
                            val s = 0.96f + 0.04f * mark
                            scaleX = s
                            scaleY = s
                        },
                    contentScale = ContentScale.Fit,
                    maxEdge = 1440,
                )
            } else {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(rdp(20)),
                ) {
                    XaniMark(
                        size = rdp(88),
                        modifier = Modifier.graphicsLayer {
                            alpha = mark
                            val s = 0.72f + 0.28f * mark
                            scaleX = s
                            scaleY = s
                        },
                    )

                    XaniText(
                        text = brand.name,
                        style = Type.Wordmark,
                        brush = WordmarkGradient,
                        align = TextAlign.Center,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        // A dashboard name is any length, so the wordmark steps down
                        // rather than clipping off the edge of a narrow phone.
                        fontSizeOverride = wordmarkSize(brand.name),
                        modifier = Modifier
                            .padding(horizontal = rdp(28))
                            .graphicsLayer {
                                alpha = wordmark
                                translationY = 10.dp.toPx() * (1f - wordmark)
                            },
                    )

                    if (brand.tagline.isNotBlank()) {
                        XaniText(
                            text = brand.tagline,
                            style = Type.Tagline,
                            color = Dark.Faint,
                            align = TextAlign.Center,
                            modifier = Modifier.graphicsLayer {
                                alpha = tagline
                                translationY = 8.dp.toPx() * (1f - tagline)
                            },
                        )
                    }
                }
            }
        }
    }
}
