import type { ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { m } from 'motion/react'
import { fadeUp, stagger } from '../motion'

type BackTarget = string | (() => void)

export function AuthFrame({
  children,
  backTo,
  topRight,
  className = '',
}: {
  children: ReactNode
  backTo?: BackTarget
  topRight?: ReactNode
  className?: string
}) {
  const navigate = useNavigate()

  function goBack() {
    if (!backTo) return
    if (typeof backTo === 'string') navigate(backTo)
    else backTo()
  }

  return (
    <div className="phone-stage">
      <div className={`phone-frame ${className}`}>
        {backTo || topRight ? (
          <div className="phone-nav">
            {backTo ? (
              <button type="button" className="circle-back" aria-label="Go back" onClick={goBack}>
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M19 12H5" />
                  <path d="m12 19-7-7 7-7" />
                </svg>
              </button>
            ) : (
              <span className="circle-back-spacer" />
            )}
            {topRight ? <div className="phone-top-link">{topRight}</div> : null}
          </div>
        ) : null}

        <m.div className="phone-body" variants={stagger} initial="hidden" animate="show">
          {children}
        </m.div>
      </div>
    </div>
  )
}

export function AuthBlock({ children, className = '' }: { children: ReactNode; className?: string }) {
  return (
    <m.div className={className} variants={fadeUp}>
      {children}
    </m.div>
  )
}
