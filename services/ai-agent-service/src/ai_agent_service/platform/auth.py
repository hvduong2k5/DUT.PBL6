"""Customer identity for the AI service.

Guests get an anonymous session. Logged-in customers are verified with the
same RS256/JWKS pattern Order and Profile use; personalization additionally
requires the customer's recorded consent (see conversations store).
"""
from __future__ import annotations

import logging
from dataclasses import dataclass

import httpx
import jwt
from jwt import PyJWKClient

from ..config import Settings

log = logging.getLogger(__name__)


class AuthError(Exception):
    def __init__(self, code: str, status_code: int = 401):
        super().__init__(code)
        self.code = code
        self.status_code = status_code


@dataclass
class Principal:
    customer_id: str | None  # None for guests
    is_guest: bool


class CustomerVerifier:
    def __init__(self, settings: Settings):
        self.settings = settings
        self._jwks: PyJWKClient | None = None
        self._identity = (
            httpx.Client(base_url=settings.identity_base_url.rstrip("/"), timeout=1.8)
            if settings.identity_base_url
            else None
        )

    def _client(self) -> PyJWKClient:
        if not self.settings.jwks_url:
            raise AuthError("auth_not_configured")
        if self._jwks is None:
            self._jwks = PyJWKClient(self.settings.jwks_url, timeout=2)
        return self._jwks

    def close(self) -> None:
        if self._identity is not None:
            self._identity.close()

    def verify(self, token: str) -> Principal:
        try:
            signing_key = self._client().get_signing_key_from_jwt(token)
            claims = jwt.decode(
                token,
                signing_key.key,
                algorithms=["RS256"],
                audience=self.settings.jwt_audience or None,
                issuer=self.settings.jwt_issuer or None,
                options={"require": ["exp", "sub"]},
            )
        except AuthError:
            raise
        except jwt.PyJWTError as exc:
            log.warning("ai auth: jwt verification failed: %s", exc.__class__.__name__)
            raise AuthError("invalid_token") from exc
        customer_id = claims.get("user_id")
        if claims.get("service"):
            raise AuthError("customer_access_forbidden", 403)
        if claims.get("principal_type") == "EMPLOYEE":
            # Staff browsing the storefront use the shopping assistant as
            # guests: the signature is verified above, but no customer
            # identity, personalization or history attaches to an employee
            # token. Rejecting it outright broke the embedded chat for
            # every signed-in employee (403 customer_access_forbidden).
            return Principal(customer_id=None, is_guest=True)
        if self.settings.identity_base_url:
            customer_id = self._verify_customer_state(token, claims, str(customer_id) if customer_id else None)
        if not customer_id:
            log.warning("ai auth: missing customer_id claim and no identity lookup configured")
            raise AuthError("invalid_token")
        return Principal(customer_id=str(customer_id), is_guest=False)

    def _verify_customer_state(self, token: str, claims: dict, token_customer_id: str | None) -> str:
        try:
            if self._identity is None:
                raise AuthError("auth_not_configured")
            response = self._identity.get(
                "/api/v1/users/me",
                headers={"Authorization": f"Bearer {token}"},
            )
        except httpx.HTTPError as exc:
            raise AuthError("auth_not_configured") from exc
        if response.status_code == 403:
            raise AuthError("customer_access_forbidden", 403)
        if response.status_code != 200:
            log.warning("ai auth: identity /users/me returned status=%s", response.status_code)
            raise AuthError("invalid_token")
        try:
            envelope = response.json()
        except ValueError as exc:
            raise AuthError("invalid_token") from exc
        data = envelope.get("data", envelope) if isinstance(envelope, dict) else {}
        if data.get("principalType") != "CUSTOMER" or data.get("provisioningStatus") != "ACTIVE":
            raise AuthError("customer_access_forbidden", 403)
        principal_id = str(data.get("principalId", ""))
        idp_subject = str(data.get("idpSubject", ""))
        token_subject = str(claims.get("sub", ""))
        if not principal_id or not idp_subject or idp_subject != token_subject:
            log.warning("ai auth: identity subject/principal mismatch")
            raise AuthError("invalid_token")
        if token_customer_id and principal_id != token_customer_id:
            log.warning("ai auth: token user_id does not match identity principalId")
            raise AuthError("invalid_token")
        return principal_id


def authenticate(authorization: str | None, settings: Settings) -> Principal:
    """Resolve the caller: Bearer JWT -> customer (employee tokens degrade
    to guest); no header -> guest."""
    if authorization:
        if not authorization.startswith("Bearer "):
            raise AuthError("invalid_token")
        return CustomerVerifier(settings).verify(authorization[7:])
    return Principal(customer_id=None, is_guest=True)
