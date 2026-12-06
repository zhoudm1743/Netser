package nettool

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.etcd.io/bbolt"
)

const messagesBucket = "messages"

// messageStore keeps one bbolt file per session. History is scoped to the
// running app: the directory is recreated on startup and removed on Close,
// so sessions never leave orphan databases behind.
type messageStore struct {
	dir string
	mu  sync.Mutex
	dbs map[string]*sessionDB
}

type sessionDB struct {
	mu   sync.Mutex
	db   *bbolt.DB
	path string
}

func newMessageStore() (*messageStore, error) {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	root := filepath.Join(base, "Netser", "messages")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("创建消息目录失败: %w", err)
	}
	dir, err := os.MkdirTemp(root, "run-")
	if err != nil {
		return nil, fmt.Errorf("创建消息运行目录失败: %w", err)
	}
	return &messageStore{dir: dir, dbs: make(map[string]*sessionDB)}, nil
}

func (s *messageStore) open(sessionID string) (*sessionDB, error) {
	name := sanitizeName(sessionID)

	s.mu.Lock()
	defer s.mu.Unlock()

	if db, ok := s.dbs[sessionID]; ok {
		return db, nil
	}
	path := filepath.Join(s.dir, name+".db")
	db, err := bbolt.Open(path, 0o600, &bbolt.Options{
		Timeout: time.Second,
		NoSync:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("打开消息数据库失败: %w", err)
	}
	if err := db.Update(func(tx *bbolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists([]byte(messagesBucket))
		return err
	}); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化消息数据库失败: %w", err)
	}
	entry := &sessionDB{db: db, path: path}
	s.dbs[sessionID] = entry
	return entry, nil
}

// Append stores one message under a monotonically increasing sequence key,
// so ordering never depends on millisecond timestamps colliding.
func (s *messageStore) Append(sessionID string, message Message) error {
	entry, err := s.open(sessionID)
	if err != nil {
		return err
	}
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("序列化消息失败: %w", err)
	}

	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.db.Update(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(messagesBucket))
		if bucket == nil {
			return fmt.Errorf("消息 bucket 不存在")
		}
		seq, err := bucket.NextSequence()
		if err != nil {
			return err
		}
		key := make([]byte, 8)
		binary.BigEndian.PutUint64(key, seq)
		return bucket.Put(key, data)
	})
}

// Recent returns up to limit messages in chronological order.
func (s *messageStore) Recent(sessionID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = 1000
	}
	entry, err := s.open(sessionID)
	if err != nil {
		return nil, err
	}

	entry.mu.Lock()
	defer entry.mu.Unlock()
	messages := make([]Message, 0, 64)
	err = entry.db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(messagesBucket))
		if bucket == nil {
			return nil
		}
		cursor := bucket.Cursor()
		for key, value := cursor.Last(); key != nil && len(messages) < limit; key, value = cursor.Prev() {
			var message Message
			if err := json.Unmarshal(value, &message); err != nil {
				continue
			}
			messages = append(messages, message)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}
	return messages, nil
}

// All returns every message in insertion order.
func (s *messageStore) All(sessionID string) ([]Message, error) {
	entry, err := s.open(sessionID)
	if err != nil {
		return nil, err
	}

	entry.mu.Lock()
	defer entry.mu.Unlock()
	messages := make([]Message, 0, 256)
	err = entry.db.View(func(tx *bbolt.Tx) error {
		bucket := tx.Bucket([]byte(messagesBucket))
		if bucket == nil {
			return nil
		}
		cursor := bucket.Cursor()
		for key, value := cursor.First(); key != nil; key, value = cursor.Next() {
			var message Message
			if err := json.Unmarshal(value, &message); err != nil {
				continue
			}
			messages = append(messages, message)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return messages, nil
}

func (s *messageStore) Clear(sessionID string) error {
	entry, err := s.open(sessionID)
	if err != nil {
		return err
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.db.Update(func(tx *bbolt.Tx) error {
		if err := tx.DeleteBucket([]byte(messagesBucket)); err != nil && err != bbolt.ErrBucketNotFound {
			return err
		}
		_, err := tx.CreateBucket([]byte(messagesBucket))
		return err
	})
}

func (s *messageStore) Delete(sessionID string) error {
	s.mu.Lock()
	entry := s.dbs[sessionID]
	delete(s.dbs, sessionID)
	s.mu.Unlock()

	if entry == nil {
		return nil
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	closeErr := entry.db.Close()
	removeErr := os.Remove(entry.path)
	if closeErr != nil {
		return closeErr
	}
	if removeErr != nil && !os.IsNotExist(removeErr) {
		return removeErr
	}
	return nil
}

func (s *messageStore) Close() error {
	s.mu.Lock()
	entries := make([]*sessionDB, 0, len(s.dbs))
	for _, entry := range s.dbs {
		entries = append(entries, entry)
	}
	s.dbs = make(map[string]*sessionDB)
	s.mu.Unlock()

	var firstErr error
	for _, entry := range entries {
		entry.mu.Lock()
		if err := entry.db.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		entry.mu.Unlock()
	}
	if err := os.RemoveAll(s.dir); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func sanitizeName(value string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "..", "_")
	return replacer.Replace(value)
}
