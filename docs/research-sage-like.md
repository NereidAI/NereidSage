<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# Research: products similar to NereidSage

Status: research only (2026-12-25, Asia/Shanghai). Primary sources only:
official documentation and first-party repositories/specs. Blog summaries
and third-party comparisons were not used. Where a claim could not be
confirmed in a primary source, it is marked **Not found** rather than
inferred.

NereidSage, as defined locally, is a safety/policy gate between a
planner's Plan and dispatch: `allow / deny / confirm_required`, evaluated
before dispatch in the cloud (Pilot) and re-evaluated locally before every
write (edge, `NereidAgent`). See `docs/design.md` and `docs/contract.md`
in this repo. The five questions applied to every candidate below are:

1. What it evaluates and how (rules vs. model-based, decision shape).
2. Where it sits in the call chain.
3. Confirmation / human-in-the-loop support.
4. How decisions are versioned / audited.
5. Fit for a cloud Plan → Sage → Link dispatch gate.

## Summary table

| Candidate | Pre-execution gate on tool/Plan? | Decision shape | Human confirmation | Verdict for Sage |
|---|---|---|---|---|
| NeMo Guardrails | Yes — tool-call check before execution | `passed` / `blocked` (+ rail, reason) | Not found as a first-class verdict | Closest structural analogue; rules + model checks |
| Guardrails AI | Input/output validation, not tool execution | pass / exception / re-prompt | Not found | Complementary validator, not a dispatch gate |
| LLM Guard (Protect AI) | Input/output scanners | scan verdict per scanner | Not found | Archived; content scanners only |
| garak | No — offline vulnerability probing | probe hit / FAIL + failure rate | No | Test harness for Sage, not a gate |
| Promptfoo (evals / red teaming / guardrails / MCP proxy) | MCP proxy: allowlist + access control; guardrails: runtime protection (vendor) | eval pass/fail; proxy allow/deny | Not found for tool approval | MCP-proxy pattern is relevant; evals are offline |
| HiddenLayer Agentic Runtime Security | Yes — request/response evaluation, tool calls screened before run | `DETECT` / `REDACT` / `BLOCK` | Only via provider approval-request screening | Commercial runtime gate; no `confirm_required` verdict |
| Microsoft Agent Framework + Azure Content Safety | Framework: per-tool approval; Azure: content + task-adherence signals | approval request / `taskRiskDetected` | Yes — explicit approval loop | Best HITL reference pattern; policy is per-tool, not per-Plan |
| OPA / Rego (+ agent tool-calling) | Yes — harness asks PDP before running tool | empty `deny` set = allow; reasons otherwise | Not found natively (harness must add it) | Best policy-engine substrate; needs a `confirm` extension |
| Cedar | Yes — authorization engine, permit/deny | `ALLOW` / `DENY` | No (no third verdict) | Strong policy language; needs confirm + context extensions |
| AuthZEN 1.0 | No — PDP/PEP transport spec | boolean `decision` + optional `context` | No (context may carry step-up hints) | Wire contract to consider; not a policy itself |
| Permit.io (PDP/Edge/Nexus) | Yes — PDP answers permission checks | `allow: true/false` | Not found | Managed policy distribution + decision logs; ABAC only on Edge PDP |
| AWS Bedrock Guardrails | Input/output filtering in model calls | block / pass per filter | No | Content-filter precedent; no tool/Plan gate |
| Giskard | No — adversarial scan / evaluation | scan findings / judge verdict | No | Offline agent testing, not a gate |
| AgentShield (agentshield-ai) | Yes — intercepts tool call, Sigma rules | `block / require_approval / allow / log` | Yes — `require_approval` | Closest `confirm_required` analogue; narrow rule corpus |
| OpenAI evals / safety evals | No — offline evaluation | score / pass-fail per eval | No | Dropped: evaluation, not a dispatch gate |
| Vertex AI Model Armor | Not verified in primary source fetched | — | — | Dropped: no primary-source confirmation retrieved |

## 1. NVIDIA NeMo Guardrails

- **Evaluates / how:** Tool-call and tool-result rails validate tool
  names, argument schemas, and per-tool policies, combining local rules
  (regex, CEL) with model-backed checks for jailbreaks, injected
  instructions, and unsafe tool calls. Source: NVIDIA NeMo Guardrails
  README, "What You Can Build" and "Why NeMo Guardrails" —
  https://github.com/NVIDIA-NeMo/Guardrails (raw README fetched).
- **Decision shape:** `check_async()` returns a status such as `PASSED`
  or `blocked`, with `rail` and `reason` fields; the application executes
  a tool only after its checks pass. Source: same README, Quickstart
  (refund CEL example).
- **Call-chain position:** Check mode — the application/agent harness
  calls the LLM and executes tools directly and sends the relevant
  prompt, model response, tool call, or tool result to the library for
  checking; proxy mode routes model requests through the library.
  Source: same README, "How It Works".
- **HITL:** Not found. No first-class `confirm_required` verdict in the
  fetched primary sources; the harness decides what to do on `blocked`.
- **Versioning / audit:** Not found as a decision-versioning or audit
  contract in the fetched README. Configuration is file-based
  (YAML); no decision id/version/trace fields were documented there.
- **Fit:** Strongest structural match for a double-gate design (tool-call
  check before execution + tool-result check after), but Sage needs a
  distinct confirm verdict and a pinned decision version, which NeMo
  does not provide natively.

## 2. Guardrails AI

- **Evaluates / how:** Input/Output Guards intercept LLM inputs and
  outputs; validators (regex, competitor check, toxicity, etc.) detect
  and mitigate risks, and structured-output generation validates model
  responses against a schema. Source: Guardrails AI README —
  https://github.com/guardrails-ai/guardrails (raw README fetched).
- **Decision shape:** Guard.validate() passes or fails (exception /
  validation errors) per validator; there is no allow/deny/confirm
  tri-state over a proposed action. Source: same README, Getting
  Started examples.
- **Call-chain position:** Library embedded in the application around
  LLM calls; also a standalone Flask/REST server (`guardrails start`)
  and an OpenAI-compatible proxy base URL. Source: same README,
  "Guardrails Server".
- **HITL:** Not found.
- **Versioning / audit:** Not found; validators are installed as PyPI
  packages. Source: same README, Installation / Hub sections.
- **Fit:** Useful as content/schema validation inside a Plan step, not
  as the Sage dispatch gate. Note the README's dated announcement that
  hosted remote inferencing is discontinued (cutoff 2026-08-25), so
  self-hosted validators only — consistent with an air-gapped posture.

## 3. LLM Guard (Protect AI)

- **Evaluates / how:** Input (prompt) and output scanners: prompt
  injection, secrets, toxicity, banned topics/substrings, code,
  gibberish, token limits, factual consistency, relevance, etc.
  Source: Protect AI llm-guard README, supported-scanner lists —
  https://github.com/protectai/llm-guard (raw README fetched).
- **Decision shape:** Per-scanner scan results; no unified
  allow/deny/confirm decision over a tool call or Plan. Source: same
  README (scanner lists, no decision contract).
- **Call-chain position:** Library / API around LLM interactions.
  Source: same README, Getting Started.
- **HITL:** Not found.
- **Versioning / audit:** Not found.
- **Fit:** Dropped as a gate; the project is archived and no longer
  under active development (banner in the README). Content-scanner
  ideas only.

## 4. garak (NVIDIA)

- **Evaluates / how:** Offline vulnerability scanner: probes (jailbreaks,
  prompt injection, data leakage, hallucination, agent breakers) against
  detectors, scored as hits / FAIL with failure rates. Source: garak
  README, "How garak works" and "Reading the results" —
  https://github.com/NVIDIA/garak (raw README fetched).
- **Call-chain position:** External test harness against a model or
  application endpoint; it does not sit between plan and execution.
  Source: same README, LLM support / install sections.
- **HITL:** No.
- **Versioning / audit:** Runs are logged to `garak.log` and a JSONL
  report per run; no decision versioning. Source: same README,
  Logging section.
- **Fit:** Adopt as a Sage regression / red-team harness (probe Plans
  and edge behaviour), not as the gate itself.

## 5. Promptfoo

Three distinct products must not be conflated:

- **Evals / red teaming (offline).** Evaluates prompts, models, and RAG
  pipelines; red teaming finds vulnerabilities. Source: Promptfoo
  README and https://www.promptfoo.dev/docs/intro/ (both fetched).
  Decision shape: eval assertions / vulnerability reports; no
  pre-execution gate.
- **Guardrails (runtime protection).** Marketed as self-improving
  protection fed by continuous red-teaming feedback, deployable cloud
  or on-premises. Source: https://www.promptfoo.dev/guardrails/
  (fetched). No decision API, confirm verdict, or audit schema was
  documented on that primary page.
- **Enterprise MCP Proxy.** Sits between users/apps and MCP servers;
  whitelists approved servers, applies granular per-app/user access
  control, logs all requests, alerts on sensitive-data exposure, and
  centralises security policy. Source: https://www.promptfoo.dev/mcp/
  (fetched). This is the only Promptfoo component that is a gate in the
  call chain, and it gates *server access*, not individual tool-call
  arguments.
- **HITL:** Not found for tool-call approval in any fetched primary
  source.
- **Versioning / audit:** MCP proxy has audit logs / activity
  monitoring per its page; no policy-version pinning documented.
- **Fit:** MCP-proxy pattern (allowlist + per-principal access control
  + central audit) is directly relevant to a Link-side PEP; the eval
  product fits Sage offline testing.

## 6. HiddenLayer — Agentic Runtime Security

- **Evaluates / how:** Request/response evaluation of model traffic
  (prompts, tool inputs, responses, tool results) against CEL detection
  rules; detects prompt injection, PII, code, URLs, DoS, off-policy
  language, refusals. Tool calls are model outputs, so
  `response-evaluations` screens them before the application runs the
  tool; tool results are screened as the next request. Source:
  https://docs.hiddenlayer.ai/docs/products/runtime/agentic/overview.md
  (fetched).
- **Decision shape:** Policy actions `Block`, `Detect`, `Redact`
  (plus `NONE` when passing); Runtime Policy Outcomes carry
  `policy_id`, `session_id`, `interaction_id`, threat level, and
  `configuration_rule_set_version_id`. Source: same overview and
  https://docs.hiddenlayer.ai/docs/products/runtime/agentic/policy_outcomes.md
  (both fetched). No `confirm_required` verdict.
- **Call-chain position:** At the model boundary / gateway or agent
  framework guardrail; explicitly does *not* proxy or terminate the MCP
  protocol, and does not authenticate users to MCP servers or manage
  tool entitlements. Source: same overview, "MCP tools" and "Tool
  access" sections. For remote MCP calls already executed by the
  provider, only the output is screened; pre-run evaluation requires
  the provider to require approval, returning an approval request that
  is then screened. Source: same page.
- **HITL:** Indirect only — via provider approval requests screened by
  the policy; HiddenLayer itself has no approval workflow. Source:
  same page.
- **Versioning / audit:** Policy ruleset version id is emitted with
  each outcome; sessions are reconstructed and replayable for
  investigation. Source: policy_outcomes.md and overview "Complete
  agentic sessions".
- **Fit:** The most complete commercial runtime-gate reference,
  especially the request/response split and ruleset-version pinning.
  Sage would still need a confirm verdict and a Plan-level (not just
  message-level) decision.

## 7. Microsoft Agent Framework + Azure AI Content Safety

- **Agent Framework tool approval (HITL reference).** Tools are wrapped
  as approval-required (`ApprovalRequiredAIFunction` /
  `approval_mode="always_require"`); when the model requests such a
  tool, the agent returns a `ToolApprovalRequestContent` instead of
  executing it, and the caller approves/rejects and resumes the run in
  the same session. Approval responses are bound to a pending request
  in the same `AgentSession`; fabricated or replayed responses are
  ignored (fail-closed). Source:
  https://learn.microsoft.com/en-us/agent-framework/agents/tools/tool-approval
  (fetched).
- **Azure Content Safety.** Detects harmful user/AI content; guardrails
  specify risk, scan location, and response. Features include Prompt
  Shields (jailbreak detection) and Task Adherence. Source:
  https://learn.microsoft.com/en-us/azure/ai-services/content-safety/overview
  (fetched).
- **Task Adherence (closest Azure analogue to Sage).** Detects tool
  actions misaligned with user intent (e.g. `change_data_plan()` for a
  usage query, `apply_leave()` for a leave-balance query) and signals
  blocking or escalation to human review; returns
  `{"taskRiskDetected": ...}` with reasoning. Source:
  https://learn.microsoft.com/en-us/azure/ai-services/content-safety/concepts/task-adherence
  (fetched). It is model-based (intent alignment), not a deterministic
  rule gate, and has no Plan-level decision id/version.
- **Fit:** Copy the approval-binding semantics (session-bound,
  fail-closed, re-validate after argument mutation) into Sage's
  confirmation token handling. Task Adherence shows why a purely
  intent-based model check is insufficient for physical writes: Sage's
  `confirm_required` must be driven by deterministic catalogue facts
  (`read_only`, tool identity), not by intent inference alone.

## 8. OPA / Rego — policy engine

- **Evaluates / how:** Declarative Rego policies over structured input;
  decision-making decoupled from enforcement (PEP queries PDP).
  Decisions can be arbitrary structured output, not only allow/deny.
  Source: https://openpolicyagent.org/docs/ (fetched).
- **Agent tool-calling pattern:** The harness (PEP) sends tool calls to
  OPA (PDP) before running them; OPA returns a set of deny reasons —
  empty set means run the tools. Policies cover disallowed tools and
  parameter bounds (e.g. HTTPS-only URLs, result-count caps, timeout
  caps). Source: https://openpolicyagent.org/docs/agent-tool-calling
  (fetched).
- **HITL:** Not native. The harness may pass deny reasons back to the
  LLM or hide them; a confirm verdict would have to be modelled as a
  third outcome in the policy output and handled by the harness.
  Source: same page, "Policy enforcement flow".
- **Versioning / audit:** Policy bundles are delivered on a schedule
  without restarting agents; decision logs record each decision with
  input and result for audit. Source: same page, "Operational
  benefits".
- **Fit:** Best substrate for Sage's deterministic rules (tool
  allowlist, parameter bounds, step caps) and for the edge re-evaluation
  (small, embeddable, bundle-delivered). Sage's `confirm_required`
  needs an explicit third outcome beyond OPA's deny-set convention.

## 9. Cedar

- **Evaluates / how:** Authorization policy language (permit/deny) for
  RBAC/ABAC over principals, actions, and resources; policies are
  separate from application code and independently authored, updated,
  and audited; a validator checks policies against a declared schema.
  Source: Cedar README —
  https://github.com/cedar-policy/cedar (raw README fetched).
- **Decision shape:** `ALLOW` / `DENY` only in the CLI example; no
  third verdict. Source: same README, Quick Start.
- **Call-chain position:** Embedded authorization engine called by the
  application (e.g. HTTP request authorization); no agent/Plan
  semantics. Source: same README.
- **HITL:** No.
- **Versioning / audit:** Not found as a decision-versioning/audit
  contract in the fetched README.
- **Fit:** Strong, analyzable policy language for the identity/action
  layer (who may invoke which meta-tool on which device), but Sage
  would need a confirm outcome and Plan/argument context beyond
  Cedar's principal-action-resource model.

## 10. AuthZEN 1.0

- **What it is:** OpenID Foundation Authorization API 1.0 — a transport
  spec for PDP/PEP communication: evaluation endpoints return a boolean
  `decision` plus optional `context` (reasons, advices/obligations,
  step-up authentication hints); search endpoints discover permitted
  subjects/resources/actions. Source: https://openid.github.io/authzen/
  (fetched).
- **Call-chain position:** PDP serves the API; PEP is the client. The
  policy language, architecture, and state management are explicitly
  out of scope. Source: same spec, Abstract and §2.
- **HITL:** No confirm verdict; `context` may carry step-up hints, but
  enforcement is binary. Source: same spec, §5.5.
- **Fit:** Consider as the wire shape for a Sage PEP→PDP split if Sage
  ever needs a standard interop surface, but Sage's three-valued
  decision (allow / deny / confirm_required) does not fit the boolean
  decision without encoding confirmation in `context`.

## 11. Permit.io

- **Evaluates / how:** PDP answers permission checks (user, action,
  resource) from RBAC/ReBAC (Cloud PDP) or ABAC + custom policy as
  code (Edge PDP, built on OPA + OPAL); decision is allow/deny
  (`{"allow": true}` on `/allowed`). Source:
  https://docs.permit.io/concepts/pdp/overview/ (fetched).
- **Call-chain position:** SDK/PEP calls a PDP (managed Cloud PDP,
  sidecar Edge PDP, or Nexus PDP) at check time; policies sync from a
  control plane without request-time dependence on the cloud. Source:
  same page.
- **HITL:** Not found.
- **Versioning / audit:** Decision logs from PDPs appear on the Audit
  Log screen; Edge PDP caching is TTL-based and can return stale
  decisions. Source: same page, PDP overview and caching sections.
  AuthZEN endpoints are implemented by the PDPs. Source: same page,
  AuthZEN compatibility.
- **Fit:** A turnkey policy-distribution + decision-log pattern for a
  cloud PDP, but the decision is binary and the ABAC/custom-policy
  capability is Edge-only — Sage's confirm verdict and Plan-level
  evaluation would be custom work on top.

## 12. AWS Bedrock Guardrails

- **Evaluates / how:** Content filters (harmful categories, prompt
  attack), denied topics, word filters, sensitive-information filters,
  and contextual grounding checks on inputs/outputs of model calls.
  Source: AWS API reference, CreateGuardrail —
  https://docs.aws.amazon.com/bedrock/latest/APIReference/API_CreateGuardrail.html
  (fetched).
- **Decision shape:** Per-filter input/output actions (block etc.) on
  model text; no tool-call or Plan decision. Source: same page.
- **Call-chain position:** Attached to model invocations (prompt in /
  response out). Source: same page.
- **HITL / versioning:** Guardrails have versions (created as `DRAFT`);
  no HITL or decision-audit contract found in the fetched reference.
- **Fit:** Precedent for versioned guardrail definitions, not a
  dispatch gate. Dropped for Sage's core decision; relevant only for
  content filtering of prompts/responses.

## 13. Giskard

- **Evaluates / how:** Scan generates, runs, and judges adversarial
  scenarios against agents/LLMs, reporting threat types and quality
  failure modes. Source: https://docs.giskard.ai/oss/scan/explanation
  (fetched; concepts index only — detailed scan semantics were not
  confirmed in a primary source beyond the index).
- **Call-chain position:** Offline testing platform, not a runtime gate.
- **HITL / versioning:** Not found.
- **Fit:** Offline agent red-teaming for Sage's test suite; not a gate.

## 14. AgentShield (agentshield-ai)

- **Evaluates / how:** Intercepts every tool call (shell, file writes,
  network) between agent and tools; evaluates against 45+ Sigma rules
  (prompt injection, exfiltration, privilege escalation, credential
  theft, persistence), with optional LLM triage. Session sequencing
  adds temporal detection (recon followed by exfiltration). Source:
  AgentShield README —
  https://github.com/agentshield-ai/agentshield (raw README fetched).
- **Decision shape:** `block / require_approval / allow / log`, with
  enforce / audit / shadow modes. Source: same README, "How It Works"
  and Evaluation Modes.
- **Call-chain position:** Plugin between agent (OpenClaw / Hermes /
  Claude Code) and tools; engine exposed as `POST /api/v1/evaluate`.
  Source: same README.
- **HITL:** Yes — `require_approval` is a first-class verdict.
- **Versioning / audit:** Verdict cache (LRU, 5-min TTL) invalidated on
  rule hot-reload; OpenTelemetry export of evaluations (span with tool
  name, verdict, session context). No decision-version pinning found.
  Source: same README, Verdict Caching and OpenTelemetry Export.
- **Fit:** Closest open-source analogue to Sage's three-valued verdict,
  and proof that `require_approval` can be a first-class engine
  outcome. Limits: Sigma rules over tool-call shapes do not express
  Plan-level constraints (step caps, deadlines, device state), and the
  corpus is generic (not device/actuation aware).

## 15. Dropped / not a gate

- **OpenAI evals / safety evals.** Offline evaluation and scoring of
  models/prompts; no pre-execution gate on tool calls or Plans was
  confirmed in a primary source (the developers.openai.com evaluation
  guide returned 403 on fetch). Dropped as a gate; usable only as an
  evaluation methodology reference.
- **Vertex AI Model Armor.** Not verified: no primary-source page was
  successfully fetched for this candidate in this pass. Dropped rather
  than asserted.
- **Protect AI (as a company, beyond LLM Guard).** No first-party
  documentation page was successfully fetched (`docs.protectai.com`
  returned 401); only the archived LLM Guard repo was confirmed.
  Dropped beyond §3.

## Implications for NereidSage / NereidPilot

1. **Keep the three-valued decision, and make it first-class everywhere.**
   Most policy engines (OPA deny-set, Cedar, AuthZEN, Permit) are
   binary; only AgentShield and the Agent Framework approval pattern
   treat confirmation as a verdict. Sage's `allow / deny /
   confirm_required` should be encoded explicitly in the Plan envelope
   (`sage_evaluation.result`) and never derived by the harness from a
   boolean, so a future PDP swap cannot silently drop confirmation.

2. **Bind confirmation to the exact call.** The Agent Framework's
   session-bound, fail-closed approval (rejected on replay, re-validated
   if arguments change) is the pattern to copy for the confirmation
   token on `invoke_device`. A confirmation must be bound to
   `plan_id` + `step_id` + exact arguments, and re-evaluation must
   re-check it at the edge before the write.

3. **Separate deterministic rules from model judgement.** NeMo,
   HiddenLayer, and Azure Task Adherence all mix rule and model checks.
   Sage's physical-write decision should stay deterministic (catalogue
   `read_only`, tool identity, parameter bounds, step caps — cf. OPA
   agent tool-calling and AgentShield Sigma rules). Model-based intent
   checks (Task Adherence style) belong in the planner's analysis, not
   in the gate, per the local rule "no safety via LLM".

4. **Pin a decision version on every verdict.** HiddenLayer's
   `configuration_rule_set_version_id` and OPA decision logs show the
   minimum audit shape: decision id + policy/ruleset version + input
   + result + trace ref. The current `SageEvaluation` (decision_id,
   version, result, trace_ref) matches this; the edge re-evaluation
   must record the same fields and fail closed on expired versions,
   as `docs/contract.md` already requires.

5. **Use a PDP/PEP split, but keep the Plan as the unit.** OPA/Permit
   evaluate per-request (subject/action/resource); Sage evaluates a
   whole Plan (ordered steps + constraints). The edge PEP should
   re-evaluate per write step, not re-evaluate the whole Plan, because
   the cloud verdict cannot cover device state at write time — the
   double-gate in `docs/design.md` is the correct shape.

6. **Do not proxy the tool/MCP protocol.** HiddenLayer's explicit
   non-proxying stance and the Promptfoo MCP-proxy pattern both show
   that access control and content evaluation are separable. Pilot
   should keep Link `command_task` as the transport (PEP) and Sage as
   the decision point; do not let a proxy become the enforcement point.

7. **Test the gate with scanners, not by shipping it as one.** garak,
   Promptfoo red teaming, and Giskard scans are offline harnesses for
   probing Sage decisions; they should be wired into Sage's test suite
   (e.g. probe Plans that must be denied/confirmed) rather than
   integrated into the dispatch path.
