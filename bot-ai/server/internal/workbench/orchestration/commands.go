package orchestration

import (
	"context"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// short 按 Unicode 码点截取有界公开摘要。
func short(value string, n int) string {
	runes := []rune(value)
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return value
}

// reply 关联来源消息和固定反馈身份。
func reply(r task.Record, kind dialogue.Kind, text, id string) dialogue.Message {
	return dialogue.Message{Scope: r.Scope, TaskID: r.ID, ReplyTo: r.ID, ID: id, Kind: kind, Text: text}
}

// target 在受理和派发前核对实际领域与会话归属。
func (s *Service) target(ctx context.Context, t task.Target) (string, error) {
	if !conversation.ValidID(t.Owner) || t.New && t.Conversation != "" || len(t.Conversation) > 128 {
		return "", conversation.ErrInput
	}
	switch t.Kind {
	case task.Agent:
		if t.All || len(t.Members) > 0 || t.Conversation != "" && t.Conversation != t.Owner {
			return "", conversation.ErrInput
		}
		session, err := s.agents.Session(ctx, t.Owner)
		if err != nil {
			return "", err
		}
		if session.Archived || session.Kind != conversation.AgentSessionChat {
			return "", conversation.ErrInput
		}
		return session.Title, nil
	case task.Bot, task.Group:
		item, err := s.library.Detail(ctx, t.Owner)
		if err != nil {
			return "", err
		}
		if (t.Kind == task.Group) != (item.Kind == bot.KindGroup) || t.All && len(t.Members) > 0 || t.Kind == task.Bot && (t.All || len(t.Members) > 0) {
			return "", conversation.ErrInput
		}
		seen := map[string]bool{}
		for _, member := range t.Members {
			if seen[member] || !slices.Contains(item.Members, member) {
				return "", conversation.ErrInput
			}
			seen[member] = true
		}
		if t.Conversation != "" {
			threads, err := s.history.Conversations(ctx, t.Owner)
			if err != nil {
				return "", err
			}
			for _, thread := range threads {
				if thread.ID == t.Conversation {
					return item.Name, nil
				}
			}
			return "", dialogue.ErrMissing
		}
		return item.Name, nil
	}
	return "", conversation.ErrInput
}

// Submit 持久化用户消息与快速回执，模型生成留给调度器。
func (s *Service) Submit(ctx context.Context, scope string, input task.Request) (dialogue.Result, error) {
	input.Text = strings.TrimSpace(input.Text)
	if !conversation.ValidID(input.ID) || input.Text == "" && len(input.Files) == 0 || displaytext.Length(input.Text) > 16000 {
		return dialogue.Result{}, conversation.ErrInput
	}
	if m := input.Model; m != nil && (!ai.ValidProvider(m.Provider) || m.ID != "" && !aiprofile.ValidConnectionID(m.ID) || !ai.ValidModelID(ai.ModeACP, m.Preferences.Model) || !ai.ValidEffort(m.Preferences.Effort)) {
		return dialogue.Result{}, conversation.ErrInput
	}
	digest, err := dialogue.Fingerprint(input)
	if err != nil {
		return dialogue.Result{}, err
	}
	if prior, found, err := s.Repo.Lookup(ctx, scope, input.ID, digest); found || err != nil {
		return prior, err
	}
	if input.ProactiveID != "" {
		if scope != dialogue.Main || input.TaskID != "" || input.ReplyTo != "" || input.Target != nil || input.SkillSelection != nil || input.MCPSelection != nil || contract.Qualified(input.Text) {
			return dialogue.Result{}, conversation.ErrInput
		}
		if _, err := s.Repo.DailyContext(ctx, input.ProactiveID); err != nil {
			return dialogue.Result{}, err
		}
	}
	if input.Target != nil {
		if _, err := s.target(ctx, *input.Target); err != nil {
			return dialogue.Result{}, err
		}
	}
	if scope == dialogue.Main && input.Target == nil && contract.Qualified(input.Text) {
		// 自动安排只信任本轮原始首词。先冻结发布身份，选出唯一助手后再校验目标范围。
		alias, body := contract.Shortcut(input.Text)
		if alias == "" || body == "" || input.SkillSelection != nil || input.TaskID != "" || input.ReplyTo != "" || s.chat.SkillCenter() == nil {
			return dialogue.Result{}, conversation.ErrInput
		}
		input.SkillSelection, err = s.chat.SkillCenter().FreezeShortcut(ctx, alias)
		if err != nil {
			return dialogue.Result{}, task.ErrConflict
		}
	} else if input.SkillSelection != nil || contract.Qualified(input.Text) {
		t := input.Target
		if t == nil || s.chat.SkillCenter() == nil {
			return dialogue.Result{}, conversation.ErrInput
		}
		scopeTarget := contract.Target{Owner: t.Owner, Conversation: t.Conversation, Agent: t.Kind == task.Agent}
		if t.Kind == task.Group {
			if t.All {
				group, lookupErr := s.library.Detail(ctx, t.Owner)
				if lookupErr != nil {
					return dialogue.Result{}, lookupErr
				}
				t.All = false
				t.Members = group.Members
			}
			input.SkillSelection, err = s.chat.SkillCenter().ResolveGroup(ctx, scopeTarget, t.Members, input.Text, input.SkillSelection)
		} else {
			input.SkillSelection, err = s.chat.SkillCenter().Resolve(ctx, scopeTarget, input.Text, input.SkillSelection)
		}
		if err != nil {
			return dialogue.Result{}, task.ErrConflict
		}
	}
	if input.MCPSelection == nil && input.SkillSelection != nil && !strings.HasPrefix(input.Text, "$mcp:") {
		if err = s.chat.SkillCenter().CheckTools(ctx, input.SkillSelection, nil); err != nil {
			return dialogue.Result{}, task.ErrConflict
		}
	}
	if input.MCPSelection != nil || strings.HasPrefix(input.Text, "$mcp:") {
		t := input.Target
		if t == nil || t.New || input.TaskID != "" || input.ReplyTo != "" || t.Kind == task.Group && (t.All || len(t.Members) == 0) {
			return dialogue.Result{}, conversation.ErrInput
		}
		input.MCPSelection, err = s.chat.SelectMCP(ctx, contract.Target{Owner: t.Owner, Conversation: t.Conversation, Agent: t.Kind == task.Agent}, t.Members, input.Text, input.MCPSelection, input.SkillSelection)
		if err != nil {
			return dialogue.Result{}, task.ErrConflict
		}
	}
	if input.ReplyTo != "" {
		linked, err := s.Repo.MessageTask(ctx, scope, input.ReplyTo)
		if err != nil {
			return dialogue.Result{}, err
		}
		if input.TaskID != "" && linked != input.TaskID {
			return dialogue.Result{}, task.ErrConflict
		}
		input.TaskID = linked
	}
	material, err := s.Repo.Material(ctx, scope, input.Files)
	if err != nil {
		return dialogue.Result{}, err
	}
	if displaytext.Length(input.Text+material.Text) > 16000 {
		return dialogue.Result{}, dialogue.ErrFile
	}
	intent := dialogue.Intent(input.Text)
	active, err := s.Repo.Active(ctx, scope)
	if err != nil {
		return dialogue.Result{}, err
	}
	// 回复每日交流时，即使文本为“继续”，也不能控制无关的唯一活跃任务。
	if input.ProactiveID != "" {
		intent = ""
		active = nil
	}
	if input.TaskID == "" && input.SkillSelection == nil && len(active) == 1 && len(input.Files) > 0 && active[0].Reason == task.Material {
		input.TaskID = active[0].ID
	}
	if input.TaskID != "" && intent == "" {
		intent = task.Amend
	}
	if input.Target != nil && input.TaskID != "" {
		return dialogue.Result{}, task.ErrConflict
	}
	if input.TaskID == "" && intent == task.Amend && len(active) == 0 {
		intent = ""
	}
	if input.Target == nil && (intent != "" || input.TaskID != "") {
		if input.TaskID == "" && len(active) == 1 {
			input.TaskID = active[0].ID
		}
		if intent == task.Query || input.TaskID == "" {
			return s.describe(ctx, scope, input, digest, active, intent)
		}
		r, err := s.Repo.Read(ctx, input.TaskID)
		if err != nil || r.Scope != scope {
			return dialogue.Result{}, dialogue.ErrMissing
		}
		return s.command(ctx, r, task.Command{ID: input.ID, Version: r.Version, RunID: r.RunID, Text: input.Text, Action: intent, Files: input.Files}, digest)
	}
	r := task.Record{AsyncFeedback: !conversation.FeedbackTime(ctx).IsZero(), Request: input, View: task.View{ID: input.ID, RunID: uuid.NewString(), Revision: 1, Scope: scope, At: time.Now().UnixMilli(), Phase: task.Accepted, Title: short(input.Text, 80)}}
	if scope == dialogue.Main && input.ProactiveID == "" && input.Target == nil && strings.HasPrefix(input.Text, "@") {
		r.Choices, err = s.choices(ctx, input.Text)
		if err != nil {
			return dialogue.Result{}, err
		}
	}
	if r.Title == "" {
		r.Title = "分析附件"
	}
	out, _, err := s.Repo.Accept(ctx, scope, input.ID, digest, func(w *dialogue.Writer, out *dialogue.Result) error {
		if input.ProactiveID != "" {
			if err := w.AnswerDaily(input.ProactiveID, input.Text); err != nil {
				return err
			}
		}
		if err := w.Attach(scope, input.ID, input.Files); err != nil {
			return err
		}
		body := input.Text
		if body == "" {
			body = r.Title
		}
		if err := w.Add(dialogue.Message{ID: r.ID, TaskID: r.ID, Scope: scope, Kind: dialogue.User, Text: body, At: r.At}, out); err != nil {
			return err
		}
		prefs, err := w.Preferences(scope)
		if err != nil {
			return err
		}
		first := prefs.Acknowledge(input.Text, len(input.Files) > 0)
		kind := dialogue.Ack
		if len(r.Choices) > 0 {
			r.Phase, r.Reason, r.TargetQuestion = task.Waiting, task.TargetRequired, r.ID+":target"
			first, kind = "请选一个接收任务的对话。确认后我再发送。", dialogue.Question
		} else if len(input.Files) == 0 && input.Target == nil && (strings.Contains(input.Text, "这个文档") || strings.Contains(input.Text, "这份文档") || strings.Contains(input.Text, "这个文件")) && len([]rune(input.Text)) < 80 {
			r.Phase, r.Reason, r.Question = task.Waiting, task.Material, input.ID+":material"
			first, kind = "可以，把文档发给我吧。我会帮你梳理重点和遗漏。", dialogue.Question
		}
		if first != "" && kind == dialogue.Ack {
			out.Feedback, err = s.ack(ctx, w, r, prefs, first, conversation.FeedbackStart{}, out)
			if err != nil {
				return err
			}
			if out.Feedback == nil {
				r.Summary = first
			}
		} else if first != "" {
			r.Summary = first
			if err := w.Add(reply(r, kind, first, r.ID+":ack"), out); err != nil {
				return err
			}
		}
		if err := w.Save(&r); err != nil {
			return err
		}
		out.Task = &r.View
		return nil
	})
	if err == nil {
		s.notify()
	}
	return out, err
}

// describe 从已提交快照答复查询或请求明确任务，避免占用模型名额。
func (s *Service) describe(ctx context.Context, scope string, in task.Request, digest string, active []task.Record, intent task.Action) (dialogue.Result, error) {
	if in.TaskID != "" {
		r, err := s.Repo.Read(ctx, in.TaskID)
		if err != nil || r.Scope != scope {
			return dialogue.Result{}, dialogue.ErrMissing
		}
		active = []task.Record{r}
	}
	var lines []string
	if intent != task.Query && len(active) > 1 {
		lines = append(lines, "请先在任务卡上选择要处理的任务。")
	}
	for _, r := range active {
		lines = append(lines, r.Title+" · "+feedback.Progress(r.View))
	}
	if len(active) == 0 {
		lines = append(lines, "当前没有正在处理的任务。")
	}
	out, _, err := s.Repo.Accept(ctx, scope, in.ID, digest, func(w *dialogue.Writer, out *dialogue.Result) error {
		if err := w.Add(dialogue.Message{ID: in.ID, Scope: scope, Kind: dialogue.User, Text: in.Text, TaskID: in.TaskID}, out); err != nil {
			return err
		}
		return w.Add(dialogue.Message{ID: in.ID + ":answer", Scope: scope, Kind: dialogue.Answer, Text: strings.Join(lines, "\n"), ReplyTo: in.ID, TaskID: in.TaskID}, out)
	})
	if err == nil {
		s.notify()
	}
	return out, err
}

// Action 按任务和指令 ID 独立去重，明确动作不经过模型规划。
func (s *Service) Action(ctx context.Context, id string, c task.Command) (dialogue.Result, error) {
	r, err := s.Repo.Read(ctx, id)
	if err != nil {
		return dialogue.Result{}, err
	}
	digest, err := dialogue.Fingerprint(struct {
		// Task 将命令指纹绑定到目标任务。
		Task string
		// Command 是用户提交的原始操作。
		Command task.Command
	}{id, c})
	if err != nil {
		return dialogue.Result{}, err
	}
	return s.command(ctx, r, c, digest)
}

// command 让停止、追加、原生回答和最终写入竞争同一版本。
func (s *Service) command(ctx context.Context, r task.Record, c task.Command, digest string) (dialogue.Result, error) {
	if !conversation.ValidID(c.ID) || displaytext.Length(c.Text) > 16000 {
		return dialogue.Result{}, conversation.ErrInput
	}
	if prior, found, err := s.Repo.Lookup(ctx, r.Scope, c.ID, digest); found || err != nil {
		return prior, err
	}
	if c.Action == task.Answer && (c.Text != "" || c.Answer == nil) || c.Answer != nil && c.Action != task.Answer || len(c.Files) > 0 && c.Action != task.Amend || c.Target != nil && c.Action != task.SelectTarget {
		return dialogue.Result{}, conversation.ErrInput
	}
	if c.Target != nil {
		if _, err := s.target(ctx, *c.Target); err != nil {
			return dialogue.Result{}, err
		}
	}
	if c.Action == task.Amend {
		body, err := s.Repo.Material(ctx, r.Scope, append(r.Request.Files, c.Files...))
		if err != nil {
			return dialogue.Result{}, err
		}
		if displaytext.Length(r.Request.Text+strings.Join(r.Instructions, "")+body.Text+c.Text) > 16000 {
			return dialogue.Result{}, dialogue.ErrFile
		}
	}
	s.mu.Lock()
	current := s.active[r.ID]
	var steer *task.Step
	var answer *task.Step
	out, fresh, err := s.Repo.Accept(ctx, r.Scope, c.ID, digest, func(w *dialogue.Writer, out *dialogue.Result) error {
		v, err := w.Task(r.ID)
		if err != nil {
			return err
		}
		if v.Version != c.Version || (c.Action != task.Amend || c.RunID != "") && c.RunID != v.RunID {
			return task.ErrConflict
		}
		if c.Action == task.Amend && len(c.Files) == 0 && c.Text != "" && len(c.Text) <= 8000 && len(v.Steps) == 1 && v.Phase == task.Running && !v.StopIntent {
			step := v.Steps[0]
			if step.Kind != task.Group && step.Phase == task.Running && (step.Steering == ai.NativeSteerNow || step.Steering == ai.NativeSteerNext) {
				if v.Pending != nil {
					return task.ErrConflict
				}
				steer = &step
				v.Pending = &c
			}
		}
		if c.Action == task.Answer && c.Answer != nil {
			for _, step := range v.Steps {
				if !step.PrivateQuestion && step.ID == c.Attempt && step.Question != "" && step.Question == c.Question && step.Phase == task.Waiting {
					answer = &step
				}
			}
			if answer == nil || v.StopIntent {
				return task.ErrConflict
			}
			if err := w.Claim(v, *answer); err != nil {
				return err
			}
		} else if steer == nil {
			if err := v.Apply(c); err != nil {
				return err
			}
		}
		if err := w.Discard(v.ID); err != nil {
			return err
		}
		if c.Action == task.Retry && len(v.Steps) > 0 && len(v.Instructions) == v.Applied {
			if err := w.Plan(v, specification(v)); err != nil {
				return err
			}
		}
		if c.Action == task.Pause && current == nil {
			v.Phase = task.Paused
		}
		if c.Action == task.Stop && current == nil && !v.Adopted {
			v.Reason, v.Question = "", ""
			v.Phase, v.Summary = task.Cancelled, "任务已停止，已取得的结果仍可查看。"
			if err := w.Add(reply(v, dialogue.Final, v.Summary, v.RunID+":final"), out); err != nil {
				return err
			}
		}
		if c.Text != "" || len(c.Files) > 0 {
			if err := w.Attach(r.Scope, c.ID, c.Files); err != nil {
				return err
			}
			body := c.Text
			if body == "" {
				body = "已补充附件"
			}
			if err := w.Add(dialogue.Message{ID: c.ID, Scope: r.Scope, Kind: dialogue.User, TaskID: r.ID, Text: body}, out); err != nil {
				return err
			}
			if c.Action == task.Amend && steer == nil {
				msg := reply(v, dialogue.Ack, "收到，我会把补充内容一起考虑。", c.ID+":ack")
				msg.ReplyTo = c.ID
				if err := w.Add(msg, out); err != nil {
					return err
				}
			}
		}
		if err := w.Save(&v); err != nil {
			return err
		}
		out.Task, out.Delivery = &v.View, task.Received
		if steer != nil || answer != nil {
			out.Delivery = task.Submitted
		}
		return w.Command(c, *out)
	})
	s.mu.Unlock()
	if err != nil || !fresh {
		return out, err
	}
	if current != nil {
		switch c.Action {
		case task.Stop:
			current.cancel()
		}
	}
	s.notify()
	if steer != nil {
		err := s.control(s.ctx, *steer, conversation.NativeInput{Kind: conversation.NativeSteer, Text: c.Text})
		if err != nil {
			delivery := task.Uncertain
			if errors.Is(err, ai.ErrNativeInactive) || errors.Is(err, ai.ErrNativeInput) {
				delivery = task.Rejected
			}
			if err := s.delivery(s.ctx, r, *steer, c.ID, delivery); err != nil && !errors.Is(err, task.ErrConflict) {
				return out, err
			}
		}
	}
	if answer != nil {
		err = s.control(ctx, *answer, conversation.NativeInput{Kind: conversation.NativeAnswer, QuestionID: c.Question, Answer: c.Answer})
		delivery := task.Confirmed
		if err != nil {
			delivery = task.Uncertain
		}
		if errors.Is(err, ai.ErrNativeInput) || errors.Is(err, ai.ErrNativeInactive) {
			delivery = task.Rejected
		}
		store, cancel := context.WithTimeout(context.WithoutCancel(ctx), conversation.TurnSettlement)
		defer cancel()
		if saveErr := s.Repo.Write(store, func(w *dialogue.Writer) error {
			if errors.Is(err, ai.ErrNativeInput) {
				if failure := w.RejectAnswer(r, *answer); failure != nil {
					return failure
				}
			}
			return w.Delivery(r, c.ID, delivery)
		}); saveErr != nil {
			return out, saveErr
		}
		s.notify()
		if err != nil {
			return out, errors.Join(err, task.ErrConflict)
		}
	}
	return out, nil
}
