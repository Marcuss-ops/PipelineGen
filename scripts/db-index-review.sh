#!/usr/bin/env bash
# Index usage and duplicate-index review for the PostgreSQL media DB.
set -Eeuo pipefail

CONTAINER="${PIPELINEGEN_PG_CONTAINER:-pipelinegen-postgres}"
if ! docker inspect "$CONTAINER" >/dev/null 2>&1; then
  CONTAINER="pipelinegen-postgres-test"
fi
PGUSER="${PIPELINEGEN_PG_ADMIN_USER:-pipelinegen_admin}"
DB="${PIPELINEGEN_PG_DB:-pipelinegen_media}"
OUT_DIR="${PIPELINEGEN_INDEX_REVIEW_DIR:-data/observability}"
mkdir -p "$OUT_DIR"
OUT="$OUT_DIR/index-review-$(date -u +%Y%m%dT%H%M%SZ).json"

docker exec -i "$CONTAINER" psql -U "$PGUSER" -d "$DB" -Atc "
SELECT json_agg(row_to_json(t)) FROM (
  SELECT s.relname AS table,
         s.indexrelid::regclass::text AS index,
         pg_size_pretty(pg_relation_size(s.indexrelid)) AS size,
         pg_relation_size(s.indexrelid) AS size_bytes,
         s.idx_scan, x.indisunique, x.indisprimary,
         pg_get_indexdef(s.indexrelid) AS definition
  FROM pg_stat_user_indexes s
  JOIN pg_index x ON x.indexrelid = s.indexrelid
  WHERE s.idx_scan = 0
  ORDER BY pg_relation_size(s.indexrelid) DESC
) t;" > "$OUT"

echo "wrote $OUT"
echo "unused indexes with idx_scan=0:"
python3 - "$OUT" <<'PY'
import json,sys
data=json.load(open(sys.argv[1])) or []
total=sum(int(r['size_bytes']) for r in data)
print(f"count={len(data)} total={total/1024/1024:.1f} MiB")
for r in data[:20]:
    print(f"  {r['table']:32} {r['index']:55} {r['size']:>10} primary={r['indisprimary']} unique={r['indisunique']}")
PY

echo
echo "duplicate-index candidates (same key columns/predicate):"
docker exec -i "$CONTAINER" psql -U "$PGUSER" -d "$DB" -P pager=off <<'SQL'
SELECT indrelid::regclass AS table,
       array_agg(indexrelid::regclass::text ORDER BY indexrelid) AS indexes,
       indkey, indpred
FROM pg_index
GROUP BY indrelid, indkey, indpred
HAVING count(*) > 1
ORDER BY 1;
SQL
