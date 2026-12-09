-- P2 历史 AI 建议只读盘点：仅 SELECT，不改可见性、不回填。
SELECT status, source, COUNT(*) AS c
FROM ai_suggestion_executions
GROUP BY status, source
ORDER BY status, source;

SELECT merchant_id, COUNT(*) AS c, MIN(created_at) AS first_at, MAX(created_at) AS last_at
FROM ai_suggestion_executions
GROUP BY merchant_id;

SELECT COUNT(*) AS total,
       SUM(content_snapshot LIKE '%依据%') AS with_evidence,
       SUM(effect_note <> '') AS with_effect,
       SUM(executed_at IS NOT NULL) AS executed_at_set,
       SUM(updated_by <> 0) AS updated_by_set
FROM ai_suggestion_executions;
