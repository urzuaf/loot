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
    @Published var renderedImage: NSImage?
    @Published var photoName: String?
    @Published var photoResolution: String?
    @Published var activePresetsDir: String = ""
    @Published var customPresetsDir: String?
    @Published var statusText: String = "Ready"
    @Published var engineVersion: String = ""
    @Published var isSyncing: Bool = false
    @Published var errorMessage: String?

    private let bridge = HPABridge()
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
            photoName = url.lastPathComponent
            photoResolution = "\(Int(extent.width)) × \(Int(extent.height))"
            previewSourceImage = renderer.downscale(fullImage, maxDimension: Self.maxPreviewDimension)
            errorMessage = nil
            renderCurrentSelection()
            statusText = "Loaded \(url.lastPathComponent)"
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Failed to open photo"
        }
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
                    intensity: 1.0
                )
                renderedImage = renderer.renderNSImage(graded)
                statusText = entry.name
            } catch {
                errorMessage = error.localizedDescription
                renderedImage = renderer.renderNSImage(previewSourceImage)
            }
        default:
            renderedImage = renderer.renderNSImage(previewSourceImage)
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

struct ContentView: View {
    @StateObject private var model = LibraryViewModel()
    @State private var isDropTargeted = false

    var body: some View {
        let tree = model.filteredTree

        NavigationSplitView {
            List(selection: $model.selection) {
                Section {
                    Label("Original", systemImage: "photo")
                        .tag(SidebarSelection.original)
                }

                if !tree.presets.isEmpty {
                    Section("Presets") {
                        ForEach(tree.presets) { entry in
                            PresetRowView(entry: entry)
                                .tag(SidebarSelection.preset(entry))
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

                if let image = model.renderedImage {
                    Image(nsImage: image)
                        .resizable()
                        .aspectRatio(contentMode: .fit)
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                        .overlay(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .strokeBorder(.white.opacity(0.08), lineWidth: 1)
                        )
                        .shadow(color: .black.opacity(0.42), radius: 24, y: 10)
                        .padding(.horizontal, 28)
                        .padding(.top, 18)
                        .padding(.bottom, 58)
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
                        Text("JPEG, PNG, HEIC, TIFF · Real-time Metal GPU preview")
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

                if isDropTargeted {
                    RoundedRectangle(cornerRadius: 14, style: .continuous)
                        .strokeBorder(Color.accentColor, style: StrokeStyle(lineWidth: 2, dash: [8, 6]))
                        .padding(14)
                        .allowsHitTesting(false)
                }

                // Floating translucent info pill at the bottom of the canvas.
                if let name = model.photoName, let res = model.photoResolution {
                    VStack {
                        Spacer()
                        HStack(spacing: 10) {
                            Text(name)
                                .fontWeight(.medium)
                            Text("·")
                                .foregroundStyle(.tertiary)
                            Text(res)
                                .foregroundStyle(.secondary)
                            Divider()
                                .frame(height: 12)
                            if case .preset(let entry) = model.selection {
                                Label("\(entry.name) (\(entry.lutSize)³)", systemImage: "sparkles")
                                    .foregroundStyle(.primary)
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
                        .shadow(color: .black.opacity(0.22), radius: 10, y: 4)
                        .padding(.bottom, 16)
                    }
                    .allowsHitTesting(false)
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
            }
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
