import Foundation

/// Hierarchical folder node built from preset relative paths.
public struct PresetFolderNode: Identifiable, Sendable, Equatable {
    public let id: String
    public let name: String
    public let subfolders: [PresetFolderNode]
    public let presets: [PresetEntry]

    public init(id: String, name: String, subfolders: [PresetFolderNode], presets: [PresetEntry]) {
        self.id = id
        self.name = name
        self.subfolders = subfolders
        self.presets = presets
    }

    /// Total number of presets inside this folder and all nested subfolders.
    public var totalPresetCount: Int {
        presets.count + subfolders.reduce(0) { $0 + $1.totalPresetCount }
    }
}

private final class MutableFolderNode {
    let id: String
    let name: String
    var children: [String: MutableFolderNode] = [:]
    var presets: [PresetEntry] = []

    init(id: String, name: String) {
        self.id = id
        self.name = name
    }

    func freeze() -> PresetFolderNode {
        let sortedFolders = children.values
            .sorted { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
            .map { $0.freeze() }
        let sortedPresets = presets.sorted {
            let cmp = $0.name.localizedCaseInsensitiveCompare($1.name)
            if cmp != .orderedSame {
                return cmp == .orderedAscending
            }
            return $0.relPath < $1.relPath
        }
        return PresetFolderNode(id: id, name: name, subfolders: sortedFolders, presets: sortedPresets)
    }
}

/// Builds a deterministic, alphabetically sorted folder hierarchy from flat preset entries
/// and optional empty relative folder paths (e.g. `["film", "film/kodak"]`).
public func buildPresetTree(from entries: [PresetEntry], extraFolders: [String] = []) -> PresetFolderNode {
    let root = MutableFolderNode(id: "", name: "")

    func ensureFolderPath(_ folderParts: [String]) -> MutableFolderNode {
        var current = root
        var prefix = ""
        for folderName in folderParts where !folderName.isEmpty {
            prefix = prefix.isEmpty ? folderName : "\(prefix)/\(folderName)"
            if let existing = current.children[folderName] {
                current = existing
            } else {
                let node = MutableFolderNode(id: prefix, name: folderName)
                current.children[folderName] = node
                current = node
            }
        }
        return current
    }

    for folderPath in extraFolders {
        let parts = folderPath.split(separator: "/").map(String.init)
        _ = ensureFolderPath(parts)
    }

    for entry in entries {
        let parts = entry.relPath.split(separator: "/").map(String.init)
        guard parts.count > 1 else {
            root.presets.append(entry)
            continue
        }
        let target = ensureFolderPath(Array(parts.dropLast()))
        target.presets.append(entry)
    }

    return root.freeze()
}

/// Filters preset entries case-insensitively by friendly name or relative path.
public func filterPresets(_ entries: [PresetEntry], query: String) -> [PresetEntry] {
    let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
    guard !trimmed.isEmpty else {
        return entries
    }
    return entries.filter { entry in
        entry.name.localizedCaseInsensitiveContains(trimmed) ||
            entry.relPath.localizedCaseInsensitiveContains(trimmed)
    }
}

/// Flattens a preset folder tree into the exact visual order rendered in the sidebar:
/// root presets first, then each subfolder recursively (subfolders followed by presets).
public func flattenPresetTree(_ root: PresetFolderNode) -> [PresetEntry] {
    var result: [PresetEntry] = root.presets
    for folder in root.subfolders {
        appendFolder(folder, to: &result)
    }
    return result
}

private func appendFolder(_ folder: PresetFolderNode, to result: inout [PresetEntry]) {
    for sub in folder.subfolders {
        appendFolder(sub, to: &result)
    }
    result.append(contentsOf: folder.presets)
}
