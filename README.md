# Train Station

A Go REST service scaffold for the trading bot project.

## Run

```sh
go run ./cmd/server
```

The server listens on port `8080`. `GET /ping` responds with the plain text `pong`.

## OCI account context

Inventory checked with the OCI CLI on 2026-12-23. The tenancy home region is
`eu-frankfurt-1` (Frankfurt). Its active compartments are `App_Workloads` and
`Core_Infrastructure`.

### Local CLI profiles and IAM

- `DEFAULT` is the active user `benadikstrba@gmail.com`, in the `Administrators`
  group. The tenancy policy grants that group `manage all-resources` across the
  tenancy. Treat this profile as an administrator credential.
- `github` is the active user `svc-github-actions`. The `CI_CD_Deployers` group
  contains this service user. `GitHub_Actions_Policy` lets that group use
  Bastions and manage Bastion sessions in `Core_Infrastructure`; read the VCN
  family and inspect work requests there; and read instances, instance agent
  plugins, and VNIC attachments in `App_Workloads`. It does not grant compute
  management.
- `Tenant Admin Policy` is the administrator policy above. OCI also has Oracle
  managed policies for Cloud Guard and tenancy bootstrap; those are not project
  deployment permissions. A tenancy budget named
  `Always_Free_Zero_Spend_Alert` and Cloud Guard detector/responder
  configuration are also present.

The GitHub Actions workflow is manually triggered (`workflow_dispatch`). It
builds an AMD64 Docker image, opens a temporary SSH port-forwarding session
through OCI Bastion, then deploys to the configured instance. GitHub repository
variables used by the workflow are `OCI_REGION`, `OCI_BASTION_OCID`, and
`OCI_INSTANCE_OCID`. Its secrets are `OCI_TENANCY_OCID`, `OCI_USER_OCID`,
`OCI_FINGERPRINT`, `OCI_CLI_KEY_CONTENT`, optional
`OCI_CLI_KEY_PASSPHRASE`, and `OCI_DEPLOY_SSH_KEY_CONTENT`. Keep the values in
GitHub Secrets; do not copy them into this repository.

### Network and compute

`Core_Infrastructure` contains the `Main_VCN` (`10.0.0.0/16`), with
`Public_Subnet` (`10.0.1.0/24`) and `Private_Subnet` (`10.0.2.0/24`). The
private subnet prohibits public IPs. The public route sends `0.0.0.0/0` through
`Public_IGW`; the private route sends it through `Private_NATGW`. `MainBastion`
targets the private subnet, allows client CIDRs from `0.0.0.0/0`, and has a
maximum session lifetime of 3600 seconds. Bastion IAM authorization and the
short-lived session are still required.

Network security groups:

- `NSG-Workload-Private`: TCP/22 from the VCN, TCP/9090 from the public subnet,
  and all outbound traffic. The SSH rule supports Bastion access; TCP/9090 is
  described in OCI as Prometheus scraping.
- `NSG-Observability`: TCP/22 from the VCN, TCP/3000 from `0.0.0.0/0`, and all
  outbound traffic. The TCP/3000 rule makes Grafana publicly reachable on any
  VNIC attached to this NSG, subject to the host firewall and Grafana login.

The only compute instance found in the live inventory is
`micro_test_gh_action` in `App_Workloads`: `RUNNING`, `VM.Standard.E2.1.Micro`,
Frankfurt AD-1, private IP `10.0.2.215`, and no public IP. Its VNIC is attached
to `NSG-Workload-Private`.

No `train-station-workload` instance was found. The local OpenTofu state also
does not contain a compute instance, although `terraform/README.md` describes
the intended A1 workload and `terraform/` can create it. Check the live target
and GitHub `OCI_INSTANCE_OCID` before assuming the deployment workflow targets
the intended Train Station VM or applying infrastructure changes.

## Deployment

The manual GitHub Actions deployment and the scripts it uses are documented in
[docs/deployment.md](docs/deployment.md). OCI instance provisioning and
first-boot setup are documented in [terraform/README.md](terraform/README.md).
