package com.nowen.reader

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.MediaPlayer
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.speech.tts.Voice
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import java.io.File
import java.io.IOException
import java.util.Locale

internal class ReaderTtsBridge(context: Context, messenger: BinaryMessenger) {
    private val appContext = context.applicationContext
    private val channel = MethodChannel(messenger, "com.nowen.reader/tts")
    private val handler = Handler(Looper.getMainLooper())
    private val audioManager = appContext.getSystemService(AudioManager::class.java)
    private val audioAttributes = AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_MEDIA)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
        .build()
    private val focusListener = AudioManager.OnAudioFocusChangeListener { change ->
        if (change < 0 && hasFocus) stop()
    }
    private val focusRequest = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
        AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN)
            .setAudioAttributes(audioAttributes)
            .setWillPauseWhenDucked(true)
            .setOnAudioFocusChangeListener(focusListener, handler)
            .build()
    } else {
        null
    }

    private data class Utterance(
        val id: String,
        val result: MethodChannel.Result,
        val audio: File,
        var player: MediaPlayer? = null
    ) {
        fun release() {
            player?.release()
            audio.delete()
        }
    }

    /** 导出到文件的合成任务：由 Dart 侧统一播放器（just_audio）播放。 */
    private data class Export(val id: String, val result: MethodChannel.Result, val file: File)

    private val exportDir = File(appContext.cacheDir, "reader_tts_export")
    private val exports = mutableMapOf<String, Export>()
    private var exportNumber = 0L

    private val engineWaiters = mutableListOf<(TextToSpeech?) -> Unit>()
    private var engine: TextToSpeech? = null
    private var ready = false
    private var closed = false
    private var hasFocus = false
    private var requestNumber = 0L
    private var utterance: Utterance? = null
    private var selectedVoice: Pair<String, String?>? = null

    init {
        channel.setMethodCallHandler(::handle)
        purgeStaleExports()
    }

    private fun handle(call: MethodCall, result: MethodChannel.Result) {
        when (call.method) {
            "voices" -> withEngine(result) { tts ->
                val voices = installedVoices(tts).sortedWith(compareBy({ it.locale.toLanguageTag() }, { it.name }))
                val groups = voices.groupBy { it.locale }
                result.success(groups.values.flatMap { group ->
                    group.mapIndexed { index, voice ->
                        val localeName = voice.locale.getDisplayName()
                        mapOf(
                            "id" to voice.name,
                            "language" to voiceLanguage(voice.locale),
                            "label" to if (group.size == 1) localeName else "$localeName · ${index + 1}"
                        )
                    }
                })
            }
            "speak" -> {
                val text = call.argument<String>("text").orEmpty()
                if (text.isBlank() || text.length > TextToSpeech.getMaxSpeechInputLength()) {
                    result.error("invalid_text", null, null)
                    return
                }
                val number = ++requestNumber
                val language = call.argument<String>("language") ?: "zh-CN"
                val voice = call.argument<String>("voice")
                val rate = call.argument<Double>("rate")?.toFloat() ?: 1f
                withEngine(result) { tts ->
                    if (number != requestNumber) {
                        result.success(false)
                    } else {
                        speak(tts, number.toString(), text, language, voice, rate, result)
                    }
                }
            }
            "stop" -> {
                stop()
                result.success(null)
            }
            "synthesizeToFile" -> {
                val text = call.argument<String>("text").orEmpty()
                if (text.isBlank() || text.length > TextToSpeech.getMaxSpeechInputLength()) {
                    result.error("invalid_text", null, null)
                    return
                }
                val language = call.argument<String>("language") ?: "zh-CN"
                val voice = call.argument<String>("voice")
                withEngine(result) { tts -> export(tts, text, language, voice, result) }
            }
            "cancelExports" -> {
                cancelExports()
                result.success(null)
            }
            else -> result.notImplemented()
        }
    }

    private fun withEngine(result: MethodChannel.Result, action: (TextToSpeech) -> Unit) {
        if (ready) {
            action(checkNotNull(engine))
            return
        }
        engineWaiters.add { tts ->
            if (tts == null) result.error("engine_unavailable", null, null) else action(tts)
        }
        if (engine != null) return
        engine = TextToSpeech(appContext) { status ->
            // Initialization can report failure before the constructor returns.
            handler.post {
                if (closed) return@post
                val tts = checkNotNull(engine)
                ready = status == TextToSpeech.SUCCESS
                if (ready) {
                    tts.setOnUtteranceProgressListener(progress)
                } else {
                    tts.shutdown()
                    engine = null
                }
                completeEngineWaiters(engine)
            }
        }
    }

    private fun completeEngineWaiters(tts: TextToSpeech?) {
        val waiters = engineWaiters.toList()
        engineWaiters.clear()
        waiters.forEach { it(tts) }
    }

    private fun installedVoices(tts: TextToSpeech): List<Voice> =
        tts.voices.orEmpty().filter {
            !it.isNetworkConnectionRequired &&
                TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED !in it.features.orEmpty()
        }

    private fun voiceLanguage(locale: Locale): String = when (locale.language) {
        "cmn", "zho", "chi" -> "zh"
        else -> locale.language
    }

    private fun selectVoice(tts: TextToSpeech, language: String, voice: String?): Boolean {
        val selection = language to voice
        if (selection == selectedVoice) return true
        val locale = Locale.forLanguageTag(language)
        val installed = installedVoices(tts)
        val chosen = installed.firstOrNull { it.name == voice } ?: installed
            .filter { voiceLanguage(it.locale) == locale.language }
            .maxWithOrNull(compareBy<Voice>({ it.locale.country == locale.country }, { it.quality }, { -it.latency }))
        if (chosen == null || tts.setVoice(chosen) != TextToSpeech.SUCCESS) return false
        selectedVoice = selection
        return true
    }

    private fun speak(
        tts: TextToSpeech, id: String, text: String, language: String, voice: String?,
        rate: Float, result: MethodChannel.Result
    ) {
        cancelUtterance()
        if (!selectVoice(tts, language, voice)) {
            releaseFocus()
            result.error("voice_unavailable", language, null)
            return
        }
        if (!acquireFocus()) {
            result.error("audio_focus_unavailable", null, null)
            return
        }
        val audio = try {
            File.createTempFile("reader-speech-", ".wav", appContext.cacheDir)
        } catch (_: IOException) {
            releaseFocus()
            result.error("playback_failed", null, null)
            return
        }
        tts.setSpeechRate(rate)
        utterance = Utterance(id, result, audio)
        if (tts.synthesizeToFile(text, Bundle(), audio, id) != TextToSpeech.SUCCESS) {
            finish(id, "playback_failed")
        }
    }

    /**
     * 合成到 WAV 文件并返回路径（不播放）。语速固定为 1.0：
     * 变速交给统一播放器，这样变速不变调，且同一文件可在不同倍速下复用。
     */
    private fun export(
        tts: TextToSpeech, text: String, language: String, voice: String?,
        result: MethodChannel.Result
    ) {
        if (!selectVoice(tts, language, voice)) {
            result.error("voice_unavailable", language, null)
            return
        }
        val id = "export-${++exportNumber}"
        val file = try {
            exportDir.mkdirs()
            File(exportDir, "$id-${System.currentTimeMillis()}.wav")
        } catch (_: SecurityException) {
            result.error("playback_failed", null, null)
            return
        }
        tts.setSpeechRate(1f)
        exports[id] = Export(id, result, file)
        if (tts.synthesizeToFile(text, Bundle(), file, id) != TextToSpeech.SUCCESS) {
            finishExport(id, "playback_failed")
        }
    }

    private fun finishExport(id: String, error: String? = null, interrupted: Boolean = false) {
        val job = exports.remove(id) ?: return
        when {
            error != null -> {
                job.file.delete()
                job.result.error(error, null, null)
            }
            interrupted || !job.file.isFile || job.file.length() == 0L -> {
                job.file.delete()
                job.result.success(null)
            }
            else -> job.result.success(job.file.absolutePath)
        }
    }

    private fun cancelExports() {
        if (exports.isEmpty()) return
        val jobs = exports.keys.toList()
        engine?.stop()
        jobs.forEach { finishExport(it, interrupted = true) }
    }

    private fun purgeStaleExports() {
        val cutoff = System.currentTimeMillis() - 60 * 60 * 1000L
        exportDir.listFiles()?.forEach { if (it.lastModified() < cutoff) it.delete() }
    }

    private fun playAudio(id: String) {
        val current = utterance?.takeIf { it.id == id } ?: return
        // The app owns the playback track even when a separate TTS app synthesizes the speech.
        try {
            val player = MediaPlayer()
            current.player = player
            player.setAudioAttributes(audioAttributes)
            current.audio.inputStream().use { player.setDataSource(it.fd) }
            player.setOnPreparedListener {
                if (utterance === current) {
                    try {
                        it.start()
                    } catch (_: IllegalStateException) {
                        finish(id, "playback_failed")
                    }
                }
            }
            player.setOnCompletionListener { finish(id) }
            player.setOnErrorListener { _, _, _ ->
                finish(id, "playback_failed")
                true
            }
            player.prepareAsync()
        } catch (_: IOException) {
            finish(id, "playback_failed")
        } catch (_: RuntimeException) {
            finish(id, "playback_failed")
        }
    }

    private val progress = object : UtteranceProgressListener() {
        override fun onStart(utteranceId: String) = Unit
        override fun onDone(utteranceId: String) {
            handler.post {
                if (exports.containsKey(utteranceId)) finishExport(utteranceId) else playAudio(utteranceId)
            }
        }

        @Deprecated("Called by older TTS engines")
        override fun onError(utteranceId: String) = onError(utteranceId, TextToSpeech.ERROR)
        override fun onError(utteranceId: String, errorCode: Int) {
            handler.post {
                if (exports.containsKey(utteranceId)) {
                    if (errorCode == TextToSpeech.ERROR_NOT_INSTALLED_YET) selectedVoice = null
                    finishExport(
                        utteranceId,
                        if (errorCode == TextToSpeech.ERROR_NOT_INSTALLED_YET) "voice_unavailable" else "playback_failed"
                    )
                    return@post
                }
                if (utterance?.id != utteranceId) return@post
                val error = if (errorCode == TextToSpeech.ERROR_NOT_INSTALLED_YET) {
                    selectedVoice = null
                    "voice_unavailable"
                } else {
                    "playback_failed"
                }
                finish(utteranceId, error)
            }
        }

        override fun onStop(utteranceId: String, interrupted: Boolean) {
            handler.post {
                if (exports.containsKey(utteranceId)) {
                    finishExport(utteranceId, interrupted = true)
                } else if (utterance?.id == utteranceId) {
                    stop()
                }
            }
        }
    }

    private fun finish(id: String, error: String? = null) {
        val current = utterance?.takeIf { it.id == id } ?: return
        utterance = null
        current.release()
        if (error == null) {
            current.result.success(true)
        } else {
            engine?.stop()
            releaseFocus()
            current.result.error(error, null, null)
        }
    }

    @Suppress("DEPRECATION")
    private fun acquireFocus(): Boolean {
        if (!hasFocus) {
            val result = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                audioManager.requestAudioFocus(checkNotNull(focusRequest))
            } else {
                audioManager.requestAudioFocus(focusListener, AudioManager.STREAM_MUSIC, AudioManager.AUDIOFOCUS_GAIN)
            }
            hasFocus = result == AudioManager.AUDIOFOCUS_REQUEST_GRANTED
        }
        return hasFocus
    }

    @Suppress("DEPRECATION")
    private fun releaseFocus() {
        if (!hasFocus) return
        hasFocus = false
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            audioManager.abandonAudioFocusRequest(checkNotNull(focusRequest))
        } else {
            audioManager.abandonAudioFocus(focusListener)
        }
    }

    private fun stop() {
        requestNumber++
        cancelUtterance()
        releaseFocus()
    }

    private fun cancelUtterance() {
        val current = utterance ?: return
        utterance = null
        engine?.stop()
        current.release()
        current.result.success(false)
    }

    fun close() {
        closed = true
        channel.setMethodCallHandler(null)
        cancelExports()
        stop()
        engine?.shutdown()
        engine = null
        ready = false
        completeEngineWaiters(null)
    }
}
