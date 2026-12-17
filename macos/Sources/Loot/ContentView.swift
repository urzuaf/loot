import AppKit
import CoreImage
import LootCore
import SwiftUI
import UniformTypeIdentifiers

enum SidebarDropTarget: Hashable, Sendable {
    case root
    case folder(String)
}

struct DropTargetRegion: Equatable, Sendable {
    let target: SidebarDropTarget
    let frame: CGRect
}

private struct DropTargetRegionsKey: PreferenceKey {
    static let defaultValue: [DropTargetRegion] = []
    static func reduce(value: inout [DropTargetRegion], nextValue: () -> [DropTargetRegion]) {
        value.append(contentsOf: nextValue())
    }
}

private extension View {
    func sidebarDropRegion(_ target: SidebarDropTarget) -> some View {
        background(
            GeometryReader { geo in
                Color.clear.preference(
                    key: DropTargetRegionsKey.self,
                    value: [DropTargetRegion(target: target, frame: geo.frame(in: .named("sidebarContent")))]
                )
            }
        )
    }
}

/// Pure in-sidebar drag state driven by SwiftUI DragGesture (avoids AppKit NSDraggingSession
/// mouse-up stalls on macOS while preserving pixel-accurate folder/root drop regions).
@MainActor
final class SidebarDragState: ObservableObject {
    @Published var draggedEntry: PresetEntry?
    @Published var location: CGPoint = .zero
    @Published var hoveredTarget: SidebarDropTarget?
    var regions: [DropTargetRegion] = []

    func update(entry: PresetEntry, at point: CGPoint) {
        if draggedEntry?.id != entry.id {
            draggedEntry = entry
        }
        location = point
        hoveredTarget = resolveTarget(at: point, for: entry)
    }

    func finish(at point: CGPoint, for entry: PresetEntry) -> SidebarDropTarget? {
        let target = resolveTarget(at: point, for: entry)
        draggedEntry = nil
        hoveredTarget = nil
        return target
    }

    func cancel() {
        draggedEntry = nil
        hoveredTarget = nil
    }

    private func resolveTarget(at point: CGPoint, for entry: PresetEntry) -> SidebarDropTarget? {
        // Pick the smallest (innermost) container rect under the cursor.
        let matching = regions
            .filter { $0.frame.contains(point) }
            .min { ($0.frame.width * $0.frame.height) < ($1.frame.width * $1.frame.height) }

        guard let target = matching?.target else { return nil }
        if target == currentTarget(for: entry) { return nil }
        return target
    }

    private func currentTarget(for entry: PresetEntry) -> SidebarDropTarget {
        let parts = entry.relPath.split(separator: "/")
        if parts.count <= 1 { return .root }
        return .folder(parts.dropLast().joined(separator: "/"))
    }
}

enum SidebarSelection: Hashable {
    case original
    case favorite(PresetEntry)
    case preset(PresetEntry)

    var presetEntry: PresetEntry? {
        switch self {
        case .original: return nil
        case .favorite(let entry), .preset(let entry): return entry
        }
    }

    var presetID: String? {
        presetEntry?.id
    }

    var isFavoriteSection: Bool {
        if case .favorite = self { return true }
        return false
    }
}

@MainActor
final class LibraryViewModel: ObservableObject {
    @Published var entries: [PresetEntry] = []
    @Published var subfolders: [String] = []
    @Published var favorites: Set<String> = []
    @Published var searchText: String = ""
    @Published var selection: SidebarSelection? = .original {
        didSet {
            // Skip GPU re-render when the same LUT is still active (e.g. moved or un-starred).
            if let oldE = oldValue?.presetEntry,
               let newE = selection?.presetEntry,
               oldE.id == newE.id,
               oldE.rgba32fPath == newE.rgba32fPath {
                return
            }
            renderCurrentSelection()
        }
    }
    @Published var intensity: Double = 1.0 {
        didSet { renderCurrentSelection() }
    }
    @Published var isHoldingBefore: Bool = false
    @Published var isSideBySide: Bool = false
    @Published var zoomScale: CGFloat = 1.0

    @Published var originalPreviewImage: NSImage?
    @Published var renderedImage: NSImage?
    @Published var sourcePhotoURL: URL?
    @Published var photoName: String?
    @Published var photoResolution: String?
    @Published var activePresetsDir: String = ""
    @Published var customPresetsDir: String?
    @Published var statusText: String = "Ready"
    @Published var engineVersion: String = ""
    @Published var isSyncing: Bool = false
    @Published var isExporting: Bool = false
    @Published var errorMessage: String?

    let bridge = LootBridge()
    private let renderer = LUTRenderer()
    private let presetManager = PresetManager()
    private let favoritesStore = FavoritesStore()
    private var previewSourceImage: CIImage?

    private static let maxPreviewDimension: CGFloat = 2400
    private static let customPresetsDirKey = "loot.customPresetsDir"

    init() {
        let saved = UserDefaults.standard.string(forKey: Self.customPresetsDirKey)
        if let saved, !saved.isEmpty {
            self.customPresetsDir = saved
        }
        self.favorites = favoritesStore.all()
    }

    var activePresetsURL: URL? {
        let path = activePresetsDir.isEmpty ? customPresetsDir : activePresetsDir
        guard let path, !path.isEmpty else { return nil }
        return URL(fileURLWithPath: path, isDirectory: true)
    }

    var filteredEntries: [PresetEntry] {
        filterPresets(entries, query: searchText)
    }

    var favoriteEntries: [PresetEntry] {
        filteredEntries.filter { favorites.contains($0.relPath) }
    }

    var filteredTree: PresetFolderNode {
        let extra = isSearching ? [] : subfolders
        return buildPresetTree(from: filteredEntries, extraFolders: extra)
    }

    var isSearching: Bool {
        !searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var hasActivePreset: Bool {
        activePreset != nil
    }

    var activePreset: PresetEntry? {
        selection?.presetEntry
    }

    var activePresetName: String {
        activePreset?.name ?? "Original"
    }

    func isSelected(_ entry: PresetEntry, inFavorites: Bool) -> Bool {
        guard let selection else { return false }
        switch selection {
        case .favorite(let sel): return inFavorites && sel.id == entry.id
        case .preset(let sel): return !inFavorites && sel.id == entry.id
        case .original: return false
        }
    }

    func isFavorite(_ entry: PresetEntry) -> Bool {
        favorites.contains(entry.relPath)
    }

    func toggleFavorite(_ entry: PresetEntry) {
        favoritesStore.toggle(entry.relPath)
        favorites = favoritesStore.all()
        if case .favorite(let sel) = selection, sel.id == entry.id, !favorites.contains(entry.relPath) {
            selection = .preset(entry)
        }
    }

    func stepSelection(delta: Int) {
        let ordered: [SidebarSelection] =
            [.original]
            + favoriteEntries.map { .favorite($0) }
            + flattenPresetTree(filteredTree).map { .preset($0) }
        guard !ordered.isEmpty else { return }
        let currentIndex = selection.flatMap { cur in
            ordered.firstIndex { item in
                switch (cur, item) {
                case (.original, .original): return true
                case (.favorite(let a), .favorite(let b)): return a.id == b.id
                case (.preset(let a), .preset(let b)): return a.id == b.id
                default: return false
                }
            }
        } ?? 0
        let nextIndex = max(0, min(ordered.count - 1, currentIndex + delta))
        if nextIndex != currentIndex {
            selection = ordered[nextIndex]
        }
    }

    func zoomIn() { zoomScale = min(4.0, zoomScale * 1.25) }
    func zoomOut() { zoomScale = max(1.0, zoomScale / 1.25) }
    func resetZoom() { zoomScale = 1.0 }

    func sync(silent: Bool = false, selectingRelPath: String? = nil) async {
        if !silent {
            isSyncing = true
            errorMessage = nil
            statusText = "Syncing presets..."
        }
        defer {
            if !silent { isSyncing = false }
        }

        let env = ProcessInfo.processInfo.environment
        let presetsDir = env["LOOT_PRESETS_DIR"] ?? customPresetsDir
        let cacheDir = env["LOOT_CACHE_DIR"]

        do {
            let payload = try await bridge.sync(presetsDir: presetsDir, cacheDir: cacheDir)
            if payload.generated > 0 || !silent {
                renderer.clearLUTCache()
            }
            entries = payload.entries
            activePresetsDir = payload.presetsDir
            engineVersion = payload.engineVersion
            subfolders = presetManager.listSubfolders(inside: URL(fileURLWithPath: payload.presetsDir, isDirectory: true))
            favorites = favoritesStore.all()

            let wasFavSection = selection?.isFavoriteSection ?? false
            if let targetRel = selectingRelPath,
               let matched = entries.first(where: { $0.relPath == targetRel }) {
                selection = (wasFavSection && favorites.contains(matched.relPath)) ? .favorite(matched) : .preset(matched)
            } else if let current = selection?.presetEntry {
                if let updated = entries.first(where: { $0.id == current.id || $0.relPath == current.relPath }) {
                    selection = (wasFavSection && favorites.contains(updated.relPath)) ? .favorite(updated) : .preset(updated)
                } else {
                    selection = .original
                }
            } else if !silent {
                renderCurrentSelection()
            }

            if !silent {
                statusText = "\(payload.entries.count) presets · engine \(payload.engineVersion)"
            }
        } catch {
            if !silent {
                errorMessage = error.localizedDescription
                statusText = "Sync failed"
            }
        }
    }

    // MARK: - Preset & Folder Management

    func importPresetsPanel(intoSubfolder subfolder: String? = nil) {
        let panel = NSOpenPanel()
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = true
        panel.allowedContentTypes = [
            UTType(filenameExtension: "xmp") ?? .xml,
            UTType(filenameExtension: "cube") ?? .plainText,
        ]
        panel.prompt = "Import Presets"

        if panel.runModal() == .OK, !panel.urls.isEmpty {
            importPresetURLs(panel.urls, intoSubfolder: subfolder)
        }
    }

    func importPresetURLs(_ urls: [URL], intoSubfolder subfolder: String? = nil) {
        guard let root = activePresetsURL else { return }
        do {
            let count = try presetManager.importPresets(from: urls, into: root, subfolder: subfolder)
            if count > 0 {
                statusText = "Imported \(count) preset(s)"
                Task { await sync() }
            }
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Import failed"
        }
    }

    func createFolder(named name: String, parentSubfolder: String? = nil) {
        guard let root = activePresetsURL else { return }
        do {
            _ = try presetManager.createFolder(named: name, inside: root, parentSubfolder: parentSubfolder)
            subfolders = presetManager.listSubfolders(inside: root)
            statusText = "Created folder \"\(name)\""
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Failed to create folder"
        }
    }

    func renamePreset(_ entry: PresetEntry, to newName: String) {
        guard let root = activePresetsURL else { return }
        let wasSelected = activePreset?.id == entry.id
        do {
            let newURL = try presetManager.renamePreset(at: entry.sourcePath, newBaseName: newName)
            let newRel = relativePath(of: newURL, inside: root)
            favoritesStore.rename(from: entry.relPath, to: newRel)
            favorites = favoritesStore.all()
            statusText = "Renamed to \"\(newName)\""
            Task { await sync(selectingRelPath: wasSelected ? newRel : nil) }
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Rename failed"
        }
    }

    func renameFolder(relPath: String, to newName: String) {
        guard let root = activePresetsURL else { return }
        do {
            let newURL = try presetManager.renameFolder(relPath: relPath, newName: newName, inside: root)
            let newRel = relativePath(of: newURL, inside: root)
            favoritesStore.renameFolderPrefix(from: relPath, to: newRel)
            favorites = favoritesStore.all()
            statusText = "Renamed folder to \"\(newName)\""
            Task { await sync() }
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Rename folder failed"
        }
    }

    func movePreset(_ entry: PresetEntry, toSubfolder subfolder: String?) {
        guard let root = activePresetsURL else { return }
        let wasSelected = activePreset?.id == entry.id
        do {
            let newURL = try presetManager.movePreset(at: entry.sourcePath, toSubfolder: subfolder, inside: root)
            let newRel = relativePath(of: newURL, inside: root)
            guard newRel != entry.relPath else { return }

            // Optimistic UI update: move immediately in memory (0 ms) without re-rendering GPU image.
            let movedEntry = PresetEntry(
                id: entry.id,
                name: entry.name,
                format: entry.format,
                relPath: newRel,
                sourcePath: newURL.path,
                cubePath: entry.cubePath,
                rgba32fPath: entry.rgba32fPath,
                lutSize: entry.lutSize
            )
            if let idx = entries.firstIndex(where: { $0.id == entry.id }) {
                entries[idx] = movedEntry
            }
            if wasSelected {
                selection = (selection?.isFavoriteSection == true) ? .favorite(movedEntry) : .preset(movedEntry)
            }
            favoritesStore.rename(from: entry.relPath, to: newRel)
            favorites = favoritesStore.all()
            statusText = "Moved \"\(entry.name)\""

            // Persist updated relPath to index.json silently in the background.
            Task { await sync(silent: true, selectingRelPath: wasSelected ? newRel : nil) }
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Move failed"
        }
    }

    @discardableResult
    func movePreset(byID id: String, toSubfolder subfolder: String?) -> Bool {
        guard let entry = entries.first(where: { $0.id == id }) else { return false }
        movePreset(entry, toSubfolder: subfolder)
        return true
    }

    func trashPreset(_ entry: PresetEntry) {
        do {
            try presetManager.trashPreset(at: entry.sourcePath)
            favoritesStore.remove(entry.relPath)
            favorites = favoritesStore.all()
            entries.removeAll { $0.id == entry.id }
            if activePreset?.id == entry.id {
                selection = .original
            }
            statusText = "Moved \"\(entry.name)\" to Trash"
            Task { await sync(silent: true) }
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Failed to move to Trash"
        }
    }

    func trashFolder(relPath: String) {
        guard let root = activePresetsURL else { return }
        do {
            try presetManager.trashFolder(relPath: relPath, inside: root)
            statusText = "Moved folder \"\(relPath)\" to Trash"
            Task { await sync() }
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Failed to move folder to Trash"
        }
    }

    func revealFileInFinder(_ path: String) {
        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
    }

    private func relativePath(of url: URL, inside root: URL) -> String {
        let rootPath = root.standardizedFileURL.path + "/"
        let full = url.standardizedFileURL.path
        if full.hasPrefix(rootPath) {
            return String(full.dropFirst(rootPath.count))
        }
        return url.lastPathComponent
    }

    // MARK: - Presets Directory Selection

    func choosePresetsFolder() {
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.allowsMultipleSelection = false
        panel.prompt = "Select Presets Folder"

        if panel.runModal() == .OK, let url = panel.url {
            customPresetsDir = url.path
            UserDefaults.standard.set(url.path, forKey: Self.customPresetsDirKey)
            Task { await sync() }
        }
    }

    func resetToDefaultPresetsFolder() {
        customPresetsDir = nil
        UserDefaults.standard.removeObject(forKey: Self.customPresetsDirKey)
        Task { await sync() }
    }

    func revealPresetsInFinder() {
        guard let url = activePresetsURL else { return }
        NSWorkspace.shared.open(url)
    }

    // MARK: - Photo Loading & Export

    func openPhotoPanel() {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [.image]
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        panel.prompt = "Open Photo"

        if panel.runModal() == .OK, let url = panel.url {
            loadPhoto(from: url)
        }
    }

    func loadPhoto(from url: URL) {
        do {
            let fullImage = try renderer.loadImage(from: url)
            let extent = fullImage.extent.integral
            sourcePhotoURL = url
            photoName = url.lastPathComponent
            photoResolution = "\(Int(extent.width)) × \(Int(extent.height))"
            let scaled = renderer.downscale(fullImage, maxDimension: Self.maxPreviewDimension)
            previewSourceImage = scaled
            originalPreviewImage = renderer.renderNSImage(scaled)
            zoomScale = 1.0
            errorMessage = nil
            renderCurrentSelection()
            statusText = "Loaded \(url.lastPathComponent)"
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Failed to open photo"
        }
    }

    func exportCurrentPhoto() {
        guard let sourcePhotoURL, !isExporting else { return }

        let panel = NSSavePanel()
        panel.allowedContentTypes = [.jpeg, .png, .heic]
        panel.canCreateDirectories = true
        panel.prompt = "Export"

        let base = sourcePhotoURL.deletingPathExtension().lastPathComponent
        let suffix = sanitizeFilename(activePresetName)
        panel.nameFieldStringValue = "\(base)_\(suffix).jpg"

        guard panel.runModal() == .OK, let destURL = panel.url else { return }

        let format = ExportFormat.from(url: destURL)
        let selectedEntry = activePreset
        let currentIntensity = intensity
        let rendererRef = renderer

        isExporting = true
        errorMessage = nil
        statusText = "Exporting \(destURL.lastPathComponent)…"

        Task {
            do {
                try await Task.detached(priority: .userInitiated) {
                    try rendererRef.exportImage(
                        sourceURL: sourcePhotoURL,
                        entry: selectedEntry,
                        intensity: currentIntensity,
                        to: destURL,
                        format: format,
                        jpegQuality: 0.95
                    )
                }.value
                statusText = "Exported \(destURL.lastPathComponent)"
            } catch {
                errorMessage = error.localizedDescription
                statusText = "Export failed"
            }
            isExporting = false
        }
    }

    private func sanitizeFilename(_ name: String) -> String {
        let allowed = CharacterSet.alphanumerics.union(CharacterSet(charactersIn: "-_"))
        let cleaned = name.unicodeScalars.map { scalar -> String in
            if allowed.contains(scalar) { return String(scalar) }
            if scalar == " " { return "_" }
            return ""
        }.joined()
        return cleaned.isEmpty ? "graded" : cleaned
    }

    func renderCurrentSelection() {
        guard let previewSourceImage else {
            renderedImage = nil
            return
        }

        switch selection {
        case .preset(let entry), .favorite(let entry):
            do {
                let lutData = try renderer.loadLUTData(for: entry)
                let graded = renderer.applyLUT(
                    to: previewSourceImage,
                    rgba32fData: lutData,
                    lutSize: entry.lutSize,
                    intensity: intensity
                )
                renderedImage = renderer.renderNSImage(graded)
                statusText = entry.name
            } catch {
                errorMessage = error.localizedDescription
                renderedImage = originalPreviewImage
            }
        default:
            renderedImage = originalPreviewImage
            if let photoName {
                statusText = "\(photoName) · Original"
            }
        }
    }
}

struct SidebarSectionHeader: View {
    let title: String
    var highlighted: Bool = false

    var body: some View {
        HStack {
            Text(title)
                .font(.caption.weight(.semibold))
                .foregroundStyle(highlighted ? Color.accentColor : .secondary)
            Spacer()
        }
        .padding(.horizontal, 10)
        .padding(.top, 12)
        .padding(.bottom, 4)
    }
}

struct PresetRowView: View {
    let entry: PresetEntry
    var inFavorites: Bool = false
    @ObservedObject var model: LibraryViewModel
    @ObservedObject var dragState: SidebarDragState
    let onPrompt: (NamePromptAction) -> Void
    @State private var isHovered = false
    @GestureState private var isDraggingGesture = false

    var body: some View {
        let selected = model.isSelected(entry, inFavorites: inFavorites)
        let fav = model.isFavorite(entry)
        let isBeingDragged = dragState.draggedEntry?.id == entry.id

        HStack(spacing: 6) {
            Image(systemName: entry.format == "cube" ? "cube" : "slider.horizontal.3")
                .font(.caption)
                .foregroundStyle(selected ? .white.opacity(0.85) : .secondary)
                .frame(width: 14)

            Text(entry.name)
                .font(.subheadline)
                .foregroundStyle(selected ? .white : .primary)
                .lineLimit(1)

            Spacer(minLength: 4)

            Button {
                model.toggleFavorite(entry)
            } label: {
                Image(systemName: fav ? "star.fill" : "star")
                    .font(.caption2)
                    .foregroundStyle(
                        fav ? .yellow : (selected ? .white.opacity(0.55) : .secondary.opacity(isHovered ? 0.8 : 0.35))
                    )
            }
            .buttonStyle(.plain)
            .help(fav ? "Remove from Favorites" : "Add to Favorites")

            Text(entry.format.uppercased())
                .font(.system(size: 9, weight: .medium, design: .monospaced))
                .foregroundStyle(selected ? .white.opacity(0.9) : .secondary)
                .padding(.horizontal, 5)
                .padding(.vertical, 1.5)
                .background(
                    selected ? AnyShapeStyle(.white.opacity(0.2)) : AnyShapeStyle(.quaternary),
                    in: Capsule()
                )
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 5)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            RoundedRectangle(cornerRadius: 6, style: .continuous)
                .fill(selected ? Color.accentColor : (isHovered ? Color.primary.opacity(0.06) : .clear))
        )
        .opacity(isBeingDragged ? 0.35 : 1.0)
        .contentShape(Rectangle())
        .onHover { isHovered = $0 }
        .onTapGesture {
            NSApp.keyWindow?.makeFirstResponder(nil)
            model.selection = inFavorites ? .favorite(entry) : .preset(entry)
        }
        .gesture(
            DragGesture(minimumDistance: 6, coordinateSpace: .named("sidebarContent"))
                .updating($isDraggingGesture) { _, state, _ in
                    state = true
                }
                .onChanged { value in
                    dragState.update(entry: entry, at: value.location)
                }
                .onEnded { value in
                    if let target = dragState.finish(at: value.location, for: entry) {
                        switch target {
                        case .root:
                            model.movePreset(entry, toSubfolder: nil)
                        case .folder(let folderID):
                            model.movePreset(entry, toSubfolder: folderID)
                        }
                    }
                }
        )
        .onChange(of: isDraggingGesture) { _, active in
            if !active && dragState.draggedEntry?.id == entry.id {
                dragState.cancel()
            }
        }
        .contextMenu {
            Button {
                model.toggleFavorite(entry)
            } label: {
                Label(
                    fav ? "Remove from Favorites" : "Add to Favorites",
                    systemImage: fav ? "star.slash" : "star"
                )
            }

            Button {
                onPrompt(.renamePreset(entry: entry))
            } label: {
                Label("Rename Preset…", systemImage: "pencil")
            }

            Menu {
                Button("Root (No Folder)") {
                    model.movePreset(entry, toSubfolder: nil)
                }
                if !model.subfolders.isEmpty {
                    Divider()
                    ForEach(model.subfolders, id: \.self) { folder in
                        Button(folder) {
                            model.movePreset(entry, toSubfolder: folder)
                        }
                    }
                }
            } label: {
                Label("Move to Folder", systemImage: "folder")
            }

            Divider()

            Button {
                model.revealFileInFinder(entry.sourcePath)
            } label: {
                Label("Reveal in Finder", systemImage: "magnifyingglass")
            }

            Button(role: .destructive) {
                model.trashPreset(entry)
            } label: {
                Label("Move to Trash", systemImage: "trash")
            }
        }
    }
}

/// Real VStack container for a folder so dropping anywhere inside its bounds
/// (header, rows, or gaps between items) moves the preset into this folder.
struct FolderContainerView: View {
    let folder: PresetFolderNode
    let depth: Int
    let forceExpand: Bool
    @ObservedObject var model: LibraryViewModel
    @ObservedObject var dragState: SidebarDragState
    let onPrompt: (NamePromptAction) -> Void
    @State private var isExpanded = true

    private var expanded: Bool { forceExpand || isExpanded }
    private var isDropTargeted: Bool { dragState.hoveredTarget == .folder(folder.id) }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // Folder header row
            HStack(spacing: 6) {
                Image(systemName: "chevron.right")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(.secondary)
                    .rotationEffect(.degrees(expanded ? 90 : 0))
                    .frame(width: 12)

                Image(systemName: isDropTargeted ? "folder.fill" : "folder")
                    .font(.subheadline)
                    .foregroundStyle(isDropTargeted ? Color.accentColor : .secondary)

                Text(folder.name)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(isDropTargeted ? Color.accentColor : .primary)
                    .lineLimit(1)

                Spacer()

                Text("\(folder.totalPresetCount)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.tertiary)
            }
            .padding(.horizontal, 8)
            .padding(.vertical, 5)
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
            .onTapGesture {
                withAnimation(.easeInOut(duration: 0.14)) {
                    isExpanded.toggle()
                }
            }
            .contextMenu {
                Button {
                    model.importPresetsPanel(intoSubfolder: folder.id)
                } label: {
                    Label("Import Presets Here…", systemImage: "square.and.arrow.down")
                }

                Button {
                    onPrompt(.newFolder(parentSubfolder: folder.id))
                } label: {
                    Label("New Subfolder…", systemImage: "folder.badge.plus")
                }

                Button {
                    onPrompt(.renameFolder(relPath: folder.id, currentName: folder.name))
                } label: {
                    Label("Rename Folder…", systemImage: "pencil")
                }

                Divider()

                Button(role: .destructive) {
                    model.trashFolder(relPath: folder.id)
                } label: {
                    Label("Move Folder to Trash", systemImage: "trash")
                }
            }

            if expanded {
                VStack(alignment: .leading, spacing: 0) {
                    ForEach(folder.subfolders) { sub in
                        FolderContainerView(
                            folder: sub,
                            depth: depth + 1,
                            forceExpand: forceExpand,
                            model: model,
                            dragState: dragState,
                            onPrompt: onPrompt
                        )
                    }
                    ForEach(folder.presets) { entry in
                        PresetRowView(entry: entry, model: model, dragState: dragState, onPrompt: onPrompt)
                            .id(SidebarSelection.preset(entry))
                    }
                }
                .padding(.leading, 14)
            }
        }
        .padding(.vertical, 2)
        .background(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(isDropTargeted ? Color.accentColor.opacity(0.14) : .clear)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .strokeBorder(isDropTargeted ? Color.accentColor.opacity(0.55) : .clear, lineWidth: 1)
        )
        .sidebarDropRegion(.folder(folder.id))
    }
}

struct CanvasImageCard: View {
    let image: NSImage
    let label: String?
    let zoomScale: CGFloat

    var body: some View {
        ZStack(alignment: .topLeading) {
            Image(nsImage: image)
                .resizable()
                .aspectRatio(contentMode: .fit)
                .scaleEffect(zoomScale)
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .strokeBorder(.white.opacity(0.08), lineWidth: 1)
                )
                .shadow(color: .black.opacity(0.42), radius: 22, y: 10)

            if let label {
                Text(label)
                    .font(.caption.weight(.semibold))
                    .padding(.horizontal, 10)
                    .padding(.vertical, 4)
                    .background(.ultraThinMaterial, in: Capsule())
                    .overlay(
                        Capsule()
                            .strokeBorder(.white.opacity(0.16), lineWidth: 0.75)
                    )
                    .padding(12)
            }
        }
    }
}

struct ContentView: View {
    @StateObject private var model = LibraryViewModel()
    @StateObject private var dragState = SidebarDragState()
    @ObservedObject private var openQueue = AppOpenQueue.shared
    @State private var isDropTargeted = false
    @State private var isSidebarDropTargeted = false
    @State private var showBatchExportSheet = false
    @State private var promptAction: NamePromptAction?
    @State private var keyMonitor = KeyMonitor()

    private var isRootDropTargeted: Bool { dragState.hoveredTarget == .root }

    var body: some View {
        NavigationSplitView {
            sidebarView
        } detail: {
            detailView
        }
        .toolbar {
            mainToolbar
        }
        .background(hiddenShortcuts)
        .sheet(isPresented: $showBatchExportSheet) {
            if let preset = model.activePreset {
                BatchExportSheet(
                    preset: preset,
                    intensity: model.intensity,
                    bridge: model.bridge
                )
            }
        }
        .sheet(item: $promptAction) { action in
            NamePromptSheet(action: action) { name in
                switch action {
                case .newFolder(let parent):
                    model.createFolder(named: name, parentSubfolder: parent)
                case .renamePreset(let entry):
                    model.renamePreset(entry, to: name)
                case .renameFolder(let relPath, _):
                    model.renameFolder(relPath: relPath, to: name)
                }
            }
        }
        .onAppear {
            keyMonitor.start(
                onStep: { delta in model.stepSelection(delta: delta) },
                onSpaceChanged: { holding in model.isHoldingBefore = holding }
            )
        }
        .onDisappear {
            keyMonitor.stop()
        }
        .task {
            await model.sync()
            consumeOpenQueue()
        }
        .onChange(of: openQueue.pendingURLs) { _, _ in
            consumeOpenQueue()
        }
    }

    @ViewBuilder
    private var sidebarView: some View {
        let tree = model.filteredTree
        let favs = model.favoriteEntries

        ScrollViewReader { proxy in
                ScrollView {
                    VStack(alignment: .leading, spacing: 0) {
                        // Original item
                        let originalSelected = model.selection == .original
                        HStack(spacing: 8) {
                            Image(systemName: "photo")
                                .font(.caption)
                                .foregroundStyle(originalSelected ? .white : .secondary)
                                .frame(width: 14)
                            Text("Original")
                                .font(.subheadline)
                                .foregroundStyle(originalSelected ? .white : .primary)
                            Spacer()
                        }
                        .padding(.horizontal, 8)
                        .padding(.vertical, 6)
                        .background(
                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                .fill(originalSelected ? Color.accentColor : .clear)
                        )
                        .contentShape(Rectangle())
                        .onTapGesture {
                            NSApp.keyWindow?.makeFirstResponder(nil)
                            model.selection = .original
                        }
                        .id(SidebarSelection.original)

                        if !favs.isEmpty {
                            SidebarSectionHeader(title: "Favorites")
                            VStack(alignment: .leading, spacing: 0) {
                                ForEach(favs) { entry in
                                    PresetRowView(entry: entry, inFavorites: true, model: model, dragState: dragState, onPrompt: { promptAction = $0 })
                                        .id(SidebarSelection.favorite(entry))
                                }
                            }
                        }

                        // Root presets container (drop anywhere here to move out of folders)
                        if !tree.presets.isEmpty || !tree.subfolders.isEmpty {
                            VStack(alignment: .leading, spacing: 0) {
                                SidebarSectionHeader(
                                    title: isRootDropTargeted ? "Presets — Drop to Move to Root" : "Presets",
                                    highlighted: isRootDropTargeted
                                )
                                ForEach(tree.presets) { entry in
                                    PresetRowView(entry: entry, model: model, dragState: dragState, onPrompt: { promptAction = $0 })
                                        .id(SidebarSelection.preset(entry))
                                }
                            }
                            .padding(.bottom, 4)
                            .background(
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .fill(isRootDropTargeted ? Color.accentColor.opacity(0.14) : .clear)
                            )
                            .overlay(
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .strokeBorder(isRootDropTargeted ? Color.accentColor.opacity(0.55) : .clear, lineWidth: 1)
                            )
                            .sidebarDropRegion(.root)
                        }

                        if !tree.subfolders.isEmpty {
                            SidebarSectionHeader(title: "Folders")
                            VStack(alignment: .leading, spacing: 4) {
                                ForEach(tree.subfolders) { folder in
                                    FolderContainerView(
                                        folder: folder,
                                        depth: 0,
                                        forceExpand: model.isSearching,
                                        model: model,
                                        dragState: dragState,
                                        onPrompt: { promptAction = $0 }
                                    )
                                }
                            }
                        }

                        if tree.totalPresetCount == 0 && tree.subfolders.isEmpty && !model.isSyncing {
                            Text(model.isSearching ? "No matching presets" : "Drop .xmp/.cube files here or press ⌘I")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .padding(.horizontal, 10)
                                .padding(.top, 14)
                        }

                        // Empty trailing area also accepts drops to move presets back to root.
                        Color.clear
                            .frame(minHeight: 48)
                            .sidebarDropRegion(.root)
                    }
                    .padding(.horizontal, 8)
                    .padding(.vertical, 8)
                    .coordinateSpace(name: "sidebarContent")
                    .onPreferenceChange(DropTargetRegionsKey.self) { regions in
                        dragState.regions = regions
                    }
                    .overlay(alignment: .topLeading) {
                        if let dragged = dragState.draggedEntry {
                            HStack(spacing: 8) {
                                Image(systemName: dragged.format == "cube" ? "cube" : "slider.horizontal.3")
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                                Text(dragged.name)
                                    .font(.subheadline.weight(.medium))
                                    .foregroundStyle(.primary)
                                    .lineLimit(1)
                                Text(dragged.format.uppercased())
                                    .font(.system(size: 9, weight: .medium, design: .monospaced))
                                    .foregroundStyle(.secondary)
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1.5)
                                    .background(.quaternary, in: Capsule())
                            }
                            .padding(.horizontal, 12)
                            .padding(.vertical, 7)
                            .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .strokeBorder(.white.opacity(0.22), lineWidth: 0.75)
                            )
                            .shadow(color: .black.opacity(0.28), radius: 12, y: 6)
                            .fixedSize()
                            .position(x: dragState.location.x, y: dragState.location.y - 14)
                            .allowsHitTesting(false)
                        }
                    }
                }
                .searchable(text: $model.searchText, placement: .sidebar, prompt: "Filter presets")
                .overlay {
                    if isSidebarDropTargeted {
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .strokeBorder(Color.accentColor, style: StrokeStyle(lineWidth: 2, dash: [6, 4]))
                            .padding(6)
                            .allowsHitTesting(false)
                    }
                }
                .onDrop(of: [.fileURL], isTargeted: $isSidebarDropTargeted) { providers in
                    handleDrop(providers: providers, presetsOnly: true)
                }
                .onChange(of: model.selection) { _, newSelection in
                    if let newSelection {
                        withAnimation(.easeOut(duration: 0.12)) {
                            proxy.scrollTo(newSelection, anchor: .center)
                        }
                    }
                }
            }
            .navigationSplitViewColumnWidth(min: 250, ideal: 290, max: 380)
            .safeAreaInset(edge: .bottom) {
                HStack(spacing: 6) {
                    if model.isSyncing || model.isExporting {
                        ProgressView()
                            .controlSize(.mini)
                    }
                    Text(model.statusText)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    Spacer()
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(.ultraThinMaterial)
            }
    }

    @ViewBuilder
    private var detailView: some View {
        ZStack {
                VisualEffectView(material: .underWindowBackground, blendingMode: .behindWindow)
                    .ignoresSafeArea()

                if let graded = model.renderedImage, let original = model.originalPreviewImage {
                    if model.isSideBySide {
                        HStack(spacing: 16) {
                            CanvasImageCard(
                                image: original,
                                label: "Original",
                                zoomScale: model.zoomScale
                            )
                            CanvasImageCard(
                                image: graded,
                                label: model.hasActivePreset
                                    ? "\(model.activePresetName) · \(Int(round(model.intensity * 100)))%"
                                    : "Original",
                                zoomScale: model.zoomScale
                            )
                        }
                        .padding(.horizontal, 24)
                        .padding(.top, 18)
                        .padding(.bottom, 64)
                    } else {
                        let displayed = (model.isHoldingBefore && model.hasActivePreset) ? original : graded
                        CanvasImageCard(
                            image: displayed,
                            label: nil,
                            zoomScale: model.zoomScale
                        )
                        .padding(.horizontal, 28)
                        .padding(.top, 18)
                        .padding(.bottom, 64)
                    }
                } else if let err = model.errorMessage {
                    ContentUnavailableView(
                        "Unable to Load",
                        systemImage: "exclamationmark.triangle",
                        description: Text(err)
                    )
                } else {
                    VStack(spacing: 12) {
                        Image(systemName: "photo.on.rectangle.angled")
                            .font(.system(size: 52, weight: .light))
                            .foregroundStyle(.secondary)
                        Text("Drop a photo here or press ⌘O")
                            .font(.title3.weight(.medium))
                        Text("↑/↓ switch presets · hold Space for Original · ⌘\\ Side-by-Side")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    .padding(32)
                    .background(.ultraThinMaterial, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                    .overlay(
                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                            .strokeBorder(.white.opacity(0.12), lineWidth: 1)
                    )
                }

                // Floating top "Original" badge while holding Space in single view.
                if model.isHoldingBefore && !model.isSideBySide && model.hasActivePreset && model.originalPreviewImage != nil {
                    VStack {
                        Text("Original")
                            .font(.caption.weight(.semibold))
                            .padding(.horizontal, 14)
                            .padding(.vertical, 6)
                            .background(.ultraThinMaterial, in: Capsule())
                            .overlay(
                                Capsule()
                                    .strokeBorder(.white.opacity(0.18), lineWidth: 0.75)
                            )
                            .shadow(color: .black.opacity(0.25), radius: 10, y: 4)
                            .padding(.top, 16)
                        Spacer()
                    }
                    .allowsHitTesting(false)
                }

                if isDropTargeted {
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .strokeBorder(Color.accentColor, style: StrokeStyle(lineWidth: 2, dash: [8, 6]))
                        .padding(14)
                        .allowsHitTesting(false)
                }

                // Floating translucent bottom pill with photo info + interactive intensity slider.
                floatingBottomPill
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .onDrop(of: [.fileURL], isTargeted: $isDropTargeted) { providers in
                handleDrop(providers: providers, presetsOnly: false)
            }
    }

    @ViewBuilder
    private var floatingBottomPill: some View {
        if let name = model.photoName, let res = model.photoResolution {
            VStack {
                Spacer()
                HStack(spacing: 10) {
                    Text(name)
                        .fontWeight(.medium)
                        .lineLimit(1)
                    Text("·")
                        .foregroundStyle(.tertiary)
                    Text(res)
                        .foregroundStyle(.secondary)

                    if model.zoomScale > 1.01 {
                        Text("·")
                            .foregroundStyle(.tertiary)
                        Text("\(Int(round(model.zoomScale * 100)))%")
                            .font(.caption.monospacedDigit())
                            .foregroundStyle(.secondary)
                            .onTapGesture(count: 2) { model.resetZoom() }
                    }

                    Divider()
                        .frame(height: 12)

                    if let entry = model.activePreset {
                        Label(entry.name, systemImage: "sparkles")
                            .lineLimit(1)

                        Slider(value: $model.intensity, in: 0...1)
                            .controlSize(.small)
                            .frame(width: 100)

                        Text("\(Int(round(model.intensity * 100)))%")
                            .font(.caption.monospacedDigit())
                            .foregroundStyle(.secondary)
                            .frame(width: 34, alignment: .trailing)
                            .help("Double-click to reset to 100%")
                            .onTapGesture(count: 2) {
                                model.intensity = 1.0
                            }
                    } else {
                        Text("Original")
                            .foregroundStyle(.secondary)
                    }
                }
                .font(.caption)
                .padding(.horizontal, 14)
                .padding(.vertical, 7)
                .background(.ultraThinMaterial, in: Capsule())
                .overlay(
                    Capsule()
                        .strokeBorder(.white.opacity(0.14), lineWidth: 0.75)
                )
                .shadow(color: .black.opacity(0.24), radius: 12, y: 4)
                .padding(.bottom, 16)
            }
        }
    }

    @ToolbarContentBuilder
    private var mainToolbar: some ToolbarContent {
        ToolbarItemGroup(placement: .primaryAction) {
                Menu {
                    Button {
                        model.importPresetsPanel()
                    } label: {
                        Label("Import Presets (.xmp / .cube)…", systemImage: "square.and.arrow.down")
                    }

                    Button {
                        promptAction = .newFolder(parentSubfolder: nil)
                    } label: {
                        Label("New Folder…", systemImage: "folder.badge.plus")
                    }
                } label: {
                    Label("Add", systemImage: "plus")
                }
                .help("Import Presets (⌘I) or Create Folder (⇧⌘N)")

                Button {
                    model.openPhotoPanel()
                } label: {
                    Label("Open Photo", systemImage: "photo.badge.plus")
                }
                .keyboardShortcut("o", modifiers: .command)

                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        model.isSideBySide.toggle()
                    }
                } label: {
                    Label(
                        "Compare Side by Side",
                        systemImage: model.isSideBySide ? "rectangle.split.2x1.fill" : "rectangle.split.2x1"
                    )
                }
                .keyboardShortcut("\\", modifiers: .command)
                .help("Compare Original vs. Preset (⌘\\)")

                Menu {
                    Button {
                        model.revealPresetsInFinder()
                    } label: {
                        Label("Reveal Presets Folder in Finder", systemImage: "folder")
                    }
                    .disabled(model.activePresetsURL == nil)

                    Button {
                        model.choosePresetsFolder()
                    } label: {
                        Label("Choose Presets Folder…", systemImage: "folder.badge.gearshape")
                    }

                    if model.customPresetsDir != nil {
                        Divider()
                        Button {
                            model.resetToDefaultPresetsFolder()
                        } label: {
                            Label("Use Default (~/.loot/presets)", systemImage: "arrow.uturn.backward")
                        }
                    }
                } label: {
                    Label("Presets Folder", systemImage: "folder")
                }

                Button {
                    Task { await model.sync() }
                } label: {
                    Label("Sync", systemImage: "arrow.triangle.2.circlepath")
                }
                .disabled(model.isSyncing)
                .keyboardShortcut("r", modifiers: .command)

                Menu {
                    Button {
                        model.exportCurrentPhoto()
                    } label: {
                        Label("Export Current Photo…", systemImage: "square.and.arrow.up")
                    }
                    .disabled(model.sourcePhotoURL == nil || model.isExporting)

                    Button {
                        showBatchExportSheet = true
                    } label: {
                        Label("Batch Export Folder…", systemImage: "square.stack.3d.up")
                    }
                    .disabled(model.activePreset == nil)
                } label: {
                    Label("Export", systemImage: "square.and.arrow.up")
                }
            .disabled((model.sourcePhotoURL == nil && model.activePreset == nil) || model.isExporting)
        }
    }

    @ViewBuilder
    private var hiddenShortcuts: some View {
        Group {
            Button("") { model.zoomIn() }.keyboardShortcut("=", modifiers: .command)
            Button("") { model.zoomOut() }.keyboardShortcut("-", modifiers: .command)
            Button("") { model.resetZoom() }.keyboardShortcut("0", modifiers: .command)
            Button("") { model.importPresetsPanel() }.keyboardShortcut("i", modifiers: .command)
            Button("") { promptAction = .newFolder(parentSubfolder: nil) }.keyboardShortcut("n", modifiers: [.command, .shift])
            Button("") { model.exportCurrentPhoto() }.keyboardShortcut("e", modifiers: .command)
            Button("") {
                if model.activePreset != nil {
                    showBatchExportSheet = true
                }
            }.keyboardShortcut("e", modifiers: [.command, .shift])
        }
        .frame(width: 0, height: 0)
        .opacity(0)
    }

    private func consumeOpenQueue() {
        let urls = openQueue.pendingURLs
        guard !urls.isEmpty else { return }
        openQueue.pendingURLs.removeAll()

        var presets: [URL] = []
        var photo: URL?
        for url in urls {
            let ext = url.pathExtension.lowercased()
            if ext == "xmp" || ext == "cube" {
                presets.append(url)
            } else if photo == nil {
                photo = url
            }
        }
        if !presets.isEmpty {
            model.importPresetURLs(presets)
        }
        if let photo {
            model.loadPhoto(from: photo)
        }
    }

    private func handleDrop(providers: [NSItemProvider], presetsOnly: Bool) -> Bool {
        let fileProviders = providers.filter { $0.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier) }
        guard !fileProviders.isEmpty else { return false }

        for provider in fileProviders {
            provider.loadItem(forTypeIdentifier: UTType.fileURL.identifier, options: nil) { item, _ in
                let url: URL?
                if let data = item as? Data {
                    url = URL(dataRepresentation: data, relativeTo: nil)
                } else if let directURL = item as? URL {
                    url = directURL
                } else {
                    url = nil
                }
                guard let url else { return }
                let ext = url.pathExtension.lowercased()
                Task { @MainActor in
                    if ext == "xmp" || ext == "cube" {
                        model.importPresetURLs([url])
                    } else if !presetsOnly {
                        model.loadPhoto(from: url)
                    }
                }
            }
        }
        return true
    }
}
