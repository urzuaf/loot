import AppKit
import CoreGraphics
import CoreImage
import Foundation
import ImageIO
import Metal

/// Supported output formats for native full-resolution CoreImage export.
public enum ExportFormat: String, CaseIterable, Sendable {
    case jpeg
    case png
    case heic

    public var fileExtension: String {
        switch self {
        case .jpeg: return "jpg"
        case .png: return "png"
        case .heic: return "heic"
        }
    }

    public static func from(url: URL) -> ExportFormat {
        switch url.pathExtension.lowercased() {
        case "png": return .png
        case "heic", "heif": return .heic
        default: return .jpeg
        }
    }
}

/// Errors thrown while loading images or binary LUT data for rendering.
public enum LUTRendererError: Error, LocalizedError, Sendable {
    case imageLoadFailed(URL)
    case lutLoadFailed(String)

    public var errorDescription: String? {
        switch self {
        case .imageLoadFailed(let url):
            return "Unable to load image at \(url.path)"
        case .lutLoadFailed(let path):
            return "Unable to load binary LUT at \(path)"
        }
    }
}

/// GPU-backed CoreImage renderer that applies binary RGBA32F 3D LUTs via `CIColorCubeWithColorSpace`.
public final class LUTRenderer: @unchecked Sendable {
    private let ciContext: CIContext
    private let srgbColorSpace: CGColorSpace
    private let cacheLock = NSLock()
    private var lutDataCache: [String: Data] = [:]

    public init() {
        let srgb = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        self.srgbColorSpace = srgb

        let options: [CIContextOption: Any] = [
            .outputColorSpace: srgb,
            .cacheIntermediates: true,
        ]
        if let device = MTLCreateSystemDefaultDevice() {
            self.ciContext = CIContext(mtlDevice: device, options: options)
        } else {
            self.ciContext = CIContext(options: options)
        }
    }

    /// Loads an image from disk with EXIF orientation automatically applied.
    public func loadImage(from url: URL) throws -> CIImage {
        guard let img = CIImage(contentsOf: url, options: [.applyOrientationProperty: true]) else {
            throw LUTRendererError.imageLoadFailed(url)
        }
        return img
    }

    /// Loads and caches the raw `.rgba32f` Data buffer for a preset entry.
    public func loadLUTData(for entry: PresetEntry) throws -> Data {
        cacheLock.lock()
        if let cached = lutDataCache[entry.id] {
            cacheLock.unlock()
            return cached
        }
        cacheLock.unlock()

        let url = URL(fileURLWithPath: entry.rgba32fPath)
        guard let data = try? Data(contentsOf: url) else {
            throw LUTRendererError.lutLoadFailed(entry.rgba32fPath)
        }

        cacheLock.lock()
        lutDataCache[entry.id] = data
        cacheLock.unlock()
        return data
    }

    /// Clears all cached `.rgba32f` buffers from memory (call after Sync).
    public func clearLUTCache() {
        cacheLock.lock()
        lutDataCache.removeAll()
        cacheLock.unlock()
    }

    /// Downscales an image proportionally so its longest side does not exceed `maxDimension`.
    public func downscale(_ image: CIImage, maxDimension: CGFloat) -> CIImage {
        let extent = image.extent
        let longest = max(extent.width, extent.height)
        guard maxDimension > 0, longest > maxDimension else {
            return image
        }
        let scale = maxDimension / longest
        guard let filter = CIFilter(name: "CILanczosScaleTransform") else {
            return image.transformed(by: CGAffineTransform(scaleX: scale, y: scale))
        }
        filter.setValue(image, forKey: kCIInputImageKey)
        filter.setValue(scale, forKey: kCIInputScaleKey)
        filter.setValue(1.0, forKey: kCIInputAspectRatioKey)
        return filter.outputImage ?? image
    }

    /// Applies a raw IEEE 754 little-endian RGBA32F 3D LUT to `image` in sRGB space,
    /// blending with the original image according to `intensity` in [0, 1].
    public func applyLUT(
        to image: CIImage,
        rgba32fData: Data,
        lutSize: Int,
        intensity: Double = 1.0
    ) -> CIImage {
        let clampedIntensity = min(max(intensity, 0.0), 1.0)
        let expectedBytes = lutSize * lutSize * lutSize * 16
        guard clampedIntensity > 0.0001, lutSize >= 2, rgba32fData.count == expectedBytes else {
            return image
        }

        guard let cubeFilter = CIFilter(name: "CIColorCubeWithColorSpace") else {
            return image
        }
        cubeFilter.setValue(image, forKey: kCIInputImageKey)
        cubeFilter.setValue(lutSize, forKey: "inputCubeDimension")
        cubeFilter.setValue(rgba32fData, forKey: "inputCubeData")
        cubeFilter.setValue(srgbColorSpace, forKey: "inputColorSpace")

        guard let graded = cubeFilter.outputImage else {
            return image
        }
        if clampedIntensity >= 0.9999 {
            return graded
        }

        guard let dissolve = CIFilter(name: "CIDissolveTransition") else {
            return graded
        }
        dissolve.setValue(image, forKey: kCIInputImageKey)
        dissolve.setValue(graded, forKey: kCIInputTargetImageKey)
        dissolve.setValue(clampedIntensity, forKey: kCIInputTimeKey)
        return dissolve.outputImage ?? graded
    }

    /// Renders a `CIImage` into a `CGImage` in sRGB color space using Metal GPU.
    public func renderCGImage(_ image: CIImage, maxDimension: CGFloat? = nil) -> CGImage? {
        let target = maxDimension.map { downscale(image, maxDimension: $0) } ?? image
        let extent = target.extent.integral
        guard !extent.isEmpty else { return nil }
        return ciContext.createCGImage(target, from: extent, format: .RGBA8, colorSpace: srgbColorSpace)
    }

    /// Renders a `CIImage` into an `NSImage` suitable for SwiftUI display.
    public func renderNSImage(_ image: CIImage, maxDimension: CGFloat? = nil) -> NSImage? {
        guard let cg = renderCGImage(image, maxDimension: maxDimension) else {
            return nil
        }
        return NSImage(cgImage: cg, size: NSSize(width: cg.width, height: cg.height))
    }

    /// Exports `sourceURL` at full native resolution with optional LUT + intensity applied,
    /// preserving image metadata (EXIF/GPS/orientation) via CoreImage representations.
    public func exportImage(
        sourceURL: URL,
        entry: PresetEntry?,
        intensity: Double,
        to destinationURL: URL,
        format: ExportFormat,
        jpegQuality: Double = 0.95
    ) throws {
        let fullImage = try loadImage(from: sourceURL)
        let output: CIImage
        if let entry, intensity > 0.0001 {
            let lutData = try loadLUTData(for: entry)
            output = applyLUT(to: fullImage, rgba32fData: lutData, lutSize: entry.lutSize, intensity: intensity)
        } else {
            output = fullImage
        }

        let quality = min(max(jpegQuality, 0.1), 1.0)
        let lossyOptions: [CIImageRepresentationOption: Any] = [
            CIImageRepresentationOption(rawValue: kCGImageDestinationLossyCompressionQuality as String): quality,
        ]

        switch format {
        case .jpeg:
            try ciContext.writeJPEGRepresentation(
                of: output,
                to: destinationURL,
                colorSpace: srgbColorSpace,
                options: lossyOptions
            )
        case .png:
            try ciContext.writePNGRepresentation(
                of: output,
                to: destinationURL,
                format: .RGBA8,
                colorSpace: srgbColorSpace
            )
        case .heic:
            try ciContext.writeHEIFRepresentation(
                of: output,
                to: destinationURL,
                format: .RGBA8,
                colorSpace: srgbColorSpace,
                options: lossyOptions
            )
        }
    }
}
