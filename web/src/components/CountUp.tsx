import { useEffect, useRef, useState } from 'react'
import { koboToNaira } from '../ui'

function reducedMotion() {
  return typeof window !== 'undefined' && Boolean(window.matchMedia?.('(prefers-reduced-motion: reduce)').matches)
}

/** Smoothly counts from the previous value to the new value. */
export function useCountUp(target: number, duration = 900) {
  const [value, setValue] = useState(() => (reducedMotion() ? target : 0))
  const currentRef = useRef(reducedMotion() ? target : 0)

  useEffect(() => {
    if (reducedMotion()) {
      currentRef.current = target
      setValue(target)
      return
    }
    const from = currentRef.current
    if (from === target) return
    const start = performance.now()
    let frame = 0
    const tick = (now: number) => {
      const t = Math.min(1, (now - start) / duration)
      const eased = 1 - Math.pow(1 - t, 3)
      const next = from + (target - from) * eased
      currentRef.current = next
      setValue(next)
      if (t < 1) frame = requestAnimationFrame(tick)
      else currentRef.current = target
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [target, duration])

  return value
}

/** Money value that counts up in naira. Pass kobo. */
export function CountUp({
  value,
  duration,
  className,
}: {
  value: number
  duration?: number
  className?: string
}) {
  const animated = useCountUp(value, duration)
  return (
    <span className={className} style={{ fontVariantNumeric: 'tabular-nums' }}>
      {koboToNaira(Math.round(animated))}
    </span>
  )
}
