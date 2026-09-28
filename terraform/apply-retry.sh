#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$script_dir"

retry_delay_seconds="${RETRY_DELAY_SECONDS:-300}"
max_apply_attempts="${TOFU_APPLY_MAX_ATTEMPTS:-50}"
availability_domains=(
  "DbAQ:EU-FRANKFURT-1-AD-1"
  "DbAQ:EU-FRANKFURT-1-AD-2"
  "DbAQ:EU-FRANKFURT-1-AD-3"
)

if [[ ! "$retry_delay_seconds" =~ ^[0-9]+$ ]] || (( retry_delay_seconds < 1 )); then
  echo "RETRY_DELAY_SECONDS must be a positive integer." >&2
  exit 2
fi

if [[ ! "$max_apply_attempts" =~ ^[0-9]+$ ]]; then
  echo "TOFU_APPLY_MAX_ATTEMPTS must be a non-negative integer (0 means no limit)." >&2
  exit 2
fi

log_file="$(mktemp)"
trap 'rm -f "$log_file"' EXIT

attempt_num=0
while (( max_apply_attempts == 0 || attempt_num < max_apply_attempts )); do
  for availability_domain in "${availability_domains[@]}"; do
    if (( max_apply_attempts != 0 && attempt_num >= max_apply_attempts )); then
      break
    fi

    attempt_num=$((attempt_num + 1))
    echo "OpenTofu apply attempt ${attempt_num} in ${availability_domain}..."

    if tofu apply -auto-approve -input=false \
      -var="availability_domain=${availability_domain}" 2>&1 | tee "$log_file"; then
      echo "OpenTofu apply completed successfully."
      exit 0
    else
      apply_exit_code=$?
    fi

    if ! grep -Fq "Out of host capacity" "$log_file"; then
      echo "Apply failed for a reason other than host capacity; stopping." >&2
      exit "$apply_exit_code"
    fi
  done

  if (( max_apply_attempts != 0 && attempt_num >= max_apply_attempts )); then
    break
  fi

  echo "No host capacity in all three Frankfurt availability domains. Retrying the sweep in ${retry_delay_seconds} seconds..."
  sleep "$retry_delay_seconds"
done

echo "Reached the retry limit (${max_apply_attempts} attempts) without success." >&2
echo "Set TOFU_APPLY_MAX_ATTEMPTS=0 to retry without a limit." >&2
exit 1
