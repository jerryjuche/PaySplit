import { Link } from 'react-router-dom'

export function LandingPage() {
  return (
    <div className="landing-page">
      <header className="landing-nav">
        <Link to="/" className="landing-brand" aria-label="Paysplit home">
          <span className="landing-brand-mark" aria-hidden="true">
            <svg viewBox="0 0 24 24" width="20" height="20" fill="none">
              <rect x="2" y="2" width="20" height="20" rx="6" fill="#2f6fed" />
              <path d="M7 17 L17 7" stroke="#fff" strokeWidth="2.4" strokeLinecap="round" />
            </svg>
          </span>
          <span className="landing-brand-name">Paysplit</span>
        </Link>

        <nav className="landing-nav-links" aria-label="Primary">
          <a href="#home">Home</a>
          <a href="#company">Company</a>
          <a href="#blog">Blog</a>
          <a href="#pricing">Pricing</a>
          <button type="button" className="landing-nav-pages">
            Pages <span aria-hidden="true">▾</span>
          </button>
        </nav>

        <Link to="/register" className="landing-nav-cta">
          Get Started <span aria-hidden="true">→</span>
        </Link>
      </header>

      <main className="landing-hero">
        <h1 className="landing-title">
          Manage Your Finances
          <br />
          Easier Than Ever
        </h1>
        <p className="landing-subtitle">
          Lorem ipsum dolor sit amet, consectetur adipiscing elit. Suspendisse
          varius enim in eros elementum tristique. Duis cursus, mi quis viverra
          ornare
        </p>
        <div className="landing-hero-actions">
          <Link to="/register" className="landing-btn landing-btn-dark">
            Get Started <span aria-hidden="true">→</span>
          </Link>
          <Link to="/login" className="landing-btn landing-btn-light">
            Login <span aria-hidden="true">→</span>
          </Link>
          <Link to="/intro" className="landing-btn landing-btn-light">
            Watch intro <span aria-hidden="true">▶</span>
          </Link>
        </div>
      </main>

      <section className="landing-cards" aria-hidden="true">
        <div className="landing-card landing-card-blue">
          <div className="landing-card-brand">
            <span className="landing-card-mark" />
            Paysplit
          </div>
        </div>

        <div className="landing-card landing-card-white">
          <div className="landing-card-top">
            <div className="landing-card-brand dark">
              <span className="landing-card-mark dark" />
              Paysplit
            </div>
            <span className="landing-card-contactless" />
          </div>
          <div className="landing-card-number">
            <span className="landing-card-label">Card Number</span>
            <span className="landing-card-digits">4412 1111 1111 2845 6</span>
          </div>
        </div>

        <div className="landing-card landing-card-dark">
          <span className="landing-card-contactless light" />
        </div>
      </section>
    </div>
  )
}