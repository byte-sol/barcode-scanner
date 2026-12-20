type ScannerCue = 'success' | 'duplicate'

type WindowWithWebkitAudioContext = Window & {
  webkitAudioContext?: typeof AudioContext
}

let audioContext: AudioContext | null = null

const getAudioContext = (): AudioContext => {
  if (audioContext) return audioContext
  if (typeof window === 'undefined') throw new Error('Web Audio is unavailable outside the browser.')

  const AudioContextConstructor = window.AudioContext
    ?? (window as WindowWithWebkitAudioContext).webkitAudioContext
  if (!AudioContextConstructor) throw new Error('This browser does not support Web Audio.')

  audioContext = new AudioContextConstructor()
  return audioContext
}

export const resumeScannerAudio = async (): Promise<void> => {
  const context = getAudioContext()
  await context.resume()
}

export const playScannerBeep = async (cue: ScannerCue): Promise<void> => {
  const context = getAudioContext()
  await context.resume()

  const oscillator = context.createOscillator()
  const gain = context.createGain()
  const startTime = context.currentTime
  const duration = cue === 'success' ? 0.11 : 0.16

  oscillator.type = 'sine'
  oscillator.frequency.setValueAtTime(cue === 'success' ? 2200 : 320, startTime)
  gain.gain.setValueAtTime(0, startTime)
  gain.gain.linearRampToValueAtTime(0.16, startTime + 0.008)
  gain.gain.exponentialRampToValueAtTime(0.001, startTime + duration)

  oscillator.connect(gain)
  gain.connect(context.destination)
  oscillator.start(startTime)
  oscillator.stop(startTime + duration)
}
