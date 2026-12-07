## Third-Party Open Source License Statement

This project only references and invokes third-party libraries, **no source code of any third-party component has been modified**. All core business code of this project retains independent commercial authorization, and there is no mandatory open-source obligation.

### 1. MIT License

Permissive license, fully allowed for commercial use and closed-source distribution, no copyleft infection.

- [github.com/gin-gonic/gin](https://github.com/gin-gonic/gin)
- [github.com/go-redis/redis/v8](https://github.com/go-redis/redis/v8)
- [github.com/gorilla/websocket](https://github.com/gorilla/websocket)
- [github.com/jinzhu/copier](https://github.com/jinzhu/copier)
- gorm.io/gorm
- Most [golang.org/x](https://golang.org/x) standard extension libraries
- [webtopo-svg-edit@0.0.10](https://github.com/ecdev/webtopo-svg-edit) (SCADA screen editor, npm)

> Note on the editor package: its `package.json` declares no `license` field, but the published tarball ships a `LICENSE` file containing the MIT text, and that is the license we rely on. Kept here explicitly so the omission in the manifest is not mistaken for "no license granted".

**Terms**: Only original copyright notices need to be preserved, no need to disclose your own source code.

### 2. Apache License 2.0

- [github.com/expr-lang/expr](https://github.com/expr-lang/expr)
- [dompurify@3.x](https://github.com/cure53/DOMPurify) (SVG sanitizer used by the SCADA runtime, npm)

> DOMPurify is dual-licensed `(MPL-2.0 OR Apache-2.0)`; this project uses it under the Apache-2.0 option. Either branch is permissive enough for closed-source distribution, so no further action is needed.

**Terms**: Keep original license file and copyright information. No modification statement required if no code changes. Commercial closed-source usage is permitted.

### 3. EPL-2.0 (Eclipse Public License v2.0)

Weak copyleft license, very friendly for commercial integration.

- [github.com/dop251/goja](https://github.com/dop251/goja)
- [github.com/things-go/go-modbus](https://github.com/things-go/go-modbus)

**Terms**:

1. Only modified EPL-2.0 source code needs to be open-sourced
2. Pure calling and referencing will **not infect your private code**
3. Allowed to compile and run in the same process, no service isolation required

### 4. BSD / MPL 2.0 License

Loose open source licenses with almost no usage restrictions.

- [github.com/go-sql-driver/mysql](https://github.com/go-sql-driver/mysql)
- [github.com/go-yaml/yaml](https://github.com/go-yaml/yaml)
- [github.com/xuri/excelize/v2](https://github.com/xuri/excelize/v2)

**Terms**: Free to use, modify, distribute, commercialize and keep closed source.

## Compliance Conclusion

1. This project has **no AGPL / GPL strong copyleft dependencies**
2. All third-party libraries can be integrated and deployed in a single program process
3. Core self-developed code is fully private, you can decide freely to open source or not
4. Attaching this document meets all open source license compliance requirements
5. All network service deployment, commercial sales and secondary development are fully authorized
