import pytest

from analytics_service.api import APIError, Persona, PilotAuth
from analytics_service.config import AuthSettings

SUPER_ADMIN = "a0000000-0000-0000-0000-000000000002"
SESSION = "b0000000-0000-0000-0000-000000000001"


def auth_with(persona):
    auth = PilotAuth(
        AuthSettings(
            issuer="https://identity.example.test",
            public_key="test-key",
            identity_url="https://identity.example.test",
            pilot_ids=frozenset({"c0000000-0000-0000-0000-000000000003"}),
            session_origin="https://pbl.example.test",
            mode="pilot",
        )
    )
    auth.identity = lambda headers: persona
    return auth


def persona(grants):
    return Persona(
        principalId=SUPER_ADMIN,
        idpSubject="super-admin-subject",
        principalType="EMPLOYEE",
        provisioningStatus="ACTIVE",
        roles=[{"roleCode": "SUPER_ADMIN", "scopeType": "GLOBAL"}],
        permissions=["ANALYTICS_SUPPLY_VIEW"],
        permissionGrants=grants,
    )


def test_super_admin_global_grant_bypasses_pilot_allowlist():
    auth = auth_with(
        persona(
            [
                {
                    "permissionCode": "ANALYTICS_SUPPLY_VIEW",
                    "scopeType": "GLOBAL",
                    "scopeId": None,
                }
            ]
        )
    )
    assert (
        auth.authorize("", SESSION, permission="ANALYTICS_SUPPLY_VIEW") == SUPER_ADMIN
    )


def test_super_admin_without_global_grant_stays_forbidden_in_pilot():
    auth = auth_with(
        persona(
            [
                {
                    "permissionCode": "ANALYTICS_SUPPLY_VIEW",
                    "scopeType": "WAREHOUSE",
                    "scopeId": "WH-1",
                }
            ]
        )
    )
    with pytest.raises(APIError) as error:
        auth.authorize("", SESSION, permission="ANALYTICS_SUPPLY_VIEW")
    assert error.value.status == 403
