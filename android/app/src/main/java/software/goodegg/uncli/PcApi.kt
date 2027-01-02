package software.goodegg.uncli

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONArray
import org.json.JSONObject
import org.json.JSONTokener

/** The calls the app itself makes to a PC's UNCLI; all of them block. */
object PcApi {
    private const val PAIR_LIFE_MS = 5 * 60_000L
    private const val RETRY_MS = 2_000L
    const val CONNECT_MS = 15_000

    class Denied : IOException()
    class Cancelled : IOException()

    /** Asks to pair, then waits for Allow on the PC: the device's token. */
    fun pair(link: PairLink, device: String, cancelled: () -> Boolean): String {
        val (code, asked) = post("${link.base}/pair/request", JSONObject().put("code", link.code).put("name", device))
        if (code != 200) throw IOException(asked.optString("error", "HTTP $code"))
        val claim = JSONObject().put("id", asked.getString("id")).put("claim", asked.getString("claim"))
        val end = System.currentTimeMillis() + PAIR_LIFE_MS
        while (true) {
            if (cancelled()) throw Cancelled()
            val (status, body) = try {
                post("${link.base}/pair/claim", claim)
            } catch (e: IOException) {
                if (System.currentTimeMillis() > end) throw e
                Thread.sleep(RETRY_MS)
                continue
            }
            when (status) {
                200 -> return body.getString("token")
                202 -> if (System.currentTimeMillis() > end) throw IOException(body.optString("error"))
                403 -> throw Denied()
                else -> throw IOException(body.optString("error", "HTTP $status"))
            }
        }
    }

    fun pushKey(pc: Pc): String = rpc(pc, "PushKey") as String

    fun subscribe(pc: Pc, endpoint: String, p256dh: String, auth: String) {
        val keys = JSONObject().put("p256dh", p256dh).put("auth", auth)
        rpc(pc, "PushSubscribe", JSONObject().put("endpoint", endpoint).put("keys", keys))
    }

    fun unsubscribe(pc: Pc) {
        rpc(pc, "PushUnsubscribe")
    }

    /** This phone leaves the PC's list of devices. */
    fun unpair(pc: Pc) {
        rpc(pc, "Unpair")
    }

    private fun rpc(pc: Pc, method: String, vararg params: Any): Any? {
        val req = JSONObject().put("jsonrpc", "2.0").put("id", 1).put("method", method).put("params", JSONArray(params.toList()))
        val (code, res) = post("${pc.base}/rpc", req, pc.token)
        res.optJSONObject("error")?.let { throw IOException(it.optString("message")) }
        if (code != 200) throw IOException(res.optString("error", "HTTP $code"))
        return res.opt("result")
    }

    private fun post(url: String, body: JSONObject, token: String? = null): Pair<Int, JSONObject> {
        val c = URL(url).openConnection() as HttpURLConnection
        try {
            c.requestMethod = "POST"
            c.instanceFollowRedirects = false // the token goes to this PC only
            c.connectTimeout = CONNECT_MS
            c.readTimeout = 60_000
            c.doOutput = true
            c.setRequestProperty("Content-Type", "application/json")
            if (token != null) c.setRequestProperty("Authorization", "Bearer $token")
            c.outputStream.use { it.write(body.toString().toByteArray()) }
            val code = c.responseCode
            val text = (if (code < 400) c.inputStream else c.errorStream)?.use { it.readBytes().decodeToString() } ?: ""
            return code to (runCatching { JSONTokener(text).nextValue() }.getOrNull() as? JSONObject ?: JSONObject())
        } finally {
            c.disconnect()
        }
    }
}
