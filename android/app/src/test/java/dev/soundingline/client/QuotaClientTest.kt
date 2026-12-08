// SPDX-License-Identifier: AGPL-3.0-only
package dev.soundingline.client

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class QuotaClientTest {
    @Test
    fun httpsIsAllowedAndCleartextIsNot() {
        assertTrue(QuotaClient.allow("https://quota.example"))
        assertTrue(QuotaClient.allow("http://127.0.0.1:9211"))
        assertTrue(QuotaClient.allow("http://10.0.2.2:9211"))
        assertFalse(QuotaClient.allow("http://quota.example"))
        assertFalse(QuotaClient.allow("ftp://quota.example"))
    }

    @Test
    fun parseShowsCountdownAndUnknownVerdict() {
        val known = QuotaClient.parse("""{"reset":"known","seconds_remaining":7260,"verdict":"fits","reason":"under the limit","last_updated":"2026-12-08T05:08:55Z"}""")
        assertEquals("Resets in 2h 1m", known.reset)
        assertEquals("Will it last: fits — under the limit", known.verdict)
        assertEquals("Last updated: 2026-12-08T05:08:55Z", known.updated)
        val unknown = QuotaClient.parse("""{"reset":"unknown","verdict":"unknown","reason":"no task cost was given"}""")
        assertEquals("Reset: unknown", unknown.reset)
        assertTrue(unknown.verdict.contains("unknown"))
    }
}
