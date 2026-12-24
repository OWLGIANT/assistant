package retrieve

import (
	"fmt"
	"strings"

	"github.com/OWLGIANT/assistant/internal/store"
)

// toChunk 把存储层召回记录转换为对外的检索片段，并推导来源展示串。
func toChunk(row store.KnowledgeChunkRecord, domainType string) RetrievedChunk {
	title := row.Title
	if title == "" {
		title = row.DocumentPath
	}
	sectionPath := row.Section
	var section string
	switch {
	case sectionPath == title:
		section = ""
	case strings.HasPrefix(sectionPath, title+" >"):
		section = " > " + sectionPath[len(title)+3:]
	default:
		if sectionPath != "" {
			section = " > " + sectionPath
		}
	}
	var source string
	if row.KnowledgeBaseName != "" {
		source = fmt.Sprintf("【%s】《%s》%s", row.KnowledgeBaseName, title, section)
	} else {
		source = fmt.Sprintf("《%s》%s", title, section)
	}
	if domainType == "" {
		domainType = row.DomainType
	}
	return RetrievedChunk{
		Content: row.Content, Score: row.Similarity, Source: source,
		DocumentPath: row.DocumentPath, Section: row.Section, ChunkIndex: row.ChunkIndex,
		DocumentID: row.DocumentID, DocumentTitle: row.Title,
		KnowledgeBaseID: row.KnowledgeBaseID, KnowledgeBaseName: row.KnowledgeBaseName,
		DomainType: domainType, GameVersion: row.GameVersion, GamePlatform: row.GamePlatform,
		PublishedAt: row.PublishedAt, MedicalSource: row.MedicalSource,
		MedicalReviewer: row.MedicalReviewer, MedicalReviewedAt: row.MedicalReviewedAt,
		RRFScore: row.RRFScore, RerankScore: row.RerankScore,
		MatchType: row.MatchType, GraphScore: row.GraphScore,
		RecallChannels: row.RecallChannels,
	}
}

// kbIDsFromRows 按出现顺序对召回片段所属知识库去重。
func kbIDsFromRows(rows []store.KnowledgeChunkRecord) []int64 {
	seen := make(map[int64]struct{})
	var out []int64
	for _, row := range rows {
		if _, ok := seen[row.KnowledgeBaseID]; !ok {
			seen[row.KnowledgeBaseID] = struct{}{}
			out = append(out, row.KnowledgeBaseID)
		}
	}
	return out
}
