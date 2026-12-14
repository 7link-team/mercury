package im.sevenlink.sdk

import android.content.Context
import android.os.Build
import java.net.URI
import java.time.ZoneId
import java.util.Locale
import org.json.JSONObject

enum class ContextChannel(val wire: String) { WEB("web"), H5("h5"), APP("app"), DESKTOP("desktop"), MINI_PROGRAM("mini_program") }
enum class ContextItemType(val wire: String) { PRODUCT("product"), ORDER("order"), SERVICE("service"), OTHER("other") }

/** The product, order, or service a requester asks about. */
data class ContextItem(
    val type: ContextItemType? = null, val id: String? = null, val title: String? = null,
    val url: String? = null, val price: String? = null,
)

/** Client-reported context for a new conversation. Agents see it as unverified. */
data class ClientContext(
    val channel: ContextChannel? = null, val pageUrl: String? = null, val pageTitle: String? = null,
    val referrer: String? = null, val locale: String? = null, val timeZone: String? = null,
    val appName: String? = null, val appVersion: String? = null, val appPlatform: String? = null,
    val item: ContextItem? = null,
) {
    companion object {
        /**
         * Describes this app for a new conversation: channel `app`, the device
         * locale and time zone, the app label and version, and the Android
         * release. Pass [item] to name what the requester is asking about.
         * Values the server would reject are left out.
         */
        fun app(context: Context, item: ContextItem? = null): ClientContext {
            val name = runCatching { context.applicationInfo.loadLabel(context.packageManager).toString() }.getOrNull()
            @Suppress("DEPRECATION")
            val version = runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName }.getOrNull()
            return app(name, version, "Android " + Build.VERSION.RELEASE.orEmpty(), Locale.getDefault(), ZoneId.systemDefault(), item)
        }

        internal fun app(name: String?, version: String?, platform: String, locale: Locale, zone: ZoneId, item: ContextItem?) =
            ClientContext(
                channel = ContextChannel.APP,
                locale = localeTag(locale, contextLocalePattern),
                timeZone = zoneName(zone),
                appName = clipText(name, 64), appVersion = clipText(version, 32), appPlatform = clipText(platform.trim(), 32),
                item = item?.let {
                    ContextItem(it.type, clipText(it.id, 128), clipText(it.title, 200), webAddress(it.url), clipText(it.price, 32))
                        .takeIf { clean -> clean != ContextItem() }
                },
            )

        private val controls = Regex("[\\u0000-\\u001f\\u007f-\\u009f]")

        private fun clipText(value: String?, max: Int): String? {
            val text = value.orEmpty().replace(controls, " ").trim()
            if (text.isEmpty()) return null
            val end = if (text.codePointCount(0, text.length) > max) text.offsetByCodePoints(0, max) else text.length
            return text.substring(0, end).trimEnd()
        }

        private fun webAddress(value: String?): String? {
            if (value.isNullOrEmpty() || value.toByteArray(Charsets.UTF_8).size > 2048) return null
            val address = runCatching { URI(value) }.getOrNull() ?: return null
            return value.takeIf { address.scheme in setOf("http", "https") && !address.host.isNullOrEmpty() }
        }

        internal fun from(value: JSONObject) = ClientContext(
            ContextChannel.entries.firstOrNull { it.wire == value.optString("channel") },
            value.text("page_url"), value.text("page_title"), value.text("referrer"), value.text("locale"),
            value.text("time_zone"), value.text("app_name"), value.text("app_version"), value.text("app_platform"),
            value.optJSONObject("item")?.let { item ->
                ContextItem(ContextItemType.entries.firstOrNull { it.wire == item.optString("type") },
                    item.text("id"), item.text("title"), item.text("url"), item.text("price"))
            },
        )
    }

    internal fun toJson(): JSONObject = JSONObject()
        .putOpt("channel", channel?.wire).putOpt("page_url", pageUrl).putOpt("page_title", pageTitle)
        .putOpt("referrer", referrer).putOpt("locale", locale).putOpt("time_zone", timeZone)
        .putOpt("app_name", appName).putOpt("app_version", appVersion).putOpt("app_platform", appPlatform)
        .putOpt("item", item?.let {
            JSONObject().putOpt("type", it.type?.wire).putOpt("id", it.id).putOpt("title", it.title)
                .putOpt("url", it.url).putOpt("price", it.price)
        })
}

private val contextLocalePattern = Regex("^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$")
/** Push devices accept at most four subtags after the language. */
internal val deviceLocalePattern = Regex("^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,4}$")
private val zonePattern = Regex("^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$")

/** The locale as a BCP 47 tag, or null when it is undetermined or does not match [pattern]. */
internal fun localeTag(locale: Locale, pattern: Regex): String? =
    locale.toLanguageTag().takeIf { it != "und" && it.length <= 35 && pattern.matches(it) }

/** The IANA name of [zone], or null for offsets such as GMT+08:00 that the server rejects. */
internal fun zoneName(zone: ZoneId): String? =
    zone.id.takeIf { it.length <= 64 && zonePattern.matches(it) && !it.equals("Local", true) }

/** Approximate place of the requester's IP address. */
data class VisitorLocation(val countryCode: String?, val region: String?, val city: String?)

/** Who opened a chat conversation, as shown to agents. [kind] is `guest`, `customer`, or `merchant`. */
data class RequesterProfile(val kind: String, val shop: String? = null, val name: String? = null)

/** What agents see about the requester of a conversation. */
data class ConversationContext(
    /** Values reported by the client. They are not verified. */
    val reported: ClientContext,
    val clientIp: String?, val location: VisitorLocation?, val userAgent: String?, val createdAt: String?,
    val requester: RequesterProfile,
    /** Attributes verified and set by the integrating backend. */
    val attributes: Map<String, String>,
)

internal fun JSONObject.text(name: String): String? = optString(name).takeUnless { isNull(name) || it.isEmpty() }

internal fun requesterProfile(value: JSONObject) =
    RequesterProfile(value.getString("kind"), value.text("shop"), value.text("name"))

internal fun conversationContext(value: JSONObject): ConversationContext {
    val requester = value.getJSONObject("requester")
    val attributes = requester.optJSONObject("attributes")
    return ConversationContext(
        ClientContext.from(value), value.text("client_ip"),
        value.optJSONObject("location")?.let { VisitorLocation(it.text("country_code"), it.text("region"), it.text("city")) },
        value.text("user_agent"), value.text("created_at"), requesterProfile(requester),
        attributes?.keys()?.asSequence()?.associateWith { attributes.getString(it) }.orEmpty(),
    )
}
