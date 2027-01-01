import { useEffect, useState } from 'react'

export function useMobile() {
  const [media] = useState(() => window.matchMedia?.('(max-width: 768px)'))
  const [mobile, setMobile] = useState(media?.matches ?? false)

  useEffect(() => {
    if (!media) return
    const update = () => setMobile(media.matches)
    media.addEventListener('change', update)
    return () => media.removeEventListener('change', update)
  }, [media])

  return mobile
}
