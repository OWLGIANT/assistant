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
            <span className="as-citation-title">
              {citation.knowledge_base_name
                ? `【${citation.knowledge_base_name}】`
                : ''}
              {citation.document_title || citation.document_path || '知识文档'}
              {citation.section ? ` · ${citation.section}` : ''}
              {citation.game_version ? ` · 版本 ${citation.game_version}` : ''}
              {citation.game_platform ? ` · ${citation.game_platform}` : ''}
              {citation.published_at ? ` · 更新 ${citation.published_at}` : ''}
              {citation.medical_source ? ` · 来源 ${citation.medical_source}` : ''}
              {citation.medical_reviewer ? ` · 审核 ${citation.medical_reviewer}` : ''}
              {citation.medical_reviewed_at ? ` · 审核日期 ${citation.medical_reviewed_at}` : ''}
            </span>
            {typeof citation.score === 'number' && (
              <span className="as-citation-score">
                相似度 {(citation.score * 100).toFixed(1)}%
              </span>
            )}
          </button>
        ))}
      </div>
    </details>
  )
}
