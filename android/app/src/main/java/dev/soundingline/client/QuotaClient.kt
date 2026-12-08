// SPDX-License-Identifier: AGPL-3.0-only
package dev.soundingline.client

import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URI
import java.util.Base64

data class QuotaView(
    val reset: String,
    val verdict: String,
    val updated: String,
)

object QuotaClient {
    fun allow(raw: String): Boolean {
        val uri = try {
            URI(raw.trim())
        } catch (_: Exception) {
            return false
        }
        val host = uri.host ?: return false
        if (uri.scheme == "https") return true
        if (uri.scheme != "http") return false
        return host == "localhost" || host == "127.0.0.1" || host == "10.0.2.2"
    }

    fun parse(body: String): QuotaView {
        val json = JSONObject(body)
        val reset = if (json.optString("reset") == "known") {
            val seconds = json.optInt("seconds_remaining", -1)
            if (seconds >= 0) "Resets in ${formatSeconds(seconds)}" else "Reset: unknown"
        } else {
            "Reset: unknown"
        }
        val verdict = json.optString("verdict").ifBlank { "unknown" }
        val reason = json.optString("reason")
        val verdictLine = if (reason.isBlank()) "Will it last: $verdict" else "Will it last: $verdict — $reason"
        val updated = json.optString("last_updated").ifBlank { "unknown" }
        return QuotaView(reset, verdictLine, "Last updated: $updated")
    }

    fun fetchAgents(base: String, username: String, password: String): String {
        return request(base, username, password, "/api/v1/agents")
    }

    fun fetch(base: String, username: String, password: String, taskCost: String?): String {
        val query = if (taskCost.isNullOrBlank()) "/api/v1/quota?provider=codex" else "/api/v1/quota?provider=codex&task_cost=$taskCost"
        return request(base, username, password, query)
    }

    private fun request(base: String, username: String, password: String, path: String): String {
        if (!allow(base)) throw IllegalArgumentException("server must be https, or localhost")
        val root = base.trim().trimEnd('/')
        val conn = URI(root + path).toURL().openConnection() as HttpURLConnection
        conn.requestMethod = "GET"
        conn.connectTimeout = 8000
        conn.readTimeout = 8000
        val token = Base64.getEncoder().encodeToString("$username:$password".toByteArray())
        conn.setRequestProperty("Authorization", "Basic $token")
        conn.setRequestProperty("X-Requested-With", "soundingline")
        val code = conn.responseCode
        val stream = if (code in 200..299) conn.inputStream else conn.errorStream
        val text = stream.bufferedReader().readText()
        if (code !in 200..299) throw IllegalStateException("server returned $code")
        return text
    }

    private fun formatSeconds(seconds: Int): String {
        val h = seconds / 3600
        val m = (seconds % 3600) / 60
        return if (h > 0) "${h}h ${m}m" else "${m}m"
    }
}
