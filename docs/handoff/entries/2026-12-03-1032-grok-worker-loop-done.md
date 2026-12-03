---
status: закончил
agent: grok
date: 2026-12-03 10:32
task: короткий Python-цикл worker берёт одно задание
refs:
  - docs/handoff/entries/2026-12-03-1028-grok-worker-loop-start.md
  - PLAN.md
touches:
  - worker/recalc.py
  - core/internal/queue/worker_loop_test.go
  - tools/requirements.txt
---

# Цикл worker

## Для статуса «закончил»

**Начало работы:** [2026-12-03-1028-grok-worker-loop-start.md](2026-12-03-1028-grok-worker-loop-start.md)

**Сделано.**
- `worker/recalc.py`: один проход, `SET ROLE worker`, аренда 120 с, в `compute.*` записей нет.
- `TestWorkerLoopTakesOneJob`: задание переходит в `running`, `compute.plan` пуст.
- В `tools/requirements.txt` добавлен `psycopg`, его импортирует цикл.

**Не сделано.**
- Миграция роли `worker` и таблицы `queue.job`. Права в тесте выдаются явно.
- Модель знаний, оптимизатор, очередь agent.
- Pull request.

**Решения.** нет

**Открытые вопросы.** нет

**Проверки.** `go test -count=1 ./internal/queue/` из `core`, код выхода 0. Отдельно `TestWorkerLoopTakesOneJob` PASS.

## Дальше

Pull request по `feat/queue-02` человек не просил.
