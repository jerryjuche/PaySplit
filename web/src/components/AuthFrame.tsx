import type { ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { m } from 'motion/react'
import { canGoBack } from '../nav'
import { fadeUp, stagger } from '../motion'

type BackTarget = string | (() => void)

export function AuthFrame({
  children,
  backTo,
  topRight,
  className = '',
  onClose,
}: {
  children: ReactNode
  backTo?: BackTarget
  topRight?: ReactNode
  className?: string
  onClose?: () => void
}) {
  const navigate = useNavigate()

  function goBack() {
    if (!backTo) return
    if (typeof backTo === 'string') navigate(backTo)
    else backTo()
  }

  function handleClose() {
    if (onClose) return onClose()
    if (canGoBack()) {
      navigate(-1)
      return
    }
    if (backTo) return goBack()
    navigate('/')
  }

  return (
    <div className="auth-stage">
      <m.div
        className={`auth-card ${className}`}
        variants={stagger}
        initial="hidden"
        animate="show"
      >
        <button type="button" className="auth-close" aria-label="Close" onClick={handleClose}>
          <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round">
            <path d="M18 6 6 18M6 6l12 12" />
          </svg>
        </button>
        {topRight ? <div className="auth-top-link">{topRight}</div> : null}
        <div className="auth-body">{children}</div>
      </m.div>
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
