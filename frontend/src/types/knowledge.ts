/** 共享知识库文档、索引片段与检索测试契约。 */

export type KnowledgeDocumentStatus = 'queued' | 'processing' | 'ready' | 'failed'

export interface KnowledgeDocument {
  id: number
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

export interface KnowledgeSearchHit {
  content: string
  score: number
  source: string
  document_path: string
  section: string
  chunk_index: number
  document_id: number
  document_title: string
  rrf_score: number
  rerank_score?: number | null
  match_type: 'vector' | 'keyword' | 'hybrid'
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
  chunks: KnowledgeSearchHit[]
}
