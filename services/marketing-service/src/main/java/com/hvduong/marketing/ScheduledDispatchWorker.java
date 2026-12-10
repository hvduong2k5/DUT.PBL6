package com.hvduong.marketing;

import java.time.OffsetDateTime;
import java.util.UUID;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.scheduling.annotation.EnableScheduling;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;

@Component
@EnableScheduling
@ConditionalOnProperty(name = "marketing.simulated-dispatch-enabled", havingValue = "true")
class ScheduledDispatchWorker {
    private static final Logger log = LoggerFactory.getLogger(ScheduledDispatchWorker.class);
    private static final UUID ACTOR = UUID.fromString("00000000-0000-4000-8000-000000000014");
    private record Due(UUID campaign, UUID revision, UUID execution) {}

    private final JdbcClient jdbc;
    private final CampaignStore campaigns;
    private final ManualExecutions executions;
    private final SimulatedDispatch simulator;
    private final TransactionTemplate transaction;

    ScheduledDispatchWorker(JdbcClient jdbc, CampaignStore campaigns, ManualExecutions executions,
                            SimulatedDispatch simulator, PlatformTransactionManager transactionManager) {
        this.jdbc = jdbc;
        this.campaigns = campaigns;
        this.executions = executions;
        this.simulator = simulator;
        this.transaction = new TransactionTemplate(transactionManager);
    }

    @Scheduled(fixedDelayString = "${marketing.simulated-dispatch-poll-ms:1000}")
    void dispatchDue() {
        var due = jdbc.sql("""
                SELECT campaign_id, revision_id, id FROM campaign_executions
                WHERE dispatch_mode = 'SIMULATED' AND state = 'SCHEDULED' AND starts_at <= statement_timestamp()
                ORDER BY starts_at, id LIMIT 50
                """).query((rs, row) -> new Due(CampaignStore.uuid(rs, "campaign_id"),
                        CampaignStore.uuid(rs, "revision_id"), CampaignStore.uuid(rs, "id"))).list();
        for (var candidate : due) {
            try {
                transaction.executeWithoutResult(status -> dispatch(candidate));
            } catch (RuntimeException error) {
                log.warn("Simulated dispatch will retry, execution={}", candidate.execution(), error);
            }
        }
    }

    private void dispatch(Due due) {
        var campaign = campaigns.campaign(due.campaign(), true);
        var execution = executions.get(due.revision(), due.execution());
        if (execution.state() != ManualExecutions.State.SCHEDULED
                || execution.dispatchMode() != ManualExecutions.DispatchMode.SIMULATED
                || !due.revision().equals(campaign.currentRevisionId())
                || !approved(due)) {
            return;
        }
        var now = jdbc.sql("SELECT clock_timestamp()").query(OffsetDateTime.class).single().toInstant();
        if (now.isBefore(execution.startsAt())) {
            return;
        }
        String request = "simulated:" + due.execution();
        if (!now.isBefore(execution.endsAt())) {
            String receipt = simulator.receipt(due.execution());
            if (receipt == null) {
                executions.recordTransition(due.revision(), execution, ManualExecutions.State.CANCELLED,
                        ACTOR, request, "Simulated dispatch window expired", null);
            } else {
                var active = executions.recordTransition(due.revision(), execution, ManualExecutions.State.ACTIVE,
                        ACTOR, request, null, receipt);
                executions.recordTransition(due.revision(), active, ManualExecutions.State.COMPLETED,
                        ACTOR, request, "Simulated dispatch recovered after window closed", receipt);
            }
            return;
        }
        String receipt = simulator.send(due.execution());
        if (receipt != null) {
            executions.recordTransition(due.revision(), execution, ManualExecutions.State.ACTIVE,
                    ACTOR, request, null, receipt);
        }
    }

    private boolean approved(Due due) {
        return jdbc.sql("""
                SELECT EXISTS (
                    SELECT 1 FROM campaign_executions e
                    JOIN campaign_revisions r ON r.id = e.revision_id
                    JOIN approval_requests a ON a.id = e.approval_id
                    WHERE e.id = :execution AND r.state = 'APPROVED' AND a.state = 'APPROVED'
                      AND NOT EXISTS (SELECT 1 FROM campaign_approval_revocations v WHERE v.approval_id = a.id)
                )
                """).param("execution", due.execution()).query(Boolean.class).single();
    }
}
