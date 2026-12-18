# searchx

Zero-dependency in-memory search engine for Go with an `O(L)` Prefix Trie for autocomplete, BM25-style inverted index ranking, and typo-tolerant Levenshtein fuzzy matching (`github.com/amarnathdbg101-coder/gox/searchx`).

## The Problem

Many Go backends (courses, notes, products, FAQs, commands) need fast autocomplete and typo-tolerant search over thousands of records without deploying and maintaining Elasticsearch or Meilisearch.

## How `searchx` Solves It

- **`O(L)` Prefix Trie (`Autocomplete`):** Instant prefix suggestions sorted by `Boost`.
- **Inverted Index + BM25-Style IDF Scoring (`Search`):** Ranks exact and multi-word matches accurately.
- **Space-Optimized Levenshtein (`EditDistance`):** `O(min(m, n))` DP fuzzy fallback (`WithMaxEdits`) so minor typos still find the right result.
- **Generic & Thread-Safe (`Index[T]`):** Attach any typed `Data T` directly to documents.

## Quick Start

```go
idx := searchx.NewIndex[string]()
idx.Upsert(searchx.Document[string]{
    ID:    "1",
    Text:  "Binary Search Trees",
    Tags:  []string{"dsa", "trees"},
    Boost: 1.5,
    Data:  "/courses/binary-search",
})

suggestions := idx.Autocomplete("bin", 5)
results := idx.Search("binry serch", searchx.WithLimit(5), searchx.WithMaxEdits(1))
```
