# OCI compute with OpenTofu

This configuration creates one VM.Standard.A1.Flex instance in the existing
OCI private subnet. It references the existing subnet and
`NSG-Workload-Private` by OCID. The VCN, subnets, NAT gateway, Bastion, and NSG
remain existing resources. OpenTofu commands are intended to be run manually
from your workstation.

The selected image is the latest available Ubuntu 26.04 ARM64 image. The
existing NSG already allows TCP/22 from the VCN CIDR, so the instance can be
reached through the Bastion without changing the subnet's shared security list.

The OCI provider reads the `DEFAULT` profile from your existing `~/.oci/config`.
Do not put OCI private API keys or SSH private keys in this directory.

For SSH, OpenTofu reads `~/.ssh/oci-workload.pub` and installs it on the VM.
Keep the matching private key, `~/.ssh/oci-workload`, on your workstation. The
private key is not read by OpenTofu or copied to OCI. Use it when creating a
time-limited SSH session through the OCI Bastion.

The current defaults use 2 OCPUs, 12 GB RAM, and a 50 GB boot volume. OCI
reported the full Always Free A1 allowance available in this tenancy at setup:
2 OCPUs, 12 GB RAM, and 200 GB of combined boot and block volume storage.

At first boot, cloud-init runs `install-docker.sh`. It installs Docker Engine,
Buildx, and the Docker Compose plugin from Docker's signed Ubuntu repository.
The script detects the Ubuntu codename and machine architecture. Docker's
current Ubuntu instructions support Ubuntu 26.04 and ARM64.

GitHub Actions uses an OCI Bastion port-forwarding session. Managed SSH isn't
supported for Ampere A1 instances running Ubuntu; see OCI's
[Bastion known issues](https://docs.oracle.com/en-us/iaas/Content/Bastion/Tasks/known-issues.htm).
The workflow uses a separate SSH deployment key to authenticate to the VM
through the tunnel.

To install its public key when creating the VM, set
`deployment_ssh_public_key_path` to the public key file. If the VM already
exists, add that key to `/home/ubuntu/.ssh/authorized_keys` manually through
the Bastion; changing launch metadata can require replacing the instance.

## Run manually

```sh
cp terraform.tfvars.example terraform.tfvars
tofu init
tofu plan
tofu apply
```

Review the plan before applying. The local state, plan files, and
`terraform.tfvars` are ignored by Git.

To retry OCI out-of-host-capacity failures automatically, run
`./apply-retry.sh` from this directory after reviewing the planned changes.
It tries Frankfurt AD-1, AD-2, and AD-3 in sequence, then prints the attempt
count and last try time for each domain before waiting five minutes and
repeating the sweep. Other apply failures are logged and stop immediately.
All attempts are appended to `apply-retry-logs/apply.log`. Set `RETRY_DELAY_SECONDS` to
change the wait, `TOFU_APPLY_MAX_ATTEMPTS` to set the total attempt limit
(default 50; use `0` for no limit), or `TOFU_APPLY_LOG_DIR` to choose a
different log directory.

After connecting through the Bastion, wait for first-boot setup with
`sudo cloud-init status --wait`, then check Docker with
`sudo docker --version` and `sudo docker compose version`. Cloud-init logs
startup script output to `/var/log/cloud-init-output.log`. The `ubuntu` user
uses `sudo` for Docker commands; the script does not grant access to Docker's
root-equivalent group.
