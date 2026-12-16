// Package projectfs 管理本机测试资产、参考材料及运行证据所在的受限目录。
package projectfs

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// Store 在工作台数据根下管理项目文件和报告目录，可由测试服务及多个执行器共用。
type Store struct {
	projects   string // 现行项目目录根 data-dir/test。
	legacyRuns string // 历史运行证据所在的 data-dir/testing/artifacts。
}

// New 从已初始化的工作台数据根创建文件存储，首次写入时创建所需子目录。
// 每次读写独立打开并释放目录句柄，Store 本身无需关闭。
//
//	files := projectfs.New(dataDir)
//	err := files.SaveProjectFile(projectDirectory, "project.json", projectJSON)
func New(dataDir string) *Store {
	return &Store{projects: filepath.Join(dataDir, "test"), legacyRuns: filepath.Join(dataDir, "testing", "artifacts")}
}

// ValidDirectory 检查目录标识，兼容普通 Unix 路径及 Windows 保留名称。
func ValidDirectory(value string) bool {
	if value == "" || len(value) > 220 {
		return false
	}
	for _, r := range value {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '-' && r != '_' {
			return false
		}
	}
	switch strings.ToLower(value) {
	case "con", "prn", "aux", "nul", "com0", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
		"lpt0", "lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
		return false
	}
	for _, prefix := range []string{"com", "lpt"} {
		suffix, ok := strings.CutPrefix(strings.ToLower(value), prefix)
		if ok && len([]rune(suffix)) == 1 && strings.Contains("¹²³", suffix) {
			return false
		}
	}
	return true
}

// rejectLinkPath 拒绝文件及祖先链接，避免两个项目经别名共享同一写入位置。
func rejectLinkPath(root *os.Root, name string) error {
	for name != "." && name != "" {
		info, err := root.Lstat(name)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fs.ErrInvalid
		}
		name = filepath.Dir(name)
	}
	return nil
}

// ReadProjectFile 读取在项目产物目录内的 UTF-8 源文件原件，读取长度由领域端限制。
func (s *Store) ReadProjectFile(directory, path string, limit int) ([]byte, error) {
	if !fs.ValidPath(path) || path == "." || limit < 1 {
		return nil, fs.ErrInvalid
	}
	root, err := s.OpenProject(directory, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err := rejectLinkPath(root, filepath.FromSlash(path)); err != nil {
		return nil, err
	}
	return readRegularFile(root, filepath.FromSlash(path), limit)
}

// readRegularFile 在调用方持有的目录边界内读取文件并限制长度。
func readRegularFile(root *os.Root, name string, limit int) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, fs.ErrInvalid
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if len(data) > limit {
		return nil, fs.ErrInvalid
	}
	return data, err
}

// MaxUploadFixtureBytes 是单个上传夹具的字节上限，生成与执行共用。
const MaxUploadFixtureBytes = 2 << 20

// OpenFixtures 打开项目中真实的夹具目录。目录不存在时兼容未登记夹具的项目。
//
//	root, err := store.OpenFixtures(projectDirectory)
//	if err == nil {
//		defer root.Close()
//	}
func (s *Store) OpenFixtures(directory string) (*os.Root, error) {
	project, err := s.OpenProject(directory, false)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	info, err := project.Lstat("fixtures")
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fs.ErrInvalid
	}
	return project.OpenRoot("fixtures")
}

// ReadFixtureCatalog 读取有界的项目登记清单。调用方解析结构及校验环境归属。
func (s *Store) ReadFixtureCatalog(directory string) ([]byte, error) {
	root, err := s.OpenFixtures(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readRegularFile(root, "catalog.json", 16<<10)
}

// HasUploadFixture 只核对已登记的普通文件和大小，生成时无需读取文件内容。
func (s *Store) HasUploadFixture(directory, name string) bool {
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return false
	}
	root, err := s.OpenFixtures(directory)
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Lstat(name)
	return err == nil && info.Mode().IsRegular() && info.Size() <= MaxUploadFixtureBytes
}

// RemoveProjectFile 回收数据库提交失败时刚写入的项目文件。
func (s *Store) RemoveProjectFile(directory, path string) error {
	if !fs.ValidPath(path) || path == "." {
		return fs.ErrInvalid
	}
	root, err := s.OpenProject(directory, false)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := rejectLinkPath(root, filepath.FromSlash(path)); err != nil {
		return err
	}
	return root.Remove(filepath.FromSlash(path))
}

// SaveProjectFile 在数据根的 test 目录原子写入项目文件，拒绝目录外路径。
func (s *Store) SaveProjectFile(directory, path string, data []byte) error {
	if !ValidDirectory(directory) || !fs.ValidPath(path) || path == "." {
		return fs.ErrInvalid
	}
	root, err := s.OpenProject(directory, true)
	if err != nil {
		return err
	}
	defer root.Close()
	file := filepath.FromSlash(path)
	if err := rejectLinkPath(root, file); err != nil {
		return err
	}
	parent := filepath.Dir(file)
	if err := root.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(parent, ".writing-"+rand.Text())
	defer root.Remove(tmp)
	if err := root.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return root.Rename(tmp, file)
}

// OpenProject 在可信工作台目录下定位独立项目，调用方须关闭返回的目录句柄。
func (s *Store) OpenProject(directory string, create bool) (*os.Root, error) {
	if !ValidDirectory(directory) {
		return nil, fs.ErrInvalid
	}
	root, err := os.OpenRoot(filepath.Dir(s.projects))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	subdir := filepath.Join(filepath.Base(s.projects), directory)
	if err := rejectLinkPath(root, subdir); err != nil {
		return nil, err
	}
	if create {
		if err := root.MkdirAll(subdir, 0o700); err != nil {
			return nil, err
		}
	}
	return root.OpenRoot(subdir)
}

// OpenRun 为新报告使用项目目录，为旧报告保留既有证据位置。调用方须关闭返回的目录句柄。
func (s *Store) OpenRun(directory, runID string, create bool) (*os.Root, error) {
	if runID == "" || !filepath.IsLocal(runID) || filepath.Base(runID) != runID {
		return nil, fs.ErrInvalid
	}
	if directory == "" {
		dir := filepath.Join(s.legacyRuns, runID)
		if create {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return nil, err
			}
		}
		return os.OpenRoot(dir)
	}
	project, err := s.OpenProject(directory, create)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	dir := filepath.Join("runs", runID)
	if create {
		if err := project.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	return project.OpenRoot(dir)
}
