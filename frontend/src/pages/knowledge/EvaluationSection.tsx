/** 知识库测评模块 - 集成到知识库页面底部 */
import { useState, useEffect, useCallback, useRef } from 'react'
import type {
  EvaluationDataset,
  EvaluationRun,
} from '@/types/evaluation'
import {
  uploadEvaluationDataset,
  listEvaluationDatasets,
  deleteEvaluationDataset,
  createEvaluationRun,
  listEvaluationRuns,
  getEvaluationRun,
  cancelEvaluationRun,
  deleteEvaluationRun,
  downloadEvaluationDataset,
} from '@/services/evaluation'

interface EvaluationSectionProps {
  userId: string
  knowledgeBaseId: number | null
  knowledgeBaseName: string
  samples: Record<string, string[]>
  onRemove: (q: string) => void
  onTest: (q: string) => void
  onSaved: () => void
  canRun: boolean
}

function formatNumber(value: number | null | undefined, decimals = 3): string {
  return typeof value === 'number' && Number.isFinite(value) ? value.toFixed(decimals) : '—'
}

function formatPercent(value: number | null | undefined): string {
  return typeof value === 'number' && Number.isFinite(value) ? (value * 100).toFixed(1) + '%' : '—'
}

export function EvaluationSection({ userId, knowledgeBaseId, knowledgeBaseName, samples, onTest, onRemove, onSaved, canRun }: EvaluationSectionProps) {
  const fileInputRef = useRef<HTMLInputElement>(null)

  // 测评集状态
  const [datasets, setDatasets] = useState<EvaluationDataset[]>([])
  const [loadingDatasets, setLoadingDatasets] = useState(false)
  const [datasetsError, setDatasetsError] = useState('')
  const [uploadingDataset, setUploadingDataset] = useState(false)
  const [showUploadForm, setShowUploadForm] = useState(false)
  const [newDatasetName, setNewDatasetName] = useState('')
  const [newDatasetDesc, setNewDatasetDesc] = useState('')

  // 测评任务状态
  const [runs, setRuns] = useState<EvaluationRun[]>([])
  const [loadingRuns, setLoadingRuns] = useState(false)
  const [runsError, setRunsError] = useState('')
  const [selectedDatasetId, setSelectedDatasetId] = useState<number | null>(null)
  const [creatingRun, setCreatingRun] = useState(false)

  // 报告查看
  const [selectedRunId, setSelectedRunId] = useState<number | null>(null)
  const [runDetail, setSelectedRun] = useState<EvaluationRun | null>(null)
  const [loadingRun, setLoadingRun] = useState(false)
  const [showFailedOnly, setShowFailedOnly] = useState(false)
  const [baseline, setBaseline] = useState<EvaluationRun | null>(null)
  const draft = Object.entries(samples)
  const [draftName, setDraftName] = useState('')
  const [chain, setChain] = useState('')
  const [asChain, setAsChain] = useState(false)
  const validChain = chain.trim() && draft.length >= 2 && draft.length <= 6 && draft.every(([, keys]) => keys.length)
  function saveDraft() {
    if (asChain && !validChain) return
    const lines = asChain ? [JSON.stringify({
      query: chain.trim(), hops: draft.map(([query, keys]) => ({ query, keys })),
    })] : draft.map(([query, keys]) => JSON.stringify(keys.length
      ? { query, relevant_chunk_keys: keys } : { query, expected_no_answer: true }))
    void handleUploadDataset(new File([lines.join('\n') + '\n'], 'samples.jsonl'), draftName)
  }

  // 通知
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  // 加载测评集列表
  const loadDatasets = useCallback(async () => {
    if (!userId) return
    setLoadingDatasets(true)
    try {
      const result = await listEvaluationDatasets(userId, knowledgeBaseId ?? undefined)
      setDatasets(result.items)
      setDatasetsError('')
      // 有测评集时默认选中第一个，避免用户找不到「运行测评」入口
      setSelectedDatasetId((current) => {
        if (current && result.items.some((item) => item.id === current)) return current
        if (!result.items.length) return null
        return result.items[0].id
      })
    } catch (err) {
      setDatasetsError(err instanceof Error ? err.message : '加载测评集失败')
    } finally {
      setLoadingDatasets(false)
    }
  }, [userId, knowledgeBaseId])

  // 加载测评任务列表
  const loadRuns = useCallback(async () => {
    if (!userId) return
    setLoadingRuns(true)
    try {
      const result = await listEvaluationRuns(userId, {
        knowledge_base_id: knowledgeBaseId ?? undefined,
        limit: 20,
      })
      setRuns(result.items)
      setRunsError('')
    } catch (err) {
      setRunsError(err instanceof Error ? err.message : '加载测评任务失败')
    } finally {
      setLoadingRuns(false)
    }
  }, [userId, knowledgeBaseId])

  // 初始加载
  useEffect(() => {
    void loadDatasets()
    void loadRuns()
  }, [loadDatasets, loadRuns])

  // 切换报告或任务进入终态时重新获取，忽略上一次选择的迟到响应。
  const summary = runs.find((run) => run.id === selectedRunId)
  const selectedStatus = summary?.status
  const selectedRun = selectedStatus === 'running' || selectedStatus === 'pending'
    ? summary
    : runDetail?.id === selectedRunId ? runDetail : null
  useEffect(() => {
    if (!selectedRunId || selectedStatus === 'running' || selectedStatus === 'pending') {
      setLoadingRun(false)
      return
    }
    let cancelled = false
    setLoadingRun(true)
    setSelectedRun(null)
    void getEvaluationRun(selectedRunId, userId)
      .then(({ run }) => {
        if (!cancelled) setSelectedRun(run)
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof Error ? err.message : '加载报告失败')
      })
      .finally(() => {
        if (!cancelled) setLoadingRun(false)
      })
    return () => { cancelled = true }
  }, [selectedRunId, selectedStatus, userId])

  // 排队中的任务也需要轮询，否则可能永远停在等待状态。
  useEffect(() => {
    if (loadingRuns || !runs.some((run) => run.status === 'pending' || run.status === 'running')) return
    const timer = window.setTimeout(() => void loadRuns(), 2000)
    return () => window.clearTimeout(timer)
  }, [runs, loadingRuns, loadRuns])

  // 上传测评集
  async function handleUploadDataset(file: File | null, name?: string) {
    if (!file || !(name ?? newDatasetName).trim()) {
      setError('请选择文件并填写测评集名称')
      return
    }
    if (!file.name.toLowerCase().endsWith('.jsonl')) {
      setError('只支持 .jsonl 格式的测评集文件')
      return
    }

    setUploadingDataset(true)
    setError('')
    try {
      const result = await uploadEvaluationDataset({
        name: (name ?? newDatasetName).trim(),
        description: newDatasetDesc.trim(),
        knowledge_base_id: knowledgeBaseId ?? undefined,
        file,
      })
      setNotice(`测评集"${result.dataset.name}"已上传，包含 ${result.dataset.case_count} 条样本`)
      if (result.warnings?.length) {
        setNotice((prev) => prev + '\n警告：' + result.warnings.join('; '))
      }
      setSelectedDatasetId(result.dataset.id)
      if (name) {
        setChain('')
        setAsChain(false)
        setDraftName('')
        onSaved()
      }
      setShowUploadForm(false)
      setNewDatasetName('')
      setNewDatasetDesc('')
      await loadDatasets()
    } catch (err) {
      setError(err instanceof Error ? err.message : '上传失败')
    } finally {
      setUploadingDataset(false)
      if (fileInputRef.current) fileInputRef.current.value = ''
    }
  }

  // 删除测评集
  async function handleDeleteDataset(datasetId: number) {
    if (!confirm('确认删除该测评集？请先下载备份，删除后无法用该测评集重跑。')) return

    try {
      await deleteEvaluationDataset(datasetId, userId)
      setNotice('测评集已删除')
      await loadDatasets()
      if (selectedDatasetId === datasetId) {
        setSelectedDatasetId(null)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    }
  }

  // 创建测评任务
  async function handleCreateRun() {
    if (!selectedDatasetId) {
      setError('请选择测评集')
      return
    }
    if (!knowledgeBaseId) {
      setError('请先选择知识库')
      return
    }

    setCreatingRun(true)
    setError('')
    try {
      const result = await createEvaluationRun(
        {
          dataset_id: selectedDatasetId,
          knowledge_base_id: knowledgeBaseId,
        },
        userId,
      )
      setNotice('测评任务已创建，正在后台执行')
      await loadRuns()
      handleViewRun(result.run.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建任务失败')
    } finally {
      setCreatingRun(false)
    }
  }

  // 查看任务详情
  function handleViewRun(runId: number) {
    setSelectedRunId(runId)
    setShowFailedOnly(false)
    setBaseline(null)
  }

  function previous(run: EvaluationRun) {
    return runs.find(other => other.id < run.id && other.dataset_id === run.dataset_id && other.status === 'completed')
  }
  async function handleCompare(run: EvaluationRun) {
    const prior = previous(run)
    if (!prior) return
    handleViewRun(run.id)
    try {
      setBaseline((await getEvaluationRun(prior.id, userId)).run)
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载基线失败')
    }
  }

  // 取消任务
  async function handleCancelRun(runId: number) {
    try {
      await cancelEvaluationRun(runId, userId)
      setNotice('任务已取消')
      await loadRuns()
    } catch (err) {
      setError(err instanceof Error ? err.message : '取消失败')
    }
  }

  // 删除任务
  async function handleDeleteRun(runId: number) {
    if (!confirm('确认删除该测评任务和报告？')) return

    try {
      await deleteEvaluationRun(runId, userId)
      setNotice('任务已删除')
      await loadRuns()
      if (selectedRunId === runId) {
        setSelectedRunId(null)
        setSelectedRun(null)
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    }
  }

  const failedResults = selectedRun?.report?.results.filter(r =>
    r.error || (r.hop_hits?.length ? !r.hop_hits.every(Boolean) : r.expected_no_answer ? !r.no_answer_correct :
      r.recall_at_10 != null ? r.recall_at_10 < 1 : !r.document_hit)
  ) ?? []

  const chains = selectedRun?.report?.results.filter(r => r.hop_hits?.length) ?? []
  const displayResults = showFailedOnly ? failedResults : (selectedRun?.report?.results ?? [])

  const selectedDataset = datasets.find((d) => d.id === selectedDatasetId)

  return (
    <section className="kb-panel kb-evaluation">
      <div className="kb-panel-title">
        <span>知识库测评</span>
        <span className="kb-panel-subtitle">批量测评检索效果 · 追踪指标变化</span>
      </div>

      {notice && <div className="kb-notice" role="status">{notice}</div>}
      {error && <div className="kb-error" role="alert">{error}</div>}

      <div className="kb-eval-datasets">
        <div className="kb-eval-section-title">1 · 标注样本 ({draft.length})
          <button className="kb-button" onClick={() => onTest('')}>去检索测试标注 →</button>
        </div>
        <p className="kb-field-hint">{draft.length === 0
          ? '还没有标注。在「检索测试」里输入真实问题，勾选能回答问题的片段（或标为无答案），就会生成这里的草稿，保存后即成为测评集。'
          : '勾选能回答问题的片段，或将缺少依据的问题标为无答案。草稿仅保留在当前知识库页面，切换知识库前请保存。'}</p>
        {draft.map(([q, keys]) => <div key={q} className="kb-sample-actions">
          <strong>{q}</strong><span>{keys.length ? keys.join(' · ') : '无答案'}</span>
          <button className="kb-text-button" onClick={() => onTest(q)}>复查</button>
          <button className="kb-text-button" onClick={() => onRemove(q)}>移除</button>
        </div>)}
        {draft.length > 0 && <>
          <label className="kb-sample-actions"><input type="checkbox" checked={asChain} onChange={e => setAsChain(e.target.checked)} />按标注顺序组合为一道多跳题</label>
          {asChain && <div>
            <input className="kb-input" placeholder="输入需要多步查证的完整问题" value={chain} onChange={e => setChain(e.target.value)} />
            <p className="kb-field-hint">需要 2 至 6 个已标注的子问题。每步至少命中一条所选证据才继续。此项评测固定路径，不衡量模型自主规划。</p>
          </div>}
          <div className="kb-sample-actions">
          <input className="kb-input" placeholder="测评集名称" aria-label="草稿名称" maxLength={100} value={draftName} onChange={e => setDraftName(e.target.value)} />
          <button className="kb-button kb-button-primary" disabled={!draftName.trim() || uploadingDataset || (asChain && !validChain)} onClick={saveDraft}>保存测评集</button>
          </div>
        </>}
      </div>
      {/* 测评集管理 */}
      <div className="kb-eval-datasets">
        <div className="kb-eval-section-title">
          <span>2 · 选择测评集</span>
          <button
            className="kb-button kb-button-primary"
            onClick={() => setShowUploadForm((v) => !v)}
          >
            {showUploadForm ? '取消上传' : '上传测评集'}
          </button>
        </div>

        {showUploadForm && (
          <div className="kb-eval-upload-form">
            <label className="kb-field">
              <span className="kb-field-label">测评集名称</span>
              <input
                className="kb-input"
                value={newDatasetName}
                onChange={(e) => setNewDatasetName(e.target.value)}
                placeholder="如：核心功能测评集"
                maxLength={100}
              />
            </label>
            <label className="kb-field">
              <span className="kb-field-label">说明（可选）</span>
              <input
                className="kb-input"
                value={newDatasetDesc}
                onChange={(e) => setNewDatasetDesc(e.target.value)}
                placeholder="如：包含20个高频问题"
                maxLength={500}
              />
            </label>
            <div className="kb-eval-upload-row">
              <input
                ref={fileInputRef}
                type="file"
                accept=".jsonl"
                hidden
                onChange={(e) => void handleUploadDataset(e.target.files?.[0] ?? null)}
              />
              <button
                className="kb-button"
                onClick={() => fileInputRef.current?.click()}
                disabled={uploadingDataset}
              >
                {uploadingDataset ? '上传中…' : '选择 JSONL 文件'}
              </button>
              <span className="kb-field-hint">
                每行一道题，最大 10 MB。示例 <code>{'{"query":"退款期限？","relevant_chunk_keys":["12:0"]}'}</code> 或 <code>{'{"query":"未知事项","expected_no_answer":true}'}</code>
              </span>
            </div>
          </div>
        )}

        {loadingDatasets ? (
          <div className="kb-empty">加载中…</div>
        ) : datasetsError ? (
          <div className="kb-error-state" role="alert">
            <strong>测评集加载失败</strong>
            <p>{datasetsError}</p>
            <button className="kb-button" onClick={() => void loadDatasets()}>重试</button>
          </div>
        ) : datasets.length === 0 ? (
          <div className="kb-empty">
            还没有测评集。点击右上角「上传测评集」导入 JSONL 文件，或先用上面的「标注样本」生成。
          </div>
        ) : (
          <div className="kb-eval-dataset-list">
            {datasets.map((dataset) => (
              <div
                key={dataset.id}
                className={`kb-eval-dataset-item${selectedDatasetId === dataset.id ? ' kb-eval-active' : ''}`}
                onClick={() => setSelectedDatasetId(dataset.id)}
              >
                <div className="kb-eval-dataset-main">
                  <strong>{dataset.name}</strong>
                  {dataset.description && <p>{dataset.description}</p>}
                  <div className="kb-eval-dataset-meta">
                    <span>{dataset.case_count} 条样本</span>
                    <span>{dataset.file_name}</span>
                    <span>{new Date(dataset.created_at).toLocaleDateString()}</span>
                  </div>
                </div>
                <div className="kb-eval-dataset-actions">
                  <button
                    className="kb-text-button"
                    onClick={(e) => {
                      e.stopPropagation()
                      void downloadEvaluationDataset(dataset.id).catch((err) =>
                        setError(err instanceof Error ? err.message : '下载测评集失败'),
                      )
                    }}
                  >
                    下载
                  </button>
                  <button
                    className="kb-text-button kb-button-danger-text"
                    onClick={(e) => {
                      e.stopPropagation()
                      void handleDeleteDataset(dataset.id)
                    }}
                  >
                    删除
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* 创建测评任务 */}
      {selectedDataset && (
        <div className="kb-eval-create-run">
          <div className="kb-eval-section-title">
            <span>3 · 运行测评</span>
          </div>
          <div className="kb-eval-create-info">
            <p>
              将使用测评集 <strong>{selectedDataset.name}</strong>（{selectedDataset.case_count} 条样本）
              对知识库 <strong>{knowledgeBaseName}</strong> 进行测评。
            </p>
            <p className="kb-field-hint">
              {canRun ? '按已保存配置测评单次检索或回放标注的多跳路径，不运行聊天工具循环。Embedding 和重排序可能产生费用。' : '请先启用知识库并等待文档就绪。'}
            </p>
          </div>
          <button
            className="kb-button kb-button-primary"
            onClick={() => void handleCreateRun()}
            disabled={creatingRun || !knowledgeBaseId || !canRun}
          >
            {creatingRun ? '创建中…' : '开始测评'}
          </button>
        </div>
      )}

      {/* 测评任务列表 */}
      <div className="kb-eval-runs">
        <div className="kb-eval-section-title">
          <span>测评历史</span>
          <button className="kb-text-button" onClick={() => void loadRuns()}>
            刷新
          </button>
        </div>

        {loadingRuns ? (
          <div className="kb-empty">加载中…</div>
        ) : runsError ? (
          <div className="kb-error-state" role="alert">
            <strong>测评历史加载失败</strong>
            <p>{runsError}</p>
            <button className="kb-button" onClick={() => void loadRuns()}>重试</button>
          </div>
        ) : runs.length === 0 ? (
          <div className="kb-empty">还没有测评任务</div>
        ) : (
          <div className="kb-eval-run-list">
            {runs.map((run) => {
              const dataset = datasets.find((d) => d.id === run.dataset_id)
              const statusLabel = {
                pending: '等待中',
                running: '运行中',
                completed: '已完成',
                failed: '失败',
              }[run.status]

              return (
                <div
                  key={run.id}
                  className={`kb-eval-run-item${selectedRunId === run.id ? ' kb-eval-active' : ''}`}
                >
                  <div className="kb-eval-run-main" onClick={() => handleViewRun(run.id)}>
                    <div className="kb-eval-run-head">
                      <strong>{dataset?.name ?? `测评集 #${run.dataset_id}`}</strong>
                      <span className={`kb-eval-status kb-eval-status-${run.status}`}>
                        {statusLabel}
                      </span>
                    </div>
                    {run.status === 'running' && (
                      <div className="kb-eval-progress">
                        <div className="kb-eval-progress-bar" style={{ width: `${run.progress}%` }} />
                        <span>{run.current_case} / {run.total_cases}</span>
                      </div>
                    )}
                    {run.status === 'completed' && (run.report || run.avg_recall_at_10 != null) && (() => {
                      const recall = run.report?.avg_recall_at_10 ?? run.avg_recall_at_10 ?? 0
                      const ndcg = run.report?.avg_ndcg_at_10 ?? run.avg_ndcg_at_10 ?? 0
                      const hit = run.report?.document_hit_rate ?? run.document_hit_rate ?? 0
                      // 文档级标注的测评集没有 chunk 级标注，chunk 的 Recall/nDCG 恒为 0，不应显示成"0.0%"误导
                      const chunkMetricsApplicable = !(hit > 0 && recall === 0 && ndcg === 0)
                      return (
                        <div className="kb-eval-run-metrics">
                          <span title={chunkMetricsApplicable ? undefined : '该测评集为文档级标注，未标注 chunk，因此不计算片段级 Recall / nDCG'}>
                            Recall@10: {chunkMetricsApplicable ? formatPercent(recall) : '—'}
                          </span>
                          <span title={chunkMetricsApplicable ? undefined : '该测评集为文档级标注，未标注 chunk，因此不计算片段级 Recall / nDCG'}>
                            nDCG@10: {chunkMetricsApplicable ? formatPercent(ndcg) : '—'}
                          </span>
                          <span>文档命中: {formatPercent(hit)}</span>
                        </div>
                      )
                    })()}
                    {run.error_message && (
                      <div className="kb-eval-run-error">{run.error_message}</div>
                    )}
                    <div className="kb-eval-run-meta">
                      <span>{new Date(run.created_at).toLocaleString()}</span>
                      {run.completed_at && run.started_at && (
                        <span>耗时 {Math.round((new Date(run.completed_at).getTime() - new Date(run.started_at!).getTime()) / 1000)}秒</span>
                      )}
                    </div>
                  </div>
                  <div className="kb-eval-run-actions">
                    {run.status === 'completed' && previous(run) != null && (
                      <button
                        className="kb-text-button"
                        onClick={() => void handleCompare(run)}
                      >
                        对比
                      </button>
                    )}
                    {run.status === 'running' && (
                      <button
                        className="kb-text-button"
                        onClick={() => void handleCancelRun(run.id)}
                      >
                        取消
                      </button>
                    )}
                    <button
                      className="kb-text-button kb-button-danger-text"
                      onClick={() => void handleDeleteRun(run.id)}
                    >
                      删除
                    </button>
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>

      {/* 测评报告 */}
      {loadingRun && <div className="kb-empty">正在加载报告…</div>}
      {selectedRunId && selectedRun && (
        <div className="kb-eval-report">
          <div className="kb-eval-section-title">
            <span>测评报告 #{selectedRun.id}</span>
            <button className="kb-text-button" onClick={() => {
              setSelectedRunId(null)
              setSelectedRun(null)
              setBaseline(null)
            }}>
              关闭
            </button>
          </div>

          {loadingRun ? (
            <div className="kb-empty">加载中…</div>
          ) : selectedRun.status === 'completed' && selectedRun.report ? (
            <>
              <p className="kb-field-hint">任务 #{selectedRun.id} · 最多 {selectedRun.config_snapshot.top_k} 个最终片段 · 未标注的指标显示 — · 待复查包含未完全召回、误召回与执行错误</p>

              {/* 标注覆盖情况 */}
              <div className="kb-eval-coverage">
                <strong>📊 标注覆盖情况</strong>
                <div className="kb-eval-coverage-stats">
                  <div className="kb-eval-coverage-item">
                    <span>Chunk标注</span>
                    <span className={selectedRun.report.chunk_labeled_cases > 0 ? 'kb-green' : 'kb-warning'}>
                      {selectedRun.report.chunk_labeled_cases} 题 ({formatPercent(selectedRun.report.chunk_labeled_cases / selectedRun.report.cases)})
                    </span>
                    {selectedRun.report.chunk_labeled_cases === 0 && (
                      <span className="kb-field-hint">需要标注具体片段才能计算 Recall/nDCG/MRR</span>
                    )}
                  </div>
                  <div className="kb-eval-coverage-item">
                    <span>文档标注</span>
                    <span>{selectedRun.report.document_labeled_cases} 题 ({formatPercent(selectedRun.report.document_labeled_cases / selectedRun.report.cases)})</span>
                  </div>
                  {selectedRun.report.no_answer_cases > 0 && (
                    <div className="kb-eval-coverage-item">
                      <span>无答案标注</span>
                      <span>{selectedRun.report.no_answer_cases} 题 ({formatPercent(selectedRun.report.no_answer_cases / selectedRun.report.cases)})</span>
                    </div>
                  )}
                </div>
              </div>

              {/* MRR排名分布 */}
              {selectedRun.report.chunk_labeled_cases > 0 && selectedRun.report.results && (() => {
                const chunkResults = selectedRun.report.results.filter(r => r.recall_at_10 != null && !r.error)

                // 统计首个相关结果的排名
                const rankDistribution = {
                  rank1: 0,
                  rank2_3: 0,
                  rank4_5: 0,
                  rank6_10: 0,
                  notFound: 0,
                }

                chunkResults.forEach(r => {
                  if (r.mrr_at_10 === 0) {
                    rankDistribution.notFound++
                  } else {
                    const firstRank = Math.round(1 / r.mrr_at_10)
                    if (firstRank === 1) rankDistribution.rank1++
                    else if (firstRank <= 3) rankDistribution.rank2_3++
                    else if (firstRank <= 5) rankDistribution.rank4_5++
                    else if (firstRank <= 10) rankDistribution.rank6_10++
                    else rankDistribution.notFound++
                  }
                })

                const total = chunkResults.length

                return (
                  <div className="kb-eval-rank-dist">
                    <strong>🎯 首个相关结果排名分布</strong>
                    <p className="kb-field-hint">显示第一个相关片段出现在第几位，越靠前越好</p>

                    <div className="kb-rank-bars">
                      <div className="kb-rank-bar">
                        <span className="kb-rank-label">第1位</span>
                        <div className="kb-rank-bar-container">
                          <div
                            className="kb-rank-bar-fill kb-rank-excellent"
                            style={{ width: `${rankDistribution.rank1 / total * 100}%` }}
                          />
                          <span className="kb-rank-value">
                            {rankDistribution.rank1} 题 ({formatPercent(rankDistribution.rank1 / total)})
                          </span>
                        </div>
                      </div>

                      <div className="kb-rank-bar">
                        <span className="kb-rank-label">第2-3位</span>
                        <div className="kb-rank-bar-container">
                          <div
                            className="kb-rank-bar-fill kb-rank-good"
                            style={{ width: `${rankDistribution.rank2_3 / total * 100}%` }}
                          />
                          <span className="kb-rank-value">
                            {rankDistribution.rank2_3} 题 ({formatPercent(rankDistribution.rank2_3 / total)})
                          </span>
                        </div>
                      </div>

                      <div className="kb-rank-bar">
                        <span className="kb-rank-label">第4-5位</span>
                        <div className="kb-rank-bar-container">
                          <div
                            className="kb-rank-bar-fill kb-rank-ok"
                            style={{ width: `${rankDistribution.rank4_5 / total * 100}%` }}
                          />
                          <span className="kb-rank-value">
                            {rankDistribution.rank4_5} 题 ({formatPercent(rankDistribution.rank4_5 / total)})
                          </span>
                        </div>
                      </div>

                      <div className="kb-rank-bar">
                        <span className="kb-rank-label">第6-10位</span>
                        <div className="kb-rank-bar-container">
                          <div
                            className="kb-rank-bar-fill kb-rank-poor"
                            style={{ width: `${rankDistribution.rank6_10 / total * 100}%` }}
                          />
                          <span className="kb-rank-value">
                            {rankDistribution.rank6_10} 题 ({formatPercent(rankDistribution.rank6_10 / total)})
                          </span>
                        </div>
                      </div>

                      {rankDistribution.notFound > 0 && (
                        <div className="kb-rank-bar">
                          <span className="kb-rank-label">未召回</span>
                          <div className="kb-rank-bar-container">
                            <div
                              className="kb-rank-bar-fill kb-rank-miss"
                              style={{ width: `${rankDistribution.notFound / total * 100}%` }}
                            />
                            <span className="kb-rank-value">
                              {rankDistribution.notFound} 题 ({formatPercent(rankDistribution.notFound / total)})
                            </span>
                          </div>
                        </div>
                      )}
                    </div>

                    <div className="kb-rank-summary">
                      平均 MRR: {formatNumber(selectedRun.report.avg_mrr_at_10)}
                      {' · '}
                      {rankDistribution.rank1 + rankDistribution.rank2_3} 题 ({formatPercent((rankDistribution.rank1 + rankDistribution.rank2_3) / total)}) 在前3位
                    </div>
                  </div>
                )
              })()}

              {/* 配置快照 */}
              <div className="kb-eval-config">
                <strong>📋 本次测评配置</strong>
                <div className="kb-eval-config-items">
                  <span>top_k: {selectedRun.config_snapshot.top_k}</span>
                  <span>hybrid: {selectedRun.config_snapshot.hybrid_enabled ? '✓' : '✗'}</span>
                  <span>rerank: {selectedRun.config_snapshot.rerank_enabled ? '✓' : '✗'}</span>
                  <span>graph: {selectedRun.config_snapshot.graph_enabled ? '✓' : '✗'}</span>
                  <span>adaptive: {selectedRun.config_snapshot.adaptive_retrieval_enabled ? '✓' : '✗'}</span>
                </div>
              </div>

              {baseline?.report && previous(selectedRun)?.id === baseline.id && <div className="kb-eval-stats">
                <strong>与同集基线 #{baseline.id} 对比</strong>
                {(['avg_recall_at_10','avg_ndcg_at_10','document_hit_rate','no_answer_accuracy'] as const).map((k, i) => {
                  const from = baseline.report?.[k], to = selectedRun.report?.[k]
                  if (from == null || to == null) return null
                  return <span key={k}>{['Recall@10','nDCG@10','文档命中率','拒识准确率'][i]} {formatPercent(from)} → {formatPercent(to)}（{to > from ? '+' : ''}{((to - from)*100).toFixed(1)} 个百分点）</span>
                })}
              </div>}

              {/* 分层统计 */}
              <div className="kb-eval-breakdown">
                <strong>📈 分层统计</strong>

                {/* 按标注类型分层 */}
                {selectedRun.report.chunk_labeled_cases > 0 && (
                  <div className="kb-eval-breakdown-section">
                    <h5>Chunk标注样本 ({selectedRun.report.chunk_labeled_cases} 题)</h5>
                    <div className="kb-eval-breakdown-metrics">
                      <span>Recall@10: {formatPercent(selectedRun.report.avg_recall_at_10)}</span>
                      <span>Precision@5: {formatPercent(selectedRun.report.avg_precision_at_5)}</span>
                      <span>nDCG@10: {formatPercent(selectedRun.report.avg_ndcg_at_10)}</span>
                      <span>MRR@10: {formatNumber(selectedRun.report.avg_mrr_at_10)}</span>
                    </div>
                  </div>
                )}

                {selectedRun.report.document_labeled_cases > 0 && (
                  <div className="kb-eval-breakdown-section">
                    <h5>文档标注样本 ({selectedRun.report.document_labeled_cases} 题)</h5>
                    <div className="kb-eval-breakdown-metrics">
                      <span>文档命中率: {formatPercent(selectedRun.report.document_hit_rate)}</span>
                      <span>Doc Recall@10: {formatPercent(selectedRun.report.avg_document_recall_at_10)}</span>
                      <span>Doc MRR@10: {formatNumber(selectedRun.report.avg_document_mrr_at_10)}</span>
                    </div>
                  </div>
                )}

                {chains.length > 0 && (
                  <div className="kb-eval-breakdown-section">
                    <h5>多跳样本 ({chains.length} 题)</h5>
                    <div className="kb-eval-breakdown-metrics">
                      <span>完整率: {formatPercent(chains.filter(r => !r.error && r.hop_hits?.every(Boolean)).length / chains.length)}</span>
                      <span>平均跳数: {formatNumber(chains.reduce((sum, r) => sum + (r.hop_hits?.length || 0), 0) / chains.length, 1)}</span>
                      <span>执行错误: {chains.filter(r => r.error).length} 题</span>
                    </div>
                  </div>
                )}

                {selectedRun.report.no_answer_cases > 0 && (
                  <div className="kb-eval-breakdown-section">
                    <h5>无答案样本 ({selectedRun.report.no_answer_cases} 题)</h5>
                    <div className="kb-eval-breakdown-metrics">
                      <span>拒识准确率: {formatPercent(selectedRun.report.no_answer_accuracy)}</span>
                      <span>正确拒识: {Math.round(selectedRun.report.no_answer_accuracy * selectedRun.report.no_answer_cases)} 题</span>
                      <span>误召回: {selectedRun.report.no_answer_cases - Math.round(selectedRun.report.no_answer_accuracy * selectedRun.report.no_answer_cases)} 题</span>
                    </div>
                  </div>
                )}

                {/* 按性能分层 */}
                {selectedRun.report.results && selectedRun.report.chunk_labeled_cases > 0 && (() => {
                  const chunkResults = selectedRun.report.results.filter(r => r.recall_at_10 != null)
                  const perfect = chunkResults.filter(r => r.recall_at_10 === 1).length
                  const partial = chunkResults.filter(r => r.recall_at_10 > 0 && r.recall_at_10 < 1).length
                  const zero = chunkResults.filter(r => r.recall_at_10 === 0).length

                  return (
                    <div className="kb-eval-breakdown-section">
                      <h5>召回性能分布</h5>
                      <div className="kb-eval-performance-bars">
                        <div className="kb-eval-perf-bar">
                          <span className="kb-perf-label">完美召回 (Recall=1)</span>
                          <div className="kb-perf-bar-container">
                            <div className="kb-perf-bar-fill kb-perf-perfect" style={{ width: `${perfect / chunkResults.length * 100}%` }} />
                            <span className="kb-perf-value">{perfect} 题 ({formatPercent(perfect / chunkResults.length)})</span>
                          </div>
                        </div>
                        <div className="kb-eval-perf-bar">
                          <span className="kb-perf-label">部分召回 (0&lt;Recall&lt;1)</span>
                          <div className="kb-perf-bar-container">
                            <div className="kb-perf-bar-fill kb-perf-partial" style={{ width: `${partial / chunkResults.length * 100}%` }} />
                            <span className="kb-perf-value">{partial} 题 ({formatPercent(partial / chunkResults.length)})</span>
                          </div>
                        </div>
                        <div className="kb-eval-perf-bar">
                          <span className="kb-perf-label">完全未召回 (Recall=0)</span>
                          <div className="kb-perf-bar-container">
                            <div className="kb-perf-bar-fill kb-perf-zero" style={{ width: `${zero / chunkResults.length * 100}%` }} />
                            <span className="kb-perf-value">{zero} 题 ({formatPercent(zero / chunkResults.length)})</span>
                          </div>
                        </div>
                      </div>
                    </div>
                  )
                })()}
              </div>

              {/* 核心指标 */}
              <div className="kb-eval-metrics">
                <div className="kb-eval-metric-card">
                  <div className="kb-eval-metric-label">Recall@10</div>
                  <div className="kb-eval-metric-value">{formatPercent(selectedRun.report.avg_recall_at_10)}</div>
                  <div className="kb-eval-metric-hint">召回率</div>
                </div>
                <div className="kb-eval-metric-card">
                  <div className="kb-eval-metric-label">nDCG@10</div>
                  <div className="kb-eval-metric-value">{formatPercent(selectedRun.report.avg_ndcg_at_10)}</div>
                  <div className="kb-eval-metric-hint">排序质量</div>
                </div>
                <div className="kb-eval-metric-card">
                  <div className="kb-eval-metric-label">文档命中率</div>
                  <div className="kb-eval-metric-value">{formatPercent(selectedRun.report.document_hit_rate)}</div>
                  <div className="kb-eval-metric-hint">至少1个相关文档</div>
                </div>
                <div className="kb-eval-metric-card">
                  <div className="kb-eval-metric-label">MRR@10</div>
                  <div className="kb-eval-metric-value">{formatNumber(selectedRun.report.avg_mrr_at_10)}</div>
                  <div className="kb-eval-metric-hint">首个相关结果排名</div>
                </div>
              </div>

              {/* 其他指标 */}
              <div className="kb-eval-stats">
                {chains.length > 0 && <div>多跳回放完整率 {formatPercent(chains.filter(r => !r.error && r.hop_hits?.every(Boolean)).length / chains.length)} · {chains.length} 题</div>}
                <div><strong>总样本数:</strong> {selectedRun.report.cases}</div>
                <div><strong>成功执行:</strong> {selectedRun.report.successful_cases}</div>
                <div><strong>Recall@5/30:</strong> {formatPercent(selectedRun.report.avg_recall_at_5)} / {formatPercent(selectedRun.report.avg_recall_at_30)}</div>
                <div><strong>Precision@5:</strong> {formatPercent(selectedRun.report.avg_precision_at_5)}</div>
                {selectedRun.report.no_answer_cases > 0 && (
                  <div><strong>No-answer准确率:</strong> {formatPercent(selectedRun.report.no_answer_accuracy)} ({selectedRun.report.no_answer_cases} 条)</div>
                )}
              </div>

              {/* 失败case */}
              {failedResults.length > 0 && (
                <div className="kb-eval-failed">
                  <div className="kb-eval-section-title">
                    <span>待复查样本 ({failedResults.length})</span>
                    <label>
                      <input
                        type="checkbox"
                        checked={showFailedOnly}
                        onChange={(e) => setShowFailedOnly(e.target.checked)}
                      />
                      只看待复查
                    </label>
                  </div>
                </div>
              )}

              {/* 详细结果 */}
              <div className="kb-eval-results">
                <div className="kb-eval-section-title">
                  <span>详细结果 ({displayResults.length})</span>
                </div>
                {displayResults.length === 0 ? (
                  <div className="kb-empty">没有符合条件的结果</div>
                ) : (
                  displayResults.map((result, index) => {
                    const hasChunkLabel = result.relevant_chunk_keys && result.relevant_chunk_keys.length > 0
                    const hasDocLabel = (result.relevant_document_ids && result.relevant_document_ids.length > 0) ||
                                       (result.relevant_document_keys && result.relevant_document_keys.length > 0)
                    const hasHops = result.hops && result.hops.length > 0

                    return (
                      <div
                        key={index}
                        className={`kb-eval-result-item${failedResults.includes(result) ? ' kb-eval-result-failed' : ''}`}
                      >
                        <div className="kb-eval-result-head">
                          <strong>{result.query}</strong>
                          <div className="kb-eval-result-quick-metrics">
                            <span>Recall@10: {formatPercent(result.recall_at_10)}</span>
                            <span>nDCG: {formatNumber(result.ndcg_at_10)}</span>
                            <span>MRR: {formatNumber(result.mrr_at_10)}</span>
                          </div>
                          <button className="kb-text-button" onClick={() => onTest(result.query)}>单题复测</button>
                        </div>

                        <div className="kb-eval-result-metrics">
                          {result.hop_hits?.map((hit, n) => <span key={n}>第 {n+1} 跳 · {hit ? "命中" : "未命中或未执行"}</span>)}
                          <span>Precision@5: {formatNumber(result.precision_at_5)}</span>
                          {result.document_hit && <span className="kb-green">文档命中</span>}
                          {result.no_answer_correct && <span className="kb-green">正确拒识</span>}
                        </div>

                        {result.error && (
                          <div className="kb-eval-result-error">错误: {result.error}</div>
                        )}

                        {(hasChunkLabel || hasDocLabel || hasHops) && (
                          <details className="kb-eval-result-details">
                            <summary>查看召回详情</summary>

                            {/* Chunk级别对比 */}
                            {hasChunkLabel && (
                              <div className="kb-eval-detail-section">
                                <h5>Chunk召回详情</h5>

                                <div className="kb-eval-expected">
                                  <strong>期望片段 ({result.relevant_chunk_keys!.length}):</strong>
                                  <div className="kb-eval-chunk-list">
                                    {result.relevant_chunk_keys!.map((key) => {
                                      const isHit = result.retrieved_keys.includes(key)
                                      return (
                                        <span key={key} className={isHit ? 'kb-hit' : 'kb-miss'}>
                                          {isHit ? '✓' : '✗'} [{key}]
                                        </span>
                                      )
                                    })}
                                  </div>
                                </div>

                                <div className="kb-eval-retrieved">
                                  <strong>实际召回 (前10):</strong>
                                  {result.retrieved_keys.slice(0, 10).map((key, rank) => {
                                    const isRelevant = result.relevant_chunk_keys!.includes(key)
                                    return (
                                      <div key={`${key}-${rank}`} className={`kb-eval-retrieved-item ${isRelevant ? 'kb-hit' : 'kb-miss'}`}>
                                        <span className="kb-rank">#{rank + 1}</span>
                                        <span className="kb-chunk-key">[{key}]</span>
                                        <span className={isRelevant ? 'kb-label-hit' : 'kb-label-miss'}>
                                          {isRelevant ? '✓ 相关' : '✗ 无关'}
                                        </span>
                                      </div>
                                    )
                                  })}
                                </div>

                                <div className="kb-eval-summary">
                                  命中 {result.relevant_chunk_keys!.filter(k => result.retrieved_keys.includes(k)).length}/{result.relevant_chunk_keys!.length} 个期望片段
                                  · 误召回 {result.retrieved_keys.slice(0, 10).filter(k => !result.relevant_chunk_keys!.includes(k)).length} 个无关片段
                                </div>
                              </div>
                            )}

                            {/* 文档级别对比 */}
                            {hasDocLabel && (
                              <div className="kb-eval-detail-section">
                                <h5>文档召回详情</h5>

                                {result.relevant_document_ids && result.relevant_document_ids.length > 0 && (
                                  <div className="kb-eval-doc-ids">
                                    <strong>期望文档ID:</strong>
                                    <div className="kb-eval-chunk-list">
                                      {result.relevant_document_ids.map((id) => {
                                        const isHit = result.retrieved_doc_ids.includes(id)
                                        return (
                                          <span key={id} className={isHit ? 'kb-hit' : 'kb-miss'}>
                                            {isHit ? '✓' : '✗'} [{id}]
                                          </span>
                                        )
                                      })}
                                    </div>
                                  </div>
                                )}

                                {result.relevant_document_keys && result.relevant_document_keys.length > 0 && (
                                  <div className="kb-eval-doc-keys">
                                    <strong>期望文档:</strong>
                                    <div className="kb-eval-chunk-list">
                                      {result.relevant_document_keys.map((key) => (
                                        <span key={key} className="kb-doc-key">
                                          {key}
                                        </span>
                                      ))}
                                    </div>
                                  </div>
                                )}

                                <div className="kb-eval-retrieved-docs">
                                  <strong>实际召回文档 (去重):</strong>
                                  <div className="kb-eval-chunk-list">
                                    {[...new Set(result.retrieved_doc_ids)].map((id) => (
                                      <span key={id} className="kb-doc-id">[{id}]</span>
                                    ))}
                                  </div>
                                </div>
                              </div>
                            )}

                            {/* 多跳详情 */}
                            {hasHops && result.hop_hits && (
                              <div className="kb-eval-detail-section">
                                <h5>多跳执行详情</h5>
                                {result.hops!.map((hop, i) => (
                                  <div key={i} className={`kb-hop-item ${result.hop_hits![i] ? 'kb-hop-success' : 'kb-hop-fail'}`}>
                                    <div className="kb-hop-header">
                                      <span className="kb-hop-number">第 {i + 1} 跳</span>
                                      <span className={result.hop_hits![i] ? 'kb-label-hit' : 'kb-label-miss'}>
                                        {result.hop_hits![i] ? '✓ 命中，继续下一跳' : '✗ 未命中，停止执行'}
                                      </span>
                                    </div>
                                    <div className="kb-hop-query">查询: {hop.query}</div>
                                    <div className="kb-hop-keys">
                                      期望命中: {hop.keys.map(k => `[${k}]`).join(', ')}
                                    </div>
                                  </div>
                                ))}
                              </div>
                            )}
                          </details>
                        )}

                        {!hasChunkLabel && !hasDocLabel && !hasHops && result.retrieved_keys?.length > 0 && (
                          <div className="kb-eval-result-chunks">
                            <span>召回片段: {result.retrieved_keys.slice(0, 5).join(', ')}</span>
                            {result.retrieved_keys.length > 5 && <span> ...及其他 {result.retrieved_keys.length - 5} 个</span>}
                          </div>
                        )}
                      </div>
                    )
                  })
                )}
              </div>
            </>
          ) : selectedRun.status === 'running' ? (
            <div className="kb-empty">
              测评进行中：{selectedRun.current_case} / {selectedRun.total_cases}
              <div className="kb-eval-progress">
                <div className="kb-eval-progress-bar" style={{ width: `${selectedRun.progress}%` }} />
              </div>
            </div>
          ) : selectedRun.status === 'failed' ? (
            <div className="kb-error" role="alert">
              测评失败: {selectedRun.error_message}
            </div>
          ) : (
            <div className="kb-empty">测评未完成</div>
          )}
        </div>
      )}
    </section>
  )
}
