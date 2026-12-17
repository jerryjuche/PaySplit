type Props = {
  progress: 50 | 100
  onClose: () => void
  onContinue: () => void
}

export function CompleteSetupModal({ progress, onClose, onContinue }: Props) {
  const done = progress === 100
  return (
    <div className="c-setup-overlay">
      <div className="c-setup-card">
        <button type="button" className="c-setup-close" aria-label="Close" onClick={onClose}>
          ×
        </button>
        <div className="c-setup-progress">
          <svg viewBox="0 0 120 120" className="c-setup-ring">
            <circle cx="60" cy="60" r="52" className="track" />
            <circle cx="60" cy="60" r="52" className="fill" style={{ strokeDasharray: `${progress * 3.267} 327` }} />
          </svg>
          <div className="c-setup-percent">{progress}%</div>
        </div>
        <h2>Complete Account Setup</h2>
        <p>Verify your account to upgrade to a Tier 2.</p>
        <p>Unlock splitting and get a dedicated account number</p>

        <div className="c-setup-steps">
          <div className="c-setup-step">
            <div className="c-setup-badges">
              <span className="c-setup-step-badge">Step 1</span>
              <span className="c-setup-done-badge">Done</span>
            </div>
            <strong>Sign up Account</strong>
            <span>Create your Paysplit account</span>
          </div>
          <div className="c-setup-connector" />
          <div className="c-setup-step">
            <div className="c-setup-badges">
              <span className="c-setup-step-badge">Step 2</span>
              <span className="c-setup-done-badge">Done</span>
            </div>
            <strong>Profile & Identity Verification</strong>
            <span>Verify using a government-issued ID</span>
          </div>
          <div className="c-setup-connector" />
          <div className="c-setup-step">
            <div className="c-setup-badges">
              <span className="c-setup-step-badge grey">Step 3</span>
              {done ? <span className="c-setup-done-badge">Done</span> : null}
            </div>
            <strong>Setup Checklist</strong>
            <span>Add salary source and set your first rule.</span>
          </div>
        </div>

        <button type="button" className="c-setup-cta" onClick={onContinue}>
          {done ? 'Go To Dashboard' : 'Continue to Setup Checklist'}
        </button>
      </div>
    </div>
  )
}