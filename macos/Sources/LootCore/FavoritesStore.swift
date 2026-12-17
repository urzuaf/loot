import Foundation

/// Persists favorite preset relative paths (`relPath`) in a portable JSON file (`~/.loot/favorites.json`).
public final class FavoritesStore: @unchecked Sendable {
    private let fileURL: URL
    private let lock = NSLock()
    private var favorites: Set<String>

    public static var defaultFileURL: URL {
        FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent(".loot", isDirectory: true)
            .appendingPathComponent("favorites.json")
    }

    public init(fileURL: URL = FavoritesStore.defaultFileURL) {
        self.fileURL = fileURL
        self.favorites = Self.load(from: fileURL)
    }

    public func all() -> Set<String> {
        lock.lock()
        defer { lock.unlock() }
        return favorites
    }

    public func isFavorite(_ relPath: String) -> Bool {
        lock.lock()
        defer { lock.unlock() }
        return favorites.contains(relPath)
    }

    @discardableResult
    public func toggle(_ relPath: String) -> Bool {
        lock.lock()
        let isNowFav: Bool
        if favorites.contains(relPath) {
            favorites.remove(relPath)
            isNowFav = false
        } else {
            favorites.insert(relPath)
            isNowFav = true
        }
        let snapshot = favorites
        lock.unlock()
        save(snapshot)
        return isNowFav
    }

    public func rename(from oldRelPath: String, to newRelPath: String) {
        lock.lock()
        guard favorites.remove(oldRelPath) != nil else {
            lock.unlock()
            return
        }
        favorites.insert(newRelPath)
        let snapshot = favorites
        lock.unlock()
        save(snapshot)
    }

    /// Updates all favorited paths under `oldFolderRelPath` when a folder is renamed.
    public func renameFolderPrefix(from oldFolderRelPath: String, to newFolderRelPath: String) {
        let oldPrefix = oldFolderRelPath + "/"
        let newPrefix = newFolderRelPath + "/"

        lock.lock()
        var changed = false
        var updated: Set<String> = []
        for path in favorites {
            if path.hasPrefix(oldPrefix) {
                updated.insert(newPrefix + path.dropFirst(oldPrefix.count))
                changed = true
            } else {
                updated.insert(path)
            }
        }
        if changed {
            favorites = updated
        }
        let snapshot = favorites
        lock.unlock()
        if changed {
            save(snapshot)
        }
    }

    public func remove(_ relPath: String) {
        lock.lock()
        guard favorites.remove(relPath) != nil else {
            lock.unlock()
            return
        }
        let snapshot = favorites
        lock.unlock()
        save(snapshot)
    }

    private static func load(from url: URL) -> Set<String> {
        guard let data = try? Data(contentsOf: url),
              let list = try? JSONDecoder().decode([String].self, from: data) else {
            return []
        }
        return Set(list)
    }

    private func save(_ snapshot: Set<String>) {
        let dir = fileURL.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        let sorted = snapshot.sorted()
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        if let data = try? encoder.encode(sorted) {
            try? data.write(to: fileURL, options: .atomic)
        }
    }
}
