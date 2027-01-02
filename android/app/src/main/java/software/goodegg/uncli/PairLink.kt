package software.goodegg.uncli

import java.net.URI

/** A PC's pairing link, https://host:port/m/#pair=CODE. */
data class PairLink(val base: String, val host: String, val code: String) {
    /** How its sessions' ids name it: host and port (serverKey in the frontend). */
    val key: String get() = base.removePrefix("https://").removeSuffix(":443").lowercase()

    /** What to call it until it's renamed: the first part of its address. */
    val name: String get() = host.substringBefore('.').uppercase()

    companion object {
        private val CODE = Regex("(?:^|&)pair=([A-Za-z0-9]{4,20})(?:&|$)")

        /** Null for anything else; only https, as the token is sent there. */
        fun parse(text: String): PairLink? {
            val uri = try {
                URI(text.trim())
            } catch (_: java.net.URISyntaxException) {
                return null
            }
            val host = uri.host ?: return null
            if (uri.scheme?.lowercase() != "https" || uri.userInfo != null) return null
            val code = CODE.find(uri.fragment ?: "")?.groupValues?.get(1) ?: return null
            val port = if (uri.port == -1) "" else ":${uri.port}"
            return PairLink("https://$host$port", host, code.uppercase())
        }
    }
}
