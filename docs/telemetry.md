# Benchmark telemetry and retests

Each imported result can carry a `telemetry` object. The worker submit endpoint accepts the same object. The run page and MCP `get_run` expose these fields.

```sh
scripts/collect-telemetry.py /path/to/attempt/transcript.jsonl \
  --llama-log /path/to/exclusive-attempt-server.log \
  --requests /path/to/attempt-requests.jsonl
```

The optional server log must belong to one attempt. The collector skips the historical runner's startup smoke request (task 0). Throughput is total evaluated tokens divided by total evaluation time. Request JSONL contains one record per attempt request, with `ttft_ms` measured from submission to the first generated text or reasoning delta where available. Request count includes failed requests. The collector emits only aggregate data and tool names. Missing fields are omitted. Use `runledger attach-telemetry --data /data < measurements.json` to attach metrics to existing attempts. The file maps RunLedger attempt IDs to telemetry objects.

For new streaming OpenCode attempts, start a dedicated local relay before launching the agent:

```sh
scripts/record-model-requests.py --port 18083 --upstream-port 18082 \
  --attempt-id "$attempt_id" --log "$attempt_dir/requests.jsonl"
```

Point OpenCode at the relay's `/v1` endpoint. Keep a separate log per attempt. Non-streamed requests contribute to request count and have no first-token timing. The relay records timing and the attempt ID without saving request or response content.

For a reproducible import, supply `tasks.json` with the exact expanded prompts, fixture revisions and judge SHA-256 values, plus `opencode.json` with the credential-free agent configuration. In `runledger-meta.json`, provide model file hashes, quantization, runtime version and MTP configuration in `models`. Use `execution` for the worker and runner revisions and the effective server arguments per model, including context, KV cache, output cap and sampling flags. The run snapshot copies these inputs on import. Retest clones the snapshot. The worker is responsible for matching the saved hashes to local artifacts and using the snapshot's effective deadline and settings.
