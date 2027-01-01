package software.goodegg.uncli.trial

import android.content.Context
import org.json.JSONArray
import org.json.JSONObject

enum class PushState { REGISTERING, SENDING, ON, FAILED }

/** A paired PC. Its id is also its push registration's instance. */
data class Pc(
    val id: String,
    val name: String,
    val base: String,
    val token: String,
    val vapid: String,
    val state: PushState = PushState.REGISTERING,
    val error: String = "",
)

data class Arrival(val at: Long, val pc: String, val title: String, val phone: String)

/**
 * The paired PCs and what arrived, in the app's private storage (left out
 * of backups). The real app keeps its tokens under a keystore key.
 */
class Store private constructor(context: Context) {
    private val prefs = context.getSharedPreferences("trial", Context.MODE_PRIVATE)

    /** Called (on any thread) when something changed. */
    @Volatile var onChange: (() -> Unit)? = null

    @Synchronized
    fun pcs(): List<Pc> = array("pcs").map {
        Pc(
            it.getString("id"), it.getString("name"), it.getString("base"), it.getString("token"),
            it.getString("vapid"), PushState.valueOf(it.getString("state")), it.optString("error"),
        )
    }

    fun pc(id: String): Pc? = pcs().find { it.id == id }

    @Synchronized
    fun add(pc: Pc) = savePcs(pcs().filter { it.id != pc.id } + pc)

    @Synchronized
    fun setState(id: String, state: PushState, error: String = "") =
        savePcs(pcs().map { if (it.id == id) it.copy(state = state, error = error) else it })

    @Synchronized
    fun remove(id: String) = savePcs(pcs().filter { it.id != id })

    /** Newest first. */
    @Synchronized
    fun arrivals(): List<Arrival> = array("arrivals").map {
        Arrival(it.getLong("at"), it.getString("pc"), it.getString("title"), it.getString("phone"))
    }

    @Synchronized
    fun arrived(a: Arrival) = saveArrivals((listOf(a) + arrivals()).take(KEEP))

    @Synchronized
    fun clearArrivals() = saveArrivals(emptyList())

    private fun array(key: String): List<JSONObject> {
        val a = JSONArray(prefs.getString(key, "[]"))
        return (0 until a.length()).map(a::getJSONObject)
    }

    private fun savePcs(list: List<Pc>) = save("pcs", list.map {
        JSONObject().put("id", it.id).put("name", it.name).put("base", it.base).put("token", it.token)
            .put("vapid", it.vapid).put("state", it.state.name).put("error", it.error)
    })

    private fun saveArrivals(list: List<Arrival>) = save("arrivals", list.map {
        JSONObject().put("at", it.at).put("pc", it.pc).put("title", it.title).put("phone", it.phone)
    })

    // commit, not apply: a push may be all that woke the process.
    private fun save(key: String, list: List<JSONObject>) {
        prefs.edit().putString(key, JSONArray(list).toString()).commit()
        onChange?.invoke()
    }

    companion object {
        private const val KEEP = 100
        @Volatile private var one: Store? = null

        fun get(context: Context): Store =
            one ?: synchronized(this) { one ?: Store(context.applicationContext).also { one = it } }
    }
}
