package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import jakarta.annotation.PostConstruct;
import jakarta.servlet.http.HttpServletRequest;
import lombok.RequiredArgsConstructor;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.ResponseEntity;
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
import java.util.HashSet;
import java.util.Collections;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletionStage;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Flow;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/** Registered-customer relay. Care owns resource ownership and media checks. */
@RestController
@RequiredArgsConstructor
public class CustomerCareApiProxyController {
    private final IdentityPrincipalMapper principals;
    @Value("${app.care-api.enabled:false}") private boolean enabled;
    @Value("${app.care-api.returns-enabled:false}") private boolean returnsEnabled;
    @Value("${app.care-api.return-options-enabled:false}") private boolean returnOptionsEnabled;
    @Value("${app.care-api.return-intake-history-enabled:false}") private boolean returnIntakeHistoryEnabled;
    @Value("${app.care-api.return-create-enabled:false}") private boolean returnCreateEnabled;
    @Value("${app.care-api.url:}") private String upstreamUrl;
    @Value("${app.care-api.allow-insecure-http:false}") private boolean allowInsecureHttp;
    @Value("${app.care-api.internal-token:}") private String internalToken;
    @Value("${app.care-api.media-complete-timeout-seconds:150}") private int mediaCompleteTimeoutSeconds = 150;
    private static final String PREFIX = "/api/v1/care-api";
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private final ObjectMapper json = new ObjectMapper();
    private final HttpClient client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3))
            .followRedirects(HttpClient.Redirect.NEVER).build();

    @PostConstruct
    public void validateMediaCompletionTimeout() {
        if (mediaCompleteTimeoutSeconds < 135 || mediaCompleteTimeoutSeconds > 155) {
            throw new IllegalArgumentException("Care media complete timeout must be between 135 and 155 seconds");
        }
    }

    @RequestMapping(value = PREFIX + "/**", method = {RequestMethod.GET, RequestMethod.POST})
    public ResponseEntity<byte[]> forward(@AuthenticationPrincipal Jwt jwt, HttpServletRequest request) throws IOException {
        return forwardScoped(jwt, request, PREFIX, false);
    }

    @RequestMapping(value = "/api/v1/care-returns-api/**", method = {RequestMethod.GET, RequestMethod.POST})
    public ResponseEntity<byte[]> forwardReturns(@AuthenticationPrincipal Jwt jwt, HttpServletRequest request) throws IOException {
        if (!returnsEnabled) return error(404, "NOT_FOUND");
        return forwardScoped(jwt, request, "/api/v1/care-returns-api", true);
    }

    private ResponseEntity<byte[]> forwardScoped(Jwt jwt, HttpServletRequest request, String prefix, boolean returns) throws IOException {
        if (!enabled) return error(404, "NOT_FOUND");
        if (jwt == null || jwt.getIssuer() == null) return error(401, "UNAUTHENTICATED");
        var principal = principals.findByIssuerAndSubject(jwt.getIssuer().toString(), jwt.getSubject());
        if (!"CUSTOMER".equals(jwt.getClaimAsString("principal_type")) || principal == null
                || !"CUSTOMER".equals(principal.getPrincipalType()) || !"ACTIVE".equals(principal.getProvisioningStatus())
                || !principal.getPrincipalId().toString().equals(jwt.getClaimAsString("user_id"))) return error(403, "FORBIDDEN");
        String uri = request.getRequestURI();
        if (!uri.startsWith(prefix + "/")) return error(404, "NOT_FOUND");
        String path = uri.substring(prefix.length() + 1);
        String method = request.getMethod();
        boolean options = returns && path.matches("returns/orders/" + ID + "/intake-options");
        boolean history = returns && path.matches("returns/orders/" + ID + "/intakes");
        boolean intake = returns && path.equals("returns/intakes");
        boolean privateRead = options || history;
        boolean closedExchange = privateRead || intake;
        if (intake && (!returnCreateEnabled || !returnIntakeHistoryEnabled)) return error(404, "NOT_FOUND");
        if (options && !returnOptionsEnabled) return error(404, "NOT_FOUND");
        if (history && !returnIntakeHistoryEnabled) return error(404, "NOT_FOUND");
        if (!(returns ? allowedReturnRoute(method, path) : allowedRoute(method, path))) return error(404, "NOT_FOUND");
        if (privateRead && (request.getContentLengthLong() > 0 || request.getInputStream().readNBytes(1).length != 0
                || request.getHeader("Transfer-Encoding") != null)) return error(400, "INVALID_ARGUMENT");

        String query = request.getQueryString();
        if (intake && query != null) return error(400, "INVALID_QUERY");
        if (!(returns ? allowedReturnQuery(path, query) : allowedQuery(path, query)) || (!method.equals("GET") && query != null && !query.isEmpty())) return error(400, "INVALID_QUERY");
        URI base;
        try {
            base = URI.create(upstreamUrl == null ? "" : upstreamUrl);
            if (base.getHost() == null || base.getRawUserInfo() != null || base.getRawQuery() != null || base.getRawFragment() != null
                    || !(base.getRawPath().isEmpty() || base.getRawPath().equals("/"))
                    || !("https".equals(base.getScheme()) || allowInsecureHttp && "http".equals(base.getScheme()))) throw new IllegalArgumentException();
        } catch (IllegalArgumentException ex) { return error(503, "CARE_UPSTREAM_UNAVAILABLE"); }
        if (internalToken == null || internalToken.length() < 32) return error(503, "CARE_UPSTREAM_UNAVAILABLE");
        byte[] body = new byte[0];
        String intakeOrder = null;
        String key = request.getHeader("Idempotency-Key");
        if (!method.equals("GET")) {
            if (Collections.list(request.getHeaders("Idempotency-Key")).size() != 1 || key == null || !key.matches("[!-~]{16,128}")) return error(400, "IDEMPOTENCY_KEY_REQUIRED");
            String contentType = request.getContentType();
            if (intake && (Collections.list(request.getHeaders("Content-Type")).size() != 1 || contentType == null
                    || !contentType.matches("(?i)application/json(?:\\s*;\\s*charset\\s*=\\s*(?:utf-8|\"utf-8\"))?\\s*"))) return error(415, "UNSUPPORTED_MEDIA_TYPE");
            if (!intake && (contentType == null || !contentType.split(";", 2)[0].trim().equals("application/json"))) return error(415, "UNSUPPORTED_MEDIA_TYPE");
            body = request.getInputStream().readNBytes(65537);
            if (body.length > 65536) return error(413, "REQUEST_TOO_LARGE");
            if (intake) {
                intakeOrder = CustomerReturnIntake.order(body);
                if (intakeOrder == null) return error(400, "INVALID_ARGUMENT");
            }
            try {
                var payload = json.readTree(body);
                if (payload == null || !payload.isObject()) return error(400, "INVALID_ARGUMENT");
                if (path.equals("media/upload-sessions") && !payload.path("purpose").asText().equals(returns ? "RETURN_EVIDENCE" : "TICKET_ATTACHMENT")) return error(400, "INVALID_MEDIA_PURPOSE");
                if (returns && path.endsWith("/complete") && payload.size() != 0) return error(400, "INVALID_ARGUMENT");
                if (returns && path.endsWith("/replacement-confirmation") && (payload.size() != 1
                        || !"CONFIRM".equals(payload.path("action").asText()))) return error(400, "INVALID_ARGUMENT");
                if (returns && path.endsWith("/supplements")) {
                    var fields = payload.fieldNames();
                    while (fields.hasNext()) if (!Set.of("message", "fileIds", "expected_revision").contains(fields.next())) return error(400, "INVALID_ARGUMENT");
                }
            }
            catch (IOException | NullPointerException ex) { return error(400, "INVALID_ARGUMENT"); }
        }
        var target = URI.create(base.toString().replaceAll("/$", "") + "/api/v1/" + path + (query == null ? "" : "?" + query));
        boolean mediaComplete = method.equals("POST") && path.matches("media/upload-sessions/" + ID + "/complete");
        int timeoutSeconds = mediaComplete ? mediaCompleteTimeoutSeconds : 10;
        if (mediaComplete && (timeoutSeconds < 135 || timeoutSeconds > 155)) return error(503, "CARE_UPSTREAM_UNAVAILABLE");
        var builder = HttpRequest.newBuilder(target).timeout(Duration.ofSeconds(timeoutSeconds))
                .header("X-Internal-Token", internalToken).header("X-User-ID", principal.getPrincipalId().toString()).header("Accept", "application/json");
        if (!method.equals("GET")) builder.header("Content-Type", "application/json").header("Idempotency-Key", key);
        var pending = client.sendAsync(builder.method(method, HttpRequest.BodyPublishers.ofByteArray(body)).build(), info -> new LimitedBody(history || intake ? 65536 : 1 << 20));
        try {
            var response = pending.get(timeoutSeconds, TimeUnit.SECONDS);
            int status = response.statusCode();
            if (intake && !Set.of(200, 201, 400, 401, 403, 404, 409, 413, 415, 429, 500, 502, 503).contains(status)) return error(502, "CARE_INVALID_RESPONSE");
            if (privateRead && status != 200 && !(history ? Set.of(400, 401, 403, 404, 429, 503) : Set.of(400, 401, 403, 404, 409, 429, 503)).contains(status)) return error(502, "CARE_INVALID_RESPONSE");
            if (status == 401 || status == 403) return error(status, status == 401 ? "UNAUTHENTICATED" : "FORBIDDEN");
            if (status >= 300 && status < 400 || !response.headers().firstValue("content-type").orElse("").split(";", 2)[0].trim().equals("application/json")) return error(502, "CARE_INVALID_RESPONSE");
            try { if (!json.readTree(response.body()).isObject()) return error(502, "CARE_INVALID_RESPONSE"); }
            catch (IOException | NullPointerException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            if (status >= 400) {
                var payload = json.readTree(response.body());
                String code = payload.path("error").path("code").asText(payload.path("code").asText("CARE_UPSTREAM_ERROR"));
                if (closedExchange) code = switch (status) {
                    case 400 -> "INVALID_ARGUMENT";
                    case 404 -> "NOT_FOUND";
                    case 409 -> "CONFLICT";
                    case 413 -> "REQUEST_TOO_LARGE";
                    case 415 -> "UNSUPPORTED_MEDIA_TYPE";
                    case 429 -> "RATE_LIMITED";
                    default -> "CARE_UPSTREAM_UNAVAILABLE";
                };
                if (!code.matches("[A-Z][A-Z0-9_]{0,99}")) code = "CARE_UPSTREAM_ERROR";
                var failure = ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json");
                response.headers().firstValue("retry-after").filter(value -> value.matches("[0-9]{1,6}")).ifPresent(value -> failure.header("Retry-After", value));
                return failure.body(error(status, code).getBody());
            }
            var result = ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json");
            if (options && !CustomerReturnOptions.valid(response.body(), path.split("/")[2])) return error(502, "CARE_INVALID_RESPONSE");
            if (history && !CustomerReturnIntakeHistory.valid(response.body(), path.split("/")[2], historyCursor(query))) return error(502, "CARE_INVALID_RESPONSE");
            if (intake && !CustomerReturnIntake.receipt(response.body(), intakeOrder)) return error(502, "CARE_INVALID_RESPONSE");
            response.headers().firstValue("retry-after").filter(value -> value.matches("[0-9]{1,6}")).ifPresent(value -> result.header("Retry-After", value));
            return result.body(response.body());
        } catch (TimeoutException ex) {
            pending.cancel(true); return error(503, "CARE_UPSTREAM_UNAVAILABLE");
        } catch (ExecutionException ex) { return error(502, "CARE_UPSTREAM_UNAVAILABLE"); }
        catch (InterruptedException ex) { pending.cancel(true); Thread.currentThread().interrupt(); return error(503, "CARE_UPSTREAM_UNAVAILABLE"); }
    }

    static boolean allowedRoute(String method, String path) {
        return method.equals("GET") && (path.matches("tickets(?:/" + ID + ")?") || path.matches("media/" + ID + "/access"))
                || method.equals("POST") && (path.matches("tickets(?:/" + ID + "/messages)?")
                || path.equals("media/upload-sessions") || path.matches("media/upload-sessions/" + ID + "/complete"));
    }

    static boolean allowedReturnRoute(String method, String path) {
        return method.equals("GET") && (path.matches("returns(?:/" + ID + ")?") || path.matches("returns/orders/" + ID + "/(?:intake-options|intakes)") || path.matches("media/" + ID + "/access"))
                || method.equals("POST") && (path.matches("returns/" + ID + "/(?:supplements|replacement-confirmation)")
                || path.equals("returns/intakes") || path.equals("media/upload-sessions") || path.matches("media/upload-sessions/" + ID + "/complete"));
    }

    private boolean allowedReturnQuery(String path, String raw) {
        if (raw == null || raw.isEmpty()) return true;
        if (path.matches("returns/orders/" + ID + "/intakes")) return historyCursor(raw) != null;
        if (!path.equals("returns") || raw.length() > 1024) return false;
        Set<String> names = new HashSet<>();
        try {
            for (String pair : raw.split("&", -1)) {
                String[] parts = pair.split("=", 2);
                if (parts.length != 2) return false;
                String name = URLDecoder.decode(parts[0], StandardCharsets.UTF_8);
                String value = URLDecoder.decode(parts[1], StandardCharsets.UTF_8);
                if (!names.add(name)) return false;
                if ((name.equals("page") || name.equals("pageSize")) && value.matches("[1-9][0-9]{0,3}")
                        && (name.equals("page") || Integer.parseInt(value) <= 100)) continue;
                if (name.equals("status") && Set.of("REQUESTED", "NEEDS_INFORMATION", "REVIEWING", "APPROVED", "PARTIALLY_APPROVED", "REJECTED", "IN_FULFILLMENT", "COMPLETED", "CLOSED").contains(value)) continue;
                return false;
            }
        } catch (IllegalArgumentException ex) { return false; }
        return true;
    }

    private static String historyCursor(String raw) {
        if (raw == null || raw.isEmpty()) return "";
        if (raw.length() > 128 || raw.indexOf('&') >= 0) return null;
        try {
            var pair = raw.split("=", -1);
            if (pair.length != 2 || !URLDecoder.decode(pair[0], StandardCharsets.UTF_8).equals("after_intake_id")) return null;
            String cursor = URLDecoder.decode(pair[1], StandardCharsets.UTF_8);
            return cursor.matches(ID) ? cursor : null;
        } catch (IllegalArgumentException ex) { return null; }
    }

    private boolean allowedQuery(String path, String raw) {
        if (raw == null || raw.isEmpty()) return true;
        if (!path.equals("tickets") || raw.length() > 1024) return false;
        Set<String> names = new HashSet<>();
        try {
            for (String pair : raw.split("&", -1)) {
                String[] parts = pair.split("=", 2);
                if (parts.length != 2) return false;
                String name = URLDecoder.decode(parts[0], StandardCharsets.UTF_8);
                String value = URLDecoder.decode(parts[1], StandardCharsets.UTF_8);
                if (!names.add(name)) return false;
                if (name.equals("limit") && value.matches("[1-9][0-9]{0,2}") && Integer.parseInt(value) <= 100) continue;
                if (name.equals("cursor") && value.length() <= 512 && value.chars().noneMatch(c -> c < 32 || c == 127)) continue;
                return false;
            }
        } catch (IllegalArgumentException ex) { return false; }
        return true;
    }

    private ResponseEntity<byte[]> error(int status, String code) {
        String message = switch (code) {
            case "UNAUTHENTICATED" -> "Phiên đăng nhập không còn hiệu lực. Vui lòng đăng nhập lại.";
            case "FORBIDDEN" -> "Bạn không có quyền thực hiện thao tác này.";
            case "NOT_FOUND" -> "Không tìm thấy nội dung hoặc tính năng chưa được bật.";
            default -> "Không thể xử lý yêu cầu hỗ trợ. Vui lòng thử lại sau.";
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
