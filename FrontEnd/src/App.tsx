import { useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import { Scanner, useDevices } from '@yudiel/react-qr-scanner'
import type { IDetectedBarcode, IScannerError } from '@yudiel/react-qr-scanner'
import { playScannerBeep, resumeScannerAudio } from './scannerSound'
import './App.css'

type SubmissionState = 'idle' | 'submitting' | 'submitted' | 'error'
type EntryMethod = 'camera' | 'manual'
type ItemStatus = 'pending' | 'synced' | 'error'
type SnapshotFeedback = 'found' | 'duplicate' | null

interface CollectedBarcode {
  id: string
  value: string
  format: string | null
  entryMethod: EntryMethod
  scannedAt: string
  status: ItemStatus
}

const makeUuid = () => {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) return crypto.randomUUID()
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (char) => {
    const random = Math.floor(Math.random() * 16)
    const value = char === 'x' ? random : (random & 0x3) | 0x8
    return value.toString(16)
  })
}

const barcodeFormatName = (format: string): string => {
  const formats: Record<string, string> = {
    ean_13: 'EAN13',
    ean_8: 'EAN8',
    upc_a: 'UPCA',
    upc_e: 'UPCE',
    code_128: 'CODE128',
    code_39: 'CODE39',
    codabar: 'CODABAR',
    itf: 'ITF',
    qr_code: 'QR_CODE',
  }
  return formats[format] ?? format.toUpperCase()
}

function App() {
  const [clientOrderRef, setClientOrderRef] = useState(makeUuid)
  const [orderId, setOrderId] = useState<string | null>(null)
  const [submissionState, setSubmissionState] = useState<SubmissionState>('idle')
  const [items, setItems] = useState<CollectedBarcode[]>([])
  const [manualValue, setManualValue] = useState('')
  const [manualError, setManualError] = useState('')
  const [cameraError, setCameraError] = useState('')
  const [audioError, setAudioError] = useState('')
  const [snapshotFeedback, setSnapshotFeedback] = useState<SnapshotFeedback>(null)
  const [isCameraActive, setIsCameraActive] = useState(false)
  const [facingMode, setFacingMode] = useState<'environment' | 'user'>('environment')
  const [selectedDeviceId, setSelectedDeviceId] = useState('')

  const devices = useDevices()
  const isLocked = orderId !== null || submissionState === 'submitted'
  const cameraConstraints = useMemo<MediaTrackConstraints>(
    () => selectedDeviceId
      ? { deviceId: { exact: selectedDeviceId } }
      : { facingMode: { ideal: facingMode } },
    [facingMode, selectedDeviceId],
  )

  const appendItem = (value: string, format: string | null, entryMethod: EntryMethod) => {
    const barcode: CollectedBarcode = {
      id: makeUuid(),
      value,
      format,
      entryMethod,
      scannedAt: new Date().toISOString(),
      status: 'pending',
    }
    setItems((current) => [...current, barcode])
  }

  const isDuplicate = (value: string) => items.some((item) => item.value === value)

  const handleScan = (detectedCodes: IDetectedBarcode[]) => {
    if (isLocked) return
    const detectedCode = detectedCodes.find((code) => code.rawValue.trim())
    if (!detectedCode) return

    const value = detectedCode.rawValue.trim()
    if (isDuplicate(value)) {
      setSnapshotFeedback('duplicate')
      setManualError('This barcode is already in the current order.')
      return
    }

    appendItem(value, barcodeFormatName(detectedCode.format), 'camera')
    setSnapshotFeedback('found')
    setManualError('')
    navigator.vibrate?.(60)
    void playScannerBeep('success').catch((error: unknown) => {
      setAudioError(error instanceof Error ? error.message : 'Could not play the scanner confirmation sound.')
    })
  }

  const startScanning = async () => {
    setCameraError('')
    setAudioError('')
    try {
      await resumeScannerAudio()
    } catch (error) {
      setAudioError(error instanceof Error ? error.message : 'Could not enable scanner audio.')
    }
    setIsCameraActive(true)
  }

  const toggleScanning = () => {
    if (isCameraActive) {
      setIsCameraActive(false)
      return
    }
    void startScanning()
  }

  const handleCameraError = (error: IScannerError) => {
    setCameraError(error.message)
    setIsCameraActive(false)
  }

  const addManualCode = (event?: FormEvent) => {
    event?.preventDefault()
    if (isLocked) return
    const value = manualValue.trim()
    if (!value) {
      setManualError('Enter a barcode value.')
      return
    }
    if (isDuplicate(value)) {
      setManualError('This barcode is already in the current order.')
      return
    }
    appendItem(value, null, 'manual')
    setManualValue('')
    setManualError('')
  }

  const removeItem = (id: string) => {
    if (isLocked) return
    setItems((current) => current.filter((item) => item.id !== id))
  }

  const submitOrder = async () => {
    if (isLocked || items.length === 0) return
    setSubmissionState('submitting')

    const idempotencyKey = makeUuid()
    const token = import.meta.env.VITE_API_TOKEN || localStorage.getItem('barcode_api_token') || ''
    const baseUrl = (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/$/, '') || ''

    try {
      const response = await fetch(`${baseUrl}/api/orders`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Authorization: `Bearer ${token}`,
          'Idempotency-Key': idempotencyKey,
        },
        body: JSON.stringify({
          clientOrderRef,
          source: 'camera_snapshot',
          barcodes: items.map(({ value, format, entryMethod, scannedAt }) => ({ value, format, entryMethod, scannedAt })),
        }),
      })

      if (!response.ok) throw new Error(`Server returned ${response.status}`)
      const data = await response.json()
      const generatedOrderId = data.orderId || data.id
      if (!generatedOrderId) throw new Error('Response did not include an order ID')

      setItems((current) => current.map((item) => ({ ...item, status: 'synced' })))
      setOrderId(String(generatedOrderId))
      setSubmissionState('submitted')
      setIsCameraActive(false)
    } catch (error) {
      setItems((current) => current.map((item) => item.status === 'pending' ? { ...item, status: 'error' } : item))
      setSubmissionState('error')
      setCameraError(error instanceof Error ? error.message : 'Could not create the order.')
    }
  }

  const startNewOrder = () => {
    setIsCameraActive(false)
    setClientOrderRef(makeUuid())
    setOrderId(null)
    setSubmissionState('idle')
    setItems([])
    setManualValue('')
    setManualError('')
    setCameraError('')
    setSnapshotFeedback(null)
  }

  return (
    <main className="app-shell">
      <header className="topbar">
        <div className="brand-mark" aria-hidden="true"><span /></div>
        <div>
          <p className="eyebrow">NEW ORDER</p>
          <h1>Barcode Capture</h1>
        </div>
        <div className="order-ref" title={clientOrderRef}>
          <span>Client reference</span>
          <strong>{clientOrderRef.slice(0, 8)}…</strong>
        </div>
      </header>

      {isLocked ? (
        <section className="submitted-banner" role="status">
          <div className="success-icon">✓</div>
          <div>
            <p>Order created</p>
            <h2>Order ID: {orderId}</h2>
          </div>
          <button className="primary-button" type="button" onClick={startNewOrder}>Start New Order</button>
        </section>
      ) : null}

      <div className="workspace">
        <section className="camera-card" aria-label="Barcode camera capture">
          <div className="card-heading">
            <div>
              <p className="step-label">STEP 01</p>
              <h2>Scan a barcode</h2>
            </div>
            <span className="live-status"><i /> {isCameraActive ? 'Scanning' : 'Camera off'}</span>
          </div>

          <div className="camera-frame">
            {isCameraActive && !isLocked ? (
              <Scanner
                onScan={handleScan}
                onError={handleCameraError}
                constraints={cameraConstraints}
                allowMultiple
                scanDelay={1000}
                sound={false}
                components={{ finder: true, torch: true, zoom: true }}
                classNames={{ container: 'scanner-preview' }}
                styles={{
                  container: { width: '100%', height: '100%' },
                  video: { width: '100%', height: '100%', objectFit: 'cover' },
                }}
              />
            ) : (
              <div className="camera-placeholder">
                <div className="scan-icon">⌗</div>
                <p>Camera preview inactive</p>
              </div>
            )}
            <div className="framing-guide" aria-hidden="true"><i /><i /><i /><i /></div>
          </div>

          {cameraError ? <p className="camera-error" role="alert">{cameraError}</p> : null}
          {audioError ? <p className="camera-error" role="alert">{audioError}</p> : null}

          <div className="camera-actions">
            <button
              type="button"
              className="icon-button"
              onClick={() => {
                setSelectedDeviceId('')
                setFacingMode((current) => current === 'environment' ? 'user' : 'environment')
              }}
              disabled={isLocked || !isCameraActive}
              aria-label="Switch camera"
            >↻</button>
            <button
              type="button"
              className="capture-button"
              onClick={toggleScanning}
              disabled={isLocked}
            >
              {isCameraActive ? 'Stop Scanning' : 'Start Scanning'}
            </button>
          </div>

          <div className="camera-select-row">
            <label htmlFor="camera-select">Camera</label>
            <select
              id="camera-select"
              value={selectedDeviceId}
              onChange={(event) => setSelectedDeviceId(event.target.value)}
              disabled={isLocked || devices.length === 0}
            >
              <option value="">Default camera</option>
              {devices.map((device, index) => (
                <option key={device.deviceId} value={device.deviceId}>
                  {device.label || `Camera ${index + 1}`}
                </option>
              ))}
            </select>
          </div>

          {snapshotFeedback ? (
            <div className={`snapshot-feedback ${snapshotFeedback}`} role="status">
              {snapshotFeedback === 'found' && 'Barcode found and added'}
              {snapshotFeedback === 'duplicate' && 'Duplicate barcode ignored'}
            </div>
          ) : null}

          <form className="manual-form" onSubmit={addManualCode}>
            <label htmlFor="manual-code">Or enter manually</label>
            <div className="manual-row">
              <input
                id="manual-code"
                value={manualValue}
                onChange={(event) => { setManualValue(event.target.value); setManualError('') }}
                placeholder="Enter barcode value"
                disabled={isLocked}
                className={manualError ? 'needs-attention' : ''}
                aria-invalid={Boolean(manualError)}
                aria-describedby="manual-error"
              />
              <button type="submit" className="add-button" disabled={isLocked}>Add Code</button>
            </div>
            {manualError ? <p id="manual-error" className="inline-error">{manualError}</p> : null}
          </form>
        </section>

        <section className="items-card" aria-label="Collected barcodes">
          <div className="card-heading">
            <div>
              <p className="step-label">STEP 02</p>
              <h2>Collected items</h2>
            </div>
            <span className="count-badge"><strong>{items.length}</strong> items</span>
          </div>

          <div className="item-list">
            {items.length === 0 ? (
              <div className="empty-state">
                <div className="empty-bars">▥<br />▥</div>
                <p>No barcodes collected yet</p>
                <span>Capture or enter a barcode to begin</span>
              </div>
            ) : items.map((item, index) => (
              <article className="barcode-item" key={item.id}>
                <div className="item-number">{String(index + 1).padStart(2, '0')}</div>
                <div className="item-details">
                  <strong>{item.value}</strong>
                  <span>{item.format ?? 'format unknown'} · {item.entryMethod}</span>
                </div>
                <span className={`item-status ${item.status}`}>{item.status}</span>
                {!isLocked ? <button type="button" className="remove-button" onClick={() => removeItem(item.id)} aria-label={`Remove ${item.value}`}>×</button> : null}
              </article>
            ))}
          </div>

          <div className="submit-area">
            {submissionState === 'error' ? <p className="submission-error">Submission failed. Review the items and try again.</p> : null}
            <button type="button" className="primary-button submit-button" onClick={() => void submitOrder()} disabled={isLocked || items.length === 0 || submissionState === 'submitting'}>
              {submissionState === 'submitting' ? 'Creating Order…' : 'Create Order & Submit Barcodes'}
            </button>
          </div>
        </section>
      </div>
    </main>
  )
}

export default App
