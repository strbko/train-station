data "oci_core_images" "ubuntu" {
  compartment_id           = var.tenancy_ocid
  operating_system         = "Canonical Ubuntu"
  operating_system_version = var.ubuntu_version
  shape                    = "VM.Standard.A1.Flex"
  state                    = "AVAILABLE"
  sort_by                  = "TIMECREATED"
  sort_order               = "DESC"
}

resource "oci_core_instance" "workload" {
  availability_domain = var.availability_domain
  compartment_id      = var.compartment_ocid
  display_name        = var.instance_name
  shape               = "VM.Standard.A1.Flex"

  shape_config {
    ocpus         = var.ocpus
    memory_in_gbs = var.memory_gb
  }

agent_config {
    # Ensure top-level agent features are not disabled
    are_all_plugins_disabled = false
    is_management_disabled   = false
    is_monitoring_disabled   = false

    # 1. OCI Bastion Service
    plugins_config {
      name          = "Bastion"
      desired_state = "ENABLED"
    }

    # 2. Compute Instance Monitoring
    plugins_config {
      name          = "Compute Instance Monitoring"
      desired_state = "ENABLED"
    }

    # 3. Compute Instance Run Command
    plugins_config {
      name          = "Compute Instance Run Command"
      desired_state = "ENABLED"
    }
  }

  create_vnic_details {
    assign_public_ip = false
    nsg_ids           = [var.workload_nsg_ocid]
    subnet_id         = var.private_subnet_ocid
  }

  metadata = {
    ssh_authorized_keys = join("\n", compact([
      trimspace(file(var.ssh_public_key_path)),
      var.deployment_ssh_public_key_path == "" ? "" : trimspace(file(var.deployment_ssh_public_key_path))
    ]))
    user_data = base64encode(file("${path.module}/install-docker.sh"))
  }

  source_details {
    source_id               = data.oci_core_images.ubuntu.images[0].id
    source_type             = "image"
    boot_volume_size_in_gbs = var.boot_volume_gb
  }

  freeform_tags = {
    project    = "train-station"
    managed-by = "opentofu"
    env = "dev"
  }
}
