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

## План: датчики как в donoff2

Добавить все датчики, которые есть в прошивке розеток
[donoff2](https://github.com/dmnovikov/donoff2), с теми же именами величин в MQTT, чтобы панель и
термостат (`tsensor=`) работали с NAPI-C так же, как с розетками:

| датчик | величины | шина на NAPI-C |
|---|---|---|
| DS18B20, несколько штук | `temp_in`, `temp_out`, `temp_out2`, `temp1`..`temp5` (°C) | 1-Wire |
| DHT22 / AM2302, DHT11 | `dht_temp` (°C), `dht_humidity` (%) | GPIO |
| BME280 | `bme_temp` (°C), `bme_humidity` (%), `bme_pressure` (гПа) | I2C |
| MAX44009, BH1750 | `lux` (лк) | I2C |
| ADS1115 | `ads0`..`ads3` (сырые значения АЦП) | I2C |
| ADS1115 + 4 термистора NTC 10 кОм | `temp_ntc0`..`temp_ntc3` (°C) | I2C |
| Термопара MAX6675 | `temp_tc` (°C) | SPI |
| Токовые клещи SCT013, 1 и 3 шт. | `current`, `sct013_1`..`sct013_3` (А) | через АЦП (ADS1115) |
| Счётчик PZEM-004T | `pzem_voltage`, `pzem_current`, `pzem_power`, `pzem_energy` | Modbus RTU (RS-485 / UART) |
| Счётчик JSY-MK-163 / JSY1003F | `jsy_voltage`, `jsy_current`, `jsy_power`, `jsy_energy`, `jsy_pf`, `jsy_freq` | Modbus RTU |
| Трёхфазный счётчик JSY-MK-333 | `jsy3_ua..uc`, `jsy3_ia..ic`, `jsy3_pa..pc`, `jsy3_pfa..pfc`, `jsy3_p`, `jsy3_energy`, `jsy3_freq` | Modbus RTU |
| Датчик другого устройства | `temp_remote` (°C), `rsensor=<устройство>/<величина>` | MQTT |

И расчётные величины donoff2: `temp_odd` (разность двух температур) и `strong_sec` (сколько
секунд величина выше порога, для ограничителя нагрузки). Вместе с датчиками — выбор датчика
термостата `tsensor=` и `out/meta` со списком датчиков, как у donoff2.

## Что ещё в репозитории

`cmd/donoff-panel` — ранняя версия панели donoff; развивается она теперь в
[donoff-plate](https://github.com/dmnovikov/donoff-plate).
