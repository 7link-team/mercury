package im.sevenlink.sdk

import java.util.Locale

/** The largest attachment the server accepts, in bytes. */
const val MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024

enum class AttachmentKind(val wire: String) { FILE("file"), VOICE("voice") }

data class Attachment(val name: String, val kind: AttachmentKind, val mediaType: String, val size: Long)

enum class AttachmentPreviewKind { IMAGE, AUDIO, VIDEO, PDF }

/** How a client can present an attachment, with the media type to use for playback or display. */
data class AttachmentPreview(val kind: AttachmentPreviewKind, val mediaType: String)

private val previewTypes = mapOf(
    "jpg" to (AttachmentPreviewKind.IMAGE to "image/jpeg"), "jpeg" to (AttachmentPreviewKind.IMAGE to "image/jpeg"),
    "png" to (AttachmentPreviewKind.IMAGE to "image/png"), "gif" to (AttachmentPreviewKind.IMAGE to "image/gif"),
    "webp" to (AttachmentPreviewKind.IMAGE to "image/webp"), "bmp" to (AttachmentPreviewKind.IMAGE to "image/bmp"),
    "avif" to (AttachmentPreviewKind.IMAGE to "image/avif"),
    "mp3" to (AttachmentPreviewKind.AUDIO to "audio/mpeg"), "wav" to (AttachmentPreviewKind.AUDIO to "audio/wav"),
    "m4a" to (AttachmentPreviewKind.AUDIO to "audio/mp4"), "aac" to (AttachmentPreviewKind.AUDIO to "audio/aac"),
    "ogg" to (AttachmentPreviewKind.AUDIO to "audio/ogg"), "oga" to (AttachmentPreviewKind.AUDIO to "audio/ogg"),
    "opus" to (AttachmentPreviewKind.AUDIO to "audio/ogg"), "flac" to (AttachmentPreviewKind.AUDIO to "audio/flac"),
    "mp4" to (AttachmentPreviewKind.VIDEO to "video/mp4"), "m4v" to (AttachmentPreviewKind.VIDEO to "video/mp4"),
    "webm" to (AttachmentPreviewKind.VIDEO to "video/webm"), "mov" to (AttachmentPreviewKind.VIDEO to "video/quicktime"),
    "pdf" to (AttachmentPreviewKind.PDF to "application/pdf"),
)
private val extensionPattern = Regex("\\.([A-Za-z0-9]{1,5})$")

/**
 * Chooses how a client can present an attachment. Voice messages use the
 * media type verified by the server. Other files are stored as opaque bytes,
 * so the preview follows the file extension. Null means offer a download only;
 * SVG, HTML, and unknown types are never previewed.
 */
fun attachmentPreview(name: String, kind: AttachmentKind, mediaType: String): AttachmentPreview? {
    if (kind == AttachmentKind.VOICE) return AttachmentPreview(AttachmentPreviewKind.AUDIO, mediaType)
    val extension = extensionPattern.find(name)?.groupValues?.get(1)?.lowercase(Locale.ROOT) ?: return null
    return previewTypes[extension]?.let { (preview, type) -> AttachmentPreview(preview, type) }
}

val Attachment.preview: AttachmentPreview? get() = attachmentPreview(name, kind, mediaType)
