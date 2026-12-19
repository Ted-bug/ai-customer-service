package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
)

// KnowledgeRepo 基于 SQLite 的知识库仓储。
type KnowledgeRepo struct {
	db *sql.DB
}

var _ port.KnowledgeRepository = (*KnowledgeRepo)(nil)

// NewKnowledgeRepo 创建知识库仓储。
func NewKnowledgeRepo(store *Store) *KnowledgeRepo { return &KnowledgeRepo{db: store.db} }

// ListBases 查询当前租户的全部知识库。
func (r *KnowledgeRepo) ListBases(ctx context.Context) ([]domain.KnowledgeBase, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, kind, description, endpoint, api_key, created_at
		FROM knowledge_bases WHERE tenant_id = ? ORDER BY created_at ASC`, tenantID(ctx))
	if err != nil {
		return nil, fmt.Errorf("查询知识库失败: %w", err)
	}
	defer rows.Close()
	var out []domain.KnowledgeBase
	for rows.Next() {
		var (
			kb        domain.KnowledgeBase
			createdAt int64
		)
		if err := rows.Scan(&kb.ID, &kb.Name, &kb.Kind, &kb.Description, &kb.Endpoint, &kb.APIKey, &createdAt); err != nil {
			return nil, err
		}
		kb.CreatedAt = fromMillis(createdAt)
		out = append(out, kb)
	}
	return out, rows.Err()
}

// GetBase 查询单个知识库。
func (r *KnowledgeRepo) GetBase(ctx context.Context, id string) (*domain.KnowledgeBase, error) {
	var (
		kb        domain.KnowledgeBase
		createdAt int64
	)
	err := r.db.QueryRowContext(ctx, `SELECT id, name, kind, description, endpoint, api_key, created_at
		FROM knowledge_bases WHERE id = ? AND tenant_id = ?`, id, tenantID(ctx)).
		Scan(&kb.ID, &kb.Name, &kb.Kind, &kb.Description, &kb.Endpoint, &kb.APIKey, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	kb.CreatedAt = fromMillis(createdAt)
	return &kb, nil
}

// CreateBase 新增知识库。
func (r *KnowledgeRepo) CreateBase(ctx context.Context, kb *domain.KnowledgeBase) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO knowledge_bases(tenant_id, id, name, kind, description, endpoint, api_key, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		tenantID(ctx), kb.ID, kb.Name, kb.Kind, kb.Description, kb.Endpoint, kb.APIKey, kb.CreatedAt.UnixMilli())
	if err != nil {
		err = fmt.Errorf("创建知识库失败: %w", err)
		logWrite(ctx, "knowledge_base", err)
		return err
	}
	logWrite(ctx, "knowledge_base", nil)
	return nil
}

// DeleteBase 删除知识库及其文档、切片。
func (r *KnowledgeRepo) DeleteBase(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tid := tenantID(ctx)
	for _, q := range []string{
		`DELETE FROM knowledge_chunks WHERE kb_id = ? AND tenant_id = ?`,
		`DELETE FROM knowledge_documents WHERE kb_id = ? AND tenant_id = ?`,
		`DELETE FROM knowledge_bases WHERE id = ? AND tenant_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id, tid); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		logWrite(ctx, "knowledge_base", err)
		return err
	}
	logWrite(ctx, "knowledge_base", nil)
	return nil
}

// ListDocuments 查询当前租户的知识库文档。
func (r *KnowledgeRepo) ListDocuments(ctx context.Context, kbID string) ([]domain.KnowledgeDocument, error) {
	query := `SELECT id, kb_id, title, source, content, chunk_num, created_at FROM knowledge_documents WHERE tenant_id = ?`
	args := []any{tenantID(ctx)}
	if kbID != "" {
		query += ` AND kb_id = ?`
		args = append(args, kbID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询文档失败: %w", err)
	}
	defer rows.Close()
	var out []domain.KnowledgeDocument
	for rows.Next() {
		var (
			doc       domain.KnowledgeDocument
			createdAt int64
		)
		if err := rows.Scan(&doc.ID, &doc.KBID, &doc.Title, &doc.Source, &doc.Content, &doc.ChunkNum, &createdAt); err != nil {
			return nil, err
		}
		doc.CreatedAt = fromMillis(createdAt)
		out = append(out, doc)
	}
	return out, rows.Err()
}

// CreateDocument 写入文档与切片（同一事务）。
func (r *KnowledgeRepo) CreateDocument(ctx context.Context, doc *domain.KnowledgeDocument, chunks []domain.KnowledgeChunk) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tid := tenantID(ctx)
	if _, err := tx.ExecContext(ctx, `INSERT INTO knowledge_documents(tenant_id, id, kb_id, title, source, content, chunk_num, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		tid, doc.ID, doc.KBID, doc.Title, doc.Source, doc.Content, doc.ChunkNum, doc.CreatedAt.UnixMilli()); err != nil {
		return fmt.Errorf("写入文档失败: %w", err)
	}
	for _, chunk := range chunks {
		emb, _ := json.Marshal(chunk.Embedding)
		if _, err := tx.ExecContext(ctx, `INSERT INTO knowledge_chunks(tenant_id, id, kb_id, doc_id, title, seq, content, embedding, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			tid, chunk.ID, chunk.KBID, chunk.DocID, chunk.Title, chunk.Seq, chunk.Content,
			string(emb), chunk.CreatedAt.UnixMilli()); err != nil {
			return fmt.Errorf("写入知识切片失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		logWrite(ctx, "knowledge_document", err)
		return err
	}
	logWrite(ctx, "knowledge_document", nil)
	return nil
}

// DeleteDocument 删除文档与切片。
func (r *KnowledgeRepo) DeleteDocument(ctx context.Context, id string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tid := tenantID(ctx)
	if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_chunks WHERE doc_id = ? AND tenant_id = ?`, id, tid); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_documents WHERE id = ? AND tenant_id = ?`, id, tid); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		logWrite(ctx, "knowledge_document", err)
		return err
	}
	logWrite(ctx, "knowledge_document", nil)
	return nil
}

// ListChunks 查询当前租户的切片，kbIDs 为空表示全部。
func (r *KnowledgeRepo) ListChunks(ctx context.Context, kbIDs []string) ([]domain.KnowledgeChunk, error) {
	query := `SELECT id, kb_id, doc_id, title, seq, content, embedding, created_at FROM knowledge_chunks WHERE tenant_id = ?`
	args := []any{tenantID(ctx)}
	if len(kbIDs) > 0 {
		placeholders := make([]string, 0, len(kbIDs))
		for _, id := range kbIDs {
			placeholders = append(placeholders, "?")
			args = append(args, id)
		}
		query += ` AND kb_id IN (` + strings.Join(placeholders, ",") + `)`
	}
	query += ` ORDER BY kb_id, doc_id, seq ASC`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("查询知识切片失败: %w", err)
	}
	defer rows.Close()
	var out []domain.KnowledgeChunk
	for rows.Next() {
		var (
			chunk     domain.KnowledgeChunk
			emb       string
			createdAt int64
		)
		if err := rows.Scan(&chunk.ID, &chunk.KBID, &chunk.DocID, &chunk.Title, &chunk.Seq,
			&chunk.Content, &emb, &createdAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(emb), &chunk.Embedding)
		chunk.CreatedAt = fromMillis(createdAt)
		out = append(out, chunk)
	}
	return out, rows.Err()
}
