#!/usr/bin/env python3
"""Read one attempt locally and emit metrics without uploading its transcript."""

import argparse
from collections import Counter
import json
from pathlib import Path
import re
from statistics import median


def collect(transcript, server_log=None, requests=None):
    """The optional server log and request log must belong to this attempt."""
    totals = Counter()
    tools = Counter()
    steps = 0
    fields = {"input": "input_tokens", "output": "output_tokens", "reasoning": "reasoning_tokens"}
    for line in transcript.read_text().splitlines():
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        part = event.get("part", {})
        if event.get("type") == "tool_use" and part.get("tool"):
            tools[part["tool"]] += 1
        if event.get("type") == "step_finish" and isinstance(part.get("tokens"), dict):
            steps += 1
            usage = part["tokens"]
            for key, name in fields.items():
                if isinstance(usage.get(key), int):
                    totals[name] += usage[key]
            for key in ("read", "write"):
                value = (usage.get("cache") or {}).get(key)
                if isinstance(value, int):
                    totals[f"cache_{key}_tokens"] += value

    metrics = dict(totals, completed_model_steps=steps, tool_calls=dict(tools))
    if server_log is not None:
        timing = re.compile(r"task\s+(\d+)\s+\|\s*(prompt eval|eval) time\s*=\s*([\d.]+) ms\s*/\s*(\d+) tokens")
        draft = re.compile(r"task\s+(\d+)\s+\|\s*draft acceptance\s*=.*?\(\s*(\d+) accepted\s*/\s*(\d+) generated")
        samples = {}
        accepted = generated = 0
        for line in server_log.read_text().splitlines():
            if match := timing.search(line):
                task, phase, millis, tokens = match.groups()
                if task != "0":
                    samples.setdefault(task, {})[phase] = (float(millis), int(tokens))
            if match := draft.search(line):
                task, take, proposed = match.groups()
                if task != "0":
                    accepted += int(take)
                    generated += int(proposed)
        for phase, key in [("prompt eval", "prefill"), ("eval", "decode")]:
            duration = sum(s[phase][0] for s in samples.values() if phase in s)
            tokens = sum(s[phase][1] for s in samples.values() if phase in s)
            if duration > 0:
                metrics[f"{key}_tokens_per_second"] = tokens * 1000 / duration
        if samples:
            metrics["inference_samples"] = len(samples)
        if generated:
            metrics["mtp_acceptance"] = accepted / generated
    if requests is not None:
        rows = [json.loads(line) for line in requests.read_text().splitlines() if line.strip()]
        metrics["model_requests"] = len(rows)
        first_tokens = [row["ttft_ms"] for row in rows if isinstance(row.get("ttft_ms"), (float, int))]
        if first_tokens:
            metrics["ttft_ms_p50"] = median(first_tokens)
    return metrics


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("transcript", type=Path)
    parser.add_argument("--llama-log", type=Path, help="Exclusive attempt log (startup smoke must use task 0)")
    parser.add_argument("--requests", type=Path, help="Per-attempt request JSONL, one row per model request")
    options = parser.parse_args()
    print(json.dumps(collect(options.transcript, options.llama_log, options.requests)))


if __name__ == "__main__":
    main()
