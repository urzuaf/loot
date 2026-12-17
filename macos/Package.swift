// swift-tools-version: 6.0

import PackageDescription

let package = Package(
    name: "Loot",
    platforms: [
        .macOS(.v14),
    ],
    products: [
        .library(name: "LootCore", targets: ["LootCore"]),
        .executable(name: "LootApp", targets: ["LootApp"]),
    ],
    targets: [
        .target(
            name: "LootCore"
        ),
        .executableTarget(
            name: "LootApp",
            dependencies: ["LootCore"]
        ),
        .executableTarget(
            name: "LootCoreTests",
            dependencies: ["LootCore"]
        ),
    ]
)
