package software.goodegg.uncli.trial

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PairLinkTest {
    @Test
    fun readsALink() = assertEquals(
        PairLink("https://pc.example.ts.net:9871", "pc.example.ts.net", "K7QWM3XRP2"),
        PairLink.parse(" https://pc.example.ts.net:9871/m/#pair=k7qwm3xrp2\n"),
    )

    @Test
    fun refusesAnythingElse() {
        listOf(
            "", "K7QWM3XRP2", "http://pc.example.ts.net/m/#pair=K7QWM3XRP2", "https://pc.example.ts.net/m/",
            "https://pc.example.ts.net/m/?pair=K7QWM3XRP2", "https://a@pc.example.ts.net/m/#pair=K7QWM3XRP2", "not a link",
        ).forEach { assertNull(it, PairLink.parse(it)) }
    }
}
