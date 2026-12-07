import { request } from '@umijs/max';
import type { AddOnInput, AddOnService, PagedList } from './typings';

/** 后台增值服务目录（全站统一，不关联赛事）。 */

/** GET /api/v1/admin/add-ons（含已停用项） */
export async function listAddOns(): Promise<PagedList<AddOnService>> {
  return request('/api/v1/admin/add-ons', { method: 'GET' });
}

/** POST /api/v1/admin/add-ons */
export async function createAddOn(data: AddOnInput): Promise<AddOnService> {
  return request('/api/v1/admin/add-ons', { method: 'POST', data });
}

/** PUT /api/v1/admin/add-ons/{id} */
export async function updateAddOn(id: number, data: AddOnInput): Promise<AddOnService> {
  return request(`/api/v1/admin/add-ons/${id}`, { method: 'PUT', data });
}

/** DELETE /api/v1/admin/add-ons/{id} */
export async function deleteAddOn(id: number): Promise<{ id: number }> {
  return request(`/api/v1/admin/add-ons/${id}`, { method: 'DELETE' });
}
