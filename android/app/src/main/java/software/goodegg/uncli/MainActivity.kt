package software.goodegg.uncli

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.app.DownloadManager
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.webkit.RenderProcessGoneDetail
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.TextView
import androidx.webkit.WebViewAssetLoader
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.codescanner.GmsBarcodeScannerOptions
import com.google.mlkit.vision.codescanner.GmsBarcodeScanning

/**
 * UNCLI's pages, from the app's own assets, in a web view. They reach the
 * paired PCs only through the Bridge.
 */
class MainActivity : Activity() {
    private val bridge by lazy { Bridge(this) }
    private var web: WebView? = null
    private var asked = "" // the session a tapped notification is for, until the pages take it
    private var choosing: ValueCallback<Array<Uri>>? = null
    private var allowing: ((Boolean) -> Unit)? = null

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) {
            setContentView(TextView(this).apply { setText(R.string.old_webview); fitsSystemWindows = true })
            return
        }
        val view = makeWeb()
        web = view
        setContentView(FrameLayout(this).apply { fitsSystemWindows = true; addView(view) })
        if (saved == null) asked = sessionOf(intent)
        view.loadUrl(START)
        PushLink.refresh(this)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val session = sessionOf(intent)
        if (session.isNotEmpty()) bridge.tell("open", session)
    }

    override fun onDestroy() {
        bridge.reset()
        web?.destroy()
        super.onDestroy()
    }

    /** Back is the pages' while they have somewhere to go back to (src/mobile/phonenav.ts). */
    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        val view = web ?: return finish()
        view.evaluateJavascript("history.state ? (history.back(), true) : false") { if (it != "true") moveTaskToBack(true) }
    }

    fun takeAsked(): String = asked.also { asked = "" }

    fun reload() {
        bridge.reset()
        web?.reload()
    }

    /** Scans a QR code: its text, "" when put away. */
    fun scan(done: (String, String?) -> Unit) {
        val options = GmsBarcodeScannerOptions.Builder().setBarcodeFormats(Barcode.FORMAT_QR_CODE).build()
        GmsBarcodeScanning.getClient(this, options).startScan()
            .addOnSuccessListener { done(it.rawValue.orEmpty(), null) }
            .addOnCanceledListener { done("", null) }
            .addOnFailureListener { done("", it.message ?: it.toString()) }
    }

    fun allowNotifications(done: (Boolean) -> Unit) {
        val asks = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU
        if (!asks || checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED) return done(true)
        allowing?.invoke(false)
        allowing = done
        requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), ALLOW)
    }

    override fun onRequestPermissionsResult(code: Int, permissions: Array<out String>, results: IntArray) {
        super.onRequestPermissionsResult(code, permissions, results)
        if (code != ALLOW) return
        allowing?.invoke(results.firstOrNull() == PackageManager.PERMISSION_GRANTED)
        allowing = null
    }

    /** A paired PC's file to save goes to Downloads; any other web address to the browser. */
    fun openOutside(url: String) {
        val uri = Uri.parse(url)
        if (uri.scheme != "https" && uri.scheme != "http") return
        if (isPcs(uri) && uri.getQueryParameter("dl") == "1") return download(uri)
        try {
            startActivity(Intent(Intent.ACTION_VIEW, uri).addCategory(Intent.CATEGORY_BROWSABLE))
        } catch (_: ActivityNotFoundException) {
            // no browser on this phone
        }
    }

    private fun isPcs(uri: Uri) = PcStore.get(this).all().any { it.base == "${uri.scheme}://${uri.encodedAuthority}" }

    private fun download(uri: Uri) {
        val name = fileName(uri.getQueryParameter("p")) ?: getString(R.string.download)
        getSystemService(DownloadManager::class.java).enqueue(
            DownloadManager.Request(uri)
                .setTitle(name)
                .setDestinationInExternalPublicDir(Environment.DIRECTORY_DOWNLOADS, name)
                .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED),
        )
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(request: Int, result: Int, data: Intent?) {
        super.onActivityResult(request, result, data)
        if (request != CHOOSE) return
        choosing?.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(result, data) ?: several(result, data))
        choosing = null
    }

    private fun several(result: Int, data: Intent?): Array<Uri>? {
        val clip = data?.clipData
        if (result != RESULT_OK || clip == null) return null
        return Array(clip.itemCount) { clip.getItemAt(it).uri }
    }

    /** Only from this app's own notifications (the activity is open to others, but a session is only ever looked up). */
    private fun sessionOf(intent: Intent): String =
        if (intent.action == ACTION_OPEN) intent.getStringExtra(EXTRA_SESSION).orEmpty() else ""

    @SuppressLint("SetJavaScriptEnabled") // the app's own pages
    private fun makeWeb(): WebView = WebView(this).apply {
        setBackgroundColor(getColor(R.color.surface))
        settings.javaScriptEnabled = true
        settings.domStorageEnabled = true
        settings.allowFileAccess = false
        settings.allowContentAccess = false
        settings.mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
        webViewClient = Pages(WebViewAssetLoader.Builder().addPathHandler("/app/", WebViewAssetLoader.AssetsPathHandler(context)).build())
        webChromeClient = object : WebChromeClient() {
            override fun onShowFileChooser(view: WebView, done: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
                choosing?.onReceiveValue(null)
                choosing = done
                val pick = params.createIntent().putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == FileChooserParams.MODE_OPEN_MULTIPLE)
                return try {
                    startActivityForResult(pick, CHOOSE)
                    true
                } catch (_: ActivityNotFoundException) {
                    choosing = null
                    false
                }
            }
        }
        // Only the app's own page gets the bridge, never a frame in it (an
        // artifact or a tool's view).
        WebViewCompat.addWebMessageListener(this, "uncliHost", setOf(ORIGIN)) { _, message, _, isMainFrame, reply ->
            if (isMainFrame) message.data?.let { bridge.received(it, reply) }
        }
    }

    private inner class Pages(private val assets: WebViewAssetLoader) : WebViewClient() {
        override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
            val response = assets.shouldInterceptRequest(request.url) ?: return null
            if (request.url.path?.endsWith(".html") == true) {
                response.responseHeaders = mapOf("Content-Security-Policy" to pagePolicy(PcStore.get(view.context).all().map { it.base }))
            }
            return response
        }

        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            if (!request.isForMainFrame) return false
            openOutside(request.url.toString()) // a link; the pages themselves never leave
            return true
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            recreate() // Android took its memory back: open the pages again
            return true
        }
    }

    companion object {
        const val ACTION_OPEN = "software.goodegg.uncli.OPEN"
        const val EXTRA_SESSION = "session"
        private const val ORIGIN = "https://${WebViewAssetLoader.DEFAULT_DOMAIN}"
        private const val START = "$ORIGIN/app/www/index.html"
        private const val CHOOSE = 1
        private const val ALLOW = 2
    }
}
