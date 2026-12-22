import { useEffect, useRef, useState } from 'react'

// The camera is the way a barcode gets in, but it is never the only way: if the
// browser has no BarcodeDetector and the decoder cannot load, or the shop
// assistant refuses the camera prompt, this shows why and the field below the
// view keeps working.

type CameraState = 'starting' | 'on' | 'blocked' | 'unsupported' | 'failed'

export function Camera({ onScan }: { onScan: (code: string) => void }) {
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const onScanRef = useRef(onScan)

  useEffect(() => {
    onScanRef.current = onScan
  }, [onScan])

  const [state, setState] = useState<CameraState>('starting')
  const [mode, setMode] = useState<'native' | 'library' | ''>('')

  useEffect(() => {
    let stream: MediaStream | null = null
    let timer: number | undefined
    let controls: { stop: () => void } | null = null
    let stopped = false

    async function start() {
      if (!navigator.mediaDevices?.getUserMedia) {
        setState('unsupported')
        return
      }
      try {
        stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: { ideal: 'environment' } },
          audio: false,
        })
      } catch {
        setState('blocked')
        return
      }

      const video = videoRef.current
      if (!video || stopped) {
        stream.getTracks().forEach((track) => track.stop())
        return
      }
      video.srcObject = stream
      try {
        await video.play()
      } catch {
        // A refused autoplay is not fatal: the stream is already attached.
      }

      if ('BarcodeDetector' in window) {
        // Chrome on Android ships the native detector, so nothing is downloaded.
        const supported = await BarcodeDetector.getSupportedFormats()
        const formats = ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'code_128', 'code_39', 'itf'].filter((format) =>
          supported.includes(format),
        )
        const detector = new BarcodeDetector({ formats })
        setMode('native')
        timer = window.setInterval(() => {
          const element = videoRef.current
          if (!element) return
          detector
            .detect(element)
            .then((codes) => {
              const value = codes[0]?.rawValue
              if (value) onScanRef.current(value)
            })
            .catch(() => {})
        }, 250)
      } else {
        // Safari and Firefox: a decoding library, loaded only when it is needed.
        try {
          const { BrowserMultiFormatReader } = await import('@zxing/browser')
          const reader = new BrowserMultiFormatReader()
          controls = await reader.decodeFromVideoElement(video, (result) => {
            if (result) onScanRef.current(result.getText())
          })
          setMode('library')
        } catch {
          setState('failed')
          return
        }
      }

      if (!stopped) setState('on')
    }

    void start()

    return () => {
      stopped = true
      if (timer) window.clearInterval(timer)
      controls?.stop()
      stream?.getTracks().forEach((track) => track.stop())
    }
  }, [])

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
            <div className="h-24 w-3/4 rounded-2xl border-2 border-white/55" />
          </div>
          <p className="absolute inset-x-0 bottom-2 text-center text-[11px] text-white/55">
            {mode === 'native' ? 'Hold the barcode inside the frame' : 'Hold the barcode inside the frame'}
          </p>
        </>
      ) : (
        <div className="absolute inset-0 grid place-items-center px-6 text-center">
          <div>
            <p className="text-sm font-medium text-white/90">{title(state)}</p>
            <p className="mt-1 text-xs leading-relaxed text-white/55">{hint(state)}</p>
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
