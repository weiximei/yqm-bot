// Package architecture 验证 Go 服务中传输层和 Bot 领域根包的存储依赖边界。
package architecture

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
)

// TestNoDirectStorageDependencies 检查各平台的生产源码。HTTP 通过 Service 访问业务，Bot 根包提供共用类型。
func TestNoDirectStorageDependencies(t *testing.T) {
	const storage = "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	source := os.DirFS("..")
	for _, root := range []string{"bot", "httpapi"} {
		t.Run(root, func(t *testing.T) {
			files := token.NewFileSet()
			err := fs.WalkDir(source, root, func(name string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() {
					if root == "bot" && name != root {
						return fs.SkipDir
					}
					return nil
				}
				if path.Ext(name) != ".go" || strings.HasSuffix(name, "_test.go") {
					return nil
				}
				body, err := fs.ReadFile(source, name)
				if err != nil {
					return err
				}
				file, err := parser.ParseFile(files, name, body, parser.ImportsOnly)
				if err != nil {
					return err
				}
				for _, spec := range file.Imports {
					imported, err := strconv.Unquote(spec.Path.Value)
					if err != nil {
						return err
					}
					if imported == "database/sql" || imported == storage || strings.HasPrefix(imported, storage+"/") {
						t.Errorf("%s 直接依赖 %s，存储访问应放在业务域的 Repository", files.Position(spec.Pos()), imported)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
