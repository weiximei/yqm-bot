package testingworkbench

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// ProjectFiles 保存用例、编排和项目归档，SQLite 负责版本及恢复记录。
type ProjectFiles interface {
	// ReadProjectFile 读取受限大小的项目源文件，缺失时返回可由 fs.ErrNotExist 判断的错误。
	ReadProjectFile(directory, path string, limit int) ([]byte, error)
	// ReadFixtureCatalog 读取可信项目的夹具清单，缺少时返回 fs.ErrNotExist。
	ReadFixtureCatalog(directory string) ([]byte, error)
	// HasUploadFixture 验证固定文件位于真实夹具目录内且可供上传。
	HasUploadFixture(directory, name string) bool
	// SaveProjectFile 原子替换项目内的文件，路径相对于项目目录。
	SaveProjectFile(directory, path string, data []byte) error
	// RemoveProjectFile 删除项目内文件，用于回滚尚未提交的源文。
	RemoveProjectFile(directory, path string) error
}

// projectDirectoryName 从项目名称建立可读目录标识，限制单个路径段的长度。
func projectDirectoryName(name string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(name) {
		if out.Len() >= 140 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' {
			out.WriteRune(r)
		} else if out.Len() > 0 && !strings.HasSuffix(out.String(), "-") {
			out.WriteByte('-')
		}
	}
	return strings.Trim(out.String(), "-_")
}

// allocateProjectDirectory 根据现存项目快照分配稳定目录。调用方持有领域写入锁。
func allocateProjectDirectory(ctx context.Context, db storage.RowsQuerier, p *Project) error {
	if projectfs.ValidDirectory(p.Directory) {
		return nil
	}
	projects, err := listDocuments[Project](ctx, db, projectDoc, -1)
	if err != nil {
		return err
	}
	assignProjectDirectory(p, projects)
	return nil
}

// assignProjectDirectory 使用本轮项目快照分配独立产物目录，已有同名目录时附加项目 ID。
func assignProjectDirectory(p *Project, projects []Project) {
	p.Directory = projectDirectoryName(p.Name)
	if !projectfs.ValidDirectory(p.Directory) {
		p.Directory = "project-" + strings.ToLower(p.ID)
	}
	for _, other := range projects {
		if other.ID != p.ID && strings.EqualFold(other.Directory, p.Directory) {
			p.Directory += "-" + strings.ToLower(p.ID)
			break
		}
	}
}

// ensureProjectDirectory 为旧项目首次产生新文件时持久化目录，保留历史运行原位置。
func (s *Service) ensureProjectDirectory(ctx context.Context, p *Project) error {
	if projectfs.ValidDirectory(p.Directory) {
		return nil
	}
	if err := s.repo.allocateProjectDirectory(ctx, p); err != nil {
		return err
	}
	if err := s.repo.save(ctx, projectDoc, p.ID, p); err != nil {
		return err
	}
	s.archiveProject(*p)
	return nil
}

// archiveProject 在目录中保存项目的稳定身份与显示名称。
func (s *Service) archiveProject(p Project) {
	s.archiveJSON(p.Directory, "project.json", struct {
		ID   string `json:"id"`   // SQLite 中的项目 ID。
		Name string `json:"name"` // 可修改的显示名称。
	}{p.ID, p.Name})
}

// archiveJSON 镜像已提交的业务快照。归档故障通过本机日志报告，数据库中的数据仍可查看与导出。
func (s *Service) archiveJSON(directory, path string, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		log.Printf("AI 测试生成项目文件失败: %v", err)
		return
	}
	s.archiveBytes(directory, path, data)
}

// archiveBytes 镜像已提交的报告、资料原件或脚本版本索引。
func (s *Service) archiveBytes(directory, path string, data []byte) {
	if directory != "" {
		if err := s.files.SaveProjectFile(directory, path, data); err != nil {
			log.Printf("AI 测试保存项目文件失败: %v", err)
		}
	}
}

// archiveAsset 镜像套件或本机登记的脚本版本索引；用例和编排由 YAML 写入链路保存。
func (s *Service) archiveAsset(directory string, a Asset) {
	switch a.Kind {
	case Playwright:
		s.archiveJSON(directory, "playwright/registered/"+a.ID+".json", a)
	case Suite:
		s.archiveJSON(directory, "assets/"+a.ID+".json", a)
	}
}
