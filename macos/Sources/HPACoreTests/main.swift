import Foundation
import HPACore

enum TestFailure: Error, CustomStringConvertible {
    case failed(String)
    var description: String {
        switch self {
        case .failed(let msg): return msg
        }
    }
}

func expect(_ condition: Bool, _ message: String) throws {
    if !condition {
        throw TestFailure.failed(message)
    }
}

func testDecodeSyncPayloadJSON() throws {
    let json = """
    {
      "app_version": "0.1.0-dev",
      "engine_version": "0.17.0",
      "presets_dir": "/Users/test/.hpa/presets",
      "cache_dir": "/Users/test/.hpa/cache",
      "generated": 1,
      "cached": 2,
      "removed": 0,
      "errors": [
        { "rel_path": "broken.xmp", "error": "decoding XMP: EOF" }
      ],
      "entries": [
        {
          "id": "abc123",
          "name": "Warm Sunset",
          "format": "xmp",
          "rel_path": "film/warm.xmp",
          "source_path": "/Users/test/.hpa/presets/film/warm.xmp",
          "cube_path": "/Users/test/.hpa/cache/abc123.cube",
          "rgba32f_path": "/Users/test/.hpa/cache/abc123.rgba32f",
          "lut_size": 33
        }
      ]
    }
    """

    let payload = try JSONDecoder().decode(SyncPayload.self, from: Data(json.utf8))
    try expect(payload.appVersion == "0.1.0-dev", "unexpected appVersion: \(payload.appVersion)")
    try expect(payload.engineVersion == "0.17.0", "unexpected engineVersion: \(payload.engineVersion)")
    try expect(payload.generated == 1 && payload.cached == 2, "unexpected counts")
    try expect(payload.errors.count == 1 && payload.errors[0].relPath == "broken.xmp", "unexpected errors")
    try expect(payload.entries.count == 1, "expected 1 entry")

    let entry = payload.entries[0]
    try expect(entry.id == "abc123", "unexpected id")
    try expect(entry.name == "Warm Sunset", "unexpected name")
    try expect(entry.format == "xmp", "unexpected format")
    try expect(entry.relPath == "film/warm.xmp", "unexpected relPath")
    try expect(entry.rgba32fPath == "/Users/test/.hpa/cache/abc123.rgba32f", "unexpected rgba32fPath")
    try expect(entry.lutSize == 33, "unexpected lutSize")
}

func testBuildPresetTreeGroupsAndSortsFolders() throws {
    let entries = [
        PresetEntry(id: "1", name: "Root Preset", format: "xmp", relPath: "root.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "2", name: "Portra", format: "xmp", relPath: "film/kodak/portra.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "3", name: "B&W Classic", format: "cube", relPath: "bw/classic.cube", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "4", name: "Gold", format: "xmp", relPath: "film/gold.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
    ]

    let root = buildPresetTree(from: entries)
    try expect(root.presets.map(\.name) == ["Root Preset"], "unexpected root presets")
    try expect(root.subfolders.map(\.name) == ["bw", "film"], "unexpected root subfolders")

    let film = root.subfolders[1]
    try expect(film.presets.map(\.name) == ["Gold"], "unexpected film presets")
    try expect(film.subfolders.map(\.name) == ["kodak"], "unexpected film subfolders")
    try expect(film.subfolders[0].presets.map(\.name) == ["Portra"], "unexpected kodak presets")
}

func testBridgeFailsCleanlyOnInvalidBinary() async throws {
    let bridge = HPABridge(binaryURL: URL(fileURLWithPath: "/nonexistent/hpa-binary"))
    do {
        _ = try await bridge.sync()
        throw TestFailure.failed("expected sync() to throw for nonexistent binary")
    } catch let failure as TestFailure {
        throw failure
    } catch {
        try expect(!error.localizedDescription.isEmpty, "error description should not be empty")
    }
}

@main
struct Runner {
    static func main() async {
        let tests: [(String, @Sendable () async throws -> Void)] = [
            ("testDecodeSyncPayloadJSON", { try testDecodeSyncPayloadJSON() }),
            ("testBuildPresetTreeGroupsAndSortsFolders", { try testBuildPresetTreeGroupsAndSortsFolders() }),
            ("testBridgeFailsCleanlyOnInvalidBinary", { try await testBridgeFailsCleanlyOnInvalidBinary() }),
        ]

        var passed = 0
        for (name, body) in tests {
            do {
                try await body()
                print("PASS \(name)")
                passed += 1
            } catch {
                fputs("FAIL \(name): \(error)\n", stderr)
                exit(1)
            }
        }
        print("All \(passed) HPACore tests passed.")
    }
}
