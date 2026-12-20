# Isolated production-mode evaluation stack

This configuration is a technical foundation for an isolated evaluation. It is not approval for clinical operations: patient-data protection, formal acceptance, monitored off-site backups and restore drills, disaster recovery, workload, and external integrations remain to be established by the hospital. Use synthetic data until those gates are accepted.

The Compose file enforces PostgreSQL TLS (`verify-full`, `db` SAN), SCRAM authentication, HTTPS origins, secure cookies and administrator MFA. Only the web container publishes a port, bound to loopback. It does not install, modify or publish an ingress or reverse proxy. The database and API are not exposed on host ports. Gateway and SATUSEHAT adapters are disabled.

## Preparation

Choose a project name and private configuration directory that do not already exist. The parent directory must already exist and be protected from untrusted users. Supply one exact HTTPS origin; a reserved `.invalid` name may be used temporarily for an isolated smoke test, but it is not reachable by users.

```sh
./deploy/prepare-production.sh /absolute/private/aluraya-config https://aluraya.example.org
docker compose --env-file /absolute/private/aluraya-config/production.env \
  -f deploy/compose.production.yaml -p aluraya-evaluation config -q
docker compose --env-file /absolute/private/aluraya-config/production.env \
  -f deploy/compose.production.yaml -p aluraya-evaluation up -d --build
```

The script refuses to overwrite an existing directory and generates new, independent database passwords, identity key, PostgreSQL CA and server key without printing secrets. The web service listens on `127.0.0.1:13100` by default; adjust `WEB_PORT` in the private environment file before starting if the port is occupied. The project name isolates named volumes; do not reuse a project name containing production data without a reviewed migration/backup plan. Never commit or copy the private directory into the repository.

To change a placeholder origin after the actual HTTPS host is known, use:

```sh
./deploy/set-production-origin.sh /absolute/private/aluraya-config/production.env https://aluraya.example.org
docker compose --env-file /absolute/private/aluraya-config/production.env \
  -f deploy/compose.production.yaml -p aluraya-evaluation up -d --no-deps --force-recreate api
```

This changes only `TRUSTED_ORIGINS`; it does not rotate database passwords, encryption keys or certificates. An operator must independently configure and verify a matching HTTPS ingress, including trusted proxy behavior, before external access. No plain-HTTP clinical login should be published. Do not use a production ingress or existing proxy without a reviewed configuration and rollback plan.

## Verification and credentials

Verify `curl -fsS http://127.0.0.1:13100/health` from the host and `/health/ready` from an authorized container on the private Compose network. Use the documented bootstrap process with an explicit administrator, synthetic facility/unit identifiers and a password entered securely; immediately enroll MFA. There is no default administrator. Do not put passwords in shell history, source code, logs, or unprotected files.

The API receives requests through the Next.js proxy. Login limits are 10 attempts per account and 30 **failed** attempts per browser address in 15 minutes; successful sign-ins do not count against the address, so staff behind one NAT address do not lock each other out.

By default the API sees only the web container's address, so every browser shares one address bucket. To limit per browser address behind an HTTPS reverse proxy:

- `TRUSTED_PROXY_HOPS` (web): the number of reverse proxies in front of Next.js, normally `1` for Caddy. The web proxy takes the browser address from that position of `X-Forwarded-For`, counted from the right, and forwards it as `X-Aluraya-Client-IP`. Keep `0` when nothing sits in front of Next.js: forwarded headers from browsers are then never used.
- `TRUSTED_PROXY_CIDRS` (API): the web container's address range on the private Compose network, for example the subnet shown by `docker network inspect <project>_default`. The API accepts `X-Aluraya-Client-IP` only from these addresses. A range covering every address is refused.

Set both, or neither. The reverse proxy must overwrite or append `X-Forwarded-For` itself (Caddy does by default) and must be the only route to the web port. Containers that share the proxy network can still choose the address they present, which affects only the per-address bucket; the per-account limit is unchanged. Ingress throttling at the reverse proxy remains recommended for public exposure.

## Key custody and recovery

`production.env`, `tls/ca.key`, and `tls/server.key` are sensitive. Back up encryption keys, database credentials, CA material, the database volume and private-file volume securely, with tested restoration and an external copy controlled by the hospital. Losing the identity encryption key makes encrypted identity data unavailable. Certificate server validity is 365 days and the CA is valid for 10 years; plan secure issuance, installation and restart before expiration. This configuration does not automate renewal, off-site backup or point-in-time recovery. Do not delete or regenerate the configuration when restarting an existing database: initialization only runs on a fresh database volume and changing `.env` does not rotate existing PostgreSQL role passwords.

## Shared proxy on the current VPS

`compose.shared-proxy.yaml` is an optional overlay for the existing `current_proxy_net` on the current server. It attaches only the Aluraya web frontend under the alias `aluraya-web`; the API and database remain on the private project network. Use both Compose files for subsequent web updates, otherwise Compose can remove the shared-network attachment.

The existing Caddy proxy is managed by the ERP release and has its admin API disabled. A validated site block was added for `aluraya.inovasisemesta.co.id`, and Caddy 2.11's SIGUSR1 reload was tested on an isolated container before use. A protected copy of the previous Caddyfile is kept outside the checkout. **An ERP deployment that replaces its release or recreates the proxy can overwrite the Aluraya site block**: incorporate this site into the ERP deployment's source of truth before relying on it. Check the active mount/inode and validate configuration before any shared proxy changes; never overwrite other sites blindly. The shared proxy network also means other containers attached to it can reach the Aluraya frontend.

The first server initialization encountered a permissions error in the freshly created database volume. That specific, newly created volume had not completed initialisation or run migrations and was recreated before any user or patient data existed. Do not repeat that recovery on a volume that may contain data.
