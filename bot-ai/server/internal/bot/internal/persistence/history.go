package persistence

// PublicContextHistory 只复用可放进普通历史的用户和已完成助手正文。
const PublicContextHistory = `FROM bot_messages m
	LEFT JOIN bot_chat_turns t ON t.assistant_id=m.id
	LEFT JOIN bot_chat_replies r ON r.id=m.id
	WHERE m.conversation_id=? AND m.del_flag='0' AND m.body<>'' AND m.role IN (?,?)
	AND coalesce(r.state,t.state,?)=?`
