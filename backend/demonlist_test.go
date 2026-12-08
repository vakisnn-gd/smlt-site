package main

import (
	"strings"
	"testing"
)

func TestExactDemonlistUserRejectsPartialSearchResults(t *testing.T) {
	users := []demonlistUser{{ID: 1, Username: "PlayerOne"}, {ID: 2, Username: "PlayerOneAlt"}}
	if got, ok := exactDemonlistUser(users, "playerone"); !ok || got.ID != 1 {
		t.Fatalf("exact match = %+v, %v; want ID 1, true", got, ok)
	}
	if got, ok := exactDemonlistUser(users, "Player"); ok {
		t.Fatalf("partial match returned %+v", got)
	}
}

func TestDemonlistCacheHasHardEntryAndByteLimits(t *testing.T) {
	demonlistCacheMu.Lock()
	oldCache, oldBytes := demonlistCache, demonlistCacheBytes
	demonlistCache = make(map[string]cachedDemonlistResponse)
	demonlistCacheBytes = 0
	demonlistCacheMu.Unlock()
	t.Cleanup(func() {
		demonlistCacheMu.Lock()
		demonlistCache, demonlistCacheBytes = oldCache, oldBytes
		demonlistCacheMu.Unlock()
	})

	for i := 0; i < demonlistCacheMaxEntries+1; i++ {
		cachedDemonlistPut("key-"+strings.Repeat("x", i%7)+string(rune(i)), []byte("body"))
	}
	demonlistCacheMu.Lock()
	entries, usedBytes := len(demonlistCache), demonlistCacheBytes
	demonlistCacheMu.Unlock()
	if entries > demonlistCacheMaxEntries {
		t.Fatalf("cache entries = %d, max %d", entries, demonlistCacheMaxEntries)
	}
	if usedBytes > demonlistCacheMaxBytes {
		t.Fatalf("cache bytes = %d, max %d", usedBytes, demonlistCacheMaxBytes)
	}
	cachedDemonlistPut("oversized", make([]byte, demonlistCacheMaxBytes+1))
	demonlistCacheMu.Lock()
	entriesAfterOversized := len(demonlistCache)
	demonlistCacheMu.Unlock()
	if entriesAfterOversized != entries {
		t.Fatal("oversized value was cached")
	}
	cachedDemonlistPut("large", make([]byte, demonlistCacheMaxBytes-8))
	cachedDemonlistPut("small", []byte("body"))
	demonlistCacheMu.Lock()
	usedBytes = demonlistCacheBytes
	demonlistCacheMu.Unlock()
	if usedBytes > demonlistCacheMaxBytes {
		t.Fatalf("cache bytes after eviction = %d, max %d", usedBytes, demonlistCacheMaxBytes)
	}
}
