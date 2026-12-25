import AppKit

let output = CommandLine.arguments[1]
try FileManager.default.createDirectory(atPath: output, withIntermediateDirectories: true)
let sizes: [(String, Int)] = [("icon_16x16",16),("icon_16x16@2x",32),("icon_32x32",32),("icon_32x32@2x",64),("icon_128x128",128),("icon_128x128@2x",256),("icon_256x256",256),("icon_256x256@2x",512),("icon_512x512",512),("icon_512x512@2x",1024)]
for (name, size) in sizes {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    let scale = CGFloat(size) / 1024
    let transform = AffineTransform(scale: scale)
    (transform as NSAffineTransform).concat()
    let box = NSBezierPath(roundedRect: NSRect(x: 70, y: 70, width: 884, height: 884), xRadius: 205, yRadius: 205)
    NSColor(calibratedRed: 0.16, green: 0.36, blue: 0.28, alpha: 1).setFill()
    box.fill()
    let ring = NSBezierPath(ovalIn: NSRect(x: 170, y: 190, width: 660, height: 590))
    NSColor.white.withAlphaComponent(0.06).setStroke()
    ring.lineWidth = 2
    ring.stroke()
    let plane = NSBezierPath()
    plane.move(to: NSPoint(x: 280, y: 535))
    plane.line(to: NSPoint(x: 755, y: 756))
    plane.line(to: NSPoint(x: 570, y: 285))
    plane.line(to: NSPoint(x: 475, y: 466))
    plane.close()
    NSColor(calibratedRed: 0.92, green: 0.96, blue: 0.88, alpha: 1).setFill()
    plane.fill()
    let fold = NSBezierPath()
    fold.move(to: NSPoint(x: 475, y: 466))
    fold.line(to: NSPoint(x: 626, y: 624))
    NSColor(calibratedRed: 0.16, green: 0.36, blue: 0.28, alpha: 1).setStroke()
    fold.lineWidth = 21
    fold.lineCapStyle = .round
    fold.stroke()
    NSGraphicsContext.restoreGraphicsState()
    try bitmap.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: "\(output)/\(name).png"))
}
