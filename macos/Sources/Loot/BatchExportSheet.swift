import AppKit
import LootCore
import SwiftUI

struct BatchExportSheet: View {
    let preset: PresetEntry
    let intensity: Double
    let bridge: LootBridge

    @Environment(\.dismiss) private var dismiss
    @State private var inputDir: URL?
    @State private var outputDir: URL?
    @State private var jpegQuality: Double = 95
    @State private var isRunning = false
    @State private var resultMessage: String?
    @State private var errorMessage: String?

    private var canStart: Bool {
        guard !isRunning, let inputDir, let outputDir else { return false }
        return inputDir.standardizedFileURL != outputDir.standardizedFileURL
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                Label("Batch Export Folder", systemImage: "square.stack.3d.up")
                    .font(.headline)
                Spacer()
                Text("\(preset.name) · \(Int(round(intensity * 100)))%")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }

            Divider()

            VStack(alignment: .leading, spacing: 10) {
                folderRow(
                    title: "Input Folder",
                    url: inputDir,
                    buttonTitle: "Choose…"
                ) {
                    if let picked = pickFolder(prompt: "Select Input Photos Folder") {
                        inputDir = picked
                    }
                }

                folderRow(
                    title: "Output Folder",
                    url: outputDir,
                    buttonTitle: "Choose…"
                ) {
                    if let picked = pickFolder(prompt: "Select Output Folder") {
                        outputDir = picked
                    }
                }

                if let inputDir, let outputDir,
                   inputDir.standardizedFileURL == outputDir.standardizedFileURL {
                    Text("Output folder must be different from input folder to protect originals.")
                        .font(.caption)
                        .foregroundStyle(.orange)
                }

                HStack {
                    Text("JPEG Quality")
                        .font(.subheadline)
                    Spacer()
                    Slider(value: $jpegQuality, in: 60...100, step: 1)
                        .frame(width: 140)
                    Text("\(Int(jpegQuality))%")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                        .frame(width: 36, alignment: .trailing)
                }
            }

            if isRunning {
                HStack(spacing: 8) {
                    ProgressView()
                        .controlSize(.small)
                    Text("Applying preset to folder in parallel…")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            } else if let resultMessage {
                VStack(alignment: .leading, spacing: 8) {
                    Label(resultMessage, systemImage: "checkmark.circle.fill")
                        .font(.caption)
                        .foregroundStyle(.green)
                    if let outputDir {
                        Button {
                            NSWorkspace.shared.open(outputDir)
                        } label: {
                            Label("Reveal Output in Finder", systemImage: "folder")
                        }
                        .controlSize(.small)
                    }
                }
            } else if let errorMessage {
                Label(errorMessage, systemImage: "exclamationmark.triangle.fill")
                    .font(.caption)
                    .foregroundStyle(.red)
            }

            Spacer(minLength: 4)

            HStack {
                Spacer()
                Button("Close") {
                    dismiss()
                }
                .keyboardShortcut(.cancelAction)

                Button("Start Batch Export") {
                    Task { await runBatch() }
                }
                .buttonStyle(.borderedProminent)
                .disabled(!canStart)
                .keyboardShortcut(.defaultAction)
            }
        }
        .padding(20)
        .frame(width: 460, height: 300)
    }

    private func folderRow(title: String, url: URL?, buttonTitle: String, action: @escaping () -> Void) -> some View {
        HStack {
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.subheadline.weight(.medium))
                Text(url?.path ?? "Not selected")
                    .font(.caption)
                    .foregroundStyle(url == nil ? .tertiary : .secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }
            Spacer()
            Button(buttonTitle, action: action)
                .disabled(isRunning)
        }
    }

    private func pickFolder(prompt: String) -> URL? {
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.canCreateDirectories = true
        panel.allowsMultipleSelection = false
        panel.prompt = prompt
        return panel.runModal() == .OK ? panel.url : nil
    }

    private func runBatch() async {
        guard let inputDir, let outputDir else { return }
        isRunning = true
        resultMessage = nil
        errorMessage = nil
        defer { isRunning = false }

        do {
            let summary = try await bridge.applyBatch(
                presetSource: preset.cubePath,
                inputDir: inputDir.path,
                outputDir: outputDir.path,
                intensity: intensity,
                quality: Int(jpegQuality)
            )
            resultMessage = summary
        } catch {
            errorMessage = error.localizedDescription
        }
    }
}
