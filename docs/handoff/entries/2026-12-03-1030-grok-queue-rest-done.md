---
status: закончил
agent: grok
date: 2026-12-03 10:30
task: queue-03…queue-13 в пакете queue
refs:
  - docs/handoff/entries/2026-12-03-1020-grok-queue-rest-start.md
  - docs/platform/queue.examples.yaml
touches:
  - core/internal/queue/enqueue.go
  - core/internal/queue/run.go
  - core/internal/queue/examples_test.go
  - core/internal/queue/harness_test.go
---

# queue-03…queue-13

## Для статуса «закончил»

**Начало работы:** [2026-12-03-1020-grok-queue-rest-start.md](2026-12-03-1020-grok-queue-rest-start.md)

**Сделано.**
- queue-03…queue-13: вид `plan`, один ответ без задания, слияние в `model` с максимальным `trigger_event_id`, старый план не пишется, архивация отменяет, аренда 120 с, задания одного ученика по очереди, новое событие не даёт записать результат, пятая ошибка — `failed` и `ops_alert`, лаг 16 минут — одна `recalc_lag`, роль `worker` не читает `core.student_pii`.
- `TestQU_R1_queue01` и `TestQU_R2_queue02` не переписывались и входят в тот же прогон.

**Не сделано.**
- Миграция таблицы `queue.job`. Её по-прежнему создаёт тест.
- Алгоритмы модели знаний и оптимизатора.
- Pull request.

**Решения.** нет

**Открытые вопросы.** У «даты экзамена» нет `event_type` в `events.schema.json`. Тест queue-03 пишет в журнал kind `exam_date` — это имя колонки `core.student_profile.exam_date`.

**Проверки.** `go test -count=1 ./internal/queue/` из `core`, код выхода 0, 17.5 с.

## Дальше

Ждать, как назвать событие сдвига даты экзамена. Очередь agent, KVM и миграцию 18001 не брать.
