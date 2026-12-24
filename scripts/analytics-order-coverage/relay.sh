#!/usr/bin/env bash
set -euo pipefail
collector=$(docker ps --filter 'name=^/aucx3dengeoygliadakldt33-' --format '{{.Names}}')
[[ "$collector" =~ ^aucx3dengeoygliadakldt33-[0-9]+$ ]] || exit 1
exec docker exec -i "$collector" python - <<'PY'
from confluent_kafka import Producer
from analytics_service import audit, db
from analytics_service.config import Settings

settings = Settings.load()
with db.connect(settings) as conn:
    rows = audit.claim(conn, limit=10)
if not rows:
    raise SystemExit(0)
producer = Producer({**settings.kafka(), 'allow.auto.create.topics': False,
                     'message.timeout.ms': 3500, 'acks': 'all'})
failed = 0
for row in rows:
    errors = []
    try:
        if row['topic'] != audit.TOPIC:
            raise ValueError('Unexpected topic')
        producer.produce(audit.TOPIC, key=row['partition_key'].encode(),
                         value=row['payload'].encode(),
                         on_delivery=lambda err, msg, sink=errors: sink.append(err))
        if producer.flush(4) or errors != [None]:
            raise RuntimeError('Unconfirmed delivery')
    except Exception as exc:
        with db.connect(settings) as conn:
            audit.retry(conn, row['id'], type(exc).__name__)
        failed += 1
    else:
        with db.connect(settings) as conn:
            audit.published(conn, row['id'])
print(f'confirmed={len(rows)-failed} failed={failed}')
raise SystemExit(int(bool(failed)))
PY
