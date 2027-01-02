package software.goodegg.uncli

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

class UncliApp : Application() {
    override fun onCreate() {
        super.onCreate()
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.channel), NotificationManager.IMPORTANCE_HIGH),
        )
    }

    companion object {
        const val CHANNEL = "sessions"

        /** Everything that waits on the network; each PC's event stream holds a thread. */
        val io: ExecutorService = Executors.newCachedThreadPool()
    }
}
