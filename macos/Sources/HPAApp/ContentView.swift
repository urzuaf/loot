import HPACore
import SwiftUI

enum SidebarSelection: Hashable {
    case original
    case preset(PresetEntry)
}

@MainActor
final class LibraryViewModel: ObservableObject {
    @Published var entries: [PresetEntry] = []
    @Published var selection: SidebarSelection? = .original
    @Published var statusText: String = "Ready"
    @Published var engineVersion: String = ""
    @Published var isSyncing: Bool = false
    @Published var errorMessage: String?

    private let bridge = HPABridge()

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
            entries = payload.entries
            engineVersion = payload.engineVersion
            statusText = "\(payload.entries.count) presets ready (engine \(payload.engineVersion))"
        } catch {
            errorMessage = error.localizedDescription
            statusText = "Sync failed"
        }
    }
}

struct ContentView: View {
    @StateObject private var model = LibraryViewModel()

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
            VStack(spacing: 12) {
                if let err = model.errorMessage {
                    ContentUnavailableView(
                        "Unable to Sync Presets",
                        systemImage: "exclamationmark.triangle",
                        description: Text(err)
                    )
                } else {
                    Image(systemName: "photo.on.rectangle.angled")
                        .font(.system(size: 48))
                        .foregroundStyle(.secondary)
                    switch model.selection {
                    case .preset(let entry):
                        Text(entry.name)
                            .font(.title3.weight(.semibold))
                        Text("\(entry.lutSize)³ LUT · \(entry.format.uppercased())")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    default:
                        Text("Original")
                            .font(.title3.weight(.semibold))
                        Text("Metal CIColorCube preview arrives in Spec 007")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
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
}
