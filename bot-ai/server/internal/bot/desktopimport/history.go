package desktopimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// desktopHistoryImportID 标识独立于 Bot 目录的历史接续，旧目录标记不能代替它。
const desktopHistoryImportID = "desktop-bot-history-v1"

// desktopThread 是源库的会话归属、版本和仅可用于回填的时间信息。
type desktopThread struct {
	// id 是 Desktop 稳定的会话地址。
	id string
	// owner 是源 Bot 或群聊 UUID。
	owner string
	// kind 用于确认与目标 Bot 的归属类型一致。
	kind bot.Kind
	// ordinal 是从零开始的会话序号。
	ordinal int64
	// version 是对应的旧版配置修订。
	version int64
	// created 是缺少消息时刻时可确认的 Bot 创建时刻，Unix 毫秒。
	created int64
	// active 是源库保存的当前会话序号，缺失时采用最后一个会话。
	active bool
}

// ImportDesktopHistory 在 HTTP 就绪前接续已有 Bot 的消息，并返回导入的会话数。
// reuseBotBackup 表示本次启动刚成功导入 Bot，可复用同一时点的快照。平常优先读取
// 当前 Desktop 库，原库已移走时使用已有备份。任何失败回滚本次会话、消息和标记。
//
//	importer := desktopimport.New(db)
//	count, err := importer.ImportDesktop(ctx, dataDir)
//	if err == nil {
//	    _, err = importer.ImportDesktopHistory(ctx, dataDir, count > 0)
//	}
func (importer *Importer) ImportDesktopHistory(ctx context.Context, root string, reuseBotBackup bool) (int, error) {
	var freshDir string
	var count int
	err := storage.Write(ctx, importer.db, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM data_imports WHERE id=?)", desktopHistoryImportID).Scan(&exists); err != nil || exists {
			return err
		}
		var prior string
		err := tx.QueryRowContext(ctx, "SELECT backup FROM data_imports WHERE id=?", desktopBotImportID).Scan(&prior)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var backup *sqlite.DesktopBackup
		if !reuseBotBackup {
			backup, err = sqlite.BackupDesktop(ctx, root)
			if err != nil {
				return err
			}
			if backup != nil {
				freshDir = filepath.Dir(backup.Path)
			}
		}
		if backup == nil {
			backup, err = sqlite.OpenSavedDesktopBackup(ctx, root, prior)
			if err != nil {
				return err
			}
		}
		count, err = copyDesktopHistory(ctx, tx, backup)
		if err := errors.Join(err, backup.DB.Close()); err != nil || count == 0 {
			return err
		}
		relative, err := filepath.Rel(root, backup.Path)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		_, err = tx.ExecContext(ctx, `INSERT INTO data_imports(id,create_time,update_time,source_version,imported_count,backup)
			VALUES(?,?,?,?,?,?)`, desktopHistoryImportID, now, now, backup.Version, count, filepath.ToSlash(relative))
		return err
	})
	if freshDir != "" && (err != nil || count == 0) {
		err = errors.Join(err, os.RemoveAll(freshDir))
	}
	if err != nil {
		return 0, fmt.Errorf("接续 Desktop 对话历史失败。如 Desktop 正在运行，请正常退出后重启 Go Server: %w", err)
	}
	return count, nil
}

// desktopThreads 读出有界会话描述，释放源连接后才逐个流式读取消息。
func desktopThreads(ctx context.Context, db *sql.DB) ([]desktopThread, error) {
	limit := desktopOwnerLimit * bot.MaxConversations
	rows, err := db.QueryContext(ctx, `SELECT c.id,c.owner_id,json_extract(o.entry_json,'$.kind'),
		c.ordinal,c.configuration_version,json_extract(o.entry_json,'$.createdAt'),
		c.ordinal=coalesce(CAST(m.value AS INTEGER),max(c.ordinal) OVER (PARTITION BY c.owner_id))
		FROM conversations c JOIN owners o ON o.workspace=c.workspace AND o.id=c.owner_id
		LEFT JOIN metadata m ON m.key='bot-active-conversation:'||o.id
		WHERE c.workspace='bot' ORDER BY c.owner_id,c.ordinal LIMIT ?`, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var threads []desktopThread
	for rows.Next() {
		var thread desktopThread
		if err := rows.Scan(&thread.id, &thread.owner, &thread.kind, &thread.ordinal, &thread.version, &thread.created, &thread.active); err != nil {
			return nil, err
		}
		if len(threads) == limit || !conversation.ValidID(thread.owner) || !bot.ValidKind(thread.kind) || thread.ordinal < 0 ||
			thread.ordinal >= bot.MaxConversations || thread.id != thread.owner+":"+strconv.FormatInt(thread.ordinal, 10) ||
			thread.version < 1 || thread.version > desktopMaxRevision || thread.created < 1 || thread.created > maxExactJSONInteger {
			return nil, errors.New("Desktop 会话身份、版本或归属无效")
		}
		threads = append(threads, thread)
	}
	return threads, rows.Err()
}

// copyDesktopHistory 仅迁入目标库确实拥有的 Bot 会话，保留软删除归属但不恢复其可见性。
func copyDesktopHistory(ctx context.Context, tx *sql.Tx, backup *sqlite.DesktopBackup) (int, error) {
	threads, err := desktopThreads(ctx, backup.DB)
	if err != nil {
		return 0, err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO bot_messages
		(id,conversation_id,sequence,role,speaker,speaker_avatar,body,sent_at,create_time,update_time) VALUES(?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	var copied int
	for _, thread := range threads {
		var kind bot.Kind
		err := tx.QueryRowContext(ctx, "SELECT kind FROM bots WHERE id=?", thread.owner).Scan(&kind)
		if errors.Is(err, sql.ErrNoRows) {
			continue // Desktop 在上次 Bot 接续后新建的身份仍留在源库和备份中。
		}
		if err != nil {
			return 0, err
		}
		if kind != thread.kind {
			return 0, errors.New("同一 Desktop Bot 身份的会话类型与目标不符")
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bot_conversations
			(id,bot_id,ordinal,configuration_version,active,create_time,update_time) VALUES(?,?,?,?,?,?,?)`,
			thread.id, thread.owner, thread.ordinal, thread.version, thread.active, thread.created, thread.created); err != nil {
			return 0, err
		}
		count, first, last, err := copyDesktopMessages(ctx, backup, stmt, thread)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE bot_conversations SET message_count=?,create_time=?,update_time=? WHERE id=?`,
			count, first, last, thread.id); err != nil {
			return 0, err
		}
		copied++
	}
	return copied, nil
}

// desktopTranscript 将新旧群消息折叠成同一份只读历史。旧库 v1 没有群消息表；
// 后续版本以群原文替换成员运行副本。缺少投影的旧群原文插在成员回复之前。
const desktopTranscript = `
	, indexed AS (
		SELECT m.id,m.sequence,m.role,m.content,
			r.rowid AS run_order,json_extract(r.data_json,'$.group.roundId') AS round_id,
			CASE WHEN m.role='assistant' THEN CASE WHEN host.id IS NOT NULL THEN '群聊助手'
				ELSE coalesce(json_extract(r.data_json,'$.configuration.name'),'') END ELSE '' END AS speaker,
			CASE WHEN m.role='assistant' THEN coalesce(json_extract(r.data_json,'$.configuration.avatar'),'') ELSE '' END AS speaker_avatar,
			CASE WHEN host.id IS NOT NULL THEN json_extract(host.data_json,'$.message.hostReply.createdAt')
				WHEN original.id IS NOT NULL THEN original.created_at
				WHEN m.role='assistant' THEN coalesce(json_extract(r.data_json,'$.finishedAt'),r.started_at)
				ELSE r.started_at END AS sent_at
		FROM messages m LEFT JOIN runs r ON r.workspace=m.workspace AND r.id=m.run_id AND r.conversation_id=m.conversation_id
		LEFT JOIN group_rounds original ON original.id=m.id AND m.role='user' AND m.run_id IS NULL
		LEFT JOIN group_rounds host ON host.id||':host'=m.id AND m.role='assistant' AND m.run_id IS NULL
		WHERE m.workspace='bot' AND m.conversation_id=?1 AND m.content<>''
	), round_order AS (
		SELECT round_id,min(sequence) AS position,min(run_order) AS first_run
		FROM indexed WHERE round_id IS NOT NULL GROUP BY round_id
	), projected AS (
		SELECT i.id,i.role,i.content,i.speaker,i.speaker_avatar,i.sent_at,i.sequence AS position,1 AS part
		FROM indexed i LEFT JOIN round_order rr ON rr.round_id=i.round_id
		WHERE i.role<>'user' OR i.round_id IS NULL OR (i.run_order=rr.first_run AND
			NOT EXISTS(SELECT 1 FROM group_rounds gm WHERE gm.id=i.round_id))
		UNION ALL
		SELECT gm.id,'user',json_extract(gm.data_json,'$.message.text'),'','',gm.created_at,
			coalesce(rr.position,(SELECT coalesce(max(sequence),-1)+1 FROM indexed)),0
		FROM group_rounds gm LEFT JOIN round_order rr ON rr.round_id=gm.id
		WHERE NOT EXISTS(SELECT 1 FROM indexed i WHERE i.id=gm.id)
		UNION ALL
		SELECT gm.id||':host','assistant',json_extract(gm.data_json,'$.message.hostReply.text'),'群聊助手','',
			json_extract(gm.data_json,'$.message.hostReply.createdAt'),
			coalesce((SELECT sequence+1 FROM indexed i WHERE i.id=gm.id),
				(SELECT coalesce(max(sequence),-1)+1 FROM indexed)),0
		FROM group_rounds gm WHERE json_type(gm.data_json,'$.message.hostReply.text')='text'
			AND NOT EXISTS(SELECT 1 FROM indexed i WHERE i.id=gm.id||':host')
	)
	SELECT id,role,content,speaker,speaker_avatar,sent_at FROM projected ORDER BY position,part,sent_at,id`

// copyDesktopMessages 按原顺序逐行持久化文本，返回实际数量及可确认的时间范围。
func copyDesktopMessages(ctx context.Context, backup *sqlite.DesktopBackup, stmt *sql.Stmt, thread desktopThread) (int64, int64, int64, error) {
	groupRows := "WITH group_rounds(id,created_at,data_json) AS (SELECT NULL,NULL,NULL WHERE 0)"
	if thread.kind == bot.KindGroup && backup.Version >= 2 {
		groupRows = `WITH group_rounds AS (SELECT id,created_at,data_json FROM group_messages
			WHERE workspace='bot' AND conversation_id=?1 AND owner_id=?2)`
	}
	args := []any{thread.id}
	if thread.kind == bot.KindGroup && backup.Version >= 2 {
		args = append(args, thread.owner)
	}
	rows, err := backup.DB.QueryContext(ctx, groupRows+desktopTranscript, args...)
	if err != nil {
		return 0, 0, 0, err
	}
	defer rows.Close()
	var count, first, last int64
	for rows.Next() {
		var id, body, speaker string
		var role bot.MessageRole
		var avatar bot.Avatar
		var stamp sql.NullInt64
		if err := rows.Scan(&id, &role, &body, &speaker, &avatar, &stamp); err != nil {
			return 0, 0, 0, err
		}
		if id == "" || body == "" || !bot.ValidMessageRole(role) || (stamp.Valid && (stamp.Int64 < 1 || stamp.Int64 > maxExactJSONInteger)) {
			return 0, 0, 0, errors.New("Desktop 消息的身份、角色、正文或时间无效")
		}
		if !bot.ValidAvatar(avatar) {
			avatar = "" // 旧回复的失效头像不阻止恢复正文。
		}
		created := thread.created
		if stamp.Valid {
			created = stamp.Int64
			if first == 0 || created < first {
				first = created
			}
			last = max(last, created)
		}
		count++
		if _, err := stmt.ExecContext(ctx, thread.id+"/"+id, thread.id, count, role, speaker, avatar, body, stamp, created, created); err != nil {
			return 0, 0, 0, err
		}
	}
	if first == 0 {
		first, last = thread.created, thread.created
	}
	return count, first, last, rows.Err()
}
