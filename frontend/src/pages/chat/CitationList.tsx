/** 助手回答下方的知识库来源；按文档归组，点击跳转管理台并定位文档。 */
import { useNavigate } from 'react-router-dom'
import type { ChatCitation } from '@/types/chat'

const CONTEXT_MODE_LABEL: Record<NonNullable<ChatCitation['context_mode']>, string> = {
  document: '整篇文档',
  section: '命中章节',
  window: '命中片段及相邻内容',
  chunk: '命中片段',
}

type CitationGroup = {
  documentId?: number
  title: string
  /** 该文档送给模型的范围；多个单元不同时取扩展范围最大的一个 */
  mode?: ChatCitation['context_mode']
  citations: ChatCitation[]
}

/** 按文档首次出现的顺序归组，编号与送给模型的资料编号一致。 */
function groupByDocument(citations: ChatCitation[]): CitationGroup[] {
  const groups: CitationGroup[] = []
  const indexByKey = new Map<string, number>()
  for (const citation of citations) {
    const key = citation.document_id ? String(citation.document_id) : `${citation.document_path}|${citation.document_title}`
    let index = indexByKey.get(key)
    if (index === undefined) {
      index = groups.length
      indexByKey.set(key, index)
      groups.push({
        documentId: citation.document_id,
        title: citation.document_title || citation.document_path || '知识文档',
        citations: [],
      })
    }
    const group = groups[index]
    group.citations.push(citation)
    const rank = { chunk: 0, window: 1, section: 2, document: 3 }
    if (citation.context_mode && (!group.mode || rank[citation.context_mode] > rank[group.mode])) {
      group.mode = citation.context_mode
    }
  }
  return groups
}

function scopeText(citation: ChatCitation): string {
  const parts: string[] = []
  if (citation.game_version) parts.push(`版本 ${citation.game_version}`)
  if (citation.game_platform) parts.push(citation.game_platform)
  if (citation.published_at) parts.push(`更新 ${citation.published_at}`)
  if (citation.medical_source) parts.push(`来源 ${citation.medical_source}`)
  if (citation.medical_reviewer) parts.push(`审核 ${citation.medical_reviewer}`)
  if (citation.medical_reviewed_at) parts.push(`审核日期 ${citation.medical_reviewed_at}`)
  return parts.join(' · ')
}

export function CitationList({ citations }: { citations?: ChatCitation[] }) {
  const navigate = useNavigate()
  if (!citations?.length) return null

  const openDocument = (citation: ChatCitation) => {
    const query = new URLSearchParams()
    if (citation.document_id) {
      query.set('document', String(citation.document_id))
    }
    navigate(`/knowledge?${query.toString()}`)
  }

  return (
    <details className="as-citations">
      <summary>参考资料 · {groupByDocument(citations).length} 篇文档</summary>
      <div className="as-citation-list">
        {groupByDocument(citations).map((group, index) => {
          const first = group.citations[0]
          const scope = scopeText(first)
          const scores = group.citations
            .map((citation) => citation.score)
            .filter((score): score is number => typeof score === 'number')
          const bestScore = scores.length ? Math.max(...scores) : undefined
          return (
            <button
              type="button"
              className="as-citation as-citation-group"
              key={`${group.documentId ?? group.title}-${index}`}
              onClick={() => openDocument(first)}
            >
              <span className="as-citation-index">[{index + 1}]</span>
              <span className="as-citation-title">
                {first.knowledge_base_name ? `【${first.knowledge_base_name}】` : ''}
                {group.title}
                {group.mode && <span className="as-citation-scope">已提供{CONTEXT_MODE_LABEL[group.mode]}</span>}
                <span className="as-citation-sections">
                  命中位置：{group.citations.map((citation) => citation.section || group.title).join('；')}
                </span>
                {scope && <span className="as-citation-sections">{scope}</span>}
              </span>
              {typeof bestScore === 'number' && (
                <span className="as-citation-score">相似度 {(bestScore * 100).toFixed(1)}%</span>
              )}
            </button>
          )
        })}
      </div>
    </details>
  )
}
