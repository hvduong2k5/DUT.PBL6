package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import jakarta.servlet.http.HttpServletRequest;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.dao.DataAccessException;
import org.springframework.http.ResponseEntity;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RestController;

import java.io.IOException;
import java.net.URI;
import java.net.URLDecoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletionStage;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Flow;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/** Employee cookie-to-bearer relay. Care owns assignment and transition rules. */
@RestController
@RequiredArgsConstructor
@Slf4j
public class AdminCareApiProxyController {
    private final IdentityPrincipalMapper principals;
    @Value("${app.care-api.enabled:false}") private boolean enabled;
    @Value("${app.care-api.staff-returns-enabled:false}") private boolean staffReturnsEnabled;
    @Value("${app.care-api.staff-intake-cancellations-enabled:false}") private boolean staffIntakeCancellationsEnabled;
    @Value("${app.care-api.staff-pickup-recovery-enabled:false}") private boolean staffPickupRecoveryEnabled;
    @Value("${app.care-api.staff-inspection-requests-enabled:false}") private boolean staffInspectionRequestsEnabled;
    @Value("${app.care-api.staff-custody-read-enabled:false}") private boolean staffCustodyReadEnabled;
    @Value("${app.care-api.staff-examination-read-enabled:false}") private boolean staffExaminationReadEnabled;
    @Value("${app.care-api.staff-disposal-read-enabled:false}") private boolean staffDisposalReadEnabled;
    @Value("${app.care-api.staff-refund-read-enabled:false}") private boolean staffRefundReadEnabled;
    @Value("${app.care-api.url:}") private String upstreamUrl;
    @Value("${app.care-api.allow-insecure-http:false}") private boolean allowInsecureHttp;
    private static final String PREFIX = "/api/v1/admin/care-api";
    @Value("${app.return-goods-api.warehouse-id:}") private String replacementWarehouse;
    private static final String RETURNS_PREFIX = "/api/v1/admin/care-returns-api";
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private final ObjectMapper json = new ObjectMapper();
    private final HttpClient client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3))
            .followRedirects(HttpClient.Redirect.NEVER).build();

    @PreAuthorize("hasAnyAuthority('TICKET_QUEUE_VIEW','TICKET_CONVERSATION_VIEW','TICKET_CLAIM','TICKET_NOTE_WRITE','TICKET_REPLY','TICKET_TRANSITION')")
    @RequestMapping(value = PREFIX + "/**", method = {RequestMethod.GET, RequestMethod.POST})
    public ResponseEntity<byte[]> forward(@AuthenticationPrincipal Jwt jwt, HttpServletRequest request) throws IOException {
        return forwardScoped(jwt, request, false);
    }

    @PreAuthorize("hasAnyAuthority('RETURN_CASE_VIEW','RETURN_CASE_REVIEW','RETURN_CASE_DECIDE','RETURN_REPLACEMENT_ISSUE')")
    @RequestMapping(value = RETURNS_PREFIX + "/**", method = {RequestMethod.GET, RequestMethod.POST})
    public ResponseEntity<byte[]> forwardReturns(@AuthenticationPrincipal Jwt jwt, HttpServletRequest request) throws IOException {
        return forwardScoped(jwt, request, true);
    }

    private ResponseEntity<byte[]> forwardScoped(Jwt jwt, HttpServletRequest request, boolean returns) throws IOException {
        if (!enabled || returns && !staffReturnsEnabled) return error(404, "NOT_FOUND");
        if (jwt == null || jwt.getIssuer() == null) return error(401, "UNAUTHENTICATED");
        boolean examinationRoute = returns && request.getRequestURI().matches(RETURNS_PREFIX + "/cases/" + ID + "/(?:examination|disposal|refund)");
        IdentityPrincipalRow principal;
        try { principal = principals.findByIssuerAndSubject(jwt.getIssuer().toString(), jwt.getSubject()); }
        catch (DataAccessException ex) { if (examinationRoute) return error(503,"CARE_IDENTITY_UNAVAILABLE"); throw ex; }
        if (!"EMPLOYEE".equals(jwt.getClaimAsString("principal_type")) || principal == null
                || !"EMPLOYEE".equals(principal.getPrincipalType()) || !"ACTIVE".equals(principal.getProvisioningStatus())
                || !principal.getPrincipalId().toString().equals(jwt.getClaimAsString("user_id"))) return error(403, "FORBIDDEN");
        String uri = request.getRequestURI();
        String prefix = returns ? RETURNS_PREFIX : PREFIX;
        if (!uri.startsWith(prefix + "/")) return error(404, "NOT_FOUND");
        String path = uri.substring(prefix.length() + 1);
        String method = request.getMethod();
        boolean intake = returns && path.startsWith("intakes/");
        boolean pickup = returns && path.matches("cases/" + ID + "/pickup-recovery(?:/retry)?");
        boolean inspection = returns && path.matches("cases/" + ID + "/inspection-request");
        boolean custody = returns && path.matches("cases/" + ID + "/custody");
        boolean examination = returns && path.matches("cases/" + ID + "/examination");
        boolean disposal = returns && path.matches("cases/" + ID + "/disposal");
        if (examination && !staffExaminationReadEnabled) return error(404, "NOT_FOUND");
        if (disposal && !staffDisposalReadEnabled) return error(404, "NOT_FOUND");
        boolean refund = returns && path.matches("cases/" + ID + "/refund");
        if (refund && !staffRefundReadEnabled) return error(404, "NOT_FOUND");
        if (custody && !staffCustodyReadEnabled) return error(404, "NOT_FOUND");
        if (inspection && !staffInspectionRequestsEnabled) return error(404, "NOT_FOUND");
        if (pickup && !staffPickupRecoveryEnabled) return error(404, "NOT_FOUND");
        if (intake && !staffIntakeCancellationsEnabled) return error(404, "NOT_FOUND");
        if (!(returns ? allowedReturnRoute(method, path) : allowedRoute(method, path))) return error(404, "NOT_FOUND");
        boolean replacement = returns && (path.equals("replacements") || path.endsWith("/replacement"));
        if (replacement) {
            Object raw = jwt.getClaims().get("permission_grants");
            if (replacementWarehouse == null || !replacementWarehouse.matches(ID))
                return error(503, "REPLACEMENT_WAREHOUSE_NOT_CONFIGURED");
            if (!(raw instanceof List<?> grants)
                    || !(grants.contains("RETURN_REPLACEMENT_ISSUE#GLOBAL")
                    || grants.contains("RETURN_REPLACEMENT_ISSUE#WAREHOUSE#" + replacementWarehouse))) return error(403, "FORBIDDEN");
            if (request.getQueryString() != null) return error(400, "INVALID_QUERY");
        } else if (returns ? !hasGrant(jwt, "RETURN_CASE_VIEW") : !permitted(jwt, method, path)) return error(403, "FORBIDDEN");
        if ((examination || disposal || refund) && (request.getInputStream().readNBytes(1).length > 0
                || request.getQueryString() != null || !Collections.list(request.getHeaders("Idempotency-Key")).isEmpty())) return error(400, "INVALID_ARGUMENT");
        if (returns && path.contains("/evidence/") && !hasGrant(jwt, "RETURN_EVIDENCE_VIEW")) return error(403, "FORBIDDEN");
        if (intake && method.equals("POST") && !hasGrant(jwt, "RETURN_CASE_REVIEW")) return error(403, "FORBIDDEN");
        if (pickup && method.equals("POST") && !hasGrant(jwt, "RETURN_CASE_DECIDE")) return error(403, "FORBIDDEN");
        if (inspection && method.equals("POST") && !hasGrant(jwt, "RETURN_CASE_REVIEW")) return error(403, "FORBIDDEN");
        if ((inspection || custody) && method.equals("GET") && request.getInputStream().readNBytes(1).length > 0) return error(400, "INVALID_ARGUMENT");
        if (pickup && method.equals("GET") && request.getInputStream().readNBytes(1).length > 0) return error(400, "INVALID_ARGUMENT");
        String query = request.getQueryString();
        if ((inspection || custody) && query != null) return error(400, "INVALID_QUERY");
        if (!(returns ? allowedReturnQuery(path, query) : allowedQuery(path, query)) || (!method.equals("GET") && query != null && !query.isEmpty())) return error(400, "INVALID_QUERY");
        URI base;
        try {
            base = URI.create(upstreamUrl == null ? "" : upstreamUrl);
            if (base.getHost() == null || base.getRawUserInfo() != null || base.getRawQuery() != null || base.getRawFragment() != null
                    || !(base.getRawPath().isEmpty() || base.getRawPath().equals("/"))
                    || !("https".equals(base.getScheme()) || allowInsecureHttp && "http".equals(base.getScheme()))) throw new IllegalArgumentException();
        } catch (IllegalArgumentException ex) { return error(503, "CARE_UPSTREAM_UNAVAILABLE"); }
        byte[] body = new byte[0];
        String inspectionDecision = null;
        String key = request.getHeader("Idempotency-Key");
        if (!method.equals("GET")) {
            if (key == null || !key.matches("[!-~]{16,128}") || Collections.list(request.getHeaders("Idempotency-Key")).size() != 1) return error(400, "IDEMPOTENCY_KEY_REQUIRED");
            String contentType = request.getContentType();
            if (inspection && Collections.list(request.getHeaders("Content-Type")).size() != 1) return error(415, "UNSUPPORTED_MEDIA_TYPE");
            if (contentType == null || !contentType.split(";", 2)[0].trim().equals("application/json")) return error(415, "UNSUPPORTED_MEDIA_TYPE");
            body = request.getInputStream().readNBytes(65537);
            if (body.length > 65536) return error(413, "REQUEST_TOO_LARGE");
            if (inspection && body.length > 2048) return error(413, "REQUEST_TOO_LARGE");
            if ((intake || pickup) && body.length > 8192) return error(413, "REQUEST_TOO_LARGE");
            try {
                JsonNode parsed = returns ? json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                        .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(body) : json.readTree(body);
                if (parsed == null || !parsed.isObject() || returns && !(replacement ? parsed.size() == 1 && Set.of("PACK","DISPATCH").contains(parsed.path("action").asText()) : inspection ? validInspectionCommand(parsed) : intake || pickup ? validIntakeCommand(parsed, pickup || path.endsWith("/retry")) : validReturnAction(parsed))) return error(400, "INVALID_ARGUMENT");
                if (inspection) inspectionDecision = parsed.path("decision_id").asText();
                if (pickup && parsed.path("expected_revision").intValue() == Integer.MAX_VALUE) return error(400, "INVALID_ARGUMENT");
                if (returns && !replacement && !intake && !pickup && !inspection && !permittedReturnAction(jwt, parsed)) return error(403, "FORBIDDEN");
            }
            catch (IOException | NullPointerException ex) { return error(400, "INVALID_ARGUMENT"); }
        }
        var target = URI.create(base.toString().replaceAll("/$", "") + (returns ? "/api/v1/admin/returns/" : "/api/v1/admin/support/") + path + (query == null ? "" : "?" + query));
        var builder = HttpRequest.newBuilder(target).timeout(Duration.ofSeconds(10))
                .header("Authorization", "Bearer " + jwt.getTokenValue()).header("Accept", "application/json");
        if (!method.equals("GET")) builder.header("Content-Type", "application/json").header("Idempotency-Key", key);
        var pending = client.sendAsync(builder.method(method, HttpRequest.BodyPublishers.ofByteArray(body)).build(), info -> new LimitedBody(examination || disposal || refund ? 131072 : custody ? 16384 : inspection ? 8192 : 1 << 20));
        try {
            var response = pending.get(10, TimeUnit.SECONDS);
            int status = response.statusCode();
            if (examination || disposal || refund) {
                IdentityPrincipalRow current;
                try { current = principals.findByIssuerAndSubject(jwt.getIssuer().toString(), jwt.getSubject()); }
                catch (DataAccessException ex) { return error(503,"CARE_IDENTITY_UNAVAILABLE"); }
                if (current == null || !"EMPLOYEE".equals(current.getPrincipalType()) || !"ACTIVE".equals(current.getProvisioningStatus())
                        || !current.getPrincipalId().toString().equals(jwt.getClaimAsString("user_id"))) return error(403, "FORBIDDEN");
                if (!Set.of(200,400,401,403,404,409,429,503).contains(status)) return error(502,"CARE_INVALID_RESPONSE");
            }
            // Identity has already authenticated this employee (JWT, active DB
            // principal and GLOBAL grant) before relaying, so a Care 401 means
            // Care rejected the relayed token itself (OIDC issuer/JWKS/audience
            // or grant-shape mismatch, or staff auth not configured) — never an
            // expired browser session. Surface it as an upstream auth fault so
            // clients do not tell a signed-in ADMIN/SUPER_ADMIN to log in again.
            if (status == 401) return error(502, "CARE_UPSTREAM_AUTH_REJECTED");
            if (status == 403) return error(403, "FORBIDDEN");
            if (status >= 300 && status < 400 || !response.headers().firstValue("content-type").orElse("").split(";", 2)[0].trim().equals("application/json")) {
                // A non-JSON upstream usually means IDENTITY_CARE_API_URL points
                // at the public gateway (whose catch-all route answers plain
                // text) instead of the private Care origin. Log only the
                // status/content-type/path — never the token or body.
                log.warn("Care relay invalid response: method={} path={} upstreamStatus={} contentType={}",
                        method, path, status, response.headers().firstValue("content-type").orElse(""));
                return error(502, "CARE_INVALID_RESPONSE");
            }
            try { if (!json.readTree(response.body()).isObject()) return error(502, "CARE_INVALID_RESPONSE"); }
            catch (IOException | NullPointerException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            if (status >= 400) {
                var payload = json.readTree(response.body());
                String code = payload.path("error").path("code").asText(payload.path("code").asText("CARE_UPSTREAM_ERROR"));
                if (!code.matches("[A-Z][A-Z0-9_]{0,99}")) code = "CARE_UPSTREAM_ERROR";
                if (status >= 500) log.warn("Care relay upstream error: method={} path={} upstreamStatus={} code={}", method, path, status, code);
                if ((examination || disposal || refund) && !Set.of("INVALID_ARGUMENT","UNAUTHENTICATED","FORBIDDEN","NOT_FOUND","CONFLICT","RATE_LIMITED","DEPENDENCY_UNAVAILABLE","CARE_STAFF_AUTH_NOT_CONFIGURED").contains(code)) code = "CARE_UPSTREAM_ERROR";
                var failure = ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json");
                response.headers().firstValue("retry-after").filter(value -> value.matches("[0-9]{1,6}")).ifPresent(value -> failure.header("Retry-After", value));
                return failure.body(error(status, code).getBody());
            }
            if (inspection) {
                try {
                    JsonNode payload = json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                            .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(response.body());
                    if (!(status == 200 || method.equals("POST") && status == 201)
                            || !validInspectionReceipt(payload, path.split("/")[1], inspectionDecision)) return error(502, "CARE_INVALID_RESPONSE");
                } catch (IOException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            }
            if (examination) {
                try {
                    JsonNode payload = json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                            .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(response.body());
                    if (!CareExaminationProjection.valid(payload,path.split("/")[1])) return error(502,"CARE_INVALID_RESPONSE");
                } catch (IOException ex) { return error(502,"CARE_INVALID_RESPONSE"); }
            }
            if (refund) {
                try {
                    JsonNode payload = json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                            .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(response.body());
                    if (status != 200 || !CareRefundProjection.valid(payload, path.split("/")[1])) return error(502, "CARE_INVALID_RESPONSE");
                } catch (IOException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            }
            if (disposal) {
                try {
                    JsonNode payload = json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                            .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(response.body());
                    if (status != 200 || !CareDisposalProjection.valid(payload, path.split("/")[1])) return error(502, "CARE_INVALID_RESPONSE");
                } catch (IOException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            }
            if (custody) {
                try {
                    JsonNode payload = json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                            .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(response.body());
                    if (status != 200 || !validCustody(payload, path.split("/")[1])) return error(502, "CARE_INVALID_RESPONSE");
                } catch (IOException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            }
            if (returns && path.endsWith("/reverse-shipment")) {
                try {
                    JsonNode payload = json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                            .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(response.body());
                    if (status != 200 || !validReturnShipmentStatus(payload)) return error(502, "CARE_INVALID_RESPONSE");
                } catch (IOException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            }
            if (intake || pickup) {
                try {
                    JsonNode payload = json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
                            .with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(response.body());
                    if (!validIntakeStatus(payload, path.split("/")[1], method, status, pickup)) return error(502, "CARE_INVALID_RESPONSE");
                } catch (IOException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            }
            var result = ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json");
            response.headers().firstValue("retry-after").filter(value -> value.matches("[0-9]{1,6}")).ifPresent(value -> result.header("Retry-After", value));
            return result.body(response.body());
        } catch (TimeoutException ex) {
            pending.cancel(true); return error(503, "CARE_UPSTREAM_UNAVAILABLE");
        } catch (ExecutionException ex) { return error(502, "CARE_UPSTREAM_UNAVAILABLE"); }
        catch (InterruptedException ex) { pending.cancel(true); Thread.currentThread().interrupt(); return error(503, "CARE_UPSTREAM_UNAVAILABLE"); }
    }

    private static boolean allowedReturnRoute(String method, String path) {
        if (path.equals("replacements")) return method.equals("GET");
        if (path.matches("cases/" + ID + "/replacement")) return method.equals("POST");
        if (path.matches("cases/" + ID + "/examination")) return method.equals("GET");
        if (path.matches("cases/" + ID + "/disposal")) return method.equals("GET");
        if (path.matches("cases/" + ID + "/refund")) return method.equals("GET");
        if (path.matches("cases/" + ID + "/custody")) return method.equals("GET");
        if (path.matches("cases/" + ID + "/inspection-request")) return method.equals("GET") || method.equals("POST");
        if (path.matches("cases/" + ID + "/pickup-recovery")) return method.equals("GET");
        if (path.matches("cases/" + ID + "/pickup-recovery/retry")) return method.equals("POST");
        if (path.matches("intakes/" + ID + "/cancellation")) return method.equals("GET") || method.equals("POST");
        if (path.matches("intakes/" + ID + "/cancellation/retry")) return method.equals("POST");
        return method.equals("GET") && (path.matches("cases(?:/" + ID + ")?") || path.matches("cases/" + ID + "/reverse-shipment") || path.matches("cases/" + ID + "/evidence/" + ID + "/access"))
                || method.equals("POST") && path.matches("cases/" + ID + "/actions");
    }

    private static boolean validInspectionCommand(JsonNode body) {
        return body.size() == 1 && fieldsWithin(body, Set.of("decision_id"))
                && body.path("decision_id").isTextual() && body.path("decision_id").asText().matches(ID);
    }

    private boolean validCustody(JsonNode payload, String caseID) {
        if (!payload.isObject() || payload.size() != 1 || !payload.has("data")) return false;
        JsonNode data = payload.path("data");
        if (!data.isObject() || data.size() != 3 || !fieldsWithin(data, Set.of("contract_version", "registration", "receipt"))
                || !data.path("contract_version").asText().equals("inventory-return-custody.v1")
                || !validInspectionReceipt(json.createObjectNode().set("data", data.path("registration")), caseID, null)) return false;
        JsonNode receipt = data.path("receipt");
        if (receipt.isNull()) return true;
        if (!receipt.isObject() || receipt.size() != 6 || !fieldsWithin(receipt, Set.of("receipt_id", "warehouse_id", "status", "revision", "lines", "received_at"))
                || !receipt.path("receipt_id").isTextual() || !receipt.path("receipt_id").asText().matches(ID)
                || !receipt.path("warehouse_id").isTextual() || !receipt.path("warehouse_id").asText().matches(ID)
                || !receipt.path("status").asText().equals("RECEIVED_PENDING_INSPECTION")
                || !receipt.path("revision").isIntegralNumber() || receipt.path("revision").intValue() != 1 || !receipt.path("revision").canConvertToInt()
                || !validIntakeTime(receipt.path("received_at"))) return false;
        Instant at = OffsetDateTime.parse(receipt.path("received_at").asText()).toInstant();
        if (at.isBefore(OffsetDateTime.parse(data.path("registration").path("created_at").asText()).toInstant()) || at.isAfter(Instant.now().plusSeconds(60))) return false;
        JsonNode lines = receipt.path("lines");
        if (!lines.isArray() || lines.isEmpty() || lines.size() > 50) return false;
        Set<String> ids = new HashSet<>();
        boolean positive = false;
        for (JsonNode line : lines) {
            if (!line.isObject() || line.size() != 2 || !fieldsWithin(line, Set.of("case_line_id", "received_quantity"))
                    || !line.path("case_line_id").isTextual() || !line.path("case_line_id").asText().matches(ID) || !ids.add(line.path("case_line_id").asText())
                    || !line.path("received_quantity").isIntegralNumber() || !line.path("received_quantity").canConvertToInt() || line.path("received_quantity").intValue() < 0) return false;
            positive |= line.path("received_quantity").intValue() > 0;
        }
        return positive; // Care, not the relay, binds quantities and scope hash to the retained approval.
    }

    private static boolean validInspectionReceipt(JsonNode payload, String caseID, String decisionID) {
        if (!payload.isObject() || payload.size() != 1 || !payload.has("data")) return false;
        JsonNode data = payload.path("data");
        if (!data.isObject() || data.size() != 11 || !fieldsWithin(data, Set.of("contract_version", "request_id", "case_id", "decision_id", "decision_version", "order_id", "reverse_shipment_id", "scope_hash", "status", "revision", "created_at"))) return false;
        for (String name : List.of("request_id", "case_id", "decision_id", "order_id", "reverse_shipment_id"))
            if (!data.path(name).isTextual() || !data.path(name).asText().matches(ID)) return false;
        if (!data.path("case_id").asText().equals(caseID) || decisionID != null && !data.path("decision_id").asText().equals(decisionID)
                || !data.path("contract_version").asText().equals("inventory-return-inspection-receipt.v1")
                || !data.path("status").asText().equals("REQUESTED") || !data.path("scope_hash").isTextual()
                || !data.path("scope_hash").asText().matches("[0-9a-f]{64}")
                || !data.path("revision").isIntegralNumber() || !data.path("revision").canConvertToInt() || data.path("revision").intValue() != 1
                || !data.path("decision_version").isIntegralNumber() || !data.path("decision_version").canConvertToInt() || data.path("decision_version").intValue() < 1
                || !validIntakeTime(data.path("created_at"))) return false;
        return !OffsetDateTime.parse(data.path("created_at").asText()).toInstant().isAfter(Instant.now().plusSeconds(60));
    }

    private static boolean validIntakeCommand(JsonNode body, boolean retry) {
        if (!fieldsWithin(body, retry ? Set.of("reason", "expected_revision") : Set.of("reason"))
                || !body.path("reason").isTextual()) return false;
        String reason = body.path("reason").asText();
        if (reason.strip().isEmpty() || reason.codePointCount(0, reason.length()) > 2000 || reason.indexOf(0) >= 0) return false;
        return !retry || body.path("expected_revision").isIntegralNumber()
                && body.path("expected_revision").canConvertToInt() && body.path("expected_revision").intValue() > 0;
    }

    private static boolean validIntakeStatus(JsonNode payload, String id, String method, int status, boolean pickup) {
        if (payload == null || !payload.isObject() || !fieldsWithin(payload, Set.of("data"))) return false;
        JsonNode data = payload.path("data");
        if (!data.isObject() || !fieldsWithin(data, pickup ? Set.of("case_id", "decision_id", "status", "revision", "attempts", "next_attempt_at", "failure_code", "confirmed_at") : Set.of("case_id", "status", "revision", "attempts", "next_attempt_at", "failure_code", "confirmed_at"))
                || !data.path("case_id").asText().equals(id) || !data.path("status").isTextual()
                || !Set.of("PENDING", "CONFIRMED", "REVIEW_REQUIRED").contains(data.path("status").asText())
                || !data.path("revision").isIntegralNumber() || !data.path("revision").canConvertToInt() || data.path("revision").intValue() < 1
                || !data.path("attempts").isIntegralNumber() || data.path("attempts").intValue() < 0 || data.path("attempts").intValue() > 8
                || !data.path("attempts").canConvertToInt() || !validIntakeTime(data.path("next_attempt_at"))) return false;
        boolean confirmed = data.path("status").asText().equals("CONFIRMED");
        if (pickup && (!data.path("decision_id").isTextual() || !data.path("decision_id").asText().matches(ID)
                || confirmed && data.has("failure_code") || data.path("status").asText().equals("REVIEW_REQUIRED") && !data.has("failure_code"))) return false;
        if (confirmed != data.has("confirmed_at") || confirmed && !validIntakeTime(data.path("confirmed_at"))) return false;
        if (data.has("failure_code") && (!data.path("failure_code").isTextual()
                || !(pickup ? Set.of("SHIPPING_UNAVAILABLE", "SHIPPING_CONFLICT", "RETRY_EXHAUSTED") : Set.of("ORDER_UNAVAILABLE", "ORDER_CONFLICT", "RETRY_EXHAUSTED")).contains(data.path("failure_code").asText()))) return false;
        return method.equals("GET") ? status == 200 : status == (confirmed ? 200 : 202);
    }

    private static boolean validIntakeTime(JsonNode value) {
        if (!value.isTextual()) return false;
        try { OffsetDateTime.parse(value.asText()); return true; }
        catch (DateTimeParseException ex) { return false; }
    }

    private static boolean validReturnShipmentStatus(JsonNode payload) {
        if (payload == null || !payload.isObject() || !payload.has("data") || !fieldsWithin(payload, Set.of("data"))) return false;
        JsonNode data = payload.get("data");
        return data.isNull() || data.isObject() && fieldsWithin(data, Set.of("return_shipment_id", "status", "revision"))
                && data.path("return_shipment_id").isTextual() && data.path("return_shipment_id").asText().matches(ID)
                && data.path("status").isTextual() && Set.of("CREATING", "CREATED", "CREATION_FAILED").contains(data.path("status").asText())
                && data.path("revision").isIntegralNumber() && data.path("revision").canConvertToLong()
                && data.path("revision").longValue() > 0 && data.path("revision").longValue() <= 9007199254740991L;
    }

    private static boolean hasGrant(Jwt jwt, String permission) {
        Object raw = jwt.getClaims().get("permission_grants");
        return raw instanceof List<?> grants && grants.contains(permission + "#GLOBAL");
    }

    private static boolean fieldsWithin(JsonNode node, Set<String> names) {
        var fields = node.fieldNames();
        while (fields.hasNext()) if (!names.contains(fields.next())) return false;
        return true;
    }

    private static boolean validReturnAction(JsonNode body) {
        if (!fieldsWithin(body, Set.of("action", "expected_revision", "note", "reason_code", "return_required", "lines"))
                || !body.path("action").isTextual() || !Set.of("START_REVIEW", "REQUEST_INFORMATION", "CLOSE_REJECTED", "DECIDE").contains(body.path("action").asText())
                || !body.path("expected_revision").isIntegralNumber() || !body.path("expected_revision").canConvertToInt() || body.path("expected_revision").intValue() < 1) return false;
        for (String name : List.of("note", "reason_code")) if (body.has(name) && !body.path(name).isTextual()) return false;
        if (!body.path("action").asText().equals("DECIDE")) return !body.has("lines") && !body.has("return_required");
        if (!body.path("return_required").isBoolean() || !body.path("lines").isArray() || body.path("lines").isEmpty() || body.path("lines").size() > 100) return false;
        Set<String> ids = new HashSet<>();
        for (JsonNode line : body.path("lines")) {
            if (!line.isObject() || !fieldsWithin(line, Set.of("return_case_line_id", "approved_quantity", "approved_amount_minor", "reason_code"))
                    || !line.path("return_case_line_id").asText().matches(ID) || !ids.add(line.path("return_case_line_id").asText())
                    || !line.path("approved_quantity").isIntegralNumber() || !line.path("approved_quantity").canConvertToInt() || line.path("approved_quantity").intValue() < 0
                    || !line.path("approved_amount_minor").isIntegralNumber() || !line.path("approved_amount_minor").canConvertToLong() || line.path("approved_amount_minor").longValue() < 0
                    || line.has("reason_code") && !line.path("reason_code").isTextual()) return false;
        }
        return true;
    }

    private static boolean permittedReturnAction(Jwt jwt, JsonNode body) {
        if (!body.path("action").asText().equals("DECIDE")) return hasGrant(jwt, "RETURN_CASE_REVIEW");
        if (!hasGrant(jwt, "RETURN_CASE_DECIDE")) return false;
        for (JsonNode line : body.path("lines")) {
            if (!body.path("return_required").booleanValue() && line.path("approved_quantity").intValue() > 0
                    && !hasGrant(jwt, "RETURN_CASE_REFUND_WITHOUT_RETURN")) return false;
        }
        return true;
    }

    private static boolean allowedReturnQuery(String path, String raw) {
        if (raw == null || raw.isEmpty()) return true;
        if (!path.equals("cases") || raw.length() > 256) return false;
        Set<String> names = new HashSet<>();
        try {
            for (String pair : raw.split("&", -1)) {
                String[] parts = pair.split("=", 2);
                if (parts.length != 2) return false;
                String name = URLDecoder.decode(parts[0], StandardCharsets.UTF_8);
                String value = URLDecoder.decode(parts[1], StandardCharsets.UTF_8);
                if (!names.add(name)) return false;
                if (name.equals("page") && value.matches("[1-9][0-9]{0,3}")) continue;
                if (name.equals("pageSize") && value.matches("[1-9][0-9]{0,2}") && Integer.parseInt(value) <= 100) continue;
                if (name.equals("status") && Set.of("REQUESTED", "NEEDS_INFORMATION", "REVIEWING", "APPROVED", "PARTIALLY_APPROVED", "REJECTED", "IN_FULFILLMENT", "COMPLETED", "CLOSED").contains(value)) continue;
                return false;
            }
        } catch (IllegalArgumentException ex) { return false; }
        return true;
    }

    static boolean allowedRoute(String method, String path) {
        return method.equals("GET") && (path.matches("tickets(?:/" + ID + ")?") || path.matches("tickets/" + ID + "/attachments/" + ID + "/access"))
                || method.equals("POST") && path.matches("tickets/" + ID + "/(?:claim|release|internal-notes|messages|transitions)");
    }

    static String permission(String method, String path) {
        if (path.contains("/attachments/")) return "TICKET_CONVERSATION_VIEW";
        if (method.equals("GET")) return "TICKET_QUEUE_VIEW";
        return switch (path.substring(path.lastIndexOf('/') + 1)) {
            case "claim", "release" -> "TICKET_CLAIM";
            case "internal-notes" -> "TICKET_NOTE_WRITE";
            case "messages" -> "TICKET_REPLY";
            case "transitions" -> "TICKET_TRANSITION";
            default -> "";
        };
    }

    private boolean permitted(Jwt jwt, String method, String path) {
        Object raw = jwt.getClaims().get("permission_grants");
        return raw instanceof List<?> grants && grants.contains(permission(method, path) + "#GLOBAL");
    }

    private boolean allowedQuery(String path, String raw) {
        if (raw == null || raw.isEmpty()) return true;
        if (!path.equals("tickets") || raw.length() > 2048) return false;
        Set<String> names = new HashSet<>();
        try {
            for (String pair : raw.split("&", -1)) {
                String[] parts = pair.split("=", 2);
                if (parts.length != 2) return false;
                String name = URLDecoder.decode(parts[0], StandardCharsets.UTF_8);
                String value = URLDecoder.decode(parts[1], StandardCharsets.UTF_8);
                if (!names.add(name) || value.length() > 512 || value.chars().anyMatch(c -> c < 32 || c == 127)) return false;
                if (name.equals("limit") && value.matches("[1-9][0-9]{0,2}") && Integer.parseInt(value) <= 100) continue;
                if (Set.of("q", "status", "priority", "category", "assigned_queue", "cursor").contains(name)) continue;
                if (name.equals("assigned_staff_id") && value.matches(ID)) continue;
                if (name.equals("unassigned") && Set.of("true", "false").contains(value)) continue;
                return false;
            }
        } catch (IllegalArgumentException ex) { return false; }
        return true;
    }

    private ResponseEntity<byte[]> error(int status, String code) {
        // Vietnamese, cause-specific messages: the support BFF forwards this
        // message to the employee UI, so a generic English line hid whether
        // the session, the permission or the Care upstream configuration failed.
        String message = switch (code) {
            case "UNAUTHENTICATED" -> "Phiên đăng nhập không còn hiệu lực. Vui lòng đăng nhập lại bằng tài khoản nhân viên.";
            case "FORBIDDEN" -> "Tài khoản nhân viên không có quyền hoặc phạm vi GLOBAL cho thao tác Care này.";
            case "CARE_UPSTREAM_AUTH_REJECTED" -> "Phiên đăng nhập vẫn còn hiệu lực, nhưng dịch vụ Care từ chối xác thực nội bộ (kiểm tra CARE_OIDC_ISSUER, CARE_OIDC_JWKS_URL, CARE_OIDC_AUDIENCE). Báo quản trị hệ thống.";
            case "CARE_STAFF_AUTH_NOT_CONFIGURED" -> "Dịch vụ Care chưa cấu hình xác thực nhân viên (thiếu CARE_OIDC_ISSUER). Báo quản trị hệ thống.";
            case "CARE_UPSTREAM_UNAVAILABLE", "CARE_IDENTITY_UNAVAILABLE" -> "Chưa kết nối được dịch vụ Care. Thử lại sau.";
            case "NOT_FOUND" -> "Hồ sơ không tồn tại hoặc tính năng Care chưa được bật.";
            default -> "Không thể xử lý yêu cầu Care. Kiểm tra quyền hoặc thử lại yêu cầu cũ.";
        };
        byte[] body = ("{\"code\":\"" + code + "\",\"message\":\"" + message + "\",\"requestId\":\"" + UUID.randomUUID() + "\",\"errors\":[]}").getBytes(StandardCharsets.UTF_8);
        return ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json").body(body);
    }

    private static final class LimitedBody implements HttpResponse.BodySubscriber<byte[]> {
        private final long limit;
        private LimitedBody(long limit) { this.limit = limit; }
        private final HttpResponse.BodySubscriber<byte[]> delegate = HttpResponse.BodySubscribers.ofByteArray();
        private Flow.Subscription subscription;
        private long bytes;
        private boolean done;
        @Override public CompletionStage<byte[]> getBody() { return delegate.getBody(); }
        @Override public void onSubscribe(Flow.Subscription value) { subscription = value; delegate.onSubscribe(value); }
        @Override public void onNext(List<ByteBuffer> buffers) {
            if (done) return;
            for (var buffer : buffers) bytes += buffer.remaining();
            if (bytes > limit) { done = true; subscription.cancel(); delegate.onError(new IOException("response limit")); }
            else delegate.onNext(buffers);
        }
        @Override public void onError(Throwable error) { if (!done) { done = true; delegate.onError(error); } }
        @Override public void onComplete() { if (!done) { done = true; delegate.onComplete(); } }
    }
}
