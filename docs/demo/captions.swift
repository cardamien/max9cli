// Renders one caption bar per step as a PNG: a dark strip with "$ <command>" in monospace.
// Usage: swift captions.swift <steps.tsv> <output dir> <width px> <height px>
// Writes <output dir>/cap-<n>.png for every step with a caption (n counts from 0, empty captions skipped).
import AppKit

let args = CommandLine.arguments
guard args.count == 5, let width = Int(args[3]), let height = Int(args[4]) else {
    FileHandle.standardError.write("usage: captions.swift <steps.tsv> <output dir> <width> <height>\n".data(using: .utf8)!)
    exit(2)
}
let lines = try String(contentsOfFile: args[1], encoding: .utf8).split(separator: "\n", omittingEmptySubsequences: true)
try FileManager.default.createDirectory(atPath: args[2], withIntermediateDirectories: true)

let ground = NSColor(srgbRed: 0.055, green: 0.075, blue: 0.086, alpha: 1)
let prompt = NSColor(srgbRed: 0.25, green: 0.80, blue: 0.78, alpha: 1)
let text = NSColor(srgbRed: 0.93, green: 0.90, blue: 0.82, alpha: 1)
let font = NSFont.monospacedSystemFont(ofSize: CGFloat(height) * 0.42, weight: .regular)

var n = 0
for line in lines {
    let parts = line.split(separator: "\t", maxSplits: 1, omittingEmptySubsequences: false)
    guard parts.count == 2, !parts[1].isEmpty else { continue }
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: width, pixelsHigh: height, bitsPerSample: 8,
                               samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
                               bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    ground.setFill()
    NSRect(x: 0, y: 0, width: width, height: height).fill()
    let out = NSMutableAttributedString(string: "$ ", attributes: [.font: font, .foregroundColor: prompt])
    out.append(NSAttributedString(string: String(parts[1]), attributes: [.font: font, .foregroundColor: text]))
    let size = out.size()
    out.draw(at: NSPoint(x: CGFloat(height) * 0.5, y: (CGFloat(height) - size.height) / 2))
    NSGraphicsContext.restoreGraphicsState()
    let png = rep.representation(using: .png, properties: [:])!
    try png.write(to: URL(fileURLWithPath: "\(args[2])/cap-\(n).png"))
    n += 1
}
print("\(n) captions")
