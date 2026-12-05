# napi-donoff

donoff для NanoPi NAPI-C (RK3308) — конструктор универсальных устройств на основе платы NAPI-C:
к ней подключаются различные датчики и реле, а поверх работает функционал donoff, в том числе
термостат. Устройство говорит по MQTT теми же топиками и командами, что и розетки donoff,
поэтому видно и управляется в панели donoff ([donoff-plate](https://github.com/dmnovikov/donoff-plate))
наравне с ними. Есть и своя веб-страница на самой плате.

Сейчас реализовано: датчик температуры DS18B20 (1-Wire), одно реле на GPIO и термостат
(охлаждение или нагрев с гистерезисом). Один статический бинарник на Go, без зависимостей на плате.

## Как работает

```
охлаждение: T > уставки                     -> реле вкл
            T <= уставки - гистерезис        -> реле выкл
нагрев:     T < уставки                     -> реле вкл
            T >= уставки + гистерезис        -> реле выкл
ошибка датчика                              -> реле выкл сразу
```

Между границами состояние не меняется. Режимы: `auto` (термостат), `on` и `off` (реле принудительно,
датчик по-прежнему читается и показывается). Действие (охлаждение / нагрев), уставка, гистерезис и
режим задаются на веб-странице или командами MQTT и сохраняются в `/var/lib/donoff/state.json`.

## Сборка

Нужен Go. Сборка под плату (linux/arm64) в `dist/`:

```sh
./build.sh            # dist/donoff-linux-arm64, версия из git describe
go test ./...
```

## Установка на плату

```sh
install -m 755 dist/donoff-linux-arm64 /usr/local/bin/donoff
install -m 644 packaging/donoff.service /etc/systemd/system/
install -m 644 packaging/default /etc/default/donoff     # параметры запуска, DONOFF_OPTS
systemctl daemon-reload && systemctl enable --now donoff
```

Датчику нужен 1-Wire (`w1-gpio`) с внешней подтяжкой 4.7 кОм к 3.3 В. Пример оверлея —
`packaging/w1-gpio2b7.dts` (GPIO2_B7 = gpiochip2 line 15); вывод можно поменять в `gpios`:

```sh
dtc -@ -I dts -O dtb -o /boot/overlay-user/w1-gpio2b7.dtbo packaging/w1-gpio2b7.dts
# в /boot/armbianEnv.txt: user_overlays=w1-gpio2b7, затем перезагрузка
ls /sys/bus/w1/devices/      # 28-xxxxxxxxxxxx — датчик найден
```

Пины RK3308 GPIO2 по умолчанию подтянуты к земле, а драйвер игнорирует флаги подтяжки: внешний
резистор обязателен.

## Параметры запуска

`donoff -h`, задаются в `/etc/default/donoff` (`DONOFF_OPTS`):

| флаг | по умолчанию | что это |
|---|---|---|
| `--chip`, `--line` | `/dev/gpiochip2`, `14` | GPIO реле (GPIO2_B6) |
| `--active-low` | нет | реле включается уровнем 0 |
| `--sensor` | первый найденный | id DS18B20, например `28-0316b3f1abff` |
| `--listen` | `:8080` | адрес страницы и API |
| `--trusted` | `192.168.0.0/16` | сети без токена (loopback всегда) |
| `--token`, `--token-file` | нет | токен для остальных адресов (`Authorization: Bearer`); без токена они не пускаются |
| `--state` | `/var/lib/donoff/state.json` | уставка, гистерезис, режим |
| `--mqtt-state` | `/var/lib/donoff/mqtt.json` | настройки MQTT (задаются на странице `/mqtt`) |
| `--poll` | `2s` | период опроса датчика |

## Веб-страница и API

- `GET /` — страница: температура, реле, график, настройки термостата.
- `GET /mqtt` — настройки MQTT: брокер, логин, пароль, `dev_id`, период публикации.
- `GET /api/v1/status` — температура, реле, настройки, счётчики.
- `GET /api/v1/history[?since=T]` — точки новее unix-времени T.
- `PUT /api/v1/config` — `{"setpoint": 26, "hysteresis": 1, "mode": "auto", "action": "cool"}`, любые из полей.
- `GET /api/v1/mqtt`, `PUT /api/v1/mqtt` — настройки MQTT (пароль не отдаётся, только `password_set`).

## MQTT

Топики `/<user>/<dev_id>/...`, как у прошивок donoff:

| топик | что |
|---|---|
| `out/sensors/temp_out` | температура, `23.44` |
| `out/relays/r1` | реле, `1` / `0` |
| `out/time_up`, `out/time_comm`, `out/time_down` | время работы, реле включено / выключено (`HH:MM:SS`) |
| `out/meta` | retained: тип, версия, реле, датчики и `link` — `ethernet` / `wifi` (интерфейс маршрута по умолчанию) |
| `out/rssi` | сигнал Wi-Fi, дБм (только на Wi-Fi) |
| `out/info` | ответы на команды |
| `out/log` | события: переключения реле с причиной, ошибки датчика |
| `in/params` | команды |

Всё публикуется раз в `interval` секунд (по умолчанию 10). Смена реле уходит сразу, вместе с
температурой, по которой термостат переключился.

Команды в `in/params` (`;` в конце допускается, настройки сохраняются всегда):

| команда | что делает |
|---|---|
| `r11` / `r10` | реле вкл / выкл (режим `on` / `off`) |
| `cooler=1` / `cooler=0` | охлаждение, авто / выкл |
| `hotter=1` / `hotter=0` | нагрев, авто / выкл |
| `ctempl=2600` | уставка в сотых °C (меньше 100 — градусы) |
| `tdelta=100` | гистерезис в сотых °C (меньше 50 — десятые) |
| `mode=auto` / `on` / `off` | режим |
| `sh <имя>` | показать: `hotter`, `cooler`, `ctempl`, `tdelta`, `r1`, `tlevels`, `mode`, `time`, `ip` |

## Что ещё в репозитории

`cmd/donoff-panel` — ранняя версия панели donoff; развивается она теперь в
[donoff-plate](https://github.com/dmnovikov/donoff-plate).
