#!/usr/bin/env bash
set -euo pipefail
umask 077

if [ "$#" -ne 2 ]; then
  printf 'Usage: %s /absolute/new-private-config-directory https://your-host\n' "$0" >&2
  exit 2
fi
config_dir=$1
trusted_origin=$2
case "$config_dir" in
  /*) ;;
  *) printf 'The configuration directory must be an absolute path.\n' >&2; exit 2 ;;
esac
case "$config_dir" in
  *[!A-Za-z0-9_./-]*|*/|*'/../'*|*/..|*'/./'*) printf 'Invalid configuration directory path.\n' >&2; exit 2 ;;
esac
if [ -e "$config_dir" ] || [ -L "$config_dir" ]; then
  printf 'The configuration directory already exists; existing secrets will not be replaced.\n' >&2
  exit 1
fi
config_parent=$(dirname "$config_dir")
if [ ! -d "$config_parent" ]; then
  printf 'The parent directory must already exist.\n' >&2
  exit 1
fi
repo_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd -P)
config_parent_resolved=$(CDPATH= cd -- "$config_parent" && pwd -P)
case "$config_parent_resolved/" in
  "$repo_root/"*) printf 'The private configuration must be outside the source repository.\n' >&2; exit 1 ;;
esac
python3 - "$trusted_origin" <<'PY'
import sys
import re
import ipaddress
from urllib.parse import urlsplit
v = sys.argv[1]
try:
    u = urlsplit(v)
    _ = u.port
except ValueError:
    raise SystemExit('Invalid HTTPS origin.')
if (u.scheme != 'https' or not u.hostname or u.username or u.password or
    u.path or u.query or u.fragment or any(c.isspace() for c in v) or
    v != 'https://' + u.netloc or not re.fullmatch(r'[A-Za-z0-9.\-:\[\]]+', u.netloc)):
    raise SystemExit('Provide one exact HTTPS origin without a path, query, or credentials.')
try:
    ipaddress.ip_address(u.hostname)
except ValueError:
    if len(u.hostname) > 253 or not all(re.fullmatch(r'[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?', label) for label in u.hostname.split('.')):
        raise SystemExit('Invalid HTTPS hostname.')
PY

tmp_dir=$(mktemp -d "$config_parent/.aluraya-production.XXXXXXXX")
cleanup() { [ -z "${tmp_dir:-}" ] || rm -rf -- "$tmp_dir"; }
trap cleanup EXIT HUP INT TERM
mkdir -m 0700 "$tmp_dir/tls"

openssl req -x509 -newkey rsa:3072 -nodes \
  -keyout "$tmp_dir/tls/ca.key" -out "$tmp_dir/tls/ca.crt" -days 3650 \
  -subj '/CN=Aluraya PostgreSQL CA' -addext 'basicConstraints=critical,CA:TRUE' \
  -addext 'keyUsage=critical,keyCertSign,cRLSign' >/dev/null 2>&1
openssl req -new -newkey rsa:3072 -nodes \
  -keyout "$tmp_dir/tls/server.key" -out "$tmp_dir/server.csr" -subj '/CN=db' >/dev/null 2>&1
printf '%s\n' 'subjectAltName=DNS:db' 'extendedKeyUsage=serverAuth' 'basicConstraints=critical,CA:FALSE' > "$tmp_dir/server.ext"
openssl x509 -req -in "$tmp_dir/server.csr" -CA "$tmp_dir/tls/ca.crt" -CAkey "$tmp_dir/tls/ca.key" \
  -CAcreateserial -out "$tmp_dir/tls/server.crt" -days 365 -sha256 -extfile "$tmp_dir/server.ext" >/dev/null 2>&1
openssl verify -CAfile "$tmp_dir/tls/ca.crt" "$tmp_dir/tls/server.crt" >/dev/null
rm -f "$tmp_dir/server.csr" "$tmp_dir/server.ext" "$tmp_dir/tls/ca.srl"
chmod 0600 "$tmp_dir/tls/ca.key" "$tmp_dir/tls/server.key"
chmod 0644 "$tmp_dir/tls/ca.crt" "$tmp_dir/tls/server.crt"

bootstrap_password=$(openssl rand -hex 32)
migrator_password=$(openssl rand -hex 32)
runtime_password=$(openssl rand -hex 32)
identity_key=$(openssl rand -base64 32)
cat > "$tmp_dir/production.env" <<EOF
POSTGRES_DB=aluraya
POSTGRES_BOOTSTRAP_PASSWORD=$bootstrap_password
POSTGRES_MIGRATOR_PASSWORD=$migrator_password
POSTGRES_RUNTIME_PASSWORD=$runtime_password
IDENTITY_ENCRYPTION_KEY=$identity_key
TRUSTED_ORIGINS=$trusted_origin
ALURAYA_TLS_DIR=$config_dir/tls
WEB_PORT=13100
EOF
chmod 0600 "$tmp_dir/production.env"
unset bootstrap_password migrator_password runtime_password identity_key
mv -- "$tmp_dir" "$config_dir"
tmp_dir=''
printf 'Private configuration created at %s. Keep its secrets and CA key protected and backed up separately.\n' "$config_dir"
