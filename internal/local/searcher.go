package local

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/spektr/searchify/internal/rank"
	"github.com/spektr/searchify/internal/search"
)

const (
	defaultSearchLimit = 10
	maxSearchLimit     = 50
	candidatePool      = 50
)

type SearchParams struct {
	Query      string
	TermOp     string // keyword-leg joiner: and (default) or or. Vector and rerank ignore it.
	Limit      int
	Mode       search.Mode
	SnippetMax int // 0 = use SEARCHIFY_SNIPPET_CHARS / default 300
	// Allow constrains hits to a path allow-set (nil = unscoped).
	Allow *PathAllow
}

// LegTiming is best-effort per-leg timing for search_local breakdowns.
type LegTiming struct {
	KeywordMs int
	VectorMs  int
	RRFMs     int
}

// SearchOutcome is search hits plus resolved mode and leg timings.
type SearchOutcome struct {
	Results []search.Result
	Mode    search.Mode
	Timing  LegTiming
}

func (s *Service) DefaultMode() (search.Mode, error) {
	count, err := s.VectorCount()
	if err != nil {
		return "", err
	}
	if count > 0 {
		return search.ModeHybrid, nil
	}
	return search.ModeKeyword, nil
}

func (s *Service) Search(params SearchParams) (SearchOutcome, error) {
	limit := normalizeLimit(params.Limit)
	snippetMax := s.cfg.ResolveSnippetChars(params.SnippetMax)
	mode := params.Mode
	if mode == "" {
		var err error
		mode, err = s.DefaultMode()
		if err != nil {
			return SearchOutcome{}, err
		}
	}

	if _, err := NormalizeTermOp(params.TermOp); err != nil {
		return SearchOutcome{}, err
	}

	if params.Allow != nil && params.Allow.emptyConstraint() {
		return SearchOutcome{Results: nil, Mode: mode}, nil
	}

	switch mode {
	case search.ModeKeyword:
		start := time.Now()
		results, err := s.searchKeyword(params.Query, params.TermOp, limit, snippetMax, params.Allow)
		if err != nil {
			return SearchOutcome{}, err
		}
		return SearchOutcome{
			Results: results,
			Mode:    mode,
			Timing:  LegTiming{KeywordMs: elapsedMs(start)},
		}, nil
	case search.ModeVector:
		start := time.Now()
		results, err := s.searchVector(params.Query, limit, snippetMax, params.Allow)
		if err != nil {
			return SearchOutcome{}, err
		}
		return SearchOutcome{
			Results: results,
			Mode:    mode,
			Timing:  LegTiming{VectorMs: elapsedMs(start)},
		}, nil
	case search.ModeHybrid:
		results, timing, err := s.searchHybridTimed(params.Query, params.TermOp, limit, snippetMax, params.Allow)
		if err != nil {
			return SearchOutcome{}, err
		}
		return SearchOutcome{Results: results, Mode: mode, Timing: timing}, nil
	default:
		return SearchOutcome{}, fmt.Errorf("unknown search mode %q", mode)
	}
}

func elapsedMs(start time.Time) int {
	ms := int(time.Since(start) / time.Millisecond)
	if ms < 0 {
		return 0
	}
	return ms
}

func normalizeLimit(limit int) int {
	if limit <= 0 {
		return defaultSearchLimit
	}
	if limit > maxSearchLimit {
		return maxSearchLimit
	}
	return limit
}

func (s *Service) ChunkCount() (int64, error) {
	var count int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM chunks_fts`).Scan(&count)
	return count, err
}

func (s *Service) DocumentCount() (int64, error) {
	var count int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&count)
	return count, err
}

func (s *Service) Status() (search.IndexStatus, error) {
	docCount, err := s.DocumentCount()
	if err != nil {
		return search.IndexStatus{}, err
	}
	chunkCount, err := s.ChunkCount()
	if err != nil {
		return search.IndexStatus{}, err
	}
	vectorCount, err := s.VectorCount()
	if err != nil {
		return search.IndexStatus{}, err
	}
	indexedAt, err := s.getMeta("indexed_at")
	if err != nil {
		return search.IndexStatus{}, err
	}
	embedModel, err := s.getMeta("embed_model")
	if err != nil {
		return search.IndexStatus{}, err
	}
	if embedModel == "" {
		embedModel = s.cfg.EmbedModel
	}
	embedEngine, err := s.getMeta("embed_engine")
	if err != nil {
		return search.IndexStatus{}, err
	}
	if embedEngine == "" {
		embedEngine = s.wantEmbedEngine()
	}

	vectorReady := chunkCount > 0 && vectorCount == chunkCount
	status := search.IndexStatus{
		IndexDir:         s.cfg.IndexDir,
		Roots:            append([]string(nil), s.cfg.Roots...),
		DocumentCount:    int(docCount),
		ChunkCount:       int(chunkCount),
		VectorChunkCount: int(vectorCount),
		EmbedEngine:      embedEngine,
		EmbedModel:       embedModel,
		VectorReady:      vectorReady,
		OCREnabled:       s.cfg.OCREnabled,
		IndexExtensions:  s.extract.Extensions(),
		Ready:            chunkCount > 0,
	}
	if indexedAt != "" {
		status.IndexedAt = &indexedAt
	}
	if !status.Ready {
		status.Message = "index not ready; call index_paths first"
	} else if !vectorReady {
		status.Message = "vectors incomplete; run index_paths --force to embed all chunks"
	}
	return status, nil
}

func (s *Service) searchKeyword(query, termOp string, limit, snippetMax int, allow *PathAllow) ([]search.Result, error) {
	if err := s.requireIndex(); err != nil {
		return nil, err
	}

	ftsQuery, err := buildFTSQuery(query, termOp)
	if err != nil {
		return nil, err
	}
	if ftsQuery == "" {
		return nil, fmt.Errorf("query has no searchable terms")
	}

	pathClause, pathArgs := pathAllowSQL("", allow)
	args := append([]any{ftsQuery}, pathArgs...)
	args = append(args, limit)
	rows, err := s.db.Query(`
		SELECT id, file_path, line_start, text, bm25(chunks_fts) AS score
		FROM chunks_fts
		WHERE chunks_fts MATCH ?`+pathClause+`
		ORDER BY score ASC
		LIMIT ?`,
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("search index: %w", err)
	}

	results, err := scanSearchResults(rows, limit, snippetMax, query, nil)
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(results))
	for i, r := range results {
		ids[i] = r.ID
	}
	pages, err := s.chunkPagesByIDs(ids)
	if err != nil {
		return nil, err
	}
	syms, err := s.chunkSymbolsByIDs(ids)
	if err != nil {
		return nil, err
	}
	for i := range results {
		id := results[i].ID
		base := filepath.Base(results[i].Path)
		if p := pages[id]; p > 0 {
			results[i].Page = p
			results[i].Title = formatHitTitle(base, results[i].Line, p)
		}
		if cs := syms[id]; cs.Symbol != "" {
			results[i].Symbol = cs.Symbol
			results[i].Kind = cs.Kind
			results[i].Title = fmt.Sprintf("%s:%s", base, cs.Symbol)
		}
		attachKeywordLeg(&results[i], results[i].Score, i+1)
	}
	return results, nil
}

func (s *Service) searchVector(query string, limit, snippetMax int, allow *PathAllow) ([]search.Result, error) {
	if err := s.requireIndex(); err != nil {
		return nil, err
	}
	if err := s.requireMatchingEmbedModel(); err != nil {
		return nil, err
	}

	vectorCount, err := s.VectorCount()
	if err != nil {
		return nil, err
	}
	if vectorCount == 0 {
		return nil, fmt.Errorf("no vectors in index; run index_paths --force")
	}

	embedder, err := s.getEmbedder()
	if err != nil {
		return nil, err
	}
	queryVec, err := embedder.Encode(query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	vectors, err := s.loadChunkVectors(allow)
	if err != nil {
		return nil, err
	}

	hits := topKByCosine(queryVec, vectors, limit)
	scores := make(map[string]float64, len(hits))
	ids := make([]string, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.chunkID)
		scores[hit.chunkID] = float64(hit.score)
	}
	results, err := s.resultsByChunkIDs(ids, scores, snippetMax, query)
	if err != nil {
		return nil, err
	}
	for i := range results {
		attachVectorLeg(&results[i], results[i].Score, i+1)
	}
	return results, nil
}

func (s *Service) searchHybridTimed(query, termOp string, limit, snippetMax int, allow *PathAllow) ([]search.Result, LegTiming, error) {
	if err := s.requireIndex(); err != nil {
		return nil, LegTiming{}, err
	}

	kwStart := time.Now()
	keywordResults, keywordErr := s.searchKeywordCandidates(query, termOp, candidatePool, allow)
	keywordMs := elapsedMs(kwStart)

	vecStart := time.Now()
	vectorResults, vectorErr := s.searchVectorCandidates(query, candidatePool, allow)
	vectorMs := elapsedMs(vecStart)

	if len(keywordResults) == 0 && len(vectorResults) == 0 {
		if keywordErr != nil && vectorErr != nil {
			return nil, LegTiming{}, fmt.Errorf("hybrid search failed: keyword: %v; vector: %v", keywordErr, vectorErr)
		}
		if allow != nil {
			return nil, LegTiming{KeywordMs: keywordMs, VectorMs: vectorMs}, nil
		}
		return nil, LegTiming{}, fmt.Errorf("no results")
	}

	lists := make([][]rank.RankedItem, 0, 2)
	if len(keywordResults) > 0 {
		lists = append(lists, keywordResults)
	}
	if len(vectorResults) > 0 {
		lists = append(lists, vectorResults)
	}

	rrfStart := time.Now()
	merged := rank.RRF(lists, rank.DefaultRRFK, limit)
	rrfMs := elapsedMs(rrfStart)

	scores := make(map[string]float64, len(merged))
	ids := make([]string, 0, len(merged))
	for _, item := range merged {
		ids = append(ids, item.ID)
		scores[item.ID] = item.Score
	}
	results, err := s.resultsByChunkIDs(ids, scores, snippetMax, query)
	if err != nil {
		return nil, LegTiming{}, err
	}
	attachHybridLegScores(results, keywordResults, vectorResults)
	return results, LegTiming{
		KeywordMs: keywordMs,
		VectorMs:  vectorMs,
		RRFMs:     rrfMs,
	}, nil
}

func (s *Service) searchKeywordCandidates(query, termOp string, limit int, allow *PathAllow) ([]rank.RankedItem, error) {
	ftsQuery, err := buildFTSQuery(query, termOp)
	if err != nil {
		return nil, err
	}
	if ftsQuery == "" {
		return nil, fmt.Errorf("query has no searchable terms")
	}

	pathClause, pathArgs := pathAllowSQL("", allow)
	args := append([]any{ftsQuery}, pathArgs...)
	args = append(args, limit)
	rows, err := s.db.Query(`
		SELECT id, bm25(chunks_fts) AS score
		FROM chunks_fts
		WHERE chunks_fts MATCH ?`+pathClause+`
		ORDER BY score ASC
		LIMIT ?`,
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("search index: %w", err)
	}
	defer rows.Close()

	items := make([]rank.RankedItem, 0, limit)
	for rows.Next() {
		var id string
		var score float64
		if err := rows.Scan(&id, &score); err != nil {
			return nil, err
		}
		items = append(items, rank.RankedItem{ID: id, Score: score})
	}
	return items, rows.Err()
}

func (s *Service) searchVectorCandidates(query string, limit int, allow *PathAllow) ([]rank.RankedItem, error) {
	if err := s.requireMatchingEmbedModel(); err != nil {
		return nil, err
	}
	vectorCount, err := s.VectorCount()
	if err != nil {
		return nil, err
	}
	if vectorCount == 0 {
		return nil, nil
	}

	embedder, err := s.getEmbedder()
	if err != nil {
		return nil, err
	}
	queryVec, err := embedder.Encode(query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	vectors, err := s.loadChunkVectors(allow)
	if err != nil {
		return nil, err
	}

	hits := topKByCosine(queryVec, vectors, limit)
	items := make([]rank.RankedItem, 0, len(hits))
	for _, hit := range hits {
		items = append(items, rank.RankedItem{ID: hit.chunkID, Score: float64(hit.score)})
	}
	return items, nil
}

func (s *Service) resultsByChunkIDs(ids []string, scores map[string]float64, snippetMax int, query string) ([]search.Result, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}

	sqlQuery := fmt.Sprintf(`
		SELECT id, file_path, line_start, text
		FROM chunks_fts
		WHERE id IN (%s)`, joinPlaceholders(placeholders))

	rows, err := s.db.Query(sqlQuery, args...)
	if err != nil {
		return nil, err
	}

	type row struct {
		id, filePath, text string
		lineStart          int
	}
	raw := make([]row, 0, len(ids))
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.filePath, &r.lineStart, &r.text); err != nil {
			_ = rows.Close()
			return nil, err
		}
		raw = append(raw, r)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}

	pages, err := s.chunkPagesByIDs(ids)
	if err != nil {
		return nil, err
	}
	syms, err := s.chunkSymbolsByIDs(ids)
	if err != nil {
		return nil, err
	}

	byID := make(map[string]search.Result, len(ids))
	for _, r := range raw {
		page := pages[r.id]
		base := filepath.Base(r.filePath)
		cs := syms[r.id]
		title := formatHitTitle(base, r.lineStart, page)
		if cs.Symbol != "" {
			title = fmt.Sprintf("%s:%s", base, cs.Symbol)
		}
		byID[r.id] = search.Result{
			ID:      r.id,
			Title:   title,
			Path:    r.filePath,
			Snippet: snippetAround(r.text, query, snippetMax),
			Score:   scores[r.id],
			Source:  "local",
			Line:    r.lineStart,
			Page:    page,
			Symbol:  cs.Symbol,
			Kind:    cs.Kind,
		}
	}

	results := make([]search.Result, 0, len(ids))
	for _, id := range ids {
		if r, ok := byID[id]; ok {
			results = append(results, r)
		}
	}
	return results, nil
}

func (s *Service) chunkPagesByIDs(ids []string) (map[string]int, error) {
	out := make(map[string]int, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	q := fmt.Sprintf(`SELECT chunk_id, page FROM chunk_pages WHERE chunk_id IN (%s)`, joinPlaceholders(placeholders))
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var page int
		if err := rows.Scan(&id, &page); err != nil {
			return nil, err
		}
		out[id] = page
	}
	return out, rows.Err()
}

type chunkSymbolMeta struct {
	Symbol string
	Kind   string
}

func (s *Service) chunkSymbolsByIDs(ids []string) (map[string]chunkSymbolMeta, error) {
	out := make(map[string]chunkSymbolMeta, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	q := fmt.Sprintf(`SELECT chunk_id, symbol, kind FROM chunk_symbols WHERE chunk_id IN (%s)`, joinPlaceholders(placeholders))
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, sym, kind string
		if err := rows.Scan(&id, &sym, &kind); err != nil {
			return nil, err
		}
		out[id] = chunkSymbolMeta{Symbol: sym, Kind: kind}
	}
	return out, rows.Err()
}

func formatHitTitle(base string, line, page int) string {
	if page > 0 {
		return fmt.Sprintf("%s:p.%d", base, page)
	}
	return fmt.Sprintf("%s:%d", base, line)
}

func scanSearchResults(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}, limit, snippetMax int, query string, pages map[string]int) ([]search.Result, error) {
	results := make([]search.Result, 0, limit)
	for rows.Next() {
		var id, filePath, text string
		var lineStart int
		var score float64
		if err := rows.Scan(&id, &filePath, &lineStart, &text, &score); err != nil {
			return nil, err
		}
		page := 0
		if pages != nil {
			page = pages[id]
		}
		base := filepath.Base(filePath)
		results = append(results, search.Result{
			ID:      id,
			Title:   formatHitTitle(base, lineStart, page),
			Path:    filePath,
			Snippet: snippetAround(text, query, snippetMax),
			Score:   score,
			Source:  "local",
			Line:    lineStart,
			Page:    page,
		})
	}
	return results, rows.Err()
}

func (s *Service) requireIndex() error {
	count, err := s.ChunkCount()
	if err != nil {
		return fmt.Errorf("read index: %w", err)
	}
	if count == 0 {
		return fmt.Errorf("index not ready; call index_paths first")
	}
	return nil
}

func (s *Service) Ready() (bool, error) {
	count, err := s.ChunkCount()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func joinPlaceholders(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}
