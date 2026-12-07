/**
 * 图元标识与命名规则。
 *
 * 一个实例有三个"名字"，别混：
 *   · name  —— 组件类型名（scada-line），决定 symbol 与导出方式，不可改；
 *   · id    —— uid，落成规范 SVG 的 <g id>，规则里的 uid 就是它，画面内必须唯一；
 *   · title —— 显示名，给人看的，可以是中文，画面内也不允许重复。
 *
 * uid 为什么不能中文：后端 scada_bind.go 的 uidValidRe 是
 * ^[A-Za-z][A-Za-z0-9_-]{0,63}$，保存/发布校验直接判 error；它还要当 SVG id 用，
 * 任何 querySelector('#中文') 都会抛 SyntaxError。所以中文只放 title，uid 用
 * 英文 slug + 序号 —— 两者序号对齐，一眼能对上（line3 ↔ 直线3）。
 *
 * 命名规则（和 Windows 新建文件夹一个直觉）：
 *   第一个 —— {slug} / {中文类型}，没有重名就用原名；
 *   往后   —— {slug}{n} / {中文类型}{n}，n = 已有同前缀名的最大数字 + 1。
 * 例：line → line1 → line2；删掉 line1 后新建得到 line3（不复用断号）。
 * 早先写过的 line-1 这类带中划线的存量名也认，序号接得上。
 */

/** 与后端 scada_bind.go 的 uidValidRe 一字不差；改这里必须同步那边 */
export const UID_RE = /^[A-Za-z][A-Za-z0-9_-]{0,63}$/;

export function isValidUid(value: string): boolean {
  return UID_RE.test((value ?? "").trim());
}

function escapeRe(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function normAll(used: Iterable<string>): Set<string> {
  return new Set(Array.from(used, u => String(u ?? "").trim()).filter(Boolean));
}

/** `<prefix><n>`（兼容存量的 `<prefix>-<n>`）里最大的 n；没有带数字的返回 0 */
export function maxSerial(prefix: string, used: Iterable<string>): number {
  const re = new RegExp(`^${escapeRe(prefix)}-?(\\d+)$`);
  let max = 0;
  for (const u of normAll(used)) {
    const m = re.exec(u);
    if (!m) continue;
    const n = Number(m[1]);
    if (Number.isFinite(n) && n > max) max = n;
  }
  return max;
}

/**
 * 同前缀自增：名称本身没占用就用原名（第一个就是 `line`），
 * 否则从最大序号 +1 往后找（`line1`、`line2`…）。
 */
export function uniqueUid(prefix: string, used: Iterable<string>): string {
  const set = normAll(used);
  if (!set.has(prefix)) return prefix;
  let n = maxSerial(prefix, set) + 1;
  let uid = `${prefix}${n}`;
  while (set.has(uid)) {
    n += 1;
    uid = `${prefix}${n}`;
  }
  return uid;
}

/** `line3` / `line-3` → 3；`line` → 0 */
function serialOf(prefix: string, name: string): number {
  if (name === prefix) return 0;
  const m = new RegExp(`^${escapeRe(prefix)}-?(\\d+)$`).exec(name);
  return m ? Number(m[1]) : 0;
}

/** `阀门3` → { root: "阀门", serial: 3 }；`阀门` → serial 0 */
export function splitSerial(name: string): { root: string; serial: number } {
  const raw = String(name ?? "").trim();
  const m = /^(.*?)(\d+)$/.exec(raw);
  return m ? { root: m[1], serial: Number(m[2]) } : { root: raw, serial: 0 };
}

/**
 * 新实例的 id 与名称。序号以 uid 为准（uid 是标识，名称跟着它走），
 * 名称若撞车（用户把别的图元改成了 `直线3`）再从名称侧的最大序号往后顺延。
 */
export function nextNaming(
  c: { slug: string; titleKey: string },
  t: (key: string) => string,
  usedUids: Iterable<string>,
  usedTitles: Iterable<string>
): { id: string; title: string } {
  const id = uniqueUid(c.slug, usedUids);
  const titles = normAll(usedTitles);
  const base = t(c.titleKey);
  const n = serialOf(c.slug, id);
  let title = n === 0 ? base : `${base}${n}`;
  if (titles.has(title)) {
    let k = maxSerial(base, titles) + 1;
    while (titles.has(`${base}${k}`)) k += 1;
    title = `${base}${k}`;
  }
  return { id, title };
}