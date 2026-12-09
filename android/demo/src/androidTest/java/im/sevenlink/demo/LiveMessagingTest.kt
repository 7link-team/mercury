package im.sevenlink.demo

import androidx.test.platform.app.InstrumentationRegistry
import im.sevenlink.sdk.SupportClient
import java.util.UUID
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

class LiveMessagingTest {
    @Test
    fun preservesMessageIDsAcrossRetriesAndHistory() {
        val args = InstrumentationRegistry.getArguments()
        val endpoint = args.getString("mercuryEndpoint")
        val tenant = args.getString("mercuryTenant")
        assumeTrue(!endpoint.isNullOrEmpty() && !tenant.isNullOrEmpty())

        val client = SupportClient(requireNotNull(endpoint))
        val session = client.openGuest(requireNotNull(tenant))
        val guest = client.authenticated(session)
        try {
            val room = guest.createConversation("Android acceptance", UUID.randomUUID().toString())
            val key = UUID.randomUUID().toString()
            val first = guest.send(room.id, "First message", key)
            val id = requireNotNull(first.id)
            assertTrue(id.matches(Regex("[1-9][0-9]{0,18}")))
            assertEquals(first, guest.send(room.id, "First message", key))

            val second = guest.send(room.id, "Second message", UUID.randomUUID().toString())
            assertNotEquals(id, requireNotNull(second.id))
            val resumed = client.authenticated(client.resumeRequester(session.token))
            // The queue bot's welcome comes before the requester's messages.
            assertEquals(listOf(first, second), resumed.history(room.id).filter { it.sequence >= first.sequence })
            assertEquals(listOf(second), resumed.history(room.id, after = first.sequence))
        } finally {
            guest.logout()
        }
    }
}
