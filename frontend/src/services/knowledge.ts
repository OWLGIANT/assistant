/** 知识库管理 API：上传、校对、重建、删除和检索测试。 */

import { request } from '@/services/http'
import type {
  KnowledgeBase,
  KnowledgeDocument,
  KnowledgeDocumentDetail,
  KnowledgeDocumentList,
  IngestParameters,
  IngestDefaults,
  IngestPreviewResult,
  KnowledgeAuditLog,
  KnowledgeSearchResult,
  KnowledgeUploadResult,
  KnowledgeRAGSettings,
  KnowledgeRuntimeInfo,
  KnowledgeDomainType,
  KnowledgeDocumentMetadata,
} from '@/types/knowledge'

const BASE = '/v1/knowledge'

function withUser(path: string, userId: string, extra?: URLSearchParams): string {
  const query = extra ?? new URLSearchParams()
  if (userId) query.set('user_id', userId)
  const value = query.toString()
  return `${path}${value ? `?${value}` : ''}`
}

export async function listKnowledgeBases(userId: string): Promise<KnowledgeBase[]> {
  const result = await request<{ items: KnowledgeBase[] }>(
    withUser(`${BASE}/bases`, userId),
  )
  return result.items
}

export async function createKnowledgeBase(
  userId: string,
  body: {
    name: string
    description?: string
    visibility: 'private' | 'public'
    domain_type?: KnowledgeDomainType
  },
): Promise<KnowledgeBase> {
  return request<KnowledgeBase>(withUser(`${BASE}/bases`, userId), {
    method: 'POST',
    body,
  })
}

export async function updateKnowledgeBase(
  userId: string,
  knowledgeBaseId: number,
  body: Partial<Pick<KnowledgeBase, 'name' | 'description' | 'visibility' | 'enabled' | 'domain_type'>>,
): Promise<KnowledgeBase> {
  return request<KnowledgeBase>(
    withUser(`${BASE}/bases/${knowledgeBaseId}`, userId),
    { method: 'PATCH', body },
  )
}

export async function deleteKnowledgeBase(
  userId: string,
  knowledgeBaseId: number,
): Promise<void> {
  await request<{ message: string }>(
    withUser(`${BASE}/bases/${knowledgeBaseId}`, userId),
    { method: 'DELETE' },
  )
}

export async function listSessionKnowledgeBases(
  userId: string,
  sessionId: string,
): Promise<number[]> {
  const result = await request<{ knowledge_base_ids: number[] }>(
    withUser(`${BASE}/sessions/${encodeURIComponent(sessionId)}/knowledge-bases`, userId),
  )
  return result.knowledge_base_ids
}

export async function bindSessionKnowledgeBases(
  userId: string,
  sessionId: string,
  knowledgeBaseIds: number[],
): Promise<number[]> {
  const result = await request<{ knowledge_base_ids: number[] }>(
    withUser(`${BASE}/sessions/${encodeURIComponent(sessionId)}/knowledge-bases`, userId),
    { method: 'PUT', body: { knowledge_base_ids: knowledgeBaseIds } },
  )
  return result.knowledge_base_ids
}

export async function listAgentKnowledgeBases(
  userId: string,
  agentId: string,
): Promise<number[]> {
  const result = await request<{ knowledge_base_ids: number[] }>(
    withUser(`${BASE}/agents/${encodeURIComponent(agentId)}/knowledge-bases`, userId),
  )
  return result.knowledge_base_ids
}

export async function bindAgentKnowledgeBases(
  userId: string,
  agentId: string,
  knowledgeBaseIds: number[],
): Promise<number[]> {
  const result = await request<{ knowledge_base_ids: number[] }>(
    withUser(`${BASE}/agents/${encodeURIComponent(agentId)}/knowledge-bases`, userId),
    { method: 'PUT', body: { knowledge_base_ids: knowledgeBaseIds } },
  )
  return result.knowledge_base_ids
}

export async function listKnowledgeDocuments(
  userId: string,
  knowledgeBaseId?: number,
): Promise<KnowledgeDocumentList> {
  const query = new URLSearchParams()
  if (knowledgeBaseId !== undefined) query.set('knowledge_base_id', String(knowledgeBaseId))
  return request<KnowledgeDocumentList>(
    withUser(`${BASE}/documents`, userId, query),
  )
}

export async function getIngestDefaults(userId = ''): Promise<IngestDefaults> {
  return request<IngestDefaults>(withUser(`${BASE}/ingest-defaults`, userId))
}

export async function saveIngestDefaults(
  parameters: IngestParameters,
  userId = '',
): Promise<IngestDefaults> {
  return request<IngestDefaults>(withUser(`${BASE}/ingest-defaults`, userId), {
    method: 'PUT',
    body: parameters,
  })
}

export async function getRAGSettings(userId = ''): Promise<KnowledgeRAGSettings> {
  return request<KnowledgeRAGSettings>(withUser(`${BASE}/rag-settings`, userId))
}

export async function saveRAGSettings(
  settings: KnowledgeRAGSettings,
  userId = '',
): Promise<KnowledgeRAGSettings> {
  return request<KnowledgeRAGSettings>(withUser(`${BASE}/rag-settings`, userId), {
    method: 'PUT',
    body: settings,
  })
}

export async function getKnowledgeRuntimeInfo(): Promise<KnowledgeRuntimeInfo> {
  return request<KnowledgeRuntimeInfo>(`${BASE}/runtime-info`)
}

export async function uploadKnowledgeDocuments(
  files: File[],
  parameters?: IngestParameters,
  userId = '',
  knowledgeBaseId?: number,
): Promise<KnowledgeUploadResult> {
  const body = new FormData()
  if (knowledgeBaseId !== undefined) {
    body.append('knowledge_base_id', String(knowledgeBaseId))
  }
  for (const file of files) body.append('files', file)
  if (parameters) {
    for (const [key, value] of Object.entries(parameters)) {
      body.append(key, String(value))
    }
  }
  return request<KnowledgeUploadResult>(withUser(`${BASE}/documents/upload`, userId), {
    method: 'POST',
    body,
    timeoutMs: 120_000,
  })
}

export async function reloadKnowledgeSource(
  documentId: number,
  userId = '',
): Promise<KnowledgeDocument> {
  const result = await request<{ message: string; document: KnowledgeDocument }>(
    withUser(`${BASE}/documents/${documentId}/reload-source`, userId),
    { method: 'POST' },
  )
  return result.document
}

export async function getKnowledgeDocument(
  documentId: number,
  userId = '',
): Promise<KnowledgeDocumentDetail> {
  return request<KnowledgeDocumentDetail>(
    withUser(`${BASE}/documents/${documentId}`, userId),
  )
}

export async function updateKnowledgeDocument(
  documentId: number,
  title: string,
  cleanedText: string,
  parameters: IngestParameters,
  userId = '',
): Promise<KnowledgeDocument> {
  return request<KnowledgeDocument>(withUser(`${BASE}/documents/${documentId}`, userId), {
    method: 'PUT',
    body: { title, cleaned_text: cleanedText, ...parameters },
    timeoutMs: 60_000,
  })
}

export async function updateKnowledgeDocumentMetadata(
  documentId: number,
  metadata: KnowledgeDocumentMetadata,
  userId = '',
): Promise<KnowledgeDocument> {
  return request<KnowledgeDocument>(
    withUser(`${BASE}/documents/${documentId}/metadata`, userId),
    { method: 'PATCH', body: metadata },
  )
}

export async function previewDocumentIngest(
  documentId: number,
  cleanedText: string,
  parameters: IngestParameters,
  userId = '',
): Promise<IngestPreviewResult> {
  return request<IngestPreviewResult>(
    withUser(`${BASE}/documents/${documentId}/ingest-preview`, userId),
    {
      method: 'POST',
      body: { text: cleanedText, ...parameters },
      timeoutMs: 60_000,
    },
  )
}

export async function retryKnowledgeDocument(
  documentId: number,
  userId = '',
): Promise<KnowledgeDocument> {
  const result = await request<{ message: string; document: KnowledgeDocument }>(
    withUser(`${BASE}/documents/${documentId}/retry`, userId),
    { method: 'POST' },
  )
  return result.document
}

export async function deleteKnowledgeDocument(
  documentId: number,
  userId = '',
): Promise<void> {
  await request<{ message: string }>(withUser(`${BASE}/documents/${documentId}`, userId), {
    method: 'DELETE',
  })
}

export async function listKnowledgeAuditLogs(
  userId = '',
  knowledgeBaseId?: number,
): Promise<KnowledgeAuditLog[]> {
  const query = new URLSearchParams()
  if (knowledgeBaseId !== undefined) query.set('knowledge_base_id', String(knowledgeBaseId))
  const result = await request<{ items: KnowledgeAuditLog[] }>(
    withUser(`${BASE}/audit-logs`, userId, query),
  )
  return result.items
}

export async function testKnowledgeRetrieval(
  query: string,
  topK?: number,
  minSimilarity?: number,
  userId = '',
  knowledgeBaseId?: number,
  useLLMQueryPlan = false,
  rerankMinScore?: number,
): Promise<KnowledgeSearchResult> {
  return request<KnowledgeSearchResult>(withUser(`${BASE}/retrieve-test`, userId), {
    method: 'POST',
    body: {
      query,
      knowledge_base_id: knowledgeBaseId ?? null,
      top_k: topK ?? null,
      min_similarity: minSimilarity ?? null,
      rerank_min_score: rerankMinScore ?? null,
      use_llm_query_plan: useLLMQueryPlan,
    },
    timeoutMs: useLLMQueryPlan ? 120_000 : 60_000,
  })
}
