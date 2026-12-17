import Foundation

/// Mirrors the JSON payload returned by `loot sync -json`.
public struct SyncPayload: Codable, Sendable, Equatable {
    public let appVersion: String
    public let engineVersion: String
    public let presetsDir: String
    public let cacheDir: String
    public let generated: Int
    public let cached: Int
    public let removed: Int
    public let errors: [SyncErrorEntry]
    public let entries: [PresetEntry]

    public init(
        appVersion: String,
        engineVersion: String,
        presetsDir: String,
        cacheDir: String,
        generated: Int,
        cached: Int,
        removed: Int,
        errors: [SyncErrorEntry],
        entries: [PresetEntry]
    ) {
        self.appVersion = appVersion
        self.engineVersion = engineVersion
        self.presetsDir = presetsDir
        self.cacheDir = cacheDir
        self.generated = generated
        self.cached = cached
        self.removed = removed
        self.errors = errors
        self.entries = entries
    }

    enum CodingKeys: String, CodingKey {
        case appVersion = "app_version"
        case engineVersion = "engine_version"
        case presetsDir = "presets_dir"
        case cacheDir = "cache_dir"
        case generated
        case cached
        case removed
        case errors
        case entries
    }
}

/// Represents a single synchronized `.xmp` or `.cube` preset entry.
public struct PresetEntry: Codable, Sendable, Identifiable, Hashable {
    public let id: String
    public let name: String
    public let format: String
    public let relPath: String
    public let sourcePath: String
    public let cubePath: String
    public let rgba32fPath: String
    public let lutSize: Int

    public init(
        id: String,
        name: String,
        format: String,
        relPath: String,
        sourcePath: String,
        cubePath: String,
        rgba32fPath: String,
        lutSize: Int
    ) {
        self.id = id
        self.name = name
        self.format = format
        self.relPath = relPath
        self.sourcePath = sourcePath
        self.cubePath = cubePath
        self.rgba32fPath = rgba32fPath
        self.lutSize = lutSize
    }

    enum CodingKeys: String, CodingKey {
        case id
        case name
        case format
        case relPath = "rel_path"
        case sourcePath = "source_path"
        case cubePath = "cube_path"
        case rgba32fPath = "rgba32f_path"
        case lutSize = "lut_size"
    }
}

/// Represents a non-fatal preset parsing error reported by `loot sync -json`.
public struct SyncErrorEntry: Codable, Sendable, Equatable {
    public let relPath: String
    public let error: String

    public init(relPath: String, error: String) {
        self.relPath = relPath
        self.error = error
    }

    enum CodingKeys: String, CodingKey {
        case relPath = "rel_path"
        case error
    }
}
