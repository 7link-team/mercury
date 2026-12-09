import Foundation

/// The largest attachment the server accepts, in bytes.
public let maxAttachmentBytes = 10 * 1024 * 1024

public enum AttachmentKind: String, Decodable, Sendable { case file, voice }

public struct Attachment: Decodable, Equatable, Sendable {
    public let name: String
    public let kind: AttachmentKind
    public let mediaType: String
    public let size: Int64

    /// How a client can present this attachment, or nil to offer a download only.
    public var preview: AttachmentPreview? { attachmentPreview(name: name, kind: kind, mediaType: mediaType) }
}

public enum AttachmentPreviewKind: String, Sendable { case image, audio, video, pdf }

/// How a client can present an attachment, with the media type to use for playback or display.
public struct AttachmentPreview: Equatable, Sendable {
    public let kind: AttachmentPreviewKind
    public let mediaType: String
}

private let previewTypes: [String: (AttachmentPreviewKind, String)] = [
    "jpg": (.image, "image/jpeg"), "jpeg": (.image, "image/jpeg"), "png": (.image, "image/png"),
    "gif": (.image, "image/gif"), "webp": (.image, "image/webp"), "bmp": (.image, "image/bmp"), "avif": (.image, "image/avif"),
    "mp3": (.audio, "audio/mpeg"), "wav": (.audio, "audio/wav"), "m4a": (.audio, "audio/mp4"), "aac": (.audio, "audio/aac"),
    "ogg": (.audio, "audio/ogg"), "oga": (.audio, "audio/ogg"), "opus": (.audio, "audio/ogg"), "flac": (.audio, "audio/flac"),
    "mp4": (.video, "video/mp4"), "m4v": (.video, "video/mp4"), "webm": (.video, "video/webm"), "mov": (.video, "video/quicktime"),
    "pdf": (.pdf, "application/pdf"),
]

/// Chooses how a client can present an attachment. Voice messages use the
/// media type verified by the server. Other files are stored as opaque bytes,
/// so the preview follows the file extension. Nil means offer a download only;
/// SVG, HTML, and unknown types are never previewed.
public func attachmentPreview(name: String, kind: AttachmentKind, mediaType: String) -> AttachmentPreview? {
    if kind == .voice { return AttachmentPreview(kind: .audio, mediaType: mediaType) }
    guard let dot = name.lastIndex(of: ".") else { return nil }
    let suffix = name[name.index(after: dot)...]
    guard (1...5).contains(suffix.count), suffix.allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber) }),
          let match = previewTypes[suffix.lowercased()]
    else { return nil }
    return AttachmentPreview(kind: match.0, mediaType: match.1)
}
