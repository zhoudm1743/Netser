package nettool

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zhoudm1743/torm"
	_ "github.com/zhoudm1743/torm/driver/sqlite"
)

const (
	messagesTable = "messages"
	messagesFile  = "messages.db"
	recentDefault = 1000
	allPageSize   = 500
)

// messageRow is the SQLite representation of Message. The column names are
// explicit because export and filtering rely on stable ordering by id.
type messageRow struct {
	ID        int64  `torm:"column:id,primary_key,auto_increment"`
	SessionID string `torm:"column:session_id"`
	Timestamp int64  `torm:"column:timestamp"`
	Direction string `torm:"column:direction"`
	IsHex     bool   `torm:"column:is_hex"`
	Peer      string `torm:"column:peer"`
	Topic     string `torm:"column:topic"`
	QoS       byte   `torm:"column:qos"`
	Retain    bool   `torm:"column:retain"`
	Data      []byte `torm:"column:data,type:blob"`
}

func (messageRow) TableName() string { return messagesTable }

func (row messageRow) message() Message {
	return Message{
		Direction: Direction(row.Direction),
		Data:      row.Data,
		IsHex:     row.IsHex,
		Peer:      row.Peer,
		Topic:     row.Topic,
		QoS:       row.QoS,
		Retain:    row.Retain,
		Timestamp: row.Timestamp,
	}
}

// messageStore keeps one SQLite database for all sessions of this run. The
// directory is removed on Close, so message history never outlives the
// process. Writes are serialized because SQLite allows one writer at a time.
type messageStore struct {
	dir      string
	connName string

	mu     sync.RWMutex
	closed bool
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

	store := &messageStore{
		dir:      dir,
		connName: fmt.Sprintf("netser-messages-%d", time.Now().UnixNano()),
	}
	if err := store.open(); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	return store, nil
}

func (s *messageStore) open() error {
	torm.SetLogger(torm.NewSilentLogger())
	if err := torm.AddConnection(s.connName, &torm.Config{
		Driver:       "sqlite",
		Database:     filepath.Join(s.dir, messagesFile),
		MaxOpenConns: 1,
		MaxIdleConns: 1,
		// Every (re)connection gets synchronous=OFF; the journal mode is
		// stored in the database file and set below.
		Options: map[string]string{"_pragma": "synchronous(OFF)"},
	}); err != nil {
		return fmt.Errorf("配置 SQLite 连接失败: %w", err)
	}

	conn, err := torm.DB(s.connName)
	if err != nil {
		return fmt.Errorf("打开 SQLite 数据库失败: %w", err)
	}

	// History is disposable and lives only for this run, so durability is
	// traded for write throughput.
	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA synchronous = OFF",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := conn.Exec(pragma); err != nil {
			_ = conn.Close()
			return fmt.Errorf("初始化 SQLite（%s）失败: %w", pragma, err)
		}
	}

	if err := torm.AutoMigrateOn(s.connName, &messageRow{}); err != nil {
		_ = conn.Close()
		return fmt.Errorf("迁移消息表失败: %w", err)
	}
	if _, err := conn.Exec("CREATE INDEX IF NOT EXISTS idx_messages_session ON messages (session_id, id)"); err != nil {
		_ = conn.Close()
		return fmt.Errorf("创建消息索引失败: %w", err)
	}
	return nil
}

func (s *messageStore) Append(sessionID string, message Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("消息存储已关闭")
	}

	_, err := torm.Table(messagesTable, s.connName).Insert(map[string]interface{}{
		"session_id": sessionID,
		"timestamp":  message.Timestamp,
		"direction":  string(message.Direction),
		"is_hex":     message.IsHex,
		"peer":       message.Peer,
		"topic":      message.Topic,
		"qos":        message.QoS,
		"retain":     message.Retain,
		"data":       message.Data,
	})
	if err != nil {
		return fmt.Errorf("写入消息失败: %w", err)
	}
	return nil
}

func (s *messageStore) Recent(sessionID string, limit int) ([]Message, error) {
	if limit <= 0 {
		limit = recentDefault
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return nil, errors.New("消息存储已关闭")
	}

	var rows []messageRow
	err := torm.Table(messagesTable, s.connName).
		Select("id", "session_id", "timestamp", "direction", "is_hex", "peer", "topic", "qos", "retain", "data").
		Where("session_id", "=", sessionID).
		OrderBy("id", "desc").
		Limit(limit).
		GetInto(&rows)
	if err != nil {
		return nil, fmt.Errorf("读取最近消息失败: %w", err)
	}

	messages := make([]Message, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		messages = append(messages, rows[i].message())
	}
	return messages, nil
}

// All reads the whole session in pages.
func (s *messageStore) All(sessionID string) ([]Message, error) {
	messages := make([]Message, 0, 256)
	err := s.each(sessionID, MessageFilter{}, 0, func(message Message) error {
		messages = append(messages, message)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return messages, nil
}

// Count reports how many stored messages match filter, across the whole
// history rather than the UI mirror.
func (s *messageStore) Count(sessionID string, filter MessageFilter) (int, error) {
	if filter.Topic == "" {
		s.mu.RLock()
		defer s.mu.RUnlock()
		if s.closed {
			return 0, errors.New("消息存储已关闭")
		}
		count, err := s.filteredQuery(sessionID, filter).Count()
		if err != nil {
			return 0, fmt.Errorf("统计消息失败: %w", err)
		}
		return int(count), nil
	}

	total := 0
	err := s.each(sessionID, filter, 0, func(Message) error {
		total++
		return nil
	})
	return total, err
}

// Search returns up to limit matching messages in chronological order plus
// the total number of matches. A non-positive limit means no cap.
func (s *messageStore) Search(sessionID string, filter MessageFilter, limit int) ([]Message, int, error) {
	capacity := 256
	if limit > 0 && limit < capacity {
		capacity = limit
	}
	messages := make([]Message, 0, capacity)

	if filter.Topic == "" {
		total, err := s.Count(sessionID, filter)
		if err != nil {
			return nil, 0, err
		}
		err = s.each(sessionID, filter, limit, func(message Message) error {
			messages = append(messages, message)
			return nil
		})
		if err != nil {
			return nil, 0, err
		}
		return messages, total, nil
	}

	// Topic wildcards cannot be expressed with SQL LIKE, so scan the rows
	// already narrowed by text/direction and apply the filter in Go.
	total := 0
	err := s.each(sessionID, filter, 0, func(message Message) error {
		total++
		if limit <= 0 || len(messages) < limit {
			messages = append(messages, message)
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return messages, total, nil
}

// Each streams every matching message to fn without materialising the whole
// result set. Pages are read under the lock, then delivered outside it so a
// long export does not block live recording between pages.
func (s *messageStore) Each(sessionID string, filter MessageFilter, fn func(Message) error) error {
	return s.each(sessionID, filter, 0, fn)
}

func (s *messageStore) each(sessionID string, filter MessageFilter, limit int, fn func(Message) error) error {
	lastID := int64(0)
	emitted := 0

	for {
		s.mu.RLock()
		if s.closed {
			s.mu.RUnlock()
			return errors.New("消息存储已关闭")
		}
		var rows []messageRow
		err := s.filteredQuery(sessionID, filter).
			Select("id", "session_id", "timestamp", "direction", "is_hex", "peer", "topic", "qos", "retain", "data").
			Where("id", ">", lastID).
			OrderBy("id", "asc").
			Limit(allPageSize).
			GetInto(&rows)
		s.mu.RUnlock()
		if err != nil {
			return fmt.Errorf("读取消息失败: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			if filter.Topic != "" && !TopicMatches(filter.Topic, row.Topic) {
				continue
			}
			if err := fn(row.message()); err != nil {
				return err
			}
			emitted++
			if limit > 0 && emitted >= limit {
				return nil
			}
		}
		lastID = rows[len(rows)-1].ID
		if len(rows) < allPageSize {
			break
		}
	}
	return nil
}

func (s *messageStore) filteredQuery(sessionID string, filter MessageFilter) *torm.QueryBuilder {
	query := torm.Table(messagesTable, s.connName).Where("session_id", "=", sessionID)
	if filter.Direction != "" {
		query = query.Where("direction", "=", string(filter.Direction))
	}
	if text := strings.TrimSpace(filter.Text); text != "" {
		pattern := "%" + escapeLike(text) + "%"
		query = query.Where(
			`(CAST(data AS TEXT) LIKE ? ESCAPE '\' OR hex(data) LIKE ? ESCAPE '\' OR peer LIKE ? ESCAPE '\' OR topic LIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern,
		)
	}
	return query
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLike(value string) string {
	return likeEscaper.Replace(value)
}

func (s *messageStore) Clear(sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return errors.New("消息存储已关闭")
	}

	if _, err := torm.Table(messagesTable, s.connName).
		Where("session_id", "=", sessionID).
		Delete(); err != nil {
		return fmt.Errorf("清空消息失败: %w", err)
	}
	return nil
}

// Delete drops a removed session's history. All sessions share one database,
// so this is a row delete rather than a file delete.
func (s *messageStore) Delete(sessionID string) error {
	return s.Clear(sessionID)
}

func (s *messageStore) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	// CloseAllConnections also clears torm's manager cache, so a connection
	// recreated by a health check can never keep the database file open.
	var firstErr error
	if err := torm.CloseAllConnections(); err != nil {
		firstErr = err
	}
	if err := os.RemoveAll(s.dir); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}
