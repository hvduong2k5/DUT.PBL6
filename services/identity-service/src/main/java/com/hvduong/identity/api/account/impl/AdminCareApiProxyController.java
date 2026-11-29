package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import jakarta.servlet.http.HttpServletRequest;
import lombok.RequiredArgsConstructor;
import org.springframework.beans.factory.annotation.Value;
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
public class AdminCareApiProxyController {
    private final IdentityPrincipalMapper principals;
    @Value("${app.care-api.enabled:false}") private boolean enabled;
    @Value("${app.care-api.url:}") private String upstreamUrl;
    @Value("${app.care-api.allow-insecure-http:false}") private boolean allowInsecureHttp;
    private static final String PREFIX = "/api/v1/admin/care-api";
    private static final String ID = "(?!00000000-0000-0000-0000-000000000000)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}";
    private final ObjectMapper json = new ObjectMapper();
    private final HttpClient client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3))
            .followRedirects(HttpClient.Redirect.NEVER).build();

    @PreAuthorize("hasAnyAuthority('TICKET_QUEUE_VIEW','TICKET_CONVERSATION_VIEW','TICKET_CLAIM','TICKET_NOTE_WRITE','TICKET_REPLY','TICKET_TRANSITION')")
    @RequestMapping(value = PREFIX + "/**", method = {RequestMethod.GET, RequestMethod.POST})
    public ResponseEntity<byte[]> forward(@AuthenticationPrincipal Jwt jwt, HttpServletRequest request) throws IOException {
        if (!enabled) return error(404, "NOT_FOUND");
        if (jwt == null || jwt.getIssuer() == null) return error(401, "UNAUTHENTICATED");
        var principal = principals.findByIssuerAndSubject(jwt.getIssuer().toString(), jwt.getSubject());
        if (!"EMPLOYEE".equals(jwt.getClaimAsString("principal_type")) || principal == null
                || !"EMPLOYEE".equals(principal.getPrincipalType()) || !"ACTIVE".equals(principal.getProvisioningStatus())
                || !principal.getPrincipalId().toString().equals(jwt.getClaimAsString("user_id"))) return error(403, "FORBIDDEN");
        String uri = request.getRequestURI();
        if (!uri.startsWith(PREFIX + "/")) return error(404, "NOT_FOUND");
        String path = uri.substring(PREFIX.length() + 1);
        String method = request.getMethod();
        if (!allowedRoute(method, path)) return error(404, "NOT_FOUND");
        if (!permitted(jwt, method, path)) return error(403, "FORBIDDEN");
        String query = request.getQueryString();
        if (!allowedQuery(path, query) || (!method.equals("GET") && query != null && !query.isEmpty())) return error(400, "INVALID_QUERY");
        URI base;
        try {
            base = URI.create(upstreamUrl == null ? "" : upstreamUrl);
            if (base.getHost() == null || base.getRawUserInfo() != null || base.getRawQuery() != null || base.getRawFragment() != null
                    || !(base.getRawPath().isEmpty() || base.getRawPath().equals("/"))
                    || !("https".equals(base.getScheme()) || allowInsecureHttp && "http".equals(base.getScheme()))) throw new IllegalArgumentException();
        } catch (IllegalArgumentException ex) { return error(503, "CARE_UPSTREAM_UNAVAILABLE"); }
        byte[] body = new byte[0];
        String key = request.getHeader("Idempotency-Key");
        if (!method.equals("GET")) {
            if (key == null || !key.matches("[!-~]{16,128}")) return error(400, "IDEMPOTENCY_KEY_REQUIRED");
            String contentType = request.getContentType();
            if (contentType == null || !contentType.split(";", 2)[0].trim().equals("application/json")) return error(415, "UNSUPPORTED_MEDIA_TYPE");
            body = request.getInputStream().readNBytes(65537);
            if (body.length > 65536) return error(413, "REQUEST_TOO_LARGE");
            try { if (!json.readTree(body).isObject()) return error(400, "INVALID_ARGUMENT"); }
            catch (IOException | NullPointerException ex) { return error(400, "INVALID_ARGUMENT"); }
        }
        var target = URI.create(base.toString().replaceAll("/$", "") + "/api/v1/admin/support/" + path + (query == null ? "" : "?" + query));
        var builder = HttpRequest.newBuilder(target).timeout(Duration.ofSeconds(10))
                .header("Authorization", "Bearer " + jwt.getTokenValue()).header("Accept", "application/json");
        if (!method.equals("GET")) builder.header("Content-Type", "application/json").header("Idempotency-Key", key);
        var pending = client.sendAsync(builder.method(method, HttpRequest.BodyPublishers.ofByteArray(body)).build(), info -> new LimitedBody());
        try {
            var response = pending.get(10, TimeUnit.SECONDS);
            int status = response.statusCode();
            if (status == 401 || status == 403) return error(status, status == 401 ? "UNAUTHENTICATED" : "FORBIDDEN");
            if (status >= 300 && status < 400 || !response.headers().firstValue("content-type").orElse("").split(";", 2)[0].trim().equals("application/json")) return error(502, "CARE_INVALID_RESPONSE");
            try { if (!json.readTree(response.body()).isObject()) return error(502, "CARE_INVALID_RESPONSE"); }
            catch (IOException | NullPointerException ex) { return error(502, "CARE_INVALID_RESPONSE"); }
            if (status >= 400) {
                var payload = json.readTree(response.body());
                String code = payload.path("error").path("code").asText(payload.path("code").asText("CARE_UPSTREAM_ERROR"));
                if (!code.matches("[A-Z][A-Z0-9_]{0,99}")) code = "CARE_UPSTREAM_ERROR";
                var failure = ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json");
                response.headers().firstValue("retry-after").filter(value -> value.matches("[0-9]{1,6}")).ifPresent(value -> failure.header("Retry-After", value));
                return failure.body(error(status, code).getBody());
            }
            var result = ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json");
            response.headers().firstValue("retry-after").filter(value -> value.matches("[0-9]{1,6}")).ifPresent(value -> result.header("Retry-After", value));
            return result.body(response.body());
        } catch (TimeoutException ex) {
            pending.cancel(true); return error(503, "CARE_UPSTREAM_UNAVAILABLE");
        } catch (ExecutionException ex) { return error(502, "CARE_UPSTREAM_UNAVAILABLE"); }
        catch (InterruptedException ex) { pending.cancel(true); Thread.currentThread().interrupt(); return error(503, "CARE_UPSTREAM_UNAVAILABLE"); }
    }

    static boolean allowedRoute(String method, String path) {
        return method.equals("GET") && (path.matches("tickets(?:/" + ID + ")?") || path.matches("tickets/" + ID + "/attachments/" + ID + "/access"))
                || method.equals("POST") && path.matches("tickets/" + ID + "/(?:claim|internal-notes|messages|transitions)");
    }

    static String permission(String method, String path) {
        if (path.contains("/attachments/")) return "TICKET_CONVERSATION_VIEW";
        if (method.equals("GET")) return "TICKET_QUEUE_VIEW";
        return switch (path.substring(path.lastIndexOf('/') + 1)) {
            case "claim" -> "TICKET_CLAIM";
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
        byte[] body = ("{\"code\":\"" + code + "\",\"message\":\"Unable to process Care request.\",\"requestId\":\"" + UUID.randomUUID() + "\",\"errors\":[]}").getBytes(StandardCharsets.UTF_8);
        return ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json").body(body);
    }

    private static final class LimitedBody implements HttpResponse.BodySubscriber<byte[]> {
        private final HttpResponse.BodySubscriber<byte[]> delegate = HttpResponse.BodySubscribers.ofByteArray();
        private Flow.Subscription subscription;
        private long bytes;
        private boolean done;
        @Override public CompletionStage<byte[]> getBody() { return delegate.getBody(); }
        @Override public void onSubscribe(Flow.Subscription value) { subscription = value; delegate.onSubscribe(value); }
        @Override public void onNext(List<ByteBuffer> buffers) {
            if (done) return;
            for (var buffer : buffers) bytes += buffer.remaining();
            if (bytes > (1 << 20)) { done = true; subscription.cancel(); delegate.onError(new IOException("response limit")); }
            else delegate.onNext(buffers);
        }
        @Override public void onError(Throwable error) { if (!done) { done = true; delegate.onError(error); } }
        @Override public void onComplete() { if (!done) { done = true; delegate.onComplete(); } }
    }
}
