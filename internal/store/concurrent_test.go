package store

import (
	"path/filepath"
	"sync"
	"testing"
)

// The service and set-password may open a new database at the same moment.
func TestConcurrentFirstOpen(t *testing.T) {
	for round := range 50 {
		path := filepath.Join(t.TempDir(), "panel.db")
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				s, err := Open(path)
				if err != nil {
					t.Errorf("round %d: %v", round, err)
					return
				}
				defer s.Close()
				if err := s.SetPassword("segredo-forte"); err != nil {
					t.Errorf("round %d: %v", round, err)
				}
			})
		}
		wg.Wait()
		if t.Failed() {
			return
		}
	}
}
