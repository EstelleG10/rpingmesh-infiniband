# Reproducing Phase 1 and staging the common-element baseline

This plan follows [Phase 2](analyzer-phase2-localization.md) against revision `0baa445`. It proposes no changes to probe traffic or the report schema.

## Reproduction gate

Generate bindings with `make generate-proto` after installing protoc and the plugins from `make install-protoc-plugins`. Run `make build-controller` and `go test -race ./internal/probe ./internal/controller/analyzer ./internal/controller`. On a supported Linux development system also run `make build-zig test-zig build-agent`, `make check` and `make test-integration`. Where soft-RoCE is available, run `make test-e2e` and record skips separately. A failed probe is a valid measurement.

Before implementing the baseline, verify a report through the existing controller. Check that loss and enabled RTT breaches trigger the appropriate network's Phase 1 findings and a healthy summary triggers neither. For a live run, correlate agent window counts with accepted reports. Record build versions, sample counts and skips so an unobserved window cannot be mistaken for a healthy one.

## What the controller actually receives

- Zig places completions on the SPSC ring. The Go prober matches two ACKs. In `internal/probe/probe.go`, network RTT is (T5 − T2) − (T4 − T3). The second ACK conveys responder timing. Loss or delay can involve the return path. A directed pair identifies the probe initiator and target, not the physical direction of a fault.
- `internal/probe/aggregator.go` aligns by receive time and groups by source GID, target GID and pinglist type. Failures count toward both total and failed probes. `internal/agent/analysis_reporter.go` sends window start and duration with each summary.
- After controller validation, `Analyzer.Ingest` normalizes ToRs and immediately evaluates each summary under the cluster or service thresholds. It retains no cross-report state. Preserve this behavior, including for late reports. There is no controller ring to extend.

## Three incremental changes after verification

1. **Collect closed windows.** Add an opt-in bounded accumulator keyed by network, start and duration. Copy only required fields. Exclude unspecified ToRs from localization. Bound both active windows and entries per window. Count duplicates by reporter and path identity only once per window, and flag incomplete windows on overflow. Test reordered reports with a fake clock. Close oldest first at end plus grace (40 seconds for 30-second windows) or a watermark two windows ahead within the same stream. Sweep idle streams, reject invalid durations and prevent late reports from reopening closed windows. Wire shutdown to controller lifecycle. Keep scoring outside the ingest lock.
2. **Rank from a single closed window.** Fold directed ToR pairs by summing failures and attempts before division. Exclude zero-attempt edges. Use the network loss threshold and leave RTT in Phase 1 until mergeable buckets exist. Never average p99s. For each direction report degraded peer count divided by observed peer count and mean loss on degraded edges. Keep intra-ToR evidence separate. An empty denominator means unknown. Use a registry snapshot to distinguish a structurally absent intra edge from missing reports.

   At breadth ≥ 0.6, suspect the destination side when incoming degradation coincides with bad or structurally absent intra traffic. Suspect uplinks when outgoing degradation has corroborating healthy traffic to those targets from other sources. Without comparison traffic, withhold that inference. Report isolated low-breadth pairs separately. Follow the design's weighted maximum breadth, intra indicator and mean degraded-edge loss, multiplied by n/(1+n) for n distinct agents across incident inter-ToR edges. Fix and document nonnegative weights summing to one and the peer comparison rule before evaluation. Sort descending with stable ToR and kind tie breaks.

   Test fan-in, fan-out, isolated pairs, uneven probe counts, repeated reporters and missing controls. With one reporter the score cannot exceed 0.5. Verify that multi-agent examples can actually cross the opening threshold for each kind.
3. **Track findings and publish.** For each network, ToR and kind, open after two consecutive scores ≥ 0.6 and clear after three consecutive scores < 0.3. Re-evaluate previously open candidates even when absent from the ranking. Missing or incomplete evidence breaks streaks without clearing an open finding. Test recovery, gaps and flapping before adding transition logs, bounded OpenTelemetry gauges and Grafana panels. Keep agent and GID evidence out of metric labels. Verify stale series clear.

## Native InfiniBand evidence to request

The current device selection checks RoCE v2 and the queue constructs global address handles. Validate native port discovery, UD addressing, LID and GID mappings, partition membership, service level, GRH availability, completion timestamp support and clock units on a test fabric. Check how the receiver identifies the sender when no GRH is present.

Ask Professor Yang which subnet manager snapshots and switch exports are available. Request time-aligned endpoint attachment and port adjacency, forwarding entries and adaptive groups by destination and service level, update intervals, counter units and reset behavior, and independent ground truth for both directions. Determine whether telemetry distinguishes congestion, errors and route changes. Eligible next hops alone give no traversal probabilities.

Defer set cover and dynamic scoring. First agree on observable routes, healthy evidence and a ground-truth unit. Later replay identical seeded traces with known onset and recovery, intermittent congestion and route changes. Compare top-k accuracy, precision, recall, detection and recovery delays, prediction changes and overhead against the frozen baseline.
