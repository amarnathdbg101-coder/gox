# `searchx` — Fast In-Memory Search, Autocomplete & Fuzzy Engine

A zero-dependency, thread-safe, in-memory search engine for Go featuring an $O(L)$ Prefix Trie for instant autocomplete, BM25-style inverted index ranking, and space-optimized Levenshtein fuzzy matching (`github.com/amarnathdbg101-coder/gox/searchx`).

---

## 🚀 Complete Feature & Method Reference

### 1. Document Indexing & Autocomplete (`Upsert`, `Autocomplete`)
```go
idx := searchx.NewIndex[string]()

// Index document with custom data pointer, tags, and boost
idx.Upsert(searchx.Document[string]{
	ID:    "1",
	Text:  "Binary Search Trees",
	Tags:  []string{"dsa", "trees"},
	Boost: 1.5,
	Data:  "/courses/binary-search",
})

// O(L) Instant Prefix Autocomplete Suggestions
suggestions := idx.Autocomplete("bin", 5)
```

### 2. BM25 Ranking & Typo-Tolerant Fuzzy Search (`Search`)
```go
// Search query with edit-distance typo tolerance (fuzzy matching)
results := idx.Search("binry serch",
	searchx.WithLimit(5),
	searchx.WithMaxEdits(1),
	searchx.WithMinScore(0.1),
)

for _, res := range results {
	fmt.Printf("Doc %s (Score: %.2f) -> %v\n", res.Doc.ID, res.Score, res.Doc.Data)
}
```

### 3. Standalone Levenshtein Distance (`EditDistance`)
```go
// O(min(m,n)) space-optimized Levenshtein distance
dist := searchx.EditDistance("algorithm", "algoritm") // Output: 1
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `searchx.NewIndex[T]()` | Constructs a thread-safe generic search index for data type `T` |
| `Index.Upsert(doc)` | Indexes or updates a `Document[T]` in inverted index & prefix trie |
| `Index.Delete(docID)` | Removes a document from inverted index and trie |
| `Index.Search(query, opts...)` | Executes ranked multi-term search returning `[]SearchResult[T]` |
| `Index.Autocomplete(prefix, limit)` | Returns top `limit` autocomplete suggestions in $O(L)$ time |
| `Index.Len()` | Returns total indexed document count |
| `searchx.WithLimit(n)` | Sets maximum search results limit (default: 10) |
| `searchx.WithMaxEdits(n)` | Sets maximum Levenshtein typo distance (default: 0) |
| `searchx.WithMinScore(s)` | Filters out search results below minimum BM25 score |
| `searchx.EditDistance(a, b)` | Calculates edit distance between strings `a` and `b` |
