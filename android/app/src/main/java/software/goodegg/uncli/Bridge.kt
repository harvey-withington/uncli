package software.goodegg.uncli

import android.os.Build
import android.os.Handler
import android.os.Looper
import androidx.webkit.JavaScriptReplyProxy
import java.io.IOException
import java.util.UUID
import java.util.concurrent.atomic.AtomicInteger
import org.json.JSONArray
import org.json.JSONObject

/**
 * What the app does for its pages (src/native/host.ts in the frontend):
 * each message names an operation, and is answered by its id.
 */
class Bridge(private val activity: MainActivity) {
    private val main = Handler(Looper.getMainLooper())
    private val store = PcStore.get(activity)
    private val requests = PageRequests(store, ::send)
    private val lock = ScreenLock(activity)
    private val pairing = AtomicInteger() // a newer one, or Cancel, ends the one waiting
    private var page: JavaScriptReplyProxy? = null

    /** On the screen's thread, as the WebView calls it. */
    fun received(text: String, from: JavaScriptReplyProxy) {
        page = from
        val ask = JSONObject(text)
        val id = ask.getInt("id")
        when (val op = ask.getString("op")) {
            "fetch" -> requests.start(id, ask)
            "abort" -> requests.abort(ask.getInt("request"))
            "scan" -> activity.scan { text, error -> if (error == null) answer(id, text) else fail(id, error) }
            "pushOn" -> activity.allowNotifications { allowed ->
                if (allowed) work(id) { PushLink.turnOn(activity, pc(ask)); true } else answer(id, false)
            }
            "unlock" -> UncliApp.io.execute {
                try {
                    lock.answer(pc(ask), ask.getString("challenge"), ask.getString("host"), ask.getString("credential")) { it, error ->
                        if (error == null) answer(id, it) else fail(id, error)
                    }
                } catch (e: Exception) {
                    fail(id, e.message ?: e.toString())
                }
            }
            "openURL" -> { activity.openOutside(ask.getString("url")); answer(id, null) }
            "asked" -> answer(id, activity.takeAsked())
            "reload" -> activity.reload()
            "cancelPair" -> { pairing.incrementAndGet(); answer(id, null) }
            else -> work(id) { run(op, ask) }
        }
    }

    /** Tells the pages something they didn't ask for. */
    fun tell(event: String, data: String) = send(JSONObject().put("event", event).put("data", data))

    /** The pages are opening afresh. */
    fun reset() {
        requests.abortAll()
        page = null
    }

    private fun run(op: String, ask: JSONObject): Any? = when (op) {
        "pcs" -> JSONArray(store.all().map(::told))
        "deviceName" -> Build.MODEL
        "appVersion" -> activity.packageManager.getPackageInfo(activity.packageName, 0).versionName
        "releases" -> Releases.list()
        "pair" -> told(pair(ask.getString("link"), ask.getString("device")))
        "rename" -> { store.change(pc(ask).key) { it.copy(name = ask.getString("name")) }; null }
        "remove" -> { remove(pc(ask)); null }
        "pushOff" -> { PushLink.turnOff(activity, pc(ask)); null }
        else -> throw IOException("unknown operation")
    }

    private fun pair(text: String, device: String): Pc {
        val link = PairLink.parse(text) ?: throw IOException(activity.getString(R.string.bad_link))
        val mine = pairing.incrementAndGet()
        val token = try {
            PcApi.pair(link, device) { pairing.get() != mine }
        } catch (_: PcApi.Denied) {
            throw IOException(activity.getString(R.string.not_allowed))
        } catch (_: PcApi.Cancelled) {
            throw IOException(activity.getString(R.string.cancelled))
        }
        val old = store.byKey(link.key)
        val pc = Pc(UUID.randomUUID().toString(), link.key, old?.name ?: link.name, link.base, device, token)
        store.put(pc)
        old?.let(ScreenLock::forget)
        return pc
    }

    /** Forgets a PC here at once. It's told too, if it can be reached now; an older one only ends its notifications. */
    private fun remove(pc: Pc) {
        store.remove(pc.key)
        ScreenLock.forget(pc)
        UncliApp.io.execute {
            runCatching { PushLink.turnOff(activity, pc) }
            runCatching { PcApi.unpair(pc) }
        }
    }

    private fun pc(ask: JSONObject): Pc = store.byKey(ask.getString("pc")) ?: throw IOException("no such PC")

    /** A PC as the pages know it: without its token. */
    private fun told(pc: Pc) = JSONObject().put("key", pc.key).put("name", pc.name).put("base", pc.base).put("device", pc.device)

    private fun work(id: Int, f: () -> Any?) = UncliApp.io.execute {
        try {
            answer(id, f())
        } catch (e: Exception) {
            fail(id, e.message ?: e.toString())
        }
    }

    private fun answer(id: Int, value: Any?) = send(JSONObject().put("id", id).put("ok", value ?: JSONObject.NULL))

    private fun fail(id: Int, error: String) = send(JSONObject().put("id", id).put("error", error))

    private fun send(message: JSONObject) {
        val text = message.toString()
        main.post { runCatching { page?.postMessage(text) } } // a page that has gone isn't told
    }
}
