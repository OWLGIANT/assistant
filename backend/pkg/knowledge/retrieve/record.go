package retrieve

import (
	"fmt"
	"strings"

	"github.com/OWLGIANT/assistant/internal/store"
)

// toChunk 把存储层召回记录转换为对外的检索片段，并推导来源展示串。
func toChunk(row store.KnowledgeChunkRecord) RetrievedChunk {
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
	return RetrievedChunk{
		Content: row.Content, Score: row.Similarity, Source: source,
		DocumentPath: row.DocumentPath, Section: row.Section, ChunkIndex: row.ChunkIndex,
		DocumentID: row.DocumentID, DocumentTitle: row.Title,
		KnowledgeBaseID: row.KnowledgeBaseID, KnowledgeBaseName: row.KnowledgeBaseName,
		GameVersion: row.GameVersion, GamePlatform: row.GamePlatform,
		PublishedAt: row.PublishedAt, MedicalSource: row.MedicalSource,
		MedicalReviewer: row.MedicalReviewer, MedicalReviewedAt: row.MedicalReviewedAt,
		RRFScore: row.RRFScore, RerankScore: row.RerankScore,
		MatchType: row.MatchType, GraphScore: row.GraphScore,
		RecallChannels: row.RecallChannels,
	}
}
