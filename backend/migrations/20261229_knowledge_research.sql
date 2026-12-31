-- PostgreSQL 已安装测评模块时执行。SQLite 由 GORM 管理。
ALTER TABLE evaluation_results ADD COLUMN IF NOT EXISTS hop_hits JSONB;
ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS graph_mode TEXT DEFAULT 'inherit';
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS attributes TEXT;
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS valid_from VARCHAR(10);
ALTER TABLE knowledge_documents ADD COLUMN IF NOT EXISTS valid_until VARCHAR(10);
