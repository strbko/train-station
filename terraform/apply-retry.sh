#!/usr/bin/env bash
set -Eeuo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$script_dir"

retry_delay_seconds="${RETRY_DELAY_SECONDS:-300}"
max_apply_attempts="${TOFU_APPLY_MAX_ATTEMPTS:-500}"
log_dir="${TOFU_APPLY_LOG_DIR:-$script_dir/apply-retry-logs}"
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

mkdir -p -- "$log_dir"
apply_log="$log_dir/apply.log"
: >> "$apply_log"
printf 'Apply log: %s\n' "$apply_log"

attempt_num=0
declare -a tries_by_ad=()
declare -a last_try_by_ad=()
for ad_index in "${!availability_domains[@]}"; do
  tries_by_ad[$ad_index]=0
  last_try_by_ad[$ad_index]="none"
done

print_attempt_summary() {
  echo "Apply attempt summary:"
  for ad_index in "${!availability_domains[@]}"; do
    availability_domain="${availability_domains[$ad_index]}"
    printf '  %s: %d attempt(s); last try: %s\n' \
      "$availability_domain" \
      "${tries_by_ad[$ad_index]}" \
      "${last_try_by_ad[$ad_index]}"
  done
  printf '  Total: %d attempt(s)\n' "$attempt_num"
}

while (( max_apply_attempts == 0 || attempt_num < max_apply_attempts )); do
  for ad_index in "${!availability_domains[@]}"; do
    if (( max_apply_attempts != 0 && attempt_num >= max_apply_attempts )); then
      break
    fi

    availability_domain="${availability_domains[$ad_index]}"
    attempt_num=$((attempt_num + 1))
    tries_by_ad[$ad_index]=$((tries_by_ad[$ad_index] + 1))
    attempt_timestamp="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
    ad_label="${availability_domain##*:}"
    log_size="$(wc -c < "$apply_log")"
    printf 'OpenTofu apply attempt %d in %s at %s\n' \
      "$attempt_num" "$availability_domain" "$attempt_timestamp"
    if tofu apply -auto-approve -input=false \
      -var="availability_domain=${availability_domain}" 2>&1 | tee -a "$apply_log"; then
      last_try_by_ad[$ad_index]="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
      echo "OpenTofu apply completed successfully in ${availability_domain}."
      print_attempt_summary
      exit 0
    else
      apply_exit_code=$?
    fi
    last_try_by_ad[$ad_index]="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"

    if ! tail -c +"$((log_size + 1))" "$apply_log" \
      | grep -Eiq 'out[[:space:]_-]*of[[:space:]_-]*host[[:space:]_-]*capacity'; then
      printf 'Apply failed in %s with exit code %d for a reason other than host capacity; stopping. Full output: %s\n' \
        "$availability_domain" "$apply_exit_code" "$apply_log" >&2
      exit "$apply_exit_code"
    fi

    printf 'Host capacity unavailable in %s; continuing to the next availability domain.\n' \
      "$availability_domain"
  done

  if (( max_apply_attempts != 0 && attempt_num >= max_apply_attempts )); then
    break
  fi

  echo "No host capacity in the Frankfurt availability domains during this sweep."
  print_attempt_summary
  printf 'Retrying all three availability domains in %d seconds.\n' "$retry_delay_seconds"
  sleep "$retry_delay_seconds"
done

print_attempt_summary
echo "Reached the retry limit (${max_apply_attempts} attempts) without success." >&2
echo "Set TOFU_APPLY_MAX_ATTEMPTS=0 to retry without a limit." >&2
exit 1
