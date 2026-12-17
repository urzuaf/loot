import Foundation

/// Errors thrown while invoking the `hpa` CLI binary.
public enum HPABridgeError: Error, LocalizedError, Sendable {
    case binaryNotFound(String)
    case launchFailed(String)
    case commandFailed(exitCode: Int32, stderr: String)
    case invalidJSON(String)

    public var errorDescription: String? {
        switch self {
        case .binaryNotFound(let details):
            return "hpa binary not found: \(details)"
        case .launchFailed(let details):
            return "failed to launch hpa: \(details)"
        case .commandFailed(let code, let stderr):
            let msg = stderr.trimmingCharacters(in: .whitespacesAndNewlines)
            return msg.isEmpty ? "hpa exited with code \(code)" : "hpa exited with code \(code): \(msg)"
        case .invalidJSON(let details):
            return "invalid JSON from hpa: \(details)"
        }
    }
}

/// Executes the Go `hpa` CLI binary to synchronize presets and return structured JSON.
public struct HPABridge: Sendable {
    public let binaryURL: URL?

    public init(binaryURL: URL? = nil) {
        self.binaryURL = binaryURL
    }

    /// Resolves the `hpa` executable URL: explicit URL -> HPA_BIN env -> Bundle.main -> `/usr/bin/env hpa`.
    public func resolveExecutable() -> (executable: URL, prefixArgs: [String]) {
        if let explicit = binaryURL {
            return (explicit, [])
        }
        if let envPath = ProcessInfo.processInfo.environment["HPA_BIN"], !envPath.isEmpty {
            return (URL(fileURLWithPath: envPath), [])
        }
        if let bundled = Bundle.main.url(forResource: "hpa", withExtension: nil) {
            return (bundled, [])
        }
        return (URL(fileURLWithPath: "/usr/bin/env"), ["hpa"])
    }

    /// Runs `hpa sync -json` asynchronously and decodes the resulting `SyncPayload`.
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
            throw HPABridgeError.commandFailed(exitCode: exitCode, stderr: stderr)
        }

        do {
            return try JSONDecoder().decode(SyncPayload.self, from: stdout)
        } catch {
            throw HPABridgeError.invalidJSON(error.localizedDescription)
        }
    }

    /// Invokes `hpa apply` asynchronously to batch-grade an input directory into `outputDir`.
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
            throw HPABridgeError.commandFailed(exitCode: exitCode, stderr: stderr)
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
                continuation.resume(throwing: HPABridgeError.launchFailed(error.localizedDescription))
            }
        }
    }
}
