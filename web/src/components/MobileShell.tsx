import type { ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { BackIcon } from './ProfileIcons'

export function MobileShell({
  title,
  backTo = '/dashboard',
  onBack,
  right,
  children,
  overlay,
  className = '',
}: {
  title?: string
  backTo?: string
  onBack?: () => void
  right?: ReactNode
  children: ReactNode
  overlay?: ReactNode
  className?: string
}) {
  const navigate = useNavigate()

  function goBack() {
    if (onBack) onBack()
    else navigate(backTo)
  }

  return (
    <div className="m-stage">
      <div className={`m-frame ${className}`}>
        <div className={`m-top ${title ? '' : 'no-title'}`}>
          <button type="button" className="circle-back" aria-label="Go back" onClick={goBack}>
            <BackIcon />
          </button>
          {title ? <h1 className="m-top-title">{title}</h1> : <span className="m-top-grow" />}
          {right ? <div className="m-top-right">{right}</div> : <span className="circle-back-spacer" />}
        </div>
        <div className="m-body">{children}</div>
        {overlay}
      </div>
    </div>
  )
}
