package store

import (
	"context"

	"github.com/technoprodev/universal-admin/internal/db"
)

// Stats is the size of every table the account may read: rows (estimated
// on big tables) and bytes on disk.
func (s *Store) Stats(ctx context.Context) (map[string]db.TableStats, error) {
	var names []string
	for _, t := range s.Model.Tables {
		if t.Permissions.Read {
			names = append(names, t.Name)
		}
	}
	st, err := s.db.Stats(ctx, names)
	if err != nil {
		return nil, s.dbError(err)
	}
	return st, nil
}
