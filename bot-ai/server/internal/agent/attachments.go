package agent

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// AttachmentRequestLimit 是携带 base64 附件的单次 HTTP JSON 上限。
const AttachmentRequestLimit = 9 << 20

// Upload 是用户明确选择的文件快照，Data 在 JSON 中使用 base64。
type Upload struct {
	// Name 是展示文件名，服务会删除目录和控制字符。
	Name string `json:"name"`
	// Data 是原始图像或 UTF-8 文件。
	Data []byte `json:"data"`
}

// Attachment 是不含文件内容的目录项。
type Attachment struct {
	// ID 是 Go 分配的稳定文件 UUID。
	ID string `json:"id"`
	// Name 是下载所用的基础文件名。
	Name string `json:"name"`
	// MediaType 用于区分实际图片与 UTF-8 文本。
	MediaType string `json:"mediaType"`
	// Size 是实际文件字节数。
	Size int `json:"size"`
}

// checkedFile 将不可信上传转换成已识别的文件。
type checkedFile struct {
	// metadata 不包含文件内容。
	metadata Attachment
	// data 是已验证原始文件。
	data []byte
}

// checkUploads 核验允许的格式、编码和每轮总量。
func checkUploads(input []Upload) ([]checkedFile, []ai.ImageInput, error) {
	if len(input) > 9 {
		return nil, nil, fmt.Errorf("%w: 每轮最多 9 个附件", conversation.ErrInput)
	}
	files := make([]checkedFile, 0, len(input))
	var images []ai.ImageInput
	textCount, textBytes := 0, 0
	for _, item := range input {
		data := item.Data
		kind := http.DetectContentType(data)
		switch kind {
		case "image/png", "image/gif", "image/jpeg":
			if len(data) > 2<<20 || len(images) >= 3 {
				return nil, nil, fmt.Errorf("%w: 最多允许 3 张图片，每张不超过 2 MiB", conversation.ErrInput)
			}
			config, _, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 12000000/config.Height {
				return nil, nil, fmt.Errorf("%w: 图片内容或尺寸无效", conversation.ErrInput)
			}
			images = append(images, ai.ImageInput{MediaType: kind, Data: data})
		default:
			textCount++
			textBytes += len(data)
			if textCount > 6 || textBytes > 18_000 || len(data) == 0 || !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
				return nil, nil, fmt.Errorf("%w: 最多允许 6 个 UTF-8 文本文件，合计不超过 18 KB", conversation.ErrInput)
			}
			kind = "text/plain"
		}
		name := strings.TrimSpace(strings.Map(func(ch rune) rune {
			if unicode.IsControl(ch) || unicode.Is(unicode.Cf, ch) {
				return -1
			}
			return ch
		}, path.Base(strings.ReplaceAll(item.Name, "\\", "/"))))
		if name == "" || name == "." || name == "/" || name == ".." {
			name = "附件"
		}
		runes := []rune(name)
		files = append(files, checkedFile{metadata: Attachment{
			Name: string(runes[:min(120, len(runes))]), MediaType: kind, Size: len(data),
		}, data: data})
	}
	return files, images, nil
}

// ReadAttachment 从属于本会话的草稿或轮次读取附件原件。
func (service *Service) ReadAttachment(ctx context.Context, session, id string) (Attachment, []byte, error) {
	if !conversation.ValidID(session) || !conversation.ValidID(id) {
		return Attachment{}, nil, conversation.ErrMissing
	}
	return service.repository.attachment(ctx, session, id)
}

// attachment 核对源会话和附件的可见性。
func (repository *Repository) attachment(ctx context.Context, session, id string) (Attachment, []byte, error) {
	item := Attachment{ID: id}
	var data []byte
	err := repository.db.QueryRowContext(ctx, `SELECT a.name,a.media_type,a.bytes FROM agent_attachments a
		JOIN agent_sessions s ON s.id=a.session_id AND s.del_flag='0'
		WHERE a.session_id=? AND a.id=? AND a.del_flag='0'`, session, id).Scan(&item.Name, &item.MediaType, &data)
	if errors.Is(err, sql.ErrNoRows) {
		err = conversation.ErrMissing
	}
	item.Size = len(data)
	return item, data, err
}
