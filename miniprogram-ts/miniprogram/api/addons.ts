import type { AddOnOption } from "../types/models";
import { http } from "../utils/request";

/**
 * 增值项目（赛事摄影 / 舞台化妆 / 演出视频）。
 *
 * 后端接口尚未实现（规划见 docs/系统API.md 3.7）。当前使用本地 mock：
 * - 接口上线后将 `USE_MOCK` 置为 false 即可切换到真实请求，页面无需改动；
 * - 增值项目暂不参与微信支付金额计算（订单金额仍以服务端返回为准）。
 */
const USE_MOCK = true;

const MOCK_ADD_ONS: AddOnOption[] = [
  {
    id: "photo",
    name: "赛事摄影",
    price: 29900,
    summary: "专业摄影师全程跟拍",
    detail: "包含舞台高清照片不少于 15 张，赛事结束后 7 个工作日内发送电子版。",
  },
  {
    id: "makeup",
    name: "舞台化妆",
    price: 39900,
    summary: "赛前专业舞台妆造",
    detail: "包含基础舞台妆、发型整理与赛前补妆，请提前 90 分钟到达指定化妆区。",
  },
  {
    id: "video",
    name: "单机位演出视频",
    price: 19900,
    summary: "完整记录本次展演",
    detail: "提供单机位横屏高清成片，保留完整上下场画面，赛事结束后 7 个工作日内交付。",
  },
];

/** 查询赛事可加购的增值项目。 */
export function listAddOns(eventId: number): Promise<AddOnOption[]> {
  if (USE_MOCK) {
    return Promise.resolve(MOCK_ADD_ONS.map((item) => ({ ...item })));
  }
  return http.get<AddOnOption[]>(`/api/v1/events/${eventId}/add-ons`);
}
