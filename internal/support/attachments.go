package support

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"sevenlink.im/pkg/guid"
)

const MaxAttachmentBytes = 10 * 1024 * 1024

var ErrAttachmentsUnavailable = errors.New("attachment storage unavailable")

type AttachmentStore interface {
	Put(context.Context, string, []byte) error
	Open(context.Context, string, int) (io.ReadCloser, error)
	Delete(context.Context, string) error
}

type Attachment struct {
	Name      string `json:"name"`
	Kind      string `json:"kind" enum:"file,voice"`
	MediaType string `json:"media_type"`
	Size      int    `json:"size"`
}

type stagedAttachment struct {
	Attachment
	objectID guid.ID
	digest   [32]byte
}

func (s *Service) ConfigureAttachments(store AttachmentStore) { s.attachments = store }

func attachmentDetails(name, kind string, data []byte) (Attachment, error) {
	if len(data) == 0 || len(data) > MaxAttachmentBytes || !utf8.ValidString(name) ||
		!validText(name, 180) || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\") || strings.ContainsFunc(name, unicode.IsControl) {
		return Attachment{}, ErrInvalid
	}
	meta := Attachment{Name: name, Kind: kind, Size: len(data), MediaType: "application/octet-stream"}
	switch kind {
	case "file":
	case "voice":
		switch http.DetectContentType(data) {
		case "video/webm":
			meta.MediaType = "audio/webm"
		case "application/ogg":
			meta.MediaType = "audio/ogg"
		case "video/mp4":
			meta.MediaType = "audio/mp4"
		case "audio/mpeg":
			meta.MediaType = "audio/mpeg"
		case "audio/wave":
			meta.MediaType = "audio/wav"
		default:
			switch {
			case adtsFrame(data):
				meta.MediaType = "audio/aac"
			case mpegAudioFrame(data):
				meta.MediaType = "audio/mpeg"
			default:
				return Attachment{}, ErrInvalid
			}
		}
	default:
		return Attachment{}, ErrInvalid
	}
	return meta, nil
}

// adtsFrame reports whether data starts with an AAC ADTS header: a 12-bit
// sync word, layer 00, and a defined sampling frequency index.
func adtsFrame(data []byte) bool {
	return len(data) >= 7 && data[0] == 0xff && data[1]&0xf6 == 0xf0 && (data[2]>>2)&0x0f < 13
}

// mpegAudioFrame reports whether data starts with an MPEG audio frame header
// without an ID3 tag, as written by recorders that omit metadata.
func mpegAudioFrame(data []byte) bool {
	if len(data) < 4 || data[0] != 0xff || data[1]&0xe0 != 0xe0 {
		return false
	}
	version, layer := (data[1]>>3)&0x03, (data[1]>>1)&0x03
	bitrate, sampleRate := data[2]>>4, (data[2]>>2)&0x03
	return version != 0x01 && layer != 0x00 && bitrate != 0x0f && sampleRate != 0x03
}

func (s *Service) uploadAttachment(ctx context.Context, caller actor, id guid.ID, key string, meta Attachment, data []byte) (Message, error) {
	if s.attachments == nil {
		return Message{}, ErrAttachmentsUnavailable
	}
	if !keyPattern.MatchString(key) {
		return Message{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	attachment := stagedAttachment{Attachment: meta, digest: sha256.Sum256(data)}
	// Resolve retries and permission failures before writing an object.
	message, err := s.checkAttachmentRequest(ctx, caller, id, key, &attachment)
	if !errors.Is(err, sql.ErrNoRows) {
		return message, err
	}
	attachment.objectID, err = s.nextBusinessID()
	if err != nil {
		return Message{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO conversation_attachments
        (object_id, tenant_id, conversation_id, file_name, kind, media_type, size_bytes, digest)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, attachment.objectID, caller.tenantID, id,
		meta.Name, meta.Kind, meta.MediaType, meta.Size, attachment.digest[:])
	if err != nil {
		return Message{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer tx.Rollback()
	var objectID guid.ID
	err = tx.QueryRowContext(ctx, `SELECT object_id FROM conversation_attachments
        WHERE object_id = ? AND message_seq IS NULL FOR UPDATE`, attachment.objectID).Scan(&objectID)
	if err != nil {
		return Message{}, err
	}

	// Hold only the staging row during I/O. Unrelated chat operations can proceed.
	if err := s.attachments.Put(ctx, objectID.String(), data); err != nil {
		return Message{}, errors.Join(ErrAttachmentsUnavailable, err)
	}
	message, err = s.appendMessage(ctx, tx, caller, id, key, "", &attachment)
	if err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		// On an ambiguous commit the cleanup query can see whether this row was linked.
		return Message{}, err
	}
	s.counted(caller.tenantID, message)
	return message, nil
}

func (s *Service) checkAttachmentRequest(ctx context.Context, caller actor, id guid.ID, key string, attachment *stagedAttachment) (Message, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer tx.Rollback()
	conversation, err := lockConversation(ctx, tx, caller, id)
	if err != nil {
		return Message{}, err
	}
	if !conversation.readableBy(caller) {
		return Message{}, ErrNotFound
	}
	message, err := findMessageRequest(ctx, tx, caller, id, key, "", attachment)
	if errors.Is(err, sql.ErrNoRows) && conversation.ClosedAt != nil {
		return Message{}, ErrConflict
	}
	return message, err
}

func (s *Service) attachment(ctx context.Context, caller actor, id guid.ID, sequence int64) (Attachment, io.ReadCloser, error) {
	if s.attachments == nil {
		return Attachment{}, nil, ErrAttachmentsUnavailable
	}
	var meta Attachment
	var objectID guid.ID
	var legacyKey sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT a.object_id, a.legacy_object_key, a.file_name, a.kind, a.media_type, a.size_bytes
        FROM conversation_attachments a
        JOIN conversations c ON c.tenant_id = a.tenant_id AND c.id = a.conversation_id
        WHERE a.tenant_id = ? AND a.conversation_id = ? AND a.message_seq = ?
        AND ((? = 'guest' AND c.requester_id = ?) OR (? = 'agent' AND c.agent_id = ?))`,
		caller.tenantID, id, sequence, caller.role, caller.id, caller.role, caller.id).
		Scan(&objectID, &legacyKey, &meta.Name, &meta.Kind, &meta.MediaType, &meta.Size)
	if errors.Is(err, sql.ErrNoRows) {
		objectID, legacyKey, meta, err = s.archivedAttachment(ctx, caller, id, sequence)
	}
	if err != nil {
		return Attachment{}, nil, lookupError(err)
	}
	body, err := s.attachments.Open(ctx, attachmentObjectKey(objectID, legacyKey), meta.Size)
	if err != nil {
		return Attachment{}, nil, errors.Join(ErrAttachmentsUnavailable, err)
	}
	return meta, body, nil
}

func (s *Service) CleanAttachments(ctx context.Context, logger *slog.Logger) {
	timer := time.NewTicker(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			for range 30 {
				workCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				found, err := s.cleanAttachment(workCtx)
				cancel()
				if err != nil && ctx.Err() == nil {
					logger.Warn("clean uncommitted attachment", "error", err)
				}
				if !found || err != nil {
					break
				}
			}
		}
	}
}

func (s *Service) cleanAttachment(ctx context.Context) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var id guid.ID
	var legacyKey sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT object_id, legacy_object_key FROM conversation_attachments
        WHERE message_seq IS NULL AND created_at < CURRENT_TIMESTAMP(6) - INTERVAL 1 HOUR
        ORDER BY created_at, object_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &legacyKey)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := s.attachments.Delete(ctx, attachmentObjectKey(id, legacyKey)); err != nil {
		return true, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM conversation_attachments WHERE object_id = ?", id); err != nil {
		return true, err
	}
	return true, tx.Commit()
}

// archivedAttachment finds an attachment of an archived conversation, with the
// same access rule as the live lookup.
func (s *Service) archivedAttachment(ctx context.Context, caller actor, id guid.ID, sequence int64) (guid.ID, sql.NullString, Attachment, error) {
	var allowed bool
	err := s.db.QueryRowContext(ctx, `SELECT (? = 'guest' AND requester_id = ?) OR (? = 'agent' AND agent_id <=> ?)
		FROM conversations WHERE tenant_id = ? AND id = ? AND closed_at IS NOT NULL`,
		caller.role, caller.id, caller.role, caller.id, caller.tenantID, id).Scan(&allowed)
	if err != nil {
		return 0, sql.NullString{}, Attachment{}, err
	}
	if !allowed {
		return 0, sql.NullString{}, Attachment{}, sql.ErrNoRows
	}
	object, err := s.archived(ctx, caller.tenantID, id)
	if err != nil {
		return 0, sql.NullString{}, Attachment{}, err
	}
	if object != nil {
		for _, item := range object.Attachments {
			if item.MessageSeq == sequence {
				return item.ObjectID, sql.NullString{String: item.LegacyKey, Valid: item.LegacyKey != ""},
					Attachment{Name: item.FileName, Kind: item.Kind, MediaType: item.MediaType, Size: item.Size}, nil
			}
		}
	}
	return 0, sql.NullString{}, Attachment{}, sql.ErrNoRows
}

// attachmentObjectKey resolves the original storage name for migrated objects.
func attachmentObjectKey(id guid.ID, legacyKey sql.NullString) string {
	if legacyKey.Valid {
		return legacyKey.String
	}
	return id.String()
}
