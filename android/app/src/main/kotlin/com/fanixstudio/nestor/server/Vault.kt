package com.fanixstudio.nestor.server

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import android.util.Log
import androidx.core.content.edit
import okhttp3.HttpUrl.Companion.toHttpUrl
import java.security.GeneralSecurityException
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Keeps the link of this phone. The key Nestor gave is encrypted with a key that never leaves the secure hardware of the
 * phone, and backups skip all of it: copied elsewhere, the file is useless.
 */
class Vault(context: Context) {
    private val file = context.getSharedPreferences("vault", Context.MODE_PRIVATE)

    fun open(): Link? {
        val address = file.getString("address", null) ?: return null
        return try {
            val sealed = Base64.decode(file.getString("key", ""), Base64.NO_WRAP)
            val cipher = Cipher.getInstance(CIPHER)
            cipher.init(Cipher.DECRYPT_MODE, hardwareKey(), GCMParameterSpec(128, sealed, 0, IV_SIZE))
            cipher.updateAAD(address.toByteArray())
            val key = cipher.doFinal(sealed, IV_SIZE, sealed.size - IV_SIZE)
            Link(address.toHttpUrl(), file.getString("id", "")!!, String(key))
        } catch (error: GeneralSecurityException) {
            damaged(error)
        } catch (error: IllegalArgumentException) {
            damaged(error)
        }
    }

    fun keep(link: Link) {
        val address = link.address.toString()
        val cipher = Cipher.getInstance(CIPHER)
        cipher.init(Cipher.ENCRYPT_MODE, hardwareKey())
        // Bound to the address: another one written in the file makes the key unreadable.
        cipher.updateAAD(address.toByteArray())
        val sealed = cipher.iv + cipher.doFinal(link.key.toByteArray())
        file.edit {
            putString("address", address)
            putString("id", link.id)
            putString("key", Base64.encodeToString(sealed, Base64.NO_WRAP))
        }
    }

    fun empty() {
        file.edit { clear() }
        KeyStore.getInstance(STORE).apply { load(null) }.deleteEntry(ALIAS)
    }

    /** The phone lost its own key, after a restoration for example: it has to be linked again. */
    private fun damaged(error: Exception): Link? {
        Log.w("Nestor", "The link of this phone cannot be read any more", error)
        empty()
        return null
    }

    private fun hardwareKey(): SecretKey {
        val store = KeyStore.getInstance(STORE).apply { load(null) }
        (store.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        val made = KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
        made.setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).setKeySize(256)
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, STORE).apply { init(made.build()) }.generateKey()
    }

    private companion object {
        const val STORE = "AndroidKeyStore"
        const val ALIAS = "nestor-link"
        const val CIPHER = "AES/GCM/NoPadding"
        const val IV_SIZE = 12
    }
}
