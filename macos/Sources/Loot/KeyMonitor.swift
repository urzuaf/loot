import AppKit

/// Local NSEvent monitor for keyboard-first preset browsing (`↑` / `↓`) and hold-`Space` before/after.
/// Automatically ignores key events while a text field (e.g. `.searchable`) has focus.
@MainActor
final class KeyMonitor {
    private var monitor: Any?

    func start(
        onStep: @escaping @MainActor (Int) -> Void,
        onSpaceChanged: @escaping @MainActor (Bool) -> Void
    ) {
        stop()

        monitor = NSEvent.addLocalMonitorForEvents(matching: [.keyDown, .keyUp]) { event in
            // Never intercept keys inside modal sheets (rename, new folder, batch export).
            if event.window?.isSheet == true {
                return event
            }

            let isEditingText = event.window?.firstResponder is NSTextView
            let modifiers = event.modifierFlags.intersection([.command, .option, .control])
            guard modifiers.isEmpty else {
                return event
            }

            switch event.keyCode {
            case 126: // Up arrow (also works while filtering in the single-line search bar)
                if event.type == .keyDown {
                    Task { @MainActor in onStep(-1) }
                    return nil
                }
            case 125: // Down arrow (also works while filtering in the single-line search bar)
                if event.type == .keyDown {
                    Task { @MainActor in onStep(1) }
                    return nil
                }
            case 49: // Space (let search bar type spaces when focused)
                guard !isEditingText else { return event }
                if event.type == .keyDown {
                    if !event.isARepeat {
                        Task { @MainActor in onSpaceChanged(true) }
                    }
                    return nil
                } else if event.type == .keyUp {
                    Task { @MainActor in onSpaceChanged(false) }
                    return nil
                }
            default:
                break
            }
            return event
        }
    }

    func stop() {
        if let monitor {
            NSEvent.removeMonitor(monitor)
            self.monitor = nil
        }
    }
}
