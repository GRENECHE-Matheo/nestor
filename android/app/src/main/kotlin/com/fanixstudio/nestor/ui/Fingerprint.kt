package com.fanixstudio.nestor.ui

import android.app.Activity
import android.app.KeyguardManager
import android.content.Context
import android.hardware.biometrics.BiometricManager.Authenticators.BIOMETRIC_WEAK
import android.hardware.biometrics.BiometricManager.Authenticators.DEVICE_CREDENTIAL
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import com.fanixstudio.nestor.R
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlin.coroutines.resume

/** Older phones have no screen of their own for this: the option is not offered there. */
fun canAskFingerprint() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.R

fun hasScreenLock(context: Context) = context.getSystemService(KeyguardManager::class.java).isDeviceSecure

/** Asks for the fingerprint, the face or the code of the phone. */
suspend fun confirmItsYou(activity: Activity): Boolean {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R || !hasScreenLock(activity)) return true
    return suspendCancellableCoroutine { continuation ->
        val cancel = CancellationSignal()
        continuation.invokeOnCancellation { cancel.cancel() }
        val prompt =
            BiometricPrompt.Builder(activity)
                .setTitle(activity.getString(R.string.confirm_its_you))
                .setAllowedAuthenticators(BIOMETRIC_WEAK or DEVICE_CREDENTIAL)
                .build()
        prompt.authenticate(
            cancel,
            activity.mainExecutor,
            object : BiometricPrompt.AuthenticationCallback() {
                override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) = continuation.resume(true)

                override fun onAuthenticationError(errorCode: Int, errString: CharSequence) = continuation.resume(false)
            },
        )
    }
}
