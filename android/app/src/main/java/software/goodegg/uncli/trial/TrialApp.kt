package software.goodegg.uncli.trial

import android.app.Application
import android.app.NotificationChannel
import android.app.NotificationManager
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

class TrialApp : Application() {
    override fun onCreate() {
        super.onCreate()
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.channel), NotificationManager.IMPORTANCE_HIGH),
        )
    }

    companion object {
        const val CHANNEL = "sessions"

        /** Network calls; they outlive the screen that started them. */
        val io: ExecutorService = Executors.newCachedThreadPool()
    }
}
