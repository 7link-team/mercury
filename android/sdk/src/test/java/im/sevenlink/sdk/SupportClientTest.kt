package im.sevenlink.sdk

import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.time.ZoneId
import java.util.Locale
import java.util.concurrent.LinkedBlockingQueue
import java.util.concurrent.TimeUnit
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class SupportClientTest {
    @Test
    fun resumesOnlyRequesterSessions() = withServer {
        val expiry = "2030-01-01T00:00:00Z"
        replies.add(200 to """{"actor_id":"visitor","role":"guest","expires_at":"$expiry"}""")
        assertEquals(Session("test-token", "visitor", expiry), client.resumeRequester("test-token"))
        request("GET", "/v1/session")
        replies.add(200 to """{"actor_id":"agent","role":"agent","expires_at":"$expiry"}""")
        assertEquals(403, assertThrows(ApiException::class.java) { client.resumeRequester("test-token") }.status)
        request("GET", "/v1/session")
        replies.add(401 to """{"detail":"invalid or expired session"}""")
        assertEquals(401, assertThrows(ApiException::class.java) { client.resumeRequester("test-token") }.status)
        request("GET", "/v1/session")
    }

    @Test
    fun guestSessionAuthAndMessageHistory() = withServer {
        replies.add(200 to """{"token":"test-token","actor_id":"visitor","expires_at":"2030-01-01T00:00:00Z"}""")
        val visitor = client.openGuest("shop /1")
        assertEquals("visitor", visitor.actorId)
        request("POST", "/v1/tenants/shop%20%2F1/guest-sessions", authenticated = false)
        val signedIn = client.authenticated(visitor)

        replies.add(200 to """{"id":"room","subject":"Delivery","agent_id":""}""")
        assertFalse(signedIn.createConversation("Delivery", "create-id").closed)
        assertEquals("create-id", request("POST", "/v1/conversations").getString("request_key"))
        replies.add(200 to """[{"id":"room","subject":"Delivery","closed_at":"2030-01-01T00:00:00Z"}]""")
        assertTrue(signedIn.conversations().single().closed)
        request("GET", "/v1/conversations")

        val message = """{"sequence":42,"author_id":"visitor","body":"你好"}"""
        replies.add(200 to message)
        assertEquals(42L, signedIn.send("room/1", "你好", "send-id").sequence)
        val sent = request("POST", "/v1/conversations/room%2F1/messages")
        assertEquals("你好", sent.getString("body"))
        assertEquals("send-id", sent.getString("request_key"))
        replies.add(200 to "[$message]")
        assertEquals("visitor", signedIn.history("room/1", 41, 2).single().authorId)
        request("GET", "/v1/conversations/room%2F1/messages?after=41&limit=2")
        replies.add(200 to """{"completed":true}""")
        signedIn.markRead("room/1", 42)
        assertEquals(42L, request("PUT", "/v1/conversations/room%2F1/read").getLong("sequence"))
        assertThrows(IllegalArgumentException::class.java) { signedIn.history("room", after = -1) }
        assertThrows(IllegalArgumentException::class.java) { signedIn.history("room", limit = 101) }
    }

    @Test
    fun callsAndDeviceRegistrationUseServerContract() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        val call = """{"id":"call/1","conversation_id":"room/1","caller_id":"agent","callee_id":"visitor","state":"ringing","deadline":"2030-01-01T00:00:00Z"}"""
        replies.add(200 to "[$call]")
        val incoming = signedIn.activeCalls().single()
        assertEquals("visitor", incoming.calleeId)
        request("GET", "/v1/calls")
        replies.add(200 to call)
        assertEquals("ringing", signedIn.startCall("room/1", "start-id").state)
        assertEquals("start-id", request("POST", "/v1/conversations/room%2F1/calls").getString("request_key"))
        replies.add(200 to call.replace("ringing", "accepted"))
        assertEquals("accepted", signedIn.changeCall(incoming, CallAction.ACCEPT).state)
        assertEquals("accept", request("POST", "/v1/conversations/room%2F1/calls/call%2F1/state").getString("action"))
        replies.add(200 to """{"provider":"other","room":"media","participant":"visitor","token":"media-token","expires_at":"2030-01-01T00:00:00Z"}""")
        val credentials = signedIn.callCredentials(incoming)
        assertEquals("media-token", credentials.token)
        assertNull(credentials.appId)
        request("POST", "/v1/conversations/room%2F1/calls/call%2F1/credentials")

        replies.add(200 to """{"completed":true}""")
        signedIn.registerDevice("installation/1", PushPlatform.FCM, "push-token")
        assertEquals("push-token", request("PUT", "/v1/devices/installation%2F1/fcm").getString("token"))
        replies.add(200 to """{"completed":true}""")
        signedIn.unregisterDevice("installation/1", PushPlatform.FCM)
        request("DELETE", "/v1/devices/installation%2F1/fcm")
        replies.add(200 to """{"completed":true}""")
        signedIn.logout()
        request("POST", "/v1/session/logout")
    }

    @Test
    fun attachmentsTransferBinaryWithIdempotency() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        replies.add(200 to """{"sequence":12,"author_id":"visitor","body":"","attachment":{"name":"附件 a+b.txt","kind":"file","media_type":"application/octet-stream","size":15}}""")
        val sent = signedIn.sendAttachment("room/01", "private content".toByteArray(), "附件 a+b.txt", AttachmentKind.FILE, "request-4")
        assertEquals(Attachment("附件 a+b.txt", AttachmentKind.FILE, "application/octet-stream", 15), sent.attachment)
        val upload = raw("POST", "/v1/conversations/room%2F01/attachments?name=%E9%99%84%E4%BB%B6%20a%2Bb.txt&kind=file")
        assertEquals("private content", upload.body)
        assertEquals("application/octet-stream", upload.contentType)
        assertEquals("request-4", upload.idempotencyKey)

        replies.add(200 to "private content")
        assertEquals("private content", String(signedIn.downloadAttachment("room/01", 12)))
        assertNotEquals("application/json", raw("GET", "/v1/conversations/room%2F01/attachments/12").accept)
        assertThrows(IllegalArgumentException::class.java) { signedIn.downloadAttachment("room", 0) }

        replies.add(200 to """[{"sequence":3,"author_id":"agent","body":"","attachment":{"name":"voice-1.m4a","kind":"voice","media_type":"audio/mp4","size":9}},{"sequence":4,"author_id":"agent","body":"Hi"}]""")
        val (voice, text) = signedIn.history("room")
        assertEquals(AttachmentPreview(AttachmentPreviewKind.AUDIO, "audio/mp4"), voice.attachment?.preview)
        assertNull(text.attachment)
        request("GET", "/v1/conversations/room/messages?after=0&limit=100")
    }

    @Test
    fun productCardsSendOnlySetFieldsAndParseLeniently() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        val card = Card("Rain Jacket 雨衣", id = "sku-77", price = "RM 199", url = "https://shop.example/p/77",
            fields = listOf(CardField("Size", "M")))
        replies.add(200 to """{"sequence":7,"author_id":"visitor","kind":"card","body":"Rain Jacket 雨衣\nRM 199\nSize: M\nhttps://shop.example/p/77",
            "card":{"template":"product","id":"sku-77","title":"Rain Jacket 雨衣","price":"RM 199","url":"https://shop.example/p/77","fields":[{"label":"Size","value":"M"}]}}""")
        val sent = signedIn.sendCard("room/1", card, "card-id")
        assertEquals("card", sent.kind)
        assertEquals(card, sent.card)
        val posted = request("POST", "/v1/conversations/room%2F1/cards")
        assertEquals("card-id", posted.getString("request_key"))
        val body = posted.getJSONObject("card")
        assertEquals(setOf("template", "id", "title", "price", "url", "fields"), body.keys().asSequence().toSet())
        assertEquals("product", body.getString("template"))
        assertEquals("M", body.getJSONArray("fields").getJSONObject(0).getString("value"))

        replies.add(200 to """{"sequence":8,"author_id":"visitor","body":"Only title"}""")
        signedIn.sendCard("room", Card("Only title", price = ""), "bare-id")
        assertEquals(setOf("template", "title"), request("POST", "/v1/conversations/room/cards").getJSONObject("card").keys().asSequence().toSet())

        replies.add(200 to """[{"sequence":1,"author_id":"a","body":"Hi"},
            {"sequence":2,"author_id":"a","kind":"card","body":"Gift","card":{"template":"bundle","title":"Gift","fields":[{"label":"x"},"bad"]}},
            {"sequence":3,"author_id":"a","kind":"card","body":"?","card":{"template":"product"}}]""")
        val (text, future, broken) = signedIn.history("room")
        assertNull(text.card)
        assertNull(text.kind)
        assertEquals(Card("Gift", template = "bundle"), future.card)
        assertNull(broken.card)
        assertEquals("?", broken.body)
        request("GET", "/v1/conversations/room/messages?after=0&limit=100")
    }

    @Test
    fun attachmentPreviewsFollowVerifiedVoiceTypesAndExtensions() {
        assertEquals(AttachmentPreview(AttachmentPreviewKind.AUDIO, "audio/webm"),
            attachmentPreview("voice-1.webm", AttachmentKind.VOICE, "audio/webm"))
        assertEquals(AttachmentPreview(AttachmentPreviewKind.AUDIO, "audio/mpeg"),
            attachmentPreview("录音.MP3", AttachmentKind.VOICE, "audio/mpeg"))
        for ((name, kind, type) in listOf(
            Triple("Photo.JPG", AttachmentPreviewKind.IMAGE, "image/jpeg"), Triple("scan.png", AttachmentPreviewKind.IMAGE, "image/png"),
            Triple("a.b.webp", AttachmentPreviewKind.IMAGE, "image/webp"), Triple("note.mp3", AttachmentPreviewKind.AUDIO, "audio/mpeg"),
            Triple("note.wav", AttachmentPreviewKind.AUDIO, "audio/wav"), Triple("memo.m4a", AttachmentPreviewKind.AUDIO, "audio/mp4"),
            Triple("clip.mp4", AttachmentPreviewKind.VIDEO, "video/mp4"), Triple("IMG_0001.MOV", AttachmentPreviewKind.VIDEO, "video/quicktime"),
            Triple("invoice.pdf", AttachmentPreviewKind.PDF, "application/pdf"),
        )) assertEquals(name, AttachmentPreview(kind, type), attachmentPreview(name, AttachmentKind.FILE, "application/octet-stream"))
        for (name in listOf("report.docx", "archive.zip", "noextension", "image.svg", "page.html", ".pdf.exe", "x.pdfx")) {
            assertNull(name, attachmentPreview(name, AttachmentKind.FILE, "application/octet-stream"))
        }
    }

    @Test
    fun platformSupportIdentityAndInboxRequesters() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        replies.add(200 to """{"voice":true,"attachments":false,"platform_support":true}""")
        assertEquals(Capabilities(voice = true, attachments = false, platformSupport = true), signedIn.capabilities())
        request("GET", "/v1/capabilities")
        replies.add(200 to """{"voice":false,"attachments":true}""")
        assertFalse(signedIn.capabilities().platformSupport)
        request("GET", "/v1/capabilities")

        replies.add(200 to """{"token":"platform-token","actor_id":"merchant","expires_at":"2030-01-01T00:00:00Z"}""")
        assertEquals(Session("platform-token", "merchant", "2030-01-01T00:00:00Z"), signedIn.openPlatformSupport())
        request("POST", "/v1/platform-support/sessions")
        replies.add(404 to """{"detail":"not found"}""")
        assertEquals(404, assertThrows(ApiException::class.java) { signedIn.openPlatformSupport() }.status)
        request("POST", "/v1/platform-support/sessions")

        replies.add(200 to """{"actor_id":"merchant","role":"guest","admin":false,"expires_at":"2030-01-01T00:00:00Z","queue_id":"queue/1","tenant":{"slug":"platform","name":"Platform 平台"}}""")
        assertEquals(SessionInfo("merchant", "guest", false, "2030-01-01T00:00:00Z", "queue/1", SessionTenant("platform", "Platform 平台")),
            signedIn.identity())
        request("GET", "/v1/session")
        replies.add(200 to """{"actor_id":"agent","role":"agent","admin":true,"expires_at":"2030-01-01T00:00:00Z","tenant":{"slug":"shop","name":"Shop"}}""")
        assertNull(signedIn.identity().queueId)
        request("GET", "/v1/session")

        replies.add(200 to """{"items":[
            {"id":"room","subject":"Refund","agent_id":"","channel":"chat","unread":2,"read_sequence":1,"peer_read_sequence":3,"requester":{"kind":"merchant","shop":"Shop A","name":"Shop A · ops"}},
            {"id":"mail","subject":"Invoice","agent_id":"agent","channel":"email","unread":0,"read_sequence":4,"peer_read_sequence":0}],
            "next_cursor":"cursor/2"}""")
        val page = signedIn.inbox("new + old", "cursor/1", 10)
        request("GET", "/v1/conversations/page?q=new%20%2B%20old&cursor=cursor%2F1&limit=10")
        assertEquals("cursor/2", page.nextCursor)
        assertEquals(RequesterProfile("merchant", "Shop A", "Shop A · ops"), page.items[0].requester)
        assertEquals(2L, page.items[0].unread)
        assertEquals("Invoice", page.items[1].conversation.subject)
        assertNull(page.items[1].requester)
        replies.add(200 to """{"items":[]}""")
        assertNull(signedIn.inbox().nextCursor)
        request("GET", "/v1/conversations/page?q=&cursor=&limit=30")
        assertThrows(IllegalArgumentException::class.java) { signedIn.inbox(limit = 0) }
    }

    @Test
    fun conversationsCarryClientContextAndAgentsReadIt() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        val context = ClientContext.app(" Shop\u0007App ".padEnd(80, 'x'), "2.4.1", "Android 14", Locale.forLanguageTag("ms-MY"),
            ZoneId.of("Asia/Kuala_Lumpur"), ContextItem(ContextItemType.PRODUCT, "sku-77", "Rain Jacket", "data:text/html,x", "RM 199"))
        assertEquals(ContextChannel.APP, context.channel)
        assertEquals(64, context.appName!!.codePointCount(0, context.appName!!.length))
        assertFalse(context.appName!!.contains('\u0007'))
        assertEquals(ContextItem(ContextItemType.PRODUCT, "sku-77", "Rain Jacket", null, "RM 199"), context.item)
        replies.add(200 to """{"id":"room","subject":"Jacket","agent_id":""}""")
        signedIn.createConversation("Jacket", "create-id", context = context)
        val sent = request("POST", "/v1/conversations").getJSONObject("context")
        assertEquals("app", sent.getString("channel"))
        assertEquals("ms-MY", sent.getString("locale"))
        assertEquals("Asia/Kuala_Lumpur", sent.getString("time_zone"))
        assertEquals("2.4.1", sent.getString("app_version"))
        assertEquals("Android 14", sent.getString("app_platform"))
        assertEquals("product", sent.getJSONObject("item").getString("type"))
        assertFalse(sent.getJSONObject("item").has("url"))
        assertFalse(sent.has("page_url"))

        replies.add(200 to """{"id":"room","subject":"Jacket","agent_id":""}""")
        signedIn.createConversation("Jacket", "create-id")
        assertFalse(request("POST", "/v1/conversations").has("context"))

        val bare = ClientContext.app(null, " ", "Android ", Locale.ROOT, ZoneId.of("GMT+08:00"), ContextItem(title = " "))
        assertEquals(ClientContext(channel = ContextChannel.APP, appPlatform = "Android"), bare)
        assertEquals("zh-Hans-CN", ClientContext.app(null, null, "", Locale.forLanguageTag("zh-Hans-CN"), ZoneId.of("UTC"), null).locale)

        replies.add(200 to """{"client_ip":"203.0.113.9","location":{"country_code":"MY","city":"Kuala Lumpur"},"user_agent":"okhttp","channel":"app",
            "app_name":"Shop","locale":"ms-MY","time_zone":"Asia/Kuala_Lumpur","item":{"type":"order","id":"A-1"},
            "requester":{"kind":"customer","name":"Aminah","attributes":{"member_level":"Gold"}},"created_at":"2030-01-01T00:00:00Z"}""")
        val seen = signedIn.conversationContext("A/B")
        request("GET", "/v1/conversations/A%2FB/context")
        assertEquals("203.0.113.9", seen.clientIp)
        assertEquals(VisitorLocation("MY", null, "Kuala Lumpur"), seen.location)
        assertEquals(ContextChannel.APP, seen.reported.channel)
        assertEquals(ContextItem(ContextItemType.ORDER, "A-1"), seen.reported.item)
        assertEquals(RequesterProfile("customer", null, "Aminah"), seen.requester)
        assertEquals(mapOf("member_level" to "Gold"), seen.attributes)
        replies.add(200 to """{"requester":{"kind":"guest"}}""")
        val empty = signedIn.conversationContext("room")
        request("GET", "/v1/conversations/room/context")
        assertEquals(ClientContext(), empty.reported)
        assertNull(empty.location)
        assertTrue(empty.attributes.isEmpty())
    }

    @Test
    fun deviceRegistrationSendsAppLocaleAndTimeZone() = withServer {
        val shop = SupportClient(origin, "test-token", appId = "shop.app")
        replies.add(200 to """{"completed":true}""")
        shop.registerDevice("installation/1", PushPlatform.FCM, "push-token", Locale.forLanguageTag("ms-MY"), ZoneId.of("Asia/Kuala_Lumpur"))
        val sent = request("PUT", "/v1/devices/installation%2F1/fcm")
        assertEquals(mapOf("token" to "push-token", "app_id" to "shop.app", "locale" to "ms-MY", "time_zone" to "Asia/Kuala_Lumpur"),
            sent.fields())

        // An offset zone, an undetermined locale and a tag with too many subtags fall back to the server defaults.
        val plain = SupportClient(origin, "test-token")
        for (locale in listOf(Locale.ROOT, Locale.forLanguageTag("en-US-u-ca-gregory-nu-latn"))) {
            replies.add(200 to """{"completed":true}""")
            plain.registerDevice("installation-2", PushPlatform.APNS, "apns-token", locale, ZoneId.of("GMT+08:00"))
            assertEquals(mapOf("token" to "apns-token"), request("PUT", "/v1/devices/installation-2/apns").fields())
        }
        replies.add(200 to """{"completed":true}""")
        shop.authenticated(Session("test-token", "visitor", "2030-01-01T00:00:00Z")).registerDevice("i", PushPlatform.FCM, "t")
        assertEquals("shop.app", request("PUT", "/v1/devices/i/fcm").getString("app_id"))
    }

    @Test
    fun notificationPreferencesReadAndSwitchCategories() = withServer {
        val shop = SupportClient(origin, "test-token", appId = "shop.app")
        replies.add(200 to """{"app":"shop.app","marketing":false,"categories":[
            {"key":"order.shipped","kind":"transactional","name":"订单发货","enabled":true,"locked":true,"default_enabled":true,
             "channels":{"push":true,"sms":true,"email":true,"whatsapp":true}},
            {"key":"promo","kind":"marketing","name":"Promotions","description":"Sales","enabled":false,"locked":false,"default_enabled":true,
             "channels":{"push":false,"sms":true,"whatsapp":false,"line":true}}]}""")
        val preferences = shop.notificationPreferences(locale = "zh-CN")
        request("GET", "/v1/notification-preferences?app=shop.app&locale=zh-CN")
        // An unknown channel is ignored and a missing one follows the category.
        assertEquals(NotificationPreferences("shop.app", false, listOf(
            NotificationCategory("order.shipped", NotificationKind.TRANSACTIONAL, "订单发货", null, true, true, true,
                NotificationChannels(push = true, sms = true, email = true, whatsapp = true)),
            NotificationCategory("promo", NotificationKind.MARKETING, "Promotions", "Sales", false, false, true,
                NotificationChannels(push = false, sms = true, email = false, whatsapp = false)))), preferences)

        val plain = SupportClient(origin, "test-token")
        replies.add(200 to """{"app":"default","marketing":true,"categories":null}""")
        assertEquals(NotificationPreferences("default", true, emptyList()), plain.notificationPreferences(locale = null))
        request("GET", "/v1/notification-preferences")

        replies.add(200 to """{"completed":true}""")
        plain.setNotificationPreference("default", "*", false, NotificationChannel.PUSH)
        assertEquals(mapOf("enabled" to false, "channel" to "push"), request("PUT", "/v1/notification-preferences/default/*").fields())
        replies.add(200 to """{"completed":true}""")
        plain.setNotificationPreference("default", "promo", false, NotificationChannel.WHATSAPP)
        assertEquals(mapOf("enabled" to false, "channel" to "whatsapp"), request("PUT", "/v1/notification-preferences/default/promo").fields())
        replies.add(200 to """{"completed":true}""")
        plain.setNotificationPreference("shop.app", "promo/1", true)
        assertEquals(mapOf("enabled" to true), request("PUT", "/v1/notification-preferences/shop.app/promo%2F1").fields())
        replies.add(409 to """{"detail":"category is locked"}""")
        val locked = assertThrows(ApiException::class.java) { plain.setNotificationPreference("default", "order.shipped", false) }
        assertEquals(409, locked.status)
        request("PUT", "/v1/notification-preferences/default/order.shipped")
    }

    @Test
    fun notificationInboxPagesMarksReadAndDeletes() = withServer {
        val shop = SupportClient(origin, "test-token", appId = "shop.app")
        replies.add(200 to """{"items":[
            {"id":"11","category":"order.shipped","title":"Dihantar","body":"Pesanan A-1","loc_key":"order_shipped","loc_args":["A-1"],
             "link":"https://shop.example/orders/A-1","image":"https://shop.example/a.png","data":{"order_id":"A-1"},
             "created_at":"2027-01-02T03:04:05Z","read_at":"2027-01-02T04:00:00Z"},
            {"id":"10","category":"promo","created_at":"2027-01-01T00:00:00Z"}],"next":"c2","unread":3}""")
        val page = shop.notificationInbox(cursor = "c/1", limit = 20, unread = true, locale = "ms-MY")
        request("GET", "/v1/notification-inbox?app=shop.app&locale=ms-MY&cursor=c%2F1&limit=20&unread=true")
        assertEquals(NotificationInbox(listOf(
            InboxNotification("11", "order.shipped", "Dihantar", "Pesanan A-1", "order_shipped", listOf("A-1"),
                "https://shop.example/orders/A-1", "https://shop.example/a.png", mapOf("order_id" to "A-1"),
                "2027-01-02T03:04:05Z", "2027-01-02T04:00:00Z"),
            InboxNotification("10", "promo", null, null, null, emptyList(), null, null, emptyMap(), "2027-01-01T00:00:00Z", null)),
            "c2", 3), page)

        val plain = SupportClient(origin, "test-token")
        replies.add(200 to """{"items":null,"unread":0}""")
        assertEquals(NotificationInbox(emptyList(), null, 0), plain.notificationInbox(locale = null))
        request("GET", "/v1/notification-inbox?limit=30")
        assertThrows(IllegalArgumentException::class.java) { plain.notificationInbox(limit = 0) }

        replies.add(200 to """{"updated":2}""")
        assertEquals(2L, shop.markNotificationsRead(listOf("11", "12")))
        val marked = request("POST", "/v1/notification-inbox/read")
        assertEquals(setOf("app", "ids"), marked.keys().asSequence().toSet())
        assertEquals("shop.app", marked.getString("app"))
        assertEquals("""["11","12"]""", marked.getJSONArray("ids").toString())
        replies.add(200 to """{"updated":5}""")
        assertEquals(5L, plain.markAllNotificationsRead())
        assertEquals(mapOf("all" to true), request("POST", "/v1/notification-inbox/read").fields())
        replies.add(400 to """{"detail":"invalid request"}""")
        assertEquals(400, assertThrows(ApiException::class.java) { plain.markNotificationsRead(emptyList()) }.status)
        request("POST", "/v1/notification-inbox/read")

        replies.add(200 to """{"completed":true}""")
        plain.deleteInboxNotification("11/2")
        request("DELETE", "/v1/notification-inbox/11%2F2")
        replies.add(404 to """{"detail":"not found"}""")
        assertEquals(404, assertThrows(ApiException::class.java) { plain.deleteInboxNotification("99") }.status)
        request("DELETE", "/v1/notification-inbox/99")
    }

    @Test
    fun notificationTopicsListAndLeave() = withServer {
        val shop = SupportClient(origin, "test-token", appId = "shop.app")
        replies.add(200 to """{"topics":[{"topic":"store-12-news","subscribed_at":"2027-01-02T03:04:05Z"}]}""")
        assertEquals(listOf(NotificationTopic("store-12-news", "2027-01-02T03:04:05Z")), shop.notificationTopics())
        request("GET", "/v1/notification-topics?app=shop.app")

        val plain = SupportClient(origin, "test-token")
        replies.add(200 to """{"topics":null}""")
        assertEquals(emptyList<NotificationTopic>(), plain.notificationTopics())
        request("GET", "/v1/notification-topics")

        replies.add(200 to """{"completed":true}""")
        plain.leaveNotificationTopic("news/1")
        request("DELETE", "/v1/notification-topics/default/news%2F1")
        replies.add(404 to """{"detail":"not found"}""")
        assertEquals(404, assertThrows(ApiException::class.java) { shop.leaveNotificationTopic("store-12-news") }.status)
        request("DELETE", "/v1/notification-topics/shop.app/store-12-news")
    }

    @Test
    fun transportReportsProblemsAndRejectsRedirects() = withServer {
        val signedIn = SupportClient(origin, "test-token")
        replies.add(409 to """{"detail":"revision conflict"}""")
        val conflict = assertThrows(ApiException::class.java) { signedIn.conversations() }
        assertEquals(409, conflict.status)
        assertEquals("revision conflict", conflict.message)
        request("GET", "/v1/conversations")
        replies.add(503 to "unavailable")
        assertEquals("HTTP 503", assertThrows(ApiException::class.java) { signedIn.conversations() }.message)
        request("GET", "/v1/conversations")
        replies.add(302 to "")
        assertEquals(302, assertThrows(ApiException::class.java) { signedIn.conversations() }.status)
        request("GET", "/v1/conversations")
        assertTrue(requests.isEmpty())
        assertThrows(IllegalArgumentException::class.java) { SupportClient("http://example.test") }
        assertThrows(IllegalArgumentException::class.java) { SupportClient("https://example.test/path") }
        assertThrows(IllegalArgumentException::class.java) { client.watch({}) }
    }

    private fun JSONObject.fields(): Map<String, Any?> = keys().asSequence().associateWith { get(it) }

    private fun withServer(test: Fixture.() -> Unit) {
        Fixture().use { it.test() }
    }

    private class Fixture : AutoCloseable {
        data class Request(val method: String, val target: String, val authorization: String?, val body: String,
                           val contentType: String?, val idempotencyKey: String?, val accept: String?)

        val replies = LinkedBlockingQueue<Pair<Int, String>>()
        private val received = LinkedBlockingQueue<Request>()
        val requests: Collection<*> get() = received
        private val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
        val origin = "http://127.0.0.1:${server.address.port}"
        val client = SupportClient(origin)

        init {
            server.createContext("/") { exchange ->
                exchange.use {
                    received.add(Request(exchange.requestMethod, exchange.requestURI.toString(),
                        exchange.requestHeaders.getFirst("Authorization"),
                        exchange.requestBody.bufferedReader(Charsets.UTF_8).use { it.readText() },
                        exchange.requestHeaders.getFirst("Content-Type"), exchange.requestHeaders.getFirst("Idempotency-Key"),
                        exchange.requestHeaders.getFirst("Accept")))
                    val (status, response) = replies.poll() ?: (500 to "Unexpected request")
                    if (status == 302) exchange.responseHeaders.set("Location", "$origin/unexpected")
                    val content = response.toByteArray(Charsets.UTF_8)
                    exchange.sendResponseHeaders(status, content.size.toLong())
                    exchange.responseBody.use { it.write(content) }
                }
            }
            server.start()
        }

        fun request(method: String, target: String, authenticated: Boolean = true): JSONObject =
            JSONObject(raw(method, target, authenticated).body.ifEmpty { "{}" })

        fun raw(method: String, target: String, authenticated: Boolean = true): Request {
            val captured = checkNotNull(received.poll(2, TimeUnit.SECONDS))
            assertEquals(method, captured.method)
            assertEquals(target, captured.target)
            assertEquals(if (authenticated) "Bearer test-token" else null, captured.authorization)
            return captured
        }

        override fun close() = server.stop(0)
    }
}
