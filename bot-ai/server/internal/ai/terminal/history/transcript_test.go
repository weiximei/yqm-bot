package history

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestPiTranscriptRetriesAndWaitsForCompleteLines 覆盖真正提交、文件半行、数据库失败重试和终态刷盘。
func TestPiTranscriptRetriesAndWaitsForCompleteLines(t *testing.T) {
	root := t.TempDir()
	session := uuid.New()
	path := filepath.Join(root, "timestamp_"+session.String()+".jsonl")
	header := fmt.Sprintf(`{"type":"session","id":"%s","cwd":%q}`+"\n", session, root)
	first := `{"type":"message","id":"user-1","message":{"role":"user","content":"项目第一问"}}`
	reply := `{"type":"message","id":"assistant-1","message":{"role":"assistant","content":[{"type":"thinking","thinking":"hidden"},{"type":"text","text":"公开回复"}]}}`
	if err := os.WriteFile(path, []byte(header+first), 0o600); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("暂时无法写入")
	var saved []HistoryTurn
	source := Transcript{
		namespace: session, format: HistoryPi, root: root, pattern: "*_" + session.String() + ".jsonl",
		session: HistorySession{ID: session.String(), Directory: root},
		save: func(_ context.Context, _ HistorySession, turns []HistoryTurn) error {
			saved = append(saved, turns...)
			return failure
		},
	}
	if changed, err := source.Sync(t.Context(), false); changed || err != nil || source.cursor != int64(len(header)) {
		t.Fatalf("半行不得创建会话：%v, %v, offset %d", changed, err, source.cursor)
	}
	if err := os.WriteFile(path, []byte(header+first+"\n"+reply+"\n"+reply), 0o600); err != nil {
		t.Fatal(err)
	}
	if changed, err := source.Sync(t.Context(), false); changed || !errors.Is(err, failure) || source.cursor != int64(len(header)) {
		t.Fatalf("写入失败应保留原游标：%v, %v, offset %d", changed, err, source.cursor)
	}
	failure = nil
	if changed, err := source.Sync(t.Context(), true); !changed || err != nil {
		t.Fatalf("退出同步未提交：%v, %v", changed, err)
	}
	if len(saved) != 2 || saved[0] != saved[1] || saved[1].Request != "项目第一问" || saved[1].Reply != "公开回复" {
		t.Fatalf("重试前后应提交同一轮，且公开回复只保存一次：%+v", saved)
	}
}

// TestClaudeDiagnosticCancellation 验证只在引擎确认后为原问题保存取消，失败可重试。
func TestClaudeDiagnosticCancellation(t *testing.T) {
	root := t.TempDir()
	const log = "claude-debug.log"
	const logStart = "2026-12-10T14:00:00.123Z [DEBUG] [engine] turn 1 start\n" +
		"2026-12-10T14:00:03.321Z [DEBUG] [onCancel] source=local streamMode=responding\n"
	const logEnd = "2026-12-10T14:00:03.322Z [DEBUG] [engine] turn ended in error: [ede_diagnostic] result_type=user last_content_type=n/a stop_reason=null\n"
	const first = `{"type":"user","uuid":"first","sessionId":"thread","timestamp":"2026-12-10T14:00:00.103Z","message":{"role":"user","content":"第一问"}}` + "\n"
	const second = `{"type":"user","uuid":"second","sessionId":"thread","timestamp":"2026-12-10T14:00:06.201Z","message":{"role":"user","content":"第二问"}}` + "\n"
	transcriptPath, logPath := filepath.Join(root, "session.jsonl"), filepath.Join(root, log)
	if err := os.WriteFile(transcriptPath, []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte(logStart), 0o600); err != nil {
		t.Fatal(err)
	}
	var saved []HistoryTurn
	var writeFailure error
	source := &Transcript{format: HistoryClaude, verified: true, namespace: uuid.New(), session: HistorySession{ID: "thread"},
		root: root, path: "session.jsonl", discovery: &historyDiscovery{directory: root, filename: log},
		save: func(_ context.Context, _ HistorySession, turns []HistoryTurn) error {
			saved = append(saved[:0], turns...)
			return writeFailure
		},
	}
	if ok, err := source.Sync(t.Context(), false); !ok || err != nil || len(saved) != 1 || saved[0].Interrupted {
		t.Fatalf("取消动作未获引擎确认时应继续等待：%v %v %+v", ok, err, saved)
	}
	if err := os.WriteFile(logPath, []byte(logStart+logEnd), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(transcriptPath, []byte(first+second), 0o600); err != nil {
		t.Fatal(err)
	}
	writeFailure = errors.New("临时存储失败")
	if ok, err := source.Sync(t.Context(), false); ok || !errors.Is(err, writeFailure) || source.current.Interrupted {
		t.Fatalf("事务失败前不得消耗确认：%v %v %+v", ok, err, source.current)
	}
	writeFailure = nil
	if ok, err := source.Sync(t.Context(), false); !ok || err != nil || len(saved) != 2 ||
		!saved[0].Interrupted || saved[1].Interrupted || saved[0].Request != "第一问" || saved[1].Request != "第二问" {
		t.Fatalf("取消只应结算原轮次，第二轮继续等待：%v %v %+v", ok, err, saved)
	}
}

// TestAntigravityDiagnosticCancellation 校验发送归属、同一原生会话和跨秒取消。
func TestAntigravityDiagnosticCancellation(t *testing.T) {
	id, other := uuid.NewString(), uuid.NewString()
	now := time.Date(2026, time.December, 10, 22, 9, 1, 0, time.FixedZone("CST", 8*60*60))
	source := &Transcript{format: HistoryAntigravity, nativeID: id}
	forward := fmt.Sprintf("I1210 22:08:58.574573 635 conversation_manager.go:1097] Forwarding user message to conversation %s (items=1, media=0)", id)
	cancel := "I1210 22:09:00.822646 1051 conversation_manager.go:2213] Cancelling in-progress response for conversation "
	if at := source.antigravityCancellation([]byte(cancel+id), now); !at.IsZero() {
		t.Fatalf("没有已知发送的取消不得产生历史事件：%v", at)
	}
	if at := source.antigravityCancellation([]byte(forward), now); !at.IsZero() {
		t.Fatalf("正常发送不是取消：%v", at)
	}
	if at := source.antigravityCancellation([]byte(cancel+other), now); !at.IsZero() {
		t.Fatalf("另一会话的取消不得影响当前会话：%v", at)
	}
	at := source.antigravityCancellation([]byte(cancel+id), now)
	if want := time.Date(2026, time.December, 10, 14, 8, 58, 0, time.UTC); !at.Equal(want) {
		t.Fatalf("应使用被取消请求的提交时刻：%v，期望 %v", at, want)
	}
	source.cancellations = []time.Time{at}
	previous := HistoryTurn{Request: "已提交", Reply: "部分回复"}
	if !source.confirmCancellation(&previous, at, at.Add(time.Second)) || !previous.Interrupted || previous.Reply != "部分回复" {
		t.Fatalf("应中断原轮次并保留部分回复：%+v", previous)
	}
}

// TestCodexTranscriptIgnoresSnapshotsAndKeepsRepeatedQuestions 验证消息走公开事件，重复问题仍各建一轮。
func TestCodexTranscriptIgnoresSnapshotsAndKeepsRepeatedQuestions(t *testing.T) {
	directory := t.TempDir()
	thread := uuid.NewString()
	source := &Transcript{
		format: HistoryCodex, nativeID: thread, namespace: uuid.New(),
		session: HistorySession{Directory: directory},
	}
	source.apply([]byte(fmt.Sprintf(`{"type":"session_meta","payload":{"id":"%s","cwd":%q}}`, thread, directory)))
	source.apply([]byte(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"系统提示"}]}}`))
	if source.current.ID != "" {
		t.Fatal("模型输入快照不能创建会话")
	}
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"task_started","turn_id":"turn-a"}}`))
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"user_message","message":"相同问题"}}`))
	first := source.current
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"item_completed","turn_id":"turn-a","item":{"type":"UserMessage","id":"msg-a","content":[{"type":"text","text":"相同问题"}]}}}`))
	if source.current != first {
		t.Fatal("同一轮的新旧事件不能重复保存")
	}
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"task_started","turn_id":"turn-b"}}`))
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"item_completed","turn_id":"turn-b","item":{"type":"UserMessage","id":"msg-b","content":[{"type":"text","text":"相同问题"}]}}}`))
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"item_completed","turn_id":"turn-b","item":{"type":"AgentMessage","id":"reply-b","content":[{"type":"Text","text":"公开回复"}]}}}`))
	if source.current.ID == first.ID || source.current.Request != first.Request || source.current.Reply != "公开回复" {
		t.Fatalf("不同轮次的相同问题应分别归档：%+v", source.current)
	}
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"turn_aborted","turn_id":"turn-a"}}`))
	if source.current.Interrupted {
		t.Fatal("另一轮的中断不得影响当前轮次")
	}
	source.apply([]byte(`{"type":"event_msg","payload":{"type":"turn_aborted","turn_id":"turn-b"}}`))
	if !source.current.Interrupted || source.current.Reply != "公开回复" {
		t.Fatalf("真实中断应保留部分回复：%+v", source.current)
	}
}

// TestClaudeAndPiTranscriptRequireCancellation 确认原生取消记录与新问题有独立含义。
func TestClaudeAndPiTranscriptRequireCancellation(t *testing.T) {
	claude := &Transcript{format: HistoryClaude, verified: true, namespace: uuid.New(), session: HistorySession{ID: "claude-thread"}}
	claude.apply([]byte(`{"type":"user","uuid":"first","sessionId":"claude-thread","message":{"role":"user","content":"第一问"}}`))
	claude.apply([]byte(`{"type":"user","uuid":"second","sessionId":"claude-thread","message":{"role":"user","content":"[Request interrupted by user] 是什么意思？"}}`))
	if claude.current.Interrupted || claude.current.Request != "[Request interrupted by user] 是什么意思？" {
		t.Fatalf("普通提问不能被当作取消：%+v", claude.current)
	}
	claude.apply([]byte(`{"type":"user","uuid":"canceled","sessionId":"claude-thread","message":{"role":"user","content":"[Request interrupted by user]"}}`))
	if !claude.current.Interrupted || claude.current.Request != "[Request interrupted by user] 是什么意思？" {
		t.Fatalf("Claude 取消记录应结算原问题：%+v", claude.current)
	}
	pi := &Transcript{format: HistoryPi, verified: true, namespace: uuid.New()}
	pi.apply([]byte(`{"type":"message","id":"first","message":{"role":"user","content":"第一问"}}`))
	pi.apply([]byte(`{"type":"message","id":"canceled","message":{"role":"assistant","content":[],"stopReason":"aborted"}}`))
	if !pi.current.Interrupted || pi.current.Request != "第一问" {
		t.Fatalf("Pi 取消记录应结算原问题：%+v", pi.current)
	}
}

// TestAntigravityDiscoveryUsesOnlyProcessLog 验证当前终端的独占日志和原生 ID 共同限定读取范围。
func TestAntigravityDiscoveryUsesOnlyProcessLog(t *testing.T) {
	directory := t.TempDir()
	dataRoot := t.TempDir()
	thread := uuid.NewString()
	imposter := uuid.NewString()
	discovery := &historyDiscovery{directory: directory, filename: "agy.log", marker: antigravityThreadLog}
	contents := fmt.Sprintf("I1210 21:36:23.105939 1 common.go:217] CLI app data directory: %s\n"+
		"I1210 21:36:23.175047 1 model.go:4] tool output: Created conversation %s (backend=BACKEND_TYPE_UNSPECIFIED)\n"+
		"I1210 21:36:23.175047 1 server.go:1270] Created conversation %s (backend=BACKEND_TYPE_UNSPECIFIED)\n",
		dataRoot, imposter, thread)
	if err := os.WriteFile(filepath.Join(directory, "agy.log"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	source := &Transcript{format: HistoryAntigravity, discovery: discovery, namespace: uuid.New()}
	if ready, err := source.bindLogSession(); !ready || err != nil || source.nativeID != thread || source.root != filepath.Join(dataRoot, "brain") {
		t.Fatalf("应绑定真实当前终端：%v, %v, %q, %q", ready, err, source.nativeID, source.root)
	}
	source.apply([]byte(`{"step_index":0,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"<USER_REQUEST>\n问题\n</USER_REQUEST>\n<ADDITIONAL_METADATA>内部参数</ADDITIONAL_METADATA>"}`))
	source.apply([]byte(`{"step_index":1,"source":"MODEL","type":"RUN_COMMAND","content":"内部工具"}`))
	source.apply([]byte(`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","content":"公开回答"}`))
	if source.current.Request != "问题" || source.current.Reply != "公开回答" {
		t.Fatalf("只应包含公开问答：%+v", source.current)
	}
	source.apply([]byte(`{"step_index":3,"source":"USER_EXPLICIT","type":"USER_INPUT","content":"下一问"}`))
	source.apply([]byte(`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","status":"CANCELED","content":""}`))
	if !source.current.Interrupted || source.current.Request != "下一问" {
		t.Fatalf("Antigravity 取消记录应结算原问题：%+v", source.current)
	}
}
