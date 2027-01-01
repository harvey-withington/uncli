package software.goodegg.uncli.trial

import android.Manifest
import android.app.Activity
import android.app.NotificationManager
import android.os.Build
import android.os.Bundle
import android.text.InputType
import android.text.format.DateFormat
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import com.google.mlkit.vision.barcode.common.Barcode
import com.google.mlkit.vision.codescanner.GmsBarcodeScannerOptions
import com.google.mlkit.vision.codescanner.GmsBarcodeScanning
import java.util.Date
import java.util.UUID
import org.unifiedpush.android.connector.UnifiedPush

/** The trial's one screen: pair PCs, send tests, and see what arrived. */
class MainActivity : Activity() {
    private val store by lazy { Store.get(this) }
    private lateinit var status: TextView
    private lateinit var pcs: LinearLayout
    private lateinit var arrivals: TextView

    override fun onCreate(saved: Bundle?) {
        super.onCreate(saved)
        setContentView(layout())
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 0)
        }
        // Registering again is how an endpoint that changed, or never
        // reached its PC, is put right.
        store.pcs().forEach(::register)
    }

    override fun onResume() {
        super.onResume()
        store.onChange = { runOnUiThread(::render) }
        render()
    }

    override fun onPause() {
        store.onChange = null
        super.onPause()
    }

    private fun layout(): ScrollView {
        val pad = (16 * resources.displayMetrics.density).toInt()
        val column = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(pad, pad, pad, pad)
        }
        val link = EditText(this).apply {
            hint = getString(R.string.link_hint)
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
        }
        status = text("")
        pcs = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        arrivals = text("")
        listOf(
            text(getString(R.string.intro)),
            button(R.string.scan, ::scan),
            link,
            button(R.string.pair) { pair(link.text.toString()) },
            status,
            heading(R.string.pcs),
            pcs,
            heading(R.string.arrivals),
            arrivals,
            button(R.string.clear) { store.clearArrivals() },
        ).forEach { column.addView(it, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT)) }
        return ScrollView(this).apply {
            fitsSystemWindows = true
            addView(column)
        }
    }

    private fun text(s: String) = TextView(this).apply { text = s }

    private fun heading(id: Int) = text(getString(id)).apply {
        setTextAppearance(android.R.style.TextAppearance_DeviceDefault_Large)
        setPadding(0, (24 * resources.displayMetrics.density).toInt(), 0, 0)
    }

    private fun button(id: Int, onClick: () -> Unit) = Button(this).apply {
        setText(id)
        setOnClickListener { onClick() }
    }

    private fun render() {
        pcs.removeAllViews()
        val list = store.pcs()
        if (list.isEmpty()) pcs.addView(text(getString(R.string.no_pcs)))
        list.forEach { pc ->
            pcs.addView(text(getString(R.string.failed, pc.name, stateText(pc))))
            pcs.addView(LinearLayout(this).apply {
                addView(button(R.string.test) { inBackground(pc.name) { UncliApi.test(pc) } })
                addView(button(R.string.remove) { remove(pc) })
            })
        }
        arrivals.text = store.arrivals().joinToString("\n") {
            val at = DateFormat.format("d MMM HH:mm:ss", Date(it.at))
            getString(R.string.arrival, at, it.pc, it.title, it.phone)
        }.ifEmpty { getString(R.string.no_arrivals) }
        if (!getSystemService(NotificationManager::class.java).areNotificationsEnabled()) {
            status.setText(R.string.notes_off)
        }
    }

    private fun stateText(pc: Pc) = when (pc.state) {
        PushState.REGISTERING -> getString(R.string.state_registering)
        PushState.SENDING -> getString(R.string.state_sending)
        PushState.ON -> getString(R.string.state_on)
        PushState.FAILED -> pc.error
    }

    private fun scan() {
        val options = GmsBarcodeScannerOptions.Builder().setBarcodeFormats(Barcode.FORMAT_QR_CODE).build()
        GmsBarcodeScanning.getClient(this, options).startScan()
            .addOnSuccessListener { pair(it.rawValue.orEmpty()) }
            .addOnFailureListener { status.text = it.message }
    }

    private fun pair(text: String) {
        val link = PairLink.parse(text)
        if (link == null) {
            status.setText(R.string.bad_link)
            return
        }
        val name = link.host.substringBefore('.').uppercase()
        status.text = getString(R.string.pairing, name)
        inBackground(name) {
            val token = UncliApi.pair(link, getString(R.string.device_name, Build.MODEL)) {
                runOnUiThread { status.text = getString(R.string.waiting, name) }
            }
            val pc = Pc(UUID.randomUUID().toString(), name, link.base, token, UncliApi.pushKey(link.base, token))
            store.add(pc)
            runOnUiThread {
                status.text = ""
                register(pc)
            }
        }
    }

    /** One registration per PC, each with that PC's own key. */
    private fun register(pc: Pc) {
        // The trial is of Google's push service, so always the one inside
        // this app, whatever others are installed.
        if (packageName !in UnifiedPush.getDistributors(this)) {
            store.setState(pc.id, PushState.FAILED, getString(R.string.no_service))
            return
        }
        UnifiedPush.saveDistributor(this, packageName)
        try {
            UnifiedPush.register(this, pc.id, pc.name, pc.vapid)
        } catch (e: UnifiedPush.VapidNotValidException) {
            store.setState(pc.id, PushState.FAILED, e.toString())
        }
    }

    private fun remove(pc: Pc) {
        UnifiedPush.unregister(this, pc.id)
        store.remove(pc.id)
        Toast.makeText(this, R.string.remove_note, Toast.LENGTH_LONG).show()
        inBackground(pc.name) { UncliApi.unsubscribe(pc) }
    }

    private fun inBackground(name: String, work: () -> Unit) = TrialApp.io.execute {
        try {
            work()
        } catch (e: Exception) {
            runOnUiThread { status.text = getString(R.string.failed, name, e.message ?: e.toString()) }
        }
    }
}
