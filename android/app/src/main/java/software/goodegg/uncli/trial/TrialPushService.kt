package software.goodegg.uncli.trial

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.net.Uri
import android.os.PowerManager
import org.json.JSONException
import org.json.JSONObject
import org.unifiedpush.android.connector.FailedReason
import org.unifiedpush.android.connector.PushService
import org.unifiedpush.android.connector.data.PushEndpoint
import org.unifiedpush.android.connector.data.PushMessage

/** What the push service says, for each PC (the instance is the PC's id). */
class TrialPushService : PushService() {
    private val store get() = Store.get(this)

    override fun onNewEndpoint(endpoint: PushEndpoint, instance: String) {
        val pc = store.pc(instance) ?: return
        val keys = endpoint.pubKeySet
        if (keys == null) {
            store.setState(instance, PushState.FAILED, getString(R.string.no_service))
            return
        }
        store.setState(instance, PushState.SENDING)
        TrialApp.io.execute {
            try {
                UncliApi.subscribe(pc, endpoint.url, keys.pubKey, keys.auth)
                store.setState(instance, PushState.ON)
            } catch (e: Exception) {
                store.setState(instance, PushState.FAILED, e.message ?: e.toString())
            }
        }
    }

    override fun onMessage(message: PushMessage, instance: String) {
        val pc = store.pc(instance) ?: return
        val note = if (!message.decrypted) null else try {
            JSONObject(message.content.decodeToString())
        } catch (_: JSONException) {
            null
        }
        val title = note?.optString("title") ?: getString(R.string.undecryptable)
        store.arrived(Arrival(System.currentTimeMillis(), pc.name, title, phoneState()))
        show(pc, title, note)
    }

    override fun onRegistrationFailed(reason: FailedReason, instance: String) =
        store.setState(instance, PushState.FAILED, reason.name)

    override fun onUnregistered(instance: String) =
        store.setState(instance, PushState.FAILED, getString(R.string.no_service))

    /** What the phone was doing, which is what the trial measures. */
    private fun phoneState(): String {
        val power = getSystemService(PowerManager::class.java)
        return getString(
            when {
                power.isDeviceIdleMode -> R.string.asleep
                !power.isInteractive -> R.string.screen_off
                else -> R.string.screen_on
            },
        )
    }

    /** Named after its PC; a newer note about a session replaces the older. */
    private fun show(pc: Pc, title: String, note: JSONObject?) {
        val session = note?.optString("session").orEmpty()
        val url = Uri.parse("${pc.base}/m/" + if (session.isEmpty()) "" else "#s=${Uri.encode(session)}")
        val tag = "${pc.id}/${note?.optString("tag").orEmpty()}"
        val open = PendingIntent.getActivity(
            this, tag.hashCode(), Intent(Intent.ACTION_VIEW, url),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val body = note?.optString("body").orEmpty()
        getSystemService(NotificationManager::class.java).notify(
            tag, 0,
            Notification.Builder(this, TrialApp.CHANNEL)
                .setSmallIcon(R.drawable.ic_note)
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(Notification.BigTextStyle().bigText(body))
                .setSubText(pc.name)
                .setContentIntent(open)
                .setAutoCancel(true)
                .build(),
        )
    }
}
