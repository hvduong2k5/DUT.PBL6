"""Reconcile closed days against Order v3. Run inside the Analytics collector."""
import json
import sys
from collections import Counter
from datetime import datetime, timedelta, date
from analytics_service import db, kafka
from analytics_service.config import Settings, TOPIC, COHORT
from analytics_service.events import TZ, TYPES, canonical, digest


def require(condition, message):
    if not condition:
        raise db.Conflict(message)


def main():
    s = Settings.load()
    proof = json.load(sys.stdin)
    require(proof['complete'] and proof['published'] and proof['orders'] > 0,
            'Order census or publication incomplete')
    stamp = datetime.fromisoformat(proof['asof'])
    now = datetime.now(TZ)
    require(timedelta(0) <= now - stamp < timedelta(minutes=5), 'Expired source evidence')
    end = stamp.astimezone(TZ).date()
    # Start at the first reporting week of this deployment. Pre-launch dates
    # have no eligible orders only if the entire v3 census is proven.
    inception = datetime.fromisoformat(proof['firstSchema']).astimezone(TZ).date()
    start = max(inception - timedelta(days=inception.weekday()), end - timedelta(days=90))
    require(start < end, 'No closed business day')
    topic_id, partitions = kafka.describe(s)
    consumer = kafka.consumer(s, 'pbl6-analytics-order-check')
    try:
        high = {p: consumer.get_watermark_offsets(kafka.TopicPartition(TOPIC, p), timeout=5)[1]
                for p in partitions}
    finally:
        consumer.close()
    events = proof['events'] or []
    source = Counter((e['event_id'],e['order_id'],TYPES[e['event_type']],
                      datetime.fromisoformat(e['occurred_at']),e['aggregate_version'],e['ordinal'])
                     for e in events)
    totals = Counter((t.astimezone(TZ).date(), m) for _,_,m,t,_,_ in source)
    evidence = 'order-v3-census:' + digest(canonical([proof,topic_id,high])).hex()
    with db.connect(s) as conn:
        db.pipeline_lock(conn,s.pipeline)
        cursors = db.cursors(conn,s.pipeline)
        require(partitions and all(x['topic_identity']==topic_id and not x['gap_code']
                                    and x['bootstrap_offset']==0 for x in cursors)
                and high == {x['partition_id']: x['next_offset'] for x in cursors}
                and not db.open_quarantine(conn,s.pipeline), 'Journal is not caught up')
        rows = conn.execute(
            """SELECT event_id,order_id,milestone,occurred_at,order_version,ordinal
               FROM order_milestone WHERE pipeline=%s AND cohort=%s""",
            (s.pipeline,COHORT)).fetchall()
        journal = Counter((str(x['event_id']),str(x['order_id']),x['milestone'],x['occurred_at'],
                           x['order_version'],x['ordinal']) for x in rows)
        require(source == journal and len(source)==len(events) and len(rows)==len(events),
                'Order and Analytics event sets do not match')
        for offset in range((end-start).days):
            day = start + timedelta(days=offset)
            db.approve_day(conn,s.pipeline,day,topic_id,high,totals[day,'PAID'],
                           totals[day,'COMPLETED'],stamp,'order-v3-reconciler',evidence)
        if '--apply' not in sys.argv:
            conn.rollback()
    print(json.dumps(dict(asof=stamp.isoformat(),start=start.isoformat(),exclusiveEnd=end.isoformat(),
                          orders=proof['orders'],outbox=proof['records'],events=len(events),
                          days=(end-start).days,high=high,ref=evidence,applied='--apply' in sys.argv)))


if __name__ == '__main__':
    main()
