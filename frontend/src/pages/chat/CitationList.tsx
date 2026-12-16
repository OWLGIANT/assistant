/** 助手回答下方的知识库来源；点击跳转管理台并定位文档。 */
import { useNavigate } from 'react-router-dom'
import type { ChatCitation } from '@/types/chat'

export function CitationList({ citations }: { citations?: ChatCitation[] }) {
  const navigate = useNavigate()
  if (!citations?.length) return null

  return (
    <details className="as-citations">
      <summary>参考资料 · {citations.length}</summary>
      <div className="as-citation-list">
        {citations.map((citation, index) => (
          <button
            type="button"
            className="as-citation"
            key={`${citation.document_id}-${citation.chunk_index}-${index}`}
            onClick={() => {
              const query = new URLSearchParams()
              if (citation.document_id) {
                query.set('document', String(citation.document_id))
              }
              navigate(`/knowledge?${query.toString()}`)
            }}
          >
            <span className="as-citation-index">[{index + 1}]</span>
            <span>
              {citation.document_title || citation.document_path || '知识文档'}
              {citation.section ? ` · ${citation.section}` : ''}
            </span>
          </button>
        ))}
      </div>
    </details>
  )
}
