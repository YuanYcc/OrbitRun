// SPDX-License-Identifier: AGPL-3.0-only
package dev.soundingline.client

import android.os.Bundle
import android.widget.Button
import android.widget.EditText
import android.widget.TextView
import androidx.appcompat.app.AppCompatActivity
import java.util.concurrent.Executors

class MainActivity : AppCompatActivity() {
    private val pool = Executors.newSingleThreadExecutor()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)
        val server = findViewById<EditText>(R.id.server)
        val username = findViewById<EditText>(R.id.username)
        val password = findViewById<EditText>(R.id.password)
        val reset = findViewById<TextView>(R.id.reset)
        val verdict = findViewById<TextView>(R.id.verdict)
        val updated = findViewById<TextView>(R.id.updated)
        val agents = findViewById<TextView>(R.id.agents)
        findViewById<Button>(R.id.refresh).setOnClickListener {
            val base = server.text.toString()
            val user = username.text.toString()
            val pass = password.text.toString()
            pool.execute {
                val view = try {
                    QuotaClient.parse(QuotaClient.fetch(base, user, pass, null))
                } catch (err: Exception) {
                    QuotaView("Reset: unknown", "Will it last: unknown — ${err.message}", "Last updated: unknown")
                }
                val agentText = try {
                    QuotaClient.fetchAgents(base, user, pass)
                } catch (err: Exception) {
                    "Agents: unknown — ${err.message}"
                }
                runOnUiThread {
                    reset.text = view.reset
                    verdict.text = view.verdict
                    updated.text = view.updated
                    agents.text = agentText
                }
            }
        }
    }
}
