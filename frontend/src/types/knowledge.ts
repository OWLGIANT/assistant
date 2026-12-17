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
  max_upload_mb: number
}

export interface KnowledgeRuntimeInfo {
  embedding_configured: boolean
  embedding_model: string
  embedding_dimensions: number
}

export interface KnowledgeSearchHit {
  content: string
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

export interface KnowledgeSearchResult {
  status: 'disabled' | 'empty' | 'error' | 'no_match' | 'hits'
  query_embedding_model: string
  min_similarity: number
  top_k: number
  chunks: KnowledgeSearchHit[]
  pipeline: KnowledgeRetrievalPipeline
}
