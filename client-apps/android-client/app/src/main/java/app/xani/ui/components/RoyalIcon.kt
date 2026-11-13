package app.xani.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.Dp

/** A generated room icon. Alpha dims it when the tab is not selected. */
@Composable
fun RoyalIcon(
    @DrawableRes res: Int,
    size: Dp,
    alpha: Float = 1f,
) {
    Image(
        painter = painterResource(res),
        contentDescription = null,
        modifier = Modifier.size(size).alpha(alpha),
        contentScale = ContentScale.Fit,
    )
}
