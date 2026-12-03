---
status: начал
agent: grok
date: 2026-12-03 10:20
task: queue-03…queue-13 в пакете queue
refs:
  - docs/platform/queue.md
  - docs/platform/queue.examples.yaml
  - docs/decisions/log.md
touches:
  - core/internal/queue/enqueue.go
  - core/internal/queue/run.go
  - core/internal/queue/examples_test.go
  - core/internal/queue/harness_test.go
---

# queue-03…queue-13

## Для статуса «начал»

**Беру в работу.** Оставшиеся строки примеров очереди на ветке `feat/queue-02`. Вид задания из вида события, слияние ожидающих, отмена при архивации, аренда 120 с, один пересчёт на ученика, отказ записать старый план и результат при новом событии, `failed` на пятой ошибке, одна тревога о лаге, отказ роли `worker` читать `core.student_pii`.

**План.**

- Не менять проверки `TestQU_R1_queue01` и `TestQU_R2_queue02`.
- Добавить тесты queue-03…queue-13 и код, который их закрывает.
- Миграцию `18001` не добавлять: таблица задания по-прежнему создаётся в тесте.
- Алгоритмы модели знаний и оптимизатора не писать.
