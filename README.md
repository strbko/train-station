# Train Station

A Go REST service scaffold for the trading bot project.

## Run

```sh
go run ./cmd/server
```

The server listens on port `8080`. `GET /ping` responds with the plain text `pong`.

## Container and OCI deployment

`build/Dockerfile` builds a small Linux AMD64 image for the deployed OCI AMD
instance. The GitHub Actions workflow runs on a GitHub-hosted Ubuntu 24.04
runner, builds and compresses the image, opens a temporary SSH port-forwarding session through the
existing OCI Bastion, copies the archive to the VM, and restarts the container.
It does not use a container registry. The VM keeps the loaded image locally;
previous image layers can be removed later with `sudo docker image prune`.

Docker is already installed on the GitHub-hosted runner, and the workflow sets
up Buildx there. Separately, Terraform's cloud-init script installs Docker on
the OCI Ubuntu VM; that Docker installation loads and runs the copied image.

The workflow runs only when started manually with
**Actions → Build and deploy → Run workflow**. Before enabling it:

1. Make sure the instance has Docker installed. Terraform's cloud-init setup
   does this during first boot.
2. Create a dedicated OCI user and group for CI, add an API signing key for
   that user, and attach a policy that allows only Bastion sessions to the
   workload instance. The user’s API private key is stored only as a GitHub
   Actions secret.
3. Create a separate SSH key pair for deployment, for example with
   `ssh-keygen -t ed25519 -N '' -C train-station-github-actions -f ~/.ssh/oci-train-station-deploy`.
   Add its public key to the VM's `ubuntu` account and store its private key as
   `OCI_DEPLOY_SSH_KEY_CONTENT`. Keep it separate from `~/.ssh/oci-workload`,
   which remains your personal access key.
4. Add these repository secrets:

   - `OCI_TENANCY_OCID`
   - `OCI_USER_OCID`
   - `OCI_FINGERPRINT`
   - `OCI_CLI_KEY_CONTENT` (the complete PEM private key for the CI API key)
   - `OCI_CLI_KEY_PASSPHRASE` (only if that API key is encrypted)
   - `OCI_DEPLOY_SSH_KEY_CONTENT` (the complete private key for the deploy key)

5. Add these repository variables:

   - `OCI_REGION` (for example, `eu-frankfurt-1`)
   - `OCI_BASTION_OCID`
   - `OCI_INSTANCE_OCID` (the `instance_id` Terraform output)

The deploy script creates an ephemeral OCI Bastion port-forwarding session,
opens an SSH tunnel, copies the archive, and deletes the session. Managed SSH
is unsupported on Ampere A1 instances running Ubuntu; OCI documents port
forwarding as the workaround in its [Bastion known issues](https://docs.oracle.com/en-us/iaas/Content/Bastion/Tasks/known-issues.htm).

OCI requires permission to use the existing Bastion, create/read/delete a
port-forwarding session, and read the target instance and its VNIC/network
details. Scope those permissions to the relevant
`Core_Infrastructure` and `App_Workloads` compartments, and constrain the
session permission to the workload instance. OCI documents
the required actions in its [Bastion IAM policy reference](https://docs.oracle.com/en-us/iaas/Content/Bastion/Reference/bastionpolicyreference.htm).
For example, attach these statements to `CI_CD_Deployers`, replacing the
placeholder Bastion and instance OCIDs:

```text
Allow group CI_CD_Deployers to use bastions in compartment Core_Infrastructure where target.bastion.ocid='<BASTION_OCID>'
Allow group CI_CD_Deployers to manage bastion-session in compartment Core_Infrastructure where ALL {target.resource.ocid='<INSTANCE_OCID>', target.bastion-session.type='port_forwarding', target.bastion-session.port='22'}
Allow group CI_CD_Deployers to read instances in compartment App_Workloads
Allow group CI_CD_Deployers to read virtual-network-family in compartment Core_Infrastructure
Allow group CI_CD_Deployers to read vnic-attachments in compartment App_Workloads
Allow group CI_CD_Deployers to inspect work-requests in compartment Core_Infrastructure
```

For a new VM, set Terraform's `deployment_ssh_public_key_path` to the deploy
key's public key file before creating it. If the VM already exists, connect
through Bastion with your workload key and append the deploy public key to
`/home/ubuntu/.ssh/authorized_keys`; changing launch metadata can require VM
replacement.

The deployment publishes container port 8080 on the VM. The current OCI NSG
does not allow inbound 8080, so the service remains inaccessible over the
network until you add an appropriate ingress rule. You can still check it from
the VM with `curl http://localhost:8080/ping`.
