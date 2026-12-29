"""Refresh public catalog vectors separately from FAQ retrieval and live price checks."""

from __future__ import annotations

import asyncio
import logging

from ..observability import CHAT_TURNS
from ..providers.llm import ProviderError

SOURCE = "storefront-flavour-v1"
logger = logging.getLogger(__name__)


def document(item):
    return (item["name"] + ". " + (item.get("summary") or "")).strip()[:480]


class CatalogIndex:
    def __init__(self, store):
        self.store = store

    def current(self):
        with self.store._conn() as conn:
            rows = conn.execute(
                "SELECT c.product_id,c.content,c.embedding_model FROM knowledge_chunks c "
                "JOIN knowledge_documents d ON d.id=c.document_id "
                "WHERE d.source=%s AND d.status='active' AND c.is_active AND "
                "d.visibility='public' AND c.visibility='public'",
                (SOURCE,),
            ).fetchall()
        return set(rows)

    def retire_old(self, pid, content):
        with self.store._conn() as conn:
            conn.execute(
                "UPDATE knowledge_chunks c SET is_active=false FROM knowledge_documents d "
                "WHERE c.document_id=d.id AND d.source=%s AND c.product_id=%s AND c.is_active "
                "AND (c.content<>%s OR c.embedding_model<>%s)",
                (SOURCE, pid, content, self.store.embedding_model),
            )

    async def sync(self, items):
        existing = await asyncio.to_thread(self.current)
        for item in items:
            pid = item["product_id"]
            content = document(item)
            if (pid, content, self.store.embedding_model) in existing:
                continue
            # Commit each complete document independently. A failed call keeps the last
            # embedding; the live text equality check prevents using a stale match.
            await self.store.ingest(item["name"], SOURCE, content, product_id=pid)
            await asyncio.to_thread(self.retire_old, pid, content)

    async def refresh(self, catalog):
        while True:
            try:
                await self.sync(await asyncio.to_thread(catalog.browse))
                delay = 900
            except Exception as exc:
                logger.warning("Catalog indexing deferred (%s)", type(exc).__name__)
                delay = 90
            await asyncio.sleep(delay)

    def nearest(self, vector):
        literal = "[" + ",".join(str(x) for x in vector) + "]"
        with self.store._conn() as conn:
            return conn.execute(
                "SELECT c.product_id,c.content,1-(c.embedding <=> %s::vector) AS similarity "
                "FROM knowledge_chunks c JOIN knowledge_documents d ON d.id=c.document_id "
                "WHERE d.source=%s AND d.visibility='public' AND d.status='active' "
                "AND c.is_active AND c.visibility='public' AND c.embedding_model=%s "
                "AND (c.effective_from IS NULL OR c.effective_from<=CURRENT_DATE) "
                "AND (c.effective_until IS NULL OR c.effective_until>=CURRENT_DATE) "
                "ORDER BY similarity DESC LIMIT 100",
                (literal, SOURCE, self.store.embedding_model),
            ).fetchall()

    async def scores(self, query, items):
        live = {p["product_id"]: document(p) for p in items}
        try:
            async with asyncio.timeout(1.1):
                (vector,) = await self.store.embedder.embed([query[:350]])
                rows = await asyncio.to_thread(self.nearest, vector)
                scores = {
                    pid: float(score)
                    for pid, content, score in rows
                    if live.get(pid) == content and score is not None
                }
        except (ProviderError, TimeoutError):
            scores = {}
        except Exception as exc:
            logger.warning("Vector search unavailable (%s)", type(exc).__name__)
            scores = {}
        CHAT_TURNS.labels(outcome="catalog_vector" if scores else "catalog_lexical").inc()
        return scores
