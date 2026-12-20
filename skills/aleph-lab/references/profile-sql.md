# SQL & ORM Performance Profiling Playbook (`aleph-lab` `profile` mode)

On-demand stack guide for `interlab:aleph-lab` `profile` mode. Runs **without** `interlab` MCP.

## Safety & Hygiene First (CRITICAL)

- **Copy/disposable DB only:** Profile queries against a restored snapshot, staging clone, or local seeded copy — **NEVER** run load benchmarks or `EXPLAIN ANALYZE` against live production databases.
- **Plain `EXPLAIN` only on live DBs:** `EXPLAIN ANALYZE` **executes the statement**, including `INSERT`/`UPDATE`/`DELETE`, triggers, sequences, and lock acquisition. Even wrapping in `BEGIN; EXPLAIN ANALYZE ...; ROLLBACK;` acquires locks and causes side effects on live systems. Use plain `EXPLAIN` (no `ANALYZE`) if you must inspect a plan on a live database; run `EXPLAIN (ANALYZE, BUFFERS)` **only on a disposable copy**.
- **SQL traces are secret:** Query logs, bind parameters, and execution plans with literals can contain PII, emails, tokens, or business secrets. Store captures in an untracked temp directory, redact literals before sharing, and never commit or paste raw SQL dumps into PRs.
- **Exact workload + output-equality check:** Verify the optimized query returns the exact same result set (normalized/sorted row hash or count + sample diff) on the same dataset before declaring a speedup.

## 1. PostgreSQL (`EXPLAIN` vs `EXPLAIN (ANALYZE, BUFFERS)`)

- **On a live DB (read-only plan inspection ONLY):**
  ```sql
  EXPLAIN (VERBOSE, FORMAT TEXT) <select-query>;
  ```
- **On a disposable copy (measured execution + I/O):**
  ```sql
  EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) <query>;
  ```

**How to read the plan:**
- **Row-estimate mismatch (`rows=10` vs `actual rows=100000`):** Stale statistics or correlated columns — run `ANALYZE <table>;` on the copy or check extended statistics (`CREATE STATISTICS`).
- **`Buffers: shared read=...` / `temp read/written=...`:** Cold disk reads or `work_mem` spills (`Sort Method: external merge Disk`, `Hash Batches > 1`).
- **`Seq Scan` on large tables** with a selective `Filter:` removing most rows — candidate for a targeted index.
- **`Nested Loop` over large outer sets** causing `loops=10000` inner probes — check join keys and index coverage.

## 2. Index Selectivity & Cardinality Checks

Before adding an index, check column cardinality and selectivity on the copy:

```sql
SELECT attname, null_frac, n_distinct, correlation
FROM pg_stats
WHERE schemaname = 'public' AND tablename = '<table_name>';
```

- **Low selectivity** (e.g., a boolean with 50/50 split) rarely benefits from a standalone B-tree index unless combined in a **partial index** (`WHERE status = 'pending'`) for a small active slice.
- **Composite index order:** Put **equality (`=`)** columns first, then **range (`>`, `<`, `BETWEEN`)** or **`ORDER BY`** columns.
- **Covering indexes:** Use `INCLUDE (col1, col2)` when an index-only scan avoids heap fetches.
- **Non-sargable predicates:** `WHERE LOWER(email) = ...` or `WHERE created_at + interval '1 day' > now()` defeats normal B-tree indexes — use an expression index or rewrite the predicate to compare raw column values.

## 3. SQLite (`EXPLAIN QUERY PLAN` & Page-Cache / Scan Detection)

Always run on a copy of the `.sqlite`/`.db` file:

```sql
EXPLAIN QUERY PLAN <query>;
```

**Red flags in `EXPLAIN QUERY PLAN`:**
- `SCAN <table>` on large tables (full table scan instead of `SEARCH <table> USING INDEX ...` or `USING COVERING INDEX ...`).
- `USE TEMP B-TREE FOR ORDER BY` / `GROUP BY` (missing index matching sort/group order).
- `AUTOMATIC COVERING INDEX` (SQLite building a throwaway index every run — materialize a real index).

**Page-cache and row-scan checks in `sqlite3` CLI:**
```sql
.timer on
.scanstats on
PRAGMA page_size;
PRAGMA cache_size;
<query>;
```
Compare `rows visited` vs `rows returned` — a high ratio indicates an unindexed filter or poor index selectivity.

## 4. ORM N+1 Query Logging (Prisma & Drizzle)

When latency comes from dozens/hundreds of small queries instead of one slow query:

- **Prisma (local/disposable env):**
  ```ts
  const prisma = new PrismaClient({
    log: [{ emit: 'event', level: 'query' }],
  });
  let queryCount = 0;
  prisma.$on('query', (e) => {
    queryCount += 1;
    // Log normalized query shape + duration only (never raw params in PRs)
    console.error(`[sql #${queryCount}] ${e.duration}ms ${e.query}`);
  });
  ```
  Fix N+1 loops with `include` / `select` relation loading, `findMany({ where: { id: { in: ids } } })`, or a single SQL join.
- **Drizzle (local/disposable env):**
  ```ts
  let queryCount = 0;
  const db = drizzle(client, {
    logger: {
      logQuery(query) {
        queryCount += 1;
        console.error(`[sql #${queryCount}] ${query}`); // omit params
      },
    },
  });
  ```
  Fix N+1 loops with Drizzle relational queries (`with:`), explicit `.leftJoin()`/`.innerJoin()`, or `inArray(...)` batching.

## 5. Correctness Parity & Handoff to `aleph-lab`

Wrap the fixed query/endpoint against the disposable DB copy in a repeatable script that:
1. Resets or warms cache consistently across runs.
2. Compares normalized output (sorted JSON/CSV hash) against the baseline golden output (fail on any diff).
3. Emits machine-readable metrics:
   ```bash
   METRIC query_p95_ms=184.2
   METRIC query_count=47
   ```
4. Hand off the single named bottleneck, baseline, and benchmark command to `aleph-lab`'s optimization loop.
