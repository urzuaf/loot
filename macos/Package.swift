// swift-tools-version: 6.0

import PackageDescription

let package = Package(
    name: "HPA",
    platforms: [
        .macOS(.v14),
    ],
    products: [
        .library(name: "HPACore", targets: ["HPACore"]),
        .executable(name: "HPAApp", targets: ["HPAApp"]),
    ],
    targets: [
        .target(
            name: "HPACore"
        ),
        .executableTarget(
            name: "HPAApp",
            dependencies: ["HPACore"]
        ),
        .executableTarget(
            name: "HPACoreTests",
            dependencies: ["HPACore"]
        ),
    ]
)
