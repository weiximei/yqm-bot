package maintenance

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// TestCleanupAndSnapshot 在独立库核验预览过期、重绑保护、无变更跳过备份及同日幂等。
func TestCleanupAndSnapshot(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, err := sqlite.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := New(db, root)
	if _, err = db.Exec(`INSERT INTO dialogue_attachments(id,scope,digest,file_name,data,expires,create_time,update_time) VALUES('expired','main','a','a',x'01',1,1,1),('other','main','b','b',x'02',1,1,1)`); err != nil {
		t.Fatal(err)
	}
	v, err := s.View(ctx)
	if err != nil || v.Count != 2 {
		t.Fatal(v, err)
	}
	if _, err = db.Exec("UPDATE dialogue_attachments SET expires=0 WHERE id='other'"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Apply(ctx, Change{Token: v.Token}); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
	v, err = s.View(ctx)
	if err != nil || v.Count != 1 {
		t.Fatal(v, err)
	}
	if _, err = s.Apply(ctx, Change{Token: v.Token}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Apply(ctx, Change{Version: 1, Backup: true, Automatic: true}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, day := range []int{0, 0, 1} {
		if err = s.Run(ctx, now.AddDate(0, 0, day)); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM dialogue_attachments WHERE id='other'").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	files, err := os.ReadDir(filepath.Join(root, "backups"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}
