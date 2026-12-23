/** 后端版本徽标:展示在页面 header 标题后,显示后端版本 + git 提交信息。 */
import { useEffect, useState } from 'react'
import { getBackendVersion, type BackendVersion } from '@/services/version'

export function VersionBadge() {
  const [info, setInfo] = useState<BackendVersion | null>(null)

  useEffect(() => {
    let cancelled = false
    getBackendVersion()
      .then((v) => {
        if (!cancelled) setInfo(v)
      })
      .catch(() => undefined)
    return () => {
      cancelled = true
    }
  }, [])

  if (!info) return null

  const commit = info.git_commit ? info.git_commit.slice(0, 7) : ''

  return (
    <span
      className="as-version-pill"
      title={`后端版本 ${info.version} · 提交 ${info.git_commit || '未知'}${info.build_time ? ` · 构建 ${info.build_time}` : ''}`}
    >
      v{info.version}
      {commit && <span className="as-version-pill-commit">{commit}</span>}
    </span>
  )
}
