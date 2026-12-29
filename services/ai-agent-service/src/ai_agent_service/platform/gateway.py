"""Tool Execution Gateway — the single mandatory path for every tool call.

Order of control: registry allowlist -> customer requirement -> argument
schema validation -> timeout -> execution -> result validation -> audit.
The LLM never calls HTTP or a database directly.
"""
from __future__ import annotations

import asyncio
import inspect
import time
from collections.abc import Awaitable, Callable
from dataclasses import dataclass

import httpx
from pydantic import BaseModel, ValidationError

from ..observability import TOOL_CALLS, TOOL_SECONDS


class ToolError(Exception):
    def __init__(self, code: str, message: str = ""):
        super().__init__(message or code)
        self.code = code


@dataclass
class ToolContext:
    customer_id: str | None = None  # None for guests
    run_id: str | None = None
    authorization: str | None = None  # caller's Bearer header, forwarded to owned-data APIs
    # Request-local input and projections. Never include chat text in tool audit args.
    question: str = ""
    allowed_tools: frozenset[str] | None = None
    catalog_items: list[dict] | None = None
    current_stock: dict[str, int] | None = None
    profile_id: str | None = None
    selected_order: str = ""
    verified_order: dict | None = None
    compare: bool = False
    product_mode: str = ""
    product_refs: tuple = ()


Handler = Callable[[ToolContext, BaseModel], Awaitable[dict]]


@dataclass
class Tool:
    name: str
    description: str
    args_model: type[BaseModel]
    handler: Handler
    requires_customer: bool = False


class ToolRegistry:
    def __init__(self):
        self._tools: dict[str, Tool] = {}

    def register(self, tool: Tool) -> None:
        self._tools[tool.name] = tool

    def get(self, name: str) -> Tool | None:
        return self._tools.get(name)

    def names(self) -> list[str]:
        return sorted(self._tools)


class ToolGateway:
    def __init__(
        self,
        registry: ToolRegistry,
        timeout_seconds: float = 2.0,
        recorder: Callable[[dict], None | Awaitable[None]] | None = None,
    ):
        self.registry = registry
        self.timeout_seconds = timeout_seconds
        self.recorder = recorder

    async def execute(self, name: str, arguments: dict, ctx: ToolContext) -> dict:
        started = time.monotonic()
        status = "ok"
        try:
            tool = self.registry.get(name)
            if tool is None or (ctx.allowed_tools is not None and name not in ctx.allowed_tools):
                raise ToolError("tool_not_allowed", f"tool is not registered: {name}")
            if tool.requires_customer and not ctx.customer_id:
                raise ToolError("customer_required", f"tool {name} requires a logged-in customer")
            try:
                args = tool.args_model.model_validate(arguments or {})
            except ValidationError as exc:
                raise ToolError("invalid_arguments", str(exc)) from exc
            try:
                result = await asyncio.wait_for(
                    tool.handler(ctx, args), timeout=self.timeout_seconds
                )
            except httpx.HTTPStatusError as exc:
                code = "upstream_unavailable" if exc.response.status_code >= 500 else "upstream_rejected"
                raise ToolError(code) from exc
            except (TimeoutError, httpx.TransportError) as exc:
                raise ToolError("tool_timeout", f"tool {name} exceeded timeout") from exc
            if not isinstance(result, dict):
                raise ToolError("invalid_tool_result", f"tool {name} must return an object")
            return result
        except ToolError as exc:
            status = exc.code
            raise
        except Exception:
            status = "error"
            raise
        finally:
            latency = time.monotonic() - started
            TOOL_CALLS.labels(tool=name, result=status).inc()
            TOOL_SECONDS.labels(tool=name).observe(latency)
            if self.recorder is not None:
                recorded = self.recorder(
                    {
                        "run_id": ctx.run_id,
                        "tool_name": name,
                        "args": arguments,
                        "status": status,
                        "latency_ms": int(latency * 1000),
                    }
                )
                if inspect.isawaitable(recorded):
                    await recorded
