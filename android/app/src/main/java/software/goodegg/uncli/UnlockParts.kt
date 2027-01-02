package software.goodegg.uncli

import java.net.URI
import java.nio.ByteBuffer
import java.security.MessageDigest
import java.util.Base64
import java.util.UUID

/**
 * What a PC checks when this phone unlocks (decision 0057, unlock.go in
 * internal/remote): the same parts a browser's WebAuthn gives it, for the
 * PC's own address. The PC asks for the key apart, so it isn't repeated in
 * authData. UnlockPartsTest and the PC's own TestUnlockFromTheAndroidApp
 * hold the two together.
 */
class UnlockParts(private val pc: Pc, challenge: String, setUp: Boolean) {
    /** The key's name at the PC: this pairing's own id. */
    private val id: ByteArray = UUID.fromString(pc.id).let {
        ByteBuffer.allocate(16).putLong(it.mostSignificantBits).putLong(it.leastSignificantBits).array()
    }
    val credential: String = text(id)
    val clientData: ByteArray
    val authData: ByteArray

    init {
        require(CHALLENGE.matches(challenge)) { "not a challenge" }
        val kind = if (setUp) "webauthn.create" else "webauthn.get"
        clientData = """{"type":"$kind","challenge":"$challenge","origin":"${pc.base}","crossOrigin":false}""".toByteArray()
        val flags = PRESENT or VERIFIED or (if (setUp) HAS_KEY else 0)
        val head = sha256(hostOf(pc).toByteArray()) + flags.toByte() + ByteArray(4) // no count of uses
        authData = if (setUp) head + ByteArray(16) + byteArrayOf(0, id.size.toByte()) + id else head
    }

    /** What the key signs. */
    val signed: ByteArray get() = authData + sha256(clientData)

    companion object {
        private const val PRESENT = 0x01
        private const val VERIFIED = 0x04
        private const val HAS_KEY = 0x40
        private val CHALLENGE = Regex("[A-Za-z0-9_-]{1,128}")

        fun hostOf(pc: Pc): String = URI(pc.base).host.lowercase()

        fun text(b: ByteArray): String = Base64.getUrlEncoder().withoutPadding().encodeToString(b)

        private fun sha256(b: ByteArray) = MessageDigest.getInstance("SHA-256").digest(b)
    }
}
