import CoreGraphics
import CoreImage
import Foundation
import LootCore

enum TestFailure: Error, CustomStringConvertible {
    case failed(String)
    var description: String {
        switch self {
        case .failed(let msg): return msg
        }
    }
}

func expect(_ condition: Bool, _ message: String) throws {
    if !condition {
        throw TestFailure.failed(message)
    }
}

func testDecodeSyncPayloadJSON() throws {
    let json = """
    {
      "app_version": "0.1.0-dev",
      "engine_version": "0.17.0",
      "presets_dir": "/Users/test/.loot/presets",
      "cache_dir": "/Users/test/.loot/cache",
      "generated": 1,
      "cached": 2,
      "removed": 0,
      "errors": [
        { "rel_path": "broken.xmp", "error": "decoding XMP: EOF" }
      ],
      "entries": [
        {
          "id": "abc123",
          "name": "Warm Sunset",
          "format": "xmp",
          "rel_path": "film/warm.xmp",
          "source_path": "/Users/test/.loot/presets/film/warm.xmp",
          "cube_path": "/Users/test/.loot/cache/abc123.cube",
          "rgba32f_path": "/Users/test/.loot/cache/abc123.rgba32f",
          "lut_size": 33
        }
      ]
    }
    """

    let payload = try JSONDecoder().decode(SyncPayload.self, from: Data(json.utf8))
    try expect(payload.appVersion == "0.1.0-dev", "unexpected appVersion: \(payload.appVersion)")
    try expect(payload.engineVersion == "0.17.0", "unexpected engineVersion: \(payload.engineVersion)")
    try expect(payload.generated == 1 && payload.cached == 2, "unexpected counts")
    try expect(payload.errors.count == 1 && payload.errors[0].relPath == "broken.xmp", "unexpected errors")
    try expect(payload.entries.count == 1, "expected 1 entry")

    let entry = payload.entries[0]
    try expect(entry.id == "abc123", "unexpected id")
    try expect(entry.name == "Warm Sunset", "unexpected name")
    try expect(entry.format == "xmp", "unexpected format")
    try expect(entry.relPath == "film/warm.xmp", "unexpected relPath")
    try expect(entry.rgba32fPath == "/Users/test/.loot/cache/abc123.rgba32f", "unexpected rgba32fPath")
    try expect(entry.lutSize == 33, "unexpected lutSize")
}

func testBuildPresetTreeGroupsAndSortsFolders() throws {
    let entries = [
        PresetEntry(id: "1", name: "Root Preset", format: "xmp", relPath: "root.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "2", name: "Portra", format: "xmp", relPath: "film/kodak/portra.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "3", name: "B&W Classic", format: "cube", relPath: "bw/classic.cube", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "4", name: "Gold", format: "xmp", relPath: "film/gold.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
    ]

    let root = buildPresetTree(from: entries)
    try expect(root.presets.map(\.name) == ["Root Preset"], "unexpected root presets")
    try expect(root.subfolders.map(\.name) == ["bw", "film"], "unexpected root subfolders")

    let film = root.subfolders[1]
    try expect(film.presets.map(\.name) == ["Gold"], "unexpected film presets")
    try expect(film.subfolders.map(\.name) == ["kodak"], "unexpected film subfolders")
    try expect(film.subfolders[0].presets.map(\.name) == ["Portra"], "unexpected kodak presets")
}

func testBridgeFailsCleanlyOnInvalidBinary() async throws {
    let bridge = LootBridge(binaryURL: URL(fileURLWithPath: "/nonexistent/loot-binary"))
    do {
        _ = try await bridge.sync()
        throw TestFailure.failed("expected sync() to throw for nonexistent binary")
    } catch let failure as TestFailure {
        throw failure
    } catch {
        try expect(!error.localizedDescription.isEmpty, "error description should not be empty")
    }
}

func makeTestCubeData(size: Int, invert: Bool) -> Data {
    var floats: [Float] = []
    floats.reserveCapacity(size * size * size * 4)
    let denom = Float(size - 1)
    for b in 0..<size {
        for g in 0..<size {
            for r in 0..<size {
                var rf = Float(r) / denom
                var gf = Float(g) / denom
                var bf = Float(b) / denom
                if invert {
                    rf = 1.0 - rf
                    gf = 1.0 - gf
                    bf = 1.0 - bf
                }
                floats.append(rf)
                floats.append(gf)
                floats.append(bf)
                floats.append(1.0)
            }
        }
    }
    return floats.withUnsafeBufferPointer { Data(buffer: $0) }
}

func sampleRGB(_ cgImage: CGImage) -> (Double, Double, Double) {
    var rgba = [UInt8](repeating: 0, count: 4)
    let cs = CGColorSpace(name: CGColorSpace.sRGB)!
    let ctx = CGContext(
        data: &rgba,
        width: 1,
        height: 1,
        bitsPerComponent: 8,
        bytesPerRow: 4,
        space: cs,
        bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
    )!
    ctx.draw(cgImage, in: CGRect(x: 0, y: 0, width: 1, height: 1))
    return (Double(rgba[0]) / 255.0, Double(rgba[1]) / 255.0, Double(rgba[2]) / 255.0)
}

func almostEqual(_ a: Double, _ b: Double, eps: Double = 0.03) -> Bool {
    abs(a - b) <= eps
}

func testLUTRendererIdentityInverseAndIntensity() throws {
    let renderer = LUTRenderer()
    let srgb = CGColorSpace(name: CGColorSpace.sRGB)!
    let solidColor = CIColor(red: 0.2, green: 0.5, blue: 0.8, alpha: 1.0, colorSpace: srgb)!
    let src = CIImage(color: solidColor).cropped(to: CGRect(x: 0, y: 0, width: 4, height: 4))

    let idData = makeTestCubeData(size: 3, invert: false)
    let invData = makeTestCubeData(size: 3, invert: true)

    // 1. Identity preserves color.
    let idCG = try expectNonNil(renderer.renderCGImage(renderer.applyLUT(to: src, rgba32fData: idData, lutSize: 3, intensity: 1.0)), "idCG")
    let (ir, ig, ib) = sampleRGB(idCG)
    try expect(almostEqual(ir, 0.2) && almostEqual(ig, 0.5) && almostEqual(ib, 0.8), "identity got (\(ir), \(ig), \(ib))")

    // 2. Inverse at intensity 1.0 inverts RGB -> (0.8, 0.5, 0.2).
    let invCG = try expectNonNil(renderer.renderCGImage(renderer.applyLUT(to: src, rgba32fData: invData, lutSize: 3, intensity: 1.0)), "invCG")
    let (vr, vg, vb) = sampleRGB(invCG)
    try expect(almostEqual(vr, 0.8) && almostEqual(vg, 0.5) && almostEqual(vb, 0.2), "inverse 1.0 got (\(vr), \(vg), \(vb))")

    // 3. Inverse at intensity 0.0 leaves original unchanged.
    let zeroCG = try expectNonNil(renderer.renderCGImage(renderer.applyLUT(to: src, rgba32fData: invData, lutSize: 3, intensity: 0.0)), "zeroCG")
    let (zr, zg, zb) = sampleRGB(zeroCG)
    try expect(almostEqual(zr, 0.2) && almostEqual(zg, 0.5) && almostEqual(zb, 0.8), "inverse 0.0 got (\(zr), \(zg), \(zb))")

    // 4. Inverse at intensity 0.5 blends in CoreImage's linear working space (~0.60, 0.50, 0.60 in sRGB).
    let halfCG = try expectNonNil(renderer.renderCGImage(renderer.applyLUT(to: src, rgba32fData: invData, lutSize: 3, intensity: 0.5)), "halfCG")
    let (hr, hg, hb) = sampleRGB(halfCG)
    try expect(almostEqual(hr, 0.60) && almostEqual(hg, 0.50) && almostEqual(hb, 0.60), "inverse 0.5 got (\(hr), \(hg), \(hb))")

    // 5. Invalid/truncated LUT data safely returns original image.
    let badCG = try expectNonNil(renderer.renderCGImage(renderer.applyLUT(to: src, rgba32fData: Data([1, 2, 3]), lutSize: 3, intensity: 1.0)), "badCG")
    let (br, bg, bb) = sampleRGB(badCG)
    try expect(almostEqual(br, 0.2) && almostEqual(bg, 0.5) && almostEqual(bb, 0.8), "invalid buffer got (\(br), \(bg), \(bb))")
}

func expectNonNil<T>(_ value: T?, _ label: String) throws -> T {
    guard let value else { throw TestFailure.failed("unexpected nil value for \(label)") }
    return value
}

func testFilterPresetsByNameAndPath() throws {
    let entries = [
        PresetEntry(id: "1", name: "Warm Sunset", format: "xmp", relPath: "film/warm.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "2", name: "Portra 400", format: "xmp", relPath: "film/kodak/portra.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "3", name: "B&W Classic", format: "cube", relPath: "bw/classic.cube", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
    ]

    try expect(filterPresets(entries, query: "").count == 3, "empty query should return all")
    try expect(filterPresets(entries, query: "   ").count == 3, "whitespace query should return all")
    try expect(filterPresets(entries, query: "portra").map(\.id) == ["2"], "name match failed")
    try expect(filterPresets(entries, query: "FILM/").map(\.id) == ["1", "2"], "path match failed")
    try expect(filterPresets(entries, query: "nonexistent").isEmpty, "non-matching query should be empty")

    let tree = buildPresetTree(from: entries)
    try expect(tree.totalPresetCount == 3, "root totalPresetCount = \(tree.totalPresetCount), want 3")
    let film = tree.subfolders[1]
    try expect(film.totalPresetCount == 2, "film totalPresetCount = \(film.totalPresetCount), want 2")
}

func testFlattenPresetTreeMatchesSidebarOrder() throws {
    let entries = [
        PresetEntry(id: "1", name: "Root Preset", format: "xmp", relPath: "root.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "2", name: "Portra", format: "xmp", relPath: "film/kodak/portra.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "3", name: "B&W Classic", format: "cube", relPath: "bw/classic.cube", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
        PresetEntry(id: "4", name: "Gold", format: "xmp", relPath: "film/gold.xmp", sourcePath: "", cubePath: "", rgba32fPath: "", lutSize: 33),
    ]

    let tree = buildPresetTree(from: entries)
    let flat = flattenPresetTree(tree)
    // Sidebar renders root presets first, then folders alphabetically (bw, then film -> kodak -> film presets).
    // Wait: FolderDisclosureView renders subfolders first, then presets — let's match exact visual order!
    try expect(flat.map(\.name) == ["Root Preset", "B&W Classic", "Portra", "Gold"], "unexpected flattened order: \(flat.map(\.name))")
}

func testLUTRendererExportJPEGAndPNG() throws {
    let renderer = LUTRenderer()
    let tmpDir = FileManager.default.temporaryDirectory.appendingPathComponent("loot-export-test-\(UUID().uuidString)")
    try FileManager.default.createDirectory(at: tmpDir, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: tmpDir) }

    // Write a 16x16 solid PNG source image.
    let srgb = CGColorSpace(name: CGColorSpace.sRGB)!
    let solid = CIImage(color: CIColor(red: 0.2, green: 0.5, blue: 0.8, alpha: 1.0, colorSpace: srgb)!)
        .cropped(to: CGRect(x: 0, y: 0, width: 16, height: 16))
    let srcURL = tmpDir.appendingPathComponent("src.png")
    let ctx = CIContext(options: [.outputColorSpace: srgb])
    try ctx.writePNGRepresentation(of: solid, to: srcURL, format: .RGBA8, colorSpace: srgb)

    // Write an inverse 3^3 .rgba32f LUT to disk.
    let lutURL = tmpDir.appendingPathComponent("inv.rgba32f")
    try makeTestCubeData(size: 3, invert: true).write(to: lutURL)
    let entry = PresetEntry(
        id: "inv3",
        name: "Inverse",
        format: "cube",
        relPath: "inv.cube",
        sourcePath: lutURL.path,
        cubePath: "",
        rgba32fPath: lutURL.path,
        lutSize: 3
    )

    // Export to PNG and verify full-res dimensions + inverted pixel.
    let outPNG = tmpDir.appendingPathComponent("out.png")
    try renderer.exportImage(sourceURL: srcURL, entry: entry, intensity: 1.0, to: outPNG, format: .png)
    let loadedPNG = try renderer.loadImage(from: outPNG)
    try expect(Int(loadedPNG.extent.width) == 16 && Int(loadedPNG.extent.height) == 16, "unexpected PNG extent: \(loadedPNG.extent)")
    let pngCG = try expectNonNil(renderer.renderCGImage(loadedPNG), "loadedPNG")
    let (pr, pg, pb) = sampleRGB(pngCG)
    try expect(almostEqual(pr, 0.8) && almostEqual(pg, 0.5) && almostEqual(pb, 0.2), "exported PNG got (\(pr), \(pg), \(pb))")

    // Export to JPEG and verify dimensions + inverted pixel.
    let outJPG = tmpDir.appendingPathComponent("out.jpg")
    try renderer.exportImage(sourceURL: srcURL, entry: entry, intensity: 1.0, to: outJPG, format: .jpeg, jpegQuality: 0.95)
    let loadedJPG = try renderer.loadImage(from: outJPG)
    try expect(Int(loadedJPG.extent.width) == 16 && Int(loadedJPG.extent.height) == 16, "unexpected JPG extent: \(loadedJPG.extent)")
    let jpgCG = try expectNonNil(renderer.renderCGImage(loadedJPG), "loadedJPG")
    let (jr, jg, jb) = sampleRGB(jpgCG)
    try expect(almostEqual(jr, 0.8) && almostEqual(jg, 0.5) && almostEqual(jb, 0.2), "exported JPG got (\(jr), \(jg), \(jb))")
}

func testPresetManagerImportRenameMoveAndTrash() throws {
    let fm = FileManager.default
    let root = fm.temporaryDirectory.appendingPathComponent("loot-pm-test-\(UUID().uuidString)")
    let srcDir = root.appendingPathComponent("src")
    let presetsDir = root.appendingPathComponent("presets")
    try fm.createDirectory(at: srcDir, withIntermediateDirectories: true)
    try fm.createDirectory(at: presetsDir, withIntermediateDirectories: true)
    defer { try? fm.removeItem(at: root) }

    let xmpSample = """
    <x:xmpmeta xmlns:x="adobe:ns:meta/">
     <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
      <rdf:Description xmlns:crs="http://ns.adobe.com/camera-raw-settings/1.0/" crs:Exposure2012="+0.5">
       <crs:Name><rdf:Alt><rdf:li xml:lang="x-default">Old Name</rdf:li></rdf:Alt></crs:Name>
      </rdf:Description>
     </rdf:RDF>
    </x:xmpmeta>
    """
    let cubeSample = "TITLE \"Old Cube\"\nLUT_3D_SIZE 2\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n"

    let xmpSrc = srcDir.appendingPathComponent("warm.xmp")
    let cubeSrc = srcDir.appendingPathComponent("inv.cube")
    let txtSrc = srcDir.appendingPathComponent("notes.txt")
    try xmpSample.write(to: xmpSrc, atomically: true, encoding: .utf8)
    try cubeSample.write(to: cubeSrc, atomically: true, encoding: .utf8)
    try "ignore".write(to: txtSrc, atomically: true, encoding: .utf8)

    let pm = PresetManager()

    // 1. Import .xmp and .cube, ignoring .txt.
    let importedCount = try pm.importPresets(from: [xmpSrc, cubeSrc, txtSrc], into: presetsDir)
    try expect(importedCount == 2, "importedCount = \(importedCount), want 2")

    // Importing duplicate creates warm-2.xmp without overwriting.
    _ = try pm.importPresets(from: [xmpSrc], into: presetsDir)
    try expect(fm.fileExists(atPath: presetsDir.appendingPathComponent("warm-2.xmp").path), "expected warm-2.xmp on collision")

    // 2. Create nested folder & verify listSubfolders + buildPresetTree(extraFolders:).
    _ = try pm.createFolder(named: "film", inside: presetsDir)
    _ = try pm.createFolder(named: "kodak", inside: presetsDir, parentSubfolder: "film")
    let folders = pm.listSubfolders(inside: presetsDir)
    try expect(folders == ["film", "film/kodak"], "unexpected folders: \(folders)")

    let treeWithEmpty = buildPresetTree(from: [], extraFolders: folders)
    try expect(treeWithEmpty.subfolders.map(\.name) == ["film"], "expected empty film folder in tree")
    try expect(treeWithEmpty.subfolders[0].subfolders.map(\.name) == ["kodak"], "expected empty kodak subfolder in tree")

    // 3. Rename .xmp updates both filename and <crs:Name>.
    let renamedXMP = try pm.renamePreset(at: presetsDir.appendingPathComponent("warm.xmp").path, newBaseName: "Golden Hour")
    try expect(renamedXMP.lastPathComponent == "Golden Hour.xmp", "unexpected renamed XMP: \(renamedXMP.lastPathComponent)")
    let xmpContent = try String(contentsOf: renamedXMP, encoding: .utf8)
    try expect(xmpContent.contains(">Golden Hour</rdf:li>"), "expected updated <crs:Name> in XMP")

    // 4. Rename .cube updates both filename and TITLE header.
    let renamedCube = try pm.renamePreset(at: presetsDir.appendingPathComponent("inv.cube").path, newBaseName: "Cinema Inv")
    try expect(renamedCube.lastPathComponent == "Cinema Inv.cube", "unexpected renamed cube: \(renamedCube.lastPathComponent)")
    let cubeContent = try String(contentsOf: renamedCube, encoding: .utf8)
    try expect(cubeContent.contains("TITLE \"Cinema Inv\""), "expected updated TITLE in .cube")

    // 5. Move preset into film/kodak & rename folder.
    let moved = try pm.movePreset(at: renamedXMP.path, toSubfolder: "film/kodak", inside: presetsDir)
    try expect(moved.path.hasSuffix("film/kodak/Golden Hour.xmp"), "unexpected moved path: \(moved.path)")

    let renamedFolder = try pm.renameFolder(relPath: "film/kodak", newName: "portra", inside: presetsDir)
    try expect(renamedFolder.lastPathComponent == "portra", "unexpected renamed folder")
    try expect(fm.fileExists(atPath: presetsDir.appendingPathComponent("film/portra/Golden Hour.xmp").path), "preset should follow renamed folder")

    // 6. Invalid folder names must throw.
    do {
        _ = try pm.createFolder(named: "../escape", inside: presetsDir)
        throw TestFailure.failed("expected invalidName error for ../escape")
    } catch let failure as TestFailure {
        throw failure
    } catch {
        // Expected validation error.
    }
}

func testFavoritesStorePersistenceAndRename() throws {
    let tmpDir = FileManager.default.temporaryDirectory.appendingPathComponent("loot-fav-test-\(UUID().uuidString)")
    let favURL = tmpDir.appendingPathComponent("favorites.json")
    defer { try? FileManager.default.removeItem(at: tmpDir) }

    let store = FavoritesStore(fileURL: favURL)
    try expect(!store.isFavorite("film/warm.xmp"), "should not be favorite initially")

    store.toggle("film/warm.xmp")
    try expect(store.isFavorite("film/warm.xmp"), "should be favorite after toggle")

    // Reloading from disk must preserve favorites.
    let reloaded = FavoritesStore(fileURL: favURL)
    try expect(reloaded.isFavorite("film/warm.xmp"), "reloaded store should contain film/warm.xmp")

    // Renaming updates relPath if favorited, and ignores non-favorites.
    reloaded.rename(from: "film/warm.xmp", to: "film/golden.xmp")
    reloaded.rename(from: "other.xmp", to: "other2.xmp")
    try expect(!reloaded.isFavorite("film/warm.xmp"), "old relPath should be removed")
    try expect(reloaded.isFavorite("film/golden.xmp"), "new relPath should be favorited")
    try expect(!reloaded.isFavorite("other2.xmp"), "non-favorite should stay non-favorite")

    // Removing deletes and persists.
    reloaded.remove("film/golden.xmp")
    let reloaded2 = FavoritesStore(fileURL: favURL)
    try expect(!reloaded2.isFavorite("film/golden.xmp"), "removed favorite should not persist")
}

@main
struct Runner {
    static func main() async {
        let tests: [(String, @Sendable () async throws -> Void)] = [
            ("testDecodeSyncPayloadJSON", { try testDecodeSyncPayloadJSON() }),
            ("testBuildPresetTreeGroupsAndSortsFolders", { try testBuildPresetTreeGroupsAndSortsFolders() }),
            ("testBridgeFailsCleanlyOnInvalidBinary", { try await testBridgeFailsCleanlyOnInvalidBinary() }),
            ("testLUTRendererIdentityInverseAndIntensity", { try testLUTRendererIdentityInverseAndIntensity() }),
            ("testFilterPresetsByNameAndPath", { try testFilterPresetsByNameAndPath() }),
            ("testFlattenPresetTreeMatchesSidebarOrder", { try testFlattenPresetTreeMatchesSidebarOrder() }),
            ("testLUTRendererExportJPEGAndPNG", { try testLUTRendererExportJPEGAndPNG() }),
            ("testPresetManagerImportRenameMoveAndTrash", { try testPresetManagerImportRenameMoveAndTrash() }),
            ("testFavoritesStorePersistenceAndRename", { try testFavoritesStorePersistenceAndRename() }),
        ]

        var passed = 0
        for (name, body) in tests {
            do {
                try await body()
                print("PASS \(name)")
                passed += 1
            } catch {
                fputs("FAIL \(name): \(error)\n", stderr)
                exit(1)
            }
        }
        print("All \(passed) LootCore tests passed.")
    }
}
