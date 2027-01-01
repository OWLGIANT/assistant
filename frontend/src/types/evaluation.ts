/** 知识库测评相关类型定义 */

// 测评集中的多跳检索步骤
export interface EvaluationHop {
  query: string
  keys: string[]
}

// 测评集中的标注样本
export interface EvaluationCase {
  hops?: EvaluationHop[]
  query: string
  relevant_chunk_keys?: string[]
  relevant_document_ids?: number[]
  relevant_document_keys?: string[]
  expected_intent?: string
  expected_no_answer?: boolean
  notes?: string
}

// 测评集
export interface EvaluationDataset {
  id: number
  user_id: string
  knowledge_base_id: number | null
  name: string
  description: string
  file_name: string
  case_count: number
  created_at: string
  updated_at: string
}

// 测评任务状态
export type EvaluationRunStatus = 'pending' | 'running' | 'completed' | 'failed'

// 测评任务
export interface EvaluationRun {
  id: number
  user_id: string
  dataset_id: number
  knowledge_base_id: number | null
  status: EvaluationRunStatus
  config_snapshot: EvaluationConfig
  progress: number // 0-100
  current_case: number
  total_cases: number
  started_at: string | null
  completed_at: string | null
  error_message: string | null
  report: EvaluationReport | null
  created_at: string
  // 列表接口 JOIN 出的核心指标（详情接口走 report 对象）
  avg_recall_at_10?: number | null
  avg_ndcg_at_10?: number | null
  document_hit_rate?: number | null
}

// 测评配置快照
export interface EvaluationConfig {
  top_k: number
  min_similarity: number
  rerank_enabled: boolean
  rerank_model: string
  hybrid_enabled: boolean
  graph_enabled: boolean
  adaptive_retrieval_enabled: boolean
  // ... 其他RAG配置
}

// 测评报告
export interface EvaluationReport {
  cases: number
  successful_cases: number
  chunk_labeled_cases: number
  document_labeled_cases: number
  no_answer_cases: number

  // 核心指标
  avg_recall_at_5: number
  avg_recall_at_10: number
  avg_recall_at_30: number
  avg_precision_at_5: number
  avg_mrr_at_10: number
  avg_ndcg_at_10: number
  document_hit_rate: number
  avg_document_recall_at_10: number
  avg_document_mrr_at_10: number
  no_answer_accuracy: number
  intent_accuracy: number

  // 详细结果
  results: QueryEvaluationResult[]
}

// 单条查询测评结果
export interface QueryEvaluationResult {
  hop_hits?: boolean[]
  query: string
  intent: string
  retrieved_keys: string[]
  retrieved_doc_ids: number[]

  recall_at_5: number
  recall_at_10: number
  recall_at_30: number
  precision_at_5: number
  mrr_at_10: number
  ndcg_at_10: number

  document_hit: boolean
  document_recall_at_10: number
  document_mrr_at_10: number

  expected_no_answer: boolean
  no_answer_correct: boolean
  expected_intent_hit: boolean

  error: string | null

  // 原始标注信息，用于详细展示
  relevant_chunk_keys?: string[]
  relevant_document_ids?: number[]
  relevant_document_keys?: string[]
  hops?: { query: string; keys: string[] }[]
}

// API请求/响应
export interface CreateDatasetRequest {
  name: string
  description: string
  knowledge_base_id?: number
  file: File
}

export interface CreateDatasetResponse {
  dataset: EvaluationDataset
  warnings: string[]
}

export interface ListDatasetsResponse {
  items: EvaluationDataset[]
  total: number
}

export interface CreateRunRequest {
  dataset_id: number
  knowledge_base_id?: number
  config_override?: Partial<EvaluationConfig>
}

export interface CreateRunResponse {
  run: EvaluationRun
}

export interface ListRunsRequest {
  dataset_id?: number
  knowledge_base_id?: number
  status?: EvaluationRunStatus
  limit?: number
  offset?: number
}

export interface ListRunsResponse {
  items: EvaluationRun[]
  total: number
}

export interface GetRunResponse {
  run: EvaluationRun
  report?: EvaluationReport
  results?: QueryEvaluationResult[]
  cases?: EvaluationCase[]
}

// 对比结果
export interface ComparisonResult {
  baseline: EvaluationReport
  current: EvaluationReport
  deltas: {
    recall_at_10: number
    ndcg_at_10: number
    document_hit_rate: number
    no_answer_accuracy: number
  }
}
