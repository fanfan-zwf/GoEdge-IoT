# Iot-Core-Web

**SCADA, media, AI and video console for the GoEdge IoT platform** — built with Vue 3, Vite, TypeScript, Element Plus and Pinia on top of `vue-pure-admin`.

> [中文 README](./README.md) ｜ Platform: [GoEdge-IoT](../README.md) ｜ Resource backend: [Iot-Core-Service](../Iot-Core-Service/README.md) ｜ Identity: [Iot-User-Service](../Iot-User-Service/README.md) ｜ AI: [Iot-AI-Service](../Iot-AI-Service/README.md)

## Features

- **2D SCADA**: native SVG editor, property bindings, events, draft / publish / version rollback, runtime and preview pages;
- **3D SCADA**: three.js, GLB models, node tree and orbit controls;
- **Map SCADA**: Tianditu base map with seven overlay types and live point bindings;
- **Collector instances**: AK/SK management, connectivity test and token proxy (credentials never leave Core);
- **Media library**: RustFS / S3 browsing, presigned direct upload, preview, download and batch delete;
- **AI chat**: SSE streaming, reasoning, ECharts output, background generation, attach / stop, sharing and feedback;
- **Ezviz video**: account management, device / channel tree, live player and PTZ control;
- **System**: login accounts, RBAC and operation logs.

## Tech stack

| Area | Technology |
| --- | --- |
| Framework | Vue 3, Vite, TypeScript |
| UI | Element Plus, vxe-table |
| State / routing | Pinia, vue-router (hash mode, permission-driven routes) |
| 2D SCADA | native SVG + `@svgdotjs/svg.js` |
| 3D SCADA | three.js + GLTFLoader (GLB only) |
| Map | Tianditu JS API 4.0 |
| Video | ezuikit-js |
| Charts | ECharts 6 |
| HTTP | axios singleton with path-prefix dispatch to Core / User / AI |

## Quick start

```bash
pnpm install       # npm install is blocked by the only-allow hook
pnpm dev           # dev server on :8114
pnpm typecheck     # vue-tsc
pnpm build         # production build to dist/
pnpm lint          # eslint + prettier + stylelint
```

## Runtime backend configuration

Edit `public/platform-config.json` after (or before) building:

```json
{
  "BaseServer": "192.168.1.10:8104",
  "UserServer": "192.168.1.10:8105",
  "AiServer": "192.168.1.10:8106"
}
```

- `BaseServer`: Core service (media / SCADA / map / Ezviz);
- `UserServer`: user service (auth / accounts / RBAC / logs);
- `AiServer`: AI service (`/ai/*`).

Requests are dispatched by path prefix: `/auth/*`, `/config/user/*`, `/config/rbac/*`, `/config/log/*` → User; `/ai/*` → AI; everything else → Core. Environment variables `VITE_BASE_SERVER` / `VITE_USER_SERVER` / `VITE_AI_SERVER` are build-time fallbacks.

## Security and conventions

- Access token `F-User-accountToken`, refresh token `F-User-refreshToken`; 401 triggers a single-flight refresh + one replay.
- Button permissions use `v-perms="'scada:screen:publish'"`; permission codes come from `t_permission.topic_key`.
- All requests reuse the `http` singleton in `src/api/config.ts`; do not create new axios instances.
- Colors must use CSS variables (`--el-*` / `--ind-*`) so all five industrial skins keep working.
- The SCADA editor is lazy-loaded and must stay out of the common chunk.

## Documentation

The Chinese [README](./README.md) is the main entry. Useful module docs:

- [src overview](./src/README.md)
- [API layer](./src/api/README.md)
- [SCADA overview](./src/views/scada/README.md) and [implementation guide](./src/views/scada/GUIDE.md)
- [Media library](./src/views/media/README.md)
- [Views index](./src/views/README.md)

## License

Based on [vue-pure-admin](https://github.com/pure-admin/vue-pure-admin) (MIT), © 2020-present pure-admin.

The platform as a whole is licensed under **GNU AGPL-3.0**; see the repository root [LICENSE](../LICENSE) and [THIRD_PARTY_LICENSES.md](../THIRD_PARTY_LICENSES.md).
