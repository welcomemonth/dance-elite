import type { AddOnOption } from "../types/models";
import { http } from "../utils/request";

/**
 * 增值服务（全站统一目录，不关联赛事）。
 *
 * 后台维护目录与启停状态，小程序只读取启用项（API 文档 3.7）。
 * 选购结果暂不计入微信支付金额，支付对接上线后由服务端按快照计价。
 */
export function listAddOns(): Promise<AddOnOption[]> {
  return http
    .get<{ list: AddOnOption[] }>("/api/v1/add-ons")
    .then((data) => data.list ?? []);
}
