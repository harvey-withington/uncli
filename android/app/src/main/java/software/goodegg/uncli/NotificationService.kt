package software.goodegg.uncli

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import java.io.IOException
import org.json.JSONException
import org.json.JSONObject
import org.unifiedpush.android.connector.FailedReason
import org.unifiedpush.android.connector.PushService
import org.unifiedpush.android.connector.data.PushEndpoint
import org.unifiedpush.android.connector.data.PushMessage

/** What the push service says, for each PC (the instance is the PC's id). */
class NotificationService : PushService() {
    private val store get() = PcStore.get(this)

    override fun onNewEndpoint(endpoint: PushEndpoint, instance: String) {
        val pc = store.byId(instance) ?: return
        val keys = endpoint.pubKeySet ?: return PushLink.settle(instance, IOException(getString(R.string.no_service)))
        UncliApp.io.execute {
            try {
                PcApi.subscribe(pc, endpoint.url, keys.pubKey, keys.auth)
                PushLink.settle(instance, null)
            } catch (e: Exception) {
                PushLink.settle(instance, e)
            }
        }
    }

    override fun onMessage(message: PushMessage, instance: String) {
        val pc = store.byId(instance) ?: return
        val note = if (!message.decrypted) null else try {
            JSONObject(message.content.decodeToString())
        } catch (_: JSONException) {
            null
        }
        show(
            pc, note?.optString("title") ?: getString(R.string.unreadable_title),
            note?.optString("body") ?: getString(R.string.unreadable_body),
            note?.optString("session").orEmpty(), note?.optString("tag").orEmpty(),
        )
    }

    override fun onRegistrationFailed(reason: FailedReason, instance: String) =
        PushLink.settle(instance, IOException(reason.name))

    override fun onUnregistered(instance: String) =
        PushLink.settle(instance, IOException(getString(R.string.no_service)))

    /** Named after its PC; a newer note about a session replaces the older. */
    private fun show(pc: Pc, title: String, body: String, session: String, about: String) {
        val tag = "${pc.id}/$about"
        val open = Intent(this, MainActivity::class.java)
            .setAction(MainActivity.ACTION_OPEN)
            .putExtra(MainActivity.EXTRA_SESSION, if (session.isEmpty()) "" else "${pc.key}~$session")
        val tap = PendingIntent.getActivity(
            this, tag.hashCode(), open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        getSystemService(NotificationManager::class.java).notify(
            tag, 0,
            Notification.Builder(this, UncliApp.CHANNEL)
                .setSmallIcon(R.drawable.ic_note)
                .setContentTitle(title)
                .setContentText(body)
                .setStyle(Notification.BigTextStyle().bigText(body))
                .setSubText(pc.name)
                .setContentIntent(tap)
                .setAutoCancel(true)
                .build(),
        )
    }
}
