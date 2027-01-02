package software.goodegg.uncli

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import org.json.JSONArray
import org.json.JSONObject

/** A paired PC. key (its host and port) names it in the pages; id names its push registration. */
data class Pc(
    val id: String,
    val key: String,
    val name: String,
    val base: String,
    val device: String,
    val token: String,
    val push: Boolean = false,
)

/** The paired PCs, in the app's private storage, each token under a key in Android's keystore. */
class PcStore private constructor(context: Context) {
    private val prefs = context.getSharedPreferences("pcs", Context.MODE_PRIVATE)
    private val cipherKey: SecretKey by lazy(::loadKey)
    private var list: List<Pc> = read()

    @Synchronized fun all(): List<Pc> = list

    fun byKey(key: String): Pc? = all().find { it.key == key }

    fun byId(id: String): Pc? = all().find { it.id == id }

    /** Adds a PC, or replaces the one at the same address. */
    @Synchronized fun put(pc: Pc) = save(list.filter { it.key != pc.key } + pc)

    @Synchronized fun change(key: String, edit: (Pc) -> Pc) = save(list.map { if (it.key == key) edit(it) else it })

    @Synchronized fun remove(key: String) = save(list.filter { it.key != key })

    private fun save(next: List<Pc>) {
        list = next
        val out = JSONArray()
        next.forEach {
            out.put(
                JSONObject().put("id", it.id).put("key", it.key).put("name", it.name).put("base", it.base)
                    .put("device", it.device).put("token", seal(it.token)).put("push", it.push),
            )
        }
        prefs.edit().putString("pcs", out.toString()).commit()
    }

    private fun read(): List<Pc> {
        val a = JSONArray(prefs.getString("pcs", "[]"))
        return (0 until a.length()).map(a::getJSONObject).mapNotNull {
            // A token the keystore can no longer open is a PC to pair again.
            val token = runCatching { open(it.getString("token")) }.getOrNull() ?: return@mapNotNull null
            Pc(
                it.getString("id"), it.getString("key"), it.getString("name"), it.getString("base"),
                it.getString("device"), token, it.optBoolean("push"),
            )
        }
    }

    private fun seal(text: String): String {
        val c = Cipher.getInstance(CIPHER).apply { init(Cipher.ENCRYPT_MODE, cipherKey) }
        return Base64.encodeToString(c.iv + c.doFinal(text.toByteArray()), Base64.NO_WRAP)
    }

    private fun open(sealed: String): String {
        val b = Base64.decode(sealed, Base64.NO_WRAP)
        val c = Cipher.getInstance(CIPHER)
        c.init(Cipher.DECRYPT_MODE, cipherKey, GCMParameterSpec(128, b, 0, IV_SIZE))
        return String(c.doFinal(b, IV_SIZE, b.size - IV_SIZE))
    }

    private fun loadKey(): SecretKey {
        val store = KeyStore.getInstance(KEYSTORE).apply { load(null) }
        (store.getKey(KEY_NAME, null) as? SecretKey)?.let { return it }
        val spec = KeyGenParameterSpec.Builder(KEY_NAME, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE).apply { init(spec) }.generateKey()
    }

    companion object {
        private const val KEYSTORE = "AndroidKeyStore"
        private const val KEY_NAME = "tokens"
        private const val CIPHER = "AES/GCM/NoPadding"
        private const val IV_SIZE = 12

        @Volatile private var one: PcStore? = null

        fun get(context: Context): PcStore =
            one ?: synchronized(this) { one ?: PcStore(context.applicationContext).also { one = it } }
    }
}
