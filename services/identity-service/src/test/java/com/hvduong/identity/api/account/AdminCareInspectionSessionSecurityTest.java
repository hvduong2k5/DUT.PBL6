package com.hvduong.identity.api.account;

import com.hvduong.identity.api.account.impl.AdminCareApiProxyController;
import com.hvduong.identity.application.account.AuthenticationService;
import com.hvduong.identity.domain.entity.IdentityPrincipalRow;
import com.hvduong.identity.infrastructure.persistence.mybatis.mapper.IdentityPrincipalMapper;
import com.hvduong.identity.infrastructure.session.BffSession;
import com.hvduong.identity.infrastructure.session.BffSessionStore;
import com.hvduong.identity.security.BffSessionAuthFilter;
import com.hvduong.identity.security.PrincipalAccess;
import com.hvduong.identity.security.SecurityConfig;
import com.sun.net.httpserver.HttpServer;
import jakarta.servlet.http.Cookie;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.autoconfigure.web.servlet.WebMvcTest;
import org.springframework.boot.test.mock.mockito.MockBean;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.security.oauth2.jwt.JwtDecoder;
import org.springframework.test.context.ContextConfiguration;
import org.springframework.test.util.ReflectionTestUtils;
import org.springframework.test.web.servlet.MockMvc;

import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.Mockito.when;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;

// Real Spring security/session/relay stack. Session store, JWT decoding, DB and Care are fixtures.
@WebMvcTest(properties = {"app.care-api.enabled=true", "app.care-api.staff-returns-enabled=true",
        "app.care-api.staff-inspection-requests-enabled=true", "app.care-api.staff-custody-read-enabled=true", "app.care-api.allow-insecure-http=true",
        "app.care-api.staff-examination-read-enabled=true", "app.frontend-url=https://web.test"})
@ContextConfiguration(classes = {AdminCareApiProxyController.class, SecurityConfig.class, PrincipalAccess.class, BffSessionAuthFilter.class})
class AdminCareInspectionSessionSecurityTest {
    @Autowired private MockMvc mvc;
    @Autowired private AdminCareApiProxyController controller;
    @MockBean private IdentityPrincipalMapper principals;
    @MockBean private BffSessionStore sessions;
    @MockBean private AuthenticationService authentication;
    @MockBean private JwtDecoder decoder;
    private final UUID sessionID = UUID.randomUUID();
    private final UUID actorID = UUID.randomUUID();
    private final String caseID = "11111111-1111-4111-8111-111111111111";
    private final String decisionID = "22222222-2222-4222-8222-222222222222";
    private final String path = "/api/v1/admin/care-returns-api/cases/" + caseID + "/inspection-request";
    private final AtomicInteger calls = new AtomicInteger();
    private final AtomicReference<String> credential = new AtomicReference<>();
    private final AtomicReference<String> cookie = new AtomicReference<>();
    private final AtomicReference<String> retryKey = new AtomicReference<>();
    private HttpServer server;

    private Jwt jwt(String... grants) {
        return Jwt.withTokenValue("session-staff-token").header("alg", "RS256").issuer("https://issuer.test/realm")
                .subject("employee").claim("principal_type", "EMPLOYEE").claim("user_id", actorID.toString())
                .claim("permission_grants", List.of(grants)).build();
    }

    private BffSession session(String token, Instant expiry) {
        return BffSession.builder().sessionId(sessionID).accessToken(token).accessTokenExpiresAt(expiry)
                .refreshTokenExpiresAt(Instant.now().plusSeconds(3600)).build();
    }

    @BeforeEach void setup() throws Exception {
        var row = new IdentityPrincipalRow(); row.setPrincipalId(actorID); row.setPrincipalType("EMPLOYEE"); row.setProvisioningStatus("ACTIVE");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(row);
        when(sessions.getSession(sessionID)).thenReturn(Optional.of(session("session-staff-token", Instant.now().plusSeconds(900))));
        when(decoder.decode("session-staff-token")).thenReturn(jwt("RETURN_CASE_VIEW#GLOBAL", "RETURN_CASE_REVIEW#GLOBAL"));
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/api/v1/admin/returns/cases/" + caseID + "/inspection-request", exchange -> {
            calls.incrementAndGet(); credential.set(exchange.getRequestHeaders().getFirst("Authorization"));
            cookie.set(exchange.getRequestHeaders().getFirst("Cookie")); retryKey.set(exchange.getRequestHeaders().getFirst("Idempotency-Key"));
            exchange.getRequestBody().readAllBytes();
            byte[] body = ("{\"data\":{\"contract_version\":\"inventory-return-inspection-receipt.v1\",\"request_id\":\"" + actorID
                    + "\",\"case_id\":\"" + caseID + "\",\"decision_id\":\"" + decisionID + "\",\"decision_version\":1,\"order_id\":\"" + actorID
                    + "\",\"reverse_shipment_id\":\"" + actorID + "\",\"scope_hash\":\"" + "a".repeat(64)
                    + "\",\"status\":\"REQUESTED\",\"revision\":1,\"created_at\":\"2026-01-01T00:00:00Z\"}}").getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(exchange.getRequestMethod().equals("POST") ? 201 : 200, body.length);
            exchange.getResponseBody().write(body); exchange.close();
        });
        server.createContext("/api/v1/admin/returns/cases/"+caseID+"/custody", exchange -> {
            calls.incrementAndGet();credential.set(exchange.getRequestHeaders().getFirst("Authorization"));
            cookie.set(exchange.getRequestHeaders().getFirst("Cookie"));retryKey.set(exchange.getRequestHeaders().getFirst("Idempotency-Key"));
            byte[] body=CustodyFixture.payload(caseID,decisionID,true).getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type","application/json");exchange.sendResponseHeaders(200,body.length);exchange.getResponseBody().write(body);exchange.close();
        });
        server.createContext("/api/v1/admin/returns/cases/"+caseID+"/examination", exchange -> {
            calls.incrementAndGet();credential.set(exchange.getRequestHeaders().getFirst("Authorization"));
            cookie.set(exchange.getRequestHeaders().getFirst("Cookie"));retryKey.set(exchange.getRequestHeaders().getFirst("Idempotency-Key"));
            byte[] body=ExaminationFixture.payload(caseID,true).getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type","application/json");exchange.sendResponseHeaders(200,body.length);exchange.getResponseBody().write(body);exchange.close();
        }); server.start();
        ReflectionTestUtils.setField(controller, "upstreamUrl", "http://127.0.0.1:" + server.getAddress().getPort());
    }

    @AfterEach void stop() { if (server != null) server.stop(0); }

    @Test void examinationUsesExistingEmployeeSessionWithIndependentGateAndGlobalView() throws Exception {
        String examination=path.replace("inspection-request","examination");
        mvc.perform(get(examination)).andExpect(status().isUnauthorized()).andExpect(jsonPath("$.code").value("UNAUTHENTICATED")).andExpect(jsonPath("$.requestId").isNotEmpty());
        when(decoder.decode("session-staff-token")).thenReturn(jwt("RETURN_CASE_VIEW#BRANCH#BR-01"));
        mvc.perform(get(examination).cookie(new Cookie("OMAMA_SESSION",sessionID.toString()))).andExpect(status().isForbidden());
        when(decoder.decode("session-staff-token")).thenReturn(jwt("RETURN_CASE_VIEW#GLOBAL"));
        mvc.perform(get(examination).cookie(new Cookie("OMAMA_SESSION",sessionID.toString()))).andExpect(status().isOk()).andExpect(jsonPath("$.data.observation.disposition").value("QUARANTINE")).andExpect(header().string("Cache-Control","no-store"));
        assertThat(calls.get()).isEqualTo(1);assertThat(cookie.get()).isNull();assertThat(retryKey.get()).isNull();assertThat(credential.get()).isEqualTo("Bearer session-staff-token");
        ReflectionTestUtils.setField(controller,"staffExaminationReadEnabled",false);
        try { mvc.perform(get(examination).cookie(new Cookie("OMAMA_SESSION",sessionID.toString()))).andExpect(status().isNotFound()); }
        finally { ReflectionTestUtils.setField(controller,"staffExaminationReadEnabled",true); }
        when(principals.findByIssuerAndSubject("https://issuer.test/realm","employee")).thenReturn(null);
        mvc.perform(get(examination).cookie(new Cookie("OMAMA_SESSION",sessionID.toString()))).andExpect(status().isForbidden());
        assertThat(calls.get()).isEqualTo(1);
    }

    @Test void custodyUsesExistingSessionAndRejectsMissingScopeOrInactiveEmployee() throws Exception {
        String custody=path.replace("inspection-request","custody");
        mvc.perform(get(custody)).andExpect(status().isUnauthorized()).andExpect(jsonPath("$.code").value("UNAUTHENTICATED"));
        when(decoder.decode("session-staff-token")).thenReturn(jwt("RETURN_CASE_VIEW#BRANCH#BR-01"));
        mvc.perform(get(custody).cookie(new Cookie("OMAMA_SESSION",sessionID.toString()))).andExpect(status().isForbidden()).andExpect(jsonPath("$.code").value("FORBIDDEN"));
        when(decoder.decode("session-staff-token")).thenReturn(jwt("RETURN_CASE_VIEW#GLOBAL"));
        mvc.perform(get(custody).cookie(new Cookie("OMAMA_SESSION",sessionID.toString()))).andExpect(status().isOk()).andExpect(jsonPath("$.data.receipt.status").value("RECEIVED_PENDING_INSPECTION")).andExpect(header().string("Cache-Control","no-store"));
        assertThat(calls.get()).isEqualTo(1);assertThat(cookie.get()).isNull();assertThat(retryKey.get()).isNull();assertThat(credential.get()).isEqualTo("Bearer session-staff-token");
        when(principals.findByIssuerAndSubject("https://issuer.test/realm","employee")).thenReturn(null);
        mvc.perform(get(custody).cookie(new Cookie("OMAMA_SESSION",sessionID.toString()))).andExpect(status().isForbidden()).andExpect(jsonPath("$.code").value("FORBIDDEN"));
        assertThat(calls.get()).isEqualTo(1);
    }

    @Test void existingSessionAllowsReadAndExplicitSameOriginRegistrationWithoutNewLogin() throws Exception {
        mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isOk());
        mvc.perform(post(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString())).header("Origin", "https://web.test")
                .header("Idempotency-Key", "inspection-session-key-001").contentType("application/json")
                .content("{\"decision_id\":\"" + decisionID + "\"}")).andExpect(status().isCreated());
        assertThat(calls.get()).isEqualTo(2); assertThat(credential.get()).isEqualTo("Bearer session-staff-token");
        assertThat(cookie.get()).isNull(); assertThat(retryKey.get()).isEqualTo("inspection-session-key-001");
    }

    @Test void missingSessionForeignOriginAndInsufficientScopeNeverReachCare() throws Exception {
        mvc.perform(get(path)).andExpect(status().isUnauthorized()).andExpect(jsonPath("$.code").value("UNAUTHENTICATED"))
                .andExpect(jsonPath("$.requestId").isNotEmpty()).andExpect(header().string("Cache-Control", "no-store"));
        mvc.perform(post(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString())).header("Origin", "https://evil.test")
                .contentType("application/json").content("{}")).andExpect(status().isForbidden());
        when(decoder.decode("session-staff-token")).thenReturn(jwt("RETURN_CASE_VIEW#BRANCH#BR-01"));
        mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isForbidden());
        when(decoder.decode("session-staff-token")).thenReturn(jwt("RETURN_CASE_VIEW#GLOBAL"));
        mvc.perform(post(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString())).header("Origin", "https://web.test")
                .header("Idempotency-Key", "inspection-session-key-001").contentType("application/json")
                .content("{\"decision_id\":\"" + decisionID + "\"}")).andExpect(status().isForbidden());
        assertThat(calls.get()).isZero();
    }

    @Test void inactivePrincipalIsDeniedWithSharedErrorBeforeController() throws Exception {
        when(principals.findByIssuerAndSubject("https://issuer.test/realm", "employee")).thenReturn(null);
        mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isForbidden())
                .andExpect(jsonPath("$.code").value("FORBIDDEN")).andExpect(jsonPath("$.requestId").isNotEmpty());
        assertThat(calls.get()).isZero();
    }

    @Test void refreshedSessionIsUsedAndRevokedExpiredSessionCannotReachCare() throws Exception {
        when(sessions.getSession(sessionID)).thenReturn(Optional.of(session("expired-staff-token", Instant.now().minusSeconds(60))));
        when(authentication.refreshSession(sessionID)).thenReturn(session("session-staff-token", Instant.now().plusSeconds(900)));
        mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isOk());
        when(authentication.refreshSession(sessionID)).thenThrow(new IllegalArgumentException("revoked fixture"));
        mvc.perform(get(path).cookie(new Cookie("OMAMA_SESSION", sessionID.toString()))).andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.requestId").isNotEmpty());
        assertThat(calls.get()).isEqualTo(1);
    }
}
