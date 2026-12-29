package com.hvduong.identity.application.account.impl;

import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.time.OffsetDateTime;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.Optional;
import java.util.UUID;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.http.HttpEntity;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.stereotype.Service;
import org.springframework.util.LinkedMultiValueMap;
import org.springframework.util.MultiValueMap;
import org.springframework.web.client.HttpStatusCodeException;
import org.springframework.web.client.RestTemplate;

import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import com.hvduong.identity.application.account.AuthenticationService;
import com.hvduong.identity.application.audit.AuditService;
import com.hvduong.identity.application.dto.response.AuthUrlResponse;
import com.hvduong.identity.application.dto.response.BffCallbackResult;
import com.hvduong.identity.application.dto.response.SessionResponse;
import com.hvduong.identity.common.constant.IdentityConstants;
import com.hvduong.identity.common.enums.PrincipalType;
import com.hvduong.identity.common.enums.ProvisioningStatus;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.keycloak.KeycloakAdminClient;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.hvduong.identity.infrastructure.session.AuthStateStore;
import com.hvduong.identity.infrastructure.session.BffSession;
import com.hvduong.identity.infrastructure.session.BffSessionStore;
import com.hvduong.identity.security.pkce.PkceUtil;

import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;

@Slf4j
@Service
@RequiredArgsConstructor
public class AuthenticationServiceImpl implements AuthenticationService {
    private static final String REGISTRATION_STATE_PREFIX = "omama-register.";

    private final RestTemplate restTemplate;
    private final IdentityPrincipalMapper principalMapper;
    private final AuditService auditService;
    private final ObjectMapper objectMapper;
    private final AuthStateStore authStateStore;
    private final BffSessionStore bffSessionStore;
    private final KeycloakAdminClient keycloakAdminClient;

    @Value("${keycloak.server-url}")
    private String serverUrl;

    @Value("${keycloak.public-url:${keycloak.server-url}}")
    private String publicUrl;

    @Value("${keycloak.realm}")
    private String realm;

    @Value("${keycloak.public-client-id:frontend-web}")
    private String publicClientId;

    @Value("${keycloak.redirect-uri:http://localhost:8016/api/v1/public/auth/callback}")
    private String redirectUri;

    @Value("${keycloak.scope:openid}")
    private String authScope = "openid";

    @Value("${app.frontend-url:http://localhost:3000}")
    private String defaultFrontendUrl;

    @Value("${ACCESS_TOKEN_LIFESPAN_SECONDS:900}")
    private long accessTokenLifespanSeconds = 900L;

    @Value("${REFRESH_TOKEN_LIFESPAN_SECONDS:2592000}")
    private long refreshTokenLifespanSeconds = 2592000L;

    @Value("${keycloak.mobile-client-id:mobile-app}") private String mobileClientId="mobile-app";
    @Value("${keycloak.mobile-redirect-uri:}") private String mobileRedirectUri="";

    @Override
    public AuthUrlResponse initiateLogin(String clientRedirectUri, String provider) {
        String finalRedirectUri = (clientRedirectUri != null && !clientRedirectUri.isBlank()) 
                ? clientRedirectUri 
                : getDefaultFrontendUrl();

        boolean nativeClient=mobileRedirectUri!=null && !mobileRedirectUri.isBlank() && mobileRedirectUri.equals(finalRedirectUri);
        String authorizationRedirect=nativeClient?mobileRedirectUri:redirectUri;
        String clientId=nativeClient?mobileClientId:publicClientId;
        java.net.URI destination = java.net.URI.create(finalRedirectUri);
        java.net.URI frontend = java.net.URI.create(getDefaultFrontendUrl());
        if (!nativeClient && (!java.util.Objects.equals(destination.getScheme(), frontend.getScheme())
                || !java.util.Objects.equals(destination.getRawAuthority(), frontend.getRawAuthority())
                || destination.getUserInfo() != null)) {
            throw new IllegalArgumentException("Địa chỉ quay lại phải thuộc Frontend đã cấu hình.");
        }

        String codeVerifier = PkceUtil.generateCodeVerifier();
        String codeChallenge = PkceUtil.generateCodeChallenge(codeVerifier);
        String returnPath = destination.normalize().getPath();
        boolean offersRegistration = !nativeClient && !"/admin".equals(returnPath) && !returnPath.startsWith("/admin/");
        // The marker only controls the theme. The full randomized state still binds the callback.
        String state = (offersRegistration ? REGISTRATION_STATE_PREFIX : "") + PkceUtil.generateState();

        authStateStore.save(state, codeVerifier, finalRedirectUri, clientId, authorizationRedirect, nativeClient);

        String authEndpoint = buildAuthEndpoint();
        StringBuilder urlBuilder = new StringBuilder(authEndpoint);
        urlBuilder.append("?response_type=code")
                .append("&client_id=").append(clientId)
                .append("&redirect_uri=").append(URLEncoder.encode(authorizationRedirect, StandardCharsets.UTF_8))
                .append("&scope=").append(URLEncoder.encode(authScope != null && !authScope.isBlank() ? authScope : "openid", StandardCharsets.UTF_8))
                .append("&state=").append(URLEncoder.encode(state, StandardCharsets.UTF_8))
                .append("&code_challenge=").append(URLEncoder.encode(codeChallenge, StandardCharsets.UTF_8))
                .append("&code_challenge_method=S256");

        if (provider != null && !provider.isBlank()) {
            urlBuilder.append("&kc_idp_hint=").append(URLEncoder.encode(provider.toLowerCase(), StandardCharsets.UTF_8));
        }

        return AuthUrlResponse.builder()
                .authorizationUrl(urlBuilder.toString())
                .state(state)
                .build();
    }

    @Override
    public BffCallbackResult handleCallback(String code, String state) {
        AuthStateStore.PendingAuthState pendingState = authStateStore.consume(state)
                .orElseThrow(() -> new IllegalArgumentException("Trạng thái xác thực (state) không hợp lệ hoặc đã hết hạn."));

        String tokenUrl = buildTokenEndpoint();
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_FORM_URLENCODED);

        MultiValueMap<String, String> body = new LinkedMultiValueMap<>();
        body.add("grant_type", "authorization_code");
        body.add("client_id", pendingState.getClientId()!=null?pendingState.getClientId():publicClientId);
        body.add("code", code);
        body.add("redirect_uri", pendingState.getAuthorizationRedirectUri()!=null?pendingState.getAuthorizationRedirectUri():redirectUri);
        body.add("code_verifier", pendingState.getCodeVerifier());

        HttpEntity<MultiValueMap<String, String>> entity = new HttpEntity<>(body, headers);

        try {
            ResponseEntity<String> response = restTemplate.postForEntity(tokenUrl, entity, String.class);
            JsonNode root = objectMapper.readTree(response.getBody());

            String accessToken = root.path("access_token").asText();
            String refreshToken = root.path("refresh_token").asText();
            long expiresIn = root.path("expires_in").asLong(accessTokenLifespanSeconds);
            long refreshExpiresIn = root.path("refresh_expires_in").asLong(refreshTokenLifespanSeconds);

            BffSession session = establishSession(accessToken, refreshToken, expiresIn, refreshExpiresIn,
                    root.has("id_token") && !root.path("id_token").asText().isBlank() ? root.path("id_token").asText() : null,
                    pendingState.isNativeClient(),
                    pendingState.getClientId() != null ? pendingState.getClientId() : publicClientId,
                    null);
            return BffCallbackResult.builder()
                    .session(session)
                    .redirectUri(pendingState.getRedirectUri())
                    .build();

        } catch (HttpStatusCodeException ex) {
            log.warn("Keycloak authorization code exchange failed: status={}, body={}", ex.getStatusCode(), ex.getResponseBodyAsString());
            auditService.recordAudit("ANONYMOUS", null, null, "LOGIN_FAILED", "AUTH", null, "FAILURE",
                    null, null, null, Map.of("statusCode", ex.getStatusCode().toString()));
            throw new IllegalArgumentException("Không thể xác thực mã đăng nhập từ Identity Provider.");
        } catch (IllegalStateException ex) {
            throw ex;
        } catch (Exception ex) {
            log.error("Unexpected error during authorization callback", ex);
            throw new RuntimeException("Lỗi hệ thống trong quá trình xử lý đăng nhập, vui lòng thử lại sau.", ex);
        }
    }


    private BffSession establishSession(String accessToken, String refreshToken, long expiresIn, long refreshExpiresIn,
                                        String idToken, boolean nativeClient, String oauthClientId, String auditChannel) {
        String subject = extractClaim(accessToken, IdentityConstants.CLAIM_SUB);
        String email = null;
        if (idToken != null && !idToken.isBlank()) {
            email = extractClaim(idToken, IdentityConstants.CLAIM_EMAIL);
        }
        if (email == null || email.isBlank()) {
            email = extractClaim(accessToken, IdentityConstants.CLAIM_EMAIL);
        }
        if (email == null || email.isBlank()) {
            email = extractClaim(accessToken, IdentityConstants.CLAIM_PREFERRED_USERNAME);
        }
        if ((email == null || email.isBlank()) && keycloakAdminClient != null && subject != null) {
            email = keycloakAdminClient.getUserById(subject)
                    .map(org.keycloak.representations.idm.UserRepresentation::getEmail)
                    .orElse(null);
        }

        IdentityPrincipalRow principal = principalMapper.findBySubject(subject);
        if (principal != null) {
            if (ProvisioningStatus.SUSPENDED.matches(principal.getProvisioningStatus())) {
                log.warn("Blocked login attempt for suspended user subject={}", subject);
                auditService.recordAudit(auditActor(principal), principal.getPrincipalId(), null, "LOGIN_BLOCKED_SUSPENDED",
                        "AUTH", principal.getPrincipalId().toString(), "FAILURE", null, null, null,
                        Map.of("subject", subject, "reason", "ACCOUNT_SUSPENDED"));
                throw new IllegalStateException("Tài khoản của bạn đã bị tạm khóa. Vui lòng liên hệ quản trị viên.");
            }

            Map<String, Object> details = new LinkedHashMap<>();
            details.put("email", email != null ? email : "");
            if (auditChannel != null) {
                details.put("channel", auditChannel);
            }
            auditService.recordAudit(auditActor(principal), principal.getPrincipalId(), null, "LOGIN_SUCCESS",
                    "AUTH", subject, "SUCCESS", null, null, null, details);
        } else {
            // JIT Provisioning (Just-In-Time)
            UUID newPrincipalId = UUID.randomUUID();
            OffsetDateTime now = OffsetDateTime.now();
            principal = new IdentityPrincipalRow();
            principal.setPrincipalId(newPrincipalId);
            principal.setIdpIssuer(publicUrl + "/realms/" + realm);
            principal.setIdpSubject(subject);
            principal.setPrincipalType(PrincipalType.CUSTOMER.name());
            principal.setProvisioningStatus(ProvisioningStatus.ACTIVE.name());
            principal.setCreatedAt(now);
            principal.setUpdatedAt(now);
            principal.setVersion(0L);

            principalMapper.insert(principal);
            log.info("JIT provisioned new user principalId={} subject={}", newPrincipalId, subject);

            if (keycloakAdminClient != null && subject != null) {
                try {
                    keycloakAdminClient.setUserAttribute(subject, IdentityConstants.ATTR_APP_USER_ID, newPrincipalId.toString());
                    keycloakAdminClient.setUserAttribute(subject, IdentityConstants.ATTR_PRINCIPAL_TYPE, PrincipalType.CUSTOMER.name());
                } catch (Exception ex) {
                    log.warn("Failed to set Keycloak attributes for JIT customer [subject={}]", subject, ex);
                }
            }

            Map<String, Object> details = new LinkedHashMap<>();
            details.put("email", email != null ? email : "");
            if (auditChannel != null) {
                details.put("channel", auditChannel);
            }
            auditService.recordAudit(PrincipalType.CUSTOMER.name(), newPrincipalId, null, "JIT_PROVISION_SUCCESS",
                    "AUTH", subject, "SUCCESS", null, null, null, details);
        }

        BffSession session = bffSessionStore.createSession(
                subject,
                principal.getPrincipalId(),
                email,
                accessToken,
                refreshToken,
                expiresIn,
                refreshExpiresIn
        );

        session.setNativeClient(nativeClient);
        session.setOauthClientId(oauthClientId);
        return session;
    }

    @Override
    public BffSession createPasswordSession(String email, String password, boolean nativeClient) {
        if (email == null || email.isBlank() || password == null || password.isBlank()) {
            throw new IllegalArgumentException("Email hoặc mật khẩu không đúng.");
        }
        String oauthClientId = nativeClient ? mobileClientId : publicClientId;
        String tokenUrl = buildTokenEndpoint();
        HttpHeaders headers = new HttpHeaders();
        headers.setContentType(MediaType.APPLICATION_FORM_URLENCODED);
        MultiValueMap<String, String> body = new LinkedMultiValueMap<>();
        body.add("grant_type", "password");
        body.add("client_id", oauthClientId);
        body.add("username", email.trim().toLowerCase(Locale.ROOT));
        body.add("password", password);
        try {
            ResponseEntity<String> response = restTemplate.postForEntity(tokenUrl, new HttpEntity<>(body, headers), String.class);
            JsonNode root = objectMapper.readTree(response.getBody());
            String accessToken = root.path("access_token").asText();
            if (accessToken == null || accessToken.isBlank()) {
                throw new IllegalArgumentException("Email hoặc mật khẩu không chính xác.");
            }
            return establishSession(accessToken, root.path("refresh_token").asText(),
                    root.path("expires_in").asLong(accessTokenLifespanSeconds),
                    root.path("refresh_expires_in").asLong(refreshTokenLifespanSeconds),
                    root.has("id_token") && !root.path("id_token").asText().isBlank() ? root.path("id_token").asText() : null,
                    nativeClient, oauthClientId, "register-auto-login");
        } catch (HttpStatusCodeException ex) {
            log.warn("Password session exchange failed: status={}", ex.getStatusCode());
            Map<String, Object> details = new LinkedHashMap<>();
            details.put("channel", "register-auto-login");
            details.put("statusCode", ex.getStatusCode().toString());
            auditService.recordAudit("ANONYMOUS", null, null, "LOGIN_FAILED", "AUTH", null, "FAILURE",
                    null, null, null, details);
            throw new IllegalArgumentException("Email hoặc mật khẩu không chính xác.");
        } catch (IllegalArgumentException | IllegalStateException ex) {
            throw ex;
        } catch (Exception ex) {
            log.error("Unexpected error during password session creation", ex);
            throw new RuntimeException("Lỗi hệ thống trong quá trình tạo phiên, vui lòng thử lại sau.", ex);
        }
    }

    @Override
    public String resolveErrorRedirectUri(String state, String error, String errorDescription) {
        String baseRedirectUri = getDefaultFrontendUrl() + "/login";
        if (state != null && !state.isBlank()) {
            Optional<AuthStateStore.PendingAuthState> pendingOpt = authStateStore.consume(state);
            if (pendingOpt.isPresent() && pendingOpt.get().getRedirectUri() != null && !pendingOpt.get().getRedirectUri().isBlank()) {
                AuthStateStore.PendingAuthState pending = pendingOpt.get();
                baseRedirectUri = pending.getRedirectUri();
                if ("omama_register".equals(error) && !pending.isNativeClient() && state.startsWith(REGISTRATION_STATE_PREFIX)) {
                    java.net.URI destination = java.net.URI.create(baseRedirectUri);
                    String returnPath = destination.getRawPath();
                    if (returnPath.isEmpty()) returnPath = "/";
                    if (destination.getRawQuery() != null) returnPath += "?" + destination.getRawQuery();
                    if (destination.getRawFragment() != null) returnPath += "#" + destination.getRawFragment();
                    return destination.resolve("/register").toString()
                            + "?returnUrl=" + URLEncoder.encode(returnPath, StandardCharsets.UTF_8);
                }
            }
        }
        StringBuilder sb = new StringBuilder(baseRedirectUri);
        sb.append(baseRedirectUri.contains("?") ? "&" : "?")
          .append("error=").append(URLEncoder.encode(error != null ? error : "auth_failed", StandardCharsets.UTF_8));
        if (errorDescription != null && !errorDescription.isBlank()) {
            sb.append("&error_description=").append(URLEncoder.encode(errorDescription, StandardCharsets.UTF_8));
        }
        return sb.toString();
    }

    @Override
    public SessionResponse getSessionInfo(UUID sessionId) {
        if (sessionId == null) {
            return SessionResponse.builder().isAuthenticated(false).build();
        }

        Optional<BffSession> sessionOpt = bffSessionStore.getSession(sessionId);
        if (sessionOpt.isEmpty()) {
            return SessionResponse.builder().isAuthenticated(false).build();
        }

        BffSession session = sessionOpt.get();
        if (session.isRefreshTokenExpired()) {
            bffSessionStore.removeSession(sessionId);
            return SessionResponse.builder().isAuthenticated(false).build();
        }

        if (session.shouldRefreshAccessToken()) {
            try {
                session = refreshSession(sessionId);
            } catch (Exception e) {
                log.warn("Auto-refresh session failed for sessionId={}: {}", sessionId, e.getMessage());
                if (session.isAccessTokenExpired()) {
                    return SessionResponse.builder().isAuthenticated(false).build();
                }
            }
        }

        return SessionResponse.builder()
                .sessionId(session.getPublicId())
                .principalId(session.getPrincipalId())
                .email(session.getEmail())
                .isAuthenticated(true)
                .expiresAt(session.getAccessTokenExpiresAt())
                .build();
    }

    @Override
    public BffSession refreshSession(UUID sessionId) {
        if (sessionId == null) {
            throw new IllegalArgumentException("Phiên đăng nhập không tồn tại hoặc đã hết hạn.");
        }

        BffSession session = bffSessionStore.getSession(sessionId)
                .orElseThrow(() -> new IllegalArgumentException("Phiên đăng nhập không tồn tại hoặc đã hết hạn."));

        if (session.isRefreshTokenExpired()) {
            bffSessionStore.removeSession(sessionId);
            throw new IllegalArgumentException("Phiên làm việc đã hết hạn. Vui lòng đăng nhập lại.");
        }

        long initialTokenVersion = session.getTokenVersion();
        java.util.concurrent.locks.ReentrantLock lock = bffSessionStore.getLock(sessionId);
        lock.lock();
        try {
            // Re-fetch current session state inside lock
            BffSession currentSession = bffSessionStore.getSession(sessionId)
                    .orElseThrow(() -> new IllegalArgumentException("Phiên đăng nhập không tồn tại hoặc đã hết hạn."));

            if (currentSession.isRefreshTokenExpired()) {
                bffSessionStore.removeSession(sessionId);
                throw new IllegalArgumentException("Phiên làm việc đã hết hạn. Vui lòng đăng nhập lại.");
            }

            // In-flight mutex / coalescing:
            // If another thread already rotated the token while this thread was waiting for lock,
            // and the access token is fresh (not needing proactive refresh), reuse it immediately!
            if (currentSession.getTokenVersion() > initialTokenVersion && !currentSession.isAccessTokenExpired()) {
                log.debug("Session {} was already refreshed by another concurrent thread (v{} -> v{}), reusing fresh token",
                        sessionId, initialTokenVersion, currentSession.getTokenVersion());
                return currentSession;
            }

            String currentRefreshToken = currentSession.getRefreshToken();
            String tokenUrl = buildTokenEndpoint();
            HttpHeaders headers = new HttpHeaders();
            headers.setContentType(MediaType.APPLICATION_FORM_URLENCODED);

            MultiValueMap<String, String> body = new LinkedMultiValueMap<>();
            body.add("grant_type", "refresh_token");
            body.add("client_id", currentSession.getOauthClientId() != null ? currentSession.getOauthClientId() : publicClientId);
            body.add("refresh_token", currentRefreshToken);

            HttpEntity<MultiValueMap<String, String>> entity = new HttpEntity<>(body, headers);

            try {
                ResponseEntity<String> response = restTemplate.postForEntity(tokenUrl, entity, String.class);
                JsonNode root = objectMapper.readTree(response.getBody());

                String newAccessToken = root.path("access_token").asText();
                String newRefreshToken = root.path("refresh_token").asText(currentRefreshToken);
                long expiresIn = root.path("expires_in").asLong(accessTokenLifespanSeconds);
                long refreshExpiresIn = root.path("refresh_expires_in").asLong(refreshTokenLifespanSeconds);

                bffSessionStore.updateTokens(sessionId, newAccessToken, newRefreshToken, expiresIn, refreshExpiresIn);
                return currentSession;

            } catch (HttpStatusCodeException ex) {
                log.warn("Keycloak refresh token failed: status={}, body={}", ex.getStatusCode(), ex.getResponseBodyAsString());

                // Graceful fallback for rotation race:
                // Check if session has been updated concurrently in another context
                BffSession latestSession = bffSessionStore.getSession(sessionId).orElse(null);
                if (latestSession != null && (!Objects.equals(latestSession.getRefreshToken(), currentRefreshToken)
                        || latestSession.getTokenVersion() > initialTokenVersion)) {
                    log.info("Concurrent refresh detected: session {} was rotated successfully by another caller, reusing fresh tokens", sessionId);
                    return latestSession;
                }

                bffSessionStore.removeSession(sessionId);
                throw new IllegalArgumentException("Không thể làm mới phiên đăng nhập. Vui lòng đăng nhập lại.");
            } catch (Exception ex) {
                log.error("Unexpected error during refresh token", ex);
                throw new RuntimeException("Không thể làm mới phiên đăng nhập.", ex);
            }
        } finally {
            lock.unlock();
        }
    }

    @Override
    public void logout(UUID sessionId) {
        if (sessionId == null) return;

        Optional<BffSession> sessionOpt = bffSessionStore.getSession(sessionId);
        if (sessionOpt.isPresent()) {
            BffSession session = sessionOpt.get();
            try {
                String logoutUrl = buildLogoutEndpoint();
                HttpHeaders headers = new HttpHeaders();
                headers.setContentType(MediaType.APPLICATION_FORM_URLENCODED);

                MultiValueMap<String, String> body = new LinkedMultiValueMap<>();
                body.add("client_id", session.getOauthClientId()!=null?session.getOauthClientId():publicClientId);
                body.add("refresh_token", session.getRefreshToken());

                HttpEntity<MultiValueMap<String, String>> entity = new HttpEntity<>(body, headers);
                restTemplate.postForEntity(logoutUrl, entity, String.class);
                log.info("Revoked Keycloak tokens for authenticated session");
            } catch (Exception ex) {
                log.warn("Error revoking tokens on Keycloak for authenticated session");
            }

            bffSessionStore.removeSession(sessionId);
            auditService.recordAudit(auditActor(principalMapper.findById(session.getPrincipalId())), session.getPrincipalId(), null, "LOGOUT_SUCCESS",
                    "AUTH", session.getIdpSubject(), "SUCCESS", null, null, null, Map.of("email", session.getEmail() != null ? session.getEmail() : ""));
        }
    }

    /**
     * URL cho TRÌNH DUYỆT mở (trang đăng nhập Keycloak) — ưu tiên dùng public-url, fallback về server-url.
     */
    private String getDefaultFrontendUrl() {
        if (defaultFrontendUrl == null || defaultFrontendUrl.isBlank()) {
            return "http://localhost:3000";
        }
        return defaultFrontendUrl.endsWith("/") 
                ? defaultFrontendUrl.substring(0, defaultFrontendUrl.length() - 1) 
                : defaultFrontendUrl;
    }

    private String buildAuthEndpoint() {
        String url = (publicUrl != null && !publicUrl.isBlank()) ? publicUrl : serverUrl;
        String baseUrl = url.endsWith("/") ? url.substring(0, url.length() - 1) : url;
        return baseUrl + "/realms/" + realm + "/protocol/openid-connect/auth";
    }

    /**
     * URL cho BACKEND gọi nội bộ (đổi code lấy token) — dùng server-url.
     */
    private String buildTokenEndpoint() {
        String baseUrl = serverUrl.endsWith("/") ? serverUrl.substring(0, serverUrl.length() - 1) : serverUrl;
        return baseUrl + "/realms/" + realm + "/protocol/openid-connect/token";
    }

    private String buildLogoutEndpoint() {
        String baseUrl = serverUrl.endsWith("/") ? serverUrl.substring(0, serverUrl.length() - 1) : serverUrl;
        return baseUrl + "/realms/" + realm + "/protocol/openid-connect/logout";
    }

    private String auditActor(IdentityPrincipalRow principal) {
        if (principal == null) return "SYSTEM";
        return PrincipalType.EMPLOYEE.matches(principal.getPrincipalType())
                ? PrincipalType.EMPLOYEE.name()
                : PrincipalType.CUSTOMER.name();
    }

    private String extractClaim(String jwtToken, String claimName) {
        try {
            String[] parts = jwtToken.split("\\.");
            if (parts.length < 2) return null;
            byte[] decodedBytes = Base64.getUrlDecoder().decode(parts[1]);
            JsonNode payloadNode = objectMapper.readTree(new String(decodedBytes, StandardCharsets.UTF_8));
            return payloadNode.path(claimName).asText(null);
        } catch (Exception e) {
            log.debug("Could not decode claim {} from JWT", claimName, e);
            return null;
        }
    }
}
