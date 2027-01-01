package com.fanixstudio.nestor.ui.link

import android.net.Uri
import com.fanixstudio.nestor.server.serverAddress
import okhttp3.HttpUrl

/** What the QR code of « Mon compte » holds: nestor://link?url=http://192.168.1.50:3552&code=ABCD2345 */
data class Invitation(val address: HttpUrl, val code: String)

private val CODE = Regex("[A-Z0-9]{8}")

/** The letters of a typed code, without the dash or the spaces. */
fun cleanCode(typed: String): String = typed.uppercase().filter { it in 'A'..'Z' || it in '0'..'9' }

fun invitation(link: Uri?): Invitation? {
    if (link?.scheme != "nestor" || link.host != "link" || !link.isHierarchical) return null
    val address = link.getQueryParameter("url")?.takeIf { it.contains("://") }?.let(::serverAddress) ?: return null
    val code = cleanCode(link.getQueryParameter("code").orEmpty()).takeIf { CODE.matches(it) } ?: return null
    return Invitation(address, code)
}
