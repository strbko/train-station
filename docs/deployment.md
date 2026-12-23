# Deployment and infrastructure scripts

## GitHub Actions deployment

The `Build and deploy` workflow in `.github/workflows/deploy.yml` runs only
when started manually with **Actions → Build and deploy → Run workflow**. It
has read-only repository access. Deployments use the concurrency group
`deploy-train-station`; a second run waits for the current one instead of
cancelling it.

The job runs on an Ubuntu 24.04 GitHub-hosted runner and does the following:

1. Checks out the selected revision and configures Docker Buildx.
2. Builds a Docker image tagged with the full Git commit SHA, saves it as a
   gzip-compressed Docker archive in the runner's temporary directory.
3. Installs OCI CLI 3.94.0 in a temporary Python virtual environment. It
   writes the OCI API key and config under the runner's `~/.oci`, and writes
   the instance SSH private key to the runner temp directory, with restrictive
   file permissions.
4. Runs `scripts/deploy-oci.sh`, passing the archive, image tag, and instance
   SSH key through environment variables.

The workflow expects these repository or environment **variables**:

| Variable | Purpose |
| --- | --- |
| `OCI_REGION` | OCI region for CLI requests |
| `OCI_BASTION_OCID` | Bastion used to reach the private VM |
| `OCI_INSTANCE_OCID` | Workload instance to deploy to |

It expects these **secrets**:

| Secret | Purpose |
| --- | --- |
| `OCI_TENANCY_OCID` | OCI tenancy for API authentication |
| `OCI_USER_OCID` | OCI user for API authentication |
| `OCI_FINGERPRINT` | Fingerprint of the OCI API signing key |
| `OCI_CLI_KEY_CONTENT` | PEM private API signing key contents |
| `OCI_CLI_KEY_PASSPHRASE` | Optional passphrase for that key; may be empty |
| `OCI_DEPLOY_SSH_KEY_CONTENT` | SSH private key accepted by the VM's `ubuntu` account |

The OCI user and policies need to allow reading the target instance's VNICs,
creating and inspecting port-forwarding sessions on the Bastion, and deleting
the session afterward. The VM must have the matching deployment public key in
`/home/ubuntu/.ssh/authorized_keys`, Docker installed, and network rules that
allow the Bastion to connect to its private TCP/22 endpoint. Terraform's
`deployment_ssh_public_key_path` installs this key during instance creation;
the instance's ordinary workstation key and the GitHub deployment key are
separate keys.

## Bastion deployment script

`scripts/deploy-oci.sh` validates that all required settings are present, that
the image archive exists, and that the image tag looks like a Git SHA. It
then:

1. Creates a temporary directory and a temporary Ed25519 key pair. This key is
   used by the runner to authenticate to the OCI Bastion session; it is not
   the VM login key.
2. Looks up the instance's primary private IP using OCI CLI and `jq`.
3. Requests a one-hour Bastion port-forwarding session to that IP on port 22,
   then polls up to roughly two minutes for the session to become `ACTIVE`.
4. Reads the SSH command supplied by OCI, substitutes the temporary Bastion
   key and local port `2222`, and starts the tunnel. It waits up to one minute
   for that local port to accept connections.
5. Uses the separate deployment SSH key to copy the compressed image archive
   through the tunnel to `/tmp` on the VM.
6. Loads the image with `sudo docker load`, removes any existing container
   named `train-station`, and starts the new image detached with restart
   policy `unless-stopped` and port mapping `8080:8080`. It removes the
   uploaded archive after the container starts.

An exit trap terminates the tunnel, attempts to delete the Bastion session,
and removes runner-side temporary files, including the ephemeral Bastion key.
The script uses `set -euo pipefail`, so failed commands generally stop the
deployment. The previous container is removed before the replacement is
started; this script does not retain an automatic rollback image or perform a
health check. The service is exposed on the VM's port 8080, subject to OCI
network rules.

## Terraform and first boot

The Terraform configuration in `terraform/` creates a private
`VM.Standard.A1.Flex` instance and refers to an existing private subnet and
workload NSG. Its cloud-init user data runs `terraform/install-docker.sh`.
That script reads the Ubuntu codename and machine architecture from the VM,
adds Docker's signed Ubuntu package repository, installs Docker Engine,
Buildx and Compose, and enables the Docker service. See
[`terraform/README.md`](../terraform/README.md) for provisioning, SSH, and
OCI Bastion setup details.

`terraform/apply-retry.sh` is a separate manual provisioning helper; GitHub
Actions does not invoke it. It cycles through Frankfurt AD-1, AD-2, and AD-3
and retries only errors whose output matches an out-of-host-capacity message.
Other errors stop immediately. Attempts are appended to
`terraform/apply-retry-logs/apply.log` by default. `RETRY_DELAY_SECONDS`
defaults to 300 seconds, `TOFU_APPLY_MAX_ATTEMPTS` currently defaults to 500
(zero means unlimited), and `TOFU_APPLY_LOG_DIR` changes the log location.
Because it runs `tofu apply -auto-approve`, use it only after reviewing a
plan.

## Current repository blockers

- The workflow's build step points at `build/Dockerfile`, but that file is
  absent from the repository. As checked in, the workflow will fail at the
  image build step unless the Dockerfile is supplied at that path.
- The workflow builds only `linux/amd64`. The Terraform configuration creates
  an Ampere A1 ARM64 VM. Docker archives do not translate CPU architecture;
  an amd64 image ordinarily cannot run on this ARM64 host without emulation.
  Build for `linux/arm64` (or provide verified emulation) before relying on
  this deployment path.
- `terraform/README.md` currently describes the apply retry limit as 50,
  while the checked-in `terraform/apply-retry.sh` defaults to 500. The script
  is the source of truth for its runtime behavior until those values are
  reconciled.
