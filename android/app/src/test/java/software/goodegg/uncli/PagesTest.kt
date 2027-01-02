package software.goodegg.uncli

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PagesTest {
    @Test
    fun pagesLoadOnlyFromThePairedPcs() {
        val policy = pagePolicy(listOf("https://pc.example.ts.net:9871"))
        assertTrue(policy.contains("img-src 'self' https://pc.example.ts.net:9871 data: blob:"))
        assertTrue(policy.contains("connect-src 'self';"))
        assertFalse(policy.contains("https:;") || policy.contains("https: "))
    }

    @Test
    fun pagesAskOnlyForWhatTheyUse() {
        assertTrue(PageRequests.allowed("POST", "/rpc"))
        assertTrue(PageRequests.allowed("POST", "/upload?name=a.png"))
        assertTrue(PageRequests.allowed("GET", "/events?trace=tail"))
        listOf("GET" to "/rpc", "POST" to "/pair/request", "GET" to "@evil.example/", "GET" to ".evil.example/events", "PUT" to "/rpc")
            .forEach { (method, path) -> assertFalse("$method $path", PageRequests.allowed(method, path)) }
    }

    @Test
    fun namesADownloadByItsLastPart() {
        assertEquals("app.apk", fileName("C:\\code\\build\\app.apk"))
        assertEquals("a.txt", fileName("docs/a.txt"))
        listOf(null, "", "..", "docs/").forEach { assertNull(fileName(it)) }
    }
}
