import { useEffect, useRef, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { m } from 'motion/react'
import { api } from '../api'
import { useAuth } from '../auth'
import { AuthBlock, AuthFrame } from '../components/AuthFrame'
import { canGoBack } from '../nav'

export function VerifyEmailPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const { user, refreshUser, logout } = useAuth()
  const initialEmail = (location.state as { email?: string } | null)?.email ?? user?.email ?? ''
  const [email, setEmail] = useState(initialEmail)
  const [digits, setDigits] = useState<string[]>(['', '', '', '', '', ''])
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [resending, setResending] = useState(false)
  const [shake, setShake] = useState(0)
  const inputsRef = useRef<Array<HTMLInputElement | null>>([])

  useEffect(() => {
    if (!email && user?.email) setEmail(user.email)
  }, [email, user?.email])

  async function closeVerify() {
    // A signed-in account that is not verified cannot reach /login or any
    // other page, so sign out before we leave this screen.
    if (user) {
      await logout()
    }
    if (canGoBack()) {
      navigate(-1)
    } else {
      navigate('/login', { replace: true })
    }
  }

  function setDigit(index: number, raw: string) {
    const value = raw.replace(/\D/g, '')
    setError('')
    if (value.length > 1) {
      const next = [...digits]
      const chars = value.slice(0, 6 - index).split('')
      chars.forEach((char, offset) => {
        if (index + offset < 6) next[index + offset] = char
      })
      setDigits(next)
      const focusIndex = Math.min(index + chars.length, 5)
      inputsRef.current[focusIndex]?.focus()
      return
    }
    const next = [...digits]
    next[index] = value
    setDigits(next)
    if (value && index < 5) inputsRef.current[index + 1]?.focus()
  }

  function onKeyDown(index: number, event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'Backspace' && !digits[index] && index > 0) {
      inputsRef.current[index - 1]?.focus()
    }
    if (event.key === 'ArrowLeft' && index > 0) inputsRef.current[index - 1]?.focus()
    if (event.key === 'ArrowRight' && index < 5) inputsRef.current[index + 1]?.focus()
  }

  function onPaste(event: React.ClipboardEvent<HTMLInputElement>) {
    const pasted = event.clipboardData.getData('text').replace(/\D/g, '').slice(0, 6)
    if (!pasted) return
    event.preventDefault()
    const next = ['', '', '', '', '', '']
    pasted.split('').forEach((char, i) => {
      next[i] = char
    })
    setDigits(next)
    inputsRef.current[Math.min(pasted.length, 5)]?.focus()
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    const address = email.trim().toLowerCase()
    const code = digits.join('')
    if (!address) {
      setError('Enter the email address we sent the code to.')
      return
    }
    if (code.length !== 6) {
      setError('Enter the 6-digit code.')
      setShake((n) => n + 1)
      return
    }
    setBusy(true)
    try {
      await api.verifyEmail(address, code)
      const refreshed = await refreshUser()
      if (refreshed) {
        navigate('/welcome', { replace: true })
      } else {
        navigate('/login', {
          replace: true,
          state: { notice: 'Email verified. Sign in to continue.' },
        })
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not verify that code.')
      setShake((n) => n + 1)
    } finally {
      setBusy(false)
    }
  }

  async function resend() {
    const address = email.trim().toLowerCase()
    setError('')
    setNotice('')
    if (!address) {
      setError('Enter the email address we sent the code to.')
      return
    }
    setResending(true)
    try {
      await api.resendVerification(address)
      setNotice(`A fresh code was sent to ${address}. Check your inbox and spam folder.`)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not resend the code.')
    } finally {
      setResending(false)
    }
  }

  return (
    <AuthFrame backTo="/login" onClose={() => void closeVerify()}>
      <AuthBlock className="p-heading">
        <h1 className="p-title">Check Your Email</h1>
        <p className="p-sub">
          We have sent 6 digits code to{' '}
          <span className="p-sub-strong">{email.trim().toLowerCase() || 'your email'}</span>
        </p>
      </AuthBlock>

      {notice ? (
        <AuthBlock>
          <div className="p-notice">{notice}</div>
        </AuthBlock>
      ) : null}
      {error ? (
        <AuthBlock>
          <div className="p-error" role="alert">
            {error}
          </div>
        </AuthBlock>
      ) : null}

      <form onSubmit={submit}>
        {!initialEmail ? (
          <AuthBlock className="p-field">
            <label className="p-label" htmlFor="verify-email">
              Email
            </label>
            <input
              id="verify-email"
              className="p-input"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="email"
              placeholder="Enter your email"
              required
            />
          </AuthBlock>
        ) : null}

        <m.div
          key={shake}
          className="p-code-row"
          animate={shake > 0 ? { x: [0, -8, 8, -5, 5, 0] } : { x: 0 }}
          transition={{ duration: 0.34 }}
        >
          {digits.map((digit, index) => (
            <m.input
              key={index}
              ref={(element) => {
                inputsRef.current[index] = element
              }}
              className={`p-code-box ${digit ? 'filled' : ''}`}
              inputMode="numeric"
              autoComplete={index === 0 ? 'one-time-code' : 'off'}
              maxLength={1}
              aria-label={`Digit ${index + 1}`}
              value={digit}
              onChange={(e) => setDigit(index, e.target.value)}
              onKeyDown={(e) => onKeyDown(index, e)}
              onPaste={onPaste}
              whileFocus={{ scale: 1.04 }}
              animate={{ scale: digit ? 1 : 0.97 }}
              transition={{ type: 'spring', stiffness: 420, damping: 26 }}
            />
          ))}
        </m.div>

        <AuthBlock className="p-resend">
          Didn&apos;t get a code?{' '}
          <button type="button" className="p-resend-link" onClick={resend} disabled={resending}>
            {resending ? 'Sending…' : 'Click to resend.'}
          </button>
        </AuthBlock>

        <m.button
          type="submit"
          className="p-btn p-verify-btn"
          whileTap={{ scale: 0.98 }}
          disabled={busy}
        >
          {busy ? 'Verifying…' : 'Verify Email'}
        </m.button>
      </form>
    </AuthFrame>
  )
}
