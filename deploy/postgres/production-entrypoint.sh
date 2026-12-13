#!/bin/sh
set -eu

# PostgreSQL refuses an improperly owned private key. The private source is
# mounted only here and copied into tmpfs for PostgreSQL at startup.
install -d -o root -g root -m 0755 /run/pg_tls
install -o postgres -g postgres -m 0600 /run/aluraya-tls-source/server.key /run/pg_tls/server.key
install -o root -g root -m 0644 /run/aluraya-tls-source/server.crt /run/pg_tls/server.crt
install -o root -g root -m 0644 /run/aluraya-bootstrap-source/pg_hba.conf /run/pg_tls/pg_hba.conf
# The checkout can be private (umask 077). The official entrypoint drops to
# the postgres user before reading init scripts, so stage readable copies.
install -d -o root -g root -m 0755 /docker-entrypoint-initdb.d /opt/aluraya
install -o root -g root -m 0755 /run/aluraya-bootstrap-source/init.sh /docker-entrypoint-initdb.d/10-aluraya.sh
install -o root -g root -m 0644 /run/aluraya-bootstrap-source/init.sql /opt/aluraya/init.sql
exec /usr/local/bin/docker-entrypoint.sh postgres \
  -c ssl=on \
  -c ssl_cert_file=/run/pg_tls/server.crt \
  -c ssl_key_file=/run/pg_tls/server.key \
  -c hba_file=/run/pg_tls/pg_hba.conf
