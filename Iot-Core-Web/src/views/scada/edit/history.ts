/**
 * 撤销 / 重做（快照式命令栈）。
 *
 * 为什么用"整幅快照"而不是文档 §9.7.1 的 execute/undo 闭包：
 *   · 画面正文本来就是一段字符串（svg_xml），绑定是纯 JSON，快照成本 = 一次序列化，
 *     比给每种操作各写一对正向/反向函数更不容易错（对齐、多选缩放、改属性都能复用）；
 *   · 编辑器一次只编辑一幅画面，序列化后的 SVG 通常在几十 KB 量级，栈深 50 也就是
 *     几 MB，浏览器完全承受得住；
 *   · 恢复快照走的是"重新加载"，天然不会留下半截 transform 或监听器残留。
 *
 * 取舍写在明处：如果将来出现几 MB 的超大画面，再把快照换成"按元素 diff"的实现，
 * 对外接口（push/undo/redo/canUndo/canRedo）保持不变。
 */
import type { BindingFile } from "../types/view-config";

export interface EditorSnapshot {
  /** 序列化后的 svg_xml（已剔除辅助层） */
  svg: string;
  /** 绑定文件（深拷贝，避免与 store 共享引用） */
  binding: BindingFile;
}

/** 一步历史：操作名 + 快照（操作名用于“撤销：xxx”提示） */
export interface HistoryStep {
  label: string;
  snap: EditorSnapshot;
}

/** 快照比较用的指纹：SVG 文本 + 绑定 JSON */
function fingerprint(snap: EditorSnapshot): string {
  return `${snap.svg}\u0000${JSON.stringify(snap.binding)}`;
}

/** 深拷贝绑定文件，断掉与外部对象的引用关系 */
export function cloneBinding(file: BindingFile): BindingFile {
  return JSON.parse(JSON.stringify(file)) as BindingFile;
}

/** 快照式历史栈：push/undo/redo + 容量上限 + 指纹去重 */
export class EditorHistory {
  private stack: HistoryStep[] = [];
  private index = -1;
  private readonly limit: number;

  constructor(limit = 50) {
    this.limit = Math.max(limit, 2);
  }

  /** 载入画面后重置：初始态就是栈底，不算一次"可撤销的操作" */
  reset(snap: EditorSnapshot): void {
    this.stack = [{ label: "打开画面", snap }];
    this.index = 0;
  }

  /** 是否可撤销（栈底不算可撤销操作） */
  get canUndo(): boolean {
    return this.index > 0;
  }

  /** 是否可重做（指针不在栈顶时） */
  get canRedo(): boolean {
    return this.index >= 0 && this.index < this.stack.length - 1;
  }

  /** 当前步（用于保存时取快照） */
  current(): EditorSnapshot | null {
    return this.stack[this.index]?.snap ?? null;
  }

  /**
   * 压入一条新快照。
   * 与当前步指纹相同直接丢弃（比如点了输入框但没改值），避免产生"空撤销"。
   */
  push(label: string, snap: EditorSnapshot): boolean {
    const cur = this.stack[this.index];
    if (cur && fingerprint(cur.snap) === fingerprint(snap)) return false;

    // 撤销后再编辑：截断重做分支
    this.stack = this.stack.slice(0, this.index + 1);
    this.stack.push({ label, snap: { svg: snap.svg, binding: cloneBinding(snap.binding) } });
    if (this.stack.length > this.limit) this.stack.shift();
    this.index = this.stack.length - 1;
    return true;
  }

  /** 撤销：指针回退一格，返回那一格的快照 */
  undo(): EditorSnapshot | null {
    if (!this.canUndo) return null;
    this.index -= 1;
    return this.stack[this.index].snap;
  }

  /** 重做：指针前进一格，返回那一格的快照 */
  redo(): EditorSnapshot | null {
    if (!this.canRedo) return null;
    this.index += 1;
    return this.stack[this.index].snap;
  }

  /** 最近一步的操作名（提示"撤销：移动图元"） */
  undoLabel(): string {
    return this.canUndo ? this.stack[this.index].label : "";
  }

  /** 将要被重做的那一步的操作名 */
  redoLabel(): string {
    return this.canRedo ? this.stack[this.index + 1].label : "";
  }
}
