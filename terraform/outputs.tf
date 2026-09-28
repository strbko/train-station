output "instance_id" {
  description = "OCID of the created workload instance."
  value       = oci_core_instance.workload.id
}

output "private_ip" {
  description = "Private IP address to use when creating a Bastion session."
  value       = oci_core_instance.workload.private_ip
}

output "image_name" {
  description = "Ubuntu image selected for the instance."
  value       = data.oci_core_images.ubuntu.images[0].display_name
}
