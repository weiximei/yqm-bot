package history

import (
	"regexp"
	"strings"
	"time"
)

var (
	// claudeCancelLog 匹配 Claude 本地取消处理器，不读取终端屏幕或键盘输入。
	claudeCancelLog = regexp.MustCompile(`^[^ ]+ \[DEBUG\] \[onCancel\] source=local streamMode=[a-z-]+$`)
	// antigravityTurnLog 只接收已绑定原生会话的发送及进行中取消事件。
	antigravityTurnLog = regexp.MustCompile(`^I([0-9]{4} [0-9:.]+) +[0-9]+ conversation_manager\.go:[0-9]+\] (Forwarding user message to|Cancelling in-progress response for) conversation ([[:xdigit:]-]{36})( \(items=[0-9]+, media=[0-9]+\))?$`)
)

// readCancellations 增量读取独占日志，只传递已确认取消的轮次启动时间，用于归档对齐。
func (source *Transcript) readCancellations(now time.Time) error {
	if source.discovery == nil || (source.format != HistoryClaude && source.format != HistoryAntigravity) {
		return nil
	}
	return source.discovery.scan(func(line []byte) bool {
		var at time.Time
		switch source.format {
		case HistoryClaude:
			at = source.claudeCancellation(string(line))
		case HistoryAntigravity:
			at = source.antigravityCancellation(line, now)
		}
		if !at.IsZero() {
			source.cancellations = append(source.cancellations, at)
		}
		// 只保留最近的确认，防止缺失转录或写入失败时持续积累日志状态。
		if len(source.cancellations) > transcriptBatchLimit {
			source.cancellations = append([]time.Time(nil), source.cancellations[len(source.cancellations)-transcriptBatchLimit:]...)
		}
		return true
	})
}

// claudeCancellation 要求同一引擎轮次既有本地取消动作，又以用户中断结算。
func (source *Transcript) claudeCancellation(line string) time.Time {
	if !strings.Contains(line, "[DEBUG] [") {
		return time.Time{}
	}
	if claudeCancelLog.MatchString(line) {
		source.claudeCancel = !source.requestStartedAt.IsZero()
		return time.Time{}
	}
	timestamp, message, _ := strings.Cut(line, " [DEBUG] [engine] ")
	if strings.HasPrefix(message, "turn ") && strings.HasSuffix(message, " start") {
		source.requestStartedAt, _ = time.Parse(time.RFC3339Nano, timestamp)
		source.claudeCancel = false
	}
	if !source.claudeCancel || !strings.HasPrefix(message, "turn ended in error: [ede_diagnostic] result_type=user ") {
		return time.Time{}
	}
	at := source.requestStartedAt
	source.requestStartedAt = time.Time{}
	source.claudeCancel = false
	return at
}

// antigravityCancellation 返回本地该会话已经确认取消的实际提交时刻，并以转录的秒精度对齐。
func (source *Transcript) antigravityCancellation(line []byte, now time.Time) time.Time {
	match := antigravityTurnLog.FindSubmatch(line)
	if len(match) != 5 || string(match[3]) != source.nativeID {
		return time.Time{}
	}
	switch string(match[2]) {
	case "Cancelling in-progress response for":
		if len(match[4]) != 0 {
			return time.Time{}
		}
		at := source.requestStartedAt
		source.requestStartedAt = time.Time{}
		return at
	case "Forwarding user message to":
		if len(match[4]) == 0 {
			return time.Time{}
		}
	}
	local, err := time.ParseInLocation("0102 15:04:05.999999999", string(match[1]), now.Location())
	if err != nil {
		return time.Time{}
	}
	year := now.Year()
	if now.Month() == time.January && local.Month() == time.December {
		year--
	}
	source.requestStartedAt = local.AddDate(year, 0, 0).Truncate(time.Second)
	return time.Time{}
}

// confirmCancellation 只结算处于同一提交时间范围的轮次。只有事务成功后才消费事件。
func (source *Transcript) confirmCancellation(turn *HistoryTurn, submitted, next time.Time) bool {
	if submitted.IsZero() {
		return false
	}
	// Claude 先写用户消息，再写引擎开始事件；其他会话、未开始的消息和后来轮次不能接手确认。
	latest := submitted
	if source.format == HistoryClaude {
		latest = latest.Add(time.Second)
	}
	changed := false
	for len(source.cancellations) > 0 {
		at := source.cancellations[0]
		if source.format == HistoryAntigravity && submitted.Equal(next) && at.Equal(submitted) {
			// 两条提交共用同一秒时，原生转录没有足够信息将确认分配给其中一条。
			source.cancellations = source.cancellations[1:]
			continue
		}
		if !next.IsZero() && !at.Before(next) {
			break
		}
		if next.IsZero() && at.After(latest) {
			break // 下一轮转录尚未可读，保留确认供后续同步。
		}
		source.cancellations = source.cancellations[1:]
		if !at.Before(submitted) && !at.After(latest) && !turn.Interrupted {
			turn.Interrupted = true
			changed = true
		}
	}
	return changed
}
