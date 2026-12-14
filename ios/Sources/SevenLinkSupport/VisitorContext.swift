import Foundation

public enum ContextChannel: String, Decodable, Sendable {
    case web, h5, app, desktop
    case miniProgram = "mini_program"
}

public enum ContextItemType: String, Decodable, Sendable { case product, order, service, other }

/// The product, order, or service a requester asks about.
public struct ContextItem: Decodable, Equatable, Sendable {
    public var type: ContextItemType?
    public var id: String?
    public var title: String?
    public var url: String?
    public var price: String?

    public init(type: ContextItemType? = nil, id: String? = nil, title: String? = nil, url: String? = nil, price: String? = nil) {
        self.type = type
        self.id = id
        self.title = title
        self.url = url
        self.price = price
    }
}

/// Push devices accept at most four subtags after the language.
let deviceLocalePattern = "^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,4}$"

/// The BCP 47 tag, or nil when it is undetermined or does not match `pattern`.
func localeTag(_ locale: String, pattern: String) -> String? {
    locale != "und" && locale.count <= 35 && locale.range(of: pattern, options: .regularExpression) != nil ? locale : nil
}

/// The IANA time zone name, or nil for values such as GMT+08:00 that the server rejects.
func zoneName(_ timeZone: String) -> String? {
    timeZone.count <= 64 && timeZone.lowercased() != "local"
        && timeZone.range(of: "^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$", options: .regularExpression) != nil ? timeZone : nil
}

/// Client-reported context for a new conversation. Agents see it as unverified.
public struct ClientContext: Decodable, Equatable, Sendable {
    public var channel: ContextChannel?
    public var pageUrl: String?
    public var pageTitle: String?
    public var referrer: String?
    public var locale: String?
    public var timeZone: String?
    public var appName: String?
    public var appVersion: String?
    public var appPlatform: String?
    public var item: ContextItem?

    public init(channel: ContextChannel? = nil, pageUrl: String? = nil, pageTitle: String? = nil, referrer: String? = nil,
                locale: String? = nil, timeZone: String? = nil, appName: String? = nil, appVersion: String? = nil,
                appPlatform: String? = nil, item: ContextItem? = nil) {
        self.channel = channel
        self.pageUrl = pageUrl
        self.pageTitle = pageTitle
        self.referrer = referrer
        self.locale = locale
        self.timeZone = timeZone
        self.appName = appName
        self.appVersion = appVersion
        self.appPlatform = appPlatform
        self.item = item
    }

    enum CodingKeys: String, CodingKey {
        case channel, referrer, locale, item
        case pageUrl = "page_url", pageTitle = "page_title", timeZone = "time_zone"
        case appName = "app_name", appVersion = "app_version", appPlatform = "app_platform"
    }

    /// Describes this app for a new conversation: channel `app`, the device
    /// locale and time zone, the app name and version from `bundle`, and the
    /// OS version such as "iOS 18.1". Pass `item` to name what the requester
    /// is asking about. Values the server would reject are left out.
    public static func app(item: ContextItem? = nil, bundle: Bundle = .main) -> ClientContext {
        let name = ["CFBundleDisplayName", "CFBundleName"].lazy
            .compactMap { bundle.object(forInfoDictionaryKey: $0) as? String }.first
        let version = bundle.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        let os = ProcessInfo.processInfo.operatingSystemVersion
        var release = "\(os.majorVersion).\(os.minorVersion)"
        if os.patchVersion > 0 { release += ".\(os.patchVersion)" }
        #if os(iOS)
        let system = "iOS"
        #elseif os(macOS)
        let system = "macOS"
        #else
        let system = "Apple"
        #endif
        return app(name: name, version: version, platform: system + " " + release,
                   locale: Locale.current.identifier(.bcp47), timeZone: TimeZone.current.identifier, item: item)
    }

    static func app(name: String?, version: String?, platform: String, locale: String, timeZone: String,
                    item: ContextItem?) -> ClientContext {
        var context = ClientContext(channel: .app)
        context.locale = localeTag(locale, pattern: "^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$")
        context.timeZone = zoneName(timeZone)
        context.appName = clipText(name, 64)
        context.appVersion = clipText(version, 32)
        context.appPlatform = clipText(platform, 32)
        if let item {
            let clean = ContextItem(type: item.type, id: clipText(item.id, 128), title: clipText(item.title, 200),
                                    url: webAddress(item.url), price: clipText(item.price, 32))
            if clean != ContextItem() { context.item = clean }
        }
        return context
    }

    private static func clipText(_ value: String?, _ max: Int) -> String? {
        guard let value else { return nil }
        var scalars = String.UnicodeScalarView()
        for scalar in value.unicodeScalars {
            scalars.append(scalar.value < 0x20 || (0x7f...0x9f).contains(scalar.value) ? " " : scalar)
        }
        let text = String(scalars).trimmingCharacters(in: .whitespacesAndNewlines)
        let clipped = String(String.UnicodeScalarView(text.unicodeScalars.prefix(max)))
            .trimmingCharacters(in: .whitespacesAndNewlines)
        return clipped.isEmpty ? nil : clipped
    }

    private static func webAddress(_ value: String?) -> String? {
        guard let value, !value.isEmpty, value.utf8.count <= 2048,
              let address = URLComponents(string: value), ["http", "https"].contains(address.scheme?.lowercased() ?? ""),
              let host = address.host, !host.isEmpty
        else { return nil }
        return value
    }

    var json: [String: any Sendable] {
        var body: [String: any Sendable] = [:]
        body["channel"] = channel?.rawValue
        body["page_url"] = pageUrl
        body["page_title"] = pageTitle
        body["referrer"] = referrer
        body["locale"] = locale
        body["time_zone"] = timeZone
        body["app_name"] = appName
        body["app_version"] = appVersion
        body["app_platform"] = appPlatform
        if let item {
            var entry: [String: any Sendable] = [:]
            entry["type"] = item.type?.rawValue
            entry["id"] = item.id
            entry["title"] = item.title
            entry["url"] = item.url
            entry["price"] = item.price
            body["item"] = entry
        }
        return body
    }
}

/// Approximate place of the requester's IP address.
public struct VisitorLocation: Decodable, Equatable, Sendable {
    public let countryCode: String?
    public let region: String?
    public let city: String?

    enum CodingKeys: String, CodingKey { case region, city, countryCode = "country_code" }
}

/// Who opened a chat conversation, as shown to agents. `kind` is `guest`, `customer`, or `merchant`.
public struct RequesterProfile: Decodable, Equatable, Sendable {
    public let kind: String
    public let shop: String?
    public let name: String?
}

/// What agents see about the requester of a conversation.
public struct ConversationContext: Decodable, Sendable {
    /// Values reported by the client. They are not verified.
    public let reported: ClientContext
    public let clientIp: String?
    public let location: VisitorLocation?
    public let userAgent: String?
    public let createdAt: String?
    public let requester: RequesterProfile
    /// Attributes verified and set by the integrating backend.
    public let attributes: [String: String]

    private enum CodingKeys: String, CodingKey {
        case location, requester
        case clientIp = "client_ip", userAgent = "user_agent", createdAt = "created_at"
    }

    private enum RequesterKeys: String, CodingKey { case attributes }

    // Decoded without key conversion so attribute labels keep their spelling.
    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        reported = try ClientContext(from: decoder)
        clientIp = try container.decodeIfPresent(String.self, forKey: .clientIp)
        location = try container.decodeIfPresent(VisitorLocation.self, forKey: .location)
        userAgent = try container.decodeIfPresent(String.self, forKey: .userAgent)
        createdAt = try container.decodeIfPresent(String.self, forKey: .createdAt)
        requester = try container.decode(RequesterProfile.self, forKey: .requester)
        let details = try container.nestedContainer(keyedBy: RequesterKeys.self, forKey: .requester)
        attributes = try details.decodeIfPresent([String: String].self, forKey: .attributes) ?? [:]
    }
}
