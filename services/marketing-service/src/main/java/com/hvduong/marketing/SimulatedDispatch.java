package com.hvduong.marketing;

import java.util.UUID;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.stereotype.Component;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.support.TransactionTemplate;

@Component
class SimulatedDispatch {
    private final JdbcClient jdbc;
    private final TransactionTemplate providerTransaction;

    SimulatedDispatch(JdbcClient jdbc, PlatformTransactionManager transactionManager) {
        this.jdbc = jdbc;
        this.providerTransaction = new TransactionTemplate(transactionManager);
        this.providerTransaction.setPropagationBehavior(TransactionDefinition.PROPAGATION_REQUIRES_NEW);
    }

    String send(UUID execution) {
        // Commit the fake provider receipt independently of the Marketing state transition.
        return providerTransaction.execute(status -> {
            jdbc.sql("""
                    INSERT INTO simulated_campaign_deliveries (execution_id, dispatched_at)
                    SELECT id, observed.now FROM campaign_executions
                    CROSS JOIN (SELECT clock_timestamp() AS now) observed
                    WHERE id = :execution AND state = 'SCHEDULED' AND dispatch_mode = 'SIMULATED'
                      AND observed.now >= starts_at AND observed.now < ends_at
                    ON CONFLICT (execution_id) DO NOTHING
                    """).param("execution", execution).update();
            return receipt(execution);
        });
    }

    String receipt(UUID execution) {
        return jdbc.sql("SELECT execution_id FROM simulated_campaign_deliveries WHERE execution_id = :execution")
                .param("execution", execution).query(UUID.class).optional()
                .map(id -> "simulated:" + id).orElse(null);
    }
}
