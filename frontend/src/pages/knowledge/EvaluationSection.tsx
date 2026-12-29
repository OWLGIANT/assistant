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
  getDatasetDownloadUrl,
} from '@/services/evaluation'

interface EvaluationSectionProps {
  userId: string
  knowledgeBaseId: number | null
  knowledgeBaseName: string
}

function formatNumber(value: number | null | undefined, decimals = 3): string {
  return typeof value === 'number' && Number.isFinite(value) ? value.toFixed(decimals) : '—'
}

function formatPercent(value: number | null | undefined): string {
  return typeof value === 'number' && Number.isFinite(value) ? (value * 100).toFixed(1) + '%' : '—'
}

export function EvaluationSection({ userId, knowledgeBaseId, knowledgeBaseName }: EvaluationSectionProps) {
  const fileInputRef = useRef<HTMLInputElement>(null)

  // 测评集状态
  const [datasets, setDatasets] = useState<EvaluationDataset[]>([])
  const [loadingDatasets, setLoadingDatasets] = useState(false)
  const [uploadingDataset, setUploadingDataset] = useState(false)
  const [showUploadForm, setShowUploadForm] = useState(false)
  const [newDatasetName, setNewDatasetName] = useState('')
  const [newDatasetDesc, setNewDatasetDesc] = useState('')

  // 测评任务状态
  const [runs, setRuns] = useState<EvaluationRun[]>([])
  const [loadingRuns, setLoadingRuns] = useState(false)
  const [selectedDatasetId, setSelectedDatasetId] = useState<number | null>(null)
  const [creatingRun, setCreatingRun] = useState(false)

  // 报告查看
  const [selectedRunId, setSelectedRunId] = useState<number | null>(null)
  const [selectedRun, setSelectedRun] = useState<EvaluationRun | null>(null)
  const [loadingRun, setLoadingRun] = useState(false)
  const [showFailedOnly, setShowFailedOnly] = useState(false)
  // 对比模式（功能开发中）
  const [compareMode, setCompareMode] = useState(false)
  const [baselineRunId, setBaselineRunId] = useState<number | null>(null)
  // 避免未使用警告
  void compareMode
  void baselineRunId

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
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载测评集失败')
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
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载测评任务失败')
    } finally {
      setLoadingRuns(false)
    }
  }, [userId, knowledgeBaseId])

  // 初始加载
  useEffect(() => {
    void loadDatasets()
    void loadRuns()
  }, [loadDatasets, loadRuns])

  // 轮询运行中的任务
  useEffect(() => {
    const runningRuns = runs.filter((run) => run.status === 'running')
    if (runningRuns.length === 0) return

    const timer = window.setInterval(() => {
      void loadRuns()
      // 如果当前查看的任务正在运行，刷新详情
      if (selectedRunId && runningRuns.some((r) => r.id === selectedRunId)) {
        void loadRunDetail(selectedRunId)
      }
    }, 2000)

    return () => window.clearInterval(timer)
  }, [runs, selectedRunId, loadRuns])

  // 上传测评集
  async function handleUploadDataset(file: File | null) {
    if (!file || !newDatasetName.trim()) {
      setError('请选择文件并填写测评集名称')
      return
    }
    if (!file.name.endsWith('.jsonl')) {
      setError('只支持 .jsonl 格式的测评集文件')
      return
    }

    setUploadingDataset(true)
    setError('')
    try {
      const result = await uploadEvaluationDataset({
        name: newDatasetName.trim(),
        description: newDatasetDesc.trim(),
        knowledge_base_id: knowledgeBaseId ?? undefined,
        file,
      })
      setNotice(`测评集"${result.dataset.name}"已上传，包含 ${result.dataset.case_count} 条样本`)
      if (result.warnings.length > 0) {
        setNotice((prev) => prev + '\n警告：' + result.warnings.join('; '))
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
    if (!confirm('确认删除该测评集？相关的测评任务会保留但无法重跑。')) return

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
      setSelectedRunId(result.run.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建任务失败')
    } finally {
      setCreatingRun(false)
    }
  }

  // 加载测评任务详情
  async function loadRunDetail(runId: number) {
    setLoadingRun(true)
    try {
      const result = await getEvaluationRun(runId, userId)
      setSelectedRun(result.run)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载报告失败')
    } finally {
      setLoadingRun(false)
    }
  }

  // 查看任务详情
  function handleViewRun(runId: number) {
    setSelectedRunId(runId)
    setCompareMode(false)
    void loadRunDetail(runId)
  }

  // 对比模式
  function handleCompare(currentRunId: number) {
    const currentIndex = runs.findIndex((r) => r.id === currentRunId)
    if (currentIndex > 0) {
      setSelectedRunId(currentRunId)
      setBaselineRunId(runs[currentIndex - 1].id)
      setCompareMode(true)
      void loadRunDetail(currentRunId)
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

  // 筛选失败case
  const failedResults = selectedRun?.report?.results.filter(
    (r) => r.error || r.recall_at_10 < 0.5,
  ) ?? []

  const displayResults = showFailedOnly ? failedResults : (selectedRun?.report?.results ?? [])

  const selectedDataset = datasets.find((d) => d.id === selectedDatasetId)

  return (
    <section className="kb-panel kb-evaluation">
      <div className="kb-panel-title">
        <span>知识库测评</span>
        <span className="kb-panel-subtitle">批量测评检索效果 · 追踪指标变化</span>
      </div>

      {notice && <div className="kb-notice">{notice}</div>}
      {error && <div className="kb-error">{error}</div>}

      {/* 测评集管理 */}
      <div className="kb-eval-datasets">
        <div className="kb-eval-section-title">
          <span>测评集</span>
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
                JSONL格式，每行一个测试样本。<a href="/docs/README-EVAL.md" target="_blank">查看格式说明</a>
              </span>
            </div>
          </div>
        )}

        {loadingDatasets ? (
          <div className="kb-empty">加载中…</div>
        ) : datasets.length === 0 ? (
          <div className="kb-empty">
            还没有测评集。上传 JSONL 文件即可开始批量测评。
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
                  <a
                    href={getDatasetDownloadUrl(dataset.id, userId)}
                    download
                    className="kb-text-button"
                    onClick={(e) => e.stopPropagation()}
                  >
                    下载
                  </a>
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
            <span>创建测评任务</span>
          </div>
          <div className="kb-eval-create-info">
            <p>
              将使用测评集 <strong>{selectedDataset.name}</strong>（{selectedDataset.case_count} 条样本）
              对知识库 <strong>{knowledgeBaseName}</strong> 进行测评。
            </p>
            <p className="kb-field-hint">
              测评将使用你当前的RAG配置（Top-K、Rerank、图谱等），配置快照会保存到任务中以便后续对比。
            </p>
          </div>
          <button
            className="kb-button kb-button-primary"
            onClick={() => void handleCreateRun()}
            disabled={creatingRun || !knowledgeBaseId}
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
                      <span className={`kb-status kb-status-${run.status === 'completed' ? 'ready' : run.status === 'failed' ? 'failed' : 'processing'}`}>
                        {statusLabel}
                      </span>
                    </div>
                    {run.status === 'running' && (
                      <div className="kb-eval-progress">
                        <div className="kb-eval-progress-bar" style={{ width: `${run.progress}%` }} />
                        <span>{run.current_case} / {run.total_cases}</span>
                      </div>
                    )}
                    {run.status === 'completed' && run.report && (
                      <div className="kb-eval-run-metrics">
                        <span>Recall@10: {formatPercent(run.report.avg_recall_at_10)}</span>
                        <span>nDCG@10: {formatPercent(run.report.avg_ndcg_at_10)}</span>
                        <span>文档命中: {formatPercent(run.report.document_hit_rate)}</span>
                      </div>
                    )}
                    {run.error_message && (
                      <div className="kb-eval-run-error">{run.error_message}</div>
                    )}
                    <div className="kb-eval-run-meta">
                      <span>{new Date(run.created_at).toLocaleString()}</span>
                      {run.completed_at && (
                        <span>耗时 {Math.round((new Date(run.completed_at).getTime() - new Date(run.started_at!).getTime()) / 1000)}秒</span>
                      )}
                    </div>
                  </div>
                  <div className="kb-eval-run-actions">
                    {run.status === 'completed' && runs.indexOf(run) > 0 && (
                      <button
                        className="kb-text-button"
                        onClick={() => handleCompare(run.id)}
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
      {selectedRunId && selectedRun && (
        <div className="kb-eval-report">
          <div className="kb-eval-section-title">
            <span>测评报告</span>
            <button className="kb-text-button" onClick={() => {
              setSelectedRunId(null)
              setSelectedRun(null)
              setCompareMode(false)
            }}>
              关闭
            </button>
          </div>

          {loadingRun ? (
            <div className="kb-empty">加载中…</div>
          ) : selectedRun.status === 'completed' && selectedRun.report ? (
            <>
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
                    <span>失败Case ({failedResults.length})</span>
                    <label>
                      <input
                        type="checkbox"
                        checked={showFailedOnly}
                        onChange={(e) => setShowFailedOnly(e.target.checked)}
                      />
                      只看失败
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
                  displayResults.map((result, index) => (
                    <div
                      key={index}
                      className={`kb-eval-result-item${result.error || result.recall_at_10 < 0.5 ? ' kb-eval-result-failed' : ''}`}
                    >
                      <div className="kb-eval-result-head">
                        <strong>Query: {result.query}</strong>
                        <span>Recall@10: {formatPercent(result.recall_at_10)}</span>
                      </div>
                      <div className="kb-eval-result-metrics">
                        <span>nDCG: {formatNumber(result.ndcg_at_10)}</span>
                        <span>MRR: {formatNumber(result.mrr_at_10)}</span>
                        <span>Precision@5: {formatNumber(result.precision_at_5)}</span>
                        {result.document_hit && <span className="kb-green">文档命中</span>}
                        {result.no_answer_correct && <span className="kb-green">正确拒识</span>}
                      </div>
                      {result.error && (
                        <div className="kb-eval-result-error">错误: {result.error}</div>
                      )}
                      {result.retrieved_keys.length > 0 && (
                        <div className="kb-eval-result-chunks">
                          <span>召回片段: {result.retrieved_keys.slice(0, 5).join(', ')}</span>
                          {result.retrieved_keys.length > 5 && <span> ...及其他 {result.retrieved_keys.length - 5} 个</span>}
                        </div>
                      )}
                    </div>
                  ))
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
            <div className="kb-error">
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
