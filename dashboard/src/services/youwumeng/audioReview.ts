import { request } from '@umijs/max';
import type {
  AudioReviewItem,
  AudioReviewItemUpdateInput,
  AudioReviewSession,
  AudioReviewSessionCreateInput,
  AudioReviewSessionDetail,
} from './typings';

/** GET /api/v1/admin/audio-review/sessions */
export async function listAudioReviewSessions(): Promise<{ list: AudioReviewSession[] }> {
  return request('/api/v1/admin/audio-review/sessions', { method: 'GET' });
}

/** POST /api/v1/admin/audio-review/sessions */
export async function createAudioReviewSession(
  data: AudioReviewSessionCreateInput,
): Promise<AudioReviewSession> {
  return request('/api/v1/admin/audio-review/sessions', { method: 'POST', data });
}

/** GET /api/v1/admin/audio-review/sessions/{id} */
export async function getAudioReviewSession(id: number): Promise<AudioReviewSessionDetail> {
  return request(`/api/v1/admin/audio-review/sessions/${id}`, { method: 'GET' });
}

/** POST /api/v1/admin/audio-review/sessions/{id}/cover（multipart：字段名 image） */
export async function uploadAudioReviewCover(
  id: number,
  file: File,
): Promise<AudioReviewSession> {
  const form = new FormData();
  form.append('image', file);
  const res = await request(`/api/v1/admin/audio-review/sessions/${id}/cover`, {
    method: 'POST',
    data: form,
  } as never);
  return res as unknown as AudioReviewSession;
}

/** POST /api/v1/admin/audio-review/sessions/{id}/items（multipart：字段名 audio） */
export async function uploadAudioReviewItem(id: number, file: File): Promise<AudioReviewItem> {
  const form = new FormData();
  form.append('audio', file);
  // 不手动设置 Content-Type，交给浏览器生成 multipart boundary。
  const res = await request(`/api/v1/admin/audio-review/sessions/${id}/items`, {
    method: 'POST',
    data: form,
  } as never);
  return res as unknown as AudioReviewItem;
}

/** PATCH /api/v1/admin/audio-review/sessions/{id}/items/{itemId} */
export async function updateAudioReviewItem(
  id: number,
  itemId: number,
  data: AudioReviewItemUpdateInput,
): Promise<AudioReviewItem> {
  return request(`/api/v1/admin/audio-review/sessions/${id}/items/${itemId}`, {
    method: 'PATCH',
    data,
  });
}

/** DELETE /api/v1/admin/audio-review/sessions/{id}/items/{itemId} */
export async function deleteAudioReviewItem(id: number, itemId: number): Promise<void> {
  await request(`/api/v1/admin/audio-review/sessions/${id}/items/${itemId}`, { method: 'DELETE' });
}

/** POST /api/v1/admin/audio-review/sessions/{id}/items/batch-delete */
export async function deleteAudioReviewItems(
  id: number,
  ids: number[],
): Promise<{ deleted: number }> {
  return request(`/api/v1/admin/audio-review/sessions/${id}/items/batch-delete`, {
    method: 'POST',
    data: { ids },
  });
}

/** POST /api/v1/admin/audio-review/sessions/{id}/token（旧链接立即失效） */
export async function regenerateAudioReviewToken(id: number): Promise<AudioReviewSession> {
  return request(`/api/v1/admin/audio-review/sessions/${id}/token`, { method: 'POST' });
}

/** DELETE /api/v1/admin/audio-review/sessions/{id} */
export async function deleteAudioReviewSession(id: number): Promise<void> {
  await request(`/api/v1/admin/audio-review/sessions/${id}`, { method: 'DELETE' });
}
