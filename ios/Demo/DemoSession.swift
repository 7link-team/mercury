import Foundation
import Security
import SevenLinkSupport

struct DemoSession: Codable {
    let origin: URL
    let token: String
    let actorId: String
    let installationId: String

    var client: SupportClient { get throws { try SupportClient(origin: origin, token: token) } }

    private static var key: [String: Any] {
        [kSecClass as String: kSecClassGenericPassword,
         kSecAttrService as String: Bundle.main.bundleIdentifier ?? "im.sevenlink.iosdemo",
         kSecAttrAccount as String: "support-guest"]
    }

    static func load() -> DemoSession? {
        var query = key
        query[kSecReturnData as String] = true
        var result: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &result) == errSecSuccess,
              let data = result as? Data else { return nil }
        return try? JSONDecoder().decode(DemoSession.self, from: data)
    }

    func save() throws {
        let data = try JSONEncoder().encode(self)
        let values = [kSecValueData as String: data] as CFDictionary
        var status = SecItemUpdate(Self.key as CFDictionary, values)
        if status == errSecItemNotFound {
            var entry = Self.key
            entry[kSecValueData as String] = data
            entry[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            status = SecItemAdd(entry as CFDictionary, nil)
        }
        guard status == errSecSuccess else { throw NSError(domain: NSOSStatusErrorDomain, code: Int(status)) }
    }

    static func clear() throws {
        let status = SecItemDelete(key as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw NSError(domain: NSOSStatusErrorDomain, code: Int(status))
        }
    }
}
