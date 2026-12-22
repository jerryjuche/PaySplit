import type { NavigateFunction } from 'react-router-dom'

// True when the app router has at least one earlier page in this tab.
export function canGoBack(): boolean {
  const state = window.history.state as { idx?: number } | null
  return typeof state?.idx === 'number' && state.idx > 0
}

// Go to the earlier page when it exists. Otherwise open the fallback page.
export function goBackSafe(navigate: NavigateFunction, fallback: string) {
  if (canGoBack()) {
    navigate(-1)
    return
  }
  navigate(fallback, { replace: true })
}
