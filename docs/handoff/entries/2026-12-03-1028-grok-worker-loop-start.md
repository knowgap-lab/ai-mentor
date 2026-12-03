---
status: начал
agent: grok
date: 2026-12-03 10:28
task: короткий Python-цикл worker берёт одно задание
refs:
  - PLAN.md
  - docs/platform/queue.md
touches:
  - worker/recalc.py
  - core/internal/queue/worker_loop_test.go
  - tools/requirements.txt
---

# Цикл worker

## Для статуса «начал»

**Беру в работу.** Шаг 3 плана: роль `worker` и короткий Python-цикл. Он берёт одно задание в аренду на 120 с и не пишет в `compute.*`. Алгоритмы модели и оптимизатора не добавляю.

**План.**

- `worker/recalc.py` выполняет тот же `UPDATE … FOR UPDATE SKIP LOCKED`, что и `Claim`.
- Перед захватом сессия переключается на роль `worker`.
- Тест из Go поднимает Postgres, даёт роли права на `queue.job` и журнал, и проверяет, что `compute.plan` пуст.
- Миграцию `18001` не добавлять.
