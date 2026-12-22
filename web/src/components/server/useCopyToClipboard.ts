import { useEffect, useRef, useState } from 'react'

export function useCopyToClipboard(resetDelayMs: number) {
  const [copyState, setCopyState] = useState<'idle' | 'copied' | 'failed'>(
    'idle',
  )
  const resetTimer = useRef<number | undefined>(undefined)

  useEffect(() => () => window.clearTimeout(resetTimer.current), [])

  async function copy(text: string) {
    window.clearTimeout(resetTimer.current)
    try {
      await navigator.clipboard.writeText(text)
      setCopyState('copied')
    } catch {
      setCopyState('failed')
    }
    resetTimer.current = window.setTimeout(
      () => setCopyState('idle'),
      resetDelayMs,
    )
  }

  return { copyState, copy }
}
