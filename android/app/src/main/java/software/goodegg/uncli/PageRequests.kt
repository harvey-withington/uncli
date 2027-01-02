package software.goodegg.uncli

import android.util.Base64
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.ConcurrentHashMap
import org.json.JSONObject

/**
 * The requests the pages make to a paired PC. They name the PC and a path;
 * its address and token are added here, and never told to the pages.
 */
class PageRequests(private val store: PcStore, private val reply: (JSONObject) -> Unit) {
    private val asked = ConcurrentHashMap.newKeySet<Int>()
    private val running = ConcurrentHashMap<Int, HttpURLConnection>()
    private val aborted = ConcurrentHashMap.newKeySet<Int>()

    fun start(id: Int, ask: JSONObject) {
        asked.add(id)
        UncliApp.io.execute { answer(id, ask) }
    }

    private fun answer(id: Int, ask: JSONObject) {
        try {
            run(id, ask)
        } catch (e: Exception) {
            // One the pages stopped needs no answer; anything else does.
            if (id !in aborted) reply(JSONObject().put("id", id).put("error", e.message ?: e.toString()))
        } finally {
            asked.remove(id)
            running.remove(id)?.disconnect()
            aborted.remove(id)
        }
    }

    fun abort(id: Int) {
        if (id !in asked) return
        aborted.add(id)
        val c = running[id] ?: return // stops itself before it connects
        UncliApp.io.execute(c::disconnect) // closes a socket: not on the screen's thread
    }

    /** The pages were opened afresh: nothing waits for these any more. */
    fun abortAll() = asked.forEach(::abort)

    private fun run(id: Int, ask: JSONObject) {
        val pc = store.byKey(ask.getString("pc")) ?: throw IOException("no such PC")
        val path = ask.getString("path")
        val method = ask.getString("method")
        if (!allowed(method, path)) throw IOException("not a request the pages make")
        val c = URL(pc.base + path).openConnection() as HttpURLConnection
        running[id] = c
        if (id in aborted) return
        c.requestMethod = method
        c.instanceFollowRedirects = false
        c.useCaches = false
        c.connectTimeout = PcApi.CONNECT_MS
        // The PC pings its event stream every 20 s; a call (a summary, say) may take minutes.
        c.readTimeout = if (path.startsWith("/events")) 60_000 else 10 * 60_000
        val headers = ask.optJSONObject("headers") ?: JSONObject()
        headers.keys().forEach { if (it.lowercase() in PASSED) c.setRequestProperty(it, headers.getString(it)) }
        c.setRequestProperty("Authorization", "Bearer ${pc.token}")
        if (method == "POST") {
            val body = Base64.decode(ask.optString("body"), Base64.DEFAULT)
            c.doOutput = true
            c.setFixedLengthStreamingMode(body.size)
            c.outputStream.use { it.write(body) }
        }
        val status = c.responseCode
        val head = JSONObject().put("Content-Type", c.contentType ?: "")
        reply(JSONObject().put("id", id).put("head", JSONObject().put("status", status).put("headers", head)))
        (if (status < 400) c.inputStream else c.errorStream)?.use { body ->
            val buf = ByteArray(32 * 1024)
            while (true) {
                val n = body.read(buf)
                if (n < 0) break
                reply(JSONObject().put("id", id).put("chunk", Base64.encodeToString(buf, 0, n, Base64.NO_WRAP)))
            }
        }
        reply(JSONObject().put("id", id).put("end", true))
    }

    companion object {
        private val PASSED = setOf("content-type", "last-event-id")
        private val PATHS = mapOf("POST" to setOf("/rpc", "/upload"), "GET" to setOf("/events", "/version"))

        fun allowed(method: String, path: String): Boolean = path.substringBefore('?') in PATHS[method].orEmpty()
    }
}
