package service

// Ops matches HTTP requests by the gateway's client ID and API key. An
// upstream request ID changes on retry. WS/live sessions can share a client
// ID across many turns and must never be collapsed. Both lookups use the
// existing request ID indexes, including across a minute/hour boundary.
const opsSameRequestSQL = `e.api_key_id = ul.api_key_id
  AND COALESCE(e.request_type,0) NOT IN (3,5)
  AND COALESCE(ul.request_type,0) NOT IN (3,5)
  AND NULLIF(e.client_request_id,'') IS NOT NULL
  AND ul.created_at BETWEEN e.created_at - interval '1 hour' AND e.created_at + interval '1 hour'`

// A later usage record on another route supersedes a failed attempt. A
// partial charge on the same route never proves that the stream completed.
const opsSupersededSQL = `(e.status_code >= 500 AND ul.created_at > e.created_at
  AND (ul.account_id IS DISTINCT FROM e.account_id OR ul.group_id IS DISTINCT FROM e.group_id)
  AND (ul.input_tokens > 0 OR ul.output_tokens > 0 OR ul.image_count > 0 OR ul.video_count > 0))`

// Older bridges emitted a recovered 200 for a terminal in-band error. Match
// only the known error signatures with a corroborating empty usage record.
// Free requests, empty completions and recovered retries remain successes.
const opsLegacyStreamFailureSQL = `(e.status_code = 200 AND e.stream AND e.error_phase = 'upstream'
  AND e.upstream_errors->-1->>'kind' = 'http_error'
  AND (starts_with(e.error_message, 'Recovered upstream error 502: stream relay failure:')
    OR starts_with(e.error_message, 'Recovered upstream error 502: Invalid prompt:') AND e.error_message ILIKE '%violating our usage policy%')
  AND e.account_id = ul.account_id AND ul.input_tokens = 0 AND ul.output_tokens = 0
  AND ul.total_cost = 0 AND ul.image_count = 0 AND ul.video_count = 0)`

// OpsSuccessfulUsageSQL expects usage_logs ul. Filter the success count only,
// so the token sum still includes billed output from an interrupted stream.
const OpsSuccessfulUsageSQL = `NOT EXISTS (
  SELECT 1 FROM ops_error_logs e
  WHERE starts_with(ul.request_id, 'client:') AND e.client_request_id = substr(ul.request_id, 8)
    AND ` + opsSameRequestSQL + ` AND NOT e.is_count_tokens
    AND ((e.status_code >= 400 AND NOT ` + opsSupersededSQL + `)
      OR ` + opsLegacyStreamFailureSQL + `)
)`

// OpsOutcomeSourceSQL projects the client outcome while retaining all
// provider attempts for upstream health and switch counts. The raw logs and
// billing ledger are unchanged. Only the last failed HTTP attempt counts.
const OpsOutcomeSourceSQL = `(
 SELECT e.id, e.created_at, e.group_id, e.account_id, e.api_key_id, e.user_id, e.platform, e.model,
        e.request_id, e.client_request_id, e.stream, e.duration_ms, e.time_to_first_token_ms,
        e.error_phase, e.error_owner, e.error_message, e.severity, e.is_count_tokens,
        e.upstream_status_code, e.upstream_errors,
        CASE
          WHEN e.status_code >= 400 AND COALESCE(e.request_type,0) NOT IN (3,5)
            AND NULLIF(e.client_request_id,'') IS NOT NULL AND (
              EXISTS (SELECT 1 FROM ops_error_logs later
                WHERE later.api_key_id=e.api_key_id AND later.client_request_id=e.client_request_id
                  AND NOT later.is_count_tokens AND later.status_code >= 400 AND COALESCE(later.request_type,0) NOT IN (3,5)
                  AND (later.created_at,later.id) > (e.created_at,e.id)
                  AND later.created_at <= e.created_at + interval '1 hour')
              OR EXISTS (SELECT 1 FROM usage_logs ul WHERE ul.request_id='client:'||e.client_request_id
                  AND ` + opsSameRequestSQL + ` AND ` + opsSupersededSQL + `))
            THEN 0
          WHEN e.status_code=200 AND EXISTS (SELECT 1 FROM usage_logs ul WHERE ul.request_id='client:'||e.client_request_id
            AND ` + opsSameRequestSQL + ` AND ` + opsLegacyStreamFailureSQL + `)
            THEN CASE WHEN e.error_message ILIKE '%violating our usage policy%' THEN 400 ELSE 502 END
          ELSE e.status_code
        END AS status_code,
        CASE
          WHEN e.status_code=503 AND e.error_phase='routing' AND e.error_owner='platform'
            AND e.error_message IN ('Service temporarily unavailable', 'No available accounts',
              'Upstream model capacity is temporarily cooling down. Please retry later.') THEN false
          WHEN e.status_code=200 AND e.error_message ILIKE '%violating our usage policy%' THEN true
          ELSE e.is_business_limited
        END AS is_business_limited
 FROM ops_error_logs e
)`
