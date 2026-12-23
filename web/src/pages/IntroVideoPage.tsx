import { Link } from 'react-router-dom'

const steps = [
  {
    title: 'Check your salary',
    text: 'See your salary account and the money that arrived.',
  },
  {
    title: 'Set your split rules',
    text: 'Choose where each part of your salary goes.',
  },
  {
    title: 'Follow every payout',
    text: 'Open the activity log to see each transfer.',
  },
]

export function IntroVideoPage() {
  return (
    <div className="intro-page">
      <header className="intro-nav">
        <Link to="/" className="intro-brand" aria-label="Paysplit home">
          <span className="intro-brand-mark" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="22" height="22" fill="none">
              <rect x="2" y="2" width="20" height="20" rx="6" fill="#2f6fed" />
              <path d="M7 17 L17 7" stroke="#fff" strokeWidth="2.4" strokeLinecap="round" />
            </svg>
          </span>
          <span className="intro-brand-name">Paysplit</span>
        </Link>

        <div className="intro-nav-actions">
          <Link to="/landing" className="intro-nav-link">
            Home
          </Link>
          <Link to="/register" className="intro-nav-cta">
            Get started <span aria-hidden="true">→</span>
          </Link>
        </div>
      </header>

      <main className="intro-main">
        <p className="intro-eyebrow">Product intro</p>
        <h1 className="intro-title">Your salary, split by your rules</h1>
        <p className="intro-subtitle">
          Watch the 24 second video to see how Paysplit works.
        </p>

        <div className="intro-player">
          <video
            className="intro-video"
            src="/intro.mp4"
            poster="/intro-poster.jpg"
            controls
            playsInline
            preload="metadata"
            aria-label="Paysplit product intro video"
          >
            Your browser does not support the video tag.
          </video>
        </div>

        <ul className="intro-steps">
          {steps.map((step) => (
            <li key={step.title} className="intro-step">
              <strong>{step.title}</strong>
              <span>{step.text}</span>
            </li>
          ))}
        </ul>

        <div className="intro-actions">
          <Link to="/register" className="intro-btn intro-btn-primary">
            Create an account <span aria-hidden="true">→</span>
          </Link>
          <Link to="/login" className="intro-btn intro-btn-ghost">
            Sign in
          </Link>
        </div>
      </main>
    </div>
  )
}
