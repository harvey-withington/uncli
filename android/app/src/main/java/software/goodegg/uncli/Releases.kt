package software.goodegg.uncli

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONArray
import org.json.JSONObject

/** UNCLI's releases on GitHub, for the pages to see whether this app has a newer one (src/native/appupdate.ts). */
object Releases {
    private const val LIST = "https://api.github.com/repos/harvey-withington/uncli/releases?per_page=20"

    /** Each one's tag and files. Blocks. */
    fun list(): JSONArray {
        val c = URL(LIST).openConnection() as HttpURLConnection
        try {
            c.connectTimeout = PcApi.CONNECT_MS
            c.readTimeout = PcApi.CONNECT_MS
            c.setRequestProperty("Accept", "application/vnd.github+json")
            c.setRequestProperty("User-Agent", "uncli-android")
            if (c.responseCode != 200) throw IOException("HTTP ${c.responseCode}")
            val all = JSONArray(c.inputStream.use { it.readBytes().decodeToString() })
            return JSONArray((0 until all.length()).map(all::getJSONObject).filter { !it.optBoolean("draft") }.map(::brief))
        } finally {
            c.disconnect()
        }
    }

    private fun brief(r: JSONObject): JSONObject {
        val assets = r.getJSONArray("assets")
        val files = (0 until assets.length()).map(assets::getJSONObject).map {
            JSONObject().put("name", it.getString("name")).put("url", it.getString("browser_download_url"))
        }
        return JSONObject().put("tag", r.getString("tag_name")).put("files", JSONArray(files))
    }
}
