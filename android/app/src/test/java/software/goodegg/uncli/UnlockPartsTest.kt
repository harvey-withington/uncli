package software.goodegg.uncli

import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

/** The same values are in TestUnlockFromTheAndroidApp (internal/remote), which checks that a PC takes them. */
class UnlockPartsTest {
    private val pc = Pc("00112233-4455-6677-8899-aabbccddeeff", "pc.example.ts.net:9871", "PC", "https://PC.example.ts.net:9871", "Pixel", "token")
    private val host = hex(MessageDigest.getInstance("SHA-256").digest("pc.example.ts.net".toByteArray()))

    private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }

    @Test
    fun setsUpAKey() {
        val p = UnlockParts(pc, "Y2hhbGxlbmdl", setUp = true)
        assertEquals("ABEiM0RVZneImaq7zN3u_w", p.credential)
        assertEquals(
            """{"type":"webauthn.create","challenge":"Y2hhbGxlbmdl","origin":"https://PC.example.ts.net:9871","crossOrigin":false}""",
            String(p.clientData),
        )
        assertEquals(host + "45" + "00000000" + "0".repeat(32) + "0010" + "00112233445566778899aabbccddeeff", hex(p.authData))
    }

    @Test
    fun unlocks() {
        val p = UnlockParts(pc, "Y2hhbGxlbmdl", setUp = false)
        assertEquals(
            """{"type":"webauthn.get","challenge":"Y2hhbGxlbmdl","origin":"https://PC.example.ts.net:9871","crossOrigin":false}""",
            String(p.clientData),
        )
        assertEquals(host + "05" + "00000000", hex(p.authData))
        assertEquals(hex(p.authData) + hex(MessageDigest.getInstance("SHA-256").digest(p.clientData)), hex(p.signed))
    }

    @Test
    fun takesOnlyAChallenge() {
        assertThrows(IllegalArgumentException::class.java) { UnlockParts(pc, """x","origin":"https://other""", setUp = false) }
    }
}
