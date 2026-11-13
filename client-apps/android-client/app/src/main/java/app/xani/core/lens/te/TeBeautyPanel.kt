package app.xani.core.lens.te

import android.content.Context
import android.util.Log
import android.view.ContextThemeWrapper
import android.view.ViewGroup
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.viewinterop.AndroidView
import com.tencent.effect.beautykit.TEBeautyKit
import com.tencent.effect.beautykit.config.TEUIConfig
import com.tencent.effect.beautykit.model.TEPanelDataModel
import com.tencent.effect.beautykit.model.TEUIProperty
import com.tencent.effect.beautykit.provider.TEGeneralDataProvider
import com.tencent.effect.beautykit.provider.TEPanelDataProvider
import com.tencent.effect.beautykit.view.panelview.TEPanelView
import com.tencent.effect.beautykit.view.panelview.TEPanelViewCallback
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * The beauty engine vendor's own panel, hosted in this app's Compose tray.
 *
 * Nothing about the controls is written down here. The tabs, the items in each
 * tab, their names, their icons, their value ranges and their default levels all
 * come out of the vendor's JSON in `assets/beauty_panel/`, shipped as their files
 * are; the widgets are the vendor's own views. This file is the glue: give the
 * panel a theme it can inflate against, parse its data off the main thread, tell
 * it which categories this package covers, and write back what it exports so the
 * next camera can replay it.
 *
 * Beauty only, which is also all this licence tier covers. The vendor's filter,
 * sticker, makeup, body-reshaping, green-screen and segmentation categories are
 * simply not in [BeautyCategories], so the panel never offers them, and the
 * in-house pipeline keeps owning looks, masks, background and mirror.
 */
@Composable
internal fun TeBeautyPanel(modifier: Modifier = Modifier) {
    // Rebinds the panel whenever a camera flip or resize swaps the engine
    // underneath it. The levels themselves ride along in TeBeauty.savedParams,
    // which every new engine replays as it is built.
    val kit by TeBeauty.kit.collectAsState()
    val context = LocalContext.current
    // Reading three JSON files out of assets and running them through Gson is
    // what builds the panel. Small, but it is file IO plus reflection, and the
    // vendor's own entry point does it inline on whatever thread shows the view —
    // the main thread. Hoisted off it here: the provider caches its result, so
    // the view's internal call below finds the work already done. The tray is
    // empty for the frame or two this takes.
    val provider by produceState<TEPanelDataProvider?>(null, context) {
        value = withContext(Dispatchers.IO) { loadPanelData(context) }
    }
    val panelData = provider ?: return
    // Read once, for the panel's own restore call. Not collected as state: the
    // panel owns the levels from here on, and feeding its own exports back into
    // it would fight the user's finger.
    val saved = TeBeauty.savedParams
    AndroidView(
        factory = { viewContext ->
            // Their item rows are Material views and their dialogs are AppCompat
            // ones. This app's theme is android:Theme.Material and its host is a
            // plain ComponentActivity, which those widgets refuse to inflate
            // against. The wrapper gives the panel — and only the panel — a theme
            // they accept, leaving the app's own theme and activity alone.
            TEPanelView(ContextThemeWrapper(viewContext, PanelTheme)).apply {
                layoutParams = ViewGroup.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                )
                // Order matters: the panel reads this when it is shown, and it is
                // what puts the ticks and slider positions back where the user
                // left them. It parses the string itself, which is the point —
                // this app stores the vendor's export and never reads into it.
                setLastParamList(saved)
                // Exactly once. This is what lays out the tabs; running it again
                // on a recomposition would throw the user's selection away.
                showViewWithProvider(panelData, Callback)
            }
        },
        update = { panel ->
            // Null is passed on deliberately, for the gap between one camera
            // closing and the next opening. Every write path inside the panel
            // checks this for null and drops the change, which is what stops a
            // slider drag in that gap from reaching an engine that has already
            // been destroyed. Holding the old one instead would leave a live
            // pointer into freed native state.
            //
            // Nothing is lost by that: the panel replays its restore list into
            // whichever engine it is next given, and TeBeautyStage.build replays
            // the persisted export into every engine it builds, so the face comes
            // back either way.
            panel.setupWithTEBeautyKit(kit)
        },
        modifier = modifier.fillMaxWidth(),
    )
}

/**
 * Parse the vendor's panel description. Off the main thread — see the call site.
 *
 * Returns null if their data cannot be read, which leaves the tray empty rather
 * than half a panel. That is a packaging mistake (the assets did not ship), not
 * something a user can land in, so it is logged and not surfaced.
 */
private fun loadPanelData(context: Context): TEPanelDataProvider? {
    val app = context.applicationContext
    return runCatching {
        TEUIConfig.getInstance().apply {
            // Their JSON carries a Chinese and an English name for every item.
            // False picks the English one, matching the rest of this tray.
            setUseDisplayName(false)
            // Their defaults are a light panel; this one sits over a camera
            // preview, so the surfaces go dark and the accents match the
            // in-house chips.
            panelBackgroundColor = PanelBackground
            panelDividerColor = PanelDivider
            panelItemCheckedColor = PanelAccent
            seekBarProgressColor = PanelAccent
            textColor = PanelText
            textCheckedColor = PanelAccent
        }
        // Points the panel's path handling at the directory TeBeauty already
        // unpacked the engine's resources into, so it never derives a path from
        // an empty root. Beauty parameters are built into the engine and need no
        // file at all; this only keeps the unused branches sane.
        TeBeauty.resourcePath?.let { TEBeautyKit.setResPath(it) }
        TEGeneralDataProvider().apply {
            setPanelDataList(BeautyCategories)
            // The parse itself. Cached inside the provider from here on.
            getPanelData(app)
        }
    }.onFailure { Log.w(TeBeauty.TAG, "reading the vendor beauty panel failed", it) }.getOrNull()
}

/**
 * The categories this package covers, each pointing at the vendor's own JSON.
 *
 * Three files rather than one because that is how the vendor ships them: skin
 * work, image quality and face geometry. The panel reads this list once and the
 * contents never change at runtime.
 */
private val BeautyCategories: List<TEPanelDataModel> = listOf(
    "beauty_panel/beauty.json",
    "beauty_panel/beauty_image.json",
    "beauty_panel/beauty_shape.json",
).map { TEPanelDataModel(it, TEUIProperty.UICategory.BEAUTY) }

/**
 * What the panel reports back. Only one of these matters to this app: the
 * committed parameter list, which is persisted so the next engine can replay it.
 * The rest belong to categories this package does not offer.
 */
private val Callback = object : TEPanelViewCallback {
    /**
     * Fires once per committed change, not per touch event, so this is not on a
     * drag path. The engine's own export is read rather than the list handed in:
     * the export is the format its restore call takes, which keeps this app from
     * having to understand either end of it.
     */
    override fun onUpdateEffected(params: MutableList<TEUIProperty.TESDKParam>?) {
        val kit = TeBeauty.kit.value ?: return
        runCatching { TeBeauty.saveParams(kit.exportInUseSDKParam()) }
            .onFailure { Log.w(TeBeauty.TAG, "exporting panel params failed", it) }
    }

    /** Green-screen background picker; that category is not in [BeautyCategories]. */
    override fun onClickCustomSeg(property: TEUIProperty?) = Unit

    /** The panel's own camera-flip button, which this tray does not show. */
    override fun onCameraClick() = Unit

    override fun onEffectStateChange(state: TEBeautyKit.EffectState?) = Unit

    override fun onTitleClick(property: TEUIProperty?) = Unit
}

/**
 * Descendant of Theme.MaterialComponents, which the panel's ShapeableImageView
 * rows and AppCompat dialogs require of their context. Named rather than inlined
 * so the one reason this app pulls in the Material library is findable.
 */
private val PanelTheme = com.google.android.material.R.style.Theme_MaterialComponents_DayNight_NoActionBar

// Over a camera preview, matching the in-house chips. ARGB ints, because these
// go to the vendor's view code and not to Compose.
private const val PanelBackground = 0xE6111111.toInt()
private const val PanelDivider = 0x33FFFFFF
private const val PanelAccent = 0xFFEC4899.toInt()
private const val PanelText = 0xFFFFFFFF.toInt()
