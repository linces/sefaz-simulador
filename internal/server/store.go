package server

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// DocRecord represents an authorized NF-e / NFC-e stored in memory.
type DocRecord struct {
	ChNFe      string    `json:"chNFe"`
	NProt      string    `json:"nProt"`
	DigVal     string    `json:"digVal"`
	Mod        string    `json:"mod"`
	CUF        string    `json:"cUF"`
	VNF        float64   `json:"vNF"`
	Cancelled  bool      `json:"cancelled"`
	Events     []string  `json:"events,omitempty"`
	ReceivedAt time.Time `json:"receivedAt"`
}

// Store keeps mock state thread-safely in memory with zero external database.
type Store struct {
	mu       sync.RWMutex
	docs     map[string]*DocRecord
	distHits map[string]int
	seq      atomic.Int64
}

// NewStore creates an empty in-memory mock store.
func NewStore() *Store {
	return &Store{
		docs:     make(map[string]*DocRecord),
		distHits: make(map[string]int),
	}
}

// NextProtocol generates a deterministic-looking 15-digit protocol number.
func (s *Store) NextProtocol(cUF string) string {
	if len(cUF) != 2 {
		cUF = "31"
	}
	n := s.seq.Add(1)
	year := time.Now().UTC().Format("06")
	return fmt.Sprintf("1%s%s%010d", cUF, year, n)
}

// Get returns a copy of a document record if present.
func (s *Store) Get(chNFe string) (DocRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.docs[chNFe]
	if !ok {
		return DocRecord{}, false
	}
	cp := *r
	if len(r.Events) > 0 {
		cp.Events = append([]string(nil), r.Events...)
	}
	return cp, true
}

// Authorize stores a document, returning (record, duplicate, sameDigest).
func (s *Store) Authorize(rec DocRecord) (DocRecord, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.docs[rec.ChNFe]; ok {
		return *existing, true, existing.DigVal == rec.DigVal
	}
	rec.ReceivedAt = time.Now().UTC()
	if rec.NProt == "" {
		rec.NProt = s.NextProtocol(rec.CUF)
	}
	cp := rec
	s.docs[rec.ChNFe] = &cp
	return cp, false, false
}

// RecordEvent attaches an event type code to an existing authorized document.
func (s *Store) RecordEvent(chNFe, tpEvento string) (DocRecord, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.docs[chNFe]
	if !ok {
		return DocRecord{}, false
	}
	r.Events = append(r.Events, tpEvento)
	if tpEvento == "110111" || tpEvento == "110112" {
		r.Cancelled = true
	}
	cp := *r
	cp.Events = append([]string(nil), r.Events...)
	return cp, true
}

// RecordDistHit increments Distribution DFe hit counter per CNPJ for cStat 656 simulation.
func (s *Store) RecordDistHit(cnpj string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.distHits[cnpj]++
	return s.distHits[cnpj]
}

// Count returns total authorized documents.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.docs)
}

// Reset clears all stored documents and counters.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docs = make(map[string]*DocRecord)
	s.distHits = make(map[string]int)
}
