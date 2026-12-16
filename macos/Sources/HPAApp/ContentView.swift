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
    @Published var selection: SidebarSelection? = .original {
        didSet { renderCurrentSelection() }
    }
    @Published var renderedImage: NSImage?
    @Published var photoName: String?
    @Published var photoResolution: String?
    @Published var statusText: String = "Ready"
    @Published var engineVersion: String = ""
    @Published var isSyncing: Bool = false
    @Published var errorMessage: String?

    private let bridge = HPABridge()
    private let renderer = LUTRenderer()
    private var previewSourceImage: CIImage?

    private static let maxPreviewDimension: CGFloat = 2400

    func sync() async {
        isSyncing = true
        errorMessage = nil
        statusText = "Syncing presets..."
        defer { isSyncing = false }

        let env = ProcessInfo.processInfo.environment
        let presetsDir = env["HPA_PRESETS_DIR"]
        let cacheDir = env["HPA_CACHE_DIR"]

        do {
            let payload = try await bridge.sync(presetsDir: presetsDir, cacheDir: cacheDir)
            renderer.clearLUTCache()
            entries = payload.entries
            engineVersion = payload.engineVersion

            if case .preset(let current) = selection,
               !entries.contains(where: { $0.id == current.id }) {
                selection = .original
            } else {
                renderCurrentSelection()
            }

            statusText = "\(payload.entries.count) presets ready (engine \(payload.engineVersion))"
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Sync failed"
        }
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

struct ContentView: View {
    @StateObject private var model = LibraryViewModel()
    @State private var isDropTargeted = false

    var body: some View {
        NavigationSplitView {
            List(selection: $model.selection) {
                Section {
                    Label("Original", systemImage: "photo")
                        .tag(SidebarSelection.original)
                }

                Section("Presets (\(model.entries.count))") {
                    ForEach(model.entries) { entry in
                        HStack(spacing: 8) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(entry.name)
                                    .lineLimit(1)
                                Text(entry.relPath)
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                                    .lineLimit(1)
                            }
                            Spacer()
                            Text(entry.format.uppercased())
                                .font(.caption2.monospaced())
                                .padding(.horizontal, 5)
                                .padding(.vertical, 1)
                                .background(.quaternary, in: Capsule())
                        }
                        .tag(SidebarSelection.preset(entry))
                    }
                }
            }
            .listStyle(.sidebar)
            .navigationSplitViewColumnWidth(min: 240, ideal: 280, max: 360)
            .safeAreaInset(edge: .bottom) {
                HStack {
                    Text(model.statusText)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                    Spacer()
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(.bar)
            }
        } detail: {
            ZStack {
                Color(nsColor: .windowBackgroundColor)

                if let image = model.renderedImage {
                    Image(nsImage: image)
                        .resizable()
                        .aspectRatio(contentMode: .fit)
                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                        .shadow(color: .black.opacity(0.35), radius: 18, y: 8)
                        .padding(24)
                } else if let err = model.errorMessage {
                    ContentUnavailableView(
                        "Unable to Load",
                        systemImage: "exclamationmark.triangle",
                        description: Text(err)
                    )
                } else {
                    VStack(spacing: 12) {
                        Image(systemName: "photo.on.rectangle.angled")
                            .font(.system(size: 48))
                            .foregroundStyle(.secondary)
                        Text("Drop a photo here or click Open Photo")
                            .font(.title3.weight(.medium))
                        Text("Supports JPEG, PNG, HEIC, and TIFF · GPU preview via Metal")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }

                if isDropTargeted {
                    RoundedRectangle(cornerRadius: 12, style: .continuous)
                        .strokeBorder(Color.accentColor, style: StrokeStyle(lineWidth: 2, dash: [8, 6]))
                        .padding(14)
                        .allowsHitTesting(false)
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .safeAreaInset(edge: .bottom) {
                if let name = model.photoName, let res = model.photoResolution {
                    HStack {
                        Text(name)
                            .fontWeight(.medium)
                        Text("·")
                            .foregroundStyle(.tertiary)
                        Text(res)
                            .foregroundStyle(.secondary)
                        Spacer()
                        if case .preset(let entry) = model.selection {
                            Text("\(entry.name) (\(entry.lutSize)³)")
                                .foregroundStyle(.secondary)
                        } else {
                            Text("Original")
                                .foregroundStyle(.secondary)
                        }
                    }
                    .font(.caption)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 8)
                    .background(.bar)
                }
            }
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
