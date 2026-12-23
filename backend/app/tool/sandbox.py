"""沙箱工具:在资源受限的一次性 Docker 容器里运行任务代码。

适用场景:回测、批量计算、数据处理等重任务。安全策略全部为操作员固定项
(参考 tiny-agent-sandbox / OpenHands 的做法):镜像、挂载、网络、Docker
参数不允许模型选择,模型只能传业务参数(工作目录、命令、限额申请值);
限额申请值还会再过一层确定性代码校验,超出硬上限直接拒绝,不交给大模型判断。

资源硬隔离清单:
    --network none            断网,任务不允许访问外部服务
    --memory = --memory-swap  禁止 swap 续命,超限直接 OOM 杀容器
    --cpus                    CPU 核数上限
    --pids-limit 64           防止 fork 炸弹(注意该值含线程数)
    --read-only               容器根文件系统只读,仅工作目录与 /tmp 可写
    --cap-drop ALL            移除全部 Linux capabilities
    --security-opt no-new-privileges  禁止容器内提权
    --pull never              不允许模型触发镜像下载

超时处理:外层等待超时后执行 docker rm -f 删除容器本体,
而不是只杀 docker run 客户端进程(容器可能仍然存活)。

限制说明:本工具用于运行用户自己的任务代码,容器内保留默认用户以便
写入挂载目录;若未来要运行不可信的第三方代码,需追加非 root 用户、
用户命名空间映射或 gVisor runtime,不能直接沿用本工具。
"""

import asyncio
import json
import os
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from pydantic import BaseModel, Field

from app.core.logging import get_logger  # 内部:统一日志
from app.llm import LLMToolSpec          # 内部:模型工具 Schema

from .base import ToolServiceId, ToolSource  # 内部:工具注册元数据

logger = get_logger(__name__)

# ---------------------------------------------------------------------------
# 操作员固定策略(模型不可见、不可修改;环境变量仅限操作员在 .env 配置)
# ---------------------------------------------------------------------------

SANDBOX_IMAGE = os.environ.get("SANDBOX_DOCKER_IMAGE", "python:3.13-slim")
# 任务运行镜像;依赖(pandas 等)由操作员预装进镜像,模型无权指定

CONTAINER_WORK_MOUNT = "/work"
# 代码目录在容器内的固定挂载点

_MAX_MEMORY_GB = float(os.environ.get("SANDBOX_MAX_MEMORY_GB", "4"))
_MAX_CPU_CORES = float(os.environ.get("SANDBOX_MAX_CPU_CORES", "2"))
_MAX_TIMEOUT_MINUTES = int(os.environ.get("SANDBOX_MAX_TIMEOUT_MINUTES", "120"))
# 限额硬上限(操作员策略);模型申请值超过上限直接拒绝

_DEFAULT_MEMORY_GB = 1.0
_DEFAULT_CPU_CORES = 1.0
_DEFAULT_TIMEOUT_MINUTES = 30
# 模型未传参数时的默认限额

_PIDS_LIMIT = "64"
_TMPFS_SPEC = "/tmp:rw,noexec,nosuid,size=64m"
_MAX_OUTPUT_BYTES = 128 * 1024
_MAX_OUTPUT_TAIL_CHARS = 8000
_MAX_COMMAND_ITEMS = 12
_MAX_COMMAND_ITEM_CHARS = 256
_HISTORY_LIMIT = 20
# 其余固定策略:进程数上限、临时目录规格、输出截断上限、历史保留条数

_PROJECT_ROOT = Path(__file__).resolve().parents[3]
# 允许挂载的根:本仓库根目录;工作目录必须落在其中,防止挂载任意主机路径


class SandboxRunStatus(BaseModel):
    """一次沙箱任务的执行结果(回传给模型的文本即本结构的 JSON)。"""

    run_id:        str                       # 本次运行唯一标识
    status:        str                       # completed / timed_out / failed / docker_unavailable
    exit_code:     int | None = None         # 容器内进程退出码(未运行到退出时为 None)
    timed_out:     bool = False              # 是否因超时被强制删除容器
    output_truncated: bool = False           # 输出是否超过上限被截断
    duration_ms:   int | None = None         # 实际运行时长(毫秒)
    image:         str = SANDBOX_IMAGE       # 实际使用的镜像(固定策略回显)
    work_dir:      str = ""                  # 本次运行的工作目录
    stdout_tail:   str = ""                  # 标准输出末尾片段
    stderr_tail:   str = ""                  # 标准错误末尾片段
    detail:        str = ""                  # 失败原因或补充说明


class SandboxEnvStatus(BaseModel):
    """Docker 环境与镜像就绪状态,供模型在运行前自查。"""

    docker_available: bool                   # docker 命令是否可用
    image_present:    bool                   # 沙箱镜像是否已在本地
    image:            str = SANDBOX_IMAGE    # 沙箱镜像名(固定策略回显)
    detail:           str = ""               # 不可用原因说明


class _RunArguments(BaseModel):
    """sandbox_run 工具的入参模型,承载校验逻辑。"""

    work_dir:        str                     # 任务代码目录(绝对路径,须在项目根内)
    command:         list[str]               # 容器内执行的 argv(不经 shell)
    memory_gb:       float = Field(default=_DEFAULT_MEMORY_GB, ge=0.25)
    cpu:             float = Field(default=_DEFAULT_CPU_CORES, ge=0.25)
    timeout_minutes: int = Field(default=_DEFAULT_TIMEOUT_MINUTES, ge=1)

    def validate_policy(self) -> str:
        """确定性校验:返回空串表示通过,否则返回拒绝原因。"""
        if len(self.command) == 0 or len(self.command) > _MAX_COMMAND_ITEMS:
            return f"command 需要 1-{_MAX_COMMAND_ITEMS} 个元素"
        if any(len(item) > _MAX_COMMAND_ITEM_CHARS for item in self.command):
            return f"command 单个元素不得超过 {_MAX_COMMAND_ITEM_CHARS} 字符"
        if self.memory_gb > _MAX_MEMORY_GB:
            return f"memory_gb={self.memory_gb} 超过硬上限 {_MAX_MEMORY_GB}"
        if self.cpu > _MAX_CPU_CORES:
            return f"cpu={self.cpu} 超过硬上限 {_MAX_CPU_CORES}"
        if self.timeout_minutes > _MAX_TIMEOUT_MINUTES:
            return f"timeout_minutes={self.timeout_minutes} 超过硬上限 {_MAX_TIMEOUT_MINUTES}"
        work = Path(self.work_dir).expanduser().resolve()
        root = _PROJECT_ROOT.resolve()
        if not work.is_dir():
            return f"work_dir 不存在或不是目录: {self.work_dir}"
        if not work.is_relative_to(root):
            return f"work_dir 必须位于项目目录内: {root}"
        return ""


# ---------------------------------------------------------------------------
# 运行历史(进程内,用于 sandbox_history 工具回查)
# ---------------------------------------------------------------------------

_RUN_HISTORY: list[SandboxRunStatus] = []


def _remember(result: SandboxRunStatus) -> None:
    """记录运行结果到进程内历史,超过上限时丢弃最旧的。"""
    _RUN_HISTORY.insert(0, result)
    del _RUN_HISTORY[_HISTORY_LIMIT:]


# ---------------------------------------------------------------------------
# Docker 执行
# ---------------------------------------------------------------------------

def _build_docker_command(args: _RunArguments) -> list[str]:
    """按固定安全策略拼装 docker run 命令;策略项不可由参数注入。"""
    memory_gb = min(args.memory_gb, _MAX_MEMORY_GB)
    cpu = min(args.cpu, _MAX_CPU_CORES)
    return [
        "docker", "run",
        "--rm",                                   # 运行结束自动删除容器
        "--pull", "never",                        # 禁止触发镜像下载
        "--name", f"assistant-sandbox-{uuid.uuid4().hex[:10]}",
        "--network", "none",                      # 断网
        "--memory", f"{memory_gb:g}g",
        "--memory-swap", f"{memory_gb:g}g",       # 与 memory 相等 → 禁 swap
        "--cpus", f"{cpu:g}",
        "--pids-limit", _PIDS_LIMIT,
        "--read-only",                            # 根文件系统只读
        "--tmpfs", _TMPFS_SPEC,                   # 有限可写临时目录
        "--cap-drop", "ALL",
        "--security-opt", "no-new-privileges",
        "-v", f"{args.work_dir}:{CONTAINER_WORK_MOUNT}:rw",
        "-w", CONTAINER_WORK_MOUNT,
        SANDBOX_IMAGE,
        *args.command,
    ]


async def _read_capped(stream: asyncio.StreamReader) -> tuple[str, bool]:
    """读取输出流,超出上限后继续读取但丢弃内容,返回(末尾文本, 是否截断)。"""
    chunks: list[bytes] = []
    size = 0
    truncated = False
    while True:
        chunk = await stream.read(8192)
        if not chunk:
            break
        size += len(chunk)
        if size <= _MAX_OUTPUT_BYTES:
            chunks.append(chunk)
        else:
            truncated = True
    text = b"".join(chunks).decode("utf-8", errors="replace")
    return text[-_MAX_OUTPUT_TAIL_CHARS:], truncated


async def _docker_available() -> tuple[bool, str]:
    """探测 docker 是否可用,返回(是否可用, 说明)。"""
    try:
        proc = await asyncio.create_subprocess_exec(
            "docker", "version", "--format", "{{.Server.Version}}",
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        _, stderr = await asyncio.wait_for(proc.communicate(), timeout=15)
    except FileNotFoundError:
        return False, "docker 命令不存在,请安装 Docker Desktop 或启动 docker 服务"
    except asyncio.TimeoutError:
        return False, "docker 命令 15 秒内无响应,docker 服务可能未启动"
    if proc.returncode != 0:
        return False, f"docker 服务不可用: {stderr.decode('utf-8', errors='replace')[:500]}"
    return True, ""


async def _image_present() -> bool:
    """检查沙箱镜像是否已在本地(--pull never 模式下缺失会直接失败)。"""
    try:
        proc = await asyncio.create_subprocess_exec(
            "docker", "image", "inspect", SANDBOX_IMAGE,
            stdout=asyncio.subprocess.DEVNULL,
            stderr=asyncio.subprocess.DEVNULL,
        )
        await asyncio.wait_for(proc.wait(), timeout=15)
    except (FileNotFoundError, asyncio.TimeoutError):
        return False
    return proc.returncode == 0


async def _remove_container(name: str) -> None:
    """强制删除指定容器;超时清理必须删容器本体而非仅客户端进程。"""
    try:
        proc = await asyncio.create_subprocess_exec(
            "docker", "rm", "-f", name,
            stdout=asyncio.subprocess.DEVNULL,
            stderr=asyncio.subprocess.DEVNULL,
        )
        await asyncio.wait_for(proc.wait(), timeout=15)
    except (FileNotFoundError, asyncio.TimeoutError):
        logger.warning("删除沙箱容器失败: %s", name)


async def _run_in_sandbox(args: _RunArguments) -> SandboxRunStatus:
    """执行一次受限沙箱任务:校验 → 起容器 → 限时等待 → 结构化结果。"""
    run_id = f"sbx-{datetime.now(timezone.utc).strftime('%Y%m%d%H%M%S')}-{uuid.uuid4().hex[:6]}"
    result = SandboxRunStatus(run_id=run_id, status="failed", work_dir=args.work_dir)

    reason = args.validate_policy()
    if reason:
        result.detail = f"参数被安全策略拒绝: {reason}"
        return result

    available, detail = await _docker_available()
    if not available:
        result.status = "docker_unavailable"
        result.detail = detail
        return result
    if not await _image_present():
        result.status = "docker_unavailable"
        result.detail = f"镜像不存在,请先由操作员执行: docker pull {SANDBOX_IMAGE}"
        return result

    command = _build_docker_command(args)
    container_name = command[command.index("--name") + 1]
    logger.info("沙箱任务启动 %s: work_dir=%s command=%s memory=%sG cpu=%s timeout=%smin",
                run_id, args.work_dir, args.command, args.memory_gb, args.cpu, args.timeout_minutes)
    started = asyncio.get_event_loop().time()
    timed_out = False
    stdout_tail = stderr_tail = ""
    truncated = False
    exit_code: int | None = None
    try:
        proc = await asyncio.create_subprocess_exec(
            *command,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
        seconds = args.timeout_minutes * 60
        stdout_task = asyncio.create_task(_read_capped(proc.stdout))  # type: ignore[arg-type]
        stderr_task = asyncio.create_task(_read_capped(proc.stderr))  # type: ignore[arg-type]
        wait_task = asyncio.create_task(proc.wait())
        done, pending = await asyncio.wait(
            {wait_task, stdout_task, stderr_task},
            timeout=seconds,
            return_when=asyncio.ALL_COMPLETED,
        )
        if len(done) < 3:
            timed_out = True
            for task in pending:
                task.cancel()
            await _remove_container(container_name)
        else:
            stdout_tail, stdout_cut = stdout_task.result()
            stderr_tail, stderr_cut = stderr_task.result()
            truncated = stdout_cut or stderr_cut
            exit_code = wait_task.result()
    except FileNotFoundError:
        result.status = "docker_unavailable"
        result.detail = "docker 命令不存在"
        result.duration_ms = int((asyncio.get_event_loop().time() - started) * 1000)
        return result

    duration = int((asyncio.get_event_loop().time() - started) * 1000)
    result.duration_ms = duration
    result.timed_out = timed_out
    result.output_truncated = truncated
    result.exit_code = exit_code
    result.stdout_tail = stdout_tail
    result.stderr_tail = stderr_tail
    result.status = "timed_out" if timed_out else ("completed" if exit_code == 0 else "failed")
    if timed_out:
        result.detail = f"超过 {args.timeout_minutes} 分钟限制,容器已被强制删除"
    logger.info("沙箱任务结束 %s: status=%s exit_code=%s duration=%sms truncated=%s",
                run_id, result.status, exit_code, duration, truncated)
    return result


# ---------------------------------------------------------------------------
# 工具声明与 handler(签名按 ToolDefinition 约定:dict → JSON 文本)
# ---------------------------------------------------------------------------

SANDBOX_RUN_SPEC = LLMToolSpec(
    name="sandbox_run",
    description=(
        "在资源受限的一次性 Docker 容器里运行任务代码(回测、批量计算、数据处理等)。"
        "容器断网,内存/CPU/进程数/时长均有硬上限,不会影响主服务。只可运行本项目"
        "目录内的代码;镜像与安全策略固定,无法指定 docker 参数。调用前可先用 "
        "sandbox_status 确认环境就绪。"
    ),
    parameters={
        "type": "object",
        "properties": {
            "work_dir": {
                "type": "string",
                "description": "任务代码所在目录的绝对路径,必须位于本项目目录内",
            },
            "command": {
                "type": "array",
                "items": {"type": "string"},
                "description": (
                    "容器内执行的命令及参数(argv 列表,不经 shell 解析),"
                    "例如 [\"python\", \"backtest/run.py\", \"--days\", \"30\"]"
                ),
            },
            "memory_gb": {
                "type": "number",
                "description": "申请的内存上限(GB),默认 1,硬上限由服务端控制",
            },
            "cpu": {
                "type": "number",
                "description": "申请的 CPU 核数上限,默认 1,硬上限由服务端控制",
            },
            "timeout_minutes": {
                "type": "integer",
                "description": "运行时长上限(分钟),默认 30,超时容器被强制删除",
            },
        },
        "required": ["work_dir", "command"],
    },
)


SANDBOX_STATUS_SPEC = LLMToolSpec(
    name="sandbox_status",
    description=(
        "查询沙箱环境是否就绪:docker 是否可用、任务镜像是否已拉取。"
        "运行任务前建议先调用确认,镜像缺失时提示用户由操作员拉取。"
    ),
    parameters={"type": "object", "properties": {}},
)


SANDBOX_HISTORY_SPEC = LLMToolSpec(
    name="sandbox_history",
    description="查看最近若干次沙箱任务的结果摘要(状态、退出码、耗时、是否截断)。",
    parameters={
        "type": "object",
        "properties": {
            "limit": {
                "type": "integer",
                "description": "返回条数,默认 5,最大 20",
            },
        },
    },
)


async def sandbox_run(arguments: dict[str, Any]) -> str:
    """sandbox_run handler:解析入参 → 执行 → 记录历史 → 返回 JSON。"""
    try:
        args = _RunArguments(**arguments)
    except Exception as exc:
        return json.dumps({"status": "failed", "detail": f"参数格式错误: {exc}"}, ensure_ascii=False)
    result = await _run_in_sandbox(args)
    _remember(result)
    return result.model_dump_json()


async def sandbox_status(_arguments: dict[str, Any]) -> str:
    """sandbox_status handler:docker 与镜像就绪状态。"""
    available, detail = await _docker_available()
    image_ok = await _image_present() if available else False
    status = SandboxEnvStatus(docker_available=available, image_present=image_ok, detail=detail)
    return status.model_dump_json()


async def sandbox_history(arguments: dict[str, Any]) -> str:
    """sandbox_history handler:返回进程内历史结果摘要。"""
    limit = arguments.get("limit", 5)
    limit = min(max(int(limit), 1), _HISTORY_LIMIT) if isinstance(limit, int) else 5
    items = [_RUN_HISTORY[i].model_dump() for i in range(min(limit, len(_RUN_HISTORY)))]
    return json.dumps({"total": len(_RUN_HISTORY), "runs": items}, ensure_ascii=False)


def register() -> None:
    """注册沙箱工具(由 app.tool 包统一调用)。"""
    from .base import ToolDefinition, register_tool  # 内部:工具定义与注册表

    register_tool(ToolDefinition(
        spec=SANDBOX_RUN_SPEC,
        handler=sandbox_run,
        title="沙箱任务",
        summary="在断网且内存/CPU/时长受限的一次性容器里运行任务代码",
        source=ToolSource.LOCAL,
        service=ToolServiceId.SANDBOX,
    ))
    register_tool(ToolDefinition(
        spec=SANDBOX_STATUS_SPEC,
        handler=sandbox_status,
        title="沙箱状态",
        summary="检查 docker 与沙箱镜像是否就绪",
        source=ToolSource.LOCAL,
        service=ToolServiceId.SANDBOX,
    ))
    register_tool(ToolDefinition(
        spec=SANDBOX_HISTORY_SPEC,
        handler=sandbox_history,
        title="沙箱历史",
        summary="查看最近沙箱任务结果摘要",
        source=ToolSource.LOCAL,
        service=ToolServiceId.SANDBOX,
    ))
