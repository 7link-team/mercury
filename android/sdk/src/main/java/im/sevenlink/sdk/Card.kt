package im.sevenlink.sdk

import org.json.JSONArray
import org.json.JSONObject

/** The card template the server accepts today. */
const val PRODUCT_CARD = "product"

/** One short labelled detail of a card, such as a colour or size: label up to 32 characters, value up to 120. */
data class CardField(val label: String, val value: String)

/**
 * A product card: [title] up to 120 characters, [price] display text up to 32, HTTPS [image] and [url],
 * and up to 4 [fields]. The sender supplies it, so agents see it as unverified. Cards received from a newer
 * server may carry a [template] other than [PRODUCT_CARD]; show the message body for those.
 */
data class Card(
    val title: String, val id: String? = null, val price: String? = null, val image: String? = null,
    val url: String? = null, val fields: List<CardField> = emptyList(), val template: String = PRODUCT_CARD,
) {
    internal fun toJson(): JSONObject = JSONObject().apply {
        put("template", template)
        put("title", title)
        id?.takeIf { it.isNotEmpty() }?.let { put("id", it) }
        price?.takeIf { it.isNotEmpty() }?.let { put("price", it) }
        image?.takeIf { it.isNotEmpty() }?.let { put("image", it) }
        url?.takeIf { it.isNotEmpty() }?.let { put("url", it) }
        if (fields.isNotEmpty()) put("fields", JSONArray(fields.map { JSONObject().put("label", it.label).put("value", it.value) }))
    }

    internal companion object {
        /** Reads a card leniently; a malformed card yields null so the message still shows its body. */
        fun from(value: JSONObject): Card? {
            val title = value.text("title") ?: return null
            val list = value.optJSONArray("fields") ?: JSONArray()
            val fields = (0 until list.length()).mapNotNull { index ->
                val field = list.optJSONObject(index) ?: return@mapNotNull null
                val label = field.text("label") ?: return@mapNotNull null
                CardField(label, field.text("value") ?: return@mapNotNull null)
            }
            return Card(title, value.text("id"), value.text("price"), value.text("image"), value.text("url"), fields,
                value.text("template") ?: PRODUCT_CARD)
        }
    }
}
