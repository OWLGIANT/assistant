package retrieve

import (
	"sort"
	"strings"

	"github.com/OWLGIANT/assistant/internal/store"
)

// 父子检索（small-to-big）：小块负责召回，命中后按文档大小把上下文扩展为整篇、章节或前后窗口，
// 再交给模型。前端引用仍只展示命中的小块。
//
// 扩展级别（按文档大小逐级选择，送给模型的文本永远有上限）：
//   - document：文档不超过 ParentFullDocChars，或命中的分块占全文比例达到 ParentMergeRatio，给出整篇；
//   - section：大文档中命中片段所在的章节，章节不超过 ParentSectionChars；
//   - window：章节本身过长时，只取命中片段及其前后 ParentWindowNeighbors 个分块；
//   - chunk：以上都超出上下文预算时，退回只给命中片段，保证每条命中都出现且只出现一次。
//
// 预算不足时整篇降为章节、章节降为窗口、窗口退为命中片段；分数高的文档先占用预算。

const (
	ContextModeDocument = "document"
	ContextModeSection  = "section"
	ContextModeWindow   = "window"
	ContextModeChunk    = "chunk"
)

// ContextUnit 送给模型的一个上下文单元：一篇文档，或大文档中的一个章节/窗口。
type ContextUnit struct {
	DocumentID      int64
	DocumentTitle   string
	KnowledgeBaseID int64
	Mode            string
	Section         string
	Content         string
	Tokens          int
	ChunkIndexes    []int
	HitChunkIndexes []int
}

// ParentContextOptions 父子检索参数；零值字段回退到默认值。
type ParentContextOptions struct {
	Enabled         bool
	FullDocChars    int
	SectionChars    int
	WindowNeighbors int
	MergeRatio      float64
	TokenBudget     int
}

func (o ParentContextOptions) withDefaults() ParentContextOptions {
	if o.FullDocChars <= 0 {
		o.FullDocChars = 6000
	}
	if o.SectionChars <= 0 {
		o.SectionChars = 3000
	}
	if o.WindowNeighbors <= 0 {
		o.WindowNeighbors = 1
	}
	if o.MergeRatio <= 0 {
		o.MergeRatio = 0.5
	}
	if o.TokenBudget <= 0 {
		o.TokenBudget = 12000
	}
	return o
}

func parentContextOptions(settings UserRAGSettings) ParentContextOptions {
	budget := settings.ContextTokenBudget
	// 扩展后的上下文不应小于片段选择阶段已占用的预算。
	if budget < settings.FinalTokenBudget {
		budget = settings.FinalTokenBudget
	}
	return ParentContextOptions{
		Enabled:         settings.ParentChildEnabled,
		FullDocChars:    settings.ParentFullDocChars,
		SectionChars:    settings.ParentSectionChars,
		WindowNeighbors: settings.ParentWindowNeighbors,
		MergeRatio:      settings.ParentMergeRatio,
		TokenBudget:     budget,
	}
}

// ExpandParentContext 按命中片段加载所属文档并扩展上下文；同时返回诊断轨迹。
func (r *Retriever) ExpandParentContext(chunks []RetrievedChunk, settings UserRAGSettings) ([]ContextUnit, *ParentContextTrace) {
	opts := parentContextOptions(settings)
	trace := &ParentContextTrace{
		Enabled:     opts.Enabled,
		TokenBudget: opts.TokenBudget,
		Units:       make([]ParentContextUnitTrace, 0),
	}
	if !opts.Enabled || len(chunks) == 0 {
		return nil, trace
	}

	docIDs := make([]int64, 0, len(chunks))
	seenDoc := make(map[int64]struct{}, len(chunks))
	for _, chunk := range chunks {
		if _, ok := seenDoc[chunk.DocumentID]; ok {
			continue
		}
		seenDoc[chunk.DocumentID] = struct{}{}
		docIDs = append(docIDs, chunk.DocumentID)
	}
	pieces, err := r.store.ListKnowledgePiecesByDocuments(docIDs, r.cfg.EmbeddingModel)
	if err != nil {
		// 扩展失败不影响回答：退回只使用命中片段。
		trace.Enabled = false
		return nil, trace
	}

	groups := make(map[int64][]RetrievedChunk, len(docIDs))
	for _, chunk := range chunks {
		groups[chunk.DocumentID] = append(groups[chunk.DocumentID], chunk)
	}

	units := make([]ContextUnit, 0, len(docIDs))
	remaining := opts.TokenBudget
	for _, docID := range docIDs {
		hits := groups[docID]
		levels := buildContextLevels(hits, pieces[docID], opts)
		for i, level := range levels {
			total := 0
			for _, unit := range level {
				total += unit.Tokens
			}
			// 最后一级（命中片段）必然接受：选择阶段已为这些片段占用预算。
			isLast := i == len(levels)-1
			if len(level) == 0 || (total > remaining && !isLast) {
				continue
			}
			for _, unit := range level {
				units = append(units, unit)
				trace.Units = append(trace.Units, ParentContextUnitTrace{
					DocumentID: unit.DocumentID, DocumentTitle: unit.DocumentTitle,
					Mode: unit.Mode, Section: unit.Section, Tokens: unit.Tokens,
					ChunkCount: len(unit.ChunkIndexes), HitChunkIndexes: unit.HitChunkIndexes,
					ChunkIndexes: unit.ChunkIndexes,
				})
				trace.EstimatedTokens += unit.Tokens
			}
			remaining -= total
			if remaining < 0 {
				remaining = 0
			}
			break
		}
	}
	trace.DocumentCount = len(docIDs)
	return units, trace
}

// buildContextLevels 为一篇文档生成从大到小的候选级别，最后一级恒为命中片段。
func buildContextLevels(hits []RetrievedChunk, pieces []store.KnowledgePiece, opts ParentContextOptions) [][]ContextUnit {
	opts = opts.withDefaults()
	head := hits[0]
	newUnit := func(mode, section, content string, parts []store.KnowledgePiece, hitIdx []int) ContextUnit {
		indexes := make([]int, 0, len(parts))
		for _, part := range parts {
			indexes = append(indexes, part.ChunkIndex)
		}
		return ContextUnit{
			DocumentID: head.DocumentID, DocumentTitle: head.DocumentTitle,
			KnowledgeBaseID: head.KnowledgeBaseID, Mode: mode, Section: section,
			Content: content, Tokens: EstimateTextTokens(head.DocumentTitle + "\n" + content),
			ChunkIndexes: indexes, HitChunkIndexes: hitIdx,
		}
	}
	hitOnly := make([]ContextUnit, 0, len(hits))
	for _, hit := range hits {
		hitOnly = append(hitOnly, newUnit(ContextModeChunk, hit.Section, hit.Content,
			[]store.KnowledgePiece{{ChunkIndex: hit.ChunkIndex}}, []int{hit.ChunkIndex}))
	}
	if len(pieces) == 0 {
		return [][]ContextUnit{hitOnly}
	}

	posByIndex := make(map[int]int, len(pieces))
	totalChars := 0
	for i, part := range pieces {
		posByIndex[part.ChunkIndex] = i
		totalChars += len([]rune(part.Content))
	}
	positions := make([]int, 0, len(hits))
	seenPos := make(map[int]struct{}, len(hits))
	for _, hit := range hits {
		pos, ok := posByIndex[hit.ChunkIndex]
		if !ok {
			continue
		}
		if _, dup := seenPos[pos]; dup {
			continue
		}
		seenPos[pos] = struct{}{}
		positions = append(positions, pos)
	}
	if len(positions) == 0 {
		return [][]ContextUnit{hitOnly}
	}
	sort.Ints(positions)

	var levels [][]ContextUnit
	hitIndexes := make([]int, 0, len(positions))
	for _, pos := range positions {
		hitIndexes = append(hitIndexes, pieces[pos].ChunkIndex)
	}
	docFits := totalChars <= opts.FullDocChars ||
		float64(len(positions))/float64(len(pieces)) >= opts.MergeRatio
	if docFits {
		levels = append(levels, []ContextUnit{newUnit(ContextModeDocument, "", joinPieces(pieces, head.DocumentTitle), pieces, hitIndexes)})
	}

	// 章节：按命中位置所在章节归并，同一章节的多个命中合成一个单元。
	sectionLevel := make([]ContextUnit, 0, len(positions))
	windowLevel := make([]ContextUnit, 0, len(positions))
	usedSections := make(map[int]struct{}, len(positions))
	for _, pos := range positions {
		section := pieces[pos].Section
		// 同名章节可能在文档中重复出现，这里只取命中位置所在的那一段。
		start, end := pos, pos+1
		for start > 0 && pieces[start-1].Section == section {
			start--
		}
		for end < len(pieces) && pieces[end].Section == section {
			end++
		}
		span := pieces[start:end]
		chars := 0
		for _, part := range span {
			chars += len([]rune(part.Content))
		}
		var sectionHits []int
		for _, hitPos := range positions {
			if hitPos >= start && hitPos < end {
				sectionHits = append(sectionHits, pieces[hitPos].ChunkIndex)
			}
		}
		if _, done := usedSections[start]; !done && chars <= opts.SectionChars {
			usedSections[start] = struct{}{}
			sectionLevel = append(sectionLevel, newUnit(ContextModeSection, section, joinPieces(span, head.DocumentTitle), span, sectionHits))
		}

		// 窗口：命中片段及其前后邻居，相邻窗口合并。
		ws, we := pos-opts.WindowNeighbors, pos+opts.WindowNeighbors+1
		if ws < 0 {
			ws = 0
		}
		if we > len(pieces) {
			we = len(pieces)
		}
		if n := len(windowLevel); n > 0 {
			last := &windowLevel[n-1]
			// 上一个窗口的结束位置（按分块下标推断）。
			lastEnd := posByIndex[last.ChunkIndexes[len(last.ChunkIndexes)-1]] + 1
			if ws <= lastEnd {
				merged := pieces[posByIndex[last.ChunkIndexes[0]]:we]
				last.Content = joinPieces(merged, head.DocumentTitle)
				last.Tokens = EstimateTextTokens(head.DocumentTitle + "\n" + last.Content)
				last.ChunkIndexes = indexesOf(merged)
				last.HitChunkIndexes = append(last.HitChunkIndexes, pieces[pos].ChunkIndex)
				continue
			}
		}
		span = pieces[ws:we]
		windowLevel = append(windowLevel, newUnit(ContextModeWindow, section, joinPieces(span, head.DocumentTitle), span, []int{pieces[pos].ChunkIndex}))
	}

	// 章节级只在命中了章节的一部分时才有意义；整篇已覆盖时不必再降级到窗口。
	levels = append(levels, sectionLevel, windowLevel, hitOnly)
	return levels
}

func indexesOf(parts []store.KnowledgePiece) []int {
	out := make([]int, 0, len(parts))
	for _, part := range parts {
		out = append(out, part.ChunkIndex)
	}
	return out
}

// joinPieces 按文档内顺序拼接分块，章节变化处补上标题，保留原文档结构。
func joinPieces(parts []store.KnowledgePiece, documentTitle string) string {
	var b strings.Builder
	prevSection := ""
	for _, part := range parts {
		if part.Section != prevSection {
			prevSection = part.Section
			if heading := sectionHeading(part.Section, documentTitle); heading != "" {
				b.WriteString("## ")
				b.WriteString(heading)
				b.WriteString("\n")
			}
		}
		b.WriteString(strings.TrimSpace(part.Content))
		b.WriteString("\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// sectionHeading 把章节路径转成标题行；与文档标题相同的根章节不重复输出。
func sectionHeading(section, documentTitle string) string {
	section = strings.TrimSpace(section)
	if section == "" || section == documentTitle {
		return ""
	}
	section = strings.TrimPrefix(section, documentTitle+" > ")
	parts := strings.Split(section, " > ")
	return parts[len(parts)-1]
}
