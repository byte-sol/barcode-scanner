import { useCallback, useEffect, useRef, useState } from 'react'

// The camera is the way a barcode gets in, but it is never the only way: if the
// browser has no BarcodeDetector and the decoder cannot load, or the shop
// assistant refuses the camera prompt, this shows why and the field below the
// view keeps working.

type CameraState = 'starting' | 'on' | 'blocked' | 'unsupported' | 'failed'

export function Camera({ onScan }: { onScan: (code: string) => void }) {
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const onScanRef = useRef(onScan)
  const activeRef = useRef(true)
  const cleanupRef = useRef<(() => void) | null>(null)
  const runIdRef = useRef(0)

  useEffect(() => {
    onScanRef.current = onScan
  }, [onScan])

  const [state, setState] = useState<CameraState>('starting')
  const [mode, setMode] = useState<'native' | 'library' | ''>('')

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

    let stream: MediaStream
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode: { ideal: 'environment' } },
        audio: false,
      })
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
    let controls: { stop: () => void } | null = null
    cleanupRef.current = () => {
      if (timer) window.clearInterval(timer)
      controls?.stop()
      stream.getTracks().forEach((track) => track.stop())
    }

    video.srcObject = stream
    try {
      await video.play()
    } catch {
      // A refused autoplay is not fatal: the stream is already attached.
    }

    if (isStale()) {
      cleanupRef.current?.()
      cleanupRef.current = null
      return
    }

    if ('BarcodeDetector' in window) {
      // Chrome on Android ships the native detector, so nothing is downloaded.
      const supported = await BarcodeDetector.getSupportedFormats()
      const formats = ['ean_13', 'ean_8', 'upc_a', 'upc_e', 'code_128', 'code_39', 'itf'].filter((format) =>
        supported.includes(format),
      )
      if (isStale()) {
        cleanupRef.current?.()
        cleanupRef.current = null
        return
      }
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
        if (isStale()) {
          cleanupRef.current?.()
          cleanupRef.current = null
          return
        }
        const reader = new BrowserMultiFormatReader()
        controls = await reader.decodeFromVideoElement(video, (result) => {
          if (result) onScanRef.current(result.getText())
        })
        if (isStale()) {
          controls.stop()
          return
        }
        setMode('library')
      } catch {
        if (!isStale()) setState('failed')
        return
      }
    }

    if (!isStale()) setState('on')
  }, [])

  useEffect(() => {
    activeRef.current = true
    // Opening the camera is the whole point of the effect: it has to happen
    // after mount, and it reports its own progress as it goes.
    // eslint-disable-next-line react-hooks/set-state-in-effect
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
            <div className="h-24 w-3/4 border border-white/60" />
          </div>
          <p className="absolute inset-x-0 bottom-2 text-center text-label text-white/60">
            {mode === 'native' ? 'Hold the barcode inside the frame' : 'Hold the barcode inside the frame'}
          </p>
        </>
      ) : (
        <div className="absolute inset-0 grid place-items-center px-6 text-center">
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
