package titledb

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Entry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type VersionDB struct {
	versions map[string]map[string]string
}

type DB struct {
	entries map[string]*Entry
}

func Load(path string) (*DB, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading titledb: %w", err)
	}

	var raw map[string]Entry
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing titledb: %w", err)
	}

	db := &DB{entries: make(map[string]*Entry, len(raw))}
	for _, entry := range raw {
		if entry.ID == "" || entry.Name == "" {
			continue
		}
		key := strings.ToUpper(entry.ID)
		e := entry
		if existing, ok := db.entries[key]; ok {
			if len(e.Name) < len(existing.Name) {
				db.entries[key] = &e
			}
		} else {
			db.entries[key] = &e
		}
	}

	return db, nil
}

func LoadVersions(path string) (*VersionDB, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading versions db: %w", err)
	}

	var raw map[string]map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing versions db: %w", err)
	}

	vdb := &VersionDB{versions: make(map[string]map[string]string, len(raw))}
	for tid, versions := range raw {
		vdb.versions[strings.ToUpper(tid)] = versions
	}
	return vdb, nil
}

func (vdb *VersionDB) LookupDate(titleID string, version uint32) string {
	titleID = strings.ToUpper(titleID)
	versionStr := fmt.Sprintf("%d", version)

	if versions, ok := vdb.versions[titleID]; ok {
		if date, ok := versions[versionStr]; ok {
			return date
		}
	}

	if len(titleID) == 16 {
		baseTID := titleID[:13] + "000"
		if versions, ok := vdb.versions[baseTID]; ok {
			if date, ok := versions[versionStr]; ok {
				return date
			}
		}
	}

	return ""
}

func (db *DB) Lookup(titleID string) *Entry {
	titleID = strings.ToUpper(titleID)

	if e, ok := db.entries[titleID]; ok {
		return e
	}

	if len(titleID) == 16 {
		baseTID := titleID[:13] + "000"
		if e, ok := db.entries[baseTID]; ok {
			return e
		}
	}

	return nil
}
