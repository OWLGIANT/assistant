/** 用户知识库、文档、索引片段与检索测试契约。 */

export type KnowledgeDocumentStatus = 'queued' | 'processing' | 'ready' | 'failed'
export type KnowledgeVisibility = 'private' | 'public'
export type KnowledgeDomainType = 'general' | 'product_support' | 'medical_health' | 'game_guide'

export const KNOWLEDGE_DOMAIN_LABELS: Record<KnowledgeDomainType, string> = {
  general: '通用资料',
  product_support: '产品售后',
  medical_health: '医疗健康',
  game_guide: '游戏攻略',
}

export interface KnowledgeBase {
  id: number
  owner_id: string
  name: string
  description: string
  visibility: KnowledgeVisibility
  enabled: boolean
  domain_type: KnowledgeDomainType
  is_owner: boolean
  created_at: string
  updated_at: string
}

export interface KnowledgeDocument {
  id: number
  knowledge_base_id: number
  path: string
  title: string
  source_format: string
  status: KnowledgeDocumentStatus
  revision: number
  chunk_count: number
  embedding_model: string
  error_message: string
  created_at: string
  updated_at: string
  indexed_at: string | null
  chunk_size: number
  chunk_overlap: number
  min_chunk_chars: number
  heading_level: number
  faq_mode: boolean
  contextual_enrichment: boolean
  has_source: boolean
  game_version: string
  game_platform: string
  published_at: string | null
  medical_source: string
  medical_reviewer: string
  medical_reviewed_at: string | null
}

export interface KnowledgeDocumentMetadata {
  game_version?: string
  game_platform?: string
  published_at?: string | null
  medical_source?: string
  medical_reviewer?: string
  medical_reviewed_at?: string | null
}

export interface KnowledgeChunk {
  chunk_index: number
  section: string
  content: string
}

export interface KnowledgeDocumentDetail extends KnowledgeDocument {
  raw_text: string
  cleaned_text: string
  chunks: KnowledgeChunk[]
}

export interface KnowledgeDocumentList {
  items: KnowledgeDocument[]
  total: number
  ready: number
  failed: number
}

export interface KnowledgeUploadResult {
  items: KnowledgeDocument[]
  rejected: { filename: string; error: string }[]
  accepted: number
}

export interface KnowledgeRAGSettings {
  knowledge_enabled: boolean
  top_k: number
  candidate_k: number
  hybrid_enabled: boolean
  keyword_candidate_k: number
  keyword_min_coverage: number
  graph_enabled: boolean
  graph_candidate_k: number
  graph_min_coverage: number
  graph_llm_enabled: boolean
  graph_batch_chars: number
  rrf_k: number
  rerank_enabled: boolean
  rerank_candidate_k: number
  rerank_base_url: string
  rerank_model: string
  rerank_timeout: number
  min_similarity: number
  vector_recall_min_similarity: number
  vector_recall_threshold_enabled: boolean
  rerank_min_score: number
  final_token_budget: number
  per_document_chunk_cap: number
  adaptive_retrieval_enabled: boolean
  max_upload_mb: number
  parent_child_enabled: boolean
  parent_full_doc_chars: number
  parent_section_chars: number
  parent_window_neighbors: number
  parent_merge_ratio: number
  context_token_budget: number
}

export interface KnowledgeRuntimeInfo {
  embedding_configured: boolean
  embedding_model: string
  embedding_dimensions: number
}

export interface KnowledgeSearchHit {
  content: string
  /** 父子检索：该命中片段所属上下文的扩展级别 */
  context_mode?: 'document' | 'section' | 'window' | 'chunk'
  score: number
  source: string
  document_path: string
  section: string
  chunk_index: number
  document_id: number
  document_title: string
  knowledge_base_id: number
  knowledge_base_name: string
  rrf_score: number
  rerank_score?: number | null
  match_type: 'vector' | 'keyword' | 'hybrid' | 'graph'
  domain_type: KnowledgeDomainType
  game_version: string
  game_platform: string
  published_at: string | null
  medical_source: string
  medical_reviewer: string
  medical_reviewed_at: string | null
  graph_score: number
  recall_channels: ('vector' | 'keyword' | 'graph')[]
}

export interface KnowledgeRetrievalPipeline {
  vector_candidates: number
  keyword_candidates: number
  graph_candidates: number
  fused_candidates: number
  rerank_candidates: number
  rerank_enabled: boolean
  rerank_applied: boolean
  rerank_model: string
  rerank_error: string
  adaptive_queries?: string[] | null
}

export interface KnowledgeTraceCandidate {
  chunk_id: number
  document_id: number
  document_title: string
  document_path: string
  chunk_index: number
  section: string
  content_preview: string
  similarity: number
  coverage?: number
  graph_score?: number
  rrf_score?: number
  match_type?: string
  recall_channels?: ('vector' | 'keyword' | 'graph')[]
}

export interface KnowledgeTraceChannel {
  count: number
  candidates: KnowledgeTraceCandidate[]
}

export interface KnowledgeRerankTraceResult {
  index: number
  score: number
  chunk_id: number
  document_id: number
  document_title: string
  document_path: string
  chunk_index: number
}

export interface KnowledgeAdaptiveTrace {
  enabled: boolean
  intent: string
  identifiers: string[]
  entities: string[]
  exact_terms: string[]
  queries: string[]
  extra_searches: number
}

export interface KnowledgeContextUnit {
  document_id: number
  document_title: string
  /** document=整篇文档 section=命中章节 window=命中片段及相邻内容 chunk=仅命中片段 */
  mode: 'document' | 'section' | 'window' | 'chunk'
  section?: string
  tokens: number
  chunk_indexes: number[]
  hit_chunk_indexes: number[]
  content: string
}

export interface KnowledgeSearchTrace {
  query: string
  query_tokens: string[]
  unique_query_tokens: string[]
  effective_settings: Record<string, string | number | boolean>
  adaptive?: KnowledgeAdaptiveTrace | null
  search?: {
    query: string
    query_tokens: string[]
    unique_query_tokens: string[]
    options: Record<string, string | number | boolean>
    channels: Partial<Record<'vector' | 'keyword' | 'graph', KnowledgeTraceChannel>>
    fusion: {
      candidate_count: number
      limit: number
      truncated: boolean
      candidates: KnowledgeTraceCandidate[]
    }
  }
  rerank?: {
    enabled: boolean
    applied: boolean
    model: string
    candidate_count: number
    top_n: number
    error?: string
    results: KnowledgeRerankTraceResult[]
  }
  final?: {
    limit: number
    candidate_count: number
    returned_count: number
    chunk_ids: number[]
    token_budget?: number
    estimated_tokens?: number
    rerank_min_score?: number
    per_document_cap?: number
    filtered_by_score?: number
    deduplicated_count?: number
    strategy?: string
  }
}

export interface IngestPreviewChunk {
  index: number
  section: string
  content: string
  char_count: number
}

export interface IngestPreviewResult {
  chunk_count: number
  average_chars: number
  max_chars: number
  overlap_ratio: number
  warnings: string[]
  chunks: IngestPreviewChunk[]
}

export interface IngestParameters {
  chunk_size: number
  chunk_overlap: number
  min_chunk_chars: number
  heading_level: number
  faq_mode: boolean
  contextual_enrichment: boolean
}

export type IngestDefaults = IngestParameters

export interface KnowledgeAuditLog {
  action: string
  document_id: number
  document_path: string
  actor: string
  detail: string
  created_at: string
}

export interface KnowledgeQueryPlanQuery {
  role: 'original' | 'rewritten' | 'subquery' | string
  query: string
  status: string
  error?: string | null
  chunk_count: number
  pipeline: KnowledgeRetrievalPipeline
  trace?: KnowledgeSearchTrace | null
}

export interface KnowledgeQueryPlan {
  enabled: boolean
  applied: boolean
  model?: string
  intent?: string
  analysis?: string
  rewritten_query?: string
  entities: string[]
  aliases: string[]
  subqueries: string[]
  latency_ms: number
  fallback_reason?: string
  warnings: string[]
  queries: KnowledgeQueryPlanQuery[]
}

export interface KnowledgeSearchResult {
  status: 'disabled' | 'empty' | 'error' | 'no_match' | 'hits'
  error?: string | null
  query_embedding_model: string
  min_similarity?: number | null
  vector_recall_min_similarity?: number
  vector_recall_threshold_enabled?: boolean
  rerank_min_score?: number
  final_token_budget?: number
  per_document_chunk_cap?: number
  adaptive_retrieval_enabled?: boolean
  /** 父子检索：命中片段扩展后真正送给模型的上下文 */
  context_units?: KnowledgeContextUnit[]
  top_k: number
  chunks: KnowledgeSearchHit[]
  pipeline: KnowledgeRetrievalPipeline
  trace?: KnowledgeSearchTrace | null
  query_plan?: KnowledgeQueryPlan | null
}
