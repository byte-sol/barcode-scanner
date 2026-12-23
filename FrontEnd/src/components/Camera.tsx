import type { BarcodeFormat as Format, DecodeHintType as Hint } from '@zxing/library'
import { useCallback, useEffect, useRef, useState } from 'react'

// The camera is the way a barcode gets in, but it is never the only way: if the
// browser has no BarcodeDetector and the decoder cannot load, or the shop
// assistant refuses the camera prompt, this shows why and the field below the
// view keeps working.

type CameraState = 'starting' | 'on' | 'blocked' | 'unsupported' | 'failed'

export function Camera({ onScan, hideHint = false }: { onScan: (code: string) => void; hideHint?: boolean }) {
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const onScanRef = useRef(onScan)
  const activeRef = useRef(true)
  const cleanupRef = useRef<(() => void) | null>(null)
  const runIdRef = useRef(0)

  useEffect(() => {
    onScanRef.current = onScan
  }, [onScan])

  const [state, setState] = useState<CameraState>('starting')
  const [showManualHint, setShowManualHint] = useState(false)

  const startCamera = useCallback(async () => {
    cleanupRef.current?.()
    cleanupRef.current = null
    const runId = ++runIdRef.current
    const isStale = () => !activeRef.current || runIdRef.current !== runId

    if (!navigator.mediaDevices?.getUserMedia) {
      setState('unsupported')
      return
    }

    setState('starting')
    setShowManualHint(false)

    const facingMode = { ideal: 'environment' }
    let stream: MediaStream
    try {
      const supported = navigator.mediaDevices.getSupportedConstraints?.() as
        | (MediaTrackSupportedConstraints & { focusMode?: boolean })
        | undefined
      const continuousFocus: MediaTrackConstraintSet & { focusMode: string } = { focusMode: 'continuous' }
      try {
        stream = await navigator.mediaDevices.getUserMedia({
          video: {
            facingMode,
            width: { ideal: 1280 },
            height: { ideal: 720 },
            ...(supported?.focusMode ? { advanced: [continuousFocus] } : {}),
          },
          audio: false,
        })
      } catch (error) {
        if (isStale()) return
        if (error instanceof DOMException && (error.name === 'NotAllowedError' || error.name === 'SecurityError')) {
          throw error
        }
        stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode }, audio: false })
      }
    } catch {
      if (!isStale()) setState('blocked')
      return
    }

    const video = videoRef.current
    if (!video || isStale()) {
      stream.getTracks().forEach((track) => track.stop())
      return
    }

    let timer: number | undefined
    let hintTimer: number | undefined
    let controls: { stop: () => void } | null = null
    const cleanup = () => {
      window.clearInterval(timer)
      window.clearTimeout(hintTimer)
      controls?.stop()
      stream.getTracks().forEach((track) => track.stop())
    }
    cleanupRef.current = cleanup

    video.srcObject = stream
    try {
      await video.play()
    } catch {
      // A refused autoplay is not fatal: the stream is already attached.
    }

    if (isStale()) return

    let detector: BarcodeDetectorInstance | undefined
    if ('BarcodeDetector' in window) {
      try {
        const supported = await BarcodeDetector.getSupportedFormats()
        const formats = ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'code_128', 'code_39', 'itf', 'qr_code']
          .filter((format) => supported.includes(format))
        if (formats.length) detector = new BarcodeDetector({ formats })
      } catch {
        // Try the library if the browser advertises a detector but cannot start it.
      }
    }
    if (isStale()) return

    if (detector) {
      let scanning = false
      timer = window.setInterval(async () => {
        if (scanning || video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) return
        scanning = true
        try {
          const codes = await detector.detect(video)
          const value = codes[0]?.rawValue
          if (value && !isStale()) onScanRef.current(value)
        } catch {
          // Keep scanning after a failed frame.
        } finally {
          scanning = false
        }
      }, 250)
    } else {
      try {
        const [
          { BrowserMultiFormatReader, HTMLCanvasElementLuminanceSource },
          { BarcodeFormat, BinaryBitmap, DecodeHintType, HybridBinarizer, NotFoundException },
        ] = await Promise.all([import('@zxing/browser'), import('@zxing/library')])
        if (isStale()) return

        const hints = new Map<Hint, Format[] | boolean>([
          [DecodeHintType.POSSIBLE_FORMATS, [
            BarcodeFormat.EAN_13, BarcodeFormat.EAN_8, BarcodeFormat.UPC_A, BarcodeFormat.UPC_E,
            BarcodeFormat.CODE_128, BarcodeFormat.CODE_39, BarcodeFormat.ITF, BarcodeFormat.QR_CODE,
          ]],
          [DecodeHintType.TRY_HARDER, true],
        ])

        // ZXing JS has no ALSO_INVERTED hint. Retry a missed frame with light and dark swapped.
        class CameraReader extends BrowserMultiFormatReader {
          override decodeFromCanvas(canvas: HTMLCanvasElement) {
            const source = new HTMLCanvasElementLuminanceSource(canvas)
            try {
              return this.decodeBitmap(new BinaryBitmap(new HybridBinarizer(source)))
            } catch (error) {
              if (!(error instanceof NotFoundException)) throw error
              const inverted = new HTMLCanvasElementLuminanceSource(canvas).invert()
              return this.decodeBitmap(new BinaryBitmap(new HybridBinarizer(inverted)))
            }
          }
        }

        const reader = new CameraReader(hints)
        hintTimer = window.setTimeout(() => {
          if (!isStale()) setShowManualHint(true)
        }, 8000)
        controls = await reader.decodeFromVideoElement(video, (result) => {
          if (!result || isStale()) return
          window.clearTimeout(hintTimer)
          setShowManualHint(false)
          onScanRef.current(result.getText())
        })
        if (isStale()) {
          controls.stop()
          return
        }
      } catch {
        if (!isStale()) {
          cleanup()
          cleanupRef.current = null
          setState('failed')
        }
        return
      }
    }

    if (!isStale()) setState('on')
  }, [])

  useEffect(() => {
    activeRef.current = true
    void startCamera()

    return () => {
      activeRef.current = false
      cleanupRef.current?.()
      cleanupRef.current = null
    }
  }, [startCamera])

  return (
    <div
      className={`relative w-full overflow-hidden bg-[#111417] ${
        state === 'on' ? 'h-[32vh] max-h-[300px] min-h-[180px]' : 'h-44'
      }`}
    >
      <video
        ref={videoRef}
        playsInline
        muted
        className={`h-full w-full object-cover ${state === 'on' ? '' : 'opacity-0'}`}
      />
      {state === 'on' ? (
        <>
          <div className="pointer-events-none absolute inset-0 grid place-items-center">
            <div className="h-24 w-3/4 border border-white/60 ring-1 ring-black/40" />
          </div>
          {hideHint ? null : (
            <p className="absolute inset-x-2 bottom-2 mx-auto w-fit rounded bg-black/70 px-2 py-1 text-center text-label text-white" aria-live="polite">
              {showManualHint ? 'Try moving closer, or type the barcode below.' : 'Hold the barcode inside the frame'}
            </p>
          )}
        </>
      ) : (
        <div className="absolute inset-0 grid place-items-center px-6 pb-14 text-center">
          <div>
            <p className="text-sm font-medium text-white/90">{title(state)}</p>
            <p className="mt-1 text-label leading-relaxed text-white/60">{hint(state)}</p>
            {state === 'blocked' ? (
              <button
                type="button"
                onClick={() => void startCamera()}
                className="mt-3 h-10 rounded-md bg-white px-4 text-meta font-semibold text-[#111417] active:bg-white/80"
              >
                Grant access
              </button>
            ) : null}
          </div>
        </div>
      )}
    </div>
  )
}

function title(state: CameraState): string {
  switch (state) {
    case 'starting':
      return 'Starting the camera…'
    case 'blocked':
      return 'Camera is blocked'
    case 'unsupported':
      return 'No camera here'
    default:
      return 'Camera unavailable'
  }
}

function hint(state: CameraState): string {
  switch (state) {
    case 'starting':
      return 'The first time it may ask for permission.'
    case 'blocked':
      return 'Allow camera access in your browser, or type the barcode below.'
    default:
      return 'Type the barcode below instead.'
  }
}
