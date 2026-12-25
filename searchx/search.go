package searchx

import (
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Document represents an indexed item with searchable Text, optional Tags, Boost weight, and typed Data.
type Document[T any] struct {
	ID    string
	Text  string
	Tags  []string
	Boost float64
	Data  T
}

// SearchResult pairs a matched Document with its relevance Score.
type SearchResult[T any] struct {
	Document Document[T]
	Score    float64
}

type indexedDoc[T any] struct {
	doc    Document[T]
	tokens []string
}

type trieNode struct {
	children map[rune]*trieNode
	docIDs   map[string]struct{}
}

// Index is a thread-safe in-memory search engine combining an O(L) Prefix Trie for autocomplete,
// an inverted index for BM25-style scoring, and space-optimized Levenshtein fuzzy matching.
type Index[T any] struct {
	mu       sync.RWMutex
	docs     map[string]*indexedDoc[T]
	inverted map[string]map[string]int // token -> docID -> term frequency
	root     *trieNode
	totalLen int
}

// NewIndex creates an empty generic search Index.
func NewIndex[T any]() *Index[T] {
	return &Index[T]{
		docs:     make(map[string]*indexedDoc[T]),
		inverted: make(map[string]map[string]int),
		root:     &trieNode{children: make(map[rune]*trieNode), docIDs: make(map[string]struct{})},
	}
}

// Upsert inserts or updates a document in the index.
func (idx *Index[T]) Upsert(doc Document[T]) {
	if doc.ID == "" {
		return
	}
	if doc.Boost <= 0 {
		doc.Boost = 1.0
	}

	idx.mu.Lock()
	defer idx.mu.Unlock()

	if existing, ok := idx.docs[doc.ID]; ok {
		idx.removeLocked(existing)
	}

	tokens := tokenize(doc.Text, doc.Tags)
	entry := &indexedDoc[T]{doc: doc, tokens: tokens}
	idx.docs[doc.ID] = entry
	idx.totalLen += len(tokens)

	for _, tok := range tokens {
		postings, ok := idx.inverted[tok]
		if !ok {
			postings = make(map[string]int)
			idx.inverted[tok] = postings
		}
		postings[doc.ID]++
		idx.trieInsertLocked(tok, doc.ID)
	}
	// Also insert normalized full title prefix for phrase autocomplete.
	normTitle := strings.ToLower(strings.TrimSpace(doc.Text))
	if normTitle != "" {
		idx.trieInsertLocked(normTitle, doc.ID)
	}
}

// Delete removes a document by ID.
func (idx *Index[T]) Delete(id string) bool {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	entry, ok := idx.docs[id]
	if !ok {
		return false
	}
	idx.removeLocked(entry)
	return true
}

// Len returns the number of indexed documents.
func (idx *Index[T]) Len() int {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return len(idx.docs)
}

// Get retrieves an indexed document by its ID.
func (idx *Index[T]) Get(id string) (Document[T], bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	entry, ok := idx.docs[id]
	if !ok {
		var zero Document[T]
		return zero, false
	}
	return entry.doc, true
}

// Clear removes all indexed documents, inverted index entries, and prefix trie nodes.
func (idx *Index[T]) Clear() {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	idx.docs = make(map[string]*indexedDoc[T])
	idx.inverted = make(map[string]map[string]int)
	idx.root = &trieNode{children: make(map[rune]*trieNode), docIDs: make(map[string]struct{})}
	idx.totalLen = 0
}

type searchConfig struct {
	limit    int
	maxEdits int
}

// SearchOption configures Search behavior.
type SearchOption func(*searchConfig)

// WithLimit sets the maximum number of returned results (default 10).
func WithLimit(n int) SearchOption {
	return func(c *searchConfig) {
		if n > 0 {
			c.limit = n
		}
	}
}

// WithMaxEdits sets the maximum Levenshtein edit distance for fuzzy matching (default 1; 0 disables fuzzy).
func WithMaxEdits(edits int) SearchOption {
	return func(c *searchConfig) {
		if edits >= 0 {
			c.maxEdits = edits
		}
	}
}

// Autocomplete returns up to limit documents matching prefix in O(L) Trie traversal.
func (idx *Index[T]) Autocomplete(prefix string, limit int) []Document[T] {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	if prefix == "" {
		return nil
	}
	if limit <= 0 {
		limit = 10
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	node := idx.root
	for _, r := range prefix {
		next, ok := node.children[r]
		if !ok {
			return nil
		}
		node = next
	}

	seen := make(map[string]struct{})
	idx.collectTrieDocsLocked(node, seen)

	out := make([]Document[T], 0, len(seen))
	for id := range seen {
		if entry, ok := idx.docs[id]; ok {
			out = append(out, entry.doc)
		}
	}
	slices.SortFunc(out, func(a, b Document[T]) int {
		if a.Boost > b.Boost {
			return -1
		}
		if a.Boost < b.Boost {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Search scores and ranks documents using BM25-style IDF weighting, prefix bonuses, and fuzzy edit distance.
func (idx *Index[T]) Search(query string, opts ...SearchOption) []SearchResult[T] {
	cfg := searchConfig{limit: 10, maxEdits: 1}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	qTokens := tokenize(query, nil)
	if len(qTokens) == 0 {
		return nil
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	numDocs := float64(len(idx.docs))
	if numDocs == 0 {
		return nil
	}
	avgLen := float64(idx.totalLen) / numDocs
	if avgLen <= 0 {
		avgLen = 1
	}

	scores := make(map[string]float64)

	for _, qt := range qTokens {
		// 1. Exact inverted index match (BM25-lite)
		if postings, ok := idx.inverted[qt]; ok {
			idf := math.Log(1 + (numDocs-float64(len(postings))+0.5)/(float64(len(postings))+0.5))
			for docID, tf := range postings {
				docLen := float64(len(idx.docs[docID].tokens))
				k1 := 1.2
				b := 0.75
				tfNorm := (float64(tf) * (k1 + 1)) / (float64(tf) + k1*(1-b+b*(docLen/avgLen)))
				scores[docID] += idf * tfNorm
			}
			continue
		}

		// 2. Prefix / Fuzzy fallback over vocabulary
		for term, postings := range idx.inverted {
			weight := 0.0
			if strings.HasPrefix(term, qt) {
				weight = 0.7
			} else if cfg.maxEdits > 0 && len(qt) >= 3 && absInt(len(term)-len(qt)) <= cfg.maxEdits {
				dist := editDistanceWithin(qt, term, cfg.maxEdits)
				if dist <= cfg.maxEdits {
					weight = 0.5 / float64(dist+1)
				}
			}
			if weight > 0 {
				idf := math.Log(1 + (numDocs-float64(len(postings))+0.5)/(float64(len(postings))+0.5))
				for docID := range postings {
					scores[docID] += idf * weight
				}
			}
		}
	}

	results := make([]SearchResult[T], 0, len(scores))
	for docID, sc := range scores {
		entry := idx.docs[docID]
		results = append(results, SearchResult[T]{
			Document: entry.doc,
			Score:    sc * entry.doc.Boost,
		})
	}
	slices.SortFunc(results, func(a, b SearchResult[T]) int {
		if a.Score > b.Score {
			return -1
		}
		if a.Score < b.Score {
			return 1
		}
		return strings.Compare(a.Document.ID, b.Document.ID)
	})
	if len(results) > cfg.limit {
		results = results[:cfg.limit]
	}
	return results
}

// EditDistance computes Levenshtein edit distance in O(min(m, n)) space.
func EditDistance(a, b string) int {
	return editDistanceWithin(a, b, -1)
}

func editDistanceWithin(a, b string, maxEdits int) int {
	if isASCII(a) && isASCII(b) {
		return editDistanceBytes(a, b, maxEdits)
	}
	ra := []rune(a)
	rb := []rune(b)
	if len(ra) < len(rb) {
		ra, rb = rb, ra
	}
	if len(rb) == 0 {
		return len(ra)
	}

	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		rowMin := curr[0]
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			v := min(curr[j-1]+1, min(prev[j]+1, prev[j-1]+cost))
			curr[j] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if maxEdits >= 0 && rowMin > maxEdits {
			return maxEdits + 1
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}

func editDistanceBytes(a, b string, maxEdits int) int {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(b) == 0 {
		return len(a)
	}
	var stackPrev [64]int
	var stackCurr [64]int
	var prev, curr []int
	if len(b)+1 <= len(stackPrev) {
		prev = stackPrev[:len(b)+1]
		curr = stackCurr[:len(b)+1]
	} else {
		prev = make([]int, len(b)+1)
		curr = make([]int, len(b)+1)
	}
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		curr[0] = i
		rowMin := curr[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := min(curr[j-1]+1, min(prev[j]+1, prev[j-1]+cost))
			curr[j] = v
			if v < rowMin {
				rowMin = v
			}
		}
		if maxEdits >= 0 && rowMin > maxEdits {
			return maxEdits + 1
		}
		prev, curr = curr, prev
	}
	return prev[len(b)]
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func (idx *Index[T]) removeLocked(entry *indexedDoc[T]) {
	id := entry.doc.ID
	delete(idx.docs, id)
	idx.totalLen -= len(entry.tokens)
	for _, tok := range entry.tokens {
		if postings, ok := idx.inverted[tok]; ok {
			delete(postings, id)
			if len(postings) == 0 {
				delete(idx.inverted, tok)
			}
		}
		idx.trieDeleteLocked(tok, id)
	}
	normTitle := strings.ToLower(strings.TrimSpace(entry.doc.Text))
	if normTitle != "" {
		idx.trieDeleteLocked(normTitle, id)
	}
}

func (idx *Index[T]) trieInsertLocked(word, docID string) {
	node := idx.root
	for _, r := range word {
		next, ok := node.children[r]
		if !ok {
			next = &trieNode{children: make(map[rune]*trieNode), docIDs: make(map[string]struct{})}
			node.children[r] = next
		}
		node = next
	}
	node.docIDs[docID] = struct{}{}
}

func (idx *Index[T]) trieDeleteLocked(word, docID string) {
	type step struct {
		parent *trieNode
		r      rune
	}
	var path []step
	node := idx.root
	for _, r := range word {
		next, ok := node.children[r]
		if !ok {
			return
		}
		path = append(path, step{parent: node, r: r})
		node = next
	}
	delete(node.docIDs, docID)
	for i := len(path) - 1; i >= 0; i-- {
		if len(node.docIDs) > 0 || len(node.children) > 0 {
			break
		}
		delete(path[i].parent.children, path[i].r)
		node = path[i].parent
	}
}

func (idx *Index[T]) collectTrieDocsLocked(node *trieNode, seen map[string]struct{}) {
	for id := range node.docIDs {
		seen[id] = struct{}{}
	}
	for _, child := range node.children {
		idx.collectTrieDocsLocked(child, seen)
	}
}

func tokenize(text string, tags []string) []string {
	var out []string
	appendTokens := func(s string) {
		var b strings.Builder
		for _, r := range strings.ToLower(s) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			} else if b.Len() > 0 {
				out = append(out, b.String())
				b.Reset()
			}
		}
		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}
	appendTokens(text)
	for _, t := range tags {
		appendTokens(t)
	}
	return out
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
