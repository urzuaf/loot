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

/// Builds a deterministic, alphabetically sorted folder hierarchy from flat preset entries.
public func buildPresetTree(from entries: [PresetEntry]) -> PresetFolderNode {
    let root = MutableFolderNode(id: "", name: "")

    for entry in entries {
        let parts = entry.relPath.split(separator: "/").map(String.init)
        guard parts.count > 1 else {
            root.presets.append(entry)
            continue
        }

        var current = root
        var prefix = ""
        for folderName in parts.dropLast() {
            prefix = prefix.isEmpty ? folderName : "\(prefix)/\(folderName)"
            if let existing = current.children[folderName] {
                current = existing
            } else {
                let node = MutableFolderNode(id: prefix, name: folderName)
                current.children[folderName] = node
                current = node
            }
        }
        current.presets.append(entry)
    }

    return root.freeze()
}
