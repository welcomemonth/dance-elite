/**
 * 自然排序：数字段按数值比较（A2 在 A10 之前），其余按中文/字母比较。
 * 用于音频核对列表按原始文件名排序。
 */
export function naturalCompare(a: string, b: string): number {
  return a.localeCompare(b, 'zh-Hans-CN', {
    numeric: true,
    sensitivity: 'base',
  });
}
