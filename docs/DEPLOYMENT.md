# Deploy every merge to main over SSH

The `Release` workflow calls `Deploy production` after publishing any release from
`main`: the `vX.Y.Z-rc.N` candidate built for every merge, and final releases from
release PRs. Every successful merge is therefore deployed. The deployment is called
directly as a reusable workflow because releases created with `GITHUB_TOKEN` do
not trigger a separate `release: published` workflow.

The pipeline downloads the release's `release.json` and Compose file, checks that
it is published and that its prerelease flag matches the tag, verifies the tag's
source commit is on `main`, and validates
both image names and digests. It deploys the immutable digest references, not
`latest` or mutable version aliases. A dedicated SSH key and trusted host-key
entries authenticate the server. Database and JWT secrets stay on the server.

## 1. Prepare the production server

Use a Linux server with Bash, Docker with the Compose plugin, `flock`, `curl`,
GNU `mv` and `readlink`, and an SSH account that can use Docker without sudo.
The server must be reachable from the GitHub-hosted runner and able to pull from
GHCR. Use a hostname or IPv4 address in `DEPLOY_HOST`. Private-only servers need
a runner/network arrangement with connectivity before using this workflow.

Production Compose publishes PostgreSQL on host port 5432 by default
(configurable with `POSTGRES_PORT`). Restrict access to trusted client addresses. Follow
[PRODUCTION_DATABASE.md](PRODUCTION_DATABASE.md) to configure its passwords, start
it, and import the CBHF schema before deploying the application. The pipeline saves
a pre-deployment dump, then applies the release's pending migrations
(`api migrate up`) before starting the new containers. If a migration fails, the
deployment stops and the previous containers keep running; fix the schema with the
dump in `backups/` and `make prod-migrate-version`. It never restores data itself.

Create a deployment directory owned by the SSH account. For this deployment the
SSH username is `sevvume`. After an administrator configures that account's Docker
access, run these commands on the server:

```sh
sudo install -d -m 0750 -o sevvume -g "$(id -gn sevvume)" /opt/cbhi
sudo install -m 0600 -o sevvume -g "$(id -gn sevvume)" /path/to/prepared.env.production /opt/cbhi/.env.production
```

Prepare that env file using `.env.production.example`, with separate PostgreSQL
administrator/application passwords, a unique JWT secret, and the desired frontend port. Keep the `IMAGE_TAG` entry;
the pipeline overrides it for each deployment. The database must already contain
the required application tables, reference data, and accounts. The connection
health check does not establish schema compatibility.

Configure HTTPS to proxy to the frontend's loopback port, default
`127.0.0.1:3000`. Install the public half of a dedicated deployment SSH key in the
SSH account's `authorized_keys`. The automation key must work non-interactively;
this workflow does not unlock passphrase-protected private keys.

### Install the CBHF public key on the server

The dedicated Ed25519 deployment pair has already been generated on the Mac:

| File on the Mac | Purpose | Destination |
| --- | --- | --- |
| `~/.ssh/cbhi_prod.pub` | Public key; one line beginning with `ssh-ed25519`. | Append to `sevvume`'s server `~/.ssh/authorized_keys`. |
| `~/.ssh/cbhi_prod` | Private key; the complete multiline OpenSSH key. | GitHub `production` environment secret `DEPLOY_SSH_KEY`. |

The private key stays outside the Git repository and has permissions `600`.
It is not installed in the server's `authorized_keys` file.

On the **Mac**, display the public key:

```sh
cat ~/.ssh/cbhi_prod.pub
```

Copy the entire single line, including the `ssh-ed25519` prefix and
`cbhi-production-deploy` comment. Then log into the **server as `sevvume`** using
your existing access and run:

```sh
mkdir -p ~/.ssh
chmod 700 ~/.ssh
nano ~/.ssh/authorized_keys
```

Append the public key on its own new line. Preserve any keys already in the file.
In Nano, save with **Ctrl+O**, press **Enter**, then exit with **Ctrl+X**. Run:

```sh
chmod 600 ~/.ssh/authorized_keys
```

These commands must run in `sevvume`'s home directory, with that account owning
`.ssh` and `authorized_keys`. Installing the key in root's home will not authorize
login as `sevvume`.

From the **Mac**, test the dedicated key after verifying the server's host
fingerprint with its administrator:

```sh
ssh -o IdentitiesOnly=yes -i ~/.ssh/cbhi_prod sevvume@YOUR_SERVER_HOST
```

Replace `YOUR_SERVER_HOST` with the actual hostname or IP. For a custom port,
add `-p PORT`. The dedicated key has no passphrase for unattended deployment; if
SSH requests the account password instead, check the username, public-key line,
ownership, permissions, and the server's public-key authentication configuration.

### Add the private key to GitHub

On the **Mac**, copy the private key without displaying it in the terminal:

```sh
pbcopy < ~/.ssh/cbhi_prod
```

A repository administrator should open **mohuganda/cbhi → Settings → Environments
→ production → Add environment secret**, enter `DEPLOY_SSH_KEY` as the name, paste
the complete clipboard contents, and save. Include the `BEGIN OPENSSH PRIVATE KEY`
and `END OPENSSH PRIVATE KEY` lines. This secret receives the private key, not the
`.pub` file. Do not paste the key into chat, an issue, a PR, or source files.

Clear the clipboard after saving:

```sh
printf '' | pbcopy
```

If the administrator has access to the key file locally, the GitHub CLI can set
the same environment secret without the clipboard:

```sh
gh secret set DEPLOY_SSH_KEY --repo mohuganda/cbhi --env production < ~/.ssh/cbhi_prod
```

If GitHub denies environment setup to an account with push access, have a
repository administrator complete these settings. Set `DEPLOY_HOST` separately
to the production hostname/IP; `sevvume` is the SSH username.

### Prepare the trusted server host-key secret

`DEPLOY_KNOWN_HOSTS` contains the server's public host key, not the CBHF login key.
Ask the server administrator for its trusted Ed25519 host-key fingerprint. They
can display it on the **server** with:

```sh
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub
```

On the **Mac**, collect the public host key and display its fingerprint:

```sh
ssh-keyscan -t ed25519 -p 22 YOUR_SERVER_HOST > /tmp/cbhi_prod_known_hosts
ssh-keygen -lf /tmp/cbhi_prod_known_hosts
```

Confirm the fingerprint matches the administrator's trusted value before saving
the file as the `DEPLOY_KNOWN_HOSTS` environment secret:

```sh
gh secret set DEPLOY_KNOWN_HOSTS --repo mohuganda/cbhi --env production < /tmp/cbhi_prod_known_hosts
```

Use the actual hostname and SSH port in the scan and GitHub variables. Scanning
alone does not establish that the host key is trustworthy.

## 2. Configure GitHub's production environment

A repository administrator should create **Settings → Environments → production**
in `mohuganda/cbhi`. Add these environment variables:

| Variable | Required value |
| --- | --- |
| `DEPLOY_HOST` | Production SSH hostname or IPv4 address. |
| `DEPLOY_USER` | `sevvume`, with Docker and deployment-directory access. |
| `DEPLOY_PORT` | Optional SSH port; default `22`. |
| `DEPLOY_PATH` | Optional absolute directory; default `/opt/cbhi`. Use letters, digits, `/`, `_`, and `-`; no spaces or `..`. |
| `DEPLOY_HEALTH_URL` | Optional public HTTPS health endpoint, such as `https://cbhi.example.org/healthz`. When set, deployment and rollback must pass this check too. |
| `PRODUCTION_URL` | Optional public app URL shown on GitHub's deployment record. |

The SSH deployment step also accepts `DEPLOY_HOST`, `DEPLOY_USER`, `DEPLOY_PORT`,
`DEPLOY_PATH`, and `DEPLOY_HEALTH_URL` as environment secrets. Variables take
precedence when both are set. Keep `PRODUCTION_URL` as a variable for the GitHub
deployment link.

Add these environment secrets:

| Secret | Contents |
| --- | --- |
| `DEPLOY_SSH_KEY` | Complete private deployment SSH key. |
| `DEPLOY_KNOWN_HOSTS` | Trusted OpenSSH known_hosts entries matching the hostname and port. |

Verify the SSH host fingerprint through the server administrator or another
trusted channel before storing the known_hosts entry. The pipeline enforces
strict host-key checks and never trusts a key scanned during deployment.
For a non-default port, the entry normally uses `[hostname]:port`.

The CLI equivalents, run by an account allowed to manage this environment, are:

```sh
gh variable set DEPLOY_HOST --repo mohuganda/cbhi --env production --body YOUR_SERVER_HOSTNAME
gh variable set DEPLOY_USER --repo mohuganda/cbhi --env production --body sevvume
gh variable set DEPLOY_PATH --repo mohuganda/cbhi --env production --body /opt/cbhi
gh secret set DEPLOY_SSH_KEY --repo mohuganda/cbhi --env production < /path/to/private-key
gh secret set DEPLOY_KNOWN_HOSTS --repo mohuganda/cbhi --env production < /path/to/verified-known-hosts
```

The workflow's short-lived `GITHUB_TOKEN` authenticates GHCR pulls on the server.
The token travels through encrypted SSH stdin and uses a temporary Docker config
that is deleted when the deployment script exits. No additional registry PAT or
database/JWT GitHub secret is required. The repository's package permissions must
allow this workflow to read both private GHCR images.

Environment approval rules, if configured by your organization, apply to the
deployment job. Without such rules every release from `main` deploys automatically.
Missing server settings or secrets cause an explicit deployment failure; they do
not silently skip deployment. Configure them before merging the next release PR.
Deployment runs support only `main`; configure the environment's allowed deployment
branches to match that policy.

## 3. Release and deploy

```sh
make release-pr VERSION=v0.1.2
# Review and merge the PR in GitHub.
make release-status
make release-watch RUN_ID=THE_RELEASE_RUN_ID
```

After tests, image publishing, and final release publication succeed, the same
Release run displays `deploy / deploy`. The deployment:

1. Rejects draft releases, RC tags, mismatched source commits, unexpected image
   repositories, and malformed digests.
2. Uploads a deployment bundle over SSH and locks the server deployment directory.
3. Pulls the digest-pinned images before changing running services.
4. Runs Compose with project name `cbhi-production`, waits for healthy containers,
   checks backend database connectivity and Nginx health, and optionally checks
   the configured public endpoint.
5. Atomically updates the `current` symlink after successful health checks and
   records the old managed deployment under `previous`.

The environment file is always `/opt/cbhi/.env.production` (or the chosen
`DEPLOY_PATH`). Deployment history is stored under `releases/<version>-<run>-<attempt>`.
History and failed bundles are retained for inspection; the workflow does not
prune old images, delete releases, or erase database volumes.

This replaces Compose services and is not a zero-downtime rolling deployment.
Plan a maintenance window when replacement downtime matters.

## 4. Manual deployment and rollback

To deploy an existing release from `main` or intentionally restore an earlier
version, run:

```sh
make deploy VERSION=v0.1.2
make deploy-status
make deploy-watch RUN_ID=THE_DEPLOYMENT_RUN_ID
```

Or use **Actions → Deploy production → Run workflow** on `main` and supply the
published version (`vX.Y.Z` or `vX.Y.Z-rc.N`). Releases whose commit is not on
`main` are rejected.
Automatic deployments appear inside `Release`; standalone manual deployments
appear under `Deploy production`. Both use the same `production` environment,
SSH settings, digest validation, health checks, and deployment lock.

If startup or health checks fail after changing services, the script attempts to
restore the previous managed Compose snapshot and pinned images. It keeps the
workflow failed even if recovery succeeds, so the failed rollout remains visible.
Pull or configuration failures before startup leave the existing deployment alone.
On the very first managed deployment there is no previous pipeline snapshot, so
automatic rollback is unavailable. An existing manual deployment must have its
own recovery plan for that first transition.

A container rollback never reverses schema migrations or restores database data.
Migrations must therefore stay compatible with the previous release's code.
Recovery uses the server's current env file, including any rotated credentials.
Do not alternate the repository's local `make prod-deploy` command with pipeline
deployments against this project: local commands do not maintain this snapshot
history. Use `make deploy VERSION=...` once the server is pipeline-managed.

## 5. Validation and operational limits

```sh
make deploy-test
make deploy-smoke
```

The unit tests check release identity (final and candidate) and digest validation.
The Linux integration fixture checks successful rollout, health-failure rollback,
failed pull behavior, migrations before startup, a failed migration leaving the
previous release running, candidate tags, symlink history, and temporary registry
credential cleanup. Its
Docker commands are controlled fixtures; it does not prove SSH connectivity,
real server permissions, proxy certificates, database schema, or real application
behavior. A live deployment requires the configured production server and secrets.

Review the GitHub deployment record, public HTTPS endpoint, login, permissions,
and key workflows after deployment. If a deployment fails after the release was
published, the release remains published. Fix connectivity/settings and retry
the deployment jobs, or use `make deploy VERSION=...`; there is no need to create
another release just to retry deployment.
