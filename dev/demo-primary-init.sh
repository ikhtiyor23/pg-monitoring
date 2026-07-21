#!/usr/bin/env bash
# Runs once, from the postgres image's /docker-entrypoint-initdb.d hook, when
# the demo primary's data directory is first created.
#
# The stock entrypoint opens replication only to localhost. Its catch-all
# "host all all all scram-sha-256" line does NOT cover streaming replication:
# pg_hba treats "replication" as a distinct database keyword that the "all"
# wildcard deliberately excludes. Without the line below, pg_basebackup from
# the demo standby fails with "no pg_hba.conf entry for replication connection".
#
# Dev only. A real deployment would scope this to the standby's address and use
# a dedicated role with just the REPLICATION attribute.
set -euo pipefail

cat >> "$PGDATA/pg_hba.conf" <<'EOF'

# Added by dev/demo-primary-init.sh: let the demo standby stream from here.
host    replication     all             all                     scram-sha-256
EOF

echo "demo-primary-init: replication access enabled for the compose network"
