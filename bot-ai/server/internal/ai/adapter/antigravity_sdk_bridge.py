"""以 Go 管理的进程执行 Google 官方 SDK 的原生问答与续接。"""

import asyncio
import json
import os
import sys
import threading
import uuid

from google.antigravity import Agent, LocalAgentConfig, hooks, policy, types
from google.antigravity.models import DEFAULT_MODEL

# stdout 仅承载受控桥接事件，库日志留在被 Go 丢弃的 stderr。
OUTPUT = sys.stdout
sys.stdout = sys.stderr


def emit(kind, **fields):
    """只向 Go 发出本轮公开正文、交互或终态。"""
    print(json.dumps({"kind": kind, **fields}), file=OUTPUT, flush=True)


def read_commands(loop, inbox):
    """用有界原始管道读取有限事件，避免退出时等待 stdin 缓冲锁。"""
    buffer = bytearray()
    try:
        while block := os.read(0, 8192):
            buffer.extend(block)
            while (end := buffer.find(b"\n")) >= 0:
                if end > 512 * 1024:
                    raise ValueError("frame")
                value = json.loads(buffer[:end])
                del buffer[:end + 1]
                asyncio.run_coroutine_threadsafe(inbox.put(value), loop).result()
            if len(buffer) > 512 * 1024:
                raise ValueError("frame")
    except (ValueError, OSError, RuntimeError):
        pass
    if not loop.is_closed():
        asyncio.run_coroutine_threadsafe(inbox.put(None), loop)


def model_target(request):
    """把自定义模型和等级传给官方 SDK，沿用所选本机认证环境。"""
    model = request["model"] or None
    if not request["effort"]:
        return model
    options = types.GeminiModelOptions(thinking_level=types.ThinkingLevel(request["effort"]))
    vertex = any(os.getenv(key, "").lower() in ("true", "1") for key in (
        "GOOGLE_GENAI_USE_VERTEXAI", "GOOGLE_GENAI_USE_ENTERPRISE"
    ))
    endpoint = types.VertexEndpoint(
        project=os.getenv("GOOGLE_CLOUD_PROJECT"),
        location=os.getenv("GOOGLE_CLOUD_LOCATION"),
        options=options,
    ) if vertex else types.GeminiAPIEndpoint(options=options)
    return types.ModelTarget(name=model or DEFAULT_MODEL, endpoint=endpoint)


async def execute(request, inbox):
    """等待同一会话的用户问答，以及应在本轮后提交的一条指令。"""
    directory = os.getcwd()
    resume = request.get("resume")
    interactive = request.get("interactive") is True
    persistent = request.get("persistent") is True
    asked = {}
    choices = {}
    queued = None
    accepting = False
    cancelled = False
    conversation = None

    @hooks.pre_tool_call_decide
    async def remember(tool):
        """保留 SDK 原始多选标志以兼容旧 hook 投影。"""
        entries = tool.args.get("questions") if tool.name == "ask_question" else None
        for entry in entries[:10] if isinstance(entries, list) else []:
            if isinstance(entry, dict) and isinstance(entry.get("question"), str):
                if len(choices) < 40:
                    choices[entry["question"]] = entry.get("is_multi_select") is True
        return types.HookResult()

    @hooks.on_interaction
    async def question(spec):
        """使用官方选项 ID 完成源会话的结构化问答。"""
        if len(spec.questions) > 10:
            return types.QuestionHookResult(responses=[], cancelled=True)
        responses = []
        for entry in spec.questions:
            if not interactive or cancelled or asked:
                return types.QuestionHookResult(responses=[], cancelled=True)
            identity = str(uuid.uuid4())
            future = asyncio.get_running_loop().create_future()
            asked[identity] = future
            emit("question", id=identity, question={
                "prompt": entry.question, "options": [{"label": option.text} for option in entry.options],
                "multiple": choices.pop(entry.question, False) or entry.is_multi_select,
                "other": True, "sensitive": False,
            })
            try:
                answer = await future
            finally:
                asked.pop(identity, None)
            if cancelled:
                return types.QuestionHookResult(responses=[], cancelled=True)
            responses.append(types.QuestionResponse(
                selected_option_ids=[entry.options[index].id for index in answer.get("selected", [])],
                freeform_response=answer.get("text", ""),
                skipped=answer.get("cancel", False),
            ))
        return types.QuestionHookResult(responses=responses)

    async def control():
        """把 Go 传递的答复和排队指令关联到当前 SDK 会话。"""
        nonlocal accepting, cancelled, queued
        while True:
            event = await inbox.get()
            if event is None:
                cancelled, accepting, queued = True, False, None
                for answer in asked.values():
                    if not answer.done():
                        answer.set_result({})
                if conversation is not None:
                    await conversation.cancel()
                return
            if event.get("kind") == "answer":
                answer = asked.get(event.get("id"))
                if answer is not None and not answer.done():
                    answer.set_result(event.get("answer", {}))
            elif event.get("kind") == "steer":
                if not accepting or queued is not None or cancelled:
                    emit("steered", accepted=False)
                else:
                    queued = event["text"]

    enabled = [types.BuiltinTools.ASK_QUESTION] if interactive else []
    policies = [policy.allow("ask_question"), policy.deny_all()] if interactive else [policy.deny_all()]
    config = LocalAgentConfig(
        workspaces=[directory],
        app_data_dir=directory,
        save_dir=directory,
        conversation_id=resume or (str(uuid.uuid4()) if persistent else None),
        session_continuation_mode=types.SessionContinuationMode.RESUME if resume else types.SessionContinuationMode.CREATE_ONLY,
        model=model_target(request),
        system_instructions=request.get("instructions") or None,
        hooks=[remember, question] if interactive else [],
        capabilities=types.CapabilitiesConfig(
            enabled_tools=enabled, enable_subagents=False, agent_behavior=types.AgentBehavior.INTERACTIVE,
        ),
        policies=policies,
    )
    listener = asyncio.create_task(control())
    try:
        async with Agent(config) as agent:
            conversation = agent.conversation
            identity = agent.conversation_id
            if identity and resume and resume != identity:
                raise ValueError("session")
            if identity:
                emit("session", session=identity)
            text = request["prompt"]
            appended = False
            while text and not cancelled:
                response = await agent.chat(text)
                if appended:
                    emit("steered", accepted=True)
                    emit("text", text="\n\n")
                if interactive and not accepting:
                    accepting = True
                    emit("ready")
                async for token in response:
                    emit("text", text=token)
                if response.stop_reason not in (None, types.StopReason.UNSPECIFIED):
                    raise RuntimeError("turn")
                confirmed = agent.conversation_id
                if not confirmed or (resume and confirmed != resume) or (identity and confirmed != identity):
                    raise ValueError("session")
                if not identity:
                    identity = confirmed
                    emit("session", session=identity)
                text, queued = queued, None
                appended = True
            accepting = False
            if cancelled:
                raise RuntimeError("cancelled")
        emit("complete", session=identity)
    finally:
        listener.cancel()
        await asyncio.gather(listener, return_exceptions=True)


async def main():
    """只由 Go 建立一次原生轮次，后续输入经有界队列处理。"""
    inbox = asyncio.Queue(maxsize=8)
    thread = threading.Thread(target=read_commands, args=(asyncio.get_running_loop(), inbox), daemon=True)
    thread.start()
    request = await inbox.get()
    if not isinstance(request, dict):
        raise ValueError("request")
    await execute(request, inbox)


if __name__ == "__main__":
    try:
        asyncio.run(main())
    except Exception:
        emit("failed")
