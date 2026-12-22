// BarcodeDetector ships in Chrome but is not in the TypeScript DOM types yet,
// so the small part the scanner uses is declared here.
interface DetectedBarcode {
  rawValue: string
}

interface BarcodeDetectorInstance {
  detect(source: CanvasImageSource): Promise<DetectedBarcode[]>
}

declare const BarcodeDetector: {
  new (options?: { formats?: string[] }): BarcodeDetectorInstance
  getSupportedFormats(): Promise<string[]>
}
