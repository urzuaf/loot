import Foundation

/// Errors thrown while invoking the `loot` CLI binary.
public enum LootBridgeError: Error, LocalizedError, Sendable {
    case binaryNotFound(String)
    case launchFailed(String)
    case commandFailed(exitCode: Int32, stderr: String)
    case invalidJSON(String)

    public var errorDescription: String? {
        switch self {
        case .binaryNotFound(let details):
            return "loot binary not found: \(details)"
        case .launchFailed(let details):
            return "failed to launch loot: \(details)"
        case .commandFailed(let code, let stderr):
            let msg = stderr.trimmingCharacters(in: .whitespacesAndNewlines)
            return msg.isEmpty ? "loot exited with code \(code)" : "loot exited with code \(code): \(msg)"
        case .invalidJSON(let details):
            return "invalid JSON from loot: \(details)"
        }
    }
}

/// Executes the Go `loot` CLI binary to synchronize presets and return structured JSON.
public struct LootBridge: Sendable {
    public let binaryURL: URL?

    public init(binaryURL: URL? = nil) {
        self.binaryURL = binaryURL
    }

    /// Resolves the `loot` executable URL: explicit URL -> LOOT_BIN env -> Bundle.main (MacOS/Resources) -> `/usr/bin/env loot`.
    public func resolveExecutable() -> (executable: URL, prefixArgs: [String]) {
        if let explicit = binaryURL {
            return (explicit, [])
        }
        if let envPath = ProcessInfo.processInfo.environment["LOOT_BIN"], !envPath.isEmpty {
            return (URL(fileURLWithPath: envPath), [])
        }
        if let aux = Bundle.main.url(forAuxiliaryExecutable: "loot") {
            return (aux, [])
        }
        if let bundled = Bundle.main.url(forResource: "loot", withExtension: nil) {
            return (bundled, [])
        }
        return (URL(fileURLWithPath: "/usr/bin/env"), ["loot"])
    }

    /// Runs `loot sync -json` asynchronously and decodes the resulting `SyncPayload`.
    public func sync(presetsDir: String? = nil, cacheDir: String? = nil) async throws -> SyncPayload {
        let (executable, prefixArgs) = resolveExecutable()

        var args = prefixArgs + ["sync", "-json"]
        if let presetsDir, !presetsDir.isEmpty {
            args += ["-presets", presetsDir]
        }
        if let cacheDir, !cacheDir.isEmpty {
            args += ["-cache", cacheDir]
        }

        let (stdout, stderr, exitCode) = try await runProcess(executable: executable, arguments: args)
        guard exitCode == 0 else {
            throw LootBridgeError.commandFailed(exitCode: exitCode, stderr: stderr)
        }

        do {
            return try JSONDecoder().decode(SyncPayload.self, from: stdout)
        } catch {
            throw LootBridgeError.invalidJSON(error.localizedDescription)
        }
    }

    /// Invokes `loot apply` asynchronously to batch-grade an input directory into `outputDir`.
    public func applyBatch(
        presetSource: String,
        inputDir: String,
        outputDir: String,
        intensity: Double,
        quality: Int = 95
    ) async throws -> String {
        let (executable, prefixArgs) = resolveExecutable()
        let clampedIntensity = min(max(intensity, 0.0), 1.0)
        let args = prefixArgs + [
            "apply",
            "-preset", presetSource,
            "-in", inputDir,
            "-out", outputDir,
            "-intensity", String(format: "%.3f", clampedIntensity),
            "-quality", String(quality),
        ]

        let (stdout, stderr, exitCode) = try await runProcess(executable: executable, arguments: args)
        guard exitCode == 0 else {
            throw LootBridgeError.commandFailed(exitCode: exitCode, stderr: stderr)
        }
        return String(data: stdout, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? "Batch export complete"
    }

    private func runProcess(executable: URL, arguments: [String]) async throws -> (Data, String, Int32) {
        try await withCheckedThrowingContinuation { continuation in
            let process = Process()
            process.executableURL = executable
            process.arguments = arguments

            let stdoutPipe = Pipe()
            let stderrPipe = Pipe()
            process.standardOutput = stdoutPipe
            process.standardError = stderrPipe

            process.terminationHandler = { proc in
                let outData = stdoutPipe.fileHandleForReading.readDataToEndOfFile()
                let errData = stderrPipe.fileHandleForReading.readDataToEndOfFile()
                let errText = String(data: errData, encoding: .utf8) ?? ""
                continuation.resume(returning: (outData, errText, proc.terminationStatus))
            }

            do {
                try process.run()
            } catch {
                continuation.resume(throwing: LootBridgeError.launchFailed(error.localizedDescription))
            }
        }
    }
}
