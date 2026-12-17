import AppKit
import LootCore
import SwiftUI

@main
struct LootApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate

    var body: some Scene {
        WindowGroup("Loot") {
            ContentView()
                .frame(minWidth: 900, minHeight: 580)
                .background(WindowAppearanceAccessor())
        }
        .windowStyle(.titleBar)
        .windowToolbarStyle(.unified(showsTitle: false))
        .defaultSize(width: 1160, height: 740)
    }
}

@MainActor
final class AppOpenQueue: ObservableObject {
    static let shared = AppOpenQueue()
    @Published var pendingURLs: [URL] = []
}

final class AppDelegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ notification: Notification) {
        // Ensure the window comes to the foreground even when launched via `swift run`.
        NSApplication.shared.setActivationPolicy(.regular)
        NSApplication.shared.activate(ignoringOtherApps: true)
    }

    func application(_ application: NSApplication, open urls: [URL]) {
        Task { @MainActor in
            AppOpenQueue.shared.pendingURLs.append(contentsOf: urls)
        }
    }
}
