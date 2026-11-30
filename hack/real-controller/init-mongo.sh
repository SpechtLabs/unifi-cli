#!/bin/bash
# Creates the database user the UniFi Network Server connects with.
#
# MongoDB runs every script in /docker-entrypoint-initdb.d once, when the data
# volume is empty. The variables come from the real-controller-db service in
# docker-compose.yaml. To run it again, remove the volume:
#
#   docker compose --profile real down --volumes

set -euo pipefail

if command -v mongosh >/dev/null 2>&1; then
  mongo_shell=mongosh
else
  mongo_shell=mongo
fi

"${mongo_shell}" <<SCRIPT
use ${MONGO_AUTHSOURCE}
db.auth("${MONGO_INITDB_ROOT_USERNAME}", "${MONGO_INITDB_ROOT_PASSWORD}")
db.createUser({
  user: "${MONGO_USER}",
  pwd: "${MONGO_PASS}",
  roles: [
    { db: "${MONGO_DBNAME}", role: "dbOwner" },
    { db: "${MONGO_DBNAME}_stat", role: "dbOwner" },
    { db: "${MONGO_DBNAME}_audit", role: "dbOwner" }
  ]
})
SCRIPT
