import { useEffect, useRef, useState } from 'react'

// A router small enough to read. The browser's own history is the stack and the
// path is the screen, so the phone's back button walks back through the app
// instead of closing it. The route object travels beside the URL in a map keyed
// by the history entry, which is what lets going back put a screen back exactly
// as it was, items and all. A reload has no map: then fromPath rebuilds what it
// can from the URL alone.
//
// There is no library here on purpose. The app has no router, no state library
// and no component kit, and this is the whole of what it needs from one.

export interface Router<R> {
  route: R
  navigate: (next: R, mode?: 'push' | 'replace') => void
  // leave is the way back: it asks the screen's guard first, if one is set.
  leave: (target: R) => void
  setLeaveGuard: (guard: ((target: R) => boolean) | null) => void
  // pending is the screen a held-back back is waiting to reach.
  pending: R | null
  confirmLeave: () => void
  cancelLeave: () => void
}

export function useRouter<R>({
  pathOf,
  fromPath,
  fallback,
}: {
  pathOf: (route: R) => string
  fromPath: (path: string) => R | null
  fallback: R
}): Router<R> {
  const [route, setRoute] = useState<R>(() => fromPath(window.location.pathname) ?? fallback)
  const [pending, setPending] = useState<R | null>(null)

  const entries = useRef(new Map<string, R>())
  const key = useRef('')
  const depth = useRef(0)
  const guard = useRef<((target: R) => boolean) | null>(null)
  const skipGuard = useRef(false)
  const here = useRef(route)

  // The entry on screen, for the popstate handler, which runs outside render.
  useEffect(() => {
    here.current = route
  }, [route])

  // Adopt the entry the tab opened on, so the first push has something behind it.
  useEffect(() => {
    if (key.current !== '') return
    key.current = newKey()
    entries.current.set(key.current, here.current)
    window.history.replaceState({ key: key.current, depth: depth.current }, '', pathOf(here.current))
  }, [pathOf])

  function go(next: R, mode: 'push' | 'replace' = 'push') {
    const path = pathOf(next)
    // The same screen with different data is not a new entry: it would put a
    // second copy of it in the back stack.
    const sameEntry = mode === 'replace' || path === window.location.pathname
    const nextKey = sameEntry ? key.current || newKey() : newKey()
    const nextDepth = sameEntry ? depth.current : depth.current + 1
    if (sameEntry) {
      window.history.replaceState({ key: nextKey, depth: nextDepth }, '', path)
    } else {
      window.history.pushState({ key: nextKey, depth: nextDepth }, '', path)
    }
    key.current = nextKey
    depth.current = nextDepth
    entries.current.set(nextKey, next)
    setRoute(next)
    setPending(null)
  }

  // back pops the stack when there is an entry of ours to pop, and otherwise
  // replaces this one with the screen the caller would have gone back to, so a
  // deep link's back button does not leave the app.
  function back(target: R) {
    if (depth.current > 0) {
      skipGuard.current = true
      window.history.back()
      return
    }
    go(target, 'replace')
  }

  useEffect(() => {
    function onPop(event: PopStateEvent) {
      const state = event.state as { key?: string; depth?: number } | null
      const savedKey = state?.key
      const saved = savedKey ? entries.current.get(savedKey) : undefined
      const next = saved ?? fromPath(window.location.pathname) ?? fallback

      if (skipGuard.current) {
        skipGuard.current = false
      } else if (guard.current?.(next)) {
        // The screen that asked to be guarded stays where it is until its
        // question is answered: put its entry back on top and hold the target.
        window.history.pushState({ key: key.current, depth: depth.current }, '', pathOf(here.current))
        setPending(next)
        return
      }

      if (savedKey) key.current = savedKey
      if (typeof state?.depth === 'number') depth.current = state.depth
      setRoute(next)
      setPending(null)
    }
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [fallback, fromPath, pathOf])

  return {
    route,
    navigate: go,
    leave: (target) => {
      if (guard.current?.(target)) {
        setPending(target)
        return
      }
      back(target)
    },
    setLeaveGuard: (nextGuard) => {
      guard.current = nextGuard
    },
    pending,
    cancelLeave: () => setPending(null),
    confirmLeave: () => {
      const target = pending
      setPending(null)
      if (!target) return
      back(target)
    },
  }
}

function newKey(): string {
  return Math.random().toString(36).slice(2) + Date.now().toString(36)
}
