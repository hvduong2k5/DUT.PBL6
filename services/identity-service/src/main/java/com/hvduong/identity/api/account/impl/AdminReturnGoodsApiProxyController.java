package com.hvduong.identity.api.account.impl;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JsonNode;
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
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.ByteBuffer;
import java.nio.charset.CodingErrorAction;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Collections;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletionStage;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Flow;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/** Dedicated warehouse custody relay; never grants Care reviewers Inventory authority. */
@RestController
@RequiredArgsConstructor
public class AdminReturnGoodsApiProxyController {
    private static final String PREFIX = "/api/v1/admin/return-goods-api";
    private final IdentityPrincipalMapper principals;
    private final ObjectMapper json = new ObjectMapper();
    @Value("${app.return-goods-api.enabled:false}") private boolean enabled;
    @Value("${app.return-goods-api.examinations-enabled:false}") private boolean examinationsEnabled;
    @Value("${app.return-goods-api.url:}") private String upstreamUrl;
    @Value("${app.return-goods-api.warehouse-id:}") private String warehouseID;
    @Value("${app.return-goods-api.allow-insecure-http:false}") private boolean allowHttp;
    private final HttpClient client = HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(3)).followRedirects(HttpClient.Redirect.NEVER).build();

    @RequestMapping(value = PREFIX + "/**", method = {RequestMethod.GET, RequestMethod.POST})
    @PreAuthorize("hasAuthority('RETURN_GOODS_VIEW')")
    public ResponseEntity<byte[]> forward(@AuthenticationPrincipal Jwt jwt, HttpServletRequest request) throws IOException {
        return relay(jwt, request, false);
    }

    @RequestMapping(value = PREFIX + "/requests/{requestID}/examination", method = {RequestMethod.GET, RequestMethod.POST})
    @PreAuthorize("hasAuthority('RETURN_GOODS_INSPECTION_VIEW')")
    public ResponseEntity<byte[]> forwardExamination(@AuthenticationPrincipal Jwt jwt, HttpServletRequest request) throws IOException {
        return relay(jwt, request, true);
    }

    private ResponseEntity<byte[]> relay(Jwt jwt, HttpServletRequest request, boolean examination) throws IOException {
        if (!(examination ? examinationsEnabled : enabled)) return error(404, "NOT_FOUND");
        if (warehouseID == null || !warehouseID.matches(ReturnGoodsPayload.ID)) return error(503, "RETURN_GOODS_UNAVAILABLE");
        if (jwt == null || jwt.getIssuer() == null) return error(401, "UNAUTHENTICATED");
        var principal = principals.findByIssuerAndSubject(jwt.getIssuer().toString(), jwt.getSubject());
        if (principal == null || !"EMPLOYEE".equals(principal.getPrincipalType()) || !"ACTIVE".equals(principal.getProvisioningStatus())
                || !"EMPLOYEE".equals(jwt.getClaimAsString("principal_type"))
                || !principal.getPrincipalId().toString().equals(jwt.getClaimAsString("user_id"))) return error(403, "FORBIDDEN");
        String uri = request.getRequestURI();
        String suffix = examination ? "/examination" : "/goods-receipt";
        if (!uri.matches(PREFIX + "/requests/" + ReturnGoodsPayload.ID + suffix)) return error(404, "NOT_FOUND");
        String requestID = uri.substring((PREFIX + "/requests/").length()).split("/")[0];
        boolean post = request.getMethod().equals("POST");
        if (!post && !request.getMethod().equals("GET")) return error(404, "NOT_FOUND");
        List<String> grants = jwt.getClaimAsStringList("permission_grants");
        if (!grant(grants, examination ? "RETURN_GOODS_INSPECTION_VIEW" : "RETURN_GOODS_VIEW")
                || post && !grant(grants, examination ? "RETURN_GOODS_INSPECT" : "RETURN_GOODS_RECEIVE")) return error(403, "FORBIDDEN");
        if (request.getQueryString() != null) return error(400, "INVALID_QUERY");
        byte[] body = new byte[0]; String key = null; JsonNode command = null;
        if (post) {
            if (Collections.list(request.getHeaders("Content-Type")).size() != 1 || request.getContentType() == null
                    || !request.getContentType().split(";", 2)[0].strip().equals("application/json")) return error(415, "UNSUPPORTED_MEDIA_TYPE");
            key = request.getHeader("Idempotency-Key");
            if (Collections.list(request.getHeaders("Idempotency-Key")).size() != 1 || key == null || !key.matches("[!-~]{16,128}") || key.contains(",")) return error(400, "IDEMPOTENCY_KEY_REQUIRED");
            body = request.getInputStream().readNBytes(16385);
            if (body.length > 16384) return error(413, "REQUEST_TOO_LARGE");
            try { command = parse(body); if (!(examination ? ReturnExaminationPayload.command(command) : ReturnGoodsPayload.command(command))) return error(400, "INVALID_ARGUMENT"); }
            catch (IOException ex) { return error(400, "INVALID_ARGUMENT"); }
        } else if (request.getInputStream().readNBytes(1).length > 0) return error(400, "INVALID_ARGUMENT");
        String traceparent = null;
        if (examination && post && request.getHeader("traceparent") != null) {
            traceparent = request.getHeader("traceparent");
            if (Collections.list(request.getHeaders("traceparent")).size() != 1
                    || !traceparent.matches("00-(?!0{32})[0-9a-f]{32}-(?!0{16})[0-9a-f]{16}-[0-9a-f]{2}")) return error(400, "INVALID_ARGUMENT");
        }
        URI base;
        try {
            base = URI.create(upstreamUrl == null ? "" : upstreamUrl);
            if (base.getHost() == null || base.getRawUserInfo() != null || base.getRawQuery() != null || base.getRawFragment() != null
                    || !(base.getRawPath().isEmpty() || base.getRawPath().equals("/"))
                    || !("https".equals(base.getScheme()) || allowHttp && "http".equals(base.getScheme()))) throw new IllegalArgumentException();
        } catch (IllegalArgumentException ex) { return error(503, "RETURN_GOODS_UNAVAILABLE"); }
        URI target = URI.create(base.toString().replaceAll("/$", "") + "/api/v1/admin/inventory/return-inspections/" + requestID + suffix);
        var builder = HttpRequest.newBuilder(target).timeout(Duration.ofSeconds(8)).header("Accept", "application/json")
                .header("Authorization", "Bearer " + jwt.getTokenValue());
        if (post) builder.header("Content-Type", "application/json").header("Idempotency-Key", key).POST(HttpRequest.BodyPublishers.ofByteArray(body));
        else builder.GET();
        if (traceparent != null) builder.header("traceparent", traceparent);
        var pending = client.sendAsync(builder.build(), info -> new LimitedBody());
        try {
            var response = pending.get(8, TimeUnit.SECONDS); int status = response.statusCode();
            if (status >= 300 && status < 400) return error(502, "RETURN_GOODS_INVALID_RESPONSE");
            if (status >= 400) {
                var result = ResponseEntity.status(Set.of(400, 401, 403, 404, 409, 413, 415, 429, 503).contains(status) ? status : 502)
                        .header("Cache-Control", "no-store").header("Content-Type", "application/json");
                response.headers().firstValue("retry-after").filter(s -> s.matches("[0-9]{1,6}")).ifPresent(s -> result.header("Retry-After", s));
                return result.body(error(status, "RETURN_GOODS_UPSTREAM_ERROR").getBody());
            }
            if (!(status == 200 || post && status == 201) || !response.headers().firstValue("content-type").orElse("").split(";", 2)[0].strip().equals("application/json")) return error(502, "RETURN_GOODS_INVALID_RESPONSE");
            JsonNode envelope;
            try { envelope = parse(response.body()); } catch (IOException ex) { return error(502, "RETURN_GOODS_INVALID_RESPONSE"); }
            if (!ReturnGoodsPayload.fields(envelope, "data")) return error(502, "RETURN_GOODS_INVALID_RESPONSE");
            JsonNode data = envelope.path("data");
            if (examination) {
                if (!(post ? ReturnExaminationPayload.recorded(data, requestID, warehouseID, principal.getPrincipalId().toString(), command)
                        : ReturnExaminationPayload.context(data, requestID, warehouseID))) return error(502, "RETURN_GOODS_INVALID_RESPONSE");
            } else if (post) {
                if (!ReturnGoodsPayload.receipt(data, requestID, warehouseID)
                        || !data.path("received_by").asText().equals(principal.getPrincipalId().toString())
                        || !data.path("scope_hash").equals(command.path("scope_hash"))
                        || !ReturnGoodsPayload.quantities(data.path("lines")).equals(ReturnGoodsPayload.quantities(command.path("lines")))) return error(502, "RETURN_GOODS_INVALID_RESPONSE");
            } else if (!ReturnGoodsPayload.context(data, requestID, warehouseID)) return error(502, "RETURN_GOODS_INVALID_RESPONSE");
            return ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json").body(response.body());
        } catch (TimeoutException ex) { pending.cancel(true); return error(503, "RETURN_GOODS_UNAVAILABLE"); }
        catch (ExecutionException ex) { return error(502, "RETURN_GOODS_INVALID_RESPONSE"); }
        catch (InterruptedException ex) { pending.cancel(true); Thread.currentThread().interrupt(); return error(503, "RETURN_GOODS_UNAVAILABLE"); }
    }
    private boolean grant(List<String> grants, String permission) {
        return grants != null && (grants.contains(permission + "#GLOBAL") || grants.contains(permission + "#WAREHOUSE#" + warehouseID));
    }
    private JsonNode parse(byte[] bytes) throws IOException {
        String text = StandardCharsets.UTF_8.newDecoder().onMalformedInput(CodingErrorAction.REPORT).onUnmappableCharacter(CodingErrorAction.REPORT).decode(ByteBuffer.wrap(bytes)).toString();
        return json.reader().with(JsonParser.Feature.STRICT_DUPLICATE_DETECTION).with(DeserializationFeature.FAIL_ON_TRAILING_TOKENS).readTree(text);
    }
    private ResponseEntity<byte[]> error(int status, String code) {
        return ResponseEntity.status(status).header("Cache-Control", "no-store").header("Content-Type", "application/json")
                .body(("{\"code\":\"" + code + "\",\"message\":\"Return goods operation could not be confirmed. Retain the original command.\",\"requestId\":\"" + UUID.randomUUID() + "\",\"errors\":[]}").getBytes(StandardCharsets.UTF_8));
    }
    private static final class LimitedBody implements HttpResponse.BodySubscriber<byte[]> {
        private final HttpResponse.BodySubscriber<byte[]> delegate = HttpResponse.BodySubscribers.ofByteArray();
        private Flow.Subscription subscription; private long bytes; private boolean done;
        @Override public CompletionStage<byte[]> getBody() { return delegate.getBody(); }
        @Override public void onSubscribe(Flow.Subscription value) { subscription = value; delegate.onSubscribe(value); }
        @Override public void onNext(List<ByteBuffer> values) {
            if (done) return;
            for (var value : values) bytes += value.remaining();
            if (bytes > 32768) { done = true; subscription.cancel(); delegate.onError(new IOException("Response limit exceeded")); }
            else delegate.onNext(values);
        }
        @Override public void onError(Throwable e) { if (!done) { done = true; delegate.onError(e); } }
        @Override public void onComplete() { if (!done) { done = true; delegate.onComplete(); } }
    }
}
