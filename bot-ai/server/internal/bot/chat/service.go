package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"log"
	"math"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/compaction"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/group"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/chatresources"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

const (
	// turnSettlement 限制取消后继续完成 SQLite 终态的时间。
	turnSettlement = conversation.TurnSettlement
	// maxReplyBytes 限制单条模型回复的 UTF-8 字节数。
	maxReplyBytes = conversation.MaxReplyBytes
)

var (
	// ErrChatBusy 表示会话还有轮次或本机服务已达并发上限。
	ErrChatBusy = conversation.ErrBusy
	// ErrChatDuplicate 表示该客户端轮次身份已被持久化。
	ErrChatDuplicate = conversation.ErrDuplicate
	// ErrChatRetry 表示目标回复或当前配置不符合重试条件。
	ErrChatRetry = errors.New("当前回复无法重试")
)

// ChatService 负责对话并发、上下文快照、模型调用及 SQLite 结算。
type ChatService struct {
	// feedback 与设置及编排服务共享同一份按连接隔离的目录。
	feedback *aiprofile.Feedback
	// resources 由服务启动装配，同步聊天与公共设置资源。
	resources *chatresources.Service
	// testingCollector 在用户消息提交后登记验收规则，由 Server 启动时装配。
	testingCollector conversation.TestingCollector
	// runtime 由本机服务统一提供连接、权限与额度。
	runtime *aiprofile.Runtime
	// budget 由公共服务提供，管理轮次、目录和任务占用。
	budget *conversation.Budget
	// activeReplies 管理已受理且仍可停止的 Bot 回复。
	activeReplies conversation.ActiveReplies
	// repository 持有对话 SQL 和事务读写入口。
	repository *ChatRepository
	// profiles 装配已保存的命名连接，旧品牌使用原策略。
	profiles *aiprofile.Service
	// toolAuth 持有当前服务的原生 CLI 登录任务。
	toolAuth *adapter.ToolAuth
	// inspections 限制普通目录、权限和命令检查的并发。
	inspections chan struct{}
	// catalogPreloads 限制全局模型预读，避免逐模型查询占用普通检查额度。
	catalogPreloads chan struct{}
	// diagnostics 对所有浏览器共享，限制同时运行的本机版本及登录检查。
	diagnostics chan struct{}
	// compaction 管理本机后台摘要与其有界队列。
	compaction *compaction.Service
	// memberWork 让同一个 Bot 在独立和群会话中按收到顺序执行。
	memberWork group.Queue
	// groupWork 串行受理同一个群的原始消息。
	groupWork group.Queue
	// groupRounds 管理已提交群轮次及整轮停止入口。
	groupRounds conversation.ActiveReplies
}

// NewChatService 组装 Bot 对话 Repository、模型策略和跨领域并发配额。
//
//	service := chat.NewChatService(chat.NewChatRepository(db), codex, adapters, budget)
//	err := service.Send(ctx, botID, input, sendEvent)
func NewChatService(repository *ChatRepository, codex ai.Model, strategies map[bot.Provider]ai.Model, budget *conversation.Budget, profiles ...*aiprofile.Service) *ChatService {
	var named *aiprofile.Service
	if len(profiles) != 0 {
		named = profiles[0]
	}
	models := make(map[ai.Provider]ai.Model, len(strategies)+1)
	for provider, model := range strategies {
		models[provider] = model
	}
	models[ai.ProviderCodex] = codex
	return NewWithRuntime(repository, aiprofile.NewRuntime(named, models, budget))
}

// NewWithRuntime 将 Bot 会话接入共享 AI 服务，保留群聊和会话各自的结算。
//
//	chat := botchat.NewWithRuntime(repository, runtime)
func NewWithRuntime(repository *ChatRepository, runtime *aiprofile.Runtime) *ChatService {
	service := &ChatService{
		repository: repository, runtime: runtime, profiles: runtime.Profiles(), budget: runtime.Budget(),
		inspections: make(chan struct{}, 2), catalogPreloads: make(chan struct{}, 1),
		diagnostics: make(chan struct{}, 4), toolAuth: adapter.NewToolAuth(),
	}
	service.feedback = aiprofile.NewFeedback(repository.db, runtime, func(ctx context.Context, s aiprofile.Selection) (ai.Catalog, error) {
		if s.ID != "" {
			return service.AIProfileCatalog(ctx, s.ID, "", true)
		}
		return service.AICatalog(ctx, s.Provider, "", true)
	})
	service.compaction = compaction.New(repository.db, func(ctx context.Context, botID, id string) (bool, error) {
		settings, err := repository.read().settings(ctx, botID, id)
		return settings.Context, err
	})
	return service
}

// Feedback 返回本机设置与受理共用的表达策略。
func (chat *ChatService) Feedback() *aiprofile.Feedback { return chat.feedback }

// Profiles 返回本地 API 共用的命名连接服务。
func (chat *ChatService) Profiles() *aiprofile.Service { return chat.profiles }

// connection 为同一品牌的安装、账号与目录查询读取当前运行入口。
func (chat *ChatService) connection(provider bot.Provider) ai.Model {
	return chat.runtime.Base(provider)
}

// profileModel 通过公共服务按 Bot 已保存的连接身份取得本轮快照。
func (chat *ChatService) profileModel(ctx context.Context, reader chatReader, owner chatProfile) (ai.Model, int64, error) {
	resolved, err := chat.runtime.Resolve(ctx, reader.db, aiprofile.Selection{Provider: owner.provider, ID: owner.connectionID}, ai.AccessConfigured)
	return resolved.Model, resolved.Revision, err
}

// chatSnapshot 持有开始轮次时一次读取的会话、配置与有限上下文。
type chatSnapshot struct {
	// worktreeID 是该轮群聊或单聊使用的固定工作区身份。
	worktreeID string
	// releaseTask 归还本轮独占的独立任务目录。
	releaseTask func()
	// releaseWorkspaces 释放参加本轮接力的成员所需的实际目录。
	releaseWorkspaces func()
	// conversation 是 Go 确认的当前目标会话。
	conversation string
	// parallelGroup 表示存储层允许相同会话的其他群任务同时受理。
	parallelGroup bool
	// firstSequence 是本次写入的新用户消息或新回复的顺序位置。
	firstSequence int64
	// imageIDs 是首次发送时要在同一事务内绑定到用户消息的暂存图片。
	imageIDs []string
	// replies 持有按选择顺序排队的成员配置快照。
	replies []chatReply
	// userText 是实际落库的用户正文，群聊包含已确认的成员名或 @全员。
	userText string
	// quotedMessageID 是由当前或原始用户消息主动提交的引用地址，空表示未引用。
	quotedMessageID string
	// resultRequested 标记本轮成功后需要独立的结果确认。
	resultRequested bool
	// runtimeOverride 标记显式的一轮模型或连接偏好，不能用 Bot 默认值直接重试。
	runtimeOverride bool
	// retryOf 是首次回复的消息地址，空串表示普通发送。
	retryOf string
	// messages 是所有成员复用的本轮公开上下文，不含同轮生成的回复。
	messages []ai.Text
	// testingPrior 是本轮以前的公开发言，供测试澄清判定。
	testingPrior []ai.Text
	// deadline 是按实际成员数计算的生成截止时间，SQLite 另留结算时间。
	deadline time.Time
	// settingsRevision 是受理事务读到的会话偏好版本。
	settingsRevision int64
	// carryContext 决定本轮是否使用并在结算后更新后台摘要。
	carryContext bool
	// dispatch 仅自动群聊保存的本轮负责人状态。
	dispatch *conversation.GroupDispatch
	// source 是重分配时复用的原始用户消息，首次发送为空。
	source groupSource
	// model 是受理时解析的只读连接快照。
	model ai.Model
	// aiSettingsRevision 是受理时使用的全局偏好修订。
	aiSettingsRevision int64
}

// chatReply 把公开回复地址与 Go 执行配置绑定在同一快照。
type chatReply struct {
	// mcp 只提供本回复者被分配的工具。
	mcp chatresources.Scope
	// memoryTarget 由会话归属、上下文开关和实际连接生成，不能由前端提交。
	memoryTarget memory.Target
	// skill 为此接收者独有的交付记录，其他成员为空。
	skill *center.Attempt
	// dispatched 表示输入已由上游解析。
	dispatched bool
	TurnReply
	// localReply 由工作台处理的回复，非空时不启动模型及原生工具。
	localReply string
	// resourceConnection 是当前连接在 MCP 设置中的范围标识。
	resourceConnection string
	// resourceWorkspace 是本轮已登记的 MCP 工作空间范围。
	resourceWorkspace string
	// images 是当前原用户消息的显式附图，与历史文本上下文分开。
	images []ai.ImageInput
	// provider 是当前成员已保存的连接品牌。
	provider bot.Provider
	// usageCLI 标识本轮受理时的已知外部工具目录项，其他连接为空。
	usageCLI ai.CatalogID
	// model 是当前成员本轮不可变的策略。
	model ai.Model
	// fileAccess 是群聊或单聊受理时锁定的工具策略，只用于公开回复执行。
	fileAccess chatsettings.FileAccess
	// native 持有当前会话和独立回复者的原生续接范围。
	native ai.NativeRun
	// connectionVersion 是受理时命名连接的配置修订。
	connectionVersion int64
	// revision 是成员配置版本。
	revision int64
	// instructions 是只向这一位成员发送的系统指令。
	instructions string
	// directory 是本机 CLI 的授权目录，空串使用隔离临时目录。
	directory string
	// verifiedDirectory 是覆盖目录保存时已解析的路径，默认目录为空。
	verifiedDirectory string
}

// chatProfile 是受理时读取的机器人配置快照。
type chatProfile struct {
	// speaker 是机器人身份与展示信息。
	speaker ReplySpeaker
	// kind 区分群聊与独立助手。
	kind bot.Kind
	// provider 决定是否具备当前服务的文本连接能力。
	provider bot.Provider
	// connectionID 为命名连接 UUID，空字符串表示旧品牌。
	connectionID string
	// instructions 是本轮使用的系统指令。
	instructions string
	// directory 是此 Bot 的默认工作目录，空串保留隔离目录。
	directory string
	// purpose 是校验过的公开用途，用于群任务匹配。
	purpose string
	// revision 是受理时的配置版本。
	revision int64
	// members 是 SQLite 中的群成员 UUID 数组，独立助手为空数组。
	members string
}

// resolveReplyBots 根据会话类型选择回复者。群组授权来自数据库中当前成员列表。
func resolveReplyBots(ctx context.Context, reader chatReader, owner chatProfile, targets []string, audience ChatAudience) ([]chatProfile, error) {
	all := audience == ChatAudienceAll
	if owner.kind == bot.KindAssistant && len(targets) == 0 && !all {
		return []chatProfile{owner}, nil
	}
	if owner.kind != bot.KindGroup || (len(targets) == 0 && !all) {
		return nil, fmt.Errorf("%w: 群聊发送前请选择 @ 成员，单聊不需要 @", bot.ErrInput)
	}
	var members []string
	if err := json.Unmarshal([]byte(owner.members), &members); err != nil {
		return nil, fmt.Errorf("读取群成员: %w", err)
	}
	if all {
		if len(members) == 0 {
			return nil, fmt.Errorf("%w: 当前群聊没有可选成员", bot.ErrInput)
		}
		if err := validateResponderIDs(members); err != nil {
			return nil, err
		}
		targets = members
	}
	actors := make([]chatProfile, 0, len(targets))
	for _, memberID := range targets {
		if !all && !slices.Contains(members, memberID) {
			return nil, fmt.Errorf("%w: 请选择当前群聊的成员", bot.ErrInput)
		}
		member, err := reader.profile(ctx, memberID)
		if errors.Is(err, bot.ErrMissing) || (err == nil && member.kind != bot.KindAssistant) {
			return nil, fmt.Errorf("%w: 该群成员已不可用", bot.ErrInput)
		}
		if err != nil {
			return nil, err
		}
		actors = append(actors, member)
	}
	return actors, nil
}

// start 原子确认 Bot、会话、配置和输入，保存本轮的回复占位和新增正文。
func (chat *ChatService) start(ctx context.Context, botID string, input TurnInput, targets []string, decision group.Decision) (chatSnapshot, error) {
	var snapshot chatSnapshot
	err := chat.repository.write(ctx, func(tx chatTransaction) error {
		owner, err := tx.reader.profile(ctx, botID)
		if err != nil {
			return err
		}
		if input.RetryReplyID != "" && owner.kind != bot.KindAssistant {
			return fmt.Errorf("%w: 仅支持重试单聊回复", bot.ErrInput)
		}
		if owner.kind != bot.KindAssistant && (input.ResultRequested || input.Preferences != nil || input.Runtime != nil) {
			return fmt.Errorf("%w: 结果确认和模型选择仅支持独立助手", bot.ErrInput)
		}
		snapshot.resultRequested = input.ResultRequested
		snapshot.runtimeOverride = input.Runtime != nil || input.Preferences != nil
		audience := input.Audience
		snapshot.parallelGroup = owner.kind == bot.KindGroup
		automatic := audience == ChatAudienceAuto || input.GroupSourceID != ""
		if automatic {
			if owner.kind != bot.KindGroup {
				return fmt.Errorf("%w: 仅群聊支持自动调度", bot.ErrInput)
			}
			if input.GroupSourceID != "" {
				snapshot.source, err = tx.reader.groupSource(ctx, botID, input.ConversationID, input.GroupSourceID, input.GroupRetryReplyID)
				if err != nil {
					return err
				}
				input.Text, input.QuotedMessageID = snapshot.source.text, snapshot.source.quoteID
				if snapshot.source.retryMember != "" {
					targets = []string{snapshot.source.retryMember}
					snapshot.retryOf = snapshot.source.retryOf
				}
			}
		}
		var plan []group.Assignment
		var actors []chatProfile
		if automatic {
			phase, explanation := decision.Phase, decision.Reply
			plan = decision.Assignments
			task := input.Text
			if snapshot.source.remaining != "" {
				task = snapshot.source.remaining
			}
			if len(targets) > 0 {
				phase, explanation = conversation.GroupRouting, ""
				plan = nil
				for _, memberID := range targets {
					plan = append(plan, group.Assignment{MemberID: memberID, Task: group.TaskExcerpt(task)})
				}
			} else if len(plan) > 0 {
				targets = make([]string, 0, len(plan))
				for _, assignment := range plan {
					targets = append(targets, assignment.MemberID)
				}
				// 分工详情使用已核验的步骤，避免把模型的建议说明当成交付结论。
				explanation = ""
			}
			snapshot.dispatch = &conversation.GroupDispatch{Phase: phase, Steps: []conversation.GroupStep{}, Reason: explanation}
		}
		if !automatic || len(targets) > 0 {
			actors, err = resolveReplyBots(ctx, tx.reader, owner, targets, audience)
			if err != nil {
				return err
			}
		}
		if input.Runtime != nil {
			if !bot.ValidProvider(input.Runtime.Provider) || (input.Runtime.ConnectionID != "" && len(input.Runtime.ConnectionID) != 36) {
				return fmt.Errorf("%w: 所选连接无效", bot.ErrInput)
			}
			// 仅覆盖本轮执行，不改 Bot 配置、共享连接或历史的发言者身份。
			actors[0].provider = input.Runtime.Provider
			actors[0].connectionID = input.Runtime.ConnectionID
		}
		if input.SkillSelection != nil && input.Audience == ChatAudienceAll {
			if len(input.MemberIDs) != len(actors) {
				return bot.ErrInput
			}
			for i, actor := range actors {
				if actor.speaker.ID != input.MemberIDs[i] {
					return bot.ErrInput
				}
			}
		}
		var mentions strings.Builder
		if input.Audience == ChatAudienceAll {
			mentions.WriteString("@全员 ")
		}
		for index, actor := range actors {
			model, version, err := chat.profileModel(ctx, tx.reader, actor)
			if err != nil && !(automatic && errors.Is(err, ai.ErrUnavailable)) {
				return err
			}
			if model == nil && (!automatic || (index == 0 && snapshot.source.retryOf == "")) {
				if automatic {
					snapshot.dispatch.Phase = conversation.GroupUnavailable
					snapshot.dispatch.Reason = actor.speaker.Name + " 的连接不可用，请重新分配。"
					snapshot.dispatch.Steps = []conversation.GroupStep{}
					snapshot.replies, snapshot.model = nil, nil
					actors = nil
					break
				}
				return ai.ErrUnavailable
			}
			if selected := input.Preferences; selected != nil {
				if model == nil || !ai.ValidModelID(model.Mode(), selected.Model) {
					return fmt.Errorf("%w: 当前连接不支持该模型或思考等级", bot.ErrInput)
				}
				model, err = chat.runtime.ApplyPreferences(model, *selected)
				if err != nil {
					return fmt.Errorf("%w: %s", bot.ErrInput, err)
				}
			}
			if index == 0 {
				snapshot.model, snapshot.aiSettingsRevision = model, version
			}
			id, instructions := input.ID+":assistant", actor.instructions
			if index > 0 {
				if automatic {
					id += fmt.Sprintf(":%d", index)
				} else {
					id += ":" + actor.speaker.ID
				}
			}
			actor.speaker.Provider = actor.provider
			if owner.kind == bot.KindGroup {
				if automatic {
					step := conversation.GroupStep{ReplyID: id, Speaker: actor.speaker, Task: plan[index].Task, State: conversation.GroupStepWaiting}
					if index > 0 {
						step.After = snapshot.dispatch.Steps[index-1].ReplyID
					}
					snapshot.dispatch.Steps = append(snapshot.dispatch.Steps, step)
					instructions += "\n\n本轮在群聊「" + owner.speaker.Name + "」处理负责人的分工。完成指定分工并提供可交接的结果。"
				} else if input.Audience != ChatAudienceAll {
					mentions.WriteString("@" + actor.speaker.Name + " ")
				}
				if !automatic {
					instructions += "\n\n群聊名称：" + owner.speaker.Name + "。你是其中的「" + actor.speaker.Name + "」。用户指定你回复最后一条消息。只以自己的身份回答。"
				}
			}
			if snapshot.resultRequested {
				instructions += "\n\n按用户要求完成本轮任务。在回复中给出可核验的结果与验证方式，明确列出未完成项、原因及仍需用户决定的事项。"
			}
			resourceConnection := actor.connectionID
			if resourceConnection == "" {
				resourceConnection = string(actor.provider)
			}
			snapshot.replies = append(snapshot.replies, chatReply{TurnReply: TurnReply{ID: id, Speaker: actor.speaker}, revision: actor.revision, instructions: instructions, provider: actor.provider, usageCLI: aiprofile.UsageCatalogID(actor.provider, actor.connectionID), model: model, connectionVersion: version, resourceConnection: resourceConnection})
		}
		snapshot.userText = mentions.String() + input.Text
		duplicate, err := tx.reader.hasTurn(ctx, input.ID)
		if err != nil {
			return err
		}
		if duplicate {
			return ErrChatDuplicate
		}
		now := time.Now().UnixMilli()
		snapshot.conversation, err = tx.conversation(ctx, botID, input.ConversationID, owner.revision, now)
		if err != nil {
			return err
		}
		settings, err := tx.reader.settings(ctx, botID, snapshot.conversation)
		if err != nil {
			return err
		}
		snapshot.settingsRevision = settings.Version
		snapshot.carryContext = settings.Context
		if err := chat.applySettings(ctx, tx, &snapshot, actors, settings); err != nil {
			return err
		}
		for index := range snapshot.replies {
			item := &snapshot.replies[index]
			if selected, ok := input.Permissions[item.Speaker.ID]; ok {
				actor := actors[index]
				if selected.Provider != actor.provider || selected.ConnectionID != actor.connectionID {
					return fmt.Errorf("%w: 连接已变化，请重新选择工具权限", bot.ErrInput)
				}
				if item.fileAccess == chatsettings.FileAccessReadOnly && adapter.SupportsRestrictedTools(item.model) {
					return fmt.Errorf("%w: %s 使用受限文本，请先启用原生工具或选择工具默认", bot.ErrInput, item.Speaker.Name)
				}
				item.model = adapter.WithPermissionSelection(item.model, selected.PermissionSelection)
			}
		}
		prompt, before, imageSource := input.Text, int64(math.MaxInt64), snapshot.source.id
		if snapshot.source.sequence > 0 {
			before = snapshot.source.sequence
		}
		snapshot.quotedMessageID = input.QuotedMessageID
		if input.RetryReplyID != "" {
			// 只允许实际已结算的回复重试，先读取状态，再做普通轮次的超时回收。
			source, err := retrySource(ctx, tx, snapshot, input.RetryReplyID, owner.revision)
			if err != nil {
				return err
			}
			snapshot.retryOf, snapshot.userText = source.original, source.text
			prompt, before = source.text, source.sequence
			snapshot.quotedMessageID = source.quotedMessageID
			imageSource = strings.TrimSuffix(source.original, ":assistant") + ":user"
		}
		if err := applyTaskWorktree(ctx, tx, &snapshot, input); err != nil {
			return err
		}
		if err := tx.expireTurns(ctx, snapshot.conversation, now); err != nil {
			return err
		}
		if err := tx.checkRunningCapacity(ctx, snapshot.conversation, snapshot.parallelGroup); err != nil {
			return err
		}
		var summary compaction.Snapshot
		if settings.Context {
			summary, err = compaction.ReadSnapshot(ctx, tx.reader.db, snapshot.conversation, before)
			if err != nil && ctx.Err() == nil {
				log.Print("Bot 上下文摘要暂不可用，使用近期原文")
				summary = compaction.Snapshot{}
			}
			previous, err := tx.reader.priorMessages(ctx, snapshot.conversation, summary.Through, before, snapshot.quotedMessageID)
			if err != nil {
				return err
			}
			snapshot.testingPrior = chatContext(previous, owner.kind)
			snapshot.messages = append(summary.ModelContext(snapshot.quotedMessageID), snapshot.testingPrior...)
		}
		// 显式引用属于本次输入。关闭普通历史仍保留引用，且去重时不改变历史窗口的截止位置。
		if snapshot.quotedMessageID != "" {
			quote, err := tx.reader.quotedText(ctx, snapshot.conversation, snapshot.quotedMessageID, before)
			if err != nil {
				return err
			}
			contextItem, err := quoteForModel(quote)
			if err != nil {
				return err
			}
			snapshot.messages = append(snapshot.messages, contextItem)
			role := ai.RoleAssistant
			if quote.role == bot.MessageUser {
				role = ai.RoleUser
			}
			snapshot.testingPrior = append(snapshot.testingPrior, ai.Text{Role: role, Body: quote.body})
		}
		images, err := tx.chatImages(ctx, botID, input.ImageIDs, imageSource)
		if err != nil {
			return err
		}
		if len(images) > 0 {
			for index := range snapshot.replies {
				reply := &snapshot.replies[index]
				if reply.model == nil {
					continue
				}
				if _, ok := reply.model.(ai.ImageModel); !ok {
					return fmt.Errorf("%w: %s", bot.ErrInput, ai.ErrImageInput)
				}
				reply.images = images
			}
		}
		snapshot.imageIDs = input.ImageIDs
		snapshot.messages = append(snapshot.messages, ai.Text{Role: ai.RoleUser, Body: prompt})
		for index := range snapshot.replies {
			item := &snapshot.replies[index]
			item.resourceWorkspace = snapshot.worktreeID
			if chat.resources != nil && item.resourceWorkspace == "" && item.directory != "" {
				item.resourceWorkspace, err = resourceWorkspace(ctx, tx.reader.db, item.directory)
				if err != nil {
					return err
				}
			}
			item.dispatched = input.Dispatched
			mt := contract.Target{Owner: botID, Conversation: snapshot.conversation, Workspace: item.resourceWorkspace, Connection: item.resourceConnection}
			if owner.kind == bot.KindGroup {
				mt.Member = item.Speaker.ID
			}
			item.mcp = chatresources.Scope{Dispatched: input.Dispatched, Selection: input.MCPSelection, Target: mt, Turn: input.ID, Shortcut: !input.Dispatched && strings.HasPrefix(strings.TrimSpace(input.Text), chatresources.MCPPrefix)}
			if item.mcp.Enabled() {
				if item.model == nil || item.model.Mode() != ai.ModeACP || item.readOnlyWorkspace() {
					return bot.ErrInput
				}
				if err := tx.registerMCP(ctx, input.ID, mt, input.MCPSelection); err != nil {
					return err
				}
			}
			item.memoryTarget = memory.Target{Bot: botID, Directory: item.directory, Session: snapshot.conversation, Workspace: item.resourceWorkspace, Turn: item.ID, Connection: item.resourceConnection, Revision: item.connectionVersion, Disabled: !settings.Context || input.Dispatched}
			if input.SkillSelection != nil {
				t := contract.Target{Owner: botID, Conversation: snapshot.conversation, Workspace: item.resourceWorkspace, Connection: item.resourceConnection}
				if owner.kind == bot.KindGroup {
					t.Member = item.Speaker.ID
				}
				item.skill = chat.SkillCenter().AttemptFor(input.ID, t, input.SkillSelection)
				if item.skill != nil {
					item.skill.TextOnly = item.model == nil || item.model.Mode() != ai.ModeACP || item.readOnlyWorkspace()
					if err := tx.registerSkill(ctx, item.skill); err != nil {
						return fmt.Errorf("%w: 技能版本、范围或文件权限已变化，请重新选择", bot.ErrInput)
					}
				}
			}
			if _, ok := item.model.(ai.NativeModel); !ok {
				continue
			}
			item.native.ReplayContext = owner.kind == bot.KindGroup
			if settings.Context {
				item.native.Scope = ai.NativeScope("bot", snapshot.conversation, item.Speaker.ID,
					actors[index].connectionID, item.connectionVersion, item.revision, settings.Version, item.model.Mode())
				if item.model.Mode() == ai.ModeACP {
					// 权限和工作区绑定原生历史身份，避免相邻轮次借用前一轮的状态。
					item.native.Scope = ai.NativeScope(item.native.Scope, item.directory, input.Permissions[item.Speaker.ID])
				}
				if snapshot.worktreeID != "" {
					item.native.Scope = ai.NativeScope(item.native.Scope, snapshot.worktreeID)
				}
				if summary.Through > 0 {
					// 摘要更新后从当前公开上下文建立新线程，避免原生线程继续携带已压缩的旧历史。
					item.native.Scope = ai.NativeScope(item.native.Scope, summary.Through)
				}
				// 更换模型或要求独立的结果时，重放公开历史，避免旧原生线程沿用上一轮设置。
				if input.Runtime != nil || input.Preferences != nil || snapshot.resultRequested {
					item.native.ReplayContext = true
				}
				if input.Runtime != nil || input.Preferences != nil {
					item.native.Scope = ai.NativeScope(item.native.Scope, item.provider, input.Preferences)
				}
				if item.skill != nil {
					item.native.Scope = ai.NativeScope(item.native.Scope, item.skill.Ref)
				}
				canResume := owner.kind != bot.KindGroup || summary.Through == 0
				if canResume && input.RetryReplyID == "" && snapshot.quotedMessageID == "" && input.Runtime == nil && input.Preferences == nil && !snapshot.resultRequested {
					item.native.Resume, err = tx.previousNative(ctx, snapshot.conversation, item.Speaker.ID, item.native.Scope)
					if err != nil {
						return err
					}
				}
			}
		}
		if input.SkillSelection != nil {
			matched := 0
			for _, reply := range snapshot.replies {
				if reply.skill != nil {
					matched++
				}
			}
			if matched != len(input.SkillSelection.Items) {
				return bot.ErrInput
			}
		}
		// 全员人数由事务内的快照决定，连接超时也不能延长 SQLite 的会话占用。
		duration := time.Duration(0)
		for _, item := range snapshot.replies {
			if item.model != nil {
				duration += conversation.InteractiveTimeout(item.model.Mode()) + turnSettlement
			}
		}
		snapshot.deadline = time.Now().Add(max(duration, conversation.TurnTimeout+turnSettlement))
		if automatic {
			snapshot.deadline = snapshot.deadline.Add(groupWaitLimit)
		}
		if limit, ok := ctx.Deadline(); ok && limit.Before(snapshot.deadline) {
			snapshot.deadline = limit
		}
		directories := make([]conversation.WorkspaceTarget, 0, len(snapshot.replies))
		for _, reply := range snapshot.replies {
			if reply.model != nil && !reply.readOnlyWorkspace() {
				directories = append(directories, conversation.WorkspaceTarget{Directory: reply.directory, WorkspaceID: snapshot.worktreeID})
			}
		}
		snapshot.releaseWorkspaces, err = chat.budget.ReserveWorkspaces(conversation.WorkspaceBot, directories...)
		if err != nil {
			return err
		}
		snapshot.releaseTask, err = chat.budget.TryTaskWorkspace(snapshot.worktreeID)
		if err != nil {
			return err
		}
		return tx.persistChatStart(ctx, botID, input.ID, &snapshot, now, snapshot.deadline.Add(turnSettlement).UnixMilli())
	})
	if err != nil && snapshot.releaseTask != nil {
		snapshot.releaseTask()
	}
	if err != nil && snapshot.releaseWorkspaces != nil {
		snapshot.releaseWorkspaces()
	}
	return snapshot, err
}

// chatContext 拼接已按时间倒序读取的公开正文，群聊保留发言人。
func chatContext(previous []priorMessage, kind bot.Kind) []ai.Text {
	history := make([]ai.Text, 0, len(previous)+1)
	remaining := compaction.HistoryBudget
	for _, message := range previous {
		item := message.Text
		if kind == bot.KindGroup && item.Role == ai.RoleAssistant && message.speaker != "" {
			item.Body = "[" + message.speaker + "] " + item.Body
		}
		remaining -= len(item.Body)
		if remaining < 0 {
			break
		}
		history = append(history, item)
	}
	slices.Reverse(history)
	return history
}

// RunContextCompaction 启动本服务的摘要后台任务，关闭 SQLite 前由调用方取消并等待返回。
//
//	go chat.RunContextCompaction(serviceContext)
func (chat *ChatService) RunContextCompaction(ctx context.Context) { chat.compaction.Run(ctx) }

// SetTestingCollector 在接收请求前设置已提交消息的规则采集与运行提案入口。
func (chat *ChatService) SetTestingCollector(collect conversation.TestingCollector) {
	chat.testingCollector = collect
}

// SetChatResources 由 Go 启动时装配聊天可用的设置资源。
func (chat *ChatService) SetChatResources(resources *chatresources.Service) {
	chat.resources = resources
}

// captureTesting 在新用户输入持久化后登记。返回工作台回复时，本轮不再调用原生模型。
func (chat *ChatService) captureTesting(ctx context.Context, snapshot chatSnapshot, input TurnInput) string {
	if chat.testingCollector != nil && !input.SkillSelection.SelectedBuiltin() && input.RetryReplyID == "" && input.GroupSourceID == "" {
		return chat.testingCollector(ctx, snapshot.conversation, input.ID+":user", input.Text, snapshot.testingPrior)
	}
	return ""
}
