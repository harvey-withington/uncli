package software.goodegg.uncli

import android.app.Activity
import android.hardware.biometrics.BiometricManager
import android.hardware.biometrics.BiometricManager.Authenticators.BIOMETRIC_STRONG
import android.hardware.biometrics.BiometricManager.Authenticators.DEVICE_CREDENTIAL
import android.hardware.biometrics.BiometricPrompt
import android.os.Build
import android.os.CancellationSignal
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import androidx.annotation.RequiresApi
import java.io.IOException
import java.security.KeyPairGenerator
import java.security.KeyStore
import java.security.PrivateKey
import java.security.Signature
import java.security.spec.ECGenParameterSpec
import org.json.JSONObject

/**
 * Shows a PC that the phone's owner is there (decision 0057), for a change
 * to who can reach it or what runs on it. Each PC has a key of its own in
 * Android's keystore, which signs once per fingerprint, face or PIN.
 */
class ScreenLock(private val activity: Activity) {
    /**
     * Asks for the owner, then answers the PC's challenge. credential is the
     * key the PC knows, "" to set one up. Called off the screen's thread;
     * done is called on it.
     */
    fun answer(pc: Pc, challenge: String, host: String, credential: String, done: (JSONObject?, String?) -> Unit) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) return fail(done, R.string.unlock_old)
        if (activity.getSystemService(BiometricManager::class.java).canAuthenticate(OWNER) != BiometricManager.BIOMETRIC_SUCCESS) {
            return fail(done, R.string.unlock_none)
        }
        val setUp = credential.isEmpty()
        val parts = UnlockParts(pc, challenge, setUp)
        if (host != UnlockParts.hostOf(pc)) throw IOException("the PC's name has changed")
        if (!setUp && credential != parts.credential) return fail(done, R.string.unlock_lost)
        val publicKey = if (setUp) UnlockParts.text(makeKey(pc)) else null
        val signature = try {
            Signature.getInstance("SHA256withECDSA").apply { initSign(keyOf(pc) ?: return fail(done, R.string.unlock_lost)) }
        } catch (_: KeyPermanentlyInvalidatedException) { // the phone's lock was taken off since
            return fail(done, R.string.unlock_lost)
        }
        activity.runOnUiThread {
            prompt(pc, setUp, signature) { unlocked ->
                if (unlocked == null) return@prompt done(null, activity.getString(R.string.unlock_refused))
                val out = JSONObject().put("credential", parts.credential)
                    .put("clientData", UnlockParts.text(parts.clientData)).put("authData", UnlockParts.text(parts.authData))
                if (publicKey != null) out.put("key", publicKey)
                else out.put("signature", UnlockParts.text(unlocked.run { update(parts.signed); sign() }))
                done(out, null)
            }
        }
    }

    @RequiresApi(Build.VERSION_CODES.R)
    private fun prompt(pc: Pc, setUp: Boolean, signature: Signature, done: (Signature?) -> Unit) {
        val text = activity.getString(R.string.unlock_body, pc.name) +
            if (setUp) "\n\n" + activity.getString(R.string.unlock_first, pc.name) else ""
        BiometricPrompt.Builder(activity)
            .setTitle(activity.getString(R.string.unlock_title))
            .setDescription(text)
            .setAllowedAuthenticators(OWNER)
            .build()
            .authenticate(
                BiometricPrompt.CryptoObject(signature), CancellationSignal(), activity.mainExecutor,
                object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) =
                        done(result.cryptoObject?.signature)

                    override fun onAuthenticationError(code: Int, message: CharSequence?) = done(null)
                },
            )
    }

    private fun fail(done: (JSONObject?, String?) -> Unit, why: Int) = activity.runOnUiThread { done(null, activity.getString(why)) }

    companion object {
        private const val KEYSTORE = "AndroidKeyStore"
        private const val OWNER = BIOMETRIC_STRONG or DEVICE_CREDENTIAL

        private fun nameOf(pc: Pc) = "unlock-${pc.id}"

        private fun keys() = KeyStore.getInstance(KEYSTORE).apply { load(null) }

        private fun keyOf(pc: Pc) = keys().getKey(nameOf(pc), null) as? PrivateKey

        /** A new key, in place of one the PC never took: its public half, DER. */
        @RequiresApi(Build.VERSION_CODES.R)
        private fun makeKey(pc: Pc): ByteArray {
            val spec = KeyGenParameterSpec.Builder(nameOf(pc), KeyProperties.PURPOSE_SIGN)
                .setAlgorithmParameterSpec(ECGenParameterSpec("secp256r1"))
                .setDigests(KeyProperties.DIGEST_SHA256)
                .setUserAuthenticationRequired(true)
                .setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG or KeyProperties.AUTH_DEVICE_CREDENTIAL)
                .build()
            return KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC, KEYSTORE).apply { initialize(spec) }.generateKeyPair().public.encoded
        }

        /** A PC forgotten, or paired again: its key is of no more use. */
        fun forget(pc: Pc) {
            runCatching { keys().deleteEntry(nameOf(pc)) }
        }
    }
}
