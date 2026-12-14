package menubar

import "testing"

// TestBotThreadIdentity 验证默认会话、迁移会话与新建 Web 会话都保留原地址。
func TestBotThreadIdentity(t *testing.T) {
	const owner = "38a3dde7-4190-4b33-ac83-20e75f159d5a"
	const other = "7bc0afee-f06b-44f4-a6c9-983ae53c8488"
	for _, id := range []string{owner + ":0", owner + ":19", owner + ":web:" + other} {
		record := task{Source: Bot, State: running, ID: id, Owner: owner, Key: other}
		if !record.valid() {
			t.Errorf("应保留已有会话键 %s", id)
		}
	}
	for _, id := range []string{other + ":0", owner + ":/0", owner + ":web:0"} {
		record := task{Source: Bot, State: running, ID: id, Owner: owner, Key: other}
		if record.valid() {
			t.Errorf("不应接受其他 Bot 的地址或非法标识 %s", id)
		}
	}
}
