#!/usr/bin/env bash
set -euo pipefail

: "${OCI_REGION:?Set OCI_REGION}"
: "${OCI_BASTION_OCID:?Set OCI_BASTION_OCID}"
: "${OCI_INSTANCE_OCID:?Set OCI_INSTANCE_OCID}"
: "${IMAGE_ARCHIVE:?Set IMAGE_ARCHIVE to the compressed docker save archive}"
: "${IMAGE_TAG:?Set IMAGE_TAG to the image tag to deploy}"
: "${SSH_PRIVATE_KEY:?Set SSH_PRIVATE_KEY for the target instance}"

oci_profile="${OCI_CLI_PROFILE:-DEFAULT}"
oci_cli() {
  oci --profile "$oci_profile" "$@"
}

if [[ ! -f "$IMAGE_ARCHIVE" ]]; then
  echo "Image archive not found: $IMAGE_ARCHIVE" >&2
  exit 1
fi
if [[ ! "$IMAGE_TAG" =~ ^[a-f0-9]{7,64}$ ]]; then
  echo "IMAGE_TAG must be a git commit SHA" >&2
  exit 1
fi

temp_dir="$(mktemp -d)"
tunnel_pid=""
session_id=""
cleanup() {
  if [[ -n "$tunnel_pid" ]]; then
    kill "$tunnel_pid" >/dev/null 2>&1 || true
    wait "$tunnel_pid" >/dev/null 2>&1 || true
  fi
  if [[ -n "$session_id" ]]; then
    oci_cli bastion session delete --session-id "$session_id" --force >/dev/null 2>&1 || true
  fi
  rm -rf "$temp_dir"
}
trap cleanup EXIT

ssh-keygen -q -t ed25519 -N "" -C "github-actions-train-station-bastion" \
  -f "$temp_dir/bastion_key"

target_private_ip="$(oci_cli compute instance list-vnics \
  --instance-id "$OCI_INSTANCE_OCID" \
  --all | jq -r '[.data[] | select(.["is-primary"] == true) | .["private-ip"]] | first // empty')"
if [[ -z "$target_private_ip" ]]; then
  echo "Could not find the primary private IP for instance $OCI_INSTANCE_OCID" >&2
  exit 1
fi

session_id="$(oci_cli bastion session create-port-forwarding \
  --bastion-id "$OCI_BASTION_OCID" \
  --target-private-ip "$target_private_ip" \
  --target-port 22 \
  --ssh-public-key-file "$temp_dir/bastion_key.pub" \
  --display-name "train-station-${IMAGE_TAG:0:12}" \
  --session-ttl 3600 \
  --query 'data.id' --raw-output)"
if [[ -z "$session_id" || "$session_id" == "null" ]]; then
  echo "OCI did not return a Bastion session ID" >&2
  exit 1
fi

session_state=""
for _ in {1..60}; do
  session_json="$(oci_cli bastion session get --session-id "$session_id")"
  session_state="$(jq -r '.data."lifecycle-state"' <<<"$session_json")"
  [[ "$session_state" == "ACTIVE" ]] && break
  [[ "$session_state" == "FAILED" || "$session_state" == "DELETED" ]] && break
  sleep 2
done
if [[ "$session_state" != "ACTIVE" ]]; then
  echo "Bastion port-forwarding session did not become active (state: $session_state)" >&2
  exit 1
fi

local_port=2222
ssh_command="$(oci_cli bastion session get --session-id "$session_id" \
  --query 'data."ssh-metadata".command' --raw-output)"
ssh_command="${ssh_command//<privateKey>/$temp_dir/bastion_key}"
ssh_command="${ssh_command//<localPort>/$local_port}"
mapfile -t bastion_ssh_args < <(python3 -c 'import shlex, sys; print("\n".join(shlex.split(sys.argv[1])[1:]))' "$ssh_command")
if [[ ${#bastion_ssh_args[@]} -lt 5 ]]; then
  echo "OCI returned an invalid Bastion SSH command" >&2
  exit 1
fi

ssh -o ExitOnForwardFailure=yes \
  -o StrictHostKeyChecking=accept-new \
  -o UserKnownHostsFile="$temp_dir/bastion_known_hosts" \
  "${bastion_ssh_args[@]}" \
  >"$temp_dir/bastion-tunnel.log" 2>&1 &
tunnel_pid=$!
connected=false
for _ in {1..60}; do
  if (echo >/dev/tcp/127.0.0.1/"$local_port") >/dev/null 2>&1; then
    connected=true
    break
  fi
  if ! kill -0 "$tunnel_pid" >/dev/null 2>&1; then
    cat "$temp_dir/bastion-tunnel.log" >&2
    break
  fi
  sleep 1
done
if [[ "$connected" != true ]]; then
  echo "Bastion port-forwarding tunnel did not open" >&2
  exit 1
fi

remote_archive="/tmp/train-station-${IMAGE_TAG}.tar.gz"
# OCI forwards local port 2222 to SSH on the private Ubuntu instance.
ssh -i "$SSH_PRIVATE_KEY" -p "$local_port" -o IdentitiesOnly=yes \
  -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="$temp_dir/known_hosts" \
  ubuntu@127.0.0.1 "cat > '$remote_archive'" < "$IMAGE_ARCHIVE"

ssh -i "$SSH_PRIVATE_KEY" -p "$local_port" -o IdentitiesOnly=yes \
  -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="$temp_dir/known_hosts" \
  ubuntu@127.0.0.1 \
  "set -e; sudo docker load -i '$remote_archive'; sudo docker rm -f train-station >/dev/null 2>&1 || true; sudo docker run -d --restart unless-stopped --name train-station -p 8080:8080 'train-station:${IMAGE_TAG}'; rm -f '$remote_archive'"

echo "Deployed train-station:${IMAGE_TAG}"
