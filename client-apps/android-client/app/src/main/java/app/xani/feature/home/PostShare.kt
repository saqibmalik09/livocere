package app.xani.feature.home

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.widget.Toast
import app.xani.core.isolate.runFeature
import app.xani.core.net.MediaConfig
import app.xani.i18n.Copy
import app.xani.ui.brand.BrandStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

/**
 * Shares a feed post: the system share sheet carries "Watch {name} on {app}"
 * plus the creator's public page (the web has no per-post landing yet, and the
 * profile plays their videos), while [FeedRepo.share] moves the card's counter
 * and tells the server — one person counts once, so repeat shares don't drift.
 * Mirrors [LiveShare] so every share in the app feels the same.
 */
internal object PostShare {
    fun share(context: Context, scope: CoroutineScope, copy: Copy, post: FeedPost) {
        FeedRepo.share(post.id)
        scope.launch {
            var link = MediaConfig.profileLink(post.creator.handle)
            if (link.isEmpty()) {
                runFeature(false) { MediaConfig.refresh() }
                link = MediaConfig.profileLink(post.creator.handle)
            }
            val name = post.creator.name.ifBlank { post.creator.handle }
            val subject = copy.t(Copy.PostShareBody, "name" to name, "app" to BrandStore.current.name)
            val body = if (link.isEmpty()) subject else "$subject\n$link"
            // Copy first so a cancelled share still leaves the message + link
            // on the clipboard — same expectation as the live share.
            context.getSystemService(ClipboardManager::class.java)
                ?.setPrimaryClip(ClipData.newPlainText("post", body))
            Toast.makeText(context, copy.t(Copy.LiveShareLinkCopied), Toast.LENGTH_SHORT).show()
            runFeature(Unit) {
                val send = Intent(Intent.ACTION_SEND).apply {
                    type = "text/plain"
                    putExtra(Intent.EXTRA_SUBJECT, subject)
                    putExtra(Intent.EXTRA_TEXT, body)
                }
                context.startActivity(Intent.createChooser(send, null))
            }
        }
    }
}
