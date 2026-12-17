import { Link, useLocation } from 'react-router-dom'

function TabIcon({ name, active }: { name: 'home' | 'history' | 'wallet' | 'rules'; active?: boolean }) {
  const color = active ? '#34a7f5' : '#6b7280'
  if (name === 'home') {
    return (
      <svg width="20" height="20" viewBox="0 0 24 24" fill={active ? color : 'none'} stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <path d="M3 10.5 12 3l9 7.5" />
        <path d="M5 9.5V21h14V9.5" />
      </svg>
    )
  }
  if (name === 'history') {
    return (
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <circle cx="12" cy="12" r="8" />
        <path d="M12 7v5l3 2" />
      </svg>
    )
  }
  if (name === 'wallet') {
    return (
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <rect x="3" y="6" width="18" height="13" rx="2.5" />
        <path d="M3 10h18" />
        <circle cx="16.5" cy="14.5" r="1" fill={color} stroke="none" />
      </svg>
    )
  }
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      <path d="M4 7h6v4H4zM14 13h6v4h-6z" />
      <path d="M10 9h2a2 2 0 0 1 2 2v2M14 15h-2a2 2 0 0 1-2-2v-2" />
    </svg>
  )
}

const tabs = [
  { to: '/dashboard', label: 'Home', icon: 'home' as const },
  { to: '/activity', label: 'History', icon: 'history' as const },
  { to: '/wallets', label: 'Wallet', icon: 'wallet' as const },
  { to: '/rules', label: 'Split Rules', icon: 'rules' as const },
]

export function MobileTabBar() {
  const { pathname } = useLocation()
  return (
    <nav className="home-bottom-nav" aria-label="Main navigation">
      <div className="home-nav-pill">
        {tabs.map((tab) => {
          const active = pathname === tab.to
          return (
            <Link key={tab.to} to={tab.to} className={`home-nav-item ${active ? 'active' : ''}`}>
              <TabIcon name={tab.icon} active={active} />
              <span>{tab.label}</span>
            </Link>
          )
        })}
      </div>
      <Link to="/salary-partitions" className="home-fab" aria-label="Configure salary partitions">
        +
      </Link>
    </nav>
  )
}
