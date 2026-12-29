import time

import jwt as pyjwt
import pytest
from cryptography.hazmat.primitives.asymmetric import rsa

from ai_agent_service.config import Settings
from ai_agent_service.platform.auth import AuthError, CustomerVerifier, authenticate


def test_guest_without_header():
    principal = authenticate(None, Settings())
    assert principal.is_guest and principal.customer_id is None


def test_bearer_without_jwks_configured():
    with pytest.raises(AuthError) as exc:
        authenticate("Bearer abc", Settings())
    assert exc.value.code == "auth_not_configured"


def test_malformed_authorization_header():
    with pytest.raises(AuthError) as exc:
        authenticate("Token abc", Settings())
    assert exc.value.code == "invalid_token"


class _FakeKey:
    def __init__(self, key):
        self.key = key


class _FakeJwksClient:
    def __init__(self, public_key):
        self.public_key = public_key

    def get_signing_key_from_jwt(self, token):
        return _FakeKey(self.public_key)


def test_verify_extracts_user_id_claim():
    private_key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    settings = Settings(
        jwks_url="https://issuer.example/jwks", jwt_audience="ai-agent", jwt_issuer="iss"
    )
    verifier = CustomerVerifier(settings)
    verifier._jwks = _FakeJwksClient(private_key.public_key())
    token = pyjwt.encode(
        {
            "sub": "kc-subject-1",
            "user_id": "cust-42",
            "exp": int(time.time()) + 600,
            "aud": "ai-agent",
            "iss": "iss",
        },
        private_key,
        algorithm="RS256",
    )
    principal = verifier.verify(token)
    assert principal.customer_id == "cust-42"
    assert principal.is_guest is False


def _verifier_with_key():
    private_key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    settings = Settings(
        jwks_url="https://issuer.example/jwks", jwt_audience="ai-agent", jwt_issuer="iss"
    )
    verifier = CustomerVerifier(settings)
    verifier._jwks = _FakeJwksClient(private_key.public_key())
    return verifier, private_key


def _encode(private_key, claims):
    return pyjwt.encode(
        {
            "sub": "kc-subject-1",
            "exp": int(time.time()) + 600,
            "aud": "ai-agent",
            "iss": "iss",
            **claims,
        },
        private_key,
        algorithm="RS256",
    )


def test_verify_employee_token_degrades_to_guest():
    verifier, private_key = _verifier_with_key()
    token = _encode(
        private_key,
        {
            "user_id": "staff-42",
            "principal_type": "EMPLOYEE",
            "permission_grants": ["PRODUCT_VIEW#GLOBAL"],
        },
    )
    principal = verifier.verify(token)
    assert principal.is_guest and principal.customer_id is None


def test_verify_customer_token_with_grants_is_not_forbidden():
    verifier, private_key = _verifier_with_key()
    token = _encode(
        private_key,
        {
            "user_id": "cust-42",
            "principal_type": "CUSTOMER",
            "permission_grants": ["ORDER_CREATE#GLOBAL"],
        },
    )
    principal = verifier.verify(token)
    assert principal.customer_id == "cust-42"
    assert principal.is_guest is False


class _FakeResponse:
    def __init__(self, status_code, payload):
        self.status_code = status_code
        self._payload = payload

    def json(self):
        return self._payload


class _FakeIdentityClient:
    def __init__(self, response):
        self.response = response
        self.calls = []

    def get(self, url, headers=None):
        self.calls.append((url, headers))
        return self.response


def test_verify_customer_without_user_id_claim_uses_identity_profile():
    private_key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    settings = Settings(
        jwks_url="https://issuer.example/jwks",
        jwt_audience="ai-agent",
        jwt_issuer="iss",
        identity_base_url="http://identity.test",
    )
    verifier = CustomerVerifier(settings)
    verifier._jwks = _FakeJwksClient(private_key.public_key())
    verifier._identity = _FakeIdentityClient(
        _FakeResponse(200, {"data": {"principalId": "cust-42", "principalType": "CUSTOMER", "provisioningStatus": "ACTIVE", "idpSubject": "kc-subject-1"}})
    )
    token = _encode(private_key, {"principal_type": "CUSTOMER"})
    principal = verifier.verify(token)
    assert principal.customer_id == "cust-42"
    assert principal.is_guest is False


def test_verify_rejects_token_without_user_id():
    private_key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    settings = Settings(jwks_url="https://issuer.example/jwks")
    verifier = CustomerVerifier(settings)
    verifier._jwks = _FakeJwksClient(private_key.public_key())
    token = pyjwt.encode(
        {"sub": "svc", "exp": int(time.time()) + 600}, private_key, algorithm="RS256"
    )
    with pytest.raises(AuthError) as exc:
        verifier.verify(token)
    assert exc.value.code == "invalid_token"
