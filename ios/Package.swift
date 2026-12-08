// swift-tools-version: 6.2
import PackageDescription

let package = Package(
    name: "SevenLinkSupport",
    platforms: [.iOS(.v16), .macOS(.v13)],
    products: [.library(name: "SevenLinkSupport", targets: ["SevenLinkSupport"])],
    dependencies: [.package(url: "https://github.com/centrifugal/centrifuge-swift.git", exact: "0.11.0")],
    targets: [
        .target(name: "SevenLinkSupport", dependencies: [
            .product(name: "SwiftCentrifuge", package: "centrifuge-swift")
        ]),
        .testTarget(name: "SevenLinkSupportTests", dependencies: ["SevenLinkSupport"])
    ]
)
