/** 知识库管理 API：上传、校对、重建、删除和检索测试。 */

import { request } from '@/services/http'
import type {
  KnowledgeDocument,
  KnowledgeDocumentDetail,
  KnowledgeDocumentList,
  IngestParameters,
  IngestDefaults,
  IngestPreviewResult,
  KnowledgeAuditLog,
  KnowledgeSearchResult,
  KnowledgeUploadResult,
} from '@/types/knowledge'

const BASE = '/v1/knowledge'

export async function listKnowledgeDocuments(): Promise<KnowledgeDocumentList> {
  return request<KnowledgeDocumentList>(`${BASE}/documents`)
}

export async function getIngestDefaults(): Promise<IngestDefaults> {
  return request<IngestDefaults>(`${BASE}/ingest-defaults`)
}

export async function saveIngestDefaults(
  parameters: IngestParameters,
): Promise<IngestDefaults> {
  return request<IngestDefaults>(`${BASE}/ingest-defaults`, {
    method: 'PUT',
    body: parameters,
  })
}

export async function uploadKnowledgeDocuments(
  files: File[],
  parameters?: IngestParameters,
): Promise<KnowledgeUploadResult> {
  const body = new FormData()
  for (const file of files) body.append('files', file)
  if (parameters) {
    for (const [key, value] of Object.entries(parameters)) {
      body.append(key, String(value))
    }
  }
  return request<KnowledgeUploadResult>(`${BASE}/documents/upload`, {
    method: 'POST',
    body,
    timeoutMs: 120_000,
  })
}

export async function reloadKnowledgeSource(
  documentId: number,
): Promise<KnowledgeDocument> {
  const result = await request<{ message: string; document: KnowledgeDocument }>(
    `${BASE}/documents/${documentId}/reload-source`,
    { method: 'POST' },
  )
  return result.document
}

export async function getKnowledgeDocument(
  documentId: number,
): Promise<KnowledgeDocumentDetail> {
  return request<KnowledgeDocumentDetail>(`${BASE}/documents/${documentId}`)
}

export async function updateKnowledgeDocument(
  documentId: number,
  title: string,
  cleanedText: string,
  parameters: IngestParameters,
): Promise<KnowledgeDocument> {
  return request<KnowledgeDocument>(`${BASE}/documents/${documentId}`, {
    method: 'PUT',
    body: { title, cleaned_text: cleanedText, ...parameters },
    timeoutMs: 60_000,
  })
}

export async function previewDocumentIngest(
  documentId: number,
  cleanedText: string,
  parameters: IngestParameters,
): Promise<IngestPreviewResult> {
  return request<IngestPreviewResult>(
    `${BASE}/documents/${documentId}/ingest-preview`,
    {
      method: 'POST',
      body: { text: cleanedText, ...parameters },
      timeoutMs: 60_000,
    },
  )
}

export async function retryKnowledgeDocument(
  documentId: number,
): Promise<KnowledgeDocument> {
  const result = await request<{ message: string; document: KnowledgeDocument }>(
    `${BASE}/documents/${documentId}/retry`,
    { method: 'POST' },
  )
  return result.document
}

export async function deleteKnowledgeDocument(documentId: number): Promise<void> {
  await request<{ message: string }>(`${BASE}/documents/${documentId}`, {
    method: 'DELETE',
  })
}

export async function listKnowledgeAuditLogs(): Promise<KnowledgeAuditLog[]> {
  const result = await request<{ items: KnowledgeAuditLog[] }>(
    `${BASE}/audit-logs`,
  )
  return result.items
}

export async function testKnowledgeRetrieval(
  query: string,
  topK: number,
  minSimilarity?: number,
): Promise<KnowledgeSearchResult> {
  return request<KnowledgeSearchResult>(`${BASE}/retrieve-test`, {
    method: 'POST',
    body: {
      query,
      top_k: topK,
      min_similarity: minSimilarity ?? null,
    },
    timeoutMs: 60_000,
  })
}
