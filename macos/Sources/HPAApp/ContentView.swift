import AppKit
import CoreImage
import HPACore
import SwiftUI
import UniformTypeIdentifiers

enum SidebarSelection: Hashable {
    case original
    case preset(PresetEntry)
}

@MainActor
final class LibraryViewModel: ObservableObject {
    @Published var entries: [PresetEntry] = []
    @Published var searchText: String = ""
    @Published var selection: SidebarSelection? = .original {
        didSet { renderCurrentSelection() }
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

    let bridge = HPABridge()
    private let renderer = LUTRenderer()
    private var previewSourceImage: CIImage?

    private static let maxPreviewDimension: CGFloat = 2400
    private static let customPresetsDirKey = "hpa.customPresetsDir"

    init() {
        let saved = UserDefaults.standard.string(forKey: Self.customPresetsDirKey)
        if let saved, !saved.isEmpty {
            self.customPresetsDir = saved
        }
    }

    var filteredTree: PresetFolderNode {
        buildPresetTree(from: filterPresets(entries, query: searchText))
    }

    var isSearching: Bool {
        !searchText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var hasActivePreset: Bool {
        if case .preset = selection { return true }
        return false
    }

    var activePreset: PresetEntry? {
        if case .preset(let entry) = selection { return entry }
        return nil
    }

    var activePresetName: String {
        activePreset?.name ?? "Original"
    }

    func stepSelection(delta: Int) {
        let ordered: [SidebarSelection] = [.original] + flattenPresetTree(filteredTree).map { .preset($0) }
        guard !ordered.isEmpty else { return }
        let currentIndex = selection.flatMap { ordered.firstIndex(of: $0) } ?? 0
        let nextIndex = max(0, min(ordered.count - 1, currentIndex + delta))
        if nextIndex != currentIndex {
            selection = ordered[nextIndex]
        }
    }

    func zoomIn() {
        zoomScale = min(4.0, zoomScale * 1.25)
    }

    func zoomOut() {
        zoomScale = max(1.0, zoomScale / 1.25)
    }

    func resetZoom() {
        zoomScale = 1.0
    }

    func sync() async {
        isSyncing = true
        errorMessage = nil
        statusText = "Syncing presets..."
        defer { isSyncing = false }

        let env = ProcessInfo.processInfo.environment
        let presetsDir = env["HPA_PRESETS_DIR"] ?? customPresetsDir
        let cacheDir = env["HPA_CACHE_DIR"]

        do {
            let payload = try await bridge.sync(presetsDir: presetsDir, cacheDir: cacheDir)
            renderer.clearLUTCache()
            entries = payload.entries
            activePresetsDir = payload.presetsDir
            engineVersion = payload.engineVersion

            if case .preset(let current) = selection,
               !entries.contains(where: { $0.id == current.id }) {
                selection = .original
            } else {
                renderCurrentSelection()
            }

            statusText = "\(payload.entries.count) presets · engine \(payload.engineVersion)"
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Sync failed"
        }
    }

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
        let path = activePresetsDir.isEmpty ? customPresetsDir : activePresetsDir
        guard let path, !path.isEmpty else { return }
        NSWorkspace.shared.open(URL(fileURLWithPath: path))
    }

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
        case .preset(let entry):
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

struct PresetRowView: View {
    let entry: PresetEntry

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: entry.format == "cube" ? "cube" : "slider.horizontal.3")
                .font(.caption)
                .foregroundStyle(.secondary)
                .frame(width: 14)

            Text(entry.name)
                .lineLimit(1)

            Spacer(minLength: 4)

            Text(entry.format.uppercased())
                .font(.system(size: 9, weight: .medium, design: .monospaced))
                .foregroundStyle(.secondary)
                .padding(.horizontal, 5)
                .padding(.vertical, 1.5)
                .background(.quaternary, in: Capsule())
        }
        .padding(.vertical, 1)
    }
}

struct FolderDisclosureView: View {
    let folder: PresetFolderNode
    let forceExpand: Bool
    @State private var isExpanded = true

    var body: some View {
        DisclosureGroup(
            isExpanded: Binding(
                get: { forceExpand || isExpanded },
                set: { isExpanded = $0 }
            )
        ) {
            ForEach(folder.subfolders) { sub in
                FolderDisclosureView(folder: sub, forceExpand: forceExpand)
            }
            ForEach(folder.presets) { entry in
                PresetRowView(entry: entry)
                    .tag(SidebarSelection.preset(entry))
            }
        } label: {
            HStack(spacing: 6) {
                Label(folder.name, systemImage: "folder")
                    .font(.subheadline.weight(.medium))
                Spacer()
                Text("\(folder.totalPresetCount)")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.tertiary)
            }
        }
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
    @State private var isDropTargeted = false
    @State private var showBatchExportSheet = false
    @State private var keyMonitor = KeyMonitor()

    var body: some View {
        let tree = model.filteredTree

        NavigationSplitView {
            ScrollViewReader { proxy in
                List(selection: $model.selection) {
                    Section {
                        Label("Original", systemImage: "photo")
                            .tag(SidebarSelection.original)
                            .id(SidebarSelection.original)
                    }

                    if !tree.presets.isEmpty {
                        Section("Presets") {
                            ForEach(tree.presets) { entry in
                                PresetRowView(entry: entry)
                                    .tag(SidebarSelection.preset(entry))
                                    .id(SidebarSelection.preset(entry))
                            }
                        }
                    }

                    if !tree.subfolders.isEmpty {
                        Section("Folders") {
                            ForEach(tree.subfolders) { folder in
                                FolderDisclosureView(folder: folder, forceExpand: model.isSearching)
                            }
                        }
                    }

                    if tree.totalPresetCount == 0 && !model.isSyncing {
                        Text(model.isSearching ? "No matching presets" : "No presets in folder")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                .listStyle(.sidebar)
                .searchable(text: $model.searchText, placement: .sidebar, prompt: "Filter presets")
                .onChange(of: model.selection) { _, newSelection in
                    if let newSelection {
                        withAnimation(.easeOut(duration: 0.12)) {
                            proxy.scrollTo(newSelection, anchor: .center)
                        }
                    }
                }
            }
            .navigationSplitViewColumnWidth(min: 240, ideal: 280, max: 360)
            .safeAreaInset(edge: .bottom) {
                HStack(spacing: 6) {
                    if model.isSyncing {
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
        } detail: {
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

                            if case .preset(let entry) = model.selection {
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
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .onDrop(of: [.fileURL], isTargeted: $isDropTargeted) { providers in
                handleDrop(providers: providers)
            }
        }
        .toolbar {
            ToolbarItemGroup(placement: .primaryAction) {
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
                    .disabled(model.activePresetsDir.isEmpty && model.customPresetsDir == nil)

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
                            Label("Use Default (~/.hpa/presets)", systemImage: "arrow.uturn.backward")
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
        .background(
            Group {
                Button("") { model.zoomIn() }.keyboardShortcut("=", modifiers: .command)
                Button("") { model.zoomOut() }.keyboardShortcut("-", modifiers: .command)
                Button("") { model.resetZoom() }.keyboardShortcut("0", modifiers: .command)
                Button("") { model.exportCurrentPhoto() }.keyboardShortcut("e", modifiers: .command)
                Button("") {
                    if model.activePreset != nil {
                        showBatchExportSheet = true
                    }
                }.keyboardShortcut("e", modifiers: [.command, .shift])
            }
            .frame(width: 0, height: 0)
            .opacity(0)
        )
        .sheet(isPresented: $showBatchExportSheet) {
            if let preset = model.activePreset {
                BatchExportSheet(
                    preset: preset,
                    intensity: model.intensity,
                    bridge: model.bridge
                )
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
        }
    }

    private func handleDrop(providers: [NSItemProvider]) -> Bool {
        guard let provider = providers.first(where: { $0.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier) }) else {
            return false
        }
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
            Task { @MainActor in
                model.loadPhoto(from: url)
            }
        }
        return true
    }
}
