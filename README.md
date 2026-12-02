# Battlesnake: vibe snake

Змейка для [arena.battlesnake.com](https://arena.battlesnake.com): Go, без внешних зависимостей.
Поддерживает режимы Standard, Duels, Royale (зоны с уроном), Constrictor и Wrapped.

## Как устроена

- **Симулятор** (`engine/game.go`): точная реализация официальных правил без аллокаций.
  Сверен с официальным движком на записанных партиях (`engine/sim_test.go`).
- **Поиск** (`engine/search.go`): ходы делаются одновременно, поиск paranoid alpha-beta
  с итеративным углублением. На каждом ходу мы выбираем ход (max), а ближайшие соперники
  отвечают худшей для нас комбинацией ходов (min). Дальние соперники в режимах на 4 змейки
  ходят по жадной эвристике.
- **Оценка** (`engine/eval.go`): территория Вороного с учётом того, что хвосты освобождают
  клетки со временем, ловушки (территории меньше длины), преимущество в длине, путь до еды
  с учётом урона зон (Дейкстра), голод.
- **Веса** (`engine/weights.json`): отдельные профили для duel / standard / royale /
  constrictor, подобраны hill-climbing'ом (`tools/tune.py`). Кандидат играет против
  текущего лучшего на одинаковых сидах и принимается, только если побеждает чаще.
- **Время**: по умолчанию 55% от таймаута игры. С `ADAPTIVE=1` бюджет считается из
  латентности, которую сообщает движок (таймаут минус сеть минус запас).
  Работает на одном ядре: один запрос использует один поток.

## Запуск локально

Нужен Go ≥ 1.23.

```bash
go build -o snake ./cmd/snake
PORT=8000 ./snake            # сервер Battlesnake API v1 на http://localhost:8000
```

или через Docker:

```bash
docker build -t vibe-snake .
docker run -p 8000:8000 vibe-snake
```

### Локальная игра (официальный CLI)

```bash
go install github.com/BattlesnakeOfficial/rules/cli/battlesnake@latest
# дуэль змейки с самой собой
PORT=8001 ./snake & PORT=8002 ./snake &
battlesnake play -W 11 -H 11 -g standard -t 500 \
  -n A -u http://localhost:8001 -n B -u http://localhost:8002 --browser
```

Серия игр со счётом: `python3 tools/arena.py --games 11 --par 1 --timeout 500 me=http://localhost:8001 opp=http://host:port`.

### Переменные окружения

| Переменная | Значение |
|---|---|
| `PORT` | порт (по умолчанию 8000) |
| `BUDGET_FRAC` | доля таймаута на поиск (по умолчанию 0.55) |
| `ADAPTIVE=1` | бюджет по реальной латентности (для хостинга) |
| `QUIET=1` | не логировать ходы |
| `WEIGHTS="Area=10,Trap=60"` | переопределить веса (для тюнинга) |

## Хостинг (Vercel)

`api/index.go` — serverless-функция Vercel (Go runtime), `vercel.json` направляет все пути в неё.
Деплой: `vercel --prod`, переменные окружения `ADAPTIVE=1`, `NET_MS=60`.

## Тесты

```bash
go test ./...
# сверка симулятора с записанными играми CLI (флаг -o у battlesnake play):
SIM_GAMES='/path/*.jsonl' go test -run Sim -v ./engine
```
