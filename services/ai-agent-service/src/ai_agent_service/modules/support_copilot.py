"""Staff-only draft generation. No ticket mutation or customer chat registration."""

import asyncio
from dataclasses import dataclass
from datetime import datetime
from uuid import UUID

import httpx
import jwt

from ..providers.llm import GenerationConfig, LLMProvider, LLMRequest, Message, ToolSpec

REQUIRED = frozenset(
    {"TICKET_QUEUE_VIEW#GLOBAL", "TICKET_CONVERSATION_VIEW#GLOBAL", "TICKET_REPLY#GLOBAL"}
)
# The model can select approved wording only. It never receives the conversation,
# ticket metadata, private notes, identity or attachments.
TOPICS = {
    "SHIPPING": "việc giao hàng",
    "ORDER": "đơn hàng",
    "PAYMENT": "việc thanh toán",
    "PRODUCT_QUALITY": "chất lượng sản phẩm",
    "RETURN_REFUND": "yêu cầu đổi trả hoặc hoàn tiền",
    "ACCOUNT": "tài khoản",
    "OTHER": "yêu cầu hỗ trợ",
}
DETAILS = {
    "SHIPPING": "Bạn cho biết lần gần nhất bạn nhận được cập nhật giao hàng là khi nào nhé.",
    "ORDER": "Bạn cho biết bước nào khi đặt hàng cần được hỗ trợ nhé.",
    "PAYMENT": "Bạn vui lòng cho biết thời điểm thanh toán và phương thức đã chọn. Bạn đừng gửi mã OTP hoặc thông tin thẻ.",
    "PRODUCT_QUALITY": "Bạn mô tả giúp mình tình trạng sản phẩm khi nhận hàng nhé.",
    "RETURN_REFUND": "Bạn cho biết sản phẩm cần hỗ trợ và lý do muốn đổi trả nhé.",
    "ACCOUNT": "Bạn cho biết bước nào gặp lỗi nhé. Bạn đừng gửi mật khẩu hoặc mã OTP.",
    "OTHER": "Bạn mô tả thêm vấn đề cần hỗ trợ giúp mình nhé.",
}


@dataclass(frozen=True)
class Draft:
    ticket_id: UUID
    revision: int
    content: str
    needs_review: bool = True


async def draft_reply(
    identity: httpx.AsyncClient,
    model: LLMProvider,
    *,
    ticket_id: UUID,
    revision: int,
    bearer: str,
    keys: jwt.PyJWKClient,
    issuer: str,
    audience: str,
) -> Draft:
    """Use the configured staff verifier and Identity relay with the same caller token."""
    if not issuer or not audience or not bearer or len(bearer) > 16384:
        raise PermissionError("staff_auth_required")
    try:
        key = await asyncio.to_thread(keys.get_signing_key_from_jwt, bearer)
        claims = jwt.decode(
            bearer,
            key.key,
            algorithms=["RS256"],
            audience=audience,
            issuer=issuer,
            options={"require": ["exp", "iat", "sub", "user_id"]},
        )
        employee_id = UUID(str(claims["user_id"]))
    except (jwt.PyJWTError, ValueError) as exc:
        raise PermissionError("staff_auth_required") from exc
    grants = claims.get("permission_grants")
    if (
        claims.get("principal_type") != "EMPLOYEE"
        or claims.get("typ") != "Bearer"
        or claims.get("service")
        or not isinstance(grants, list)
        or not all(isinstance(g, str) for g in grants)
        or not REQUIRED.issubset(grants)
    ):
        raise PermissionError("staff_permissions_required")
    headers = {"Authorization": f"Bearer {bearer}"}

    async def read(path):
        response = await identity.get(path, headers=headers, timeout=2, follow_redirects=False)
        response.raise_for_status()
        result = response.json()
        return result.get("data", result)

    actor = await read("/api/v1/users/me")
    permissions = actor.get("permissions")
    if not isinstance(permissions, list) or not all(
        g.split("#")[0] in permissions for g in REQUIRED
    ):
        raise PermissionError("staff_permissions_required")
    if (
        actor.get("principalType") != "EMPLOYEE"
        or actor.get("provisioningStatus") != "ACTIVE"
        or actor.get("principalId") != str(employee_id)
        or actor.get("idpSubject") != claims["sub"]
    ):
        raise PermissionError("active_staff_required")
    ticket = await read(f"/api/v1/admin/care-api/tickets/{UUID(str(ticket_id))}")
    if ticket.get("assigned_staff_id") != str(employee_id) or ticket.get("id") != str(ticket_id):
        raise PermissionError("assignment_required")
    if ticket.get("version") != revision or ticket.get("status") != "IN_PROGRESS":
        raise ValueError("ticket_changed")
    topic = ticket.get("category")
    messages = ticket.get("messages") or []
    if topic not in TOPICS or not messages:
        raise ValueError("missing_ticket_context")
    latest = max(messages, key=lambda m: datetime.fromisoformat(m["created_at"]))
    if latest.get("sender_type") != "CUSTOMER" or latest.get("direction") != "INBOUND":
        raise ValueError("no_pending_question")
    options = {"review": "Mình sẽ kiểm tra thông tin và phản hồi ngay trong cuộc trò chuyện này."}
    if not ticket.get("order_id") and topic in {"ORDER", "SHIPPING", "PAYMENT", "RETURN_REFUND"}:
        options["reference"] = "Bạn cho mình xin mã đơn hàng cần hỗ trợ nhé."
    if not latest.get("file_ids"):
        options["details"] = DETAILS[topic]
    response = await asyncio.wait_for(
        model.generate(
            LLMRequest(
                system_prompt="Chọn đúng một bước hỗ trợ phù hợp bằng công cụ select_reply. Không viết nội dung tự do.",
                messages=[Message(role="user", content=f"Chủ đề {topic}. Các lựa chọn {options}")],
                tools=[
                    ToolSpec(
                        "select_reply",
                        "Select a reply for staff review",
                        {
                            "type": "object",
                            "required": ["choice"],
                            "additionalProperties": False,
                            "properties": {"choice": {"type": "string", "enum": list(options)}},
                        },
                    )
                ],
                config=GenerationConfig(temperature=0, max_tokens=96),
            )
        ),
        timeout=6,
    )
    if len(response.tool_calls) != 1 or response.tool_calls[0].name != "select_reply":
        raise ValueError("invalid_reply_plan")
    args = response.tool_calls[0].arguments
    if (
        set(args) != {"choice"}
        or not isinstance(args["choice"], str)
        or args["choice"] not in options
    ):
        raise ValueError("invalid_reply_plan")
    return Draft(
        ticket_id, revision, f"Cảm ơn bạn đã liên hệ về {TOPICS[topic]}. {options[args['choice']]}"
    )
