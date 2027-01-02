package software.goodegg.uncli

/**
 * What the pages may load: their own scripts, and pictures, media and
 * frames from the paired PCs. Nothing else, so markup that slipped into an
 * answer can't send anything anywhere (as the phone app's, pwaCSP in
 * internal/remote/pwa.go).
 */
fun pagePolicy(pcs: List<String>): String {
    val from = (listOf("'self'") + pcs).joinToString(" ")
    return listOf(
        "default-src 'self'",
        "script-src 'self' 'wasm-unsafe-eval'",
        "style-src 'self' 'unsafe-inline'",
        "img-src $from data: blob:",
        "media-src $from data: blob:",
        "font-src 'self' data:",
        "connect-src 'self'",
        "frame-src $from data: blob:",
        "object-src 'none'",
        "base-uri 'none'",
        "form-action 'self'",
    ).joinToString("; ")
}

/** The last part of a path on a PC (either slash), or null for none. */
fun fileName(path: String?): String? =
    path?.substringAfterLast('/')?.substringAfterLast('\\')?.trim()?.takeIf { it.isNotEmpty() && it != "." && it != ".." }
