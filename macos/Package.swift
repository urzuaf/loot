// swift-tools-version: 6.0

import PackageDescription

let package = Package(
    name: "Loot",
    platforms: [
        .macOS(.v14),
    ],
    products: [
        .library(name: "LootCore", targets: ["LootCore"]),
        .executable(name: "Loot", targets: ["Loot"]),
    ],
    targets: [
        .target(
            name: "LootCore"
        ),
        .executableTarget(
            name: "Loot",
            dependencies: ["LootCore"]
        ),
        .executableTarget(
            name: "LootCoreTests",
            dependencies: ["LootCore"]
        ),
    ]
)
