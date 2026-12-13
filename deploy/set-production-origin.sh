#!/usr/bin/env bash
set -euo pipefail
umask 077
if [ "$#" -ne 2 ]; then
  printf 'Usage: %s /absolute/path/to/production.env https://your-host\n' "$0" >&2
  exit 2
fi
python3 - "$1" "$2" <<'PY'
import ipaddress
import os
from pathlib import Path
import re
import stat
import sys
import tempfile
from urllib.parse import urlsplit

path, origin = Path(sys.argv[1]), sys.argv[2]
try:
    parsed = urlsplit(origin)
    _ = parsed.port
except ValueError:
    raise SystemExit('Invalid HTTPS origin.')
if (parsed.scheme != 'https' or not parsed.hostname or parsed.username or parsed.password or
    parsed.path or parsed.query or parsed.fragment or any(c.isspace() for c in origin) or
    origin != 'https://' + parsed.netloc or not re.fullmatch(r'[A-Za-z0-9.\-:\[\]]+', parsed.netloc)):
    raise SystemExit('Provide one exact HTTPS origin without a path, query, or credentials.')
try:
    ipaddress.ip_address(parsed.hostname)
except ValueError:
    if len(parsed.hostname) > 253 or not all(re.fullmatch(r'[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?', label) for label in parsed.hostname.split('.')):
        raise SystemExit('Invalid HTTPS hostname.')
if not path.is_absolute() or path.is_symlink():
    raise SystemExit('Configuration must be an absolute regular file, not a symlink.')
st = path.stat()
if not stat.S_ISREG(st.st_mode) or st.st_mode & 0o077:
    raise SystemExit('Configuration must be a private regular file (0600 or stricter).')
data = path.read_text(encoding='utf-8')
if len(re.findall(r'^TRUSTED_ORIGINS=.*$', data, flags=re.MULTILINE)) != 1:
    raise SystemExit('Expected exactly one TRUSTED_ORIGINS entry.')
updated = re.sub(r'^TRUSTED_ORIGINS=.*$', lambda _: 'TRUSTED_ORIGINS=' + origin, data, count=1, flags=re.MULTILINE)
fd, tmp = tempfile.mkstemp(prefix='.aluraya-origin-', dir=path.parent)
try:
    os.fchmod(fd, 0o600)
    with os.fdopen(fd, 'w', encoding='utf-8') as f:
        f.write(updated)
        f.flush()
        os.fsync(f.fileno())
    os.replace(tmp, path)
except BaseException:
    try:
        os.unlink(tmp)
    except FileNotFoundError:
        pass
    raise
print('HTTPS origin updated; restart the API to apply it.')
PY
