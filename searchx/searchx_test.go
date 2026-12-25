package searchx

import (
	"fmt"
	"testing"
)

func TestSearchAutocompleteAndFuzzy(t *testing.T) {
	idx := NewIndex[string]()
	idx.Upsert(Document[string]{ID: "1", Text: "Binary Search Trees", Tags: []string{"dsa", "trees"}, Boost: 1.5, Data: "course-1"})
	idx.Upsert(Document[string]{ID: "2", Text: "Binary Heap Priority Queue", Tags: []string{"dsa"}, Boost: 1.0, Data: "course-2"})
	idx.Upsert(Document[string]{ID: "3", Text: "PostgreSQL Indexing Guide", Tags: []string{"sql", "db"}, Boost: 1.2, Data: "course-3"})

	// 1. Prefix Autocomplete (O(L) Trie)
	ac := idx.Autocomplete("bin", 5)
	if len(ac) != 2 || ac[0].ID != "1" {
		t.Fatalf("unexpected autocomplete results: %+v", ac)
	}

	// 2. Exact / BM25 multi-word search
	res := idx.Search("binary search")
	if len(res) == 0 || res[0].Document.ID != "1" {
		t.Fatalf("expected doc 1 ranked first, got %+v", res)
	}

	// 3. Typo-tolerant fuzzy search ("binry serch" -> 1 edit away per token)
	fuzzy := idx.Search("binry serch", WithMaxEdits(1))
	if len(fuzzy) == 0 || fuzzy[0].Document.ID != "1" {
		t.Fatalf("expected fuzzy match for doc 1, got %+v", fuzzy)
	}

	// 4. Delete removes from index and autocomplete
	if !idx.Delete("1") || idx.Len() != 2 {
		t.Fatalf("expected Delete(1) true and Len()=2, got Len=%d", idx.Len())
	}
	acAfter := idx.Autocomplete("binary search", 5)
	if len(acAfter) != 0 {
		t.Fatalf("expected deleted doc not to appear in autocomplete, got %+v", acAfter)
	}
}

func TestGetAndClear(t *testing.T) {
	idx := NewIndex[int]()
	idx.Upsert(Document[int]{ID: "doc-1", Text: "Go Programming", Data: 100})

	doc, ok := idx.Get("doc-1")
	if !ok || doc.Data != 100 {
		t.Fatal("Get failed")
	}

	if _, ok := idx.Get("missing"); ok {
		t.Fatal("expected missing doc to return false")
	}

	idx.Clear()
	if idx.Len() != 0 {
		t.Fatal("Clear failed")
	}
}

func TestEditDistance(t *testing.T) {
	if d := EditDistance("kitten", "sitting"); d != 3 {
		t.Fatalf("EditDistance(kitten, sitting) = %d, want 3", d)
	}
	if d := EditDistance("binary", "binry"); d != 1 {
		t.Fatalf("EditDistance(binary, binry) = %d, want 1", d)
	}
}

func BenchmarkSearchAndAutocomplete(b *testing.B) {
	idx := NewIndex[int]()
	for i := 0; i < 500; i++ {
		idx.Upsert(Document[int]{
			ID:   fmt.Sprintf("doc-%d", i),
			Text: fmt.Sprintf("Course %d Data Structures Algorithms Graph %d", i, i%20),
			Data: i,
		})
	}
	b.Run("Autocomplete", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = idx.Autocomplete("algor", 5)
		}
	})
	b.Run("Search", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = idx.Search("data structures", WithLimit(5))
		}
	})
}
