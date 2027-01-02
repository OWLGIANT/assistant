import { KnowledgeDocumentRow } from './KnowledgeDocumentRow'
/** 知识库管理台：上传资料、校对清洗稿、跟踪索引、管理片段和测试召回。 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'

import { ApiError } from '@/services/http'
import { useAuthStore } from '@/store/authStore'
import {
  createKnowledgeBase,
  deleteKnowledgeBase,
  deleteKnowledgeDocument,
  getIngestDefaults,
  getKnowledgeDocument,
  getRAGSettings,
  getKnowledgeRuntimeInfo,
  listKnowledgeAuditLogs,
  listKnowledgeBases,
  listKnowledgeDocuments,
  previewDocumentIngest,
  reloadKnowledgeSource,
  retryKnowledgeDocument,
  saveIngestDefaults,
  saveRAGSettings,
  testKnowledgeRetrieval,
  updateKnowledgeBase,
  updateKnowledgeDocument,
  updateKnowledgeDocumentMetadata,
  uploadKnowledgeDocuments,
} from '@/services/knowledge'
import { IngestParameterForm } from '@/pages/knowledge/IngestParameterForm'
import { MarkdownContent } from '@/components/MarkdownContent'
import type {
  KnowledgeBase,
  KnowledgeDocument,
  KnowledgeDocumentDetail,
  KnowledgeDocumentStatus,
  KnowledgeAuditLog,
  IngestParameters,
  IngestPreviewResult,
  KnowledgeSearchResult,
  KnowledgeSearchTrace,
  KnowledgeQueryPlan,
  KnowledgeTraceCandidate,
  KnowledgeRAGSettings,
  KnowledgeRuntimeInfo,
  KnowledgeDocumentMetadata,
} from '@/types/knowledge'
import { EvaluationSection } from './EvaluationSection'
import '@/styles/evaluation.css'

const STATUS_LABELS: Record<KnowledgeDocumentStatus, string> = {
  queued: '等待索引',
  processing: '索引中',
  ready: '已就绪',
  failed: '处理失败',
}

const DEFAULT_RAG_SETTINGS: KnowledgeRAGSettings = {
  knowledge_enabled: true,
  top_k: 8,
  candidate_k: 30,
  hybrid_enabled: true,
  keyword_candidate_k: 30,
  keyword_min_coverage: 0.25,
  graph_enabled: false,
  graph_candidate_k: 30,
  graph_min_coverage: 0.25,
  graph_llm_enabled: false,
  graph_batch_chars: 12000,
  rrf_k: 60,
  rerank_enabled: true,
  rerank_candidate_k: 30,
  rerank_base_url: '',
  rerank_model: 'BAAI/bge-reranker-v2-m3',
  rerank_timeout: 20,
  min_similarity: 0.6,
  vector_recall_min_similarity: 0.2,
  vector_recall_threshold_enabled: false,
  rerank_min_score: 0,
  final_token_budget: 6000,
  per_document_chunk_cap: 3,
  adaptive_retrieval_enabled: true,
  max_upload_mb: 20,
  parent_child_enabled: true,
  parent_full_doc_chars: 6000,
  parent_section_chars: 3000,
  parent_window_neighbors: 1,
  parent_merge_ratio: 0.5,
  context_token_budget: 12000,
}

type NumberSettingKey = {
  [K in keyof KnowledgeRAGSettings]: KnowledgeRAGSettings[K] extends number ? K : never
}[keyof KnowledgeRAGSettings]

type RetrievalNumberField = {
  key: NumberSettingKey
  label: string
  min: number
  max: number
  step?: number
  hint: string
}

const FINAL_NUMBER_FIELDS: RetrievalNumberField[] = [
  { key: 'top_k', label: '最大片段数（硬上限）', min: 1, max: 50, hint: '最终注入回答和测试返回的最大条数；普通事实题通常由 Token 预算提前收敛' },
  { key: 'final_token_budget', label: '上下文 Token 预算', min: 500, max: 32000, step: 100, hint: '按中英文混合估算的软预算，避免固定条数在长表格/短问答之间不稳定' },
  { key: 'per_document_chunk_cap', label: '单文档片段配额', min: 1, max: 20, hint: '只限制每篇文档进入引用的片段数；开启父子检索后，送给模型的内容按下方参数扩展' },
  { key: 'context_token_budget', label: '扩展上下文 Token 预算', min: 500, max: 64000, step: 100, hint: '命中片段扩展为整篇或章节后的总预算；不足时整篇降为章节、章节降为前后片段' },
  { key: 'parent_full_doc_chars', label: '整篇文档上限（字符）', min: 500, max: 200000, step: 500, hint: '文档不超过该长度时，命中后把整篇交给模型' },
  { key: 'parent_section_chars', label: '章节上限（字符）', min: 200, max: 50000, step: 100, hint: '超过整篇上限的大文档改为给出命中章节；章节超过该长度时只给出命中片段及相邻内容' },
  { key: 'parent_window_neighbors', label: '相邻片段数', min: 0, max: 5, hint: '章节过长时，命中片段前后各补充的分块数量' },
  { key: 'parent_merge_ratio', label: '整篇合并比例', min: 0.05, max: 1, step: 0.05, hint: '大文档中命中片段占全部分块的比例达到该值时，合并为整篇；仍受扩展预算限制' },
]

const RECALL_NUMBER_FIELDS: RetrievalNumberField[] = [
  { key: 'candidate_k', label: '向量候选数', min: 1, max: 200, hint: '向量通道参与 RRF 的候选上限；召回阶段建议宽一些' },
  { key: 'keyword_candidate_k', label: '关键词候选数', min: 1, max: 200, hint: 'BM25 / 关键词通道候选上限，适合型号、错误码和专有名词' },
  { key: 'keyword_min_coverage', label: '关键词最低覆盖率', min: 0, max: 1, step: 0.05, hint: '过滤与问题重合过少的关键词结果' },
  { key: 'graph_candidate_k', label: '图谱候选数', min: 1, max: 200, hint: '实体一度关系扩展后的片段上限' },
  { key: 'graph_min_coverage', label: '实体链接最低覆盖率', min: 0, max: 1, step: 0.05, hint: '查询实体与图谱节点的匹配门槛' },
  { key: 'rrf_k', label: 'RRF 平滑常数', min: 1, max: 1000, hint: '越大则不同名次之间的分差越小，通常保持 60' },
  { key: 'vector_recall_min_similarity', label: '向量召回前宽松阈值', min: 0, max: 1, step: 0.01, hint: '只在开启左侧开关后生效；它不是 rerank 后的最终相关度门' },
]

const RERANK_NUMBER_FIELDS: RetrievalNumberField[] = [
  { key: 'rerank_candidate_k', label: 'Rerank 候选池', min: 1, max: 200, hint: 'RRF 后送入精排模型的最大候选数；精排返回数已与最终 TopK 解耦' },
  { key: 'rerank_min_score', label: 'Rerank 后最低分', min: 0, max: 1, step: 0.01, hint: '0 表示关闭硬阈值；启用前应先用检索诊断和评测集校准当前 rerank 模型分数' },
]

const GRAPH_NUMBER_FIELDS: RetrievalNumberField[] = [
  { key: 'graph_batch_chars', label: 'LLM 抽取批次字符数', min: 500, max: 100000, step: 500, hint: '仅影响新索引和图谱回填的抽取批次' },
]

const UPLOAD_NUMBER_FIELDS: RetrievalNumberField[] = [
  { key: 'max_upload_mb', label: '单文件上传上限（MB）', min: 1, max: 200, hint: '保存后对后续上传立即生效' },
]

const QUERY_EXAMPLES = [
  '签收后七天还能退货吗？运费谁承担？',
  '高血压患者日常要注意什么？',
  '年费会员有哪些权益？',
  '星陨大陆服务器维护到几点？',
]

const STATUS_DESCRIPTIONS: Record<KnowledgeDocumentStatus, string> = {
  queued: '稿件已保存，等待向量化',
  processing: '正在切分并生成向量',
  ready: '片段已参与客服问答检索',
  failed: '可修正稿件或检查 Embedding 后重试',
}

function errorMessage(error: unknown): string {
  return error instanceof ApiError ? error.message : '请求失败，请稍后重试'
}

function formatTime(value: string | null): string {
  if (!value) return '尚未完成索引'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

const TRACE_CHANNEL_LABELS = {
  vector: '向量',
  keyword: '关键词',
  graph: '图谱',
} as const

function formatTraceNumber(value: number | null | undefined, digits = 4): string {
  return typeof value === 'number' && Number.isFinite(value) ? value.toFixed(digits) : '—'
}

function rerankErrorText(message: string): string {
  if (/not configured/i.test(message)) return '服务端未配置独立重排服务，本次按 RRF 排序返回'
  if (/404|page not found|not found/i.test(message)) return '重排服务未就绪（接口 404），本次按 RRF 排序返回'
  return '重排暂不可用，本次按 RRF 排序返回'
}

function traceCandidateTitle(candidate: {
  document_title?: string
  document_path?: string
  document_id?: number
}): string {
  return candidate.document_title || candidate.document_path || `文档 #${candidate.document_id ?? '?'}`
}

function TraceCandidateRow({ rank, candidate }: { rank: number; candidate: KnowledgeTraceCandidate }) {
  return (
    <div className="kb-trace-item">
      <span className="kb-trace-rank">{rank + 1}</span>
      <div className="kb-trace-main">
        <div className="kb-trace-item-head">
          <strong>{traceCandidateTitle(candidate)}</strong>
          <span>RRF {formatTraceNumber(candidate.rrf_score)}</span>
        </div>
        {candidate.content_preview && <p>{candidate.content_preview}</p>}
        <div className="kb-trace-meta">
          <span>chunk {candidate.chunk_index}</span>
          <span>ID {candidate.chunk_id}</span>
          {candidate.section && <span>{candidate.section}</span>}
          <span>相似 {formatTraceNumber(candidate.similarity, 3)}</span>
          {candidate.coverage !== undefined && <span>覆盖 {formatTraceNumber(candidate.coverage, 3)}</span>}
          {candidate.graph_score !== undefined && candidate.graph_score > 0 && (
            <span>图谱分 {formatTraceNumber(candidate.graph_score, 3)}</span>
          )}
          {candidate.recall_channels?.map((channel) => (
            <span key={channel}>{TRACE_CHANNEL_LABELS[channel]}</span>
          ))}
        </div>
      </div>
    </div>
  )
}

function RetrievalTracePanel({ trace, mergedPlan = false }: { trace: KnowledgeSearchTrace; mergedPlan?: boolean }) {
  const search = trace.search
  const channelKeys = ['vector', 'keyword', 'graph'] as const
  const settingKeys = [
    'top_k', 'final_token_budget', 'per_document_chunk_cap', 'candidate_k',
    'keyword_candidate_k', 'graph_candidate_k', 'rerank_candidate_k',
    'vector_recall_threshold_enabled', 'vector_recall_min_similarity', 'rerank_min_score',
    'adaptive_retrieval_enabled', 'keyword_min_coverage', 'graph_min_coverage', 'rrf_k', 'rerank_model',
    'parent_child_enabled', 'context_token_budget',
  ]

  return (
    <details className="kb-trace">
      <summary>检索诊断轨迹：Token、通道候选、RRF、rerank 与截断</summary>
      <div className="kb-trace-body">
        {mergedPlan && (
          <p className="kb-plan-analysis">
            以下轨迹对应原查询；启用 LLM 查询计划后，顶部结果是原查询、重写句和子查询 round-robin 合并后的列表，重写句与子查询轨迹见上方面板。
          </p>
        )}
        <section className="kb-trace-section">
          <h4>查询分词</h4>
          <div className="kb-trace-tokens">
            {trace.unique_query_tokens.map((token) => <code key={token}>{token}</code>)}
          </div>
        </section>

        <section className="kb-trace-section">
          <h4>本次实际窗口</h4>
          <div className="kb-trace-tokens">
            {settingKeys.map((key) => (
              <span key={key} className="kb-trace-setting">
                <b>{key}</b>
                {String(trace.effective_settings[key] ?? '—')}
              </span>
            ))}
          </div>
        </section>

        {trace.adaptive && (
          <section className="kb-trace-section">
            <h4>自适应查询画像</h4>
            <div className="kb-trace-tokens">
              <span className="kb-trace-setting"><b>意图</b>{trace.adaptive.intent}</span>
              <span className="kb-trace-setting"><b>启用</b>{String(trace.adaptive.enabled)}</span>
              <span className="kb-trace-setting"><b>额外召回</b>{trace.adaptive.extra_searches}</span>
              {trace.adaptive.identifiers.map((item) => <code key={`id-${item}`}>{item}</code>)}
              {trace.adaptive.entities.map((item) => <code key={`entity-${item}`}>{item}</code>)}
            </div>
            {trace.adaptive.queries.length > 0 && (
              <p className="kb-trace-empty">实体检索：{trace.adaptive.queries.join(' / ')}</p>
            )}
          </section>
        )}

        {search && channelKeys.map((key) => {
          const channel = search.channels[key]
          if (!channel) return null
          return (
            <section className="kb-trace-section" key={key}>
              <h4>{TRACE_CHANNEL_LABELS[key]}通道候选（{channel.count}）</h4>
              {channel.candidates.length === 0 ? (
                <p className="kb-trace-empty">无通过该通道过滤后的候选。</p>
              ) : channel.candidates.map((candidate, index) => (
                <TraceCandidateRow
                  key={`${key}-${candidate.chunk_id}-${index}`}
                  rank={index}
                  candidate={candidate}
                />
              ))}
            </section>
          )
        })}

        {search && (
          <section className="kb-trace-section">
            <h4>
              RRF 融合顺序（{search.fusion.candidate_count}，截断上限 {search.fusion.limit}
              {search.fusion.truncated ? '，已截断' : ''}）
            </h4>
            {search.fusion.candidates.map((candidate, index) => (
              <TraceCandidateRow
                key={`fusion-${candidate.chunk_id}-${index}`}
                rank={index}
                candidate={candidate}
              />
            ))}
          </section>
        )}

        {trace.rerank && (
          <section className="kb-trace-section">
            <h4>
              Rerank 返回顺序（{trace.rerank.applied ? `返回 ${trace.rerank.results.length} 条` : '未应用'}
              ；输入 {trace.rerank.candidate_count} / TopN {trace.rerank.top_n}）
            </h4>
            {trace.rerank.error && <p className="kb-pipeline-error">{trace.rerank.error}</p>}
            {trace.rerank.results.map((result, index) => (
              <div className="kb-trace-item" key={`rerank-${result.chunk_id}-${index}`}>
                <span className="kb-trace-rank">{index + 1}</span>
                <div className="kb-trace-main">
                  <div className="kb-trace-item-head">
                    <strong>{traceCandidateTitle(result)}</strong>
                    <span>rerank {formatTraceNumber(result.score)}</span>
                  </div>
                  <div className="kb-trace-meta">
                    <span>原始位置 {result.index + 1}</span>
                    <span>chunk {result.chunk_index}</span>
                    <span>ID {result.chunk_id}</span>
                    <span>{result.document_path}</span>
                  </div>
                </div>
              </div>
            ))}
          </section>
        )}

        {trace.final && (
          <section className="kb-trace-section">
            <h4>最终选择</h4>
            <p className="kb-trace-empty">
              重排/融合候选 {trace.final.candidate_count} → 返回 {trace.final.returned_count}，硬上限 {trace.final.limit}
              {typeof trace.final.estimated_tokens === 'number' && typeof trace.final.token_budget === 'number'
                ? `；估算 ${trace.final.estimated_tokens}/${trace.final.token_budget} tokens`
                : ''}
              {typeof trace.final.filtered_by_score === 'number' && trace.final.filtered_by_score > 0
                ? `；分数过滤 ${trace.final.filtered_by_score}`
                : ''}
              {typeof trace.final.deduplicated_count === 'number' && trace.final.deduplicated_count > 0
                ? `；去重 ${trace.final.deduplicated_count}`
                : ''}
              {trace.final.strategy ? `；策略 ${trace.final.strategy}` : ''}
            </p>
            <div className="kb-trace-tokens">
              {trace.final.chunk_ids.map((id) => <code key={id}>{id}</code>)}
            </div>
          </section>
        )}
      </div>
    </details>
  )
}

function queryPlanRoleLabel(role: string): string {
  if (role === 'original') return '原查询'
  if (role === 'rewritten') return '重写查询'
  return '子查询'
}

function QueryPlanPanel({ plan }: { plan: KnowledgeQueryPlan }) {
  const originalQuery = plan.queries.find((item) => item.role === 'original')?.query
  const expandedQueryCount = plan.queries.filter((item) => item.role !== 'original').length

  return (
    <details className="kb-trace kb-query-plan" open={plan.applied}>
      <summary>
        LLM 查询计划{plan.applied ? `：查询重写并执行 ${expandedQueryCount} 个扩展查询` : '：未生效，已回退原查询'}
        （{plan.latency_ms}ms）
      </summary>
      <div className="kb-trace-body">
        {plan.fallback_reason && <p className="kb-pipeline-error">{plan.fallback_reason}</p>}
        {plan.applied && (
          <p className="kb-plan-analysis">
            顶部 pipeline 为原查询、重写查询和全部子查询的计数聚合；顶部 chunks 按各查询名次 round-robin 去重合并。
          </p>
        )}
        {plan.rewritten_query && (
          <section className="kb-trace-section kb-plan-rewrite">
            <h4>大模型查询重写句</h4>
            {originalQuery && (
              <p className="kb-plan-rewrite-from">
                <span>原句</span>
                {originalQuery}
              </p>
            )}
            <p className="kb-plan-rewrite-arrow" aria-hidden="true">↓</p>
            <p className="kb-plan-rewrite-to">
              <span>重写</span>
              <strong>{plan.rewritten_query}</strong>
            </p>
          </section>
        )}
        {plan.analysis && <p className="kb-plan-analysis">{plan.analysis}</p>}
        <section className="kb-trace-section">
          <h4>意图、实体与别名</h4>
          <div className="kb-trace-tokens">
            {plan.intent && (
              <span className="kb-trace-setting"><b>intent</b>{plan.intent}</span>
            )}
            {plan.entities.map((entity) => <code key={`entity-${entity}`}>{entity}</code>)}
            {plan.aliases.map((alias) => <code key={`alias-${alias}`}>{alias}</code>)}
          </div>
        </section>
        <section className="kb-trace-section">
          <h4>原句、重写句与子查询执行轨迹</h4>
          <div className="kb-plan-queries">
            {plan.queries.map((item, index) => (
              <div className="kb-plan-query" key={`${item.role}-${index}-${item.query}`}>
                <div className="kb-trace-item-head">
                  <strong>{queryPlanRoleLabel(item.role)}：{item.query}</strong>
                  <span>{item.status} · {item.chunk_count} 条</span>
                </div>
                {item.error && <p className="kb-plan-query-error" role="alert">{item.error}</p>}
                {item.role !== 'original' && item.trace && <RetrievalTracePanel trace={item.trace} />}
              </div>
            ))}
          </div>
        </section>
        {plan.warnings.length > 0 && (
          <section className="kb-trace-section">
            <h4>降级/修正提示</h4>
            {plan.warnings.map((warning) => <p className="kb-trace-empty" key={warning}>{warning}</p>)}
          </section>
        )}
      </div>
    </details>
  )
}

export function KnowledgePage() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const user = useAuthStore((state) => state.user)
  const userId = useAuthStore((state) => state.user?.id ?? '')
  const fileInputRef = useRef<HTMLInputElement>(null)
  const folderInputRef = useRef<HTMLInputElement>(null)
  const [bases, setBases] = useState<KnowledgeBase[]>([])
  const [basesError, setBasesError] = useState('')
  const [basesLoading, setBasesLoading] = useState(true)
  const [selectedKbId, setSelectedKbId] = useState<number | null>(null)
  const [showCreateKb, setShowCreateKb] = useState(false)
  const [newKbName, setNewKbName] = useState('')
  const [newKbDescription, setNewKbDescription] = useState('')
  const [creatingKb, setCreatingKb] = useState(false)
  const [deleteKbConfirm, setDeleteKbConfirm] = useState(false)
  const [deletingKb, setDeletingKb] = useState(false)
  const [documents, setDocuments] = useState<KnowledgeDocument[]>([])
  const [loading, setLoading] = useState(true)
  const [docsError, setDocsError] = useState('')
  const [uploading, setUploading] = useState(false)
  const [uploadParameters, setUploadParameters] = useState<IngestParameters>({
    chunk_size: 700,
    chunk_overlap: 100,
    min_chunk_chars: 80,
    heading_level: 6,
    faq_mode: false,
    contextual_enrichment: false,
  })
  const [savingDefaults, setSavingDefaults] = useState(false)
  const [ragSettings, setRagSettings] = useState<KnowledgeRAGSettings>(DEFAULT_RAG_SETTINGS)
  const [runtimeInfo, setRuntimeInfo] = useState<KnowledgeRuntimeInfo | null>(null)
  const [ragSaveState, setRagSaveState] = useState<'idle' | 'invalid' | 'saving' | 'saved' | 'failed'>('idle')
  const [ragSaveDetail, setRagSaveDetail] = useState('')
  const ragSavedRef = useRef<KnowledgeRAGSettings>(DEFAULT_RAG_SETTINGS)
  const [reloadConfirm, setReloadConfirm] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [fileActions, setFileActions] = useState<Record<number, 'reindex' | 'reload'>>({})
  const [fileErrors, setFileErrors] = useState<Record<number, string>>({})
  const fileRequests = useRef(new Set<number>())
  const [rejected, setRejected] = useState<string[]>([])

  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [detail, setDetail] = useState<KnowledgeDocumentDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const selectedDocumentRef = useRef(selectedId)
  selectedDocumentRef.current = selectedId
  const [title, setTitle] = useState('')
  const [cleanedText, setCleanedText] = useState('')
  const [metadataDraft, setMetadataDraft] = useState<KnowledgeDocumentMetadata>({})
  const [savingMetadata, setSavingMetadata] = useState(false)
  const [parameters, setParameters] = useState<IngestParameters>({
    chunk_size: 700,
    chunk_overlap: 100,
    min_chunk_chars: 80,
    heading_level: 6,
    faq_mode: false,
    contextual_enrichment: false,
  })
  const [preview, setPreview] = useState<IngestPreviewResult | null>(null)
  const [previewing, setPreviewing] = useState(false)
  const [saving, setSaving] = useState(false)
  const [showRaw, setShowRaw] = useState(false)
  const [showChunks, setShowChunks] = useState(false)
  const [auditLogs, setAuditLogs] = useState<KnowledgeAuditLog[]>([])
  const [deleteConfirm, setDeleteConfirm] = useState(false)

  const [view, setView] = useState<'docs' | 'test' | 'eval' | 'settings'>('docs')
  const [docQuery, setDocQuery] = useState('')
  const [docStatusFilter, setDocStatusFilter] = useState<'all' | 'ready' | 'pending' | 'failed'>('all')
  const [samples, setSamples] = useState<Record<string, string[]>>({})
  const [vision, setVision] = useState(false)
  const [testedQuery, setTestedQuery] = useState('')
  const activeKb = useRef(selectedKbId)
  activeKb.current = selectedKbId
  function markSample(key?: string) {
    if (!testedQuery) return
    setSamples(prev => {
      const next = { ...prev }
      const old = Array.isArray(next[testedQuery]) ? next[testedQuery] : []
      if (!key) return { ...next, [testedQuery]: [] }
      const keys = old.includes(key) ? old.filter(k => k !== key) : [...old, key]
      if (keys.length) return { ...next, [testedQuery]: keys }
      delete next[testedQuery]
      return next
    })
  }
  const [query, setQuery] = useState('')
  const [topK, setTopK] = useState('')
  const [similarity, setSimilarity] = useState('')
  const [rerankScore, setRerankScore] = useState('')
  const [useLLMQueryPlan, setUseLLMQueryPlan] = useState(false)
  const [searching, setSearching] = useState(false)
  const [searchResult, setSearchResult] = useState<KnowledgeSearchResult | null>(null)
  const searchResultRef = useRef<HTMLDivElement | null>(null)

  const selectedKb = bases.find((item) => item.id === selectedKbId) ?? null
  const canManageSelectedKb = selectedKb?.is_owner ?? false

  useEffect(() => {
    if (!searchResult) return
    const timer = window.setTimeout(() => {
      searchResultRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }, 60)
    return () => window.clearTimeout(timer)
  }, [searchResult])

  const refresh = useCallback(async (silent = false, kbId = selectedKbId) => {
    if (!silent) setLoading(true)
    try {
      const [result, logs] = await Promise.all([
        listKnowledgeDocuments(userId, kbId ?? undefined),
        listKnowledgeAuditLogs(userId, kbId ?? undefined).catch(() => []),
      ])
      if (kbId !== activeKb.current) return
      setDocuments(result.items)
      setAuditLogs(logs)
      setDocsError('')
    } catch (err) {
      if (kbId !== activeKb.current) return
      // 文档列表加载失败时单独记录，页面展示错误与重试，不再伪装成“暂无资料”空态
      setDocsError(errorMessage(err))
    } finally {
      if (!silent) setLoading(false)
    }
  }, [userId, selectedKbId])

  const loadBases = useCallback(async () => {
    setBasesLoading(true)
    setBasesError('')
    try {
      const items = await listKnowledgeBases(userId)
      setBases(items)
      setSelectedKbId((current) =>
        current !== null && items.some((item) => item.id === current)
          ? current
          : items[0]?.id ?? null,
      )
    } catch (err) {
      // 列表加载失败不能当成“还没有知识库”，否则会误导用户重复创建
      setBasesError(errorMessage(err))
    } finally {
      setBasesLoading(false)
    }
  }, [userId])

  useEffect(() => {
    void loadBases()
    void getIngestDefaults(userId).then(setUploadParameters).catch(() => undefined)
    void getRAGSettings(userId).then((settings) => {
      // 历史数据可能存了空模型名，回填默认值避免"启用 rerank 必须填模型名"卡住
      if (!settings.rerank_model.trim()) {
        settings.rerank_model = DEFAULT_RAG_SETTINGS.rerank_model
      }
      ragSavedRef.current = settings
      setRagSettings(settings)
    }).catch(() => undefined)
    void getKnowledgeRuntimeInfo().then(setRuntimeInfo).catch(() => undefined)
  }, [userId, loadBases])

  useEffect(() => {
    setSamples({})
    setVision(false)
    setQuery('')
    setDocuments([])
    setDocsError('')
    setView('docs')
    if (selectedKbId === null) {
      setDocuments([])
      setLoading(false)
      return
    }
    setSelectedId(null)
    setDetail(null)
    setSearchResult(null)
    setDeleteKbConfirm(false)
    void refresh(false, selectedKbId)
  }, [selectedKbId, refresh])

  const hasProcessing = documents.some(
    (item) => item.status === 'queued' || item.status === 'processing',
  )

  useEffect(() => {
    if (!hasProcessing) return
    const timer = window.setInterval(() => void refresh(true), 2000)
    return () => window.clearInterval(timer)
  }, [hasProcessing, refresh])

  const openDocument = useCallback(async (documentId: number) => {
    if (!userId) {
      setError('请先登录')
      return
    }
    setSelectedId(documentId)
    setDetail(null)
    setShowRaw(false)
    setShowChunks(false)
    setReloadConfirm(false)
    setDeleteConfirm(false)
    setDetailLoading(true)
    try {
      const result = await getKnowledgeDocument(documentId, userId)
      setDetail(result)
      setTitle(result.title)
      setCleanedText(result.cleaned_text)
      setMetadataDraft({
        attributes: result.attributes, valid_from: result.valid_from, valid_until: result.valid_until,
        game_version: result.game_version,
        game_platform: result.game_platform,
        published_at: result.published_at ?? '',
        medical_source: result.medical_source,
        medical_reviewer: result.medical_reviewer,
        medical_reviewed_at: result.medical_reviewed_at ?? '',
      })
      setParameters({
        chunk_size: result.chunk_size,
        chunk_overlap: result.chunk_overlap,
        min_chunk_chars: result.min_chunk_chars,
        heading_level: result.heading_level,
        faq_mode: result.faq_mode,
        contextual_enrichment: result.contextual_enrichment,
      })
      setPreview(null)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setDetailLoading(false)
    }
  }, [userId])

  useEffect(() => {
    if (selectedId === null || !detail || detail.id !== selectedId) return
    const summary = documents.find(item => item.id === selectedId)
    if (!summary || (summary.status === detail.status && summary.revision === detail.revision)) return
    let cancelled = false
    void getKnowledgeDocument(selectedId, userId).then(next => {
      if (!cancelled && selectedDocumentRef.current === selectedId) setDetail(next)
    }).catch(() => undefined)
    return () => { cancelled = true }
  }, [selectedId, documents, detail, userId])

  useEffect(() => {
    const documentId = Number(searchParams.get('document'))
    if (Number.isInteger(documentId) && documentId > 0) {
      void openDocument(documentId)
    }
  }, [searchParams, openDocument])

  async function handleCreateKb() {
    const name = newKbName.trim()
    if (!name) {
      setError('请输入知识库名称')
      return
    }
    setCreatingKb(true)
    setError('')
    try {
      const created = await createKnowledgeBase(userId, {
        name,
        description: newKbDescription.trim(),
        visibility: 'private',
      })
      setBases((items) => [...items, created])
      setSelectedKbId(created.id)
      setShowCreateKb(false)
      setNewKbName('')
      setNewKbDescription('')
      setNotice(`知识库“${created.name}”已创建`)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setCreatingKb(false)
    }
  }


  async function handleSaveMetadata() {
    if (selectedId === null) return
    setSavingMetadata(true)
    setError('')
    setNotice('')
    try {
      const updated = await updateKnowledgeDocumentMetadata(
        selectedId, metadataDraft, userId,
      )
      setDetail((current) => current ? { ...current, ...updated } : current)
      setNotice('资料适用范围与审核信息已保存，不会重新向量化')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSavingMetadata(false)
    }
  }

  async function handleToggleKbEnabled() {
    if (!selectedKb) return
    try {
      const updated = await updateKnowledgeBase(userId, selectedKb.id, {
        enabled: !selectedKb.enabled,
      })
      setBases((items) => items.map((item) => item.id === updated.id ? updated : item))
      setNotice(updated.enabled ? '知识库已启用，绑定后可参与检索' : '知识库已停用，现有绑定保留但不参与检索')
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  async function handleToggleKbVisibility() {
    if (!selectedKb) return
    const visibility = selectedKb.visibility === 'public' ? 'private' : 'public'
    try {
      const updated = await updateKnowledgeBase(userId, selectedKb.id, { visibility })
      setBases((items) => items.map((item) => item.id === updated.id ? updated : item))
      setNotice(visibility === 'public' ? '已设为公开，其他用户可以绑定和检索，但不能修改资料' : '已设为私有，其他用户的现有绑定立即失效')
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  async function handleDeleteKnowledgeBase() {
    if (!selectedKb || !canManageSelectedKb) return
    if (!deleteKbConfirm) {
      setDeleteKbConfirm(true)
      return
    }
    setDeletingKb(true)
    setError('')
    try {
      const remaining = bases.filter((item) => item.id !== selectedKb.id)
      await deleteKnowledgeBase(userId, selectedKb.id)
      setBases(remaining)
      setSelectedKbId(remaining[0]?.id ?? null)
      setSelectedId(null)
      setDetail(null)
      setDeleteKbConfirm(false)
      setNotice(`知识库“${selectedKb.name}”及其文档、向量和绑定已删除`)
      if (remaining.length === 0) {
        setDocuments([])
        setAuditLogs([])
      }
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setDeletingKb(false)
    }
  }

  /** 支持的文件后缀，与后端 rag.parsing.SUPPORTED_SUFFIXES 保持一致。 */
  const SUPPORTED_SUFFIXES = ['.md', '.markdown', '.txt', '.pdf', '.docx', '.csv', '.xlsx', '.png', '.jpg', '.jpeg']

  /** 单批上传请求的体积上限(MB)，需低于 Nginx client_max_body_size(25m)并预留 multipart 开销。 */
  const UPLOAD_BATCH_MAX_BYTES = 15 * 1024 * 1024

  async function handleUpload(fileList: FileList | File[] | null) {
    if (!fileList || fileList.length === 0 || selectedKbId === null || !canManageSelectedKb) return
    // 文件夹上传时会带出所有文件，先按后端支持的类型过滤，避免无意义的整批失败
    const files = Array.from(fileList).filter((file) => {
      const index = file.name.toLowerCase().lastIndexOf('.')
      const suffix = index >= 0 ? file.name.slice(index).toLowerCase() : ''
      return SUPPORTED_SUFFIXES.includes(suffix)
    })
    if (files.length === 0) {
      setError('没有可上传的文件，请检查文件格式与下方支持列表')
      return
    }
    setUploading(true)
    setError('')
    setNotice('')
    setRejected([])
    try {
      // 按体积分批请求：单批超过 Nginx body 上限会整批 413，分批可保证批量/文件夹上传稳定
      const batches: File[][] = []
      let current: File[] = []
      let currentSize = 0
      for (const file of files) {
        if (current.length > 0 && currentSize + file.size > UPLOAD_BATCH_MAX_BYTES) {
          batches.push(current)
          current = []
          currentSize = 0
        }
        current.push(file)
        currentSize += file.size
      }
      if (current.length > 0) batches.push(current)

      let accepted = 0
      const rejectedItems: string[] = []
      const firstDocumentIds: number[] = []
      for (const batch of batches) {
        const result = await uploadKnowledgeDocuments(batch, { ...uploadParameters, vision }, userId, selectedKbId)
        accepted += result.accepted
        rejectedItems.push(...result.rejected.map((item) => `${item.filename}：${item.error}`))
        if (result.items[0]) firstDocumentIds.push(result.items[0].id)
      }
      setNotice(
        `已受理 ${accepted} / ${files.length} 份资料，正在后台建立索引${batches.length > 1 ? `（共 ${batches.length} 批）` : ''}`,
      )
      setRejected(rejectedItems)
      await refresh(true)
      if (firstDocumentIds[0]) await openDocument(firstDocumentIds[0])
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setUploading(false)
      if (fileInputRef.current) fileInputRef.current.value = ''
      if (folderInputRef.current) folderInputRef.current.value = ''
    }
  }

  async function handleSave() {
    if (selectedId === null || !title.trim() || !cleanedText.trim()) {
      setError('标题和清洗正文不能为空')
      return
    }
    setSaving(true)
    setError('')
    try {
      const updated = await updateKnowledgeDocument(
        selectedId,
        title.trim(),
        cleanedText,
        parameters,
        userId,
      )
      setDetail((current) => current ? { ...current, ...updated } : current)
      setNotice('校对稿已保存，正在重新索引')
      await refresh(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function handleSaveDefaults() {
    setSavingDefaults(true)
    setError('')
    try {
      setUploadParameters(await saveIngestDefaults(uploadParameters, userId))
      setNotice('已保存为新上传文档的默认入库参数；已有文档不受影响')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSavingDefaults(false)
    }
  }

  function updateRagNumber(key: NumberSettingKey, raw: string) {
    setRagSettings((current) => ({ ...current, [key]: raw === '' ? 0 : Number(raw) }))
  }

  // RAG 配置改动后防抖 1 秒自动保存；与最近一次已保存快照比对，避免加载回填触发保存
  useEffect(() => {
    if (ragSavedRef.current === ragSettings) return
    // 前置校验：后端要求启用 rerank 时必须填写模型名，不通过则不发起保存
    if (ragSettings.rerank_enabled && !ragSettings.rerank_model.trim()) {
      setRagSaveState('invalid')
      setRagSaveDetail('启用 rerank 时必须先填写模型名')
      return
    }
    const snapshot = ragSettings
    const timer = window.setTimeout(() => {
      setRagSaveState('saving')
      saveRAGSettings(snapshot, userId)
        .then((saved) => {
          ragSavedRef.current = saved
          // 保存期间用户又改过则不覆盖最新输入
          setRagSettings((current) => (current === snapshot ? saved : current))
          setRagSaveState('saved')
          setRagSaveDetail('')
        })
        .catch((err) => {
          setRagSaveState('failed')
          setRagSaveDetail(errorMessage(err))
        })
    }, 1000)
    return () => window.clearTimeout(timer)
  }, [ragSettings, userId])

  async function handleReloadSource(documentId = selectedId) {
    if (documentId === null || fileRequests.current.has(documentId)) return
    await runFileAction(documentId, 'reload', async () => {
      const updated = await reloadKnowledgeSource(documentId, userId)
      if (activeKb.current !== selectedKbId) return
      setDocuments(items => items.map(item => item.id === documentId ? { ...item, ...updated } : item))
      if (selectedDocumentRef.current === documentId) {
        const next = await getKnowledgeDocument(documentId, userId)
        if (selectedDocumentRef.current !== documentId || activeKb.current !== selectedKbId) return
        setDetail(next)
        setTitle(next.title)
        setCleanedText(next.cleaned_text)
        setParameters({
          chunk_size: next.chunk_size, chunk_overlap: next.chunk_overlap,
          min_chunk_chars: next.min_chunk_chars, heading_level: next.heading_level,
          faq_mode: next.faq_mode, contextual_enrichment: next.contextual_enrichment,
        })
        setReloadConfirm(false)
      }
      setNotice('此文件已从源文件重新解析，正在重建索引')
      await refresh(true)
    })
  }

  async function runFileAction(documentId: number, action: 'reindex' | 'reload', execute: () => Promise<void>) {
    if (fileRequests.current.has(documentId)) return
    fileRequests.current.add(documentId)
    setFileActions(current => ({ ...current, [documentId]: action }))
    setFileErrors(current => ({ ...current, [documentId]: '' }))
    setError('')
    try {
      await execute()
    } catch (err) {
      if (activeKb.current === selectedKbId) {
        setFileErrors(current => ({ ...current, [documentId]: errorMessage(err) }))
        setError(errorMessage(err))
      }
    } finally {
      fileRequests.current.delete(documentId)
      setFileActions(current => {
        const next = { ...current }
        delete next[documentId]
        return next
      })
    }
  }

  async function handlePreviewIngest() {
    if (selectedId === null) return
    setPreviewing(true)
    setError('')
    try {
      setPreview(
        await previewDocumentIngest(selectedId, cleanedText, parameters, userId),
      )
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setPreviewing(false)
    }
  }

  async function handleRetry(documentId: number) {
    await runFileAction(documentId, 'reindex', async () => {
      const updated = await retryKnowledgeDocument(documentId, userId)
      if (activeKb.current !== selectedKbId) return
      setDocuments(items => items.map(item => item.id === documentId ? { ...item, ...updated } : item))
      setDetail(current => current?.id === documentId ? { ...current, ...updated } : current)
      setNotice('此文件已提交重新索引')
      await refresh(true)
    })
  }

  async function handleDelete() {
    if (selectedId === null) return
    setSaving(true)
    try {
      await deleteKnowledgeDocument(selectedId, userId)
      setSelectedId(null)
      setDetail(null)
      setDeleteConfirm(false)
      setNotice('文档及向量片段已删除')
      await refresh(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function handleSearch() {
    if (!query.trim()) return
    setSearching(true)
    setError('')
    try {
      const threshold = similarity.trim() === '' ? undefined : Number(similarity)
      if (threshold !== undefined && (!Number.isFinite(threshold) || threshold < 0 || threshold > 1)) {
        throw new Error('相似度需为 0 到 1 之间的数字')
      }
      const parsedRerankScore = rerankScore.trim() === '' ? undefined : Number(rerankScore)
      if (parsedRerankScore !== undefined && (!Number.isFinite(parsedRerankScore) || parsedRerankScore < 0 || parsedRerankScore > 1)) {
        throw new Error('Rerank 分数需为 0 到 1 之间的数字')
      }
      const parsedTopK = topK.trim() === '' ? undefined : Number(topK)
      if (parsedTopK !== undefined && (!Number.isInteger(parsedTopK) || parsedTopK < 1 || parsedTopK > 50)) {
        throw new Error('TopK 需为 1 到 50 之间的整数，或留空使用服务端配置')
      }
      const result = await testKnowledgeRetrieval(
        query.trim(), parsedTopK, threshold, userId, selectedKbId ?? undefined, useLLMQueryPlan, parsedRerankScore,
      )
      if (activeKb.current !== selectedKbId) return
      setTestedQuery(query.trim())
      setSearchResult(result)
    } catch (err) {
      setError(err instanceof Error ? err.message : '检索失败')
    } finally {
      setSearching(false)
    }
  }

  const readyCount = documents.filter((item) => item.status === 'ready').length
  const failedCount = documents.filter((item) => item.status === 'failed').length
  const queuedCount = documents.filter((item) => item.status === 'queued').length
  const processingCount = documents.filter((item) => item.status === 'processing').length
  const docKeyword = docQuery.trim().toLowerCase()
  const filteredDocuments = documents.filter((item) => {
    if (docKeyword && !`${item.title} ${item.path}`.toLowerCase().includes(docKeyword)) return false
    if (docStatusFilter === 'ready') return item.status === 'ready'
    if (docStatusFilter === 'failed') return item.status === 'failed'
    if (docStatusFilter === 'pending') return item.status === 'queued' || item.status === 'processing'
    return true
  })

  const rerankUserConfigured = Boolean(ragSettings.rerank_base_url.trim())
  const rerankAvailabilityKnown = runtimeInfo !== null && typeof runtimeInfo.rerank_configured === 'boolean'
  const rerankConfigured = rerankUserConfigured || runtimeInfo?.rerank_configured === true
  const rerankUnavailable = ragSettings.rerank_enabled && rerankAvailabilityKnown && !rerankConfigured

  return (
    <div className="kb-root">
      <div className="hub-header">
        <button className="hub-back" onClick={() => navigate('/hub')}>←</button>
        <span className="hub-title">知识库</span>
        <span className="kb-header-hint">已启用的可见知识库可参与自动检索</span>
      </div>

      <main className="kb-content">
        <section className="kb-library-bar">
          <label className="kb-library-select">
            <span>当前知识库</span>
            <select
              className="kb-input"
              value={selectedKbId ?? ''}
              onChange={event => {
                if (!Object.keys(samples).length || confirm('切换知识库会清空未保存的测评草稿，继续切换吗？')) setSelectedKbId(Number(event.target.value) || null)
              }}
              disabled={uploading || searching || bases.length === 0}
            >
              {bases.length === 0 && <option value="">{basesError ? '加载失败' : basesLoading ? '加载中…' : '暂无知识库'}</option>}
              {bases.map((item) => (
                <option key={item.id} value={item.id}>
                  {item.name}{item.is_owner ? '' : '（公开）'}
                </option>
              ))}
            </select>
          </label>
          {selectedKb && (
            <div className="kb-library-meta">
              <span className={`kb-status ${selectedKb.enabled ? 'kb-status-enabled' : 'kb-status-disabled'}`}>
                {selectedKb.enabled ? '已启用' : '已停用'}
              </span>
              <span>{selectedKb.visibility === 'public' ? '公开 · 所有人可检索' : '私有 · 仅自己可用'}</span>
              {!selectedKb.is_owner && <span>只读 · 资料由所有者管理</span>}
            </div>
          )}
          <div className="kb-library-actions">
            {canManageSelectedKb && selectedKb && (
              <>
                <button className="kb-button" onClick={() => void handleToggleKbEnabled()}>
                  {selectedKb.enabled ? '停用' : '启用'}
                </button>
                <button className="kb-button" onClick={() => void handleToggleKbVisibility()}>
                  设为{selectedKb.visibility === 'public' ? '私有' : '公开'}
                </button>
                {deleteKbConfirm ? (
                  <>
                    <button
                      className="kb-button kb-button-danger"
                      onClick={() => void handleDeleteKnowledgeBase()}
                      disabled={deletingKb}
                    >
                      {deletingKb ? '删除中…' : '确认删除整个库'}
                    </button>
                    <button className="kb-button" onClick={() => setDeleteKbConfirm(false)}>
                      取消
                    </button>
                  </>
                ) : (
                  <button
                    className="kb-button kb-button-danger-text"
                    onClick={() => void handleDeleteKnowledgeBase()}
                  >
                    删除知识库
                  </button>
                )}
              </>
            )}
            {!basesError && <button className="kb-button kb-button-primary" onClick={() => setShowCreateKb((value) => !value)}>
              新建知识库
            </button>}
          </div>
        </section>

        {deleteKbConfirm && selectedKb && (
          <div className="kb-error" role="alert">
            确认永久删除“{selectedKb.name}”？该库的 {documents.length} 份文档、全部向量片段，以及所有会话和 Agent 绑定都会一并删除，且不可恢复。
          </div>
        )}

        {showCreateKb && (
          <section className="kb-create-library">
            <label className="kb-field">
              <span className="kb-field-label">知识库名称</span>
              <input
                className="kb-input"
                value={newKbName}
                onChange={(event) => setNewKbName(event.target.value)}
                placeholder="例如：员工手册"
                maxLength={128}
              />
            </label>
            <label className="kb-field">
              <span className="kb-field-label">说明（可选）</span>
              <input
                className="kb-input"
                value={newKbDescription}
                onChange={(event) => setNewKbDescription(event.target.value)}
                maxLength={512}
              />
            </label>
            <div className="kb-create-actions">
              <button className="kb-button" onClick={() => setShowCreateKb(false)}>取消</button>
              <button className="kb-button kb-button-primary" onClick={() => void handleCreateKb()} disabled={creatingKb}>
                {creatingKb ? '创建中…' : '创建私有知识库'}
              </button>
            </div>
          </section>
        )}

        <nav className="kb-tabs" aria-label="知识库工作区">
          {([['docs', '文档管理'], ['test', '检索测试'], ['eval', '测评集'], ['settings', '入库与检索设置']] as const).map(([id, label]) =>
            <button key={id} aria-pressed={view === id} disabled={!selectedKb && (id === 'eval' || id === 'test')} onClick={() => setView(id)}>
              {label}{id === 'eval' && Object.keys(samples).length > 0 ? ' · ' + Object.keys(samples).length : ''}
            </button>)}
        </nav>
        {view === 'docs' && selectedKb && <>
        {!docsError && <section className="kb-summary">
          <div><strong>{documents.length}</strong><span>全部文档</span></div>
          <div><strong>{queuedCount}</strong><span>等待中</span></div>
          <div><strong>{processingCount}</strong><span>处理中</span></div>
          <div><strong className="kb-green">{readyCount}</strong><span>已就绪</span></div>
          <div><strong className={failedCount ? 'kb-red' : ''}>{failedCount}</strong><span>失败待处理</span></div>
          <button
            className="kb-button kb-button-primary"
            onClick={() => fileInputRef.current?.click()}
            disabled={uploading || !canManageSelectedKb || selectedKbId === null}
            title={canManageSelectedKb ? undefined : '仅知识库所有者可上传资料'}
          >
            {uploading ? '解析中…' : '上传资料'}
          </button>
          <button
            className="kb-button"
            onClick={() => folderInputRef.current?.click()}
            disabled={uploading || !canManageSelectedKb || selectedKbId === null}
            title={canManageSelectedKb ? '选择文件夹，自动筛选支持的文档类型' : '仅知识库所有者可上传资料'}
          >
            上传文件夹
          </button>
          <input
            ref={fileInputRef}
            type="file"
            multiple
            accept=".md,.markdown,.txt,.pdf,.docx,.csv,.xlsx,.png,.jpg,.jpeg"
            hidden
            onChange={(event) => void handleUpload(event.target.files)}
          />
          <input
            ref={folderInputRef}
            type="file"
            multiple
            webkitdirectory="true"
            hidden
            onChange={(event) => void handleUpload(event.target.files)}
          />
        </section>}

        {!docsError && runtimeInfo?.vision_model && canManageSelectedKb && <label className="kb-sample-actions">
          <input type="checkbox" checked={vision} onChange={e => setVision(e.target.checked)} />使用 {runtimeInfo.vision_model} 识别图表（上传和重新解析会发送原图给模型，可能收费）
        </label>}
        <p className="kb-format-hint">
          支持 Markdown、TXT、DOCX、CSV、XLSX（第一张表）。PDF 文本与 PNG/JPG 识别需服务器解析组件，扫描版 PDF 请先 OCR。
        </p>

        </>}
        {notice && <div className="kb-notice" role="status">{notice}</div>}
        {error && <div className="kb-error" role="alert">{error}</div>}
        {rejected.length > 0 && (
          <div className="kb-error" role="alert">
            {rejected.map((item) => <div key={item}>{item}</div>)}
          </div>
        )}
        {!selectedKb && !basesLoading && basesError && (
          <section className="kb-state-error" role="alert">
            <strong>知识库列表加载失败</strong>
            <p>{basesError}</p>
            <button className="kb-button kb-button-primary" onClick={() => void loadBases()}>重试</button>
          </section>
        )}

        <div className="kb-layout">
          {view === 'docs' && !selectedKb && !loading && !basesLoading && !basesError && !showCreateKb && <section className="kb-welcome">
            <h2>建立你的第一个知识库</h2>
            <p>创建私有知识库，上传资料。索引就绪后，用真实问题检查检索结果，再标注样本批量测评。</p>
            <button className="kb-button kb-button-primary" onClick={() => setShowCreateKb(true)}>创建私有知识库</button>
          </section>}
          {view === 'docs' && selectedKb && <>
          <section className="kb-panel kb-documents">
            <div className="kb-panel-title">
              <span>资料列表</span>
              {readyCount > 0 && <button className="kb-text-button" onClick={() => setView('test')}>用真实问题试检索 →</button>}
              <button className="kb-text-button" onClick={() => void refresh()}>刷新</button>
            </div>
            {!loading && documents.length > 0 && (
              <div className="kb-doc-toolbar">
                <input
                  className="kb-input kb-doc-search"
                  placeholder="搜索标题或文件名…"
                  aria-label="搜索文档"
                  value={docQuery}
                  onChange={(event) => setDocQuery(event.target.value)}
                />
                <div className="kb-doc-filters" role="group" aria-label="按状态筛选">
                  {([
                    ['all', '全部', documents.length],
                    ['ready', '已就绪', readyCount],
                    ['pending', '处理中', queuedCount + processingCount],
                    ['failed', '失败', failedCount],
                  ] as const).map(([key, label, count]) => (
                    <button
                      key={key}
                      className={`kb-doc-filter${docStatusFilter === key ? ' kb-doc-filter-active' : ''}`}
                      onClick={() => setDocStatusFilter(key)}
                    >
                      {label} {count}
                    </button>
                  ))}
                </div>
              </div>
            )}
            {loading ? (
              <div className="kb-empty">加载中…</div>
            ) : docsError ? (
              <div className="kb-error-state" role="alert">
                <strong>文档列表加载失败</strong>
                <p>{docsError}</p>
                <button className="kb-button" onClick={() => void refresh()}>重试</button>
              </div>
            ) : documents.length === 0 ? (
              <div className="kb-empty">
                {canManageSelectedKb ? '上传文档或文件夹，索引就绪后即可试检索。' : '该知识库暂无资料。'}
              </div>
            ) : filteredDocuments.length === 0 ? (
              <div className="kb-empty">没有匹配的文档，换个关键词或筛选条件试试。</div>
            ) : (
              <div className="kb-doc-list">
                {filteredDocuments.map((document) => (
                  <KnowledgeDocumentRow key={document.id} document={document}
                    selected={selectedId === document.id} canManage={canManageSelectedKb}
                    action={fileActions[document.id]} error={fileErrors[document.id]}
                    onOpen={id => void openDocument(id)} onRetry={handleRetry}
                    onReload={handleReloadSource} />
                ))}
              </div>
            )}
          </section>

          {selectedId !== null && (
            <section className="kb-panel kb-editor">
              <div className="kb-panel-title">
                <span>文档详情与校对</span>
                <button className="kb-text-button" onClick={() => setSelectedId(null)}>关闭</button>
              </div>
              {detailLoading || !detail ? (
                <div className="kb-empty">正在读取正文…</div>
              ) : (
                <>
                  <div className="kb-detail-status">
                    <span className={`kb-status kb-status-${detail.status}`}>
                      {STATUS_LABELS[detail.status]}
                    </span>
                    <span>{STATUS_DESCRIPTIONS[detail.status]}</span>
                    <span>更新于 {formatTime(detail.updated_at)}</span>
                  </div>
                  {detail.error_message && (
                    <div className="kb-error" role="alert">{detail.error_message}</div>
                  )}
                  <div className="kb-editor-grid">
                    <label className="kb-field">
                      <span className="kb-field-label">文档标题</span>
                      <input
                        className="kb-input"
                        value={title}
                        readOnly={!canManageSelectedKb}
                        onChange={(event) => setTitle(event.target.value)}
                      />
                    </label>
                    {canManageSelectedKb && (
                    <div className="kb-detail-actions">
                      <button className="kb-button" disabled={!!fileActions[detail.id] || detail.status === 'processing'} onClick={() => void handleRetry(detail.id)}>重新索引</button>
                      {detail.has_source && (
                        reloadConfirm ? (
                          <>
                            <button className="kb-button kb-button-danger" onClick={() => void handleReloadSource()} disabled={saving || !!fileActions[detail.id] || detail.status === 'processing'}>
                              确认覆盖并重载
                            </button>
                            <button className="kb-button" onClick={() => setReloadConfirm(false)}>取消</button>
                          </>
                        ) : (
                          <button className="kb-button" disabled={!!fileActions[detail.id] || detail.status === 'processing'} onClick={() => setReloadConfirm(true)}>
                            从源文件重载
                          </button>
                        )
                      )}
                      {!detail.has_source && (
                        <span className="kb-hit-index">旧文档无源文件，只能按当前清洗稿重建</span>
                      )}
                      <button className="kb-button" onClick={() => setShowRaw((value) => !value)}>
                        {showRaw ? '隐藏解析原文' : '查看解析原文'}
                      </button>
                      <button className="kb-button" onClick={() => setShowChunks((value) => !value)}>
                        {showChunks ? '隐藏片段' : `查看片段 (${detail.chunks.length})`}
                      </button>
                      {deleteConfirm ? (
                        <>
                          <button className="kb-button kb-button-danger" onClick={() => void handleDelete()} disabled={saving}>
                            确认删除
                          </button>
                          <button className="kb-button" onClick={() => setDeleteConfirm(false)}>取消</button>
                        </>
                      ) : (
                        <button className="kb-button kb-button-danger-text" onClick={() => setDeleteConfirm(true)}>
                          删除
                        </button>
                      )}
                    </div>
                    )}
                  </div>
                  {canManageSelectedKb && (
                  <div className="kb-ingest-params">
                    <div className="kb-param-head">
                      <div>
                        <div className="kb-field-label">入库与切分参数</div>
                        <span>先试跑并检查片段，再保存重建；不同文档可使用不同参数。</span>
                      </div>
                      <button className="kb-button" onClick={() => void handlePreviewIngest()} disabled={previewing}>
                        {previewing ? '切分中…' : '入库测试（不向量化）'}
                      </button>
                    </div>
                    <IngestParameterForm
                      value={parameters}
                      onChange={(value) => {
                        setParameters(value)
                        setPreview(null)
                      }}
                    />
                    <div className="kb-param-switches">
                      <label title="当前已使用完整标题路径；LLM 上下文摘要增强暂未启用">
                        <input type="checkbox" checked={parameters.contextual_enrichment} disabled />
                        LLM 上下文增强（后续可选，按片段计费）
                      </label>
                    </div>
                    <p className="kb-param-tip">
                      常规政策/手册可从 700 字、100 重叠开始；FAQ 优先试问答模式。参数没有通用最优值，请用真实问题集的 Recall@5、MRR 和误命中率比较。
                    </p>
                  </div>
                  )}

                  {preview && (
                    <div className="kb-ingest-preview">
                      <div className="kb-preview-stats">
                        <strong>{preview.chunk_count} 个预览片段</strong>
                        <span>平均 {preview.average_chars} 字</span>
                        <span>最大 {preview.max_chars} 字</span>
                        <span>重叠 {(preview.overlap_ratio * 100).toFixed(0)}%</span>
                      </div>
                      {preview.warnings.map((warning) => <div className="kb-preview-warning" key={warning}>{warning}</div>)}
                      {preview.chunks.slice(0, 30).map((chunk) => (
                        <article className="kb-chunk" key={chunk.index}>
                          <div className="kb-chunk-head"><strong>#{chunk.index}</strong><span>{chunk.section || '未分节'} · {chunk.char_count} 字</span></div>
                          <MarkdownContent content={chunk.content} className="kb-markdown" />
                        </article>
                      ))}
                      {preview.chunks.length > 30 && <div className="kb-empty">仅展示前 30 个片段，保存后可查看全部已索引片段。</div>}
                    </div>
                  )}

                  <div className="kb-metadata-panel">
                    <div className="kb-field-label">文档属性与有效范围</div>
                    <div className="kb-param-grid">
                      <label className="kb-field">自定义属性（JSON）<input className="kb-input" readOnly={!canManageSelectedKb}
                        placeholder={'{"部门":"财务部","版本":"2.0"}'} value={metadataDraft.attributes ?? ''}
                        onChange={e => setMetadataDraft({ ...metadataDraft, attributes: e.target.value })} /></label>
                      <label className="kb-field">生效日期<input type="date" className="kb-input" readOnly={!canManageSelectedKb} value={metadataDraft.valid_from ?? ''}
                        onChange={e => setMetadataDraft({ ...metadataDraft, valid_from: e.target.value })} /></label>
                      <label className="kb-field">有效至（含当日）<input type="date" className="kb-input" readOnly={!canManageSelectedKb} value={metadataDraft.valid_until ?? ''}
                        onChange={e => setMetadataDraft({ ...metadataDraft, valid_until: e.target.value })} /></label>
                    </div>
                    {canManageSelectedKb && <button className="kb-button" disabled={savingMetadata} onClick={() => void handleSaveMetadata()}>保存属性</button>}
                  </div>
                  {selectedKb && (
                    <details className="kb-metadata-panel">
                      <summary className="kb-field-label">版本与适用范围（可选）</summary>
                      <div className="kb-param-grid">
                        <label className="kb-field">
                          <span className="kb-field-label">版本</span>
                          <input className="kb-input" value={metadataDraft.game_version ?? ''} readOnly={!canManageSelectedKb} onChange={(e) => setMetadataDraft({ ...metadataDraft, game_version: e.target.value })} placeholder="如 2.5.0" />
                        </label>
                        <label className="kb-field">
                          <span className="kb-field-label">平台</span>
                          <input className="kb-input" value={metadataDraft.game_platform ?? ''} readOnly={!canManageSelectedKb} onChange={(e) => setMetadataDraft({ ...metadataDraft, game_platform: e.target.value })} placeholder="如 PC / PS5 / 移动端" />
                        </label>
                        <label className="kb-field">
                          <span className="kb-field-label">资料更新日期</span>
                          <input className="kb-input" type="date" value={metadataDraft.published_at ?? ''} readOnly={!canManageSelectedKb} onChange={(e) => setMetadataDraft({ ...metadataDraft, published_at: e.target.value })} />
                        </label>
                      </div>
                      {canManageSelectedKb && (
                        <div className="kb-metadata-actions">
                          <button className="kb-button" onClick={() => void handleSaveMetadata()} disabled={savingMetadata}>
                            {savingMetadata ? '保存中…' : '保存版本信息'}
                          </button>
                        </div>
                      )}
                    </details>
                  )}

                  {selectedKb && (
                    <details className="kb-metadata-panel">
                      <summary className="kb-field-label">来源与审核信息（可选）</summary>
                      <div className="kb-param-grid">
                        <label className="kb-field">
                          <span className="kb-field-label">资料来源</span>
                          <input className="kb-input" value={metadataDraft.medical_source ?? ''} readOnly={!canManageSelectedKb} onChange={(e) => setMetadataDraft({ ...metadataDraft, medical_source: e.target.value })} placeholder="如 发布机构 / 原始资料地址" />
                        </label>
                        <label className="kb-field">
                          <span className="kb-field-label">审核方</span>
                          <input className="kb-input" value={metadataDraft.medical_reviewer ?? ''} readOnly={!canManageSelectedKb} onChange={(e) => setMetadataDraft({ ...metadataDraft, medical_reviewer: e.target.value })} placeholder="机构、科室或人员" />
                        </label>
                        <label className="kb-field">
                          <span className="kb-field-label">审核日期</span>
                          <input className="kb-input" type="date" value={metadataDraft.medical_reviewed_at ?? ''} readOnly={!canManageSelectedKb} onChange={(e) => setMetadataDraft({ ...metadataDraft, medical_reviewed_at: e.target.value })} />
                        </label>
                      </div>
                      {canManageSelectedKb && (
                        <div className="kb-metadata-actions">
                          <button className="kb-button" onClick={() => void handleSaveMetadata()} disabled={savingMetadata}>
                            {savingMetadata ? '保存中…' : '保存审核信息'}
                          </button>
                        </div>
                      )}
                    </details>
                  )}

                  <label className="kb-field">
                    <span className="kb-field-label">
                      {canManageSelectedKb ? '清洗正文（可直接修正；保存后按上方参数重新切分和向量化）' : '清洗正文（只读，资料由知识库所有者维护）'}
                    </span>
                    <textarea
                      className="kb-textarea kb-cleaned-text"
                      value={cleanedText}
                      readOnly={!canManageSelectedKb}
                      onChange={(event) => {
                        setCleanedText(event.target.value)
                        setPreview(null)
                      }}
                    />
                  </label>
                  <div className="kb-save-row">
                    <span>{cleanedText.length} 字符 · revision {detail.revision}</span>
                    {canManageSelectedKb && (
                      <button className="kb-button kb-button-primary" onClick={() => void handleSave()} disabled={saving}>
                        {saving ? '保存中…' : '保存并重新索引'}
                      </button>
                    )}
                  </div>

                  {showRaw && (
                    <div className="kb-raw">
                      <div className="kb-field-label">解析原文（只读，用于核对清洗是否误删）</div>
                      <pre>{detail.raw_text || '无原文'}</pre>
                    </div>
                  )}
                  <div className="kb-audit">
                    <div className="kb-field-label">最近操作记录</div>
                    {auditLogs.filter((log) => log.document_id === detail.id).slice(0, 8).map((log, index) => (
                      <div className="kb-audit-row" key={`${log.created_at}-${log.action}-${index}`}>
                        <strong>{log.action}</strong>
                        <span>{log.detail}</span>
                        <time>{formatTime(log.created_at)}</time>
                      </div>
                    ))}
                    {auditLogs.every((log) => log.document_id !== detail.id) && (
                      <span className="kb-hit-index">暂无操作记录</span>
                    )}
                  </div>

                  {showChunks && (
                    <div className="kb-chunks">
                      <div className="kb-field-label">当前已索引片段</div>
                      {detail.chunks.length === 0 ? <div className="kb-empty">暂无片段</div> : detail.chunks.map((chunk) => (
                        <article className="kb-chunk" key={chunk.chunk_index}>
                          <div className="kb-chunk-head"><strong>#{chunk.chunk_index}</strong><span>{chunk.section || '未分节'}</span></div>
                          <MarkdownContent content={chunk.content} className="kb-markdown" />
                        </article>
                      ))}
                    </div>
                  )}
                </>
              )}
            </section>
          )}

          </>}
          {view === 'settings' && <>
          {canManageSelectedKb && (
          <section className="kb-panel kb-upload-settings">
            <div className="kb-panel-title">
              <span>入库设置</span>
              <span className="kb-panel-subtitle">新上传文档的默认切分方式</span>
            </div>
            <p className="kb-param-tip">
              已预置实测推荐的切片参数，一般无需调整；需要时展开修改，保存后作为后续新文档的默认值，不会重建已有文档。
            </p>
            <details className="kb-advanced-settings">
              <summary>切片参数（推荐预设，一般无需修改）</summary>
              <IngestParameterForm value={uploadParameters} onChange={setUploadParameters} />
            </details>
            <div className="kb-default-actions">
              <span>
                当前：{uploadParameters.chunk_size} 字 / 重叠 {uploadParameters.chunk_overlap} 字 / H{uploadParameters.heading_level}
                {uploadParameters.faq_mode ? ' / FAQ' : ''}
              </span>
              <button className="kb-button kb-button-primary" onClick={() => void handleSaveDefaults()} disabled={savingDefaults}>
                {savingDefaults ? '保存中…' : '保存为新文档默认值'}
              </button>
            </div>
          </section>
          )}

          <section className="kb-panel kb-rag-settings">
            <div className="kb-panel-title">
              <span>检索与图谱设置</span>
              <span className="kb-panel-subtitle">当前用户配置 · 保存后下一次检索立即生效</span>
            </div>

            <div className="kb-runtime-info">
              <span>Embedding：{runtimeInfo?.embedding_model || '读取中…'}</span>
              <span>维度：{runtimeInfo?.embedding_dimensions ?? '-'}</span>
              <span className={runtimeInfo?.embedding_configured ? 'kb-green' : 'kb-red'}>
                {runtimeInfo ? (runtimeInfo.embedding_configured ? '已配置' : '未配置') : ''}
              </span>
              <span>Rerank：{runtimeInfo?.rerank_model || ragSettings.rerank_model || '—'}</span>
              <span className={rerankUnavailable ? 'kb-warning-text' : 'kb-green'}>
                {runtimeInfo
                  ? rerankUnavailable
                    ? '未配置（自动回退 RRF）'
                    : rerankConfigured
                      ? '已配置'
                      : ragSettings.rerank_enabled ? '' : '已关闭'
                  : ''}
              </span>
              <span>模型、维度和 API Key 由环境变量管理，不在页面回显或修改</span>
            </div>

            <div className={`kb-settings-banner${rerankUnavailable || !ragSettings.rerank_enabled ? ' kb-settings-banner-warn' : ''}`}>
              {rerankUnavailable ? (
                <>
                  ⚠ Rerank 精排服务端未配置独立端点（Ollama 不支持 /rerank），检索会自动按 RRF 排序，不影响使用。
                  向量 + 关键词混合召回、自适应召回、父子上下文默认开启；图谱召回{ragSettings.graph_enabled ? '已开启' : '默认关闭，可按需开启'}。
                  参数为实测标定预设值，<strong>无需日常调整</strong>。
                </>
              ) : !ragSettings.rerank_enabled ? (
                <>
                  ⚠ Rerank 精排已手动关闭，检索按混合召回 + RRF 排序。其余主链路能力与推荐参数保持不变，
                  <strong>无需日常调整</strong>。
                </>
              ) : (
                <>
                  ✓ 检索主链路已就绪：向量 + 关键词混合召回、RRF 融合、自适应召回、父子上下文
                  {ragSettings.graph_enabled ? '、图谱召回' : ''}，Rerank 精排{rerankConfigured ? '已配置' : '按服务端配置生效'}。
                  参数均为实测标定的推荐预设值，<strong>无需日常调整</strong>；只有排查具体检索问题时才需要改动，改完立即生效、可随时改回默认。
                </>
              )}
            </div>

            <div className="kb-settings-group">
              <div className="kb-settings-group-title">通用上下文策略</div>
              <div className="kb-switch-grid">
                <label><input type="checkbox" checked={ragSettings.knowledge_enabled} onChange={(e) => setRagSettings({ ...ragSettings, knowledge_enabled: e.target.checked })} />启用知识库检索</label>
                <label><input type="checkbox" checked={ragSettings.adaptive_retrieval_enabled} onChange={(e) => setRagSettings({ ...ragSettings, adaptive_retrieval_enabled: e.target.checked })} />对比/多实体问题自适应召回与覆盖</label>
                <label><input type="checkbox" checked={ragSettings.parent_child_enabled} onChange={(e) => setRagSettings({ ...ragSettings, parent_child_enabled: e.target.checked })} />父子检索：命中片段所在文档补充整篇或章节后再交给模型</label>
              </div>
              <details className="kb-advanced-settings">
                <summary>高级参数（推荐预设，一般无需修改）</summary>
                <div className="kb-param-grid">
                  {FINAL_NUMBER_FIELDS.map((field) => (
                    <label className="kb-field" key={field.key} title={field.hint}>
                      <span className="kb-field-label">{field.label}</span>
                      <input
                        className="kb-input"
                        type="number"
                        min={field.min}
                        max={field.max}
                        step={field.step ?? 1}
                        value={ragSettings[field.key]}
                        onChange={(e) => updateRagNumber(field.key, e.target.value)}
                      />
                      <span className="kb-field-hint">{field.hint}</span>
                    </label>
                  ))}
                </div>
              </details>
              <details className="kb-advanced-settings">
                <summary>召回通道参数（通常保持默认）</summary>
                <div className="kb-switch-grid">
                  <label><input type="checkbox" checked={ragSettings.hybrid_enabled} onChange={(e) => setRagSettings({ ...ragSettings, hybrid_enabled: e.target.checked })} />关键词召回</label>
                  <label>
                    <input
                      type="checkbox"
                      checked={ragSettings.vector_recall_threshold_enabled}
                      onChange={(e) => setRagSettings({ ...ragSettings, vector_recall_threshold_enabled: e.target.checked })}
                    />
                    启用向量召回前宽松阈值
                  </label>
                </div>
                <div className="kb-param-grid">
                  {RECALL_NUMBER_FIELDS.map((field) => (
                    <label className="kb-field" key={field.key} title={field.hint}>
                      <span className="kb-field-label">{field.label}</span>
                      <input
                        className="kb-input"
                        type="number"
                        min={field.min}
                        max={field.max}
                        step={field.step ?? 1}
                        value={ragSettings[field.key]}
                        disabled={field.key === 'vector_recall_min_similarity' && !ragSettings.vector_recall_threshold_enabled}
                        onChange={(e) => updateRagNumber(field.key, e.target.value)}
                      />
                      <span className="kb-field-hint">{field.hint}</span>
                    </label>
                  ))}
                </div>
              </details>
            </div>

            <div className="kb-settings-group">
              <div className="kb-settings-group-title">Rerank 精排</div>
              <div className="kb-switch-grid">
                <label><input type="checkbox" checked={ragSettings.rerank_enabled} onChange={(e) => setRagSettings({ ...ragSettings, rerank_enabled: e.target.checked })} />启用 rerank；失败时保留 RRF 顺序</label>
              </div>
              <details className="kb-advanced-settings">
                <summary>Rerank 服务参数（服务端地址由环境变量提供，一般无需修改）</summary>
                <div className="kb-param-grid">
                {RERANK_NUMBER_FIELDS.map((field) => (
                  <label className="kb-field" key={field.key} title={field.hint}>
                    <span className="kb-field-label">{field.label}</span>
                    <input
                      className="kb-input"
                      type="number"
                      min={field.min}
                      max={field.max}
                      step={field.step ?? 1}
                      value={ragSettings[field.key]}
                      onChange={(e) => updateRagNumber(field.key, e.target.value)}
                    />
                    <span className="kb-field-hint">{field.hint}</span>
                  </label>
                ))}
                <label className="kb-field">
                  <span className="kb-field-label">Rerank 模型</span>
                  <input className="kb-input" value={ragSettings.rerank_model} onChange={(e) => setRagSettings({ ...ragSettings, rerank_model: e.target.value })} />
                  <span className="kb-field-hint">如 BAAI/bge-reranker-v2-m3，需与服务端接口兼容</span>
                </label>
                <label className="kb-field">
                  <span className="kb-field-label">Rerank 地址（可留空）</span>
                  <input className="kb-input" value={ragSettings.rerank_base_url} placeholder="留空复用 Embedding 地址" onChange={(e) => setRagSettings({ ...ragSettings, rerank_base_url: e.target.value })} />
                  <span className="kb-field-hint">只填到 /v1，不包含 /rerank；密钥复用后端环境变量</span>
                </label>
                <label className="kb-field">
                  <span className="kb-field-label">超时（秒）</span>
                  <input className="kb-input" type="number" min={1} max={120} value={ragSettings.rerank_timeout} onChange={(e) => setRagSettings({ ...ragSettings, rerank_timeout: Number(e.target.value) })} />
                  <span className="kb-field-hint">超时或接口异常不会阻断聊天</span>
                </label>
                </div>
              </details>
            </div>

            <div className="kb-settings-group">
              <div className="kb-settings-group-title">知识图谱索引</div>
              {selectedKb && canManageSelectedKb && <label className="kb-field">本库建图方式（选择后立即保存，下次索引生效）
                <select className="kb-input" value={selectedKb.graph_mode || 'inherit'} onChange={async e => {
                  try {
                    const updated = await updateKnowledgeBase(userId, selectedKb.id, { graph_mode: e.target.value as KnowledgeBase['graph_mode'] })
                    setBases(items => items.map(b => b.id === updated.id ? updated : b))
                  } catch (err) { setError(errorMessage(err)) }
                }}>
                  <option value="inherit">使用所有者默认设置</option><option value="off">关闭</option>
                  <option value="local">本地共现</option><option value="llm">模型抽取（可能收费）</option>
                </select>
              </label>}
              <div className="kb-switch-grid">
                <label><input type="checkbox" checked={ragSettings.graph_enabled} onChange={(e) => setRagSettings({ ...ragSettings, graph_enabled: e.target.checked })} />启用图谱召回与索引</label>
                <label><input type="checkbox" disabled={!ragSettings.graph_enabled} checked={ragSettings.graph_llm_enabled} onChange={(e) => setRagSettings({ ...ragSettings, graph_llm_enabled: e.target.checked })} />索引时使用 LLM 抽取实体关系</label>
              </div>
              <details className="kb-advanced-settings">
                <summary>图谱参数（一般无需修改）</summary>
                <div className="kb-param-grid">
                  {GRAPH_NUMBER_FIELDS.map((field) => (
                    <label className="kb-field" key={field.key} title={field.hint}>
                      <span className="kb-field-label">{field.label}</span>
                      <input className="kb-input" type="number" min={field.min} max={field.max} step={field.step ?? 1} value={ragSettings[field.key]} onChange={(e) => updateRagNumber(field.key, e.target.value)} />
                      <span className="kb-field-hint">{field.hint}</span>
                    </label>
                  ))}
                </div>
              </details>
              <p className="kb-param-tip">启用图谱后默认使用本地共现。开启 LLM 抽取会产生额外费用。修改这里不会自动重建已有文档，可对文档点击"重新索引"或运行图谱回填命令。</p>
            </div>

            <details className="kb-advanced-settings">
              <summary>上传限制（一般保持默认）</summary>
              <div className="kb-param-grid">
                {UPLOAD_NUMBER_FIELDS.map((field) => (
                  <label className="kb-field" key={field.key} title={field.hint}>
                    <span className="kb-field-label">{field.label}</span>
                    <input className="kb-input" type="number" min={field.min} max={field.max} value={ragSettings[field.key]} onChange={(e) => updateRagNumber(field.key, e.target.value)} />
                    <span className="kb-field-hint">{field.hint}</span>
                  </label>
                ))}
              </div>
            </details>

            <div className="kb-save-row kb-rag-save-row">
              <span>配置改动后自动保存（防抖 1 秒），下一次检索立即生效；图谱索引按知识库所有者配置执行</span>
              <span
                className={`kb-autosave-status${ragSaveState === 'saved' ? ' kb-autosave-saved' : ragSaveState === 'failed' || ragSaveState === 'invalid' ? ' kb-autosave-failed' : ''}`}
              >
                {ragSaveState === 'invalid' || ragSaveState === 'failed'
                  ? ragSaveDetail
                  : ragSaveState === 'saving'
                    ? '保存中…'
                    : ragSaveState === 'saved'
                      ? '已自动保存'
                      : ''}
              </span>
            </div>
          </section>

          </>}
          {view === 'test' && <section className="kb-panel kb-search">
            <div className="kb-panel-title"><span>检索测试</span></div>
            {(!readyCount || !selectedKb?.enabled) && <p className="kb-error" role="status">请先启用知识库并等待至少一份文档就绪。</p>}
            <label className="kb-field-label">真实用户问题</label>
            <textarea
              className="kb-textarea kb-search-input"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="用平时用户会问的方式输入，例如：签收后七天还能退货吗？运费谁承担？"
              rows={3}
            />
            <div className="kb-query-chips">
              <span>试试：</span>
              {QUERY_EXAMPLES.map((example) => (
                <button key={example} className="kb-query-chip" onClick={() => setQuery(example)}>
                  {example}
                </button>
              ))}
            </div>
            <div className="kb-search-options-row">
              <button
                className="kb-button kb-button-primary"
                onClick={() => void handleSearch()}
                disabled={searching || !query.trim() || !selectedKb?.enabled || !readyCount}
              >
                {searching ? '检索中…' : '测试检索'}
              </button>
              <span className="kb-param-tip">结果会展示召回通道、相似度与重排分数，勾选片段即可生成测评标注。</span>
            </div>
            <details className="kb-advanced-settings">
              <summary>调参诊断（可选，默认使用系统策略）</summary>
              <div className="kb-search-options">
                <label>
                  本次最大条数
                  <input
                    className="kb-input"
                    type="number"
                    min={1}
                    max={50}
                    value={topK}
                    placeholder="默认 8"
                    onChange={(event) => setTopK(event.target.value)}
                  />
                </label>
                <label>
                  临时向量阈值
                  <input
                    className="kb-input"
                    value={similarity}
                    onChange={(event) => setSimilarity(event.target.value)}
                    placeholder="留空走系统策略"
                  />
                </label>
                <label>
                  临时 Rerank 分
                  <input
                    className="kb-input"
                    value={rerankScore}
                    onChange={(event) => setRerankScore(event.target.value)}
                    placeholder="留空走系统策略"
                  />
                </label>
                <label className="kb-search-plan-toggle">
                  <input
                    type="checkbox"
                    checked={useLLMQueryPlan}
                    onChange={(event) => setUseLLMQueryPlan(event.target.checked)}
                    disabled={searching}
                  />
                  LLM 查询计划
                </label>
              </div>
              <p className="kb-param-tip">这里的条数、向量阈值和 Rerank 分数仅用于本次诊断，不会保存为正式聊天配置；正式默认值在"入库与检索设置"中。</p>
            </details>

            {searchResult && (
              <div className="kb-search-result" ref={searchResultRef}>
                <div className="kb-sample-actions">
                  <strong>标注题目 · {testedQuery}</strong>
                  <button className="kb-button" disabled={['error','disabled'].includes(searchResult.status)} onClick={() => markSample()}>{samples[testedQuery]?.length === 0 ? '已标注无答案' : '标为库中无答案'}</button>
                  <button className="kb-button" onClick={() => setView('eval')}>测评草稿 ({Object.keys(samples).length}) →</button>
                </div>
                <div className="kb-search-summary">
                  {searchResult.status === 'hits'
                    ? `命中 ${searchResult.chunks.length} 个相关片段`
                    : searchResult.status === 'no_match'
                      ? '没有足够相关的片段'
                      : searchResult.status === 'empty'
                        ? '未返回片段'
                        : searchResult.status === 'disabled'
                          ? '知识库检索未启用'
                          : searchResult.status === 'error'
                            ? '检索出错'
                            : `状态：${searchResult.status}`}
                  {' · '}最多返回 {searchResult.top_k} 条 · 向量阈值 {typeof searchResult.min_similarity === 'number' ? searchResult.min_similarity.toFixed(2) : '系统默认'} · 模型 {searchResult.query_embedding_model || '未配置'}
                </div>
                {searchResult.error && (
                  <div className="kb-search-error" role="alert">
                    检索失败：{searchResult.error}
                  </div>
                )}
                {searchResult.pipeline && (
                  <div className="kb-pipeline">
                    <span>向量 {searchResult.pipeline.vector_candidates}</span>
                    <span>关键词 {searchResult.pipeline.keyword_candidates}</span>
                    <span>图谱 {searchResult.pipeline.graph_candidates}</span>
                    <span>RRF 去重 {searchResult.pipeline.fused_candidates}</span>
                    {Array.isArray(searchResult.pipeline.adaptive_queries) && searchResult.pipeline.adaptive_queries.length > 0 && (
                      <span>自适应子查询 {searchResult.pipeline.adaptive_queries.length}</span>
                    )}
                    <span>
                      rerank {searchResult.pipeline.rerank_applied
                        ? searchResult.query_plan?.applied
                          ? `已完成（各查询合计 ${searchResult.pipeline.rerank_candidates} 候选，合并后 ${searchResult.chunks.length}）`
                          : `已完成（${searchResult.pipeline.rerank_candidates} 进 ${searchResult.chunks.length}）`
                        : searchResult.pipeline.rerank_enabled
                          ? (/not configured/i.test(searchResult.pipeline.rerank_error || '') ? '未配置，保留 RRF 顺序' : '未完成，保留 RRF 顺序')
                          : '未启用'}
                    </span>
                    {searchResult.pipeline.rerank_error && (
                      <span
                        className={/not configured|404|page not found|not found/i.test(searchResult.pipeline.rerank_error) ? 'kb-pipeline-note' : 'kb-pipeline-error'}
                        title={searchResult.pipeline.rerank_error}
                      >
                        {rerankErrorText(searchResult.pipeline.rerank_error)}
                      </span>
                    )}
                  </div>
                )}
                {searchResult.query_plan && <QueryPlanPanel plan={searchResult.query_plan} />}
                {searchResult.trace && (
                  <RetrievalTracePanel
                    trace={searchResult.trace}
                    mergedPlan={searchResult.query_plan?.applied === true}
                  />
                )}
                {searchResult.chunks.length === 0 ? (
                  searchResult.status === 'error' ? (
                    <div className="kb-empty">检索未完成，请先根据上方错误检查 Embedding/Rerank 凭证、网络或服务日志。</div>
                  ) : (
                    <div className="kb-empty">没有达到阈值的片段，可降低阈值或补充资料。</div>
                  )
                ) : searchResult.chunks.map((chunk, index) => (
                  <article className="kb-hit" key={`${chunk.document_path}-${chunk.chunk_index}-${index}`}>
                    <div className="kb-hit-head">
                      <label><input type="checkbox" checked={samples[testedQuery]?.includes?.(chunk.document_id + ':' + chunk.chunk_index) ?? false}
                        onChange={() => markSample(chunk.document_id + ':' + chunk.chunk_index)} /> 相关证据 · [{index + 1}] {chunk.source}</label>
                      <strong>相似度 {(chunk.score * 100).toFixed(1)}%</strong>
                    </div>
                    <MarkdownContent content={chunk.content} className="kb-markdown" />
                    <span className="kb-hit-index">
                      {(chunk.recall_channels?.length
                        ? chunk.recall_channels
                        : [chunk.match_type === 'hybrid' ? 'vector' : chunk.match_type]
                      ).map((channel) => (
                        channel === 'vector' ? '向量' : channel === 'keyword' ? '关键词' : '图谱'
                      )).join(' + ')}
                      {' · '}RRF {chunk.rrf_score.toFixed(4)}
                      {chunk.rerank_score != null ? ` · 重排 ${chunk.rerank_score.toFixed(4)}` : ''}
                      {chunk.game_version ? ` · 版本 ${chunk.game_version}` : ''}
                      {chunk.game_platform ? ` · ${chunk.game_platform}` : ''}
                      {chunk.published_at ? ` · 更新 ${chunk.published_at}` : ''}
                      {chunk.medical_source ? ` · 来源 ${chunk.medical_source}` : ''}
                      {chunk.medical_reviewer ? ` · 审核 ${chunk.medical_reviewer}` : ''}
                      {chunk.medical_reviewed_at ? ` · 审核日期 ${chunk.medical_reviewed_at}` : ''}
                      {` · chunk=${chunk.chunk_index} · ${chunk.document_path}`}
                    </span>
                  </article>
                ))}
              </div>
            )}
          </section>}
        </div>

        {/* 测评模块 */}
        {selectedKbId && view === 'eval' && (
          <EvaluationSection
            samples={samples}
            onRemove={q => setSamples(prev => { const copy = { ...prev }; delete copy[q]; return copy })}
            onSaved={() => setSamples({})}
            canRun={!!selectedKb?.enabled && readyCount > 0}
            onTest={q => { setSearchResult(null); setQuery(q); setView('test') }}
            key={selectedKbId}
            userId={user?.id ?? 'local'}
            knowledgeBaseId={selectedKbId}
            knowledgeBaseName={selectedKb?.name ?? ''}
          />
        )}
      </main>
    </div>
  )
}
