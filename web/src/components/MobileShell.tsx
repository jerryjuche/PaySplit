import type { ReactNode } from 'react'
import { useNavigate } from 'react-router-dom'
import { goBackSafe } from '../nav'
import { BackIcon } from './ProfileIcons'
import { MobileTabBar } from './MobileTabBar'

export function MobileShell({
  title,
  backTo = '/dashboard',
  onBack,
  right,
  children,
  overlay,
  className = '',
  tabbar = false,
}: {
  title?: string
  backTo?: string
  onBack?: () => void
  right?: ReactNode
  children: ReactNode
  overlay?: ReactNode
  className?: string
  tabbar?: boolean
}) {
  const navigate = useNavigate()

  function goBack() {
    if (onBack) onBack()
    else goBackSafe(navigate, backTo)
  }

  return (
    <div className="m-stage">
      <div className={`m-frame ${tabbar ? 'has-tabbar' : ''} ${className}`}>
        <div className={`m-top ${title ? '' : 'no-title'}`}>
          <button type="button" className="circle-back" aria-label="Go back" onClick={goBack}>
            <BackIcon />
          </button>
          {title ? <h1 className="m-top-title">{title}</h1> : <span className="m-top-grow" />}
          {right ? <div className="m-top-right">{right}</div> : <span className="circle-back-spacer" />}
        </div>
        <div className="m-body">{children}</div>
        {tabbar ? <MobileTabBar /> : null}
        {overlay}
      </div>
    </div>
  )
}
