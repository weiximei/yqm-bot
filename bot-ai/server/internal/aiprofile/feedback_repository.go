package aiprofile

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	fm "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile/feedbackmodel"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// FeedbackUpdate 为单连接乐观锁命令，版本指针区分未传与首次保存。
type FeedbackUpdate struct {
	// RequestID 固定同一次提交的 UUID。
	RequestID string `json:"requestId"`
	// Provider 与 ConnectionID 互斥。
	Provider ai.Provider `json:"provider,omitempty"`
	// ConnectionID 仅命名连接使用。
	ConnectionID string `json:"connectionId,omitempty"`
	// ConnectionRevision 预期连接修订。
	ConnectionRevision *int64 `json:"expectedConnectionRevision"`
	// Revision 预期轻量配置版本。
	Revision *int64 `json:"expectedRevision"`
	// Mode 只接受已登记策略。
	Mode fm.Mode `json:"mode"`
	// ModelID 仅手动时可传。
	ModelID *string `json:"modelId,omitempty"`
}

// ValidFeedbackTarget 校验请求只能带一种身份。
func ValidFeedbackTarget(s Selection) bool {
	return s.ID == "" && ai.ValidProvider(s.Provider) || s.Provider == "" && ValidConnectionID(s.ID)
}

// readSetting 没有历史记录时沿用默认值，拒绝未知持久化配置。
func readSetting(ctx context.Context, q storage.RowQuerier, v *FeedbackView) error {
	err := q.QueryRowContext(ctx, "SELECT mode,model_id,revision FROM feedback_model_settings WHERE id=?", v.Selection.Key()).Scan(&v.Mode, &v.ModelID, &v.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil && !v.Mode.Valid(v.ModelID) {
		return conversation.ErrInput
	}
	return err
}

// readRetry 读取暂停到期点，未发生调用视为未暂停。
func readRetry(ctx context.Context, q storage.RowQuerier, id string) (int64, error) {
	var retry int64
	err := q.QueryRowContext(ctx, "SELECT retry_at FROM feedback_model_health WHERE id=?", id).Scan(&retry)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return retry, err
}

// Save 先验证幂等指纹，再核对两项版本及手动型号，不触碰主连接模型。
func (f *Feedback) Save(ctx context.Context, in FeedbackUpdate) (FeedbackView, error) {
	var out FeedbackView
	target := Selection{Provider: in.Provider, ID: in.ConnectionID}
	var id string
	if in.ModelID != nil {
		id = *in.ModelID
	}
	if !ValidFeedbackTarget(target) || !conversation.ValidID(in.RequestID) || in.ConnectionRevision == nil || in.Revision == nil || *in.Revision < 0 || *in.ConnectionRevision < 0 || !in.Mode.Valid(id) || (in.ModelID != nil) != (in.Mode == fm.Manual) {
		return out, conversation.ErrInput
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	key := target.Key()
	request := key + "/" + in.RequestID
	// 适配器发现可能访问本机路径，放在事务外。幂等重放仍优先于可用性检查。
	missing := target.ID == "" && f.runtime.Base(target.Provider) == nil
	err = storage.Write(ctx, f.db, func(tx *sql.Tx) error {
		var prior string
		var payload []byte
		err := tx.QueryRowContext(ctx, "SELECT digest,payload FROM feedback_setting_requests WHERE id=?", request).Scan(&prior, &payload)
		if err == nil {
			if prior != digest {
				return conversation.ErrSettingsConflict
			}
			return json.Unmarshal(payload, &out)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if missing {
			return conversation.ErrMissing
		}
		v, err := f.connection(ctx, tx, target)
		if err != nil {
			return err
		}
		if err = readSetting(ctx, tx, &v); err != nil {
			return err
		}
		if *in.ConnectionRevision != v.ConnectionRevision || *in.Revision != v.Revision {
			return conversation.ErrSettingsConflict
		}
		v.Mode, v.ModelID, v.Revision = in.Mode, id, v.Revision+1
		frozen, err := f.projection(ctx, tx, v)
		if err != nil {
			return err
		}
		out = frozen.View
		if in.Mode == fm.Manual && out.Status != fm.Ready {
			return conversation.ErrSettingsConflict
		}
		now := time.Now().UnixMilli()
		_, err = tx.ExecContext(ctx, `INSERT INTO feedback_model_settings(id,mode,model_id,revision,create_time,update_time) VALUES(?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET mode=excluded.mode,model_id=excluded.model_id,revision=excluded.revision,update_time=excluded.update_time`, key, v.Mode, id, v.Revision, now, now)
		if err != nil {
			return err
		}
		payload, err = json.Marshal(out)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO feedback_setting_requests(id,connection_key,digest,payload,create_time,update_time) VALUES(?,?,?,?,?,?)", request, key, digest, string(payload), now, now)
		return err
	})
	return out, err
}

// forgetRemoved 删除连接时一并清理设置和健康状态，历史计量独立保留。
func forgetRemoved(ctx context.Context, tx *sql.Tx, old, next snapshot) error {
	retained := map[string]ai.Provider{}
	for _, v := range next.Records {
		retained[v.ID] = v.Provider
	}
	for _, v := range old.Records {
		if retained[v.ID] == v.Provider {
			continue
		}
		for _, query := range []string{"DELETE FROM feedback_model_settings WHERE id=?", "DELETE FROM feedback_setting_requests WHERE connection_key=?", "DELETE FROM feedback_model_health WHERE connection_key=?"} {
			if _, err := tx.ExecContext(ctx, query, Selection{ID: v.ID}.Key()); err != nil {
				return err
			}
		}
	}
	return nil
}

// clearDenials 仅在主动复核连接后解除认证或型号失效，连续失败暂停不受影响。
func clearDenials(ctx context.Context, db *sql.DB, key string) error {
	_, err := db.ExecContext(ctx, "DELETE FROM feedback_model_health WHERE connection_key=? AND retry_at<0", key)
	return err
}
