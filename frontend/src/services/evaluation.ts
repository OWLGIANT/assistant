/** 知识库测评API服务 */
import { request } from '@/services/http'
import type {
  CreateDatasetRequest,
  CreateDatasetResponse,
  ListDatasetsResponse,
  CreateRunRequest,
  CreateRunResponse,
  ListRunsRequest,
  ListRunsResponse,
  GetRunResponse,
} from '@/types/evaluation'

const BASE = '/v1/evaluation'

/** 上传测评集 */
export async function uploadEvaluationDataset(
  req: CreateDatasetRequest,
): Promise<CreateDatasetResponse> {
  const formData = new FormData()
  formData.append('file', req.file)
  formData.append('name', req.name)
  formData.append('description', req.description)
  if (req.knowledge_base_id !== undefined) {
    formData.append('knowledge_base_id', String(req.knowledge_base_id))
  }

  return request<CreateDatasetResponse>(`${BASE}/datasets`, {
    method: 'POST',
    body: formData,
  })
}

/** 列出测评集 */
export async function listEvaluationDatasets(
  userId: string,
  knowledgeBaseId?: number,
): Promise<ListDatasetsResponse> {
  const params = new URLSearchParams({ user_id: userId })
  if (knowledgeBaseId !== undefined) {
    params.append('knowledge_base_id', String(knowledgeBaseId))
  }
  return request<ListDatasetsResponse>(`${BASE}/datasets?${params}`)
}

/** 删除测评集 */
export async function deleteEvaluationDataset(datasetId: number, userId: string): Promise<void> {
  await request<void>(`${BASE}/datasets/${datasetId}?user_id=${userId}`, {
    method: 'DELETE',
  })
}

/** 下载测评集JSONL */
export async function downloadEvaluationDataset(datasetId: number): Promise<void> {
  const content = await request<string>(`${BASE}/datasets/${datasetId}/download`)
  const url = URL.createObjectURL(new Blob([content], { type: 'application/x-ndjson' }))
  const link = document.createElement('a')
  link.href = url
  link.download = `dataset-${datasetId}.jsonl`
  link.click()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

/** 创建测评任务 */
export async function createEvaluationRun(
  req: CreateRunRequest,
  userId: string,
): Promise<CreateRunResponse> {
  return request<CreateRunResponse>(`${BASE}/runs`, {
    method: 'POST',
    body: { ...req, user_id: userId },
  })
}

/** 列出测评任务 */
export async function listEvaluationRuns(
  userId: string,
  req: ListRunsRequest = {},
): Promise<ListRunsResponse> {
  const params = new URLSearchParams({ user_id: userId })
  if (req.dataset_id !== undefined) {
    params.append('dataset_id', String(req.dataset_id))
  }
  if (req.knowledge_base_id !== undefined) {
    params.append('knowledge_base_id', String(req.knowledge_base_id))
  }
  if (req.status) {
    params.append('status', req.status)
  }
  if (req.limit !== undefined) {
    params.append('limit', String(req.limit))
  }
  if (req.offset !== undefined) {
    params.append('offset', String(req.offset))
  }
  return request<ListRunsResponse>(`${BASE}/runs?${params}`)
}

/** 获取测评任务详情（含报告） */
export async function getEvaluationRun(runId: number, userId: string): Promise<GetRunResponse> {
  const response = await request<GetRunResponse>(`${BASE}/runs/${runId}?user_id=${userId}`)
  // 将 report 和 results 合并到 run.report 中（保持兼容性）
  if (response.report && response.results) {
    response.run.report = { ...response.report, results: response.results }
  }
  return response
}

/** 取消测评任务 */
export async function cancelEvaluationRun(runId: number, userId: string): Promise<void> {
  await request<void>(`${BASE}/runs/${runId}/cancel`, {
    method: 'POST',
    body: { user_id: userId },
  })
}

/** 删除测评任务 */
export async function deleteEvaluationRun(runId: number, userId: string): Promise<void> {
  await request<void>(`${BASE}/runs/${runId}?user_id=${userId}`, {
    method: 'DELETE',
  })
}
