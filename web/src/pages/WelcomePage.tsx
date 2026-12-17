import { useNavigate } from 'react-router-dom'
import { m } from 'motion/react'
import { useAuth } from '../auth'
import { AuthFrame } from '../components/AuthFrame'
import { badgeSpring, fadeUp, stagger } from '../motion'

export function WelcomePage() {
  const { user } = useAuth()
  const navigate = useNavigate()
  const firstName = user?.first_name?.trim() || user?.full_name?.split(' ')[0] || 'there'

  return (
    <AuthFrame className="welcome-frame">
      <div className="welcome-burst" aria-hidden="true" />
      <m.div className="welcome-content" variants={stagger} initial="hidden" animate="show">
        <m.div className="welcome-badge" variants={badgeSpring}>
          <span className="welcome-check">
            <svg width="44" height="44" viewBox="0 0 24 24" fill="none" stroke="#fff" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round">
              <path d="M20 6 9 17l-5-5" />
            </svg>
          </span>
        </m.div>

        <m.div className="welcome-copy" variants={fadeUp}>
          <h1 className="welcome-title">Welcome to PaySplit, {firstName}</h1>
          <p className="welcome-sub">
            Your account and security credentials are confirmed. Let&apos;s personalise your
            profile and set up your salary partitions in under 3 minutes.
          </p>
        </m.div>

        <div className="welcome-steps">
          <m.div className="welcome-step active" variants={fadeUp}>
            <span className="welcome-pill">
              <span className="welcome-star">★</span> Step 1
            </span>
            <h2>Profile &amp; Identity Verification</h2>
            <p>Biometric liveness</p>
          </m.div>
          <div className="welcome-connector" aria-hidden="true" />
          <m.div className="welcome-step" variants={fadeUp}>
            <span className="welcome-pill muted">
              <span className="welcome-star">★</span> Step 2
            </span>
            <h2>Setup Checklist</h2>
            <p>Income, vaults &amp; rules</p>
          </m.div>
        </div>

        <m.div className="welcome-actions" variants={fadeUp}>
          <m.button
            type="button"
            className="p-btn p-btn-ghost"
            whileTap={{ scale: 0.98 }}
            onClick={() => navigate('/dashboard')}
          >
            Go to Dashboard
          </m.button>
          <m.button type="button" className="p-btn" whileTap={{ scale: 0.98 }} onClick={() => navigate('/kyc')}>
            Continue to KYC
          </m.button>
        </m.div>
      </m.div>
    </AuthFrame>
  )
}
