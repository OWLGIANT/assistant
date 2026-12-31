#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../../backend"
go test -count=1 ./pkg/knowledge/ingest ./pkg/knowledge/retrieve
go test -count=1 ./internal/services -run '^Test(ResearchFlow|FollowupGuards|ZeroScores|TableValue|ConflictingEvidence)$'
go test -count=1 ./pkg/runner -run '^Test(KnowledgeToolBudgetAndCitations|DynamicDiscovery)$'
cd ../frontend
npm test -- src/pages/knowledge/EvaluationSection.test.tsx
