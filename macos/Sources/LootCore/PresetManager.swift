import Foundation

/// Errors thrown by `PresetManager` file and folder operations.
public enum PresetManagerError: Error, LocalizedError, Sendable {
    case invalidName(String)
    case destinationExists(String)
    case fileNotFound(String)

    public var errorDescription: String? {
        switch self {
        case .invalidName(let name):
            return "Invalid name \"\(name)\""
        case .destinationExists(let path):
            return "An item already exists at \(path)"
        case .fileNotFound(let path):
            return "Item not found at \(path)"
        }
    }
}

/// Manages `.xmp` and `.cube` preset files and folders inside the user's presets directory.
public struct PresetManager: Sendable {
    public init() {}

    /// Copies supported `.xmp` and `.cube` files into `presetsRoot` (or `subfolder`),
    /// auto-disambiguating colliding filenames (`name-2.xmp`) instead of overwriting.
    @discardableResult
    public func importPresets(
        from urls: [URL],
        into presetsRoot: URL,
        subfolder: String? = nil
    ) throws -> Int {
        let fm = FileManager.default
        let destDir = targetDirectory(root: presetsRoot, subfolder: subfolder)
        try fm.createDirectory(at: destDir, withIntermediateDirectories: true)

        var imported = 0
        for src in urls {
            let ext = src.pathExtension.lowercased()
            guard ext == "xmp" || ext == "cube" else { continue }

            let base = src.deletingPathExtension().lastPathComponent
            let destURL = uniqueDestinationURL(in: destDir, baseName: base, ext: src.pathExtension)
            try fm.copyItem(at: src, to: destURL)
            imported += 1
        }
        return imported
    }

    /// Creates a new folder inside `presetsRoot` (or `parentSubfolder`).
    @discardableResult
    public func createFolder(
        named rawName: String,
        inside presetsRoot: URL,
        parentSubfolder: String? = nil
    ) throws -> URL {
        let name = try validateSinglePathComponent(rawName)
        let parent = targetDirectory(root: presetsRoot, subfolder: parentSubfolder)
        let folderURL = parent.appendingPathComponent(name, isDirectory: true)
        if FileManager.default.fileExists(atPath: folderURL.path) {
            throw PresetManagerError.destinationExists(folderURL.lastPathComponent)
        }
        try FileManager.default.createDirectory(at: folderURL, withIntermediateDirectories: true)
        return folderURL
    }

    /// Renames a `.xmp` or `.cube` preset file and updates its embedded `<crs:Name>` or `TITLE`
    /// metadata so the new name appears immediately in the sidebar after sync.
    @discardableResult
    public func renamePreset(at sourcePath: String, newBaseName rawName: String) throws -> URL {
        let newBase = try validateSinglePathComponent(rawName)
        let fm = FileManager.default
        let srcURL = URL(fileURLWithPath: sourcePath)
        guard fm.fileExists(atPath: srcURL.path) else {
            throw PresetManagerError.fileNotFound(sourcePath)
        }

        let ext = srcURL.pathExtension
        let destURL = srcURL.deletingLastPathComponent().appendingPathComponent("\(newBase).\(ext)")
        if srcURL.standardizedFileURL != destURL.standardizedFileURL {
            if fm.fileExists(atPath: destURL.path) {
                throw PresetManagerError.destinationExists(destURL.lastPathComponent)
            }
            try fm.moveItem(at: srcURL, to: destURL)
        }

        // Update embedded display name so `loot sync` picks up the new name.
        let extLower = ext.lowercased()
        if extLower == "xmp" {
            updateXMPName(at: destURL, newName: newBase)
        } else if extLower == "cube" {
            updateDotCubeTitle(at: destURL, newTitle: newBase)
        }
        return destURL
    }

    /// Renames a folder identified by its relative path inside `presetsRoot`.
    @discardableResult
    public func renameFolder(relPath: String, newName rawName: String, inside presetsRoot: URL) throws -> URL {
        let newName = try validateSinglePathComponent(rawName)
        let fm = FileManager.default
        let srcURL = presetsRoot.appendingPathComponent(relPath, isDirectory: true)
        guard fm.fileExists(atPath: srcURL.path) else {
            throw PresetManagerError.fileNotFound(relPath)
        }

        let destURL = srcURL.deletingLastPathComponent().appendingPathComponent(newName, isDirectory: true)
        if srcURL.standardizedFileURL == destURL.standardizedFileURL {
            return destURL
        }
        if fm.fileExists(atPath: destURL.path) {
            throw PresetManagerError.destinationExists(newName)
        }
        try fm.moveItem(at: srcURL, to: destURL)
        return destURL
    }

    /// Moves a preset file to `toSubfolder` (or root if `nil`/empty) inside `presetsRoot`.
    @discardableResult
    public func movePreset(at sourcePath: String, toSubfolder subfolder: String?, inside presetsRoot: URL) throws -> URL {
        let fm = FileManager.default
        let srcURL = URL(fileURLWithPath: sourcePath)
        guard fm.fileExists(atPath: srcURL.path) else {
            throw PresetManagerError.fileNotFound(sourcePath)
        }

        let destDir = targetDirectory(root: presetsRoot, subfolder: subfolder)
        try fm.createDirectory(at: destDir, withIntermediateDirectories: true)

        if srcURL.deletingLastPathComponent().standardizedFileURL == destDir.standardizedFileURL {
            return srcURL
        }

        let base = srcURL.deletingPathExtension().lastPathComponent
        let destURL = uniqueDestinationURL(in: destDir, baseName: base, ext: srcURL.pathExtension)
        try fm.moveItem(at: srcURL, to: destURL)
        return destURL
    }

    /// Moves a preset file to the macOS Trash (recoverable).
    public func trashPreset(at sourcePath: String) throws {
        let url = URL(fileURLWithPath: sourcePath)
        try FileManager.default.trashItem(at: url, resultingItemURL: nil)
    }

    /// Moves a folder (and its presets) to the macOS Trash (recoverable).
    public func trashFolder(relPath: String, inside presetsRoot: URL) throws {
        let url = presetsRoot.appendingPathComponent(relPath, isDirectory: true)
        try FileManager.default.trashItem(at: url, resultingItemURL: nil)
    }

    /// Lists all relative subfolder paths inside `presetsRoot` (including empty folders),
    /// sorted alphabetically and normalized with `/`.
    public func listSubfolders(inside presetsRoot: URL) -> [String] {
        let fm = FileManager.default
        guard let enumerator = fm.enumerator(
            at: presetsRoot,
            includingPropertiesForKeys: [.isDirectoryKey],
            options: [.skipsHiddenFiles]
        ) else {
            return []
        }

        let rootPath = presetsRoot.standardizedFileURL.path
        var folders: [String] = []
        for case let url as URL in enumerator {
            guard let vals = try? url.resourceValues(forKeys: [.isDirectoryKey]),
                  vals.isDirectory == true else { continue }
            let fullPath = url.standardizedFileURL.path
            guard fullPath.hasPrefix(rootPath + "/") else { continue }
            let rel = String(fullPath.dropFirst(rootPath.count + 1))
            if !rel.isEmpty {
                folders.append(rel)
            }
        }
        return folders.sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
    }

    // MARK: - Helpers

    private func targetDirectory(root: URL, subfolder: String?) -> URL {
        guard let subfolder, !subfolder.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return root
        }
        return root.appendingPathComponent(subfolder, isDirectory: true)
    }

    private func validateSinglePathComponent(_ raw: String) throws -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              trimmed != ".",
              trimmed != "..",
              !trimmed.contains("/"),
              !trimmed.contains("\\"),
              !trimmed.contains(":") else {
            throw PresetManagerError.invalidName(raw)
        }
        return trimmed
    }

    private func uniqueDestinationURL(in dir: URL, baseName: String, ext: String) -> URL {
        let fm = FileManager.default
        var candidate = dir.appendingPathComponent("\(baseName).\(ext)")
        var suffix = 2
        while fm.fileExists(atPath: candidate.path) {
            candidate = dir.appendingPathComponent("\(baseName)-\(suffix).\(ext)")
            suffix += 1
        }
        return candidate
    }

    private func updateXMPName(at url: URL, newName: String) {
        guard let text = try? String(contentsOf: url, encoding: .utf8) else { return }
        let escaped = newName
            .replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")

        // Replace text inside `<crs:Name>...<rdf:li ...>OLD</rdf:li>...</crs:Name>` if present.
        let pattern = #"(<crs:Name>[\s\S]*?<rdf:li\b[^>]*>)([\s\S]*?)(</rdf:li>[\s\S]*?</crs:Name>)"#
        guard let regex = try? NSRegularExpression(pattern: pattern),
              let match = regex.firstMatch(in: text, range: NSRange(text.startIndex..., in: text)),
              let range = Range(match.range(at: 2), in: text) else {
            return
        }
        var updated = text
        updated.replaceSubrange(range, with: escaped)
        try? updated.write(to: url, atomically: true, encoding: .utf8)
    }

    private func updateDotCubeTitle(at url: URL, newTitle: String) {
        guard let text = try? String(contentsOf: url, encoding: .utf8) else { return }
        let safeTitle = newTitle.replacingOccurrences(of: "\"", with: "")
        var lines = text.components(separatedBy: .newlines)
        var replaced = false
        for i in lines.indices {
            if lines[i].trimmingCharacters(in: .whitespaces).hasPrefix("TITLE") {
                lines[i] = "TITLE \"\(safeTitle)\""
                replaced = true
                break
            }
        }
        if !replaced {
            lines.insert("TITLE \"\(safeTitle)\"", at: 0)
        }
        try? lines.joined(separator: "\n").write(to: url, atomically: true, encoding: .utf8)
    }
}
