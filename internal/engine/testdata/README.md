<!-- Copyright (C) 2026 NereidAI; SPDX-License-Identifier: Apache-2.0 -->

# Golden JDM fixtures

`table.json` (decision table), `function.json` (function node) and
`expression.json` (expression node) are taken from the upstream
`github.com/gorules/zen-go` test-data, MIT-licensed by GoRules.io.
They pin the expected evaluation results in `engine_test.go`.

Switch and sub-decision fixtures are added when the corresponding
Phase 1/2 behaviour lands.
