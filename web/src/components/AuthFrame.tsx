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
        <div className="phone-status" aria-hidden="true">
          <span className="phone-time">9:41</span>
          <span className="phone-status-icons">
            <svg width="18" height="12" viewBox="0 0 18 12" fill="currentColor">
              <rect x="0" y="8" width="3" height="4" rx="1" />
              <rect x="5" y="6" width="3" height="6" rx="1" />
              <rect x="10" y="3" width="3" height="9" rx="1" />
              <rect x="15" y="0" width="3" height="12" rx="1" />
            </svg>
            <svg width="16" height="12" viewBox="0 0 16 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
              <path d="M1.5 4.5a9.5 9.5 0 0 1 13 0" />
              <path d="M4 7.2a6 6 0 0 1 8 0" />
              <path d="M6.4 9.6a2.6 2.6 0 0 1 3.2 0" />
              <circle cx="8" cy="11" r="0.6" fill="currentColor" stroke="none" />
            </svg>
            <svg width="26" height="12" viewBox="0 0 26 12" fill="none">
              <rect x="1" y="1" width="21" height="10" rx="3" stroke="currentColor" strokeWidth="1.4" />
              <rect x="3" y="3" width="13" height="6" rx="1.5" fill="#34c759" />
              <rect x="23.5" y="4" width="2" height="4" rx="1" fill="currentColor" />
            </svg>
          </span>
        </div>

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
