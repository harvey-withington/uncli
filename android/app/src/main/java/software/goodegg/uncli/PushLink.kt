package software.goodegg.uncli

import android.content.Context
import java.io.IOException
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ExecutionException
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import org.unifiedpush.android.connector.UnifiedPush

/**
 * Notifications from the paired PCs: standard Web Push through Google Play
 * services, with a registration per PC made with that PC's own key, so
 * there is no Firebase project and nothing between the PC and Google.
 */
object PushLink {
    private const val WAIT_S = 45L
    private val waiting = ConcurrentHashMap<String, CompletableFuture<Unit>>()

    /** Registers for a PC's notifications and waits until the PC has been told. Blocks. */
    fun turnOn(context: Context, pc: Pc) {
        val done = CompletableFuture<Unit>()
        waiting[pc.id] = done
        try {
            register(context, pc)
            done.get(WAIT_S, TimeUnit.SECONDS)
            PcStore.get(context).change(pc.key) { it.copy(push = true) }
        } catch (e: ExecutionException) {
            throw e.cause ?: e
        } catch (_: TimeoutException) {
            throw IOException(context.getString(R.string.push_slow))
        } finally {
            waiting.remove(pc.id)
        }
    }

    /** Registers again those that are on: how an address that changed, or never reached its PC, is put right. */
    fun refresh(context: Context) = PcStore.get(context).all().filter { it.push }.forEach {
        UncliApp.io.execute { runCatching { register(context, it) } }
    }

    fun turnOff(context: Context, pc: Pc) {
        PcStore.get(context).change(pc.key) { it.copy(push = false) }
        UnifiedPush.unregister(context, pc.id)
        PcApi.unsubscribe(pc)
    }

    /** The push service's answer: the PC was told, or why not. */
    fun settle(id: String, error: Exception?) {
        val f = waiting[id] ?: return
        if (error == null) f.complete(Unit) else f.completeExceptionally(error)
    }

    private fun register(context: Context, pc: Pc) {
        // Always the one inside this app, whatever others are installed.
        val own = context.packageName
        if (own !in UnifiedPush.getDistributors(context)) throw IOException(context.getString(R.string.no_service))
        val key = PcApi.pushKey(pc)
        UnifiedPush.saveDistributor(context, own)
        UnifiedPush.register(context, pc.id, pc.name, key)
    }
}
