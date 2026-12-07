/**
 * 增值服务 mock：小程序只读启用项，后台 CRUD。
 * 路径与 src/services/youwumeng/addOns.ts、docs/系统API.md 3.7/12.7 一致。
 */
import type { Request, Response } from 'express';
import { addOns } from './_db';
import { fail, ok, toInt } from './_utils';

const pick = (req: Request) => ({
  name: String(req.body?.name ?? '').trim(),
  price: toInt(req.body?.price ?? 0),
  summary: String(req.body?.summary ?? '').trim(),
  detail: String(req.body?.detail ?? '').trim(),
  enabled: req.body?.enabled ?? true,
});

export default {
  'GET /api/v1/add-ons': (_req: Request, res: Response) => {
    const list = addOns.filter((a) => a.enabled);
    return ok(res, { list, total: list.length, page: 1, page_size: Math.max(1, list.length) });
  },

  'GET /api/v1/admin/add-ons': (_req: Request, res: Response) =>
    ok(res, { list: addOns, total: addOns.length, page: 1, page_size: Math.max(1, addOns.length) }),

  'POST /api/v1/admin/add-ons': (req: Request, res: Response) => {
    const body = pick(req);
    if (!body.name) return fail(res, 40001, '增值服务名称不能为空');
    if (body.price < 0) return fail(res, 40001, '单价不能为负数');
    const id = Math.max(0, ...addOns.map((a) => a.id)) + 1;
    const now = new Date().toISOString();
    const item = { id, ...body, created_at: now, updated_at: now };
    addOns.push(item);
    return ok(res, item);
  },

  'PUT /api/v1/admin/add-ons/:id': (req: Request, res: Response) => {
    const item = addOns.find((a) => a.id === toInt(req.params.id));
    if (!item) return fail(res, 40401, '增值服务不存在');
    const body = pick(req);
    if (!body.name) return fail(res, 40001, '增值服务名称不能为空');
    if (body.price < 0) return fail(res, 40001, '单价不能为负数');
    Object.assign(item, body, { updated_at: new Date().toISOString() });
    return ok(res, item);
  },

  'DELETE /api/v1/admin/add-ons/:id': (req: Request, res: Response) => {
    const idx = addOns.findIndex((a) => a.id === toInt(req.params.id));
    if (idx < 0) return fail(res, 40401, '增值服务不存在');
    addOns.splice(idx, 1);
    return ok(res, { id: toInt(req.params.id) });
  },
};
