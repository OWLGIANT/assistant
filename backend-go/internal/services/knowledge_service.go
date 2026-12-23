// Package services 知识库业务：文档上传/索引/校对/检索测试/审计。
// 对齐 Python app/services/knowledge.py 的核心链路。
package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"regexp"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/keywords"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/rag"
	"github.com/pgvector/pgvector-go"
)

// KnowledgeService 知识库业务。
type KnowledgeService struct {
	store     *store.Store
	cfg       *config.Settings
	retriever *rag.Retriever
	embClient *llm.EmbeddingClient
}

// NewKnowledgeService 创建知识库服务。
func NewKnowledgeService(st *store.Store, cfg *config.Settings) *KnowledgeService {
	return &KnowledgeService{
		store: st, cfg: cfg,
		retriever: rag.NewRetriever(st, cfg),
		embClient: llm.NewEmbeddingClient(cfg),
	}
}

// ActorUserID 空用户回退 local。
func ActorUserID(userID string) string {
	if userID == "" {
		return "local"
	}
	return userID
}

// documentSummary 把文档行转为 API 结构（chunk_size 等为 0/-1 时回退环境默认值）。
func (s *KnowledgeService) documentSummary(d *models.KnowledgeDocument) map[string]interface{} {
	return map[string]interface{}{
		"id": d.ID, "knowledge_base_id": d.KnowledgeBaseID, "path": d.Path,
		"title": d.Title, "source_format": d.SourceFormat, "status": d.Status,
		"content_hash": d.ContentHash, "embedding_model": d.EmbeddingModel,
		"revision": d.Revision, "chunk_count": d.ChunkCount,
		"error_message": d.ErrorMessage, "created_at": d.CreatedAt,
		"updated_at": d.UpdatedAt, "indexed_at": d.IndexedAt,
		"chunk_size": orDefault(d.ChunkSize, s.cfg.KnowledgeChunkSize, 700),
		"chunk_overlap": orDefault(d.ChunkOverlap, s.cfg.KnowledgeChunkOverlap, 100),
		"min_chunk_chars": orDefault(d.MinChunkChars, s.cfg.KnowledgeMinChunkChars, 80),
		"heading_level": orDefault(d.HeadingLevel, 6, 6),
		"faq_mode": d.FAQMode, "contextual_enrichment": d.ContextualEnrichment,
		"has_source": len(d.SourceContent) > 0,
		"game_version": d.GameVersion, "game_platform": d.GamePlatform,
		"published_at": d.PublishedAt, "medical_source": d.MedicalSource,
		"medical_reviewer": d.MedicalReviewer, "medical_reviewed_at": d.MedicalReviewedAt,
	}
}

func orDefault(value, fallback, hardDefault int) int {
	if value > 0 {
		return value
	}
	if fallback > 0 {
		return fallback
	}
	return hardDefault
}

// EnsureDefaultKB 返回用户的第一个库，没有时创建默认私有库。
func (s *KnowledgeService) EnsureDefaultKB(userID string) (int64, error) {
	return s.store.EnsureDefaultKnowledgeBase(ActorUserID(userID))
}

// GetRuntimeInfo 查看 Embedding 模型与维度。
func (s *KnowledgeService) GetRuntimeInfo() map[string]interface{} {
	return map[string]interface{}{
		"embedding_configured": s.embClient.IsConfigured(),
		"embedding_model":      s.cfg.EmbeddingModel,
		"embedding_dimensions": s.cfg.EmbeddingDimensions,
	}
}

// ListBases 列出可见知识库。
func (s *KnowledgeService) ListBases(userID string) ([]*store.KnowledgeBaseSummary, error) {
	return s.store.ListVisibleKnowledgeBases(userID)
}

// CreateBase 创建知识库。
func (s *KnowledgeService) CreateBase(userID string, req map[string]interface{}) (*store.KnowledgeBaseSummary, error) {
	name, _ := req["name"].(string)
	if name == "" {
		return nil, errUnprocessable("name 不能为空")
	}
	description, _ := req["description"].(string)
	visibility, _ := req["visibility"].(string)
	domainType, _ := req["domain_type"].(string)
	enabled := true
	if v, ok := req["enabled"].(bool); ok {
		enabled = v
	}
	return s.store.CreateKnowledgeBase(ActorUserID(userID), name, description, visibility, enabled, domainType)
}

// UpdateBase 更新知识库（仅所有者）。
func (s *KnowledgeService) UpdateBase(kbID int64, userID string, req map[string]interface{}) (*store.KnowledgeBaseSummary, error) {
	row, err := s.store.GetKnowledgeBase(kbID, ActorUserID(userID))
	if err != nil || row == nil {
		return nil, errNotFound("知识库不存在")
	}
	if !row.IsOwner {
		return nil, errForbidden("仅所有者可修改知识库")
	}
	values := map[string]interface{}{}
	for key, allowed := range map[string]bool{"name": true, "description": true, "visibility": true, "enabled": true, "domain_type": true} {
		if v, ok := req[key]; ok && allowed {
			values[key] = v
		}
	}
	return s.store.UpdateKnowledgeBase(kbID, values)
}

// DeleteBase 删除知识库（仅所有者）。
func (s *KnowledgeService) DeleteBase(kbID int64, userID string) (string, error) {
	row, err := s.store.GetKnowledgeBase(kbID, ActorUserID(userID))
	if err != nil || row == nil {
		return "", errNotFound("知识库不存在")
	}
	if !row.IsOwner {
		return "", errForbidden("仅所有者可删除知识库")
	}
	count, err := s.store.DeleteKnowledgeBase(kbID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("知识库已删除，同时清理 %d 份文档", count), nil
}

// BindSessionKBs 整体替换会话绑定。
func (s *KnowledgeService) BindSessionKBs(sessionID, userID string, kbIDs []int64) ([]int64, error) {
	valid, err := s.validateBindingIDs(ActorUserID(userID), kbIDs)
	if err != nil {
		return nil, err
	}
	if err := s.store.SetSessionKnowledgeBases(sessionID, valid); err != nil {
		return nil, err
	}
	return valid, nil
}

// GetSessionKBs 读取会话显式绑定或 Agent 默认绑定。
func (s *KnowledgeService) GetSessionKBs(sessionID, userID string) ([]int64, error) {
	actor := ActorUserID(userID)
	if chatSession, err := s.store.GetChatSession(sessionID, actor); err == nil && chatSession != nil && chatSession.KnowledgeBasesConfigured {
		return s.store.ListSessionKnowledgeBaseIDs(sessionID)
	}
	return s.store.ListAgentKnowledgeBaseIDs(actor, "llm")
}

// BindAgentKBs 设置 Agent 默认绑定。
func (s *KnowledgeService) BindAgentKBs(agentID, userID string, kbIDs []int64) ([]int64, error) {
	valid, err := s.validateBindingIDs(ActorUserID(userID), kbIDs)
	if err != nil {
		return nil, err
	}
	if err := s.store.SetAgentKnowledgeBases(ActorUserID(userID), agentID, valid); err != nil {
		return nil, err
	}
	return valid, nil
}

// GetAgentKBs 读取 Agent 默认绑定。
func (s *KnowledgeService) GetAgentKBs(agentID, userID string) ([]int64, error) {
	return s.store.ListAgentKnowledgeBaseIDs(ActorUserID(userID), agentID)
}

func (s *KnowledgeService) validateBindingIDs(userID string, ids []int64) ([]int64, error) {
	bases, err := s.store.ListVisibleKnowledgeBases(userID)
	if err != nil {
		return nil, err
	}
	visible := make(map[int64]struct{}, len(bases))
	for _, b := range bases {
		visible[b.ID] = struct{}{}
	}
	out := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{})
	for _, id := range ids {
		if _, ok := visible[id]; !ok {
			return nil, errUnprocessable(fmt.Sprintf("知识库不可用: %d", id))
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, nil
}

// ---------- 入库默认值与 RAG 配置 ----------

// GetIngestDefaults 获取默认切分参数。
func (s *KnowledgeService) GetIngestDefaults(userID string) (map[string]interface{}, error) {
	row, err := s.store.GetUserIngestDefaults(ActorUserID(userID))
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"chunk_size": row.ChunkSize, "chunk_overlap": row.ChunkOverlap,
		"min_chunk_chars": row.MinChunkChars, "heading_level": row.HeadingLevel,
		"faq_mode": row.FAQMode, "contextual_enrichment": row.ContextualEnrichment,
	}, nil
}

// SaveIngestDefaults 保存默认切分参数。
func (s *KnowledgeService) SaveIngestDefaults(userID string, values map[string]interface{}) (map[string]interface{}, error) {
	allowed := map[string]bool{"chunk_size": true, "chunk_overlap": true, "min_chunk_chars": true,
		"heading_level": true, "faq_mode": true, "contextual_enrichment": true}
	filtered := map[string]interface{}{}
	for k, v := range values {
		if allowed[k] {
			filtered[k] = v
		}
	}
	row, err := s.store.SaveUserIngestDefaults(ActorUserID(userID), filtered)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"chunk_size": row.ChunkSize, "chunk_overlap": row.ChunkOverlap,
		"min_chunk_chars": row.MinChunkChars, "heading_level": row.HeadingLevel,
		"faq_mode": row.FAQMode, "contextual_enrichment": row.ContextualEnrichment,
	}, nil
}

// GetRAGSettings 读取召回、融合、rerank、图谱和上传策略。
func (s *KnowledgeService) GetRAGSettings(userID string) (map[string]interface{}, error) {
	row, err := s.store.GetUserIngestDefaults(ActorUserID(userID))
	if err != nil {
		return nil, err
	}
	env := rag.EnvRAGSettings(s.cfg)
	out := map[string]interface{}{
		"knowledge_enabled": env.KnowledgeEnabled, "top_k": env.TopK,
		"candidate_k": env.CandidateK, "hybrid_enabled": env.HybridEnabled,
		"keyword_candidate_k": env.KeywordCandidateK, "keyword_min_coverage": env.KeywordMinCoverage,
		"graph_enabled": env.GraphEnabled, "graph_candidate_k": env.GraphCandidateK,
		"graph_min_coverage": env.GraphMinCoverage, "graph_llm_enabled": env.GraphLLMEnabled,
		"graph_batch_chars": env.GraphBatchChars, "rrf_k": env.RRFK,
		"rerank_enabled": env.RerankEnabled, "rerank_candidate_k": env.RerankCandidateK,
		"rerank_base_url": env.RerankBaseURL, "rerank_model": env.RerankModel,
		"rerank_timeout": env.RerankTimeout, "min_similarity": env.MinSimilarity,
		"max_upload_mb": env.MaxUploadMB,
	}
	pick := func(key string, ptr interface{}) {}
	_ = pick
	if row.KnowledgeEnabled != nil {
		out["knowledge_enabled"] = *row.KnowledgeEnabled
	}
	if row.TopK != nil {
		out["top_k"] = *row.TopK
	}
	if row.CandidateK != nil {
		out["candidate_k"] = *row.CandidateK
	}
	if row.HybridEnabled != nil {
		out["hybrid_enabled"] = *row.HybridEnabled
	}
	if row.KeywordCandidateK != nil {
		out["keyword_candidate_k"] = *row.KeywordCandidateK
	}
	if row.KeywordMinCoverage != nil {
		out["keyword_min_coverage"] = *row.KeywordMinCoverage
	}
	if row.GraphEnabled != nil {
		out["graph_enabled"] = *row.GraphEnabled
	}
	if row.GraphCandidateK != nil {
		out["graph_candidate_k"] = *row.GraphCandidateK
	}
	if row.GraphMinCoverage != nil {
		out["graph_min_coverage"] = *row.GraphMinCoverage
	}
	if row.GraphLLMEnabled != nil {
		out["graph_llm_enabled"] = *row.GraphLLMEnabled
	}
	if row.GraphBatchChars != nil {
		out["graph_batch_chars"] = *row.GraphBatchChars
	}
	if row.RRFK != nil {
		out["rrf_k"] = *row.RRFK
	}
	if row.RerankEnabled != nil {
		out["rerank_enabled"] = *row.RerankEnabled
	}
	if row.RerankCandidateK != nil {
		out["rerank_candidate_k"] = *row.RerankCandidateK
	}
	if row.RerankBaseURL != nil {
		out["rerank_base_url"] = *row.RerankBaseURL
	}
	if row.RerankModel != nil {
		out["rerank_model"] = *row.RerankModel
	}
	if row.RerankTimeout != nil {
		out["rerank_timeout"] = *row.RerankTimeout
	}
	if row.MinSimilarity != nil {
		out["min_similarity"] = *row.MinSimilarity
	}
	if row.MaxUploadMB != nil {
		out["max_upload_mb"] = *row.MaxUploadMB
	}
	return out, nil
}

// SaveRAGSettings 保存 RAG 策略。
func (s *KnowledgeService) SaveRAGSettings(userID string, values map[string]interface{}) (map[string]interface{}, error) {
	allowed := map[string]bool{"knowledge_enabled": true, "top_k": true, "candidate_k": true,
		"hybrid_enabled": true, "keyword_candidate_k": true, "keyword_min_coverage": true,
		"graph_enabled": true, "graph_candidate_k": true, "graph_min_coverage": true,
		"graph_llm_enabled": true, "graph_batch_chars": true, "rrf_k": true,
		"rerank_enabled": true, "rerank_candidate_k": true, "rerank_base_url": true,
		"rerank_model": true, "rerank_timeout": true, "min_similarity": true, "max_upload_mb": true}
	filtered := map[string]interface{}{}
	for k, v := range values {
		if allowed[k] {
			filtered[k] = v
		}
	}
	if _, err := s.store.SaveUserIngestDefaults(ActorUserID(userID), filtered); err != nil {
		return nil, err
	}
	return s.GetRAGSettings(userID)
}

// ---------- 文档管理 ----------

// ListDocuments 列出可见资料及索引状态。
func (s *KnowledgeService) ListDocuments(userID string, kbID *int64) (items []map[string]interface{}, ready, failed int, err error) {
	actor := ActorUserID(userID)
	rows, err := s.store.ListKnowledgeDocuments(kbID, &actor, false)
	if err != nil {
		return nil, 0, 0, err
	}
	items = make([]map[string]interface{}, 0, len(rows))
	for i := range rows {
		if rows[i].Status == "ready" {
			ready++
		}
		if rows[i].Status == "failed" {
			failed++
		}
		items = append(items, s.documentSummary(&rows[i]))
	}
	return items, ready, failed, nil
}

// GetDocumentDetail 查询原文、清洗稿和已索引片段。
func (s *KnowledgeService) GetDocumentDetail(docID int64, userID string) (map[string]interface{}, error) {
	actor := ActorUserID(userID)
	doc, err := s.visibleDocument(docID, actor, false)
	if err != nil {
		return nil, err
	}
	chunks, err := s.store.ListKnowledgeChunks(docID)
	if err != nil {
		return nil, err
	}
	chunkItems := make([]map[string]interface{}, 0, len(chunks))
	for _, c := range chunks {
		chunkItems = append(chunkItems, map[string]interface{}{
			"chunk_index": c.ChunkIndex, "section": c.Section, "content": c.Content,
		})
	}
	detail := s.documentSummary(doc)
	detail["raw_text"] = doc.RawText
	detail["cleaned_text"] = doc.CleanedText
	detail["chunks"] = chunkItems
	return detail, nil
}

func (s *KnowledgeService) visibleDocument(docID int64, userID string, ownedOnly bool) (*models.KnowledgeDocument, error) {
	doc, err := s.store.GetKnowledgeDocument(docID)
	if err != nil {
		return nil, errNotFound("文档不存在")
	}
	kb, err := s.store.GetKnowledgeBase(doc.KnowledgeBaseID, userID)
	if err != nil || kb == nil {
		return nil, errNotFound("文档不存在")
	}
	if ownedOnly {
		if !kb.IsOwner {
			return nil, errForbidden("仅所有者可执行该操作")
		}
	} else if !kb.IsOwner && kb.Visibility != "public" {
		return nil, errNotFound("文档不存在")
	}
	return doc, nil
}

// UpdateDocument 所有者保存人工校对后的标题和正文，并重新建立索引。
func (s *KnowledgeService) UpdateDocument(docID int64, userID string, req map[string]interface{}) (map[string]interface{}, error) {
	actor := ActorUserID(userID)
	doc, err := s.visibleDocument(docID, actor, true)
	if err != nil {
		return nil, err
	}
	title, _ := req["title"].(string)
	cleanedText, _ := req["cleaned_text"].(string)
	if title == "" || cleanedText == "" {
		return nil, errUnprocessable("title 和 cleaned_text 不能为空")
	}
	values := map[string]interface{}{}
	for key := range map[string]bool{"chunk_size": true, "chunk_overlap": true, "min_chunk_chars": true,
		"heading_level": true, "faq_mode": true, "contextual_enrichment": true} {
		if v, ok := req[key]; ok {
			values[key] = v
		}
	}
	ok, err := s.store.UpdateKnowledgeDocumentContent(docID, title, cleanedText, values)
	if err != nil || !ok {
		return nil, errNotFound("文档不存在")
	}
	_ = doc
	updated, err := s.store.GetKnowledgeDocument(docID)
	if err != nil {
		return nil, err
	}
	return s.documentSummary(updated), nil
}

// UpdateDocumentMetadata 更新版本/平台/审核来源。
func (s *KnowledgeService) UpdateDocumentMetadata(docID int64, userID string, req map[string]interface{}) (map[string]interface{}, error) {
	if _, err := s.visibleDocument(docID, ActorUserID(userID), true); err != nil {
		return nil, err
	}
	if _, err := s.store.UpdateKnowledgeDocumentMetadata(docID, req); err != nil {
		return nil, err
	}
	doc, err := s.store.GetKnowledgeDocument(docID)
	if err != nil {
		return nil, err
	}
	return s.documentSummary(doc), nil
}

// RetryDocument 重新切分并向量化失败或卡住的文档。
func (s *KnowledgeService) RetryDocument(docID int64, userID string) (map[string]interface{}, error) {
	if _, err := s.visibleDocument(docID, ActorUserID(userID), true); err != nil {
		return nil, err
	}
	if err := s.store.SetKnowledgeDocumentStatus(docID, store.DocStatusQueued, ""); err != nil {
		return nil, err
	}
	doc, err := s.store.GetKnowledgeDocument(docID)
	if err != nil {
		return nil, err
	}
	return s.documentSummary(doc), nil
}

// DeleteDocument 所有者删除文档及其全部向量片段。
func (s *KnowledgeService) DeleteDocument(docID int64, userID string) error {
	if _, err := s.visibleDocument(docID, ActorUserID(userID), true); err != nil {
		return err
	}
	_, err := s.store.DeleteKnowledgeDocumentByID(docID)
	return err
}

// ReloadDocumentSource 从原始文件重新解析并重建。
func (s *KnowledgeService) ReloadDocumentSource(docID int64, userID string) (map[string]interface{}, error) {
	if _, err := s.visibleDocument(docID, ActorUserID(userID), true); err != nil {
		return nil, err
	}
	source, err := s.store.GetKnowledgeSourceContent(docID)
	if err != nil || source == nil {
		return nil, errUnprocessable("原始文件缺失，只能按清洗稿重建")
	}
	title, raw, cleaned := ParseDocument(docTitle(docID, s), source)
	_ = s.store.ReplaceKnowledgeParsedText(docID, title, raw, cleaned)
	_ = s.store.SetKnowledgeDocumentStatus(docID, store.DocStatusQueued, "")
	doc, err := s.store.GetKnowledgeDocument(docID)
	if err != nil {
		return nil, err
	}
	return s.documentSummary(doc), nil
}

func docTitle(docID int64, s *KnowledgeService) string {
	doc, err := s.store.GetKnowledgeDocument(docID)
	if err != nil {
		return ""
	}
	return doc.Title
}

// ---------- 上传与索引 ----------

// ParseDocument 解析文本文件：清洗为 Markdown 正文。
func ParseDocument(title string, content []byte) (string, string, string) {
	raw := strings.ReplaceAll(string(content), "\r\n", "\n")
	raw = strings.TrimSpace(raw)
	cleaned := cleanMarkdown(raw)
	docTitle := extractMarkdownTitle(cleaned)
	if docTitle == "" {
		docTitle = title
	}
	return docTitle, raw, cleaned
}

var multiBlankRe = regexp.MustCompile(`\n{3,}`)

func cleanMarkdown(text string) string {
	text = multiBlankRe.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

func extractMarkdownTitle(text string) string {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			return ""
		}
	}
	return ""
}

// MarkdownSection 一个带章节路径的切分单元。
type MarkdownSection struct {
	Section string
	Content string
}

// SplitMarkdown 按标题层级分节并切分长段落。
func SplitMarkdown(text string, headingLevel, chunkSize, chunkOverlap, minChunkChars int) []MarkdownSection {
	if headingLevel <= 0 {
		headingLevel = 6
	}
	if chunkSize <= 0 {
		chunkSize = 700
	}
	if chunkOverlap < 0 {
		chunkOverlap = 100
	}
	if minChunkChars < 0 {
		minChunkChars = 80
	}

	// 按标题分节。
	var sections []MarkdownSection
	var path []string
	var current []string
	currentHeading := ""
	flushSection := func() {
		content := strings.TrimSpace(strings.Join(current, "\n"))
		if content != "" {
			sections = append(sections, MarkdownSection{Section: currentHeading, Content: content})
		}
		current = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if headingMatch := regexp.MustCompile(`^(#{1,6})\s+(.*)$`).FindStringSubmatch(line); headingMatch != nil {
			level := len(headingMatch[1])
			if level <= headingLevel {
				flushSection()
				title := strings.TrimSpace(headingMatch[2])
				depth := level - 1
				if depth < len(path) {
					path = path[:depth]
				}
				path = append(path, title)
				currentHeading = strings.Join(path, " > ")
				continue
			}
		}
		current = append(current, line)
	}
	flushSection()
	if len(sections) == 0 {
		sections = append(sections, MarkdownSection{Content: strings.TrimSpace(text)})
	}

	// 每节内部按段落聚合到目标长度。
	var out []MarkdownSection
	for _, section := range sections {
		paragraphs := strings.Split(section.Content, "\n\n")
		var buf []string
		bufLen := 0
		appendChunk := func() {
			content := strings.TrimSpace(strings.Join(buf, "\n\n"))
			if len([]rune(content)) >= minChunkChars {
				out = append(out, MarkdownSection{Section: section.Section, Content: content})
			} else if content != "" && len(out) > 0 {
				// 太短时并入上一片段。
				out[len(out)-1].Content += "\n\n" + content
			} else if content != "" {
				out = append(out, MarkdownSection{Section: section.Section, Content: content})
			}
			buf = nil
			bufLen = 0
		}
		for _, para := range paragraphs {
			paraLen := len([]rune(para))
			if paraLen > chunkSize {
				// 长段落按句子切。
				for _, piece := range splitLongParagraph(para, chunkSize) {
					if bufLen+len([]rune(piece)) > chunkSize && bufLen > 0 {
						appendChunk()
					}
					buf = append(buf, piece)
					bufLen += len([]rune(piece))
				}
				continue
			}
			if bufLen+paraLen > chunkSize && bufLen > 0 {
				appendChunk()
			}
			buf = append(buf, para)
			bufLen += paraLen
		}
		if len(buf) > 0 {
			appendChunk()
		}
	}

	// 相邻片段重叠。
	if chunkOverlap > 0 && len(out) > 1 {
		for i := 1; i < len(out); i++ {
			prev := []rune(out[i-1].Content)
			start := len(prev) - chunkOverlap
			if start < 0 {
				start = 0
			}
			overlap := string(prev[start:])
			if !strings.HasPrefix(out[i].Content, overlap) {
				out[i].Content = overlap + "\n\n" + out[i].Content
			}
		}
	}
	return out
}

func splitLongParagraph(para string, chunkSize int) []string {
	sentenceRe := regexp.MustCompile(`[^。！？.!?]*[。！？.!?]?`)
	matches := sentenceRe.FindAllString(para, -1)
	var out []string
	var buf strings.Builder
	bufLen := 0
	for _, sentence := range matches {
		sentence = strings.TrimSpace(sentence)
		if sentence == "" {
			continue
		}
		sentenceLen := len([]rune(sentence))
		if bufLen+sentenceLen > chunkSize && bufLen > 0 {
			out = append(out, strings.TrimSpace(buf.String()))
			buf.Reset()
			bufLen = 0
		}
		buf.WriteString(sentence)
		bufLen += sentenceLen
	}
	if buf.Len() > 0 {
		out = append(out, strings.TrimSpace(buf.String()))
	}
	return out
}

// UploadDocuments 批量保存上传文件并排队索引。
func (s *KnowledgeService) UploadDocuments(files []*multipart.FileHeader, kbID int64, overrides map[string]interface{}) (accepted int, items []map[string]interface{}, rejected []map[string]interface{}, err error) {
	actor := "upload"
	_ = actor
	defaults, _ := s.GetIngestDefaults("")
	params := defaults
	if len(overrides) > 0 {
		for k, v := range overrides {
			params[k] = v
		}
	}
	embeddingModel := s.cfg.EmbeddingModel
	now := time.Now().UTC()
	items = []map[string]interface{}{}
	rejected = []map[string]interface{}{}

	for _, fh := range files {
		file, err := fh.Open()
		if err != nil {
			rejected = append(rejected, map[string]interface{}{"filename": fh.Filename, "error": "无法读取文件"})
			continue
		}
		content, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			rejected = append(rejected, map[string]interface{}{"filename": fh.Filename, "error": "无法读取文件"})
			continue
		}
		maxBytes := s.cfg.KnowledgeMaxUploadMB * 1024 * 1024
		if len(content) > maxBytes {
			rejected = append(rejected, map[string]interface{}{"filename": fh.Filename, "error": "文件超过大小上限"})
			continue
		}
		ext := ""
		if idx := strings.LastIndex(fh.Filename, "."); idx >= 0 {
			ext = strings.ToLower(fh.Filename[idx+1:])
		}
		if ext == "pdf" || ext == "doc" || ext == "docx" {
			rejected = append(rejected, map[string]interface{}{"filename": fh.Filename, "error": "暂不支持 PDF/Word 解析，请转换为 Markdown/TXT"})
			continue
		}
		if ext != "" && ext != "md" && ext != "txt" && ext != "markdown" {
			rejected = append(rejected, map[string]interface{}{"filename": fh.Filename, "error": "仅支持 Markdown/TXT 文件"})
			continue
		}
		title, raw, cleaned := ParseDocument(fh.Filename, content)
		hash := sha256.Sum256(content)
		doc := &models.KnowledgeDocument{
			KnowledgeBaseID: kbID, Path: fh.Filename, Title: title,
			SourceFormat: "md", Status: store.DocStatusQueued,
			ContentHash: hex.EncodeToString(hash[:]), EmbeddingModel: embeddingModel,
			RawText: raw, CleanedText: cleaned, SourceContent: content,
		}
		if v, ok := params["chunk_size"].(float64); ok {
			doc.ChunkSize = int(v)
		}
		if v, ok := params["chunk_overlap"].(float64); ok {
			doc.ChunkOverlap = int(v)
		}
		if v, ok := params["min_chunk_chars"].(float64); ok {
			doc.MinChunkChars = int(v)
		}
		if v, ok := params["heading_level"].(float64); ok {
			doc.HeadingLevel = int(v)
		}
		if v, ok := params["faq_mode"].(bool); ok {
			doc.FAQMode = v
		}
		if v, ok := params["contextual_enrichment"].(bool); ok {
			doc.ContextualEnrichment = v
		}
		docID, err := s.store.UpsertKnowledgeDocument(doc)
		if err != nil {
			rejected = append(rejected, map[string]interface{}{"filename": fh.Filename, "error": "保存失败: " + err.Error()})
			continue
		}
		accepted++
		created, _ := s.store.GetKnowledgeDocument(docID)
		if created != nil {
			items = append(items, s.documentSummary(created))
		}
		_ = now
	}
	_ = s.store.AddKnowledgeAudit("upload", kbID, 0, "", actor, fmt.Sprintf("accepted=%d rejected=%d", accepted, len(rejected)))
	return accepted, items, rejected, nil
}

// IndexDocument 对单份文档执行切分、Embedding、图谱抽取并同事务替换。
func (s *KnowledgeService) IndexDocument(ctx context.Context, docID int64) error {
	doc, err := s.store.GetKnowledgeDocument(docID)
	if err != nil {
		return err
	}
	if !s.embClient.IsConfigured() {
		_ = s.store.SetKnowledgeDocumentStatus(docID, store.DocStatusFailed, "Embedding 未配置，无法建立索引")
		return fmt.Errorf("embedding not configured")
	}
	_ = s.store.SetKnowledgeDocumentStatus(docID, store.DocStatusProcessing, "")

	chunkSize := doc.ChunkSize
	if chunkSize <= 0 {
		chunkSize = s.cfg.KnowledgeChunkSize
	}
	chunkOverlap := doc.ChunkOverlap
	if chunkOverlap < 0 {
		chunkOverlap = s.cfg.KnowledgeChunkOverlap
	}
	minChunkChars := doc.MinChunkChars
	if minChunkChars < 0 {
		minChunkChars = s.cfg.KnowledgeMinChunkChars
	}
	headingLevel := doc.HeadingLevel
	if headingLevel <= 0 {
		headingLevel = 6
	}

	sections := SplitMarkdown(doc.CleanedText, headingLevel, chunkSize, chunkOverlap, minChunkChars)
	if len(sections) == 0 {
		_ = s.store.SetKnowledgeDocumentStatus(docID, store.DocStatusFailed, "切分结果为空")
		return fmt.Errorf("empty chunks")
	}

	texts := make([]string, 0, len(sections))
	for _, sec := range sections {
		texts = append(texts, sec.Content)
	}
	vectors, err := s.embClient.EmbedBatch(ctx, texts)
	if err != nil {
		_ = s.store.SetKnowledgeDocumentStatus(docID, store.DocStatusFailed, "向量化失败: "+err.Error())
		return err
	}

	chunks := make([]store.NewKnowledgeChunk, 0, len(sections))
	var graphChunks []rag.ChunkForGraph
	for i, sec := range sections {
		if i >= len(vectors) || vectors[i] == nil {
			continue
		}
		searchTokens := strings.Join(keywords.TokenizeKeywordText(doc.Title+" "+sec.Section+" "+sec.Content), " ")
		chunks = append(chunks, store.NewKnowledgeChunk{
			ChunkIndex: i, Content: sec.Content, Section: sec.Section,
			Embedding: pgvector.NewVector(vectors[i]), SearchTokens: searchTokens,
		})
		graphChunks = append(graphChunks, rag.ChunkForGraph{ChunkIndex: i, Section: sec.Section, Content: sec.Content})
	}

	// 图谱抽取：LLM 优先，共现兜底。
	var relations []rag.GraphRelation
	if s.cfg.KnowledgeGraphEnabled {
		fallback := rag.CooccurrenceRelations(graphChunks, 12)
		if s.cfg.KnowledgeGraphLLMEnabled && s.cfg.LLMAPIKey != "" {
			kbDomain := "general"
			if domainMap := s.store.MapKnowledgeBaseDomains([]int64{doc.KnowledgeBaseID}); domainMap[doc.KnowledgeBaseID] != "" {
				kbDomain = domainMap[doc.KnowledgeBaseID]
			}
			llmRelations := rag.ExtractRelationsWithLLM(graphChunks, func(prompt string) (string, error) {
				return s.invokeLLMSimple(ctx, prompt)
			}, s.cfg.KnowledgeGraphBatchChars, kbDomain)
			relations = rag.MergeRelations(llmRelations, fallback)
		} else {
			relations = fallback
		}
	}

	storeRelations := make([]store.GraphRelation, 0, len(relations))
	for _, rel := range relations {
		storeRelations = append(storeRelations, store.GraphRelation{
			ChunkIndex: rel.ChunkIndex, Source: rel.Source, Target: rel.Target, Relation: rel.Relation,
		})
	}
	_, err = s.store.ReplaceKnowledgeDocument(doc, chunks, storeRelations)
	if err != nil {
		_ = s.store.SetKnowledgeDocumentStatus(docID, store.DocStatusFailed, "索引写入失败: "+err.Error())
		return err
	}
	_ = s.store.AddKnowledgeAudit("index", doc.KnowledgeBaseID, docID, doc.Path, "system", fmt.Sprintf("chunks=%d", len(chunks)))
	return nil
}

func (s *KnowledgeService) invokeLLMSimple(ctx context.Context, prompt string) (string, error) {
	client, err := llm.NewClient(s.cfg)
	if err != nil {
		return "", err
	}
	resp, err := client.Invoke(ctx, llm.Request{
		Messages: []llm.Message{{Role: llm.RoleUser, Content: prompt}},
		Temperature: 0.0,
	})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// GetKnowledgeSourceContent 读取原始文件字节。
func (s *KnowledgeService) GetKnowledgeSourceContent(docID int64) ([]byte, error) {
	return s.store.GetKnowledgeSourceContent(docID)
}

// ---------- 检索测试与切分试跑 ----------

// TestRetrieval 在指定或全部可见知识库中测试召回。
func (s *KnowledgeService) TestRetrieval(userID string, req map[string]interface{}) (map[string]interface{}, error) {
	query, _ := req["query"].(string)
	if query == "" {
		return nil, errUnprocessable("query 不能为空")
	}
	actor := ActorUserID(userID)
	var kbIDs []int64
	if v, ok := req["knowledge_base_id"].(float64); ok {
		kbIDs = []int64{int64(v)}
	}
	var knowledgeBaseIDs []int64
	if kbIDs != nil {
		knowledgeBaseIDs = kbIDs
	}
	// min_similarity 覆盖本次测试阈值；与 Python 端 retrieve-test 契约一致。
	if v, ok := req["min_similarity"].(float64); ok {
		saved, _ := s.store.SaveUserIngestDefaults(ActorUserID(userID), map[string]interface{}{"min_similarity": v})
		_ = saved
	}
	retrieval := s.retriever.RetrieveKnowledge(context.Background(), query, actor, knowledgeBaseIDs)
	topK := s.cfg.KnowledgeTopK
	if v, ok := req["top_k"].(float64); ok {
		topK = int(v)
	}
	chunks := retrieval.Chunks
	if len(chunks) > topK {
		chunks = chunks[:topK]
	}
	minSim := s.cfg.KnowledgeMinSimilarity
	if v, ok := req["min_similarity"].(float64); ok {
		minSim = v
	}
	chunkItems := make([]map[string]interface{}, 0, len(chunks))
	for _, chunk := range chunks {
		chunkItems = append(chunkItems, map[string]interface{}{
			"content": chunk.Content, "score": chunk.Score, "source": chunk.Source,
			"document_path": chunk.DocumentPath, "section": chunk.Section,
			"chunk_index": chunk.ChunkIndex, "document_id": chunk.DocumentID,
			"document_title": chunk.DocumentTitle, "knowledge_base_id": chunk.KnowledgeBaseID,
			"knowledge_base_name": chunk.KnowledgeBaseName, "domain_type": chunk.DomainType,
			"game_version": chunk.GameVersion, "game_platform": chunk.GamePlatform,
			"published_at": chunk.PublishedAt, "medical_source": chunk.MedicalSource,
			"medical_reviewer": chunk.MedicalReviewer, "medical_reviewed_at": chunk.MedicalReviewedAt,
			"rrf_score": chunk.RRFScore, "rerank_score": chunk.RerankScore,
			"match_type": chunk.MatchType, "graph_score": chunk.GraphScore,
			"recall_channels": chunk.RecallChannels,
		})
	}
	return map[string]interface{}{
		"status":                string(retrieval.Status),
		"query_embedding_model": s.cfg.EmbeddingModel,
		"min_similarity":        minSim,
		"top_k":                 topK,
		"chunks":                chunkItems,
		"pipeline": map[string]interface{}{
			"vector_candidates":  retrieval.Pipeline.VectorCandidates,
			"keyword_candidates": retrieval.Pipeline.KeywordCandidates,
			"graph_candidates":   retrieval.Pipeline.GraphCandidates,
			"fused_candidates":   retrieval.Pipeline.FusedCandidates,
			"rerank_candidates":  retrieval.Pipeline.RerankCandidates,
			"rerank_enabled":     retrieval.Pipeline.RerankEnabled,
			"rerank_applied":     retrieval.Pipeline.RerankApplied,
			"rerank_model":       retrieval.Pipeline.RerankModel,
			"rerank_error":       retrieval.Pipeline.RerankError,
		},
	}, nil
}

// IngestPreview 对粘贴文本试跑切分，不写库、不消耗 Embedding。
func (s *KnowledgeService) IngestPreview(text string, params map[string]interface{}) (map[string]interface{}, error) {
	chunkSize := intFromParams(params, "chunk_size", s.cfg.KnowledgeChunkSize)
	chunkOverlap := intFromParams(params, "chunk_overlap", s.cfg.KnowledgeChunkOverlap)
	minChunkChars := intFromParams(params, "min_chunk_chars", s.cfg.KnowledgeMinChunkChars)
	headingLevel := intFromParams(params, "heading_level", 6)
	sections := SplitMarkdown(text, headingLevel, chunkSize, chunkOverlap, minChunkChars)

	chunks := make([]map[string]interface{}, 0, len(sections))
	totalChars := 0
	maxChars := 0
	for i, sec := range sections {
		charCount := len([]rune(sec.Content))
		totalChars += charCount
		if charCount > maxChars {
			maxChars = charCount
		}
		chunks = append(chunks, map[string]interface{}{
			"index": i, "section": sec.Section, "content": sec.Content, "char_count": charCount,
		})
	}
	average := 0.0
	if len(sections) > 0 {
		average = float64(totalChars) / float64(len(sections))
	}
	var warnings []string
	if len(sections) == 0 {
		warnings = append(warnings, "切分结果为空")
	}
	if warnings == nil {
		warnings = []string{}
	}
	if maxChars > chunkSize*2 {
		warnings = append(warnings, "存在明显超长片段，建议降低 chunk_size 或提高 heading_level")
	}
	return map[string]interface{}{
		"chunk_count": len(sections), "average_chars": average, "max_chars": maxChars,
		"overlap_ratio": 0.0, "warnings": warnings, "chunks": chunks,
	}, nil
}

// ListAuditLogs 查看最近管理记录。
func (s *KnowledgeService) ListAuditLogs(limit int, userID string, kbID *int64) ([]map[string]interface{}, error) {
	actor := ActorUserID(userID)
	var kbIDs []int64
	if kbID != nil {
		kbIDs = []int64{*kbID}
	} else {
		bases, err := s.store.ListVisibleKnowledgeBases(actor)
		if err != nil {
			return nil, err
		}
		kbIDs = make([]int64, 0, len(bases))
		for _, b := range bases {
			if b.IsOwner {
				kbIDs = append(kbIDs, b.ID)
			}
		}
	}
	rows, err := s.store.ListKnowledgeAuditLogs(limit, kbIDs)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]interface{}{
			"action": r.Action, "document_id": r.DocumentID, "document_path": r.DocumentPath,
			"actor": r.Actor, "detail": r.Detail, "created_at": r.CreatedAt,
		})
	}
	return items, nil
}

func intFromParams(params map[string]interface{}, key string, def int) int {
	if v, ok := params[key].(float64); ok {
		return int(v)
	}
	return def
}

var _ = json.Marshal
