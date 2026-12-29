import asyncio
import logging
import re
import time
from datetime import UTC, date, datetime, timedelta
from threading import Lock
from uuid import UUID, uuid4

import httpx
import jwt
import psycopg
from clickhouse_connect.driver.exceptions import ClickHouseError
from fastapi import FastAPI, Request
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse, Response
from prometheus_client import CONTENT_TYPE_LATEST, generate_latest
from pydantic import BaseModel, ValidationError
from starlette.exceptions import HTTPException

from . import audit, db, report, snapshots, supply
from .config import JWT_CLOCK_SKEW_SECONDS, AuthSettings, Settings, setting
from .metrics import QUERY_SECONDS
from .migrate import clickhouse

log = logging.getLogger(__name__)
PREFIX = "/api/v1/admin/analytics"
BACKEND_ERRORS = (psycopg.Error, ClickHouseError, OSError, db.Conflict)
DATE_PATTERN = re.compile(r"[0-9]{4}-[0-9]{2}-[0-9]{2}")
READINESS_TIMEOUT_SECONDS = 2
UNAVAILABLE_CODE = "ANALYTICS_TEMPORARILY_UNAVAILABLE"


class APIError(Exception):
    def __init__(self, status, code, message, retry_after=None):
        self.status = status
        self.code = code
        self.message = message
        self.retry_after = retry_after


def unavailable():
    return APIError(503, UNAVAILABLE_CODE, "Dashboard tạm thời gián đoạn.")


def unauthenticated():
    return APIError(401, "UNAUTHENTICATED", "Cần token nhân viên hợp lệ.")


def forbidden():
    return APIError(403, "FORBIDDEN", "Tài khoản chưa được cấp quyền Dashboard.")


class Role(BaseModel):
    roleCode: str
    scopeType: str


class Grant(BaseModel):
    permissionCode: str
    scopeType: str
    scopeId: str | None = None


class Persona(BaseModel):
    principalId: str
    idpSubject: str
    principalType: str
    provisioningStatus: str
    roles: list[Role]
    permissions: list[str] = []
    permissionGrants: list[Grant] = []


class IdentityResponse(BaseModel):
    success: bool
    data: Persona


class PilotAuth:
    def __init__(self, settings: AuthSettings):
        self.settings = settings
        self.client = httpx.Client(timeout=2, follow_redirects=False)

    def authorize(self, header, session_cookie=None, permission=None):
        if permission not in ("ANALYTICS_DASHBOARD_VIEW", "ANALYTICS_SUPPLY_VIEW"):
            raise ValueError("Admin permission must be explicit")
        if not header and self.settings.session_origin and session_cookie:
            try:
                if str(UUID(session_cookie)) != session_cookie:
                    raise ValueError
            except (ValueError, AttributeError) as exc:
                raise unauthenticated() from exc
            persona = self.identity(
                {
                    "Cookie": f"OMAMA_SESSION={session_cookie}",
                    "Origin": self.settings.session_origin,
                }
            )
            # A GLOBAL grant from Identity is authoritative in either mode:
            # SUPER_ADMIN resolves the full catalogue (including this
            # permission) but is neither the legacy ADMIN role nor a pilot
            # allowlist entry, and a stale token must not hide a fresh grant.
            if self.settings.mode == "scoped" or self.has_global_grant(persona, permission):
                return self.scoped(persona, permission, persona.permissionGrants)
            if not {"INVENTORY_MANAGEMENT_VIEW", "BATCH_VIEW"}.issubset(persona.permissions):
                raise forbidden()
            return self.pilot(persona)
        if not header.startswith("Bearer ") or len(header) > 16384:
            raise unauthenticated()
        try:
            claims = jwt.decode(
                header.removeprefix("Bearer "),
                self.settings.public_key,
                algorithms=["RS256"],
                issuer=self.settings.issuer,
                audience=self.settings.audience,
                leeway=JWT_CLOCK_SKEW_SECONDS,
                options={"require": ["exp", "iss", "sub", "aud"]},
            )
            if claims.get("service"):
                raise unauthenticated()
            actor = str(UUID(claims.get("user_id", "")))
        except (jwt.PyJWTError, ValueError, TypeError, AttributeError) as exc:
            raise unauthenticated() from exc
        persona = self.identity({"Authorization": header})
        if persona.principalId != actor or persona.idpSubject != claims["sub"]:
            raise forbidden()
        if self.settings.mode == "scoped" or self.has_global_grant(persona, permission):
            grants = persona.permissionGrants or claims.get("permission_grants")
            return self.scoped(persona, permission, grants)
        if actor not in self.settings.pilot_ids:
            raise forbidden()
        return self.pilot(persona)

    @staticmethod
    def has_global_grant(persona, permission):
        return any(
            grant.permissionCode == permission
            and grant.scopeType == "GLOBAL"
            and grant.scopeId in (None, "")
            for grant in persona.permissionGrants
        )

    def scoped(self, persona, permission, grants):
        if persona.principalType != "EMPLOYEE" or persona.provisioningStatus != "ACTIVE":
            raise forbidden()
        if not isinstance(grants, list) or len(grants) > 512:
            raise forbidden()
        if grants and isinstance(grants[0], Grant):
            allowed = any(
                grant.permissionCode == permission
                and grant.scopeType == "GLOBAL"
                and grant.scopeId in (None, "")
                for grant in grants
            )
        else:
            allowed = all(isinstance(grant, str) for grant in grants) and (
                permission + "#GLOBAL" in grants
            )
        if not allowed:
            raise forbidden()
        return persona.principalId

    def identity(self, headers):
        try:
            with self.client.stream(
                "GET",
                self.settings.identity_url.rstrip("/") + "/api/v1/users/me",
                headers=headers,
            ) as response:
                if response.status_code == 401:
                    raise unauthenticated()
                if response.status_code == 403:
                    raise forbidden()
                if response.status_code != 200:
                    raise unavailable()
                content = bytearray()
                for chunk in response.iter_bytes():
                    content.extend(chunk)
                    if len(content) > 1_048_576:
                        raise unavailable()
                envelope = IdentityResponse.model_validate_json(content)
        except (httpx.HTTPError, ValidationError) as exc:
            raise unavailable() from exc
        if not envelope.success:
            raise unavailable()
        return envelope.data

    def pilot(self, persona):
        if (
            persona.principalId not in self.settings.pilot_ids
            or persona.principalType != "EMPLOYEE"
            or persona.provisioningStatus != "ACTIVE"
            or not any(
                role.roleCode in ("ADMIN", "SUPER_ADMIN") and role.scopeType == "GLOBAL"
                for role in persona.roles
            )
        ):
            raise forbidden()
        return persona.principalId


class RateLimit:
    def __init__(self):
        self.entries = {}
        self.lock = Lock()

    def admit(self, actor):
        now = int(time.monotonic())
        with self.lock:
            ends, count = self.entries.get(actor, (now + 60, 0))
            if now >= ends:
                ends, count = now + 60, 0
            if count >= 60:
                raise APIError(429, "RATE_LIMITED", "Đã vượt giới hạn truy vấn.", ends - now)
            self.entries[actor] = (ends, count + 1)


def date_range(start, end, compare=False):
    try:
        if not DATE_PATTERN.fullmatch(start) or not DATE_PATTERN.fullmatch(end):
            raise ValueError
        lower, upper = date.fromisoformat(start), date.fromisoformat(end)
        length = upper - lower
        if not 1 <= length.days <= 90:
            raise ValueError
        if compare:
            lower - length
    except (ValueError, OverflowError) as exc:
        raise APIError(400, "INVALID_DATE_RANGE", "Kỳ phải có từ 1 đến 90 ngày.") from exc
    return lower, upper


def create_app(settings=None, auth=None):
    settings = settings or Settings.load()
    auth = auth or PilotAuth(AuthSettings.load())
    app = FastAPI(docs_url=None, redoc_url=None, openapi_url=None)
    freshness = timedelta(seconds=settings.freshness_seconds)
    limiter = RateLimit()
    if setting("REC_ENABLED") == "1":
        from .recommendation.api import mount

        mount(app)

    @app.middleware("http")
    async def headers(request, call_next):
        request.state.request_id = str(uuid4())
        started = time.monotonic()
        response = await call_next(request)
        response.headers["X-Request-ID"] = request.state.request_id
        if request.url.path.startswith(PREFIX):
            response.headers["Cache-Control"] = "private, no-store"
            QUERY_SECONDS.observe(time.monotonic() - started)
            log.info(
                "dashboard status=%s request_id=%s", response.status_code, request.state.request_id
            )
        return response

    @app.exception_handler(APIError)
    async def api_error(request, error):
        headers = {}
        if error.retry_after:
            headers["Retry-After"] = str(error.retry_after)
        if error.status == 401:
            headers["WWW-Authenticate"] = "Bearer"
        return JSONResponse(
            status_code=error.status,
            headers=headers,
            content={
                "code": error.code,
                "message": error.message,
                "requestId": request.state.request_id,
            },
        )

    @app.exception_handler(RequestValidationError)
    async def invalid_query(request, error):
        date_missing = any(item["loc"][-1] in ("from", "to") for item in error.errors())
        code = "INVALID_DATE_RANGE" if date_missing else "INVALID_QUERY"
        return await api_error(
            request, APIError(400, code, "Thiếu tham số hoặc tham số không hợp lệ.")
        )

    @app.exception_handler(HTTPException)
    async def http_error(request, error):
        if request.url.path.startswith(PREFIX):
            return await api_error(
                request, APIError(error.status_code, "INVALID_QUERY", "Route không hợp lệ.")
            )
        return JSONResponse(status_code=error.status_code, content={"detail": error.detail})

    def authorize(request, *, permission, allow_session=False):
        actor = auth.authorize(
            request.headers.get("Authorization", ""),
            request.cookies.get("OMAMA_SESSION") if allow_session else None,
            permission,
        )
        limiter.admit(actor)
        return actor

    def record_access(request, actor, action, **details):
        """Audits a sensitive dashboard/report read, failing closed on error."""
        entry = audit.Entry(
            entity_type="ANALYTICS_SCOPE",
            entity_id=settings.scope,
            actor_id=actor,
            action=action,
            request_id=getattr(request.state, "request_id", ""),
            details={key: value for key, value in details.items() if value is not None},
        )
        try:
            with db.connect(settings) as conn:
                audit.record(conn, entry)
        except BACKEND_ERRORS as exc:
            log.warning("Audit write failure: %s", type(exc).__name__)
            raise unavailable() from exc

    def load(start, end, snapshot_id=None):
        try:
            with db.connect(settings) as conn:
                snapshot = db.get_generation(conn, settings.scope, settings.pipeline, snapshot_id)
            if snapshot is None:
                if snapshot_id:
                    raise APIError(
                        404, "SNAPSHOT_NOT_FOUND", "Tải lại Dashboard để lấy snapshot mới."
                    )
                raise unavailable()
            client = clickhouse(settings)
            try:
                approved = [
                    day
                    for text in snapshot["coverage"]["days"]
                    if start <= (day := date.fromisoformat(text)) < end
                ]
                if approved:
                    counts = snapshots.read_daily(
                        client,
                        snapshot["generation_id"],
                        min(approved),
                        max(approved) + report.DAY,
                    )
                    for day in approved:
                        expected = snapshot["coverage"]["days"][day.isoformat()].get("counts")
                        if expected is None or any(
                            counts.get((day, milestone), 0) != count
                            for milestone, count in expected.items()
                        ):
                            raise db.Conflict("Rollup differs from the certified counts")
                else:
                    counts = {}
            finally:
                client.close()
        except BACKEND_ERRORS as exc:
            log.warning("Serving store failure: %s", type(exc).__name__)
            raise unavailable() from exc
        return snapshot, counts

    @app.get("/livez")
    def live():
        return {"status": "ok"}

    def supply_ready():
        with db.connect(settings) as conn:
            conn.execute("SELECT 1 FROM supply_export LIMIT 1")
        return True

    def dashboard_ready():
        with db.connect(settings) as conn:
            generation = db.get_generation(conn, settings.scope, settings.pipeline)
        if generation is None:
            return False
        client = clickhouse(settings)
        try:
            client.query("SELECT 1 FROM analytics_db.order_milestone_daily LIMIT 1")
        finally:
            client.close()
        return True

    async def capability_status(enabled, probe):
        if not enabled:
            return "disabled"
        try:
            healthy = await asyncio.wait_for(
                asyncio.to_thread(probe), timeout=READINESS_TIMEOUT_SECONDS
            )
        except BACKEND_ERRORS:
            return "not_ready"
        return "ready" if healthy else "not_ready"

    @app.get("/readyz")
    async def ready(request: Request):
        supply_status, dashboard_status = await asyncio.gather(
            capability_status(settings.supply_enabled, supply_ready),
            capability_status(bool(settings.clickhouse_host), dashboard_ready),
        )
        capabilities = {"supply": supply_status, "dashboard": dashboard_status}
        states = capabilities.values()
        if "ready" in states:
            status = "degraded" if "not_ready" in states else "ready"
            return {"status": status, "capabilities": capabilities}
        return JSONResponse(
            status_code=503,
            content={
                "status": "not_ready",
                "capabilities": capabilities,
                "code": UNAVAILABLE_CODE,
                "message": "Analytics chưa sẵn sàng.",
                "requestId": request.state.request_id,
            },
        )

    @app.get("/metrics")
    def metrics():
        return Response(generate_latest(), media_type=CONTENT_TYPE_LATEST)

    @app.get(PREFIX + "/dashboard")
    def dashboard(request: Request):
        actor = authorize(
            request,
            permission="ANALYTICS_DASHBOARD_VIEW",
            allow_session=auth.settings.mode == "scoped",
        )
        args = request.query_params
        compare = args.get("comparison")
        if compare not in (None, "previous_period"):
            raise APIError(400, "INVALID_QUERY", "Kỳ so sánh không hợp lệ.")
        start, end = date_range(args.get("from", ""), args.get("to", ""), compare)
        snapshot, counts = load(start - (end - start) if compare else start, end)
        record_access(
            request,
            actor,
            "ANALYTICS_DASHBOARD_VIEWED",
            from_date=str(start),
            to_date=str(end),
            comparison=compare,
        )
        return report.dashboard(snapshot, start, end, compare, counts, datetime.now(UTC), freshness)

    @app.get(PREFIX + "/metrics/{metric_id}/series")
    def series(request: Request, metric_id: str):
        actor = authorize(
            request,
            permission="ANALYTICS_DASHBOARD_VIEW",
            allow_session=auth.settings.mode == "scoped",
        )
        args = request.query_params
        if metric_id not in snapshots.ORDER_METRICS:
            raise APIError(400, "INVALID_QUERY", "Metric không hỗ trợ chuỗi ngày.")
        try:
            snapshot_id = UUID(args.get("snapshotId", ""))
        except ValueError as exc:
            raise APIError(400, "INVALID_QUERY", "snapshotId không hợp lệ.") from exc
        start, end = date_range(args.get("from", ""), args.get("to", ""))
        snapshot, counts = load(start, end, snapshot_id)
        record_access(
            request,
            actor,
            "ANALYTICS_METRIC_SERIES_VIEWED",
            metric_id=metric_id,
            snapshot_id=str(snapshot_id),
            from_date=str(start),
            to_date=str(end),
        )
        return report.series(snapshot, metric_id, start, end, counts, datetime.now(UTC), freshness)

    if settings.supply_enabled:

        def supply_warehouse(request):
            warehouse = request.query_params.get("warehouseId", "")
            if not re.fullmatch(supply.CODE_PATTERN, warehouse):
                raise APIError(400, "INVALID_QUERY", "Cần mã kho hợp lệ.")
            return warehouse

        def supply_scope(request):
            warehouse = supply_warehouse(request)
            sku = request.query_params.get("skuCode", "")
            if not re.fullmatch(supply.CODE_PATTERN, sku):
                raise APIError(400, "INVALID_QUERY", "Cần mã SKU hợp lệ.")
            return sku, warehouse

        def supply_horizon(request):
            raw = request.query_params.get("horizonDays", "30")
            if not re.fullmatch(r"[0-9]{1,2}", raw) or not 1 <= int(raw) <= 90:
                raise APIError(400, "INVALID_QUERY", "Horizon phải có từ 1 đến 90 ngày.")
            return int(raw)

        @app.get(PREFIX + "/supply/workbench")
        def workbench(request: Request):
            actor = authorize(request, permission="ANALYTICS_SUPPLY_VIEW", allow_session=True)
            warehouse = supply_warehouse(request)
            args = request.query_params
            start, end = date_range(args.get("from", ""), args.get("to", ""))
            horizon = supply_horizon(request)
            try:
                with db.connect(settings) as conn:
                    conn.execute("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY")
                    result = supply.workbench(
                        conn,
                        settings,
                        warehouse,
                        start,
                        end,
                        horizon,
                        datetime.now(UTC),
                        freshness,
                    )
            except BACKEND_ERRORS as exc:
                raise unavailable() from exc
            record_access(
                request,
                actor,
                "ANALYTICS_SUPPLY_WORKBENCH_VIEWED",
                warehouse_id=warehouse,
                from_date=str(start),
                to_date=str(end),
                horizon_days=horizon,
            )
            return result

        @app.get(PREFIX + "/supply/velocity")
        def velocity(request: Request):
            actor = authorize(request, permission="ANALYTICS_SUPPLY_VIEW", allow_session=True)
            sku, warehouse = supply_scope(request)
            args = request.query_params
            compare = args.get("comparison")
            if compare not in (None, "previous_period"):
                raise APIError(400, "INVALID_QUERY", "Kỳ so sánh không hợp lệ.")
            start, end = date_range(args.get("from", ""), args.get("to", ""), compare)
            previous = start - (end - start) if compare else start
            try:
                with db.connect(settings) as conn:
                    rows = supply.read_days(conn, settings, sku, warehouse, previous, end)
            except BACKEND_ERRORS as exc:
                raise unavailable() from exc
            result = supply.velocity(rows, start, end)
            if compare:
                prior = supply.velocity(rows, previous, start)
                result["comparison"] = prior
                result["netUnitsChange"] = (
                    result["netUnits"] - prior["netUnits"]
                    if result["status"] == prior["status"] == "READY"
                    else None
                )
            record_access(
                request,
                actor,
                "ANALYTICS_SUPPLY_VELOCITY_VIEWED",
                sku_code=sku,
                warehouse_id=warehouse,
                from_date=str(start),
                to_date=str(end),
                comparison=compare,
            )
            return {
                "skuCode": sku,
                "warehouseId": warehouse,
                "timeZone": "Asia/Ho_Chi_Minh",
                "definitionVersion": supply.VERSION,
                **result,
            }

        @app.get(PREFIX + "/supply/expiry-risk")
        def expiry_risk(request: Request):
            actor = authorize(request, permission="ANALYTICS_SUPPLY_VIEW", allow_session=True)
            sku, warehouse = supply_scope(request)
            horizon = supply_horizon(request)
            try:
                with db.connect(settings) as conn:
                    conn.execute("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY")
                    snapshot = supply.read_batches(conn, settings, sku, warehouse)
                    rows = {}
                    if snapshot:
                        day = snapshot["business_date"]
                        rows = supply.read_days(
                            conn,
                            settings,
                            sku,
                            warehouse,
                            day - supply.BASELINE_DAYS * report.DAY,
                            day,
                        )
            except BACKEND_ERRORS as exc:
                raise unavailable() from exc
            record_access(
                request,
                actor,
                "ANALYTICS_SUPPLY_EXPIRY_RISK_VIEWED",
                sku_code=sku,
                warehouse_id=warehouse,
                horizon_days=horizon,
            )
            return {
                "skuCode": sku,
                "warehouseId": warehouse,
                "timeZone": "Asia/Ho_Chi_Minh",
                "horizonDays": horizon,
                "definitionVersion": supply.VERSION,
                **supply.expiry_risk(snapshot, rows, horizon, datetime.now(UTC), freshness),
            }

    return app
