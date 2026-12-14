package browser

import (
	"io"
	"mime"
	"path/filepath"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// loadUploadFixtures 按项目 fixtures 目录预读有限文件，缺失文件由实际执行到的步骤报告。
func (d *Driver) loadUploadFixtures(run testingworkbench.Run) map[string]uploadFixture {
	var names []string
	for _, batch := range run.Batches {
		executionSteps(batch.Steps, func(step testingworkbench.Step) {
			if step.Action == testingworkbench.Upload {
				names = append(names, step.Value)
			}
		})
	}
	if len(names) == 0 {
		return nil
	}
	project, err := d.files.OpenProject(run.ProjectDirectory, false)
	if err != nil {
		return nil
	}
	defer project.Close()
	info, err := project.Lstat("fixtures")
	if err != nil || !info.IsDir() {
		return nil
	}
	root, err := project.OpenRoot("fixtures")
	if err != nil {
		return nil
	}
	defer root.Close()
	const fileLimit = 2 << 20
	remaining := 8 << 20
	files := make(map[string]uploadFixture)
	for _, name := range names {
		if _, seen := files[name]; seen || !filepath.IsLocal(name) || filepath.Base(name) != name {
			continue
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() > int64(min(fileLimit, remaining)) {
			continue
		}
		file, err := root.Open(name)
		if err != nil {
			continue
		}
		limit := min(fileLimit, remaining)
		data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
		_ = file.Close()
		if err != nil || len(data) > limit {
			continue
		}
		mediaType := mime.TypeByExtension(filepath.Ext(name))
		if mediaType == "" {
			mediaType = "application/octet-stream"
		}
		files[name] = uploadFixture{MIMEType: mediaType, Data: data}
		remaining -= len(data)
	}
	return files
}
