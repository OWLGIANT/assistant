import { useState } from 'react'
import type { KnowledgeDocument } from '@/types/knowledge'

const labels = { queued: '等待索引', processing: '索引中', ready: '已就绪', failed: '索引失败' }

function shortDate(value?: string): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

interface Props {
  document: KnowledgeDocument
  selected: boolean
  canManage: boolean
  action?: 'reindex' | 'reload'
  error?: string
  onOpen: (id: number) => void
  onRetry: (id: number) => Promise<void>
  onReload: (id: number) => Promise<void>
}

export function KnowledgeDocumentRow({ document, selected, canManage, action, error, onOpen, onRetry, onReload }: Props) {
  const [confirmReload, setConfirmReload] = useState(false)
  const busy = !!action || document.status === 'processing'
  return (
    <div className="kb-document-row" role="group" aria-label={document.title || document.path}>
      <button className={`kb-doc-item${selected ? ' kb-doc-active' : ''}`} onClick={() => onOpen(document.id)}>
        <span className="kb-doc-main">
          <span className="kb-doc-title">{document.title}</span>
          <span className="kb-doc-path">{document.path}</span>
        </span>
        <span className="kb-doc-meta">
          <span className={`kb-status kb-status-${document.status}`}>{labels[document.status]}</span>
          <span>{document.chunk_count} 片段</span>
          {document.updated_at && <span className="kb-doc-time">{shortDate(document.updated_at)}</span>}
        </span>
      </button>
      {canManage && <div className="kb-document-actions">
        <button className="kb-text-button" disabled={busy} title="使用当前保存的校对稿，重新切分并生成索引"
          onClick={() => void onRetry(document.id)}>{action === 'reindex' ? '提交中…' : '重新索引'}</button>
        {document.has_source && <button className="kb-text-button" disabled={busy}
          title="重新解析这个文件的原始内容，并重建索引"
          onClick={() => setConfirmReload(true)}>{action === 'reload' ? '重载中…' : '从源文件重载'}</button>}
        {!document.has_source && <span className="kb-hit-index" title="该文档上传时未保留源文件，只能按当前内容重建索引">无源文件</span>}
      </div>}
      {confirmReload && canManage && <div className="kb-document-confirm">
        <span>将覆盖此文件已保存的校对稿，并按已保存参数重新索引。确认重载？</span>
        <button className="kb-button kb-button-danger" disabled={busy}
          onClick={() => void onReload(document.id).then(() => setConfirmReload(false))}>确认重载此文件</button>
        <button className="kb-button" disabled={!!action} onClick={() => setConfirmReload(false)}>取消</button>
      </div>}
      {(error || (document.status === 'failed' && document.error_message)) &&
        <p className="kb-document-error" role="alert">{error || document.error_message}</p>}
    </div>
  )
}
