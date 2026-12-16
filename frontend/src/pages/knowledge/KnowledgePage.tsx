/** 知识库管理台：上传资料、校对清洗稿、跟踪索引、管理片段和测试召回。 */
import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'

import { ApiError } from '@/services/http'
import {
  deleteKnowledgeDocument,
  getIngestDefaults,
  getKnowledgeDocument,
  listKnowledgeAuditLogs,
  listKnowledgeDocuments,
  previewDocumentIngest,
  reloadKnowledgeSource,
  retryKnowledgeDocument,
  saveIngestDefaults,
  testKnowledgeRetrieval,
  updateKnowledgeDocument,
  uploadKnowledgeDocuments,
} from '@/services/knowledge'
import { IngestParameterForm } from '@/pages/knowledge/IngestParameterForm'
import type {
  KnowledgeDocument,
  KnowledgeDocumentDetail,
  KnowledgeDocumentStatus,
  KnowledgeAuditLog,
  IngestParameters,
  IngestPreviewResult,
  KnowledgeSearchResult,
} from '@/types/knowledge'

const STATUS_LABELS: Record<KnowledgeDocumentStatus, string> = {
  queued: '等待索引',
  processing: '索引中',
  ready: '已就绪',
  failed: '处理失败',
}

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

export function KnowledgePage() {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [documents, setDocuments] = useState<KnowledgeDocument[]>([])
  const [loading, setLoading] = useState(true)
  const [uploading, setUploading] = useState(false)
  const [showIngestDefaults, setShowIngestDefaults] = useState(false)
  const [uploadParameters, setUploadParameters] = useState<IngestParameters>({
    chunk_size: 700,
    chunk_overlap: 100,
    min_chunk_chars: 80,
    heading_level: 6,
    faq_mode: false,
    contextual_enrichment: false,
  })
  const [savingDefaults, setSavingDefaults] = useState(false)
  const [reloadConfirm, setReloadConfirm] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [rejected, setRejected] = useState<string[]>([])

  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [detail, setDetail] = useState<KnowledgeDocumentDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)
  const [title, setTitle] = useState('')
  const [cleanedText, setCleanedText] = useState('')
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

  const [query, setQuery] = useState('')
  const [topK, setTopK] = useState(5)
  const [similarity, setSimilarity] = useState('0.60')
  const [searching, setSearching] = useState(false)
  const [searchResult, setSearchResult] = useState<KnowledgeSearchResult | null>(null)

  const refresh = useCallback(async (silent = false) => {
    if (!silent) setLoading(true)
    try {
      const [result, logs] = await Promise.all([
        listKnowledgeDocuments(),
        listKnowledgeAuditLogs().catch(() => []),
      ])
      setDocuments(result.items)
      setAuditLogs(logs)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      if (!silent) setLoading(false)
    }
  }, [])

  useEffect(() => {
    void refresh()
    void getIngestDefaults().then(setUploadParameters).catch(() => undefined)
  }, [refresh])

  const hasProcessing = documents.some(
    (item) => item.status === 'queued' || item.status === 'processing',
  )

  useEffect(() => {
    if (!hasProcessing) return
    const timer = window.setInterval(() => void refresh(true), 2000)
    return () => window.clearInterval(timer)
  }, [hasProcessing, refresh])

  const openDocument = useCallback(async (documentId: number) => {
    setSelectedId(documentId)
    setDetail(null)
    setShowRaw(false)
    setShowChunks(false)
    setReloadConfirm(false)
    setDeleteConfirm(false)
    setDetailLoading(true)
    try {
      const result = await getKnowledgeDocument(documentId)
      setDetail(result)
      setTitle(result.title)
      setCleanedText(result.cleaned_text)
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
  }, [])

  useEffect(() => {
    if (selectedId === null || !hasProcessing) return
    if (detail && detail.id !== selectedId) return
    if (detail?.status === 'ready' || detail?.status === 'failed') return
    const timer = window.setInterval(() => {
      void getKnowledgeDocument(selectedId).then(setDetail).catch(() => undefined)
    }, 2000)
    return () => window.clearInterval(timer)
  }, [selectedId, hasProcessing, detail])

  useEffect(() => {
    const documentId = Number(searchParams.get('document'))
    if (Number.isInteger(documentId) && documentId > 0) {
      void openDocument(documentId)
    }
  }, [searchParams, openDocument])

  async function handleUpload(files: FileList | null) {
    if (!files?.length) return
    setUploading(true)
    setError('')
    setNotice('')
    setRejected([])
    try {
      const result = await uploadKnowledgeDocuments(
        Array.from(files),
        uploadParameters,
      )
      setNotice(`已受理 ${result.accepted} 份资料，正在后台建立索引`)
      setRejected(result.rejected.map((item) => `${item.filename}：${item.error}`))
      await refresh(true)
      if (result.items[0]) await openDocument(result.items[0].id)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setUploading(false)
      if (fileInputRef.current) fileInputRef.current.value = ''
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
      setUploadParameters(await saveIngestDefaults(uploadParameters))
      setNotice('已保存为新上传文档的默认入库参数；已有文档不受影响')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSavingDefaults(false)
    }
  }

  async function handleReloadSource() {
    if (selectedId === null) return
    setSaving(true)
    setError('')
    try {
      await reloadKnowledgeSource(selectedId)
      const detail = await getKnowledgeDocument(selectedId)
      setDetail(detail)
      setTitle(detail.title)
      setCleanedText(detail.cleaned_text)
      setParameters({
        chunk_size: detail.chunk_size,
        chunk_overlap: detail.chunk_overlap,
        min_chunk_chars: detail.min_chunk_chars,
        heading_level: detail.heading_level,
        faq_mode: detail.faq_mode,
        contextual_enrichment: detail.contextual_enrichment,
      })
      setReloadConfirm(false)
      setNotice('已从数据库源文件重新解析，并按当前参数重建索引')
      await refresh(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function handlePreviewIngest() {
    if (selectedId === null) return
    setPreviewing(true)
    setError('')
    try {
      setPreview(
        await previewDocumentIngest(selectedId, cleanedText, parameters),
      )
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setPreviewing(false)
    }
  }

  async function handleRetry(documentId: number) {
    setError('')
    try {
      const updated = await retryKnowledgeDocument(documentId)
      setDetail((current) => current?.id === documentId ? { ...current, ...updated } : current)
      setNotice('已重新加入索引队列')
      await refresh(true)
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  async function handleDelete() {
    if (selectedId === null) return
    setSaving(true)
    try {
      await deleteKnowledgeDocument(selectedId)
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
      setSearchResult(await testKnowledgeRetrieval(query.trim(), topK, threshold))
    } catch (err) {
      setError(err instanceof Error ? err.message : '检索失败')
    } finally {
      setSearching(false)
    }
  }

  const readyCount = documents.filter((item) => item.status === 'ready').length
  const failedCount = documents.filter((item) => item.status === 'failed').length

  return (
    <div className="kb-root">
      <div className="hub-header">
        <button className="hub-back" onClick={() => navigate('/hub')}>←</button>
        <span className="hub-title">知识库</span>
        <span className="kb-header-hint">共享资料 · 客服问答唯一业务依据</span>
      </div>

      <main className="kb-content">
        <section className="kb-summary">
          <div><strong>{documents.length}</strong><span>全部文档</span></div>
          <div><strong className="kb-green">{readyCount}</strong><span>已就绪</span></div>
          <div><strong className={failedCount ? 'kb-red' : ''}>{failedCount}</strong><span>失败待处理</span></div>
          <button
            className="kb-button"
            onClick={() => setShowIngestDefaults((value) => !value)}
          >
            入库设置
          </button>
          <button
            className="kb-button kb-button-primary"
            onClick={() => fileInputRef.current?.click()}
            disabled={uploading}
          >
            {uploading ? '解析中…' : '上传资料'}
          </button>
          <input
            ref={fileInputRef}
            type="file"
            multiple
            accept=".md,.markdown,.txt,.pdf,.docx"
            hidden
            onChange={(event) => void handleUpload(event.target.files)}
          />
        </section>

        {showIngestDefaults && (
          <section className="kb-panel kb-upload-settings">
            <div className="kb-panel-title">
              <span>新文档入库默认参数</span>
              <button className="kb-text-button" onClick={() => setShowIngestDefaults(false)}>收起</button>
            </div>
            <p className="kb-param-tip">
              对接下来选择的上传文件生效；保存后作为后续新文档默认值。不会重建或覆盖已有文档。原始文件会备份到数据库，可在详情中从源文件重新解析。
            </p>
            <IngestParameterForm value={uploadParameters} onChange={(value) => {
              setUploadParameters(value)
            }} />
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

        <p className="kb-format-hint">
          支持 Markdown、TXT、PDF、Word，单文件上限由后端配置；扫描版 PDF 需先 OCR。上传即备份源文件。
        </p>

        {notice && <div className="kb-notice">{notice}</div>}
        {error && <div className="kb-error">{error}</div>}
        {rejected.length > 0 && (
          <div className="kb-error">
            {rejected.map((item) => <div key={item}>{item}</div>)}
          </div>
        )}

        <div className="kb-layout">
          <section className="kb-panel kb-documents">
            <div className="kb-panel-title">
              <span>资料列表</span>
              <button className="kb-text-button" onClick={() => void refresh()}>刷新</button>
            </div>
            {loading ? (
              <div className="kb-empty">加载中…</div>
            ) : documents.length === 0 ? (
              <div className="kb-empty">
                还没有资料。上传售后政策、产品说明或 FAQ 后即可检索。
              </div>
            ) : (
              <div className="kb-doc-list">
                {documents.map((document) => (
                  <button
                    key={document.id}
                    className={`kb-doc-item${selectedId === document.id ? ' kb-doc-active' : ''}`}
                    onClick={() => void openDocument(document.id)}
                  >
                    <span className="kb-doc-main">
                      <span className="kb-doc-title">{document.title}</span>
                      <span className="kb-doc-path">{document.path}</span>
                    </span>
                    <span className="kb-doc-meta">
                      <span className={`kb-status kb-status-${document.status}`}>
                        {STATUS_LABELS[document.status]}
                      </span>
                      <span>{document.chunk_count} 片段</span>
                    </span>
                  </button>
                ))}
              </div>
            )}
          </section>

          <section className="kb-panel kb-search">
            <div className="kb-panel-title"><span>检索测试</span></div>
            <label className="kb-field-label">真实用户问题</label>
            <textarea
              className="kb-textarea kb-search-input"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="例如：签收后七天还能退货吗？运费谁承担？"
              rows={3}
            />
            <div className="kb-search-options">
              <label>
                Top K
                <input
                  className="kb-input"
                  type="number"
                  min={1}
                  max={20}
                  value={topK}
                  onChange={(event) => setTopK(Number(event.target.value))}
                />
              </label>
              <label>
                最低相似度
                <input
                  className="kb-input"
                  value={similarity}
                  onChange={(event) => setSimilarity(event.target.value)}
                  placeholder="0.60"
                />
              </label>
              <button
                className="kb-button kb-button-primary"
                onClick={() => void handleSearch()}
                disabled={searching || !query.trim()}
              >
                {searching ? '检索中…' : '测试检索'}
              </button>
            </div>

            {searchResult && (
              <div className="kb-search-result">
                <div className="kb-search-summary">
                  状态：{searchResult.status} · 阈值 {searchResult.min_similarity.toFixed(2)} · 模型 {searchResult.query_embedding_model || '未配置'}
                </div>
                {searchResult.chunks.length === 0 ? (
                  <div className="kb-empty">没有达到阈值的片段，可降低阈值或补充资料。</div>
                ) : searchResult.chunks.map((chunk, index) => (
                  <article className="kb-hit" key={`${chunk.document_path}-${chunk.chunk_index}-${index}`}>
                    <div className="kb-hit-head">
                      <span>[{index + 1}] {chunk.source}</span>
                      <strong>{(chunk.score * 100).toFixed(1)}%</strong>
                    </div>
                    <p>{chunk.content}</p>
                    <span className="kb-hit-index">
                      {chunk.match_type === 'hybrid' ? '语义 + 关键词' : chunk.match_type === 'keyword' ? '关键词精确匹配' : '语义匹配'}
                      {' · '}RRF {chunk.rrf_score.toFixed(4)}
                      {chunk.rerank_score != null ? ` · 重排 ${chunk.rerank_score.toFixed(4)}` : ''}
                      {` · chunk=${chunk.chunk_index} · ${chunk.document_path}`}
                    </span>
                  </article>
                ))}
              </div>
            )}
          </section>
        </div>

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
                  <div className="kb-error">{detail.error_message}</div>
                )}
                <div className="kb-editor-grid">
                  <label className="kb-field">
                    <span className="kb-field-label">文档标题</span>
                    <input className="kb-input" value={title} onChange={(event) => setTitle(event.target.value)} />
                  </label>
                  <div className="kb-detail-actions">
                    <button className="kb-button" onClick={() => void handleRetry(detail.id)}>重新索引</button>
                    {detail.has_source && (
                      reloadConfirm ? (
                        <>
                          <button className="kb-button kb-button-danger" onClick={() => void handleReloadSource()} disabled={saving}>
                            确认覆盖并重载
                          </button>
                          <button className="kb-button" onClick={() => setReloadConfirm(false)}>取消</button>
                        </>
                      ) : (
                        <button className="kb-button" onClick={() => setReloadConfirm(true)}>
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
                </div>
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
                        <div><strong>#{chunk.index}</strong><span>{chunk.section || '未分节'} · {chunk.char_count} 字</span></div>
                        <p>{chunk.content}</p>
                      </article>
                    ))}
                    {preview.chunks.length > 30 && <div className="kb-empty">仅展示前 30 个片段，保存后可查看全部已索引片段。</div>}
                  </div>
                )}

                <label className="kb-field">
                  <span className="kb-field-label">清洗正文（可直接修正；保存后按上方参数重新切分和向量化）</span>
                  <textarea
                    className="kb-textarea kb-cleaned-text"
                    value={cleanedText}
                    onChange={(event) => {
                      setCleanedText(event.target.value)
                      setPreview(null)
                    }}
                  />
                </label>
                <div className="kb-save-row">
                  <span>{cleanedText.length} 字符 · revision {detail.revision}</span>
                  <button className="kb-button kb-button-primary" onClick={() => void handleSave()} disabled={saving}>
                    {saving ? '保存中…' : '保存并重新索引'}
                  </button>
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
                        <div><strong>#{chunk.chunk_index}</strong><span>{chunk.section || '未分节'}</span></div>
                        <p>{chunk.content}</p>
                      </article>
                    ))}
                  </div>
                )}
              </>
            )}
          </section>
        )}
      </main>
    </div>
  )
}
