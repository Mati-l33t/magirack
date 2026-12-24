import { useEffect, useState } from 'react'
import { copyText } from './copyText'

const CONFIRMATION_SECONDS = 2

/** Copies a text, and tells for a moment that it did. */
export function useCopy(text: string) {
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), CONFIRMATION_SECONDS * 1000)
    return () => clearTimeout(timer)
  }, [copied])

  const copy = async () => {
    await copyText(text)
    setCopied(true)
  }
  return { copied, copy }
}
