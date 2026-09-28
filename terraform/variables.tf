variable "oci_config_profile" {
  description = "Profile name in the local OCI CLI config file."
  type        = string
  default     = "DEFAULT"
}

variable "region" {
  description = "OCI home region."
  type        = string
  default     = "eu-frankfurt-1"
}

variable "tenancy_ocid" {
  description = "Tenancy OCID, used to select the public Ubuntu image."
  type        = string
}

variable "compartment_ocid" {
  description = "Compartment OCID for the workload instance."
  type        = string
}

variable "availability_domain" {
  description = "Availability domain in the selected region."
  type        = string
  default     = "DbAQ:EU-FRANKFURT-1-AD-2"
}

variable "private_subnet_ocid" {
  description = "OCID of the existing private subnet."
  type        = string
}

variable "workload_nsg_ocid" {
  description = "OCID of the existing NSG-Workload-Private network security group."
  type        = string
}

variable "ssh_public_key_path" {
  description = "Path to the public SSH key to install on the VM. The private key is not read by OpenTofu."
  type        = string
  default     = "/home/benadik/.ssh/oci-workload.pub"
}

variable "deployment_ssh_public_key_path" {
  description = "Optional public key for GitHub Actions SSH deployments. Set before creating the instance; adding it to a launched instance requires adding the key manually."
  type        = string
  default     = ""
}

variable "instance_name" {
  description = "Display name for the compute instance."
  type        = string
  default     = "train-station-workload"
}

variable "ubuntu_version" {
  description = "Ubuntu ARM64 image release to use."
  type        = string
  default     = "26.04"
}

variable "ocpus" {
  description = "A1 OCPUs allocated to this instance; constrained to the current Always Free tenancy allowance."
  type        = number
  default     = 2

  validation {
    condition     = var.ocpus >= 1 && var.ocpus <= 2
    error_message = "For this Always Free configuration, ocpus must be between 1 and 2."
  }
}

variable "memory_gb" {
  description = "Memory in GB allocated to this instance; constrained to the current Always Free tenancy allowance."
  type        = number
  default     = 12

  validation {
    condition     = var.memory_gb >= 1 && var.memory_gb <= 12
    error_message = "For this Always Free configuration, memory_gb must be between 1 and 12."
  }
}

variable "boot_volume_gb" {
  description = "Boot volume size in GB. Boot and block volumes share the Always Free storage allowance."
  type        = number
  default     = 50

  validation {
    condition     = var.boot_volume_gb >= 50 && var.boot_volume_gb <= 200
    error_message = "boot_volume_gb must be between 50 and the 200 GB Always Free regional volume allowance."
  }
}
