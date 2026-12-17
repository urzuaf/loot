import SwiftUI

enum NamePromptAction: Identifiable {
    case newFolder(parentSubfolder: String?)
    case renamePreset(entry: LootCore.PresetEntry)
    case renameFolder(relPath: String, currentName: String)

    var id: String {
        switch self {
        case .newFolder(let parent): return "newFolder:\(parent ?? "")"
        case .renamePreset(let entry): return "renamePreset:\(entry.id)"
        case .renameFolder(let relPath, _): return "renameFolder:\(relPath)"
        }
    }

    var title: String {
        switch self {
        case .newFolder(let parent):
            if let parent, !parent.isEmpty { return "New Subfolder in \"\(parent)\"" }
            return "New Folder"
        case .renamePreset:
            return "Rename Preset"
        case .renameFolder:
            return "Rename Folder"
        }
    }

    var initialValue: String {
        switch self {
        case .newFolder: return ""
        case .renamePreset(let entry): return entry.name
        case .renameFolder(_, let currentName): return currentName
        }
    }

    var placeholder: String {
        switch self {
        case .newFolder: return "Folder name"
        case .renamePreset: return "Preset name"
        case .renameFolder: return "Folder name"
        }
    }

    var confirmTitle: String {
        switch self {
        case .newFolder: return "Create"
        case .renamePreset, .renameFolder: return "Rename"
        }
    }
}

import LootCore

struct NamePromptSheet: View {
    let action: NamePromptAction
    let onSubmit: (String) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var text: String
    @FocusState private var isFocused: Bool

    init(action: NamePromptAction, onSubmit: @escaping (String) -> Void) {
        self.action = action
        self.onSubmit = onSubmit
        self._text = State(initialValue: action.initialValue)
    }

    private var trimmed: String {
        text.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(action.title)
                .font(.headline)

            TextField(action.placeholder, text: $text)
                .textFieldStyle(.roundedBorder)
                .focused($isFocused)
                .onSubmit {
                    submitIfValid()
                }

            HStack {
                Spacer()
                Button("Cancel") {
                    dismiss()
                }
                .keyboardShortcut(.cancelAction)

                Button(action.confirmTitle) {
                    submitIfValid()
                }
                .buttonStyle(.borderedProminent)
                .disabled(trimmed.isEmpty)
                .keyboardShortcut(.defaultAction)
            }
        }
        .padding(20)
        .frame(width: 340)
        .onAppear {
            isFocused = true
        }
    }

    private func submitIfValid() {
        guard !trimmed.isEmpty else { return }
        onSubmit(trimmed)
        dismiss()
    }
}
