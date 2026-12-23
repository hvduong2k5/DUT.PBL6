# Keycloak mapper for the Audit read API

PostgREST reads the effective database role from the `pg_role` JWT claim
(`PGRST_JWT_ROLE_CLAIM_KEY=.pg_role`). Auditor users must receive
`pg_role=audit_reader`; the `audit_reader` role is read-only and the
`audit_authenticator` login role is allowed to `SET ROLE` it.

Configuration only, performed in the Keycloak admin console:

1. Create the user attribute used by the Auditor group.
   - Go to **Users** and open an Auditor account.
   - Open **Attributes**, add key `pg_role` with value `audit_reader`, and save.
   - Repeat for every member of the Auditor group (or keep the attribute in
     sync from identity-service provisioning). Do not set it on other users.
2. Add the mapper to the client used by the audit read API.
   - Go to **Clients**, select the audit/admin client, then
     **Client scopes** -> **<client>-dedicated** -> **Mappers**.
   - Click **Add mapper** -> **By configuration** -> **User Attribute**.
   - Name: `pg_role`.
   - User Attribute: `pg_role`.
   - Token Claim Name: `pg_role`.
   - Claim JSON Type: `String`.
   - Enable **Add to access token** (leave ID token optional).
   - Save.
3. Ensure the client audience matches PostgREST.
   - `PGRST_JWT_AUDIENCE=omama-api`; add an **Audience** mapper that puts
     `omama-api` into `aud` if the client does not already emit it.
4. Verify the token before deploying.
   - Request an access token for an Auditor account and decode it.
   - The payload must contain `"pg_role": "audit_reader"`.
   - A non-Auditor account must not contain the claim; PostgREST then fails
     closed (401/403) instead of falling back to a privileged role.

Notes:
- `audit_anon` is the PostgREST anonymous role and has zero privileges, so a
  missing `pg_role` claim can never read audit data.
- Rotating the Keycloak signing keys requires refreshing the JWKS value in
  `PGRST_JWT_SECRET` and restarting PostgREST.
