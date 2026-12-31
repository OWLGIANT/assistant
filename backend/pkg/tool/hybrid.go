package tool

import (
	"context"
	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/pkg/knowledge"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"log"
	"sort"
	"strings"
	"sync"
)

// 缓存工具描述，不缓存用户提问或权限。
var vectors sync.Map

type vectorKey struct {
	endpoint, model, text string
	dimensions            int
}

func (p *Policy) Hybrid(ctx context.Context, cfg *config.Settings, q string, vector []float32) []ToolSpec {
	defs := AllTools()
	sort.Slice(defs, func(i, j int) bool { return defs[i].Spec.Name < defs[j].Spec.Name })
	var specs []ToolSpec
	var texts, docs []string
	for _, d := range defs {
		if d.Spec.Name == "ask_user" || !p.IsEnabled(d) {
			continue
		}
		text := strings.Join([]string{d.Spec.Name, strings.ReplaceAll(d.Spec.Name, "_", " "), d.Title, d.Summary, d.Spec.Description}, " ")
		specs = append(specs, d.Spec)
		texts = append(texts, text)
		docs = append(docs, strings.Join(knowledge.TokenizeKeywordText(text), " "))
	}
	if len(specs) == 0 {
		return nil
	}
	rank := func(scores []float64, minScore float64) []int64 {
		var ids []int64
		for i, v := range scores {
			if v > minScore {
				ids = append(ids, int64(i))
			}
		}
		sort.SliceStable(ids, func(i, j int) bool { return scores[ids[i]] > scores[ids[j]] })
		return ids[:min(30, len(ids))]
	}
	lexical := knowledge.BM25Scores(knowledge.TokenizeKeywordText(q), docs)
	semantic := make([]float64, len(specs))
	emb := llm.NewEmbeddingClient(cfg)
	if vector == nil && emb.IsConfigured() {
		var err error
		vector, err = emb.Embed(ctx, q)
		if err != nil {
			log.Print("工具查询向量不可用，使用关键词")
		}
	}
	if len(vector) > 0 {
		key := func(i int) vectorKey {
			return vectorKey{cfg.EmbeddingBaseURL, cfg.EmbeddingModel, texts[i], len(vector)}
		}
		var missing []int
		for i := range specs {
			if v, ok := vectors.Load(key(i)); ok {
				semantic[i] = llm.CosineSimilarity(vector, v.([]float32))
			} else {
				missing = append(missing, i)
			}
		}
		for len(missing) > 0 {
			batch := missing[:min(16, len(missing))]
			missing = missing[len(batch):]
			var inputs []string
			for _, i := range batch {
				inputs = append(inputs, texts[i])
			}
			vs, err := emb.EmbedBatch(ctx, inputs)
			if err != nil {
				log.Print("工具目录向量化失败，保留关键词召回")
				break
			}
			for j, v := range vs {
				if len(v) != len(vector) {
					continue
				}
				i := batch[j]
				vectors.Store(key(i), v)
				semantic[i] = llm.CosineSimilarity(vector, v)
			}
		}
	}
	k := cfg.KnowledgeRRFK
	if k <= 0 {
		k = 60
	}
	fused := knowledge.ReciprocalRankFusion([][]int64{rank(lexical, 0), rank(semantic, 0.45)}, k)
	var ids []int64
	for i := range specs {
		if fused[int64(i)] > 0 {
			ids = append(ids, int64(i))
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return fused[ids[i]] > fused[ids[j]] })
	if cfg.KnowledgeRerankEnabled && len(ids) > 1 {
		var candidates []string
		for _, id := range ids {
			candidates = append(candidates, texts[id])
		}
		results, err := llm.NewRerankClient(cfg).Rerank(ctx, q, candidates, len(ids))
		if err != nil {
			log.Print("工具重排失败，使用融合排名")
		} else {
			scores := map[int64]float64{}
			for _, r := range results {
				if r.Index >= 0 && r.Index < len(ids) {
					scores[ids[r.Index]] = r.Score
				}
			}
			sort.SliceStable(ids, func(i, j int) bool { return scores[ids[i]] > scores[ids[j]] })
		}
	}
	out := make([]ToolSpec, 0, 5)
	for _, id := range ids[:min(5, len(ids))] {
		out = append(out, specs[id])
	}
	return out
}
