# Iot-Collector-Web

**Edge data-acquisition console for the GoEdge IoT platform** — built with Vue 3, Vite, TypeScript, Element Plus and Pinia on top of `vue-pure-admin`.

> [中文 README](./README.md) ｜ Platform: [GoEdge-IoT](../README.md) ｜ Backend: [Iot-Collector-Service](../Iot-Collector-Service/README.md)

This console talks to `Iot-Collector-Service` over HTTP / WebSocket and provides pages for drivers, points, alarms, history, RBAC, accounts / API keys, system information and runtime `config.yaml` editing.

> Online demo (edge-collection part only): <http://collector.demo.zwf.fan/>

## Features

- Modbus TCP / Siemens S7 driver configuration and hot updates;
- Point configuration, point-level read / write permissions, live values over WebSocket;
- Alarm rules, alarm data, history configuration and InfluxDB history queries;
- RBAC roles / permissions / bindings, login accounts and API keys;
- System metrics and online `config.yaml` editing;
- Excel import / export, i18n, multiple industrial skins.

## Tech stack

| Area | Technology |
| --- | --- |
| Framework | Vue 3 (`<script setup>`), Vite, TypeScript |
| UI | Element Plus, vxe-table |
| State / routing | Pinia, vue-router (hash mode) |
| i18n | vue-i18n, runtime locale files |
| HTTP | axios singleton in `src/api/config.ts` |
| Charts | ECharts |

## Quick start

```bash
pnpm install       # npm install is blocked by the only-allow hook
pnpm dev           # dev server on :8113
pnpm typecheck     # vue-tsc
pnpm build         # production build to dist/
```

Backend address resolution (highest priority first):

1. server address entered on the login page and persisted in `localStorage`;
2. `public/platform-config.json` → `BaseServer` (`"host:port"`);
3. build-time `VITE_BASE_SERVER`;
4. same-origin `window.location.host`.

Changing `platform-config.json` takes effect after a browser refresh without rebuilding.

## Backend conventions

- Unified envelope `{Code,Msg,Data,Timestamp}`; the response interceptor rejects non-2xx `Code`.
- Access token: `F-IotCollector-accountToken`; refresh token: `F-IotCollector-refreshToken`; single-flight refresh + one replay on 401.
- All custom headers use hyphens, so nginx does not need `underscores_in_headers`.
- `src/utils/configFormat.ts` mirrors the backend regex rules for point / driver fields; keep both sides in sync.
- RBAC topics follow the same segment / wildcard semantics as [`Iot-Collector-Service/pkg/rbac`](../Iot-Collector-Service/pkg/rbac/README.md).

## Documentation

Module and page-level documentation starts at the Chinese [README](./README.md) → 「模块导航」. Key entries:

- [src overview](./src/README.md)
- [API layer](./src/api/README.md)
- [Router](./src/router/README.md)
- [Views](./src/views/README.md)

## License

Based on [vue-pure-admin](https://github.com/pure-admin/vue-pure-admin) (MIT), © 2020-present pure-admin.

The platform as a whole is licensed under **GNU AGPL-3.0**; see the repository root [LICENSE](../LICENSE) and [THIRD_PARTY_LICENSES.md](../THIRD_PARTY_LICENSES.md).
