package com.ytsoundcutter.app

import android.content.Context
import android.util.Log
import com.yausername.ffmpeg.FFmpeg
import com.yausername.youtubedl_android.YoutubeDL
import java.io.File
import java.io.IOException
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.ServerSocket
import java.net.URL

class Server(private val context: Context, private val onStatus: (String) -> Unit) {
    var baseUrl = ""
        private set

    @Volatile
    var ready = false
        private set

    private var process: Process? = null
    private val lastLines = ArrayDeque<String>()

    fun start() {
        val base = File(context.noBackupFilesDir, YoutubeDL.baseName)
        val firstRun = !File(base, "packages/ffmpeg").exists()
        onStatus(context.getString(if (firstRun) R.string.first_run else R.string.preparing))
        YoutubeDL.getInstance().init(context)
        FFmpeg.getInstance().init(context)

        onStatus(context.getString(R.string.starting))
        val port = ServerSocket(0, 1, InetAddress.getByName("127.0.0.1")).use { it.localPort }
        baseUrl = "http://127.0.0.1:$port"

        val native = context.applicationInfo.nativeLibraryDir
        val python = File(base, "packages/python/usr")
        val ffmpegLibs = File(base, "packages/ffmpeg/usr/lib")
        val builder = ProcessBuilder(
            "$native/libytcutter.so", "--android",
            "--port", port.toString(),
            "--data", File(context.filesDir, "ytc").path,
        )
        builder.environment().apply {
            put("YTDLP_PYTHON", "$native/libpython.so")
            put("YTDLP_SEED", File(base, "${YoutubeDL.ytdlpDirName}/${YoutubeDL.ytdlpBin}").path)
            put("YTDLP_JS_RUNTIMES", "quickjs:$native/libqjs.so")
            put("YTDLP_REMOTE_COMPONENTS", "ejs:github")
            put("FFMPEG_PATH", "$native/libffmpeg.so")
            put("LD_LIBRARY_PATH", "${python.path}/lib:${ffmpegLibs.path}")
            put("SSL_CERT_FILE", "${python.path}/etc/tls/cert.pem")
            put("PYTHONHOME", python.path)
            put("HOME", python.path)
            put("TMPDIR", context.cacheDir.path)
            put("PATH", (System.getenv("PATH") ?: "/system/bin") + ":" + native)
        }
        builder.redirectErrorStream(true)
        val p = builder.start()
        process = p
        Thread({
            p.inputStream.bufferedReader().forEachLine { line ->
                Log.i(TAG, line)
                synchronized(lastLines) {
                    lastLines.addLast(line)
                    if (lastLines.size > 8) lastLines.removeFirst()
                }
            }
        }, "server-log").start()

        val deadline = System.currentTimeMillis() + 60_000
        while (System.currentTimeMillis() < deadline) {
            if (!p.isAlive) {
                val tail = synchronized(lastLines) { lastLines.joinToString("\n") }
                throw IllegalStateException("сервер завершился (код ${p.exitValue()})\n$tail")
            }
            if (ping()) {
                ready = true
                return
            }
            Thread.sleep(200)
        }
        throw IllegalStateException("сервер не ответил за минуту")
    }

    private fun ping(): Boolean = try {
        val c = URL("$baseUrl/api/config").openConnection() as HttpURLConnection
        c.connectTimeout = 1000
        c.readTimeout = 2000
        val ok = c.responseCode == 200
        c.disconnect()
        ok
    } catch (e: IOException) {
        false
    }

    fun stop() {
        process?.let {
            try {
                it.outputStream.close()
            } catch (_: IOException) {
            }
            it.destroy()
        }
        process = null
    }

    companion object {
        const val TAG = "ytcutter"
    }
}
