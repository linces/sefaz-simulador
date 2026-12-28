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

// ReceiptRecord stores an asynchronous NF-e batch receipt (indSinc=0 -> nRec -> NFeRetAutorizacao4).
type ReceiptRecord struct {
	NRec      string    `json:"nRec"`
	CUF       string    `json:"cUF"`
	ChNFe     string    `json:"chNFe"`
	NProt     string    `json:"nProt"`
	DigVal    string    `json:"digVal"`
	CStat     string    `json:"cStat"`
	XMotivo   string    `json:"xMotivo"`
	CreatedAt time.Time `json:"createdAt"`
}

// InutRecord stores a voided numbering range (NFeInutilizacao4 -> cStat 102 / rejects future with 206).
type InutRecord struct {
	CUF       string    `json:"cUF"`
	CNPJ      string    `json:"cnpj"`
	Mod       string    `json:"mod"`
	Serie     string    `json:"serie"`
	NIni      int       `json:"nNFIni"`
	NFin      int       `json:"nNFFin"`
	NProt     string    `json:"nProt"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store keeps mock state thread-safely in memory with zero external database.
type Store struct {
	mu         sync.RWMutex
	docs       map[string]*DocRecord
	receipts   map[string]*ReceiptRecord
	inuts      []InutRecord
	activeMDFe map[string][]string // chMDFe -> linked chCTe slice
	distHits   map[string]int
	seq        atomic.Int64
	recSeq     atomic.Int64
}

// NewStore creates an empty in-memory mock store.
func NewStore() *Store {
	return &Store{
		docs:       make(map[string]*DocRecord),
		receipts:   make(map[string]*ReceiptRecord),
		activeMDFe: make(map[string][]string),
		distHits:   make(map[string]int),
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

// NextReceipt generates a 15-digit asynchronous batch receipt number (nRec).
func (s *Store) NextReceipt(cUF string) string {
	if len(cUF) != 2 {
		cUF = "31"
	}
	n := s.recSeq.Add(1)
	return fmt.Sprintf("%s1000000%06d", cUF, n)
}

// SaveReceipt stores an async batch receipt for polling via NFeRetAutorizacao4.
func (s *Store) SaveReceipt(r ReceiptRecord) ReceiptRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.NRec == "" {
		r.NRec = s.NextReceipt(r.CUF)
	}
	r.CreatedAt = time.Now().UTC()
	cp := r
	s.receipts[r.NRec] = &cp
	return cp
}

// GetReceipt looks up a previously submitted async batch receipt.
func (s *Store) GetReceipt(nRec string) (ReceiptRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.receipts[nRec]
	if !ok {
		return ReceiptRecord{}, false
	}
	return *r, true
}

// SaveInut stores a voided NF-e/NFC-e numbering range.
func (s *Store) SaveInut(rec InutRecord) InutRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec.CreatedAt = time.Now().UTC()
	if rec.NProt == "" {
		rec.NProt = s.NextProtocol(rec.CUF)
	}
	s.inuts = append(s.inuts, rec)
	return rec
}

// IsInutilizado reports whether a document's numbering falls inside a voided range.
func (s *Store) IsInutilizado(cUF, cnpj, mod, serie string, num int) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.inuts {
		if r.CUF == cUF && (r.CNPJ == "" || r.CNPJ == cnpj) && r.Mod == mod && r.Serie == serie && num >= r.NIni && num <= r.NFin {
			return true
		}
	}
	return false
}

// Counts returns (docs, receipts, inuts).
func (s *Store) Counts() (int, int, int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.docs), len(s.receipts), len(s.inuts)
}

// AuthorizeMDFe stores an active MDF-e and its linked CT-e keys.
func (s *Store) AuthorizeMDFe(chMDFe, cUF string, linkedCTes []string) (DocRecord, bool, bool) {
	rec, dup, same := s.Authorize(DocRecord{ChNFe: chMDFe, Mod: "58", CUF: cUF})
	if !dup && len(linkedCTes) > 0 {
		s.mu.Lock()
		s.activeMDFe[chMDFe] = append([]string(nil), linkedCTes...)
		s.mu.Unlock()
	}
	return rec, dup, same
}

// CloseMDFe marks an MDF-e closed (releases linked CT-es for cancellation).
func (s *Store) CloseMDFe(chMDFe string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.activeMDFe, chMDFe)
}

// HasActiveMDFeForCTe checks if any open MDF-e references the given CT-e key.
func (s *Store) HasActiveMDFeForCTe(chCTe string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, list := range s.activeMDFe {
		for _, c := range list {
			if c == chCTe {
				return true
			}
		}
	}
	return false
}

// Reset clears all stored documents and counters.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docs = make(map[string]*DocRecord)
	s.receipts = make(map[string]*ReceiptRecord)
	s.inuts = nil
	s.activeMDFe = make(map[string][]string)
	s.distHits = make(map[string]int)
}
