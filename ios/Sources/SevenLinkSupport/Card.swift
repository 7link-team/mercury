import Foundation

/// One short labelled detail of a card, such as a colour or size: label up to 32 characters, value up to 120.
public struct CardField: Codable, Equatable, Sendable {
    public let label: String
    public let value: String

    public init(label: String, value: String) {
        self.label = label
        self.value = value
    }
}

/// A product card: `title` up to 120 characters, `price` display text up to 32, HTTPS `image` and `url`,
/// and up to 4 `fields`. The sender supplies it, so agents see it as unverified. Cards received from a newer
/// server may carry a `template` other than `Card.product`; show the message body for those.
public struct Card: Codable, Equatable, Sendable {
    /// The card template the server accepts today.
    public static let product = "product"

    public let template: String
    public let id: String?
    public let title: String
    public let price: String?
    public let image: String?
    public let url: String?
    public let fields: [CardField]

    public init(title: String, id: String? = nil, price: String? = nil, image: String? = nil, url: String? = nil,
                fields: [CardField] = [], template: String = Card.product) {
        self.template = template
        self.id = id
        self.title = title
        self.price = price
        self.image = image
        self.url = url
        self.fields = fields
    }

    private enum CodingKeys: String, CodingKey { case template, id, title, price, image, url, fields }

    public init(from decoder: any Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        template = try container.decodeIfPresent(String.self, forKey: .template) ?? Card.product
        id = try container.decodeIfPresent(String.self, forKey: .id)
        title = try container.decode(String.self, forKey: .title)
        price = try container.decodeIfPresent(String.self, forKey: .price)
        image = try container.decodeIfPresent(String.self, forKey: .image)
        url = try container.decodeIfPresent(String.self, forKey: .url)
        fields = try container.decodeIfPresent([CardField].self, forKey: .fields) ?? []
    }

    public func encode(to encoder: any Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(template, forKey: .template)
        try container.encode(title, forKey: .title)
        let optional: [(CodingKeys, String?)] = [(.id, id), (.price, price), (.image, image), (.url, url)]
        for (key, value) in optional {
            if let value, !value.isEmpty { try container.encode(value, forKey: key) }
        }
        if !fields.isEmpty { try container.encode(fields, forKey: .fields) }
    }

    /// The request form, which leaves out empty optional fields.
    var json: [String: any Sendable] {
        var body: [String: any Sendable] = ["template": template, "title": title]
        let optional: [(String, String?)] = [("id", id), ("price", price), ("image", image), ("url", url)]
        for (key, value) in optional {
            if let value, !value.isEmpty { body[key] = value }
        }
        if !fields.isEmpty { body["fields"] = fields.map { ["label": $0.label, "value": $0.value] } }
        return body
    }
}
