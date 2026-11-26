package com.ytsoundcutter.app

import android.app.Activity
import android.content.ContentValues
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.Environment
import android.provider.MediaStore
import android.util.Log
import android.view.View
import android.webkit.URLUtil
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.TextView
import android.widget.Toast
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLDecoder

class MainActivity : Activity() {
    private lateinit var web: WebView
    private lateinit var splash: View
    private lateinit var status: TextView
    private var server: Server? = null
    private var pendingUrl: String? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)
        web = findViewById(R.id.web)
        splash = findViewById(R.id.splash)
        status = findViewById(R.id.status)
        setupWebView()
        pendingUrl = sharedUrl(intent)
        Thread(::startServer, "server-start").start()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val url = sharedUrl(intent) ?: return
        if (server?.ready == true) {
            web.evaluateJavascript("window.ytcOpen && window.ytcOpen(${JSONObject.quote(url)})", null)
        } else {
            pendingUrl = url
        }
    }

    private fun startServer() {
        try {
            val s = Server(applicationContext) { msg -> runOnUiThread { status.text = msg } }
            server = s
            s.start()
            runOnUiThread {
                val shared = pendingUrl
                pendingUrl = null
                web.loadUrl(s.baseUrl + if (shared != null) "/?url=" + Uri.encode(shared) else "/")
                web.visibility = View.VISIBLE
                splash.visibility = View.GONE
            }
        } catch (e: Exception) {
            Log.e(Server.TAG, "не удалось запустить сервер", e)
            runOnUiThread {
                findViewById<View>(R.id.progress).visibility = View.GONE
                status.text = getString(R.string.failed, e.message ?: e.toString())
            }
        }
    }

    private fun setupWebView() {
        web.settings.apply {
            javaScriptEnabled = true
            domStorageEnabled = true
            mediaPlaybackRequiresUserGesture = false
        }
        web.webChromeClient = WebChromeClient()
        web.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                if (!request.isForMainFrame || request.url.host == "127.0.0.1") return false
                try {
                    startActivity(Intent(Intent.ACTION_VIEW, request.url))
                } catch (_: Exception) {
                }
                return true
            }
        }
        web.setDownloadListener { url, _, disposition, mime, _ ->
            Thread({ saveDownload(url, disposition, mime) }, "download").start()
        }
    }

    private fun saveDownload(url: String, disposition: String?, mime: String?) {
        try {
            val name = fileName(disposition) ?: URLUtil.guessFileName(url, disposition, mime)
            val folder = getString(R.string.app_name)
            val conn = URL(url).openConnection() as HttpURLConnection
            val values = ContentValues().apply {
                put(MediaStore.MediaColumns.DISPLAY_NAME, name)
                put(MediaStore.MediaColumns.MIME_TYPE, mime ?: conn.contentType)
                put(MediaStore.MediaColumns.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/" + folder)
                put(MediaStore.MediaColumns.IS_PENDING, 1)
            }
            val uri = contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                ?: error("нет доступа к папке «Загрузки»")
            try {
                contentResolver.openOutputStream(uri)!!.use { out -> conn.inputStream.use { it.copyTo(out) } }
            } catch (e: Exception) {
                contentResolver.delete(uri, null, null)
                throw e
            } finally {
                conn.disconnect()
            }
            values.clear()
            values.put(MediaStore.MediaColumns.IS_PENDING, 0)
            contentResolver.update(uri, values, null, null)
            toast(getString(R.string.saved, "$folder/$name"))
        } catch (e: Exception) {
            Log.e(Server.TAG, "не удалось сохранить файл", e)
            toast(getString(R.string.save_failed, e.message ?: e.toString()))
        }
    }

    private fun fileName(disposition: String?): String? {
        if (disposition == null) return null
        Regex("filename\\*=utf-8''([^;]+)", RegexOption.IGNORE_CASE).find(disposition)?.let {
            return URLDecoder.decode(it.groupValues[1], "UTF-8")
        }
        return Regex("filename=\"?([^\";]+)\"?").find(disposition)?.groupValues?.get(1)
    }

    private fun sharedUrl(intent: Intent?): String? {
        if (intent?.action != Intent.ACTION_SEND) return null
        val text = intent.getStringExtra(Intent.EXTRA_TEXT) ?: return null
        return Regex("https?://\\S+").find(text)?.value
    }

    private fun toast(text: String) = runOnUiThread { Toast.makeText(this, text, Toast.LENGTH_LONG).show() }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        if (web.canGoBack()) web.goBack() else super.onBackPressed()
    }

    override fun onDestroy() {
        server?.stop()
        web.destroy()
        super.onDestroy()
    }
}
