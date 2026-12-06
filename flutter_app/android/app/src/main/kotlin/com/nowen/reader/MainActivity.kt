package com.nowen.reader

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import com.ryanheise.audioservice.AudioServiceActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.MethodChannel

/**
 * 听书需要 audio_service 的前台服务与界面共用同一个 FlutterEngine，
 * 因此继承 [AudioServiceActivity]（它会提供缓存的引擎）。
 */
class MainActivity : AudioServiceActivity() {
    private var permissions: MethodChannel? = null
    private var pendingNotificationRequest: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        // The engine outlives this activity while audio plays in the background,
        // so the TTS bridge follows the engine rather than the activity.
        if (readerTtsEngine !== flutterEngine) {
            readerTts?.close()
            readerTts = ReaderTtsBridge(applicationContext, flutterEngine.dartExecutor.binaryMessenger)
            readerTtsEngine = flutterEngine
        }
        permissions = MethodChannel(
            flutterEngine.dartExecutor.binaryMessenger,
            "com.nowen.reader/permissions"
        ).also { channel ->
            channel.setMethodCallHandler { call, result ->
                when (call.method) {
                    "requestNotifications" -> requestNotifications(result)
                    else -> result.notImplemented()
                }
            }
        }
    }

    private fun requestNotifications(result: MethodChannel.Result) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
        ) {
            result.success(true)
            return
        }
        if (pendingNotificationRequest != null) {
            result.success(false)
            return
        }
        pendingNotificationRequest = result
        requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQUEST_NOTIFICATIONS)
    }

    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode != REQUEST_NOTIFICATIONS) return
        pendingNotificationRequest?.success(
            grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED
        )
        pendingNotificationRequest = null
    }

    override fun cleanUpFlutterEngine(flutterEngine: FlutterEngine) {
        permissions?.setMethodCallHandler(null)
        permissions = null
        pendingNotificationRequest?.success(false)
        pendingNotificationRequest = null
        if (shouldDestroyEngineWithHost() && readerTtsEngine === flutterEngine) {
            readerTts?.close()
            readerTts = null
            readerTtsEngine = null
        }
        super.cleanUpFlutterEngine(flutterEngine)
    }

    companion object {
        private const val REQUEST_NOTIFICATIONS = 4201

        // audio_service already keeps this engine alive for the whole process.
        private var readerTts: ReaderTtsBridge? = null
        private var readerTtsEngine: FlutterEngine? = null
    }
}
